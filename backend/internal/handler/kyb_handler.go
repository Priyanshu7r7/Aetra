package handler

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type KybHandler struct {
	db       *gorm.DB
	identity *service.KybIdentityService
	docs     *service.KybDocumentService
}

func NewKybHandler(db *gorm.DB, uploadDir string) *KybHandler {
	return &KybHandler{
		db:       db,
		identity: service.NewKybIdentityService(),
		docs:     service.NewKybDocumentService(db, uploadDir),
	}
}

func (h *KybHandler) verifyLeadOwnership(c *gin.Context, leadID uint) (*models.Lead, bool) {
	var lead models.Lead
	if err := h.db.First(&lead, leadID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Lead not found"})
		return nil, false
	}
	role := c.GetString("role")
	if role == "buyer" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		return nil, false
	}
	if role != "super_admin" {
		if lead.FirmID != getTargetFirmID(c) {
			c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
			return nil, false
		}
	}
	return &lead, true
}

func (h *KybHandler) resolveActorName(userID uint) string {
	var u models.User
	if err := h.db.Select("name, email").First(&u, userID).Error; err == nil {
		if strings.TrimSpace(u.Name) != "" {
			return u.Name
		}
		if strings.TrimSpace(u.Email) != "" {
			return u.Email
		}
	}
	return fmt.Sprintf("User #%d", userID)
}

// GetLeadKYB — GET /api/compliance/lead/:leadId/kyb
func (h *KybHandler) GetLeadKYB(c *gin.Context) {
	leadID, err := strconv.ParseUint(c.Param("leadId"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid lead ID"})
		return
	}
	if _, ok := h.verifyLeadOwnership(c, uint(leadID)); !ok {
		return
	}

	assessment, err := h.identity.EvaluateAndPersist(h.db, uint(leadID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to evaluate contact KYB"})
		return
	}

	docs, err := h.docs.ListByLead(uint(leadID))
	if err != nil {
		docs = []models.LeadKybDocument{}
	}

	var history []models.SanctionsScreeningLog
	h.db.Where("lead_id = ?", leadID).Order("screened_at DESC").Limit(15).Find(&history)

	c.JSON(http.StatusOK, gin.H{
		"assessment": assessment,
		"documents":  docs,
		"history":    history,
	})
}

// UploadKybDocument — POST /api/compliance/lead/:leadId/kyb/documents
func (h *KybHandler) UploadKybDocument(c *gin.Context) {
	leadID, err := strconv.ParseUint(c.Param("leadId"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid lead ID"})
		return
	}
	lead, ok := h.verifyLeadOwnership(c, uint(leadID))
	if !ok {
		return
	}

	docType := c.PostForm("doc_type")
	notes := c.PostForm("notes")
	expiresAtStr := strings.TrimSpace(c.PostForm("expires_at"))

	var expiresAt *time.Time
	if expiresAtStr != "" {
		if parsed, err := time.Parse(time.RFC3339, expiresAtStr); err == nil {
			expiresAt = &parsed
		} else if parsedDate, err := time.Parse("2006-01-02", expiresAtStr); err == nil {
			expiresAt = &parsedDate
		}
	}

	fileHeader, err := c.FormFile("document")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "document file is required"})
		return
	}
	src, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unable to open uploaded file"})
		return
	}
	defer src.Close()

	doc, err := h.docs.Upload(*lead, docType, fileHeader.Filename, notes, expiresAt, src)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, doc)
}

// VerifyKybDocument — POST /api/compliance/lead/kyb/documents/:docId/verify
func (h *KybHandler) VerifyKybDocument(c *gin.Context) {
	docID, err := strconv.ParseUint(c.Param("docId"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid document ID"})
		return
	}
	doc, err := h.docs.GetByID(uint(docID))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "KYB document not found"})
		return
	}
	if _, ok := h.verifyLeadOwnership(c, doc.LeadID); !ok {
		return
	}

	var input struct {
		Verified *bool  `json:"verified"`
		Notes    string `json:"notes"`
	}
	_ = c.ShouldBindJSON(&input)
	verified := true
	if input.Verified != nil {
		verified = *input.Verified
	}

	userIDVal, _ := c.Get("user_id")
	uID, _ := userIDVal.(uint)
	actorName := h.resolveActorName(uID)

	updated, err := h.docs.Verify(doc.ID, uID, actorName, verified, input.Notes)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update verification status"})
		return
	}
	c.JSON(http.StatusOK, updated)
}

// DeleteKybDocument — DELETE /api/compliance/lead/kyb/documents/:docId
func (h *KybHandler) DeleteKybDocument(c *gin.Context) {
	docID, err := strconv.ParseUint(c.Param("docId"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid document ID"})
		return
	}
	doc, err := h.docs.GetByID(uint(docID))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "KYB document not found"})
		return
	}
	if _, ok := h.verifyLeadOwnership(c, doc.LeadID); !ok {
		return
	}
	if err := h.docs.Delete(doc.ID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete KYB document"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

// DownloadKybDocument — GET /api/compliance/lead/kyb/documents/:docId/download
func (h *KybHandler) DownloadKybDocument(c *gin.Context) {
	docID, err := strconv.ParseUint(c.Param("docId"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid document ID"})
		return
	}
	doc, err := h.docs.GetByID(uint(docID))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "KYB document not found"})
		return
	}
	if _, ok := h.verifyLeadOwnership(c, doc.LeadID); !ok {
		return
	}
	fullPath := h.docs.ResolveDiskPath(doc)
	if _, err := os.Stat(fullPath); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "File not found on disk"})
		return
	}
	c.FileAttachment(fullPath, doc.FileName)
}

// GetLeadHistory — GET /api/compliance/lead/:leadId/history
func (h *KybHandler) GetLeadHistory(c *gin.Context) {
	leadID, err := strconv.ParseUint(c.Param("leadId"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid lead ID"})
		return
	}
	if _, ok := h.verifyLeadOwnership(c, uint(leadID)); !ok {
		return
	}

	var logs []models.SanctionsScreeningLog
	h.db.Where("lead_id = ?", leadID).Order("screened_at DESC").Limit(50).Find(&logs)

	c.JSON(http.StatusOK, logs)
}
