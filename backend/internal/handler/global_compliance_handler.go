package handler

import (
	"net/http"
	"strconv"
	"time"

	"exim-backend/internal/authz"
	"exim-backend/internal/middleware"
	"exim-backend/internal/models"
	"exim-backend/internal/repository"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// GlobalComplianceHandler handles all global compliance and export declaration endpoints.
type GlobalComplianceHandler struct {
	db       *gorm.DB
	firmRepo *repository.FirmRepository
}

func NewGlobalComplianceHandler(db *gorm.DB, firmRepo *repository.FirmRepository) *GlobalComplianceHandler {
	return &GlobalComplianceHandler{db: db, firmRepo: firmRepo}
}

// MarkPaymentReceived sets payment_received_at to now, advances deal to stage 8,
// and creates a system activity log. Accessible to all firms globally.
// POST /api/compliance/products/:id/mark-payment
func (h *GlobalComplianceHandler) MarkPaymentReceived(c *gin.Context) {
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

// UpdateExportDeclarationStatus updates the export_declaration_status.
// PUT /api/compliance/products/:id/export-declaration-status
func (h *GlobalComplianceHandler) UpdateExportDeclarationStatus(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	var input struct {
		Status string `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	now := time.Now()
	updates := map[string]interface{}{
		"export_declaration_status": input.Status,
	}

	if input.Status == "CLEARED" {
		updates["export_declaration_filed"] = true
		updates["export_declaration_filed_at"] = now
	}

	result := h.db.Model(&models.LeadProduct{}).
		Where("id = ?", uint(productID)).
		Updates(updates)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": result.Error.Error()})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "deal not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"export_declaration_status": input.Status, "export_declaration_filed_at": now.Format(time.RFC3339)})
}

func getGlobalFirmID(c *gin.Context) uint {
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

func getDocumentName(countryCode string) string {
	switch countryCode {
	case "IN":
		return "eBRC"
	case "US":
		return "EEI (Electronic Export Information)"
	case "GB":
		return "C88 Export Declaration"
	case "CN":
		return "Verification Form of Export Proceeds"
	case "AU":
		return "EDN (Export Declaration Number)"
	default:
		return "Export Declaration"
	}
}

// GetExportDeclarations returns data for the Global Compliance Centre dashboard.
// Returns: pending filings (payment_received_at not null, export_declaration_status = 'PENDING').
// GET /api/compliance/export-declarations
func (h *GlobalComplianceHandler) GetExportDeclarations(c *gin.Context) {
	firmID := getTargetFirmID(c)
	profile, _ := h.firmRepo.FindByUserID(firmID)
	scope, hasScope := middleware.GetAccessScope(c)
	if !hasScope {
		scope = authz.SystemScope(firmID)
	}

	firmCountry := ""
	deadlineDays := 30
	if profile != nil {
		firmCountry = profile.FirmCountry
		if profile.ExportDeclarationDaysLimit > 0 {
			deadlineDays = profile.ExportDeclarationDaysLimit
		}
	}
	documentName := getDocumentName(firmCountry)

	type PendingDeclarationRow struct {
		ProductID               uint       `json:"product_id"`
		ProductPublicID         string     `json:"product_public_id"`
		DealNumber              int        `json:"deal_number"`
		ProductName             string     `json:"product_name"`
		LeadID                  uint       `json:"lead_id"`
		LeadPublicID            string     `json:"lead_public_id"`
		BuyerName               string     `json:"buyer_name"`
		PaymentReceivedAt       *time.Time `json:"payment_received_at"`
		TargetPrice             string     `json:"target_price"`
		TotalValue              string     `json:"total_value"`
		TargetCurrency          string     `json:"target_currency"`
		PipelineStage           int        `json:"-"`
		DaysSincePayment        int        `json:"days_since_payment"`
		ExportDeclarationStatus string     `json:"export_declaration_status"`
	}

	var pending []PendingDeclarationRow
	q := h.db.Table("lead_products lp").
		Select(`lp.id AS product_id, lp.public_id AS product_public_id, lp.deal_number, lp.product_name,
		       l.id AS lead_id, l.public_id AS lead_public_id, l.contact_name AS buyer_name,
		       lp.payment_received_at, lp.target_price, lp.target_currency, lp.pipeline_stage, lp.export_declaration_status,
		       CAST((COALESCE(lp.target_price, 0) * COALESCE(NULLIF(lp.estimated_qty, 0), 1)) AS TEXT) AS total_value`).
		Joins("JOIN leads l ON l.id = lp.lead_id").
		Where("lp.export_declaration_status = 'PENDING' AND (lp.payment_received_at IS NOT NULL OR lp.pipeline_stage >= 8) AND lp.deleted_at IS NULL AND l.deleted_at IS NULL").
		Order("lp.payment_received_at ASC")
	q = authz.ApplyDealScope(q, scope, "l", "lp")
	q.Scan(&pending)

	now := time.Now()

	var overdue []PendingDeclarationRow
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

		// Only include it if it's strictly overdue
		if pending[i].DaysSincePayment > deadlineDays {
			overdue = append(overdue, pending[i])
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"pending_declarations": overdue,
		"document_name":        documentName,
		"deadline_days":        deadlineDays,
	})
}
