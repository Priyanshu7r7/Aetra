package handler

import (
	"net/http"

	"exim-backend/internal/service"
	"github.com/gin-gonic/gin"
)

type SchemaHandler struct {
	ruleEngine *service.RuleEngineService
}

func NewSchemaHandler(ruleEngine *service.RuleEngineService) *SchemaHandler {
	return &SchemaHandler{ruleEngine: ruleEngine}
}

// GetProductSchema returns the required dynamic UI schema and document checklist for an HS Code and Destination.
func (h *SchemaHandler) GetProductSchema(c *gin.Context) {
	hsCode := c.Query("hs_code")
	destination := c.Query("destination") // Optional

	if hsCode == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "hs_code query parameter is required"})
		return
	}

	requiredDocs, uiSchema, err := h.ruleEngine.GetComplianceMatrix(hsCode, destination)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load compliance matrix", "details": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"hs_code":            hsCode,
		"destination":        destination,
		"ui_schema":          uiSchema,
		"required_documents": requiredDocs,
	})
}
