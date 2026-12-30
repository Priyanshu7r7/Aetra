package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"exim-backend/internal/authz"
	"exim-backend/internal/compliance"
	"exim-backend/internal/middleware"
	"exim-backend/internal/models"
	"exim-backend/internal/service"
	"exim-backend/internal/service/ledger"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type ProductIntelligenceHandler struct {
	db      *gorm.DB
	service *service.ProductIntelligenceService
}

func NewProductIntelligenceHandler(db *gorm.DB, service *service.ProductIntelligenceService) *ProductIntelligenceHandler {
	return &ProductIntelligenceHandler{db: db, service: service}
}

func (h *ProductIntelligenceHandler) loadOwnedProduct(c *gin.Context) (*models.LeadProduct, *models.Lead, string, string, string, bool) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid product ID"})
		return nil, nil, "", "", "", false
	}

	var product models.LeadProduct
	if err := h.db.First(&product, productID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Product not found"})
		return nil, nil, "", "", "", false
	}

	var lead models.Lead
	if err := h.db.First(&lead, product.LeadID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Lead not found"})
		return nil, nil, "", "", "", false
	}
	role := c.GetString("role")
	if role == "buyer" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		return nil, nil, "", "", "", false
	}
	if role != "super_admin" {
		targetFirmID := getTargetFirmID(c)
		if lead.FirmID != targetFirmID {
			c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
			return nil, nil, "", "", "", false
		}
		if scope, hasScope := middleware.GetAccessScope(c); hasScope {
			allowed, scopeErr := authz.CanAccessDeal(h.db, scope, product.ID, false)
			if scopeErr != nil || !allowed {
				c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
				return nil, nil, "", "", "", false
			}
		}
	}

	origin := strings.ToUpper(strings.TrimSpace(product.OriginCountry))
	firmCountry := ""
	if lead.FirmID > 0 {
		var firm models.FirmProfile
		if err := h.db.Select("firm_country").Where("user_id = ?", lead.FirmID).First(&firm).Error; err == nil {
			firmCountry = strings.ToUpper(strings.TrimSpace(firm.FirmCountry))
		}
	}
	if origin == "" {
		origin = firmCountry
	}
	dest := strings.ToUpper(strings.TrimSpace(product.DestinationCountry))
	return &product, &lead, origin, dest, firmCountry, true
}

func (h *ProductIntelligenceHandler) resolveActor(c *gin.Context, firmID uint) ledger.ActorContext {
	return ledger.ResolveActorFromDB(h.db, c.GetUint("user_id"), firmID, c.GetString("role"), ledger.SourceUserUI, c.ClientIP())
}

func (h *ProductIntelligenceHandler) buildInput(c *gin.Context, product *models.LeadProduct, origin, dest, firmCountry string, force bool) service.ProductIntelligenceInput {
	dispatch := compliance.ResolveEffectiveDispatchCountry(product.DispatchCountry, product.LoadingPort, origin, firmCountry)
	dealVal := product.TargetPrice * product.EstimatedQty
	scope, hasScope := middleware.GetAccessScope(c)
	canViewCosts := !hasScope || scope.CanViewCosts()
	if dealVal <= 0 && canViewCosts {
		dealVal = product.EstimatedUnitCost * product.EstimatedQty
	}
	currency := strings.ToUpper(strings.TrimSpace(product.TargetCurrency))
	if currency == "" && canViewCosts {
		currency = strings.ToUpper(strings.TrimSpace(product.UnitCostCurrency))
	}
	if currency == "" {
		currency = "USD"
	}
	dealValueUSD := dealVal
	if dealVal > 0 && currency != "USD" {
		if converted, _, _ := service.GetGlobalCurrencyService().Convert(currency, "USD", dealVal); converted > 0 {
			dealValueUSD = converted
		}
	}
	return service.ProductIntelligenceInput{
		Ctx:                c.Request.Context(),
		ProductID:          product.ID,
		ProductName:        product.ProductName,
		HsCode:             product.HsCode,
		OriginCountry:      origin,
		DispatchCountry:    dispatch,
		DestinationCountry: dest,
		PaymentMethod:      product.PaymentMethod,
		DepositPercent:     product.PaymentDepositPercent,
		Incoterm:           product.Incoterm,
		TransportMode:      product.TransportMode,
		IsHazardous:        product.IsHazardous,
		DealValueUSD:       dealValueUSD,
		Currency:           currency,
		IsSample:           product.IsSample,
		HasWoodPackaging:   product.HasWoodPackaging,
		CustomDocSlots:     product.CustomDocSlots,
		ForceRefresh:       force,
	}
}

