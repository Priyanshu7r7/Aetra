package handler

import (
	"fmt"
	"net/http"
	"strconv"

	"exim-backend/internal/models"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ReadinessHandler provides consolidated document readiness endpoints
type ReadinessHandler struct {
	db *gorm.DB
}

// NewReadinessHandler creates a new ReadinessHandler
func NewReadinessHandler(db *gorm.DB) *ReadinessHandler {
	return &ReadinessHandler{db: db}
}

func (h *ReadinessHandler) resolveContext(c *gin.Context, productID uint) (*models.LeadProduct, *models.Lead, *models.FirmProfile, *models.Shipment, error) {
	var product models.LeadProduct
	if err := h.db.Preload("LcComplianceRecord").First(&product, productID).Error; err != nil {
		return nil, nil, nil, nil, fmt.Errorf("product not found: %w", err)
	}

	var lead models.Lead
	if err := h.db.First(&lead, product.LeadID).Error; err != nil {
		return nil, nil, nil, nil, fmt.Errorf("lead not found: %w", err)
	}

	var firm models.FirmProfile
	scopeID := lead.FirmID
	if scopeID == 0 {
		scopeID = getTargetFirmID(c)
	}

	if err := h.db.Where("user_id = ?", scopeID).First(&firm).Error; err != nil {
		h.db.Where("id = ?", scopeID).First(&firm)
	}

	var shipment *models.Shipment
	hasExplicitShipment := false
	if shipmentIDStr := c.Query("shipmentId"); shipmentIDStr != "" && shipmentIDStr != "null" && shipmentIDStr != "undefined" {
		hasExplicitShipment = true
		if shipmentID, err := strconv.ParseUint(shipmentIDStr, 10, 32); err == nil && shipmentID > 0 {
			var s models.Shipment
			if h.db.Preload("Containers").Preload("LineItems").Where("id = ? AND product_id = ?", shipmentID, productID).First(&s).Error == nil {
				shipment = &s
			}
		}
	}

	if hasExplicitShipment {
		if shipment == nil {
			// Explicit shipment was requested but does not exist or belong to this product:
			// Fail-closed with an empty consignment context (zero-fallback to product)
			shipment = &models.Shipment{ProductID: &productID}
		}
	} else {
		// No shipment explicitly passed via query param:
		var shipments []models.Shipment
		if h.db.Preload("Containers").Preload("LineItems").Where("product_id = ?", productID).Find(&shipments).Error == nil {
			if len(shipments) == 1 {
				// Single shipment deal: default to the single active shipment
				shipment = &shipments[0]
			} else if len(shipments) > 1 {
				// Multi-shipment deal without selecting a shipment:
				// Consignment documents fail-closed (require explicit shipment selection)
				shipment = &models.Shipment{ProductID: &productID}
			}
			// When len(shipments) == 0, shipment remains nil for legacy non-shipment deals
		}
	}

	return &product, &lead, &firm, shipment, nil
}

// GetDocumentReadiness handles GET /api/leads/products/:id/readiness/:docType
func (h *ReadinessHandler) GetDocumentReadiness(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}
	docType := c.Param("docType")

	product, lead, firm, shipment, err := h.resolveContext(c, uint(productID))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	report := service.GetDocumentReadiness(docType, *product, *lead, *firm, shipment)
	c.JSON(http.StatusOK, report)
}

// GetBatchReadiness handles GET /api/leads/products/:id/readiness
// Evaluates all 20 canonical documents for the deal/consignment in a single DB roundtrip
func (h *ReadinessHandler) GetBatchReadiness(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	product, lead, firm, shipment, err := h.resolveContext(c, uint(productID))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	reports := service.GetBatchDocumentReadiness(*product, *lead, *firm, shipment)
	c.JSON(http.StatusOK, reports)
}
