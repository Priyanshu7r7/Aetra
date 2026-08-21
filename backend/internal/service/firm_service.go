package service

import (
	"fmt"
	"io"
	"path/filepath"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"exim-backend/internal/utils"
)

type FirmService struct {
	firmRepo  *repository.FirmRepository
	r2Service *R2Service
}

func NewFirmService(r *repository.FirmRepository, r2Service *R2Service) *FirmService {
	return &FirmService{firmRepo: r, r2Service: r2Service}
}

// GetProfile returns the firm profile for the given user.
func (s *FirmService) GetProfile(userID uint) (*models.FirmProfile, error) {
	return s.firmRepo.FindByUserID(userID)
}

// SaveProfile creates or updates the firm profile.
func (s *FirmService) SaveProfile(profile *models.FirmProfile) error {
	return s.firmRepo.Upsert(profile)
}

// SaveUploadedFile optimizes an uploaded image and streams it to Cloudflare R2.
func (s *FirmService) SaveUploadedFile(userID uint, fileType string, reader io.Reader, originalName string) (string, error) {
	// 1. Optimize image (Resize to 800px max, compress to JPEG)
	optimizedBuf, err := utils.OptimizeImage(reader, originalName, 800)
	if err != nil {
		return "", fmt.Errorf("failed to optimize image: %w", err)
	}

	// 2. Generate unique R2 key
	ext := filepath.Ext(originalName)
	if ext == "" {
		ext = ".jpg" // default to jpg if unknown since we encode to jpeg usually
	}
	
	var r2Key string
	if fileType == "logo" {
		r2Key = fmt.Sprintf("logos/%d_logo%s", userID, ext)
	} else {
		r2Key = fmt.Sprintf("firm/%d/%s_%d%s", userID, fileType, time.Now().Unix(), ext)
	}

	// 3. Upload to R2
	publicURL, err := s.r2Service.UploadFile(r2Key, optimizedBuf, "image/jpeg")
	if err != nil {
		return "", fmt.Errorf("failed to upload to R2: %w", err)
	}

	// 4. Update the path in the database
	column := "company_stamp_path"
	if fileType == "signature" {
		column = "signature_path"
	} else if fileType == "logo" {
		column = "company_logo_path"
	}

	if err := s.firmRepo.UpdateFilePath(userID, column, publicURL); err != nil {
		return "", fmt.Errorf("failed to update file path: %w", err)
	}

	return publicURL, nil
}
