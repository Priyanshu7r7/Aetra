package service

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

const maxAnnexPDFBytes = 25 << 20 // 25 MB safety limit

// MergePDFBytes concatenates two or more PDF byte slices in pure Go via pdfcpu, preserving original vector signatures & stamps.
func MergePDFBytes(parts ...[]byte) ([]byte, error) {
	readers := make([]io.ReadSeeker, 0, len(parts))
	var single []byte
	for _, p := range parts {
		if len(p) > 0 {
			readers = append(readers, bytes.NewReader(p))
			single = p
		}
	}
	if len(readers) == 0 {
		return nil, fmt.Errorf("no PDF content supplied to merge")
	}
	if len(readers) == 1 {
		return single, nil
	}

	var out bytes.Buffer
	if err := api.MergeRaw(context.Background(), readers, &out, false, nil); err != nil {
		return nil, fmt.Errorf("pdfcpu merge failed: %w", err)
	}
	return out.Bytes(), nil
}

// ReadStoredFileBytes reads a stored vault attachment either from local disk (/uploads/...) or HTTPS URL.
func ReadStoredFileBytes(filePath string) ([]byte, error) {
	p := strings.TrimSpace(filePath)
	if p == "" {
		return nil, fmt.Errorf("empty stored file path")
	}

	if strings.HasPrefix(p, "https://") || strings.HasPrefix(p, "http://") {
		client := &http.Client{Timeout: 15 * time.Second}
		resp, err := client.Get(p)
		if err != nil {
			return nil, fmt.Errorf("failed fetching remote annex: %w", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("remote annex returned HTTP %d", resp.StatusCode)
		}
		return io.ReadAll(io.LimitReader(resp.Body, maxAnnexPDFBytes))
	}

	// Local storage path saved by R2 fallback is typically "/uploads/..." relative to backend working dir
	candidates := []string{p, strings.TrimPrefix(p, "/")}
	for _, cand := range candidates {
		clean := filepath.Clean(cand)
		if info, err := os.Stat(clean); err == nil && !info.IsDir() && info.Size() <= maxAnnexPDFBytes {
			return os.ReadFile(clean)
		}
	}
	return nil, fmt.Errorf("stored file not found at %q", filePath)
}

// MergeAnnexPDFIfPresent appends an uploaded PDF annex onto the generated PDF bytes cleanly.
func MergeAnnexPDFIfPresent(mainPDF []byte, annexFilePath string) ([]byte, bool) {
	if len(mainPDF) == 0 || !strings.HasSuffix(strings.ToLower(strings.TrimSpace(annexFilePath)), ".pdf") {
		return mainPDF, false
	}
	annexBytes, err := ReadStoredFileBytes(annexFilePath)
	if err != nil || len(annexBytes) == 0 {
		return mainPDF, false
	}
	merged, err := MergePDFBytes(mainPDF, annexBytes)
	if err != nil {
		return mainPDF, false
	}
	return merged, true
}
