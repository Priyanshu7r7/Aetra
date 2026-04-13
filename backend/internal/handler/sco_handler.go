package handler

import (
	"net/http"
	"strconv"

	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
)

// SCOHandler handles HTTP requests for SCO operations.
type SCOHandler struct {
	service *service.SCOService
}

// NewSCOHandler creates a new SCOHandler.
func NewSCOHandler(s *service.SCOService) *SCOHandler {
	return &SCOHandler{service: s}
}

// Upload handles POST /api/leads/:id/sco
func (h *SCOHandler) Upload(c *gin.Context) {
	leadID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}

	price, err := strconv.ParseFloat(c.PostForm("price"), 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid price"})
		return
	}

	timeline, err := strconv.Atoi(c.PostForm("timelineDays"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid timelineDays"})
		return
	}

	file, err := c.FormFile("scoFile")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file is required"})
		return
	}

	// Ensure upload directory exists
	if err := h.service.EnsureUploadDir(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not prepare upload directory"})
		return
	}

	// Save the file to disk (Gin-specific operation stays in handler)
	filePath := h.service.BuildFilePath(file.Filename)
	if err := c.SaveUploadedFile(file, filePath); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not save file"})
		return
	}

	// Determine firmID to prevent cross-tenant operations
	firmIDVal, exists := c.Get("firm_id")
	var firmID uint
	if exists {
		firmID = firmIDVal.(uint)
	} else {
		userIDVal, _ := c.Get("user_id")
		firmID = userIDVal.(uint)
	}

	// Delegate business logic to service
	sco, err := h.service.CreateSCORecord(firmID, uint(leadID), price, timeline, filePath)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, sco)
}
