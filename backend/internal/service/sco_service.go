package service

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"
)

// SCOService contains business logic for SCO operations.
type SCOService struct {
	repo      *repository.SCORepository
	leadRepo  *repository.LeadRepository
	uploadDir string
}

// NewSCOService creates a new SCOService.
func NewSCOService(repo *repository.SCORepository, leadRepo *repository.LeadRepository, uploadDir string) *SCOService {
	return &SCOService{repo: repo, leadRepo: leadRepo, uploadDir: uploadDir}
}

// GetUploadDir returns the configured upload directory.
func (s *SCOService) GetUploadDir() string {
	return s.uploadDir
}

// EnsureUploadDir ensures the upload directory exists.
func (s *SCOService) EnsureUploadDir() error {
	return os.MkdirAll(s.uploadDir, os.ModePerm)
}

// BuildFilePath returns the full path for a given filename.
func (s *SCOService) BuildFilePath(filename string) string {
	return filepath.Join(s.uploadDir, filename)
}

// CreateSCORecord validates inputs and persists an SCO record.
func (s *SCOService) CreateSCORecord(firmID uint, leadID uint, price float64, timelineDays int, filePath string) (*models.SCO, error) {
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
	if filePath == "" {
		return nil, errors.New("file path is required")
	}

	sco := &models.SCO{
		LeadID:       leadID,
		Price:        price,
		TimelineDays: timelineDays,
		FileURL:      "/" + filePath,
	}
	if err := s.repo.Create(sco); err != nil {
		return nil, fmt.Errorf("failed to save SCO record: %w", err)
	}

	return sco, nil
}
