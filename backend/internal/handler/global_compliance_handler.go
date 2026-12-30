package handler

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"exim-backend/internal/authz"
	"exim-backend/internal/middleware"
	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"exim-backend/internal/service"
	"exim-backend/internal/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var allowedExportDeclarationStatuses = map[string]struct{}{
	"PENDING":           {},
	"SUBMITTED_TO_BANK": {},
	"CLEARED":           {},
}

// GlobalComplianceHandler handles all global compliance and export declaration endpoints.
type GlobalComplianceHandler struct {
	db       *gorm.DB
	firmRepo *repository.FirmRepository
}

func NewGlobalComplianceHandler(db *gorm.DB, firmRepo *repository.FirmRepository) *GlobalComplianceHandler {
	return &GlobalComplianceHandler{db: db, firmRepo: firmRepo}
}

// loadScopedProduct enforces tenant and ownership scoping via authz.ApplyDealScope (fail-closed).
func (h *GlobalComplianceHandler) loadScopedProduct(c *gin.Context, productID uint) (*models.LeadProduct, int, string) {
	scope, hasScope := middleware.GetAccessScope(c)
	if !hasScope || scope.IsDenied() {
		return nil, http.StatusForbidden, "forbidden"
	}

	var product models.LeadProduct
	q := h.db.Table("lead_products lp").
		Select("lp.*").
		Joins("JOIN leads l ON l.id = lp.lead_id AND l.deleted_at IS NULL").
		Where("lp.id = ? AND lp.deleted_at IS NULL", productID)
	q = authz.ApplyDealScope(q, scope, "l", "lp")

	if err := q.First(&product).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, http.StatusNotFound, "deal not found"
		}
		return nil, http.StatusInternalServerError, err.Error()
	}
	return &product, 0, ""
}

