package handler

import (
	"net/http"
	"strconv"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// IndiaHandler handles all India-specific compliance endpoints.
// Every method in this handler starts with a firm_country check and returns
// HTTP 403 if the firm is not an Indian exporter — making the entire feature
// invisible and inaccessible to non-IN firms.
type IndiaHandler struct {
	db       *gorm.DB
	firmRepo *repository.FirmRepository
}

func NewIndiaHandler(db *gorm.DB, firmRepo *repository.FirmRepository) *IndiaHandler {
	return &IndiaHandler{db: db, firmRepo: firmRepo}
}

// requireINFirm checks firm_country and returns false (after writing 403) if not "IN".
func (h *IndiaHandler) requireINFirm(c *gin.Context) bool {
	userID, _ := c.Get("user_id")
	profile, err := h.firmRepo.FindByUserID(userID.(uint))
	if err != nil || profile == nil || profile.FirmCountry != "IN" {
		c.JSON(http.StatusForbidden, gin.H{"error": "this feature is not available for your region"})
		return false
	}
	return true
}

// MarkPaymentReceived sets payment_received_at to now, advances deal to stage 8,
// and creates a system activity log. Only accessible to IN firms.
// POST /api/india/products/:id/mark-payment
func (h *IndiaHandler) MarkPaymentReceived(c *gin.Context) {
	if !h.requireINFirm(c) {
		return
	}

	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	now := time.Now()

	// Update the deal: set payment_received_at, advance to stage 8
	result := h.db.Model(&models.LeadProduct{}).
		Where("id = ?", uint(productID)).
		Updates(map[string]interface{}{
			"payment_received_at": now,
			"pipeline_stage":      8,
		})
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": result.Error.Error()})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "deal not found"})
		return
	}

	// Auto-create system activity log
	stageID := uint(8)
	activity := models.DealActivity{
		ProductID:    uint(productID),
		StageID:      stageID,
		Platform:     "System",
		ActivityType: "System",
		Summary:      "Payment received and confirmed. Deal advanced to PAID.",
		OccurredAt:   &now,
	}
	h.db.Create(&activity)

	c.JSON(http.StatusOK, gin.H{
		"payment_received_at": now.Format(time.RFC3339),
		"pipeline_stage":      8,
	})
}

// MarkEbrcFiled sets ebrc_filed = true and ebrc_filed_at = today for a deal.
// Only accessible to IN firms.
// POST /api/india/products/:id/mark-ebrc
func (h *IndiaHandler) MarkEbrcFiled(c *gin.Context) {
	if !h.requireINFirm(c) {
		return
	}

	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	now := time.Now()

	result := h.db.Model(&models.LeadProduct{}).
		Where("id = ?", uint(productID)).
		Updates(map[string]interface{}{
			"ebrc_filed":    true,
			"ebrc_filed_at": now,
		})
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": result.Error.Error()})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "deal not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"ebrc_filed": true, "ebrc_filed_at": now.Format(time.RFC3339)})
}

// getTargetFirmID mirrors the logic in lead_handler to resolve firm_id from JWT context.
func getIndiaFirmID(c *gin.Context) uint {
	if firmID, exists := c.Get("firm_id"); exists {
		if val, ok := firmID.(uint); ok {
			return val
		}
	}
	if userID, exists := c.Get("user_id"); exists {
		if val, ok := userID.(uint); ok {
			return val
		}
	}
	return 0
}

// isValidIEC checks if an IEC code matches the specific 10-character pattern.
func isValidIEC(iec string) bool {
    if len(iec) != 10 {
        return false
    }
    for i := 0; i < 5; i++ {
        if iec[i] < 'A' || iec[i] > 'Z' {
            return false
        }
    }
    for i := 5; i < 9; i++ {
        if iec[i] < '0' || iec[i] > '9' {
            return false
        }
    }
    if iec[9] < 'A' || iec[9] > 'Z' {
        return false
    }
    return true
}

// GetIndiaCompliance returns data for the India Compliance Centre dashboard.
// Returns: pending eBRC filings (payment_received_at not null, ebrc_filed = false).
// Only accessible to IN firms.
// GET /api/india/compliance
func (h *IndiaHandler) GetIndiaCompliance(c *gin.Context) {
	if !h.requireINFirm(c) {
		return
	}

	userID, _ := c.Get("user_id")
	profile, _ := h.firmRepo.FindByUserID(userID.(uint))
	firmID := getIndiaFirmID(c)

	// Query: closed deals for this firm requiring eBRC
	type PendingEbrcRow struct {
		ProductID         uint       `json:"product_id"`
		ProductName       string     `json:"product_name"`
		BuyerName         string     `json:"buyer_name"`
		PaymentReceivedAt *time.Time `json:"payment_received_at"`
		TargetPrice       string     `json:"target_price"`
		TargetCurrency    string     `json:"target_currency"`
		PipelineStage     int        `json:"-"`
		DaysSincePayment  int        `json:"days_since_payment"`
	}

	var pending []PendingEbrcRow
	h.db.Raw(`
		SELECT lp.id AS product_id, lp.product_name, l.contact_name AS buyer_name,
		       lp.payment_received_at, lp.target_price, lp.target_currency, lp.pipeline_stage
		FROM lead_products lp
		JOIN leads l ON l.id = lp.lead_id
		WHERE l.firm_id = ?
		  AND lp.ebrc_filed = FALSE
		  AND (lp.payment_received_at IS NOT NULL OR lp.pipeline_stage >= 8)
		  AND lp.deleted_at IS NULL
		  AND l.deleted_at IS NULL
		ORDER BY lp.payment_received_at ASC
	`, firmID).Scan(&pending)

	now := time.Now()
	for i := range pending {
		if pending[i].PaymentReceivedAt != nil {
			pending[i].DaysSincePayment = int(now.Sub(*pending[i].PaymentReceivedAt).Hours() / 24)
		} else if pending[i].PipelineStage >= 8 {
			var lastStage time.Time
			h.db.Raw("SELECT MAX(created_at) FROM product_stage_histories WHERE product_id = ?", pending[i].ProductID).Scan(&lastStage)
			if !lastStage.IsZero() {
				pending[i].DaysSincePayment = int(now.Sub(lastStage).Hours() / 24)
			} else {
				pending[i].DaysSincePayment = -1
			}
		} else {
			pending[i].DaysSincePayment = -1
		}
	}

	iecCodeStr := profile.IECCode
	if iecCodeStr == "" && profile.TaxId1 != "" {
		iecCodeStr = profile.TaxId1
	}

	c.JSON(http.StatusOK, gin.H{
		"pending_ebrc": pending,
		"iec_code":     iecCodeStr,
		"iec_valid":    isValidIEC(iecCodeStr),
		"rodtep_rate":  profile.RodtepRate,
	})
}
