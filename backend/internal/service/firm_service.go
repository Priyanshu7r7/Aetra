package service

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"
)

type FirmService struct {
	firmRepo  *repository.FirmRepository
	uploadDir string
}

func NewFirmService(r *repository.FirmRepository, uploadDir string) *FirmService {
	return &FirmService{firmRepo: r, uploadDir: uploadDir}
}

// GetProfile returns the firm profile for the given user.
func (s *FirmService) GetProfile(userID uint) (*models.FirmProfile, error) {
	return s.firmRepo.FindByUserID(userID)
}

// SaveProfile creates or updates the firm profile.
func (s *FirmService) SaveProfile(profile *models.FirmProfile) error {
	return s.firmRepo.Upsert(profile)
}

// SaveUploadedFile saves an uploaded file (stamp or signature) to disk and updates the DB.
func (s *FirmService) SaveUploadedFile(userID uint, fileType string, reader io.Reader, originalName string) (string, error) {
	// Ensure the firm-specific upload directory exists
	dir := filepath.Join(s.uploadDir, "firm", fmt.Sprintf("%d", userID))
	if err := os.MkdirAll(dir, os.ModePerm); err != nil {
		return "", fmt.Errorf("failed to create upload directory: %w", err)
	}

	// Generate a unique filename
	ext := filepath.Ext(originalName)
	filename := fmt.Sprintf("%s_%d%s", fileType, time.Now().Unix(), ext)
	fullPath := filepath.Join(dir, filename)

	// Write the file
	dst, err := os.Create(fullPath)
	if err != nil {
		return "", fmt.Errorf("failed to create file: %w", err)
	}
	defer dst.Close()

	if _, err := io.Copy(dst, reader); err != nil {
		return "", fmt.Errorf("failed to write file: %w", err)
	}

	// Determine DB column to update
	column := "company_stamp_path"
	if fileType == "signature" {
		column = "signature_path"
	}

	// Update the path in the database
	relativePath := filepath.Join("uploads", "firm", fmt.Sprintf("%d", userID), filename)
	if err := s.firmRepo.UpdateFilePath(userID, column, relativePath); err != nil {
		return "", fmt.Errorf("failed to update file path: %w", err)
	}

	return relativePath, nil
}