// MarkPaymentReceived sets payment_received_at to now (idempotently — never overwrites
// an existing timestamp), advances deal to stage 8, and creates a system activity log.
// POST /api/compliance/products/:id/mark-payment
func (h *GlobalComplianceHandler) MarkPaymentReceived(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	product, status, errMsg := h.loadScopedProduct(c, uint(productID))
	if status != 0 {
		c.JSON(status, gin.H{"error": errMsg})
		return
	}

	if product.PaymentReceivedAt != nil {
		c.JSON(http.StatusOK, gin.H{
			"payment_received_at": product.PaymentReceivedAt.Format(time.RFC3339),
			"pipeline_stage":      product.PipelineStage,
			"already_paid":        true,
		})
		return
	}

	now := time.Now()
	nextStage := product.PipelineStage
	if nextStage < 8 {
		nextStage = 8
	}

	// Atomic conditional update prevents race conditions from overwriting payment_received_at.
	result := h.db.Model(&models.LeadProduct{}).
		Where("id = ? AND payment_received_at IS NULL", uint(productID)).
		Updates(map[string]interface{}{
			"payment_received_at": now,
			"pipeline_stage":      nextStage,
		})
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": result.Error.Error()})
		return
	}
	if result.RowsAffected == 0 {
		var latest models.LeadProduct
		if err := h.db.Select("payment_received_at, pipeline_stage").Where("id = ?", uint(productID)).First(&latest).Error; err == nil && latest.PaymentReceivedAt != nil {
			c.JSON(http.StatusOK, gin.H{
				"payment_received_at": latest.PaymentReceivedAt.Format(time.RFC3339),
				"pipeline_stage":      latest.PipelineStage,
				"already_paid":        true,
			})
			return
		}
		c.JSON(http.StatusNotFound, gin.H{"error": "deal not found"})
		return
	}

	// Snapshot closing-day FX rate once when deal closes at stage 8+.
	service.LockClosingFXSnapshot(h.db, uint(productID), getGlobalFirmID(c), nil)

	// Auto-create system activity log only on the transition to paid.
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
		"pipeline_stage":      nextStage,
		"already_paid":        false,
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

	product, status, errMsg := h.loadScopedProduct(c, uint(productID))
	if status != 0 {
		c.JSON(status, gin.H{"error": errMsg})
		return
	}

	var input struct {
		Status string `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	normalizedStatus := strings.ToUpper(strings.TrimSpace(input.Status))
	if _, ok := allowedExportDeclarationStatuses[normalizedStatus]; !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid status: must be PENDING, SUBMITTED_TO_BANK, or CLEARED"})
		return
	}

	now := time.Now()
	updates := map[string]interface{}{
		"export_declaration_status": normalizedStatus,
	}
	var filedAtResp interface{}
	filed := false
	if normalizedStatus == "CLEARED" {
		updates["export_declaration_filed"] = true
		updates["export_declaration_filed_at"] = now
		filed = true
		filedAtResp = now.Format(time.RFC3339)
	} else {
		updates["export_declaration_filed"] = false
		updates["export_declaration_filed_at"] = nil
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

	if filed && (product.PipelineStage >= 8 || (product.PipelineStage >= 7 && product.PaymentReceivedAt != nil)) {
		service.LockClosingFXSnapshot(h.db, uint(productID), getGlobalFirmID(c), nil)
	}

	c.JSON(http.StatusOK, gin.H{
		"export_declaration_status":   normalizedStatus,
		"export_declaration_filed":    filed,
		"export_declaration_filed_at": filedAtResp,
	})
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
	scope, hasScope := middleware.GetAccessScope(c)

	var profile *models.FirmProfile
	if h.firmRepo != nil {
		profile, _ = h.firmRepo.FindByUserID(firmID)
	}

	firmCountry := ""
	iecCode := ""
	deadlineDays := 30
	if profile != nil {
		firmCountry = strings.ToUpper(strings.TrimSpace(profile.FirmCountry))
		if firmCountry == "IN" {
			iecCode = profile.IECCode
		}
		if profile.ExportDeclarationDaysLimit > 0 {
			deadlineDays = profile.ExportDeclarationDaysLimit
		}
	}
	documentName := getDocumentName(firmCountry)

	if !hasScope || scope.IsDenied() {
		c.JSON(http.StatusOK, gin.H{
			"pending_declarations": []interface{}{},
			"document_name":        documentName,
			"deadline_days":        deadlineDays,
			"firm_country":         firmCountry,
			"iec_code":             iecCode,
		})
		return
	}

	type PendingDeclarationRow struct {
		ProductID               uint       `json:"product_id"`
		ProductPublicID         string     `json:"product_public_id"`
		DealNumber              int        `json:"deal_number"`
		ProductName             string     `json:"product_name"`
		LeadID                  uint       `json:"lead_id"`
		LeadPublicID            string     `json:"lead_public_id"`
		BuyerName               string     `json:"buyer_name"`
		OwnerUserID             uint       `json:"owner_user_id"`
		OwnerName               string     `json:"owner_name"`
		OwnerRole               string     `json:"owner_role"`
		OwnerManagerName        string     `json:"owner_manager_name,omitempty"`
		PaymentReceivedAt       *time.Time `json:"payment_received_at"`
		TargetPrice             string     `json:"target_price"`
		TotalValue              string     `json:"total_value"`
		TotalValueUSD           *float64   `json:"total_value_usd,omitempty"`
		TargetCurrency          string     `json:"target_currency"`
		PipelineStage           int        `json:"-"`
		DaysSincePayment        int        `json:"days_since_payment"`
		ExportDeclarationStatus string     `json:"export_declaration_status"`
	}

	var pending []PendingDeclarationRow
	q := h.db.Table("lead_products lp").
		Select(`lp.id AS product_id, lp.public_id AS product_public_id, lp.deal_number, lp.product_name,
		       l.id AS lead_id, l.public_id AS lead_public_id, l.contact_name AS buyer_name,
		       COALESCE(lp.owner_user_id, l.user_id) AS owner_user_id, COALESCE(u.name, '') AS owner_name, COALESCE(u.role, '') AS owner_role,
		       lp.payment_received_at, lp.target_price, lp.target_currency, lp.pipeline_stage, lp.export_declaration_status,
		       CAST((COALESCE(lp.target_price, 0) * COALESCE(lp.estimated_qty, 0)) AS TEXT) AS total_value`).
		Joins("JOIN leads l ON l.id = lp.lead_id").
		Joins("LEFT JOIN users u ON u.id = COALESCE(lp.owner_user_id, l.user_id)").
		Where("lp.export_declaration_status = 'PENDING' AND (lp.payment_received_at IS NOT NULL OR lp.pipeline_stage >= 8) AND lp.deleted_at IS NULL AND l.deleted_at IS NULL").
		Order("lp.payment_received_at ASC")
	q = authz.ApplyDealScope(q, scope, "l", "lp")
	q.Scan(&pending)

	declOwnerIDs := make([]uint, 0, len(pending))
	for _, r := range pending {
		if r.OwnerUserID > 0 {
			declOwnerIDs = append(declOwnerIDs, r.OwnerUserID)
		}
	}
	declOwnerMeta := resolveOwnerMetaBatch(h.db, declOwnerIDs)
	for i := range pending {
		if m, ok := declOwnerMeta[pending[i].OwnerUserID]; ok {
			if pending[i].OwnerName == "" {
				pending[i].OwnerName = m.name
			}
			if pending[i].OwnerRole == "" {
				pending[i].OwnerRole = m.role
			}
			pending[i].OwnerManagerName = m.managerName
		}
	}

	now := time.Now()
	fx := utils.GetGlobalCurrencyService()

	overdue := make([]PendingDeclarationRow, 0)
	for i := range pending {
		if rawVal, parseErr := strconv.ParseFloat(strings.TrimSpace(pending[i].TotalValue), 64); parseErr == nil && rawVal > 0 {
			if usdVal, _, _, ok := fx.TryConvert(pending[i].TargetCurrency, "USD", rawVal); ok {
				rounded := float64(int64(usdVal*100+0.5)) / 100
				pending[i].TotalValueUSD = &rounded
			}
		}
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

		if pending[i].DaysSincePayment > deadlineDays {
			overdue = append(overdue, pending[i])
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"pending_declarations": overdue,
		"document_name":        documentName,
		"deadline_days":        deadlineDays,
		"firm_country":         firmCountry,
		"iec_code":             iecCode,
	})
}
