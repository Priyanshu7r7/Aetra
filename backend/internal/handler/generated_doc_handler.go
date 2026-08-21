package handler

import (
	"fmt"
	"net/http"
	"os"
	"strings"

	"exim-backend/internal/models"
	"exim-backend/internal/service"
	"exim-backend/internal/worker"

	"github.com/gin-gonic/gin"
)

type GeneratedDocHandler struct {
	docService *service.GeneratedDocService
	taskClient *worker.TaskClient
}

func NewGeneratedDocHandler(s *service.GeneratedDocService, taskClient *worker.TaskClient) *GeneratedDocHandler {
	return &GeneratedDocHandler{
		docService: s,
		taskClient: taskClient,
	}
}

// Generate creates a new document for a deal.
// POST /api/leads/products/:id/generate/:docType
func (h *GeneratedDocHandler) Generate(c *gin.Context) {
	userID, _ := c.Get("user_id")

	var productID uint
	if _, err := fmt.Sscanf(c.Param("id"), "%d", &productID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	docType := c.Param("docType")
	if docType == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "doc type is required"})
		return
	}

	// Parse optional extra data from request body
	var extraData map[string]string
	c.ShouldBindJSON(&extraData) // Ignore error — body may be empty

	doc, err := h.docService.GenerateDocument(userID.(uint), productID, docType, extraData)
	if err != nil {
		if strings.HasPrefix(err.Error(), "COMPLIANCE_BLOCK:") {
			parts := strings.Split(err.Error(), ":")
			entityType := "UNKNOWN"
			if len(parts) >= 2 {
				entityType = parts[1]
			}
			c.JSON(http.StatusForbidden, gin.H{
				"error":      "compliance_blocked",
				"blocked_by": entityType,
				"result":     "MATCH",
				"message":    fmt.Sprintf("This document cannot be generated because %s has a confirmed sanctions match. A compliance override is required before generating Commercial Invoices or shipping documents.", entityType),
			})
			return
		}

		if valErrs, ok := err.(models.ValidationErrors); ok {
			c.JSON(http.StatusUnprocessableEntity, valErrs)
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, doc)
}

// List returns all generated documents for a deal.
// GET /api/leads/products/:id/generated
func (h *GeneratedDocHandler) List(c *gin.Context) {
	var productID uint
	if _, err := fmt.Sscanf(c.Param("id"), "%d", &productID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	docs, err := h.docService.GetDocuments(productID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, docs)
}

// GetOne returns a single generated document.
// GET /api/leads/products/generated/:docId
func (h *GeneratedDocHandler) GetOne(c *gin.Context) {
	var docID uint
	if _, err := fmt.Sscanf(c.Param("docId"), "%d", &docID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document id"})
		return
	}

	doc, err := h.docService.GetDocument(docID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "document not found"})
		return
	}

	c.JSON(http.StatusOK, doc)
}

// GetVersions returns all versions of a document.
// GET /api/leads/products/generated/:docId/versions
func (h *GeneratedDocHandler) GetVersions(c *gin.Context) {
	var docID uint
	if _, err := fmt.Sscanf(c.Param("docId"), "%d", &docID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document id"})
		return
	}

	versions, err := h.docService.GetDocumentVersions(docID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, versions)
}

// Delete removes a generated document.
// DELETE /api/leads/products/generated/:docId
func (h *GeneratedDocHandler) Delete(c *gin.Context) {
	var docID uint
	if _, err := fmt.Sscanf(c.Param("docId"), "%d", &docID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document id"})
		return
	}

	if err := h.docService.DeleteDocument(docID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "document deleted"})
}

// Finalize marks a document as final.
// PATCH /api/leads/products/generated/:docId/finalize
func (h *GeneratedDocHandler) Finalize(c *gin.Context) {
	var docID uint
	if _, err := fmt.Sscanf(c.Param("docId"), "%d", &docID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document id"})
		return
	}

	if err := h.docService.FinalizeDocument(docID); err != nil {
		if err.Error() == "document data is missing" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Document data is missing. Please re-generate the document before finalising."})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "document finalized"})
}

// DownloadPDF generates and returns the PDF for a document.
// GET /api/leads/products/generated/:docId/pdf
func (h *GeneratedDocHandler) DownloadPDF(c *gin.Context) {
	userID, _ := c.Get("user_id")

	var docID uint
	if _, err := fmt.Sscanf(c.Param("docId"), "%d", &docID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document id"})
		return
	}

	if h.taskClient.IsEnabled() {
		info, err := h.taskClient.EnqueueGeneratePDF(userID.(uint), docID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to queue job: " + err.Error()})
			return
		}
		c.JSON(http.StatusAccepted, gin.H{
			"status":  "processing",
			"job_id":  info.ID,
			"message": "Your document is generating in the background.",
		})
		return
	}

	pdfBytes, docNumber, err := h.docService.GeneratePDF(userID.(uint), docID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	fileName := docNumber
	if fileName == "" {
		fileName = fmt.Sprintf("document_%d", docID)
	}
	fileName = fileName + ".pdf"

	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, fileName))
	c.Data(http.StatusOK, "application/pdf", pdfBytes)
}

func isSmtpReady() bool {
	host := os.Getenv("SMTP_HOST")
	port := os.Getenv("SMTP_PORT")
	user := os.Getenv("SMTP_USER")
	pass := os.Getenv("SMTP_PASS")
	return host != "" && port != "" && user != "" && pass != ""
}

// SendEmail accepts the email form and relays to service
func (h *GeneratedDocHandler) SendEmail(c *gin.Context) {
	userID, _ := c.Get("user_id")

	var docID uint
	if _, err := fmt.Sscanf(c.Param("docId"), "%d", &docID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document id"})
		return
	}

	if !isSmtpReady() {
		downloadUrl := fmt.Sprintf("/api/leads/products/%s/generated/%d/pdf", c.Param("id"), docID)
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error":        "email_not_configured",
			"message":      "Email sending is not configured on this server. Please download the PDF and send manually.",
			"download_url": downloadUrl,
		})
		return
	}

	var req struct {
		To      string `json:"to"`
		CC      string `json:"cc"`
		Subject string `json:"subject"`
		Message string `json:"message"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}

	if err := h.docService.SendEmailDocument(userID.(uint), docID, req.To, req.CC, req.Subject, req.Message); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Email sent"})
}
