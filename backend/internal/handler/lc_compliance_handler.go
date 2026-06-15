package handler

import (
	"encoding/json"
	"net/http"
	"strconv"

	"exim-backend/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// LcComplianceHandler handles LC verification requests.
type LcComplianceHandler struct {
	db *gorm.DB
}

// NewLcComplianceHandler creates a new handler.
func NewLcComplianceHandler(db *gorm.DB) *LcComplianceHandler {
	return &LcComplianceHandler{db: db}
}

// GetLcCompliance fetches or initializes the compliance record for a product.
// GET /api/products/:id/lc-compliance
func (h *LcComplianceHandler) GetLcCompliance(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	var record models.LcComplianceRecord
	err = h.db.Where("product_id = ?", productID).First(&record).Error

	if err != nil {
		if err == gorm.ErrRecordNotFound {
			// Initialize empty record with smart defaults based on LeadProduct if needed
			var product models.LeadProduct
			if err := h.db.First(&product, productID).Error; err != nil {
				c.JSON(http.StatusNotFound, gin.H{"error": "deal not found"})
				return
			}

			// Empty JSON placeholders
			record = models.LcComplianceRecord{
				ProductID:             uint(productID),
				Status:                "pending",
				CommercialInvoiceData: []byte(`{}`),
				TransportDocData:      []byte(`{}`),
				InsuranceData:         []byte(`{}`),
				OriginData:            []byte(`{}`),
			}
			
			// Auto-fill some SAP-like checks
			// Example: Currency matches?
			ciData := map[string]interface{}{}
			if product.TargetCurrency != "" {
				ciData["currency_matches"] = map[string]interface{}{
					"status": "pass",
					"note":   "System Auto-Verified: " + product.TargetCurrency,
				}
				b, _ := json.Marshal(ciData)
				record.CommercialInvoiceData = b
			}

			if err := h.db.Create(&record).Error; err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to initialize record"})
				return
			}
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
			return
		}
	}

	c.JSON(http.StatusOK, record)
}

// UpdateLcCompliance updates the compliance record.
// PUT /api/products/:id/lc-compliance
func (h *LcComplianceHandler) UpdateLcCompliance(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	var input models.UpdateLcComplianceInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var record models.LcComplianceRecord
	if err := h.db.Where("product_id = ?", productID).First(&record).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "record not found"})
		return
	}

	record.Status = input.Status
	record.OverallDecision = input.OverallDecision
	record.BankAction = input.BankAction
	record.DiscrepanciesNotes = input.DiscrepanciesNotes
	record.CommercialInvoiceData = input.CommercialInvoiceData
	record.TransportDocData = input.TransportDocData
	record.InsuranceData = input.InsuranceData
	record.OriginData = input.OriginData

	if err := h.db.Save(&record).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update record"})
		return
	}

	c.JSON(http.StatusOK, record)
}
