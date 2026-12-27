package handler

import (
	"net/http"
	"strconv"

	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
)

type DealHealthHandler struct {
	service *service.LeadService
}

func NewDealHealthHandler(s *service.LeadService) *DealHealthHandler {
	return &DealHealthHandler{service: s}
}

// GetProductHealth returns the health score and breakdown for a deal.
// GET /api/leads/products/:id/health
func (h *DealHealthHandler) GetProductHealth(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	analysis := h.service.AnalyzeDealHealth(uint(productID))
	c.JSON(http.StatusOK, analysis)
}

// GetDocumentReadiness handles GET /api/leads/products/:id/readiness/:docType
func (h *DealHealthHandler) GetDocumentReadiness(c *gin.Context) {
	rh := NewReadinessHandler(h.service.DB())
	rh.GetDocumentReadiness(c)
}
