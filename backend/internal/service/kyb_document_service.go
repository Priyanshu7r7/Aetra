package service

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"exim-backend/internal/models"

	"gorm.io/gorm"
)

var validKybDocTypes = map[string]bool{
	"trade_license":    true,
	"tax_registration": true,
	"ubo_declaration":  true,
	"bank_reference":   true,
}

var allowedKybExts = map[string]bool{
	".pdf":  true,
	".png":  true,
	".jpg":  true,
	".jpeg": true,
}

// KybDocumentService manages Contact-level KYB document proofs stored securely per firm/lead.
type KybDocumentService struct {
	db        *gorm.DB
	uploadDir string
}

func NewKybDocumentService(db *gorm.DB, uploadDir string) *KybDocumentService {
	if strings.TrimSpace(uploadDir) == "" {
		uploadDir = "./uploads"
	}
	return &KybDocumentService{db: db, uploadDir: uploadDir}
}

func IsValidKybDocType(docType string) bool {
	return validKybDocTypes[strings.ToLower(strings.TrimSpace(docType))]
}

func (s *KybDocumentService) ListByLead(leadID uint) ([]models.LeadKybDocument, error) {
	var docs []models.LeadKybDocument
	err := s.db.Where("lead_id = ? AND deleted_at IS NULL", leadID).Order("created_at DESC").Find(&docs).Error
	return docs, err
}

func (s *KybDocumentService) GetByID(docID uint) (*models.LeadKybDocument, error) {
	var doc models.LeadKybDocument
	if err := s.db.First(&doc, docID).Error; err != nil {
		return nil, err
	}
	return &doc, nil
}

func (s *KybDocumentService) Upload(
	lead models.Lead,
	docType string,
	originalFilename string,
	notes string,
	expiresAt *time.Time,
	src io.Reader,
) (*models.LeadKybDocument, error) {
	cleanType := strings.ToLower(strings.TrimSpace(docType))
	if !IsValidKybDocType(cleanType) {
		return nil, fmt.Errorf("invalid doc_type %q; allowed: trade_license, tax_registration, ubo_declaration, bank_reference", docType)
	}

	ext := strings.ToLower(filepath.Ext(originalFilename))
	if !allowedKybExts[ext] {
		return nil, fmt.Errorf("unsupported file type %q; allowed: .pdf, .png, .jpg, .jpeg", ext)
	}

	relDir := filepath.Join("kyb", fmt.Sprintf("lead_%d", lead.ID))
	fullDir := filepath.Join(s.uploadDir, relDir)
	if err := os.MkdirAll(fullDir, 0o755); err != nil {
		return nil, fmt.Errorf("failed to create KYB storage directory: %w", err)
	}

	safeName := fmt.Sprintf("%s_%d%s", cleanType, time.Now().UnixNano(), ext)
	destPath := filepath.Join(fullDir, safeName)
	dst, err := os.Create(destPath)
	if err != nil {
		return nil, fmt.Errorf("failed to create KYB file: %w", err)
	}
	defer dst.Close()

	if _, err := io.Copy(dst, src); err != nil {
		return nil, fmt.Errorf("failed to write KYB file: %w", err)
	}

	doc := &models.LeadKybDocument{
		LeadID:    lead.ID,
		FirmID:    lead.FirmID,
		DocType:   cleanType,
		FileName:  filepath.Base(originalFilename),
		FilePath:  filepath.ToSlash(filepath.Join(relDir, safeName)),
		ExpiresAt: expiresAt,
		Notes:     strings.TrimSpace(notes),
	}
	if err := s.db.Create(doc).Error; err != nil {
		return nil, err
	}
	return doc, nil
}

func (s *KybDocumentService) Verify(docID uint, verifierUserID uint, verifierName string, verified bool, notes string) (*models.LeadKybDocument, error) {
	var doc models.LeadKybDocument
	if err := s.db.First(&doc, docID).Error; err != nil {
		return nil, err
	}

	now := time.Now()
	updates := map[string]interface{}{
		"is_verified": verified,
	}
	if verified {
		updates["verified_by_user_id"] = verifierUserID
		updates["verified_by_name"] = verifierName
		updates["verified_at"] = now
	} else {
		updates["verified_by_user_id"] = nil
		updates["verified_by_name"] = ""
		updates["verified_at"] = nil
	}
	if strings.TrimSpace(notes) != "" {
		updates["notes"] = strings.TrimSpace(notes)
	}

	if err := s.db.Model(&models.LeadKybDocument{}).Where("id = ?", docID).Updates(updates).Error; err != nil {
		return nil, err
	}
	if err := s.db.First(&doc, docID).Error; err != nil {
		return nil, err
	}
	return &doc, nil
}

func (s *KybDocumentService) Delete(docID uint) error {
	var doc models.LeadKybDocument
	if err := s.db.First(&doc, docID).Error; err != nil {
		return err
	}
	if doc.FilePath != "" {
		_ = os.Remove(filepath.Join(s.uploadDir, filepath.FromSlash(doc.FilePath)))
	}
	return s.db.Delete(&doc).Error
}

func (s *KybDocumentService) ResolveDiskPath(doc *models.LeadKybDocument) string {
	return filepath.Join(s.uploadDir, filepath.FromSlash(doc.FilePath))
}
