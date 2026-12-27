package service

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/service/ledger"

	"gorm.io/gorm"
)

const maxEvidenceBytes = 5 * 1024 * 1024 // 5 MB

var allowedEvidenceExts = map[string]bool{
	".pdf":  true,
	".png":  true,
	".jpg":  true,
	".jpeg": true,
	".eml":  true,
	".txt":  true,
}

var allowedEvidenceMIMEs = map[string]bool{
	"application/pdf": true,
	"image/png":       true,
	"image/jpeg":      true,
	"message/rfc822":  true,
	"text/plain":      true,
}

// DealEvidenceService stores and streams trade communication evidence with streaming O(1) RAM hashing.
type DealEvidenceService struct {
	db        *gorm.DB
	uploadDir string
}

// NewDealEvidenceService constructs a DealEvidenceService writing into <uploadDir>/evidence.
func NewDealEvidenceService(db *gorm.DB, uploadDir string) *DealEvidenceService {
	if strings.TrimSpace(uploadDir) == "" {
		uploadDir = "uploads"
	}
	return &DealEvidenceService{db: db, uploadDir: uploadDir}
}

// StoreEvidence validates extension, sniffed MIME type, and size, then streams to disk while computing SHA-256.
func (s *DealEvidenceService) StoreEvidence(productID uint, fh *multipart.FileHeader) (storedPath, cleanName, shaHex string, err error) {
	if fh == nil {
		return "", "", "", errors.New("no evidence file provided")
	}
	if fh.Size > maxEvidenceBytes {
		return "", "", "", errors.New("evidence file exceeds 5 MB limit")
	}

	ext := strings.ToLower(filepath.Ext(fh.Filename))
	if !allowedEvidenceExts[ext] {
		return "", "", "", fmt.Errorf("unsupported evidence file extension %q (allowed: pdf, png, jpg, eml, txt)", ext)
	}

	src, err := fh.Open()
	if err != nil {
		return "", "", "", err
	}
	defer src.Close()

	// Inspect header bytes for actual MIME type rather than trusting client Content-Type.
	head := make([]byte, 512)
	n, readErr := src.Read(head)
	if readErr != nil && !errors.Is(readErr, io.EOF) {
		return "", "", "", readErr
	}
	detected := http.DetectContentType(head[:n])
	baseMIME := strings.SplitN(detected, ";", 2)[0]
	if !allowedEvidenceMIMEs[baseMIME] && ext != ".eml" {
		return "", "", "", fmt.Errorf("disallowed evidence content type: %s", baseMIME)
	}
	if seeker, ok := src.(io.Seeker); ok {
		if _, err := seeker.Seek(0, io.SeekStart); err != nil {
			return "", "", "", err
		}
	}

	dir := filepath.Join(s.uploadDir, "evidence", fmt.Sprintf("deal_%d", productID))
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", "", "", err
	}

	safeBase := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			return r
		}
		return '_'
	}, filepath.Base(fh.Filename))
	diskName := fmt.Sprintf("%d_%s", time.Now().UnixNano(), safeBase)
	destPath := filepath.Join(dir, diskName)

	dst, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return "", "", "", err
	}
	defer dst.Close()

	hasher := sha256.New()
	limited := io.LimitReader(src, maxEvidenceBytes+1)
	written, err := io.CopyBuffer(dst, io.TeeReader(limited, hasher), make([]byte, 32*1024))
	if err != nil {
		_ = os.Remove(destPath)
		return "", "", "", err
	}
	if written > maxEvidenceBytes {
		_ = os.Remove(destPath)
		return "", "", "", errors.New("evidence file exceeds 5 MB limit")
	}

	return destPath, safeBase, hex.EncodeToString(hasher.Sum(nil)), nil
}

// ResolveDownload locates an activity's evidence file after checking firm ownership and role.
func (s *DealEvidenceService) ResolveDownload(activityID, firmID uint, role string) (filePath, fileName string, err error) {
	var act models.DealActivity
	if err := s.db.First(&act, activityID).Error; err != nil {
		return "", "", err
	}
	if _, _, err := ledger.VerifyDealOwnership(s.db, act.ProductID, firmID, role, true); err != nil {
		return "", "", err
	}
	if act.EvidenceFilePath == "" {
		return "", "", gorm.ErrRecordNotFound
	}
	return act.EvidenceFilePath, act.EvidenceFileName, nil
}