// GetProductIntelligence handles GET /api/products/:id/intelligence.
// Free O(log N) read-only check: returns the saved CAS snapshot if unlocked for this deal,
// or status-only paywall metadata (never silently charges tokens on open).
func (h *ProductIntelligenceHandler) GetProductIntelligence(c *gin.Context) {
	product, lead, origin, dest, firmCountry, ok := h.loadOwnedProduct(c)
	if !ok {
		return
	}
	if origin == "" || dest == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Product must have origin and destination countries set"})
		return
	}

	access, err := h.service.GetProductIntelAccess(lead.FirmID, h.buildInput(c, product, origin, dest, firmCountry, false))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to check intelligence status: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, access)
}

// UnlockProductIntelligence handles POST /api/products/:id/intelligence/unlock.
// Explicit user-confirmed Option 1 unlock/refresh (1 token, atomic, auto-refunded on failure, CAS deduplicated).
func (h *ProductIntelligenceHandler) UnlockProductIntelligence(c *gin.Context) {
	product, lead, origin, dest, firmCountry, ok := h.loadOwnedProduct(c)
	if !ok {
		return
	}
	if origin == "" || dest == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Product must have origin and destination countries set"})
		return
	}

	var req struct {
		Force bool `json:"force"`
	}
	_ = c.ShouldBindJSON(&req)

	actor := h.resolveActor(c, lead.FirmID)
	access, err := h.service.UnlockOrRefreshIntelligence(
		h.buildInput(c, product, origin, dest, firmCountry, req.Force),
		lead.FirmID,
		actor,
		req.Force,
	)
	if err != nil {
		if errors.Is(err, service.ErrInsufficientIntelTokens) {
			c.JSON(http.StatusPaymentRequired, gin.H{
				"error":          err.Error(),
				"unlocked":       false,
				"token_cost":     service.IntelUnlockTokenCost,
				"tokens_balance": service.GetFirmIntelTokenBalance(h.db, lead.FirmID),
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to unlock intelligence: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, access)
}

// requireUnlocked returns the latest CAS snapshot or writes HTTP 402 so sibling endpoints cannot bypass billing.
func (h *ProductIntelligenceHandler) requireUnlocked(c *gin.Context, product *models.LeadProduct, lead *models.Lead, origin, dest, firmCountry string) (*service.ProductIntelligenceView, bool) {
	view, err := h.service.ReadLatestUnlockedIntelView(lead.FirmID, h.buildInput(c, product, origin, dest, firmCountry, false))
	if err != nil {
		if errors.Is(err, service.ErrIntelNotUnlocked) {
			c.JSON(http.StatusPaymentRequired, gin.H{
				"error":          err.Error(),
				"unlocked":       false,
				"token_cost":     service.IntelUnlockTokenCost,
				"tokens_balance": service.GetFirmIntelTokenBalance(h.db, lead.FirmID),
			})
			return nil, false
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load unlocked intelligence snapshot"})
		return nil, false
	}
	return view, true
}

// DownloadReportPDF handles GET /api/products/:id/intelligence/report.pdf
func (h *ProductIntelligenceHandler) DownloadReportPDF(c *gin.Context) {
	product, lead, origin, dest, firmCountry, ok := h.loadOwnedProduct(c)
	if !ok {
		return
	}
	if origin == "" || dest == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Product must have origin and destination countries set"})
		return
	}
	view, unlocked := h.requireUnlocked(c, product, lead, origin, dest, firmCountry)
	if !unlocked {
		return
	}
	var latest *models.TariffSnapshot
	if snaps, err := h.service.ListTariffSnapshots(product.ID); err == nil && len(snaps) > 0 {
		latest = &snaps[0]
	}
	pdfBytes, err := service.RenderComplianceReportPDF(view, latest)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to render PDF: " + err.Error()})
		return
	}
	filename := "compliance-sheet-" + strconv.FormatUint(uint64(product.ID), 10) + ".pdf"
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", `attachment; filename="`+filename+`"`)
	c.Data(http.StatusOK, "application/pdf", pdfBytes)
}

// SelectExactHS handles POST /api/products/:id/intelligence/select-hs
func (h *ProductIntelligenceHandler) SelectExactHS(c *gin.Context) {
	product, lead, origin, dest, firmCountry, ok := h.loadOwnedProduct(c)
	if !ok {
		return
	}
	if origin == "" || dest == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Product must have origin and destination countries set"})
		return
	}
	if _, unlocked := h.requireUnlocked(c, product, lead, origin, dest, firmCountry); !unlocked {
		return
	}
	var req struct {
		HSCode string `json:"hs_code"`
		Note   string `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.HSCode) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "hs_code is required"})
		return
	}
	res, err := h.service.SelectExactHSCode(service.SelectExactHSInput{
		Product: *product,
		FirmID:  lead.FirmID,
		Origin:  origin,
		Dest:    dest,
		HSCode:  req.HSCode,
		Note:    req.Note,
		Actor:   h.resolveActor(c, lead.FirmID),
	})
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

// ListSnapshots handles GET /api/products/:id/intelligence/snapshots
func (h *ProductIntelligenceHandler) ListSnapshots(c *gin.Context) {
	product, _, _, _, _, ok := h.loadOwnedProduct(c)
	if !ok {
		return
	}
	snaps, err := h.service.ListTariffSnapshots(product.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load tariff snapshots: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, snaps)
}

// SaveSnapshot handles POST /api/products/:id/intelligence/snapshots
func (h *ProductIntelligenceHandler) SaveSnapshot(c *gin.Context) {
	product, lead, origin, dest, firmCountry, ok := h.loadOwnedProduct(c)
	if !ok {
		return
	}
	if origin == "" || dest == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Product must have origin and destination countries set"})
		return
	}
	if _, unlocked := h.requireUnlocked(c, product, lead, origin, dest, firmCountry); !unlocked {
		return
	}
	var req struct {
		Note string `json:"note"`
	}
	_ = c.ShouldBindJSON(&req)

	snap, err := h.service.SaveTariffSnapshot(service.TariffSnapshotInput{
		Product: *product,
		FirmID:  lead.FirmID,
		Origin:  origin,
		Dest:    dest,
		Note:    req.Note,
		Actor:   h.resolveActor(c, lead.FirmID),
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, snap)
}

// ApplyToPnL handles POST /api/products/:id/intelligence/apply-to-pnl
func (h *ProductIntelligenceHandler) ApplyToPnL(c *gin.Context) {
	if scope, hasScope := middleware.GetAccessScope(c); hasScope && !scope.CanViewCosts() {
		c.JSON(http.StatusForbidden, gin.H{"error": "cost data is restricted by firm policy"})
		return
	}
	product, lead, origin, dest, firmCountry, ok := h.loadOwnedProduct(c)
	if !ok {
		return
	}
	if origin == "" || dest == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Product must have origin and destination countries set"})
		return
	}
	if _, unlocked := h.requireUnlocked(c, product, lead, origin, dest, firmCountry); !unlocked {
		return
	}
	var req struct {
		RateType string `json:"rate_type"` // "mfn" | "fta"
		Note     string `json:"note"`
	}
	_ = c.ShouldBindJSON(&req)

	res, err := h.service.ApplyTariffToPnL(service.TariffSnapshotInput{
		Product: *product,
		FirmID:  lead.FirmID,
		Origin:  origin,
		Dest:    dest,
		Note:    req.Note,
		Actor:   h.resolveActor(c, lead.FirmID),
	}, req.RateType)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

// GetOriginDeclaration handles GET /api/products/:id/intelligence/origin-declaration
func (h *ProductIntelligenceHandler) GetOriginDeclaration(c *gin.Context) {
	product, _, origin, dest, _, ok := h.loadOwnedProduct(c)
	if !ok {
		return
	}
	res, err := h.service.GetOriginDeclaration(product.ID, origin, dest, product.HsCode)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load origin declaration: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

// UpsertOriginDeclaration handles PUT /api/products/:id/intelligence/origin-declaration
func (h *ProductIntelligenceHandler) UpsertOriginDeclaration(c *gin.Context) {
	product, lead, origin, dest, _, ok := h.loadOwnedProduct(c)
	if !ok {
		return
	}
	if origin == "" || dest == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Product must have origin and destination countries set before saving origin declaration"})
		return
	}
	var req struct {
		FTAName            string   `json:"fta_name"`
		QualificationBasis string   `json:"qualification_basis"`
		NonOriginatingPct  *float64 `json:"non_originating_pct"`
		CTCMet             bool     `json:"ctc_met"`
		DirectTransportMet bool     `json:"direct_transport_met"`
		COORequested       bool     `json:"coo_requested"`
		Notes              string   `json:"notes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body: " + err.Error()})
		return
	}
	decl, err := h.service.UpsertOriginDeclaration(service.OriginDeclarationInput{
		Product:            *product,
		FirmID:             lead.FirmID,
		Origin:             origin,
		Dest:               dest,
		FTAName:            req.FTAName,
		QualificationBasis: req.QualificationBasis,
		NonOriginatingPct:  req.NonOriginatingPct,
		CTCMet:             req.CTCMet,
		DirectTransportMet: req.DirectTransportMet,
		COORequested:       req.COORequested,
		Notes:              req.Notes,
		Actor:              h.resolveActor(c, lead.FirmID),
	})
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, decl)
}
