package service

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"
)

// SCOService contains business logic for SCO operations.
type SCOService struct {
	repo      *repository.SCORepository
	leadRepo  *repository.LeadRepository
	r2Service *R2Service
}

// NewSCOService creates a new SCOService.
func NewSCOService(repo *repository.SCORepository, leadRepo *repository.LeadRepository, r2Service *R2Service) *SCOService {
	return &SCOService{repo: repo, leadRepo: leadRepo, r2Service: r2Service}
}

// UploadAndCreateSCORecord streams a file to R2 and creates the record.
func (s *SCOService) UploadAndCreateSCORecord(firmID uint, leadID uint, price float64, timelineDays int, file io.Reader, filename string) (*models.SCO, error) {
	// Validate lead exists
	if _, err := s.leadRepo.FindByID(firmID, leadID); err != nil {
		return nil, fmt.Errorf("lead with ID %d not found", leadID)
	}

	// Business validations
	if price <= 0 {
		return nil, errors.New("price must be greater than zero")
	}
	if timelineDays <= 0 {
		return nil, errors.New("timeline must be greater than zero")
	}
	if filename == "" {
		return nil, errors.New("file name is required")
	}

	// 2. Stream to R2
	ext := filepath.Ext(filename)
	r2Key := fmt.Sprintf("sco/firm_%d/lead_%d_%d%s", firmID, leadID, time.Now().Unix(), ext)
	
	// Assuming SCOs might be PDFs mostly, we set content type generically
	contentType := "application/pdf"
	if ext == ".jpg" || ext == ".jpeg" {
		contentType = "image/jpeg"
	} else if ext == ".png" {
		contentType = "image/png"
	}
	
	publicURL, err := s.r2Service.UploadFile(r2Key, file, contentType)
	if err != nil {
		return nil, fmt.Errorf("failed to upload SCO file to R2: %w", err)
	}

	sco := &models.SCO{
		LeadID:       leadID,
		Price:        price,
		TimelineDays: timelineDays,
		FileURL:      publicURL,
	}
	if err := s.repo.Create(sco); err != nil {
		return nil, fmt.Errorf("failed to save SCO record: %w", err)
	}

	return sco, nil
}
