package handler

import (
	"fmt"
	"net/http"

	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
)

type GeneratedDocHandler struct {
	docService *service.GeneratedDocService
}

func NewGeneratedDocHandler(s *service.GeneratedDocService) *GeneratedDocHandler {
	return &GeneratedDocHandler{docService: s}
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
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "document finalized"})
}
