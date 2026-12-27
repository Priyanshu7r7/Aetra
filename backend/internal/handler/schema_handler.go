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

// GetProductSchema returns the required dynamic UI schema and document checklist for an HS Code, Origin, Dispatch, and Destination.
func (h *SchemaHandler) GetProductSchema(c *gin.Context) {
	hsCode := c.Query("hs_code")
	origin := c.Query("origin")           // Manufacturing Origin (e.g., "IN", "US")
	dispatch := c.Query("dispatch")       // Optional Physical Dispatch / Shipped-From country
	destination := c.Query("destination") // Optional (e.g., "BE", "AE", "US")

	if hsCode == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "hs_code query parameter is required"})
		return
	}

	requiredDocs, uiSchema, err := h.ruleEngine.GetComplianceMatrixWithCorridor(hsCode, origin, dispatch, destination)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load compliance matrix", "details": err.Error()})
		return
	}

	firmID := getTargetFirmID(c)
	firmDefaults := h.ruleEngine.ResolveFirmDefaults(firmID, uiSchema)
	firmCountry := h.ruleEngine.ResolveFirmCountry(firmID)

	c.JSON(http.StatusOK, gin.H{
		"hs_code":            hsCode,
		"origin":             origin,
		"dispatch":           dispatch,
		"destination":        destination,
		"firm_country":       firmCountry,
		"ui_schema":          uiSchema,
		"firm_defaults":      firmDefaults,
		"required_documents": requiredDocs,
	})
}

// GetSectorLicenses returns localized exporter sector license options across all HS chapters for a country.
func (h *SchemaHandler) GetSectorLicenses(c *gin.Context) {
	country := c.Query("country")
	catalog := h.ruleEngine.GetSectorLicenseCatalog(country)
	c.JSON(http.StatusOK, gin.H{
		"country":  country,
		"licenses": catalog,
	})
}
