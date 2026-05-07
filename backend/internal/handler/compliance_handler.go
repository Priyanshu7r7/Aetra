package handler

import (
	"net/http"

	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
)

type ComplianceHandler struct {
	complianceService *service.ComplianceService
}

func NewComplianceHandler(complianceService *service.ComplianceService) *ComplianceHandler {
	return &ComplianceHandler{
		complianceService: complianceService,
	}
}

func (h *ComplianceHandler) GetRules(c *gin.Context) {
	origin := c.Query("origin_country")
	destination := c.Query("destination_country")

	if origin == "" || destination == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Both origin_country and destination_country query parameters are required."})
		return
	}

	result := h.complianceService.GetComplianceRule(origin, destination)
	c.JSON(http.StatusOK, result)
}
