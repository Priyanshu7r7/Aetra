package handler

import (
	"net/http"
	"strconv"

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

func (h *ComplianceHandler) GetDealComplianceMatrix(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid deal ID"})
		return
	}

	matrix, err := h.complianceService.GetDealComplianceMatrix(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, matrix)
}

