package handler

import (
	"net/http"

	"exim-backend/internal/dto"
	"exim-backend/internal/models"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
)

type FirmHandler struct {
	firmService *service.FirmService
}

func NewFirmHandler(s *service.FirmService) *FirmHandler {
	return &FirmHandler{firmService: s}
}

// GetProfile returns the authenticated user's firm profile.
func (h *FirmHandler) GetProfile(c *gin.Context) {
	userID, _ := c.Get("user_id")

	profile, err := h.firmService.GetProfile(userID.(uint))
	if err != nil {
		// No profile yet — return empty object so the frontend knows to show the setup form
		c.JSON(http.StatusOK, gin.H{})
		return
	}

	c.JSON(http.StatusOK, dto.ToFirmProfileDTO(profile))
}

// SaveProfile creates or updates the firm profile.
func (h *FirmHandler) SaveProfile(c *gin.Context) {
	userID, _ := c.Get("user_id")

	var input models.FirmProfile
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	input.UserID = userID.(uint)

	if err := h.firmService.SaveProfile(&input); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save firm profile"})
		return
	}

	c.JSON(http.StatusOK, dto.ToFirmProfileDTO(&input))
}

// UploadStamp handles company stamp image upload.
func (h *FirmHandler) UploadStamp(c *gin.Context) {
	h.handleFileUpload(c, "stamp")
}

// UploadSignature handles digital signature image upload.
func (h *FirmHandler) UploadSignature(c *gin.Context) {
	h.handleFileUpload(c, "signature")
}

// UploadLogo handles company logo image upload.
func (h *FirmHandler) UploadLogo(c *gin.Context) {
	h.handleFileUpload(c, "logo")
}

// handleFileUpload is a shared helper for stamp and signature uploads.
func (h *FirmHandler) handleFileUpload(c *gin.Context, fileType string) {
	userID, _ := c.Get("user_id")

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file is required"})
		return
	}
	defer file.Close()

	path, err := h.firmService.SaveUploadedFile(userID.(uint), fileType, file, header.Filename)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"path": path})
}
