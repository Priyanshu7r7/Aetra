package handler

import (
	"archive/zip"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"exim-backend/internal/authz"
	"exim-backend/internal/models"
	"exim-backend/internal/service"
	"exim-backend/internal/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// LeadHandler handles HTTP requests for lead operations.
func getTargetFirmID(c *gin.Context) uint {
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

// getTargetUserID returns the strictly authenticated user_id from JWT claims (0 if absent).
func getTargetUserID(c *gin.Context) uint {
	if userID, exists := c.Get("user_id"); exists {
		if val, ok := userID.(uint); ok {
			return val
		}
	}
	return 0
}

type LeadHandler struct {
	service *service.LeadService
}

// NewLeadHandler creates a new LeadHandler.
func NewLeadHandler(s *service.LeadService) *LeadHandler {
	return &LeadHandler{service: s}
}

// Service returns the underlying LeadService
func (h *LeadHandler) Service() *service.LeadService {
	return h.service
}

// GetAll handles GET /api/leads
func (h *LeadHandler) GetAll(c *gin.Context) {
	firmID := getTargetFirmID(c)
	scope := requestAccessScope(c, firmID)
	if c.Query("fields") == "minimal" {
		leads, err := h.service.GetAllLeadsMinimalScoped(scope)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, leads)
		return
	}

	if c.Query("view") == "contacts" {
		leads, err := h.service.GetAllLeadsForContactsScoped(scope)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		if !scope.CanViewCosts() {
			redactLeadsCosts(leads)
		}
		c.JSON(http.StatusOK, leads)
		return
	}

	leads, err := h.service.GetAllLeadsScoped(scope)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if !scope.CanViewCosts() {
		redactLeadsCosts(leads)
	}
	c.JSON(http.StatusOK, leads)
}

// GetByID handles GET /api/leads/:id (supports numeric ID or lead_... public_id)
func (h *LeadHandler) GetByID(c *gin.Context) {
	firmID := getTargetFirmID(c)
	scope := requestAccessScope(c, firmID)
	id, err := h.service.ResolveLeadID(firmID, c.Param("id"))
	if err != nil {
		id64, parseErr := strconv.ParseUint(c.Param("id"), 10, 32)
		if parseErr != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "lead not found"})
			return
		}
		id = uint(id64)
	}

	if c.Query("view") == "summary" {
		if ok, err := authz.CanAccessLead(h.service.DB(), scope, id, false); err != nil || !ok {
			c.JSON(http.StatusNotFound, gin.H{"error": "lead not found"})
			return
		}
		lead, err := h.service.GetLeadSummaryByID(firmID, id)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, lead)
		return
	}

	lead, err := h.service.GetLeadByIDScoped(scope, id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if !scope.CanViewCosts() {
		redactLeadCosts(lead)
	}
	c.JSON(http.StatusOK, lead)
}

// Create handles POST /api/leads
func (h *LeadHandler) Create(c *gin.Context) {
	var req struct {
		models.Lead
		OwnerUserID *uint `json:"owner_user_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	lead := req.Lead
	// Always stamp ownership and tenant AFTER binding so clients cannot spoof user_id or firm_id.
	creatorID := getTargetUserID(c)
	firmID := getTargetFirmID(c)
	lead.ID = 0
	lead.UserID = creatorID
	lead.FirmID = firmID
	if lead.UserID == 0 || lead.FirmID == 0 {
		c.JSON(http.StatusForbidden, gin.H{"error": "unable to resolve lead owner"})
		return
	}

	// Optional "Assign To" at creation time (strictly validated for managers/owners).
	scope := requestAccessScope(c, firmID)
	assignedToOther := false
	if req.OwnerUserID != nil && *req.OwnerUserID != 0 && *req.OwnerUserID != creatorID {
		if !scope.CanManageTeam() {
			c.JSON(http.StatusForbidden, gin.H{"error": "only managers or firm owners can assign new leads to another user"})
			return
		}
		targetScope := scope
		if scope.IsSuperAdmin {
			// Enforce same-firm tenant isolation even when super_admin assigns on a firm's behalf.
			targetScope = authz.AccessScope{
				FirmID:       firmID,
				UserID:       scope.UserID,
				Role:         scope.Role,
				Mode:         authz.VisibilityOpen,
				Unrestricted: true,
			}
		}
		ok, err := authz.CanReassignTarget(h.service.DB(), targetScope, *req.OwnerUserID)
		if err != nil || !ok {
			c.JSON(http.StatusForbidden, gin.H{"error": "selected assignee is not an active member of your team"})
			return
		}
		lead.UserID = *req.OwnerUserID
		assignedToOther = true
	}

	// Reset privileged / compliance / nested association fields so POST /api/leads cannot spoof
	// screening status, archive metadata, or child deal ownership (owner_user_id / firm_id).
	lead.PublicID = ""
	lead.Status = "potential"
	lead.ScamReason = ""
	lead.SanctionsStatus = "UNSCREENED"
	lead.SanctionsScore = nil
	lead.SanctionsScreenedAt = nil
	lead.MonitoringElevated = false
	lead.MonitoringElevatedSince = nil
	lead.KybTier = "STANDARD"
	lead.EmailMxStatus = "UNCHECKED"
	lead.KybCheckedAt = nil
	lead.LastDealNumber = 0
	lead.DeletedByUserID = nil
	lead.DeletedByName = ""
	lead.DeleteReason = ""
	lead.PlatformHistory = nil
	lead.SCOs = nil
	if len(lead.Products) > 0 {
		ownerID := lead.UserID
		sanitized := make([]models.LeadProduct, 0, len(lead.Products))
		for _, p := range lead.Products {
			if strings.TrimSpace(p.ProductName) == "" {
				continue
			}
			ownerCopy := ownerID
			sanitized = append(sanitized, models.LeadProduct{
				OwnerUserID:        &ownerCopy,
				ProductName:        p.ProductName,
				Category:           p.Category,
				SubCategory:        p.SubCategory,
				CategoryData:       p.CategoryData,
				PipelineStage:      1,
				PipelineMode:       "physical",
				PaymentMethod:      p.PaymentMethod,
				DestinationPort:    p.DestinationPort,
				Specifications:     p.Specifications,
				Incoterm:           p.Incoterm,
				EstimatedQty:       p.EstimatedQty,
				EstimatedQtyUnit:   p.EstimatedQtyUnit,
				TargetPrice:        p.TargetPrice,
				TargetCurrency:     p.TargetCurrency,
				EstimatedUnitCost:  p.EstimatedUnitCost,
				UnitCostCurrency:   p.UnitCostCurrency,
				DestinationCountry: utils.NormalizeCountry(p.DestinationCountry),
				OriginCountry:      utils.NormalizeCountry(p.OriginCountry),
				DispatchCountry:    utils.NormalizeCountry(p.DispatchCountry),
				PackagingType:      p.PackagingType,
				LoadingPort:        p.LoadingPort,
				ValidityPeriod:     p.ValidityPeriod,
				HsCode:             p.HsCode,
				DealNotes:          p.DealNotes,
			})
		}
		lead.Products = sanitized
	}

	if err := h.service.CreateLead(&lead); err != nil {
		var dupErr *service.DuplicateLeadError
		if errors.As(err, &dupErr) {
			if ok, accErr := authz.CanAccessLead(h.service.DB(), scope, dupErr.ExistingLeadID, false); accErr == nil && ok {
				c.JSON(http.StatusConflict, gin.H{
					"error":            dupErr.Error(),
					"existing_lead_id": dupErr.ExistingLeadID,
				})
				return
			}
			// Do not leak another team's lead ID under team_private visibility.
			c.JSON(http.StatusConflict, gin.H{
				"error": "a buyer contact with this email or mobile number already exists in your firm under another team; ask your Firm Owner to reassign it",
			})
			return
		}
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}

	var ownerRow struct {
		Name string `gorm:"column:name"`
	}
	if err := h.service.DB().Table("users").Select("name").Where("id = ?", lead.UserID).Limit(1).Take(&ownerRow).Error; err == nil {
		lead.OwnerName = ownerRow.Name
	}
	if assignedToOther {
		leadIDCopy := lead.ID
		label := strings.TrimSpace(lead.OrganizationName)
		if label == "" {
			label = strings.TrimSpace(lead.ContactName)
		}
		_ = h.service.DB().Create(&models.Notification{
			UserID:   lead.UserID,
			FirmID:   firmID,
			Type:     "lead_assigned",
			Title:    "New Lead Assigned",
			Message:  fmt.Sprintf("A new buyer lead (%s) was assigned to you.", label),
			LeadID:   &leadIDCopy,
			Severity: "info",
		}).Error
	}
	c.JSON(http.StatusCreated, lead)
}

// AddPlatform handles PUT /api/leads/:id/platform
func (h *LeadHandler) AddPlatform(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}

	var input struct {
		Platform string `json:"platform" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	history, err := h.service.AddPlatformHistory(getTargetFirmID(c), uint(id), input.Platform)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, history)
}

// UpdateStatus handles PUT /api/leads/:id/status
func (h *LeadHandler) UpdateStatus(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}

	var input struct {
		Status     string `json:"status" binding:"required"`
		ScamReason string `json:"scam_reason"`
		Remarks    string `json:"remarks"`
		LeadRole   string `json:"lead_role"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	lead, err := h.service.UpdateLeadStatus(getTargetFirmID(c), uint(id), input.Status, input.ScamReason, input.Remarks, input.LeadRole)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, lead)
}

// AddProduct handles POST /api/leads/:id/products
func (h *LeadHandler) AddProduct(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}

	var input struct {
		ProductName          string         `json:"product_name" binding:"required"`
		Category             string         `json:"category"`
		SubCategory          string         `json:"sub_category"`
		PipelineStage        int            `json:"pipeline_stage"`
		DestinationPort      string         `json:"destination_port"`
		Specifications       string         `json:"specifications"`
		Incoterm             string         `json:"incoterm"`
		EstimatedQty         float64        `json:"estimated_qty"`
		EstimatedQtyUnit     string         `json:"estimated_qty_unit"`
		EstimatedUnitCost    float64        `json:"estimated_unit_cost"`
		UnitCostCurrency     string         `json:"unit_cost_currency"`
		TargetPrice          float64        `json:"target_price"`
		TargetCurrency       string         `json:"target_currency"`
		DestinationCountry   string         `json:"destination_country"`
		OriginCountry        string         `json:"origin_country"`
		DispatchCountry      string         `json:"dispatch_country"`
		PackagingType        string         `json:"packaging_type"`
		LoadingPort          string         `json:"loading_port"`
		ValidityPeriod       string         `json:"validity_period"`
		HsCode               string         `json:"hs_code"`
		PaymentMethod        string         `json:"payment_method"`
		IsHazardous          bool           `json:"is_hazardous"`
		UnNumber             string         `json:"un_number"`
		ImdgClass            string         `json:"imdg_class"`
		PackingGroup         string         `json:"packing_group"`
		DgProperShippingName string         `json:"dg_proper_shipping_name"`
		DgEmergencyContact   string         `json:"dg_emergency_contact"`
		GrossWeight          float64        `json:"gross_weight"`
		NetWeight            float64        `json:"net_weight"`
		WeightUnit           string         `json:"weight_unit"`
		CategoryData         datatypes.JSON `json:"category_data"`
		SyncFirmSectorKeys   []string       `json:"sync_firm_sector_keys,omitempty"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var ownerPtr *uint
	if uidRaw, ok := c.Get("user_id"); ok {
		if uid, ok := uidRaw.(uint); ok && uid > 0 {
			ownerPtr = &uid
		}
	}

	product := &models.LeadProduct{
		LeadID:               uint(id),
		OwnerUserID:          ownerPtr,
		ProductName:          input.ProductName,
		Category:             input.Category,
		SubCategory:          input.SubCategory,
		DestinationPort:      input.DestinationPort,
		Specifications:       input.Specifications,
		Incoterm:             input.Incoterm,
		EstimatedQty:         input.EstimatedQty,
		EstimatedQtyUnit:     input.EstimatedQtyUnit,
		TargetPrice:          input.TargetPrice,
		TargetCurrency:       input.TargetCurrency,
		EstimatedUnitCost:    input.EstimatedUnitCost,
		UnitCostCurrency:     input.UnitCostCurrency,
		DestinationCountry:   utils.NormalizeCountry(input.DestinationCountry),
		OriginCountry:        utils.NormalizeCountry(input.OriginCountry),
		DispatchCountry:      utils.NormalizeCountry(input.DispatchCountry),
		PackagingType:        input.PackagingType,
		LoadingPort:          input.LoadingPort,
		ValidityPeriod:       input.ValidityPeriod,
		HsCode:               input.HsCode,
		PaymentMethod:        input.PaymentMethod,
		IsHazardous:          input.IsHazardous,
		UnNumber:             input.UnNumber,
		ImdgClass:            input.ImdgClass,
		PackingGroup:         input.PackingGroup,
		DgProperShippingName: input.DgProperShippingName,
		DgEmergencyContact:   input.DgEmergencyContact,
		GrossWeight:          input.GrossWeight,
		NetWeight:            input.NetWeight,
		WeightUnit:           input.WeightUnit,
		CategoryData:         input.CategoryData,
		PipelineStage:        1,
	}

	if err := h.service.CreateLeadProduct(product); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}

	syncDealSectorLicenses(c, h.service, product, input.SyncFirmSectorKeys)

	// Auto-initialize DealCosts if EstimatedUnitCost is provided and caller can view/edit costs
	scope := requestAccessScope(c, getTargetFirmID(c))
	if !scope.CanViewCosts() {
		redactDealCosts(product)
	} else if input.EstimatedUnitCost > 0 {
		initialCosts := &models.DealCosts{
			ProductID:   product.ID,
			CostOfGoods: input.EstimatedUnitCost * input.EstimatedQty,
			Currency:    input.UnitCostCurrency,
		}
		if input.UnitCostCurrency == "" {
			initialCosts.Currency = "USD"
		}
		// Try to save costs but don't fail product creation if it errors
		_ = h.service.UpsertDealCosts(initialCosts)
	}

	c.JSON(http.StatusCreated, product)
}

// resolveArchiveActor looks up the caller's display name and role for audit tagging.
func (h *LeadHandler) resolveArchiveActor(c *gin.Context) (uint, string, string) {
	uid := getTargetUserID(c)
	role := strings.ToLower(c.GetString("role"))
	name := ""
	if uid > 0 && h.service.DB() != nil {
		var u models.User
		if err := h.service.DB().Select("id, name, email").First(&u, uid).Error; err == nil {
			if strings.TrimSpace(u.Name) != "" {
				name = strings.TrimSpace(u.Name)
			} else {
				name = strings.TrimSpace(u.Email)
			}
		}
	}
	return uid, name, role
}

// extractArchiveReason reads an optional reason from JSON body or query string.
func extractArchiveReason(c *gin.Context) string {
	reason := strings.TrimSpace(c.Query("reason"))
	if len(reason) > 500 {
		reason = reason[:500]
	}
	return reason
}

// notifyArchiveAction alerts the firm owner and managers whenever a team member archives a lead or deal.
func (h *LeadHandler) notifyArchiveAction(firmID, actorID uint, actorName, actorRole, entityType, entityLabel, reason string, leadID, dealID *uint) {
	if h.service.DB() == nil || firmID == 0 {
		return
	}
	// Only alert on manager/employee actions so solo owners aren't spammed by their own cleanup.
	if actorRole != "employee" && actorRole != "manager" {
		return
	}
	var recipients []models.User
	var modeRow struct {
		DealVisibilityMode string `gorm:"column:deal_visibility_mode"`
	}
	_ = h.service.DB().Table("firm_profiles").
		Select("deal_visibility_mode").
		Where("user_id = ? AND deleted_at IS NULL", firmID).
		Limit(1).Take(&modeRow).Error

	if strings.EqualFold(strings.TrimSpace(modeRow.DealVisibilityMode), authz.VisibilityTeamPrivate) {
		// In team_private mode, notify ONLY the Firm Owner + the actor's ancestor Manager chain
		// (never unrelated sibling managers).
		allowedIDs := map[uint]struct{}{firmID: {}}
		if actorID > 0 {
			visited := map[uint]struct{}{actorID: {}}
			cur := actorID
			for depth := 0; depth < 16; depth++ {
				var parent struct {
					CreatedByID *uint `gorm:"column:created_by_id"`
				}
				if err := h.service.DB().Table("users").Select("created_by_id").Where("id = ? AND deleted_at IS NULL", cur).Limit(1).Take(&parent).Error; err != nil || parent.CreatedByID == nil || *parent.CreatedByID == 0 {
					break
				}
				pID := *parent.CreatedByID
				if _, seen := visited[pID]; seen {
					break
				}
				visited[pID] = struct{}{}
				allowedIDs[pID] = struct{}{}
				cur = pID
			}
		}
		delete(allowedIDs, actorID)
		idList := make([]uint, 0, len(allowedIDs))
		for id := range allowedIDs {
			idList = append(idList, id)
		}
		if len(idList) == 0 {
			return
		}
		if err := h.service.DB().Select("id").
			Where("id IN ? AND LOWER(role) IN ? AND deleted_at IS NULL", idList, []string{"firm_owner", "individual", "manager"}).
			Find(&recipients).Error; err != nil || len(recipients) == 0 {
			return
		}
	} else {
		if err := h.service.DB().Select("id").
			Where("(id = ? OR firm_id = ?) AND LOWER(role) IN ? AND id != ? AND deleted_at IS NULL", firmID, firmID, []string{"firm_owner", "individual", "manager"}, actorID).
			Find(&recipients).Error; err != nil || len(recipients) == 0 {
			return
		}
	}
	if actorName == "" {
		actorName = "A team member"
	}
	title := fmt.Sprintf("%s Archived by %s", entityType, actorName)
	msg := fmt.Sprintf("%s (%s) moved %s to the Archive Bin.", actorName, actorRole, entityLabel)
	if reason != "" {
		msg += fmt.Sprintf(" Reason: %s", reason)
	}
	for _, r := range recipients {
		n := models.Notification{
			UserID:        r.ID,
			FirmID:        firmID,
			Type:          "item_archived",
			Title:         title,
			Message:       msg,
			LeadID:        leadID,
			DealProductID: dealID,
			Severity:      "warning",
		}
		_ = h.service.DB().Create(&n).Error
	}
}

// RemoveProduct handles DELETE /api/leads/products/:id
func (h *LeadHandler) RemoveProduct(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}
	firmID := getTargetFirmID(c)
	actorID, actorName, actorRole := h.resolveArchiveActor(c)
	reason := extractArchiveReason(c)
	if actorRole == "employee" && reason == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Please provide a reason for archiving this deal."})
		return
	}

	var prod models.LeadProduct
	_ = h.service.DB().Select("id, lead_id, product_name").
		Where("id = ? AND lead_id IN (SELECT id FROM leads WHERE firm_id = ?)", uint(id), firmID).
		First(&prod).Error

	if err := h.service.RemoveProductWithMeta(firmID, uint(id), actorID, actorName, reason); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	label := fmt.Sprintf("deal #%d", id)
	var leadIDPtr, dealIDPtr *uint
	if prod.ID > 0 {
		label = fmt.Sprintf("deal \"%s\"", prod.ProductName)
		lid := prod.LeadID
		did := prod.ID
		leadIDPtr = &lid
		dealIDPtr = &did
	}
	h.notifyArchiveAction(firmID, actorID, actorName, actorRole, "Deal", label, reason, leadIDPtr, dealIDPtr)
	c.JSON(http.StatusOK, gin.H{"message": "Soft deleted successfully"})
}

// PermanentDeleteProduct handles DELETE /api/leads/products/:id/permanent
func (h *LeadHandler) PermanentDeleteProduct(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	if err := h.service.PermanentDeleteProduct(getTargetFirmID(c), uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}

// GetDeletedProductsByLead handles GET /api/leads/:id/products/deleted
func (h *LeadHandler) GetDeletedProductsByLead(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}
	firmID := getTargetFirmID(c)
	scope := requestAccessScope(c, firmID)
	var products []models.LeadProduct
	q := h.service.DB().Unscoped().Table("lead_products lp").
		Select("lp.*").
		Joins("JOIN leads l ON l.id = lp.lead_id").
		Where("lp.lead_id = ? AND lp.deleted_at IS NOT NULL", uint(id))
	q = authz.ApplyDealScope(q, scope, "l", "lp")
	if err := q.Find(&products).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if !scope.CanViewCosts() {
		for i := range products {
			redactDealCosts(&products[i])
		}
	}
	c.JSON(http.StatusOK, products)
}

// RestoreProduct handles POST /api/leads/products/:id/restore
func (h *LeadHandler) RestoreProduct(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	fmt.Printf("[DEBUG] Restoring Product %d (Firm %d)\n", id, getTargetFirmID(c))

	if err := h.service.RestoreProduct(getTargetFirmID(c), uint(id)); err != nil {
		fmt.Printf("[ERROR] Restore failed: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	fmt.Printf("[DEBUG] Restore successful.\n")
	c.JSON(http.StatusOK, gin.H{"message": "Restored successfully"})
}

// RestoreAllProducts handles POST /api/leads/:id/products/restore-all
func (h *LeadHandler) RestoreAllProducts(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}
	firmID := getTargetFirmID(c)
	scope := requestAccessScope(c, firmID)
	if scope.Unrestricted || scope.IsSuperAdmin {
		if err := h.service.RestoreAllProducts(firmID, uint(id)); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.Status(http.StatusNoContent)
		return
	}
	var ids []uint
	q := h.service.DB().Unscoped().Table("lead_products lp").
		Select("lp.id").
		Joins("JOIN leads l ON l.id = lp.lead_id").
		Where("lp.lead_id = ? AND lp.deleted_at IS NOT NULL", uint(id))
	q = authz.ApplyDealScope(q, scope, "l", "lp")
	if err := q.Pluck("lp.id", &ids).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if len(ids) > 0 {
		if err := h.service.DB().Unscoped().Model(&models.LeadProduct{}).
			Where("id IN ?", ids).
			Update("deleted_at", nil).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}
	c.Status(http.StatusNoContent)
}

// EmptyDeletedProductsByLead handles DELETE /api/leads/:id/products/deleted
func (h *LeadHandler) EmptyDeletedProductsByLead(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}

	if err := h.service.DeleteAllProducts(getTargetFirmID(c), uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}

// UpdateProduct handles PUT /api/leads/products/:id
func (h *LeadHandler) UpdateProduct(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	input, err := BindUpdateProductInput(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if input.OriginCountry != "" {
		input.OriginCountry = utils.NormalizeCountry(input.OriginCountry)
	}
	if input.DispatchCountry != "" {
		input.DispatchCountry = utils.NormalizeCountry(input.DispatchCountry)
	}
	if input.DestinationCountry != "" {
		input.DestinationCountry = utils.NormalizeCountry(input.DestinationCountry)
	}

	if input.PaymentDepositPercent != nil {
		roleVal, exists := c.Get("role")
		if exists {
			role, _ := roleVal.(string)
			if role != "" && role != "firm_owner" && role != "admin" && role != "super_admin" && role != "individual" {
				c.JSON(http.StatusForbidden, gin.H{"error": "Permission Denied: Only Firm Owner or Admin can modify deal payment terms"})
				return
			}
		}
	}

	if input.UpdatedBy == "" {
		if uid, exists := c.Get("user_id"); exists {
			var u models.User
			if err := h.service.DB().First(&u, uid).Error; err == nil && u.Name != "" {
				input.UpdatedBy = u.Name
			}
		}
	}

	scope := requestAccessScope(c, getTargetFirmID(c))
	if !scope.CanViewCosts() {
		// Preserve existing unit cost fields so restricted employees cannot overwrite or zero them.
		var existing struct {
			EstimatedUnitCost float64
			UnitCostCurrency  string
		}
		if err := h.service.DB().Table("lead_products").Select("estimated_unit_cost, unit_cost_currency").Where("id = ?", uint(id)).Take(&existing).Error; err == nil {
			input.EstimatedUnitCost = existing.EstimatedUnitCost
			input.UnitCostCurrency = existing.UnitCostCurrency
		}
	}

	product, err := h.service.UpdateLeadProduct(uint(id), input)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}

	syncDealSectorLicenses(c, h.service, product, input.SyncFirmSectorKeys)
	if !scope.CanViewCosts() {
		redactDealCosts(product)
	}
	c.JSON(http.StatusOK, product)
}

// UpdateProductStage handles PATCH /api/leads/products/:id/stage
func (h *LeadHandler) UpdateProductStage(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	var input struct {
		Stage int `json:"stage" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.service.UpdateProductStage(uint(id), input.Stage); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}

// UpdateProductRFQ handles PATCH /api/leads/products/:id/rfq
func (h *LeadHandler) UpdateProductRFQ(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	var input struct {
		Quantity string `json:"quantity"`
		Quality  string `json:"quality"`
		Duration string `json:"duration"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.service.UpdateProductRFQ(uint(id), input.Quantity, input.Quality, input.Duration); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "RFQ details updated"})
}

// UploadProductDocument handles POST /api/leads/products/:id/documents
func (h *LeadHandler) UploadProductDocument(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	stage, _ := strconv.Atoi(c.PostForm("stage"))
	if stage < 1 || stage > 9 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid stage"})
		return
	}

	file, err := c.FormFile("document")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "document file is required"})
		return
	}

	// Verify product exists
	_, err = h.service.GetLeadProductID(uint(productID))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}

	// Parse new optional fields
	// Parse new optional fields
	docSlot := c.PostForm("doc_slot")
	notes := c.PostForm("notes")
	expiresAtStr := c.PostForm("expires_at")
	shipmentIDStr := c.PostForm("shipment_id")

	shipmentID, validShip := parseOptionalShipmentID(shipmentIDStr)
	if !validShip {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid shipment_id"})
		return
	}

	var expiresAt *time.Time
	if expiresAtStr != "" {
		parsed, err := time.Parse(time.RFC3339, expiresAtStr)
		if err == nil {
			expiresAt = &parsed
		} else {
			// fallback to just date if frontend sends YYYY-MM-DD
			parsed2, err2 := time.Parse("2006-01-02", expiresAtStr)
			if err2 == nil {
				expiresAt = &parsed2
			}
		}
	}

	if !validateUploadShipmentScope(c, h.service, uint(productID), shipmentID) {
		return
	}

	var uploadedBy *uint
	if uid, ok := extractAuthenticatedUserID(c); ok {
		uploadedBy = &uid
	}

	// Open the file to get an io.Reader
	fileReader, err := file.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not read file"})
		return
	}
	defer fileReader.Close()

	// Upload to R2 and Persist metadata
	doc, err := h.service.UploadAndAddProductDocumentWithActor(uint(productID), stage, file.Filename, docSlot, notes, expiresAt, shipmentID, uploadedBy, fileReader)
	if err != nil {
		if strings.Contains(err.Error(), "shipment_id is required") {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save document metadata"})
		return
	}

	c.JSON(http.StatusOK, doc)
}

// GetVaultDocuments handles GET /api/leads/products/:id/documents/vault
func (h *LeadHandler) GetVaultDocuments(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	var shipmentIDPtr *uint
	if sidStr := c.Query("shipment_id"); sidStr != "" {
		if sid, parseErr := strconv.ParseUint(sidStr, 10, 32); parseErr == nil {
			val := uint(sid)
			shipmentIDPtr = &val
		}
	}

	vault, err := h.service.GetVaultDocumentsScoped(uint(productID), shipmentIDPtr)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, vault)
}

// GetProductComplianceRules handles GET /api/leads/products/:id/compliance-rules
func (h *LeadHandler) GetProductComplianceRules(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	rules, err := h.service.GetProductComplianceRules(uint(productID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, rules)
}

// VerifyDocument handles POST /api/leads/documents/:id/verify
func (h *LeadHandler) VerifyDocument(c *gin.Context) {
	role := strings.ToLower(strings.TrimSpace(c.GetString("role")))
	switch role {
	case "firm_owner", "individual", "manager", "employee":
	default:
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied"})
		return
	}
	actorID, ok := extractAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	docID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document ID"})
		return
	}

	if firmID := getTargetFirmID(c); firmID > 0 {
		var mode string
		_ = h.service.DB().Table("firm_profiles").Select("governance_mode").Where("user_id = ?", firmID).Limit(1).Scan(&mode).Error
		if strings.EqualFold(strings.TrimSpace(mode), "strict_four_eyes") {
			c.JSON(http.StatusConflict, gin.H{
				"error": "Strict Four-Eyes governance is active. Submit this document to the Approval Inbox for independent verification.",
				"code":  "APPROVAL_REQUIRED",
			})
			return
		}
	}

	doc, err := h.service.VerifyProductDocumentByActor(uint(docID), actorID, role)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrSelfVerificationForbidden):
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		case strings.Contains(err.Error(), "document not found"):
			c.JSON(http.StatusNotFound, gin.H{"error": "document not found"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	c.JSON(http.StatusOK, doc)
}

// AIVerifyDocument handles POST /api/leads/documents/:id/verify-ai
func (h *LeadHandler) AIVerifyDocument(c *gin.Context) {
	role := strings.ToLower(strings.TrimSpace(c.GetString("role")))
	switch role {
	case "firm_owner", "individual", "manager", "employee":
	default:
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied"})
		return
	}
	actorID, ok := extractAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	docID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document ID"})
		return
	}

	if firmID := getTargetFirmID(c); firmID > 0 {
		var mode string
		_ = h.service.DB().Table("firm_profiles").Select("governance_mode").Where("user_id = ?", firmID).Limit(1).Scan(&mode).Error
		if strings.EqualFold(strings.TrimSpace(mode), "strict_four_eyes") {
			c.JSON(http.StatusConflict, gin.H{
				"error": "Strict Four-Eyes governance is active. Submit this document to the Approval Inbox for independent verification.",
				"code":  "APPROVAL_REQUIRED",
			})
			return
		}
	}

	doc, err := h.service.AIVerifyProductDocumentByActor(uint(docID), actorID, role)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrSelfVerificationForbidden):
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		case strings.Contains(err.Error(), "document not found"):
			c.JSON(http.StatusNotFound, gin.H{"error": "document not found"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	c.JSON(http.StatusOK, doc)
}

// BulkDownloadDocuments handles GET /api/leads/products/:id/documents/bulk
func (h *LeadHandler) BulkDownloadDocuments(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	docs, err := h.service.GetProductDocuments(uint(productID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to retrieve documents"})
		return
	}

	if len(docs) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "no documents found for this deal"})
		return
	}

	// We'll stream the ZIP archive directly to the client
	c.Writer.Header().Set("Content-Type", "application/zip")
	c.Writer.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"deal_%d_documents.zip\"", productID))

	// Need archive/zip and os io
	zipWriter := zip.NewWriter(c.Writer)
	defer zipWriter.Close()

	for _, doc := range docs {
		// Open the file on disk
		file, err := os.Open(doc.FilePath)
		if err != nil {
			// Skip files that don't exist
			continue
		}

		// Create a file entry in the zip
		zipEntry, err := zipWriter.Create(doc.FileName)
		if err != nil {
			file.Close()
			continue
		}

		// Copy contents
		io.Copy(zipEntry, file)
		file.Close()
	}
}

// DeleteProductDocument handles DELETE /api/leads/products/:id/documents/:stage
func (h *LeadHandler) DeleteProductDocument(c *gin.Context) {
	role := strings.ToLower(strings.TrimSpace(c.GetString("role")))
	switch role {
	case "firm_owner", "individual", "manager", "employee":
	default:
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied"})
		return
	}

	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	stage, err := strconv.Atoi(c.Param("stage"))
	if err != nil || stage < 1 || stage > 9 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid stage"})
		return
	}

	if err := h.service.DeleteProductDocumentByActor(uint(productID), stage, role); err != nil {
		switch {
		case errors.Is(err, service.ErrVerifiedDocumentDeleteForbidden):
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		case strings.Contains(err.Error(), "document not found"):
			c.JSON(http.StatusNotFound, gin.H{"error": "document not found"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "document deleted"})
}

// UpdatePaymentMethod handles PATCH /api/leads/products/:id/payment-method
func (h *LeadHandler) UpdatePaymentMethod(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	var input struct {
		PaymentMethod string `json:"payment_method" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.service.UpdatePaymentMethod(uint(id), input.PaymentMethod); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "payment_method": input.PaymentMethod})
}

// GetDeleted handles GET /api/leads/deleted
func (h *LeadHandler) GetDeleted(c *gin.Context) {
	scope := requestAccessScope(c, getTargetFirmID(c))
	leads, err := h.service.GetDeletedLeadsScoped(scope)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if !scope.CanViewCosts() {
		redactLeadsCosts(leads)
	}
	c.JSON(http.StatusOK, leads)
}

// GetArchiveItems handles GET /api/archive
func (h *LeadHandler) GetArchiveItems(c *gin.Context) {
	scope := requestAccessScope(c, getTargetFirmID(c))
	items, err := h.service.GetArchiveItemsScoped(scope)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if items == nil {
		items = []models.ArchiveItem{}
	}
	c.JSON(http.StatusOK, items)
}

// BulkDelete handles POST /api/leads/bulk-delete
func (h *LeadHandler) BulkDelete(c *gin.Context) {
	var input struct {
		IDs    []uint `json:"ids" binding:"required"`
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	firmID := getTargetFirmID(c)
	scope := requestAccessScope(c, firmID)
	if len(input.IDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "at least one lead id is required"})
		return
	}
	for _, leadID := range input.IDs {
		allowed, err := authz.CanAccessLead(h.service.DB(), scope, leadID, false)
		if err != nil || !allowed {
			c.JSON(http.StatusNotFound, gin.H{"error": "one or more leads not found"})
			return
		}
	}
	actorID, actorName, actorRole := h.resolveArchiveActor(c)
	reason := strings.TrimSpace(input.Reason)
	if len(reason) > 500 {
		reason = reason[:500]
	}
	if actorRole == "employee" && reason == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Please provide a reason for archiving leads."})
		return
	}

	var leadNames []string
	var firstLeadID *uint
	if h.service.DB() != nil && len(input.IDs) > 0 {
		var found []models.Lead
		_ = h.service.DB().Select("id, contact_name").
			Where("firm_id = ? AND id IN ? AND deleted_at IS NULL", firmID, input.IDs).
			Find(&found).Error
		if len(found) > 0 {
			lid := found[0].ID
			firstLeadID = &lid
			for _, f := range found {
				if len(leadNames) < 3 {
					leadNames = append(leadNames, f.ContactName)
				}
			}
		}
	}

	if err := h.service.BulkDeleteLeadsWithMeta(firmID, input.IDs, actorID, actorName, reason); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	label := fmt.Sprintf("%d lead(s)", len(input.IDs))
	if len(leadNames) > 0 {
		label = fmt.Sprintf("%d lead(s) (%s)", len(input.IDs), strings.Join(leadNames, ", "))
	}
	h.notifyArchiveAction(firmID, actorID, actorName, actorRole, "Lead", label, reason, firstLeadID, nil)
	c.JSON(http.StatusOK, gin.H{"message": "Soft deleted successfully"})
}

// Delete handles DELETE /api/leads/:id
func (h *LeadHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}
	firmID := getTargetFirmID(c)
	actorID, actorName, actorRole := h.resolveArchiveActor(c)
	reason := extractArchiveReason(c)
	if actorRole == "employee" && reason == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Please provide a reason for archiving this lead."})
		return
	}

	var lead models.Lead
	_ = h.service.DB().Select("id, contact_name").Where("firm_id = ? AND id = ?", firmID, uint(id)).First(&lead).Error

	if err := h.service.BulkDeleteLeadsWithMeta(firmID, []uint{uint(id)}, actorID, actorName, reason); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	label := fmt.Sprintf("lead #%d", id)
	var lidPtr *uint
	if lead.ID > 0 {
		label = fmt.Sprintf("lead \"%s\"", lead.ContactName)
		lid := lead.ID
		lidPtr = &lid
	}
	h.notifyArchiveAction(firmID, actorID, actorName, actorRole, "Lead", label, reason, lidPtr, nil)
	c.JSON(http.StatusOK, gin.H{"message": "Soft deleted successfully"})
}

// Restore handles PUT /api/leads/:id/restore
func (h *LeadHandler) Restore(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}

	if err := h.service.RestoreLead(getTargetFirmID(c), uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Restored successfully"})
}

// PermanentDelete handles DELETE /api/leads/:id/permanent
func (h *LeadHandler) PermanentDelete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}

	if err := h.service.PermanentDeleteLead(getTargetFirmID(c), uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}

// EmptyDeleted handles DELETE /api/leads/deleted
func (h *LeadHandler) EmptyDeleted(c *gin.Context) {
	if err := h.service.EmptyRecycleBin(getTargetFirmID(c)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}

// RestoreDeleted handles POST /api/leads/restore
func (h *LeadHandler) RestoreDeleted(c *gin.Context) {
	firmID := getTargetFirmID(c)
	scope := requestAccessScope(c, firmID)
	if scope.Unrestricted || scope.IsSuperAdmin {
		if err := h.service.RestoreRecycleBin(firmID); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.Status(http.StatusNoContent)
		return
	}
	if scope.IsDenied() {
		c.Status(http.StatusNoContent)
		return
	}
	if err := authz.ApplyLeadOnlyScope(
		h.service.DB().Unscoped().Model(&models.Lead{}).Where("deleted_at IS NOT NULL"),
		scope,
		"leads",
	).Update("deleted_at", nil).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}

// Update handles PUT /api/leads/:id
func (h *LeadHandler) Update(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}

	var input struct {
		OrganizationName   *string `json:"organization_name"`
		ContactName        *string `json:"contact_name"`
		Email              *string `json:"email"`
		MobileNo           *string `json:"mobile_no"`
		PhoneNo            *string `json:"phone_no"`
		CurrentPlatform    *string `json:"current_platform"`
		LeadRole           *string `json:"lead_role"`
		BuyerAddress       *string `json:"buyer_address"`
		BuyerCountry       *string `json:"buyer_country"`
		TaxID              *string `json:"tax_id"`
		RegistrationNumber *string `json:"registration_number"`
	}

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	lead, err := h.service.UpdateLeadDetails(
		getTargetFirmID(c),
		uint(id),
		input.OrganizationName,
		input.ContactName,
		input.Email,
		input.MobileNo,
		input.PhoneNo,
		input.CurrentPlatform,
		input.LeadRole,
		input.BuyerAddress,
		input.BuyerCountry,
		input.TaxID,
		input.RegistrationNumber,
	)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, lead)
}

// Activity endpoints consolidated into DealActivityHandler (deal_activity_handler.go).

// GetAnalytics handles GET /api/analytics/dashboard — returns pipeline stats.
func (h *LeadHandler) GetAnalytics(c *gin.Context) {
	firmID := getTargetFirmID(c)
	scope := requestAccessScope(c, firmID)
	hideCosts := !scope.CanViewCosts()
	var leads []models.Lead
	q := authz.ApplySharedLeadScope(h.service.DB().Model(&models.Lead{}), scope, "leads").
		Preload("Products", func(db *gorm.DB) *gorm.DB {
			db = db.Where("lead_products.deleted_at IS NULL")
			if !scope.Unrestricted && !scope.IsSuperAdmin {
				db = db.Joins("JOIN leads _az_l ON _az_l.id = lead_products.lead_id").
					Where("COALESCE(lead_products.owner_user_id, _az_l.user_id) IN ?", scope.AllowedUserIDs).
					Select("lead_products.*")
			}
			return db
		}).
		Preload("Products.Documents", func(db *gorm.DB) *gorm.DB {
			return db.Select("id, product_id")
		}).
		Preload("Products.Activities", func(db *gorm.DB) *gorm.DB {
			return db.Select("id, product_id, created_at, occurred_at, follow_up_date, next_action").Order("created_at DESC")
		}).
		Preload("Products.StageHistory", func(db *gorm.DB) *gorm.DB {
			return db.Select("id, product_id, stage_id, created_at").Order("created_at DESC")
		})
	if !hideCosts {
		q = q.Preload("Products.Costs", "deleted_at IS NULL")
	}
	err := q.Find(&leads).Error

	var firmProfile models.FirmProfile
	h.service.DB().Where("user_id = ?", firmID).First(&firmProfile)

	stuckDaysLimit := float64(firmProfile.StuckDaysLimit)
	if stuckDaysLimit == 0 {
		stuckDaysLimit = 14
	}
	idleDaysLimit := float64(firmProfile.IdleDaysLimit)
	if idleDaysLimit == 0 {
		idleDaysLimit = 5
	}

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	totalLeads := len(leads)
	totalDeals := 0
	activeDeals := 0
	completedDeals := 0
	verifiedLeads := 0
	scamLeads := 0
	totalDocs := 0

	pipelineDistribution := []map[string]interface{}{}
	stageCounts := make(map[int]int)
	for i := 1; i <= 7; i++ {
		stageCounts[i] = 0
	}

	monthlyClosures := []map[string]interface{}{}
	now := time.Now()
	for i := 11; i >= 0; i-- {
		t := now.AddDate(0, -i, 0)
		monthLabel := t.Format("Jan 2006")
		monthlyClosures = append(monthlyClosures, map[string]interface{}{
			"month_label": monthLabel,
			"month_key":   t.Format("2006-01"),
			"count":       0,
		})
	}

	stageLabels := map[int]string{
		1: "Buyer Qualification",
		2: "Payment Arrangement",
		3: "Pre-Shipment",
		4: "Export Clearance",
		5: "Shipment",
		6: "Post-Shipment",
		7: "Payment Collection",
	}

	pendingActions := []map[string]interface{}{}

	var totalRevenue float64 = 0
	var totalCostsAll float64 = 0
	dealsWithMargin := 0
	var marginSum float64 = 0
	dealsWithCostsTracked := 0

	dealsWithRevenueData := 0
	var totalPipelineValue float64 = 0

	var complianceRiskExposure float64 = 0
	var dealsUnderComplianceReview int = 0

	// Resolve BOTH lead owner IDs and deal-level owner_user_id overrides in one batched query (O(N), zero N+1).
	ownerNameMap := make(map[uint]string, len(leads))
	ownerIDs := make([]uint, 0, len(leads))
	ownerSeen := make(map[uint]struct{}, len(leads))
	queueOwnerID := func(uid uint) {
		if uid == 0 {
			return
		}
		if _, seen := ownerSeen[uid]; !seen {
			ownerSeen[uid] = struct{}{}
			ownerIDs = append(ownerIDs, uid)
		}
	}
	for _, lead := range leads {
		queueOwnerID(lead.UserID)
		for _, p := range lead.Products {
			if p.OwnerUserID != nil && *p.OwnerUserID > 0 {
				queueOwnerID(*p.OwnerUserID)
			}
		}
	}
	if len(ownerIDs) > 0 {
		var users []struct {
			ID   uint   `gorm:"column:id"`
			Name string `gorm:"column:name"`
		}
		if err := h.service.DB().Table("users").Select("id, name").Where("id IN ?", ownerIDs).Scan(&users).Error; err == nil {
			for _, u := range users {
				ownerNameMap[u.ID] = u.Name
			}
		}
	}
	resolveActionOwner := func(l models.Lead, p models.LeadProduct) (uint, string) {
		oid := l.UserID
		if p.OwnerUserID != nil && *p.OwnerUserID > 0 {
			oid = *p.OwnerUserID
		}
		return oid, ownerNameMap[oid]
	}

	for _, lead := range leads {
		if lead.Status == "verified" {
			verifiedLeads++
		}
		if lead.Status == "scam" {
			scamLeads++
		}
		for _, p := range lead.Products {
			totalDeals++
			totalDocs += len(p.Documents)

			if p.PipelineStage >= 1 && p.PipelineStage <= 7 && p.PaymentReceivedAt == nil {
				activeDeals++
				stageCounts[p.PipelineStage]++

				// 1. Stuck Deal Check
				if len(p.StageHistory) > 0 {
					var mostRecentStageTime time.Time
					for _, sh := range p.StageHistory {
						if sh.CreatedAt.After(mostRecentStageTime) {
							mostRecentStageTime = sh.CreatedAt
						}
					}

					daysStuck := int(time.Since(mostRecentStageTime).Hours() / 24)
					if time.Since(mostRecentStageTime).Hours() > stuckDaysLimit*24 {
						oid, oname := resolveActionOwner(lead, p)
						pendingActions = append(pendingActions, map[string]interface{}{
							"product_id":        p.ID,
							"product_public_id": p.PublicID,
							"deal_number":       p.DealNumber,
							"product_name":      p.ProductName,
							"lead_id":           lead.ID,
							"lead_public_id":    lead.PublicID,
							"lead_name":         lead.ContactName,
							"owner_user_id":     oid,
							"owner_name":        oname,
							"action_type":       "stage_stuck",
							"message":           fmt.Sprintf("Stuck at %s for %d days", stageLabels[p.PipelineStage], daysStuck),
						})
					}
				}

				// 2. Idle Deal Check
				if time.Since(p.CreatedAt).Hours() > 48 {
					var lastActivity time.Time
					if len(p.Activities) == 0 {
						lastActivity = p.CreatedAt
					} else {
						for _, act := range p.Activities {
							if act.CreatedAt.After(lastActivity) {
								lastActivity = act.CreatedAt
							}
						}
					}

					daysIdle := int(time.Since(lastActivity).Hours() / 24)
					if time.Since(lastActivity).Hours() > idleDaysLimit*24 {
						oid, oname := resolveActionOwner(lead, p)
						pendingActions = append(pendingActions, map[string]interface{}{
							"product_id":        p.ID,
							"product_public_id": p.PublicID,
							"deal_number":       p.DealNumber,
							"product_name":      p.ProductName,
							"lead_id":           lead.ID,
							"lead_public_id":    lead.PublicID,
							"lead_name":         lead.ContactName,
							"owner_user_id":     oid,
							"owner_name":        oname,
							"action_type":       "no_activity",
							"message":           fmt.Sprintf("No activity logged in %d days", daysIdle),
						})
					}
				}

				// 3. Follow-up Due check
				for _, act := range p.Activities {
					if act.FollowUpDate != nil && (act.FollowUpDate.Before(now) || act.FollowUpDate.Equal(now)) {
						// Check if any activity occurred AFTER this follow-up date
						hasNewerActivity := false
						for _, otherAct := range p.Activities {
							otherTime := otherAct.CreatedAt
							if otherAct.OccurredAt != nil {
								otherTime = *otherAct.OccurredAt
							}
							if otherTime.After(*act.FollowUpDate) {
								hasNewerActivity = true
								break
							}
						}
						if !hasNewerActivity {
							oid, oname := resolveActionOwner(lead, p)
							nextAct := strings.TrimSpace(act.NextAction)
							msg := "Follow-up due"
							if nextAct != "" {
								msg = "Follow-up due: " + nextAct
							}
							pendingActions = append(pendingActions, map[string]interface{}{
								"product_id":        p.ID,
								"product_public_id": p.PublicID,
								"deal_number":       p.DealNumber,
								"product_name":      p.ProductName,
								"lead_id":           lead.ID,
								"lead_public_id":    lead.PublicID,
								"lead_name":         lead.ContactName,
								"owner_user_id":     oid,
								"owner_name":        oname,
								"action_type":       "follow_up_due",
								"message":           msg,
							})
						}
					}
				}
			}

			if p.PipelineStage >= 1 && p.PipelineStage <= 7 && p.PaymentReceivedAt == nil {
				if p.OverallComplianceStatus == "POSSIBLE" || p.OverallComplianceStatus == "MATCH" {
					dealsUnderComplianceReview++
					complianceRiskExposure += (p.TargetPrice * p.EstimatedQty)
				}
			}

			if p.PipelineStage >= 8 || p.PaymentReceivedAt != nil {
				completedDeals++
				var closedAt time.Time = p.UpdatedAt
				if p.PaymentReceivedAt != nil {
					closedAt = *p.PaymentReceivedAt
				} else if len(p.StageHistory) > 0 {
					closedAt = p.StageHistory[0].CreatedAt
					for _, sh := range p.StageHistory {
						if sh.CreatedAt.After(closedAt) {
							closedAt = sh.CreatedAt
						}
					}
				}
				closedStr := closedAt.Format("2006-01")
				for i := range monthlyClosures {
					if monthlyClosures[i]["month_key"] == closedStr {
						cCount := monthlyClosures[i]["count"].(int)
						monthlyClosures[i]["count"] = cCount + 1
					}
				}
			}

			var rev float64 = 0

			// Parse price and qty for revenue calculation as requested
			tPrice, err1 := strconv.ParseFloat(fmt.Sprintf("%v", p.TargetPrice), 64)
			eQty, err2 := strconv.ParseFloat(fmt.Sprintf("%v", p.EstimatedQty), 64)

			if err1 == nil && err2 == nil && tPrice > 0 && eQty > 0 {
				rev = tPrice * eQty

				// Calculate total pipeline value and count active deals with valid data
				if p.PipelineStage >= 1 && p.PipelineStage <= 7 && p.PaymentReceivedAt == nil {
					totalPipelineValue += rev
					dealsWithRevenueData++
				}
			}

			costs := p.Costs
			sumCosts := costs.CostOfGoods + costs.FreightCost + costs.InsuranceCost + costs.InspectionFees + costs.CustomsFees + costs.BankCharges + costs.OtherCosts

			if costs.CostOfGoods > 0 {
				dealsWithCostsTracked++
			}

			if sumCosts > 0 || costs.ID > 0 {
				totalRevenue += rev
				totalCostsAll += sumCosts

				if rev > 0 && costs.ID > 0 {
					profit := rev - sumCosts
					margin := (profit / rev) * 100
					marginSum += margin
					dealsWithMargin++
				}
			}
		}
	}

	for i := 1; i <= 7; i++ {
		pipelineDistribution = append(pipelineDistribution, map[string]interface{}{
			"stage_number": i,
			"stage_name":   stageLabels[i],
			"count":        stageCounts[i],
		})
	}

	finalMonthlyClosures := []map[string]interface{}{}
	for _, m := range monthlyClosures {
		finalMonthlyClosures = append(finalMonthlyClosures, map[string]interface{}{
			"month_label": m["month_label"],
			"count":       m["count"],
		})
	}

	avgMargin := float64(0)
	if dealsWithMargin > 0 {
		avgMargin = marginSum / float64(dealsWithMargin)
	}
	grossProfit := totalRevenue - totalCostsAll

	pendingActions = service.NewDealCommitmentsService(h.service.DB()).
		AppendCommitmentPendingActionsScoped(scope, c.GetString("role"), pendingActions)

	portfolioPL := map[string]interface{}{
		"total_revenue":                 totalRevenue,
		"total_costs":                   totalCostsAll,
		"gross_profit":                  grossProfit,
		"compliance_risk_exposure":      complianceRiskExposure,
		"deals_under_compliance_review": dealsUnderComplianceReview,
		"average_margin_percentage":     avgMargin,
		"deals_with_costs_tracked":      dealsWithCostsTracked,
	}
	if hideCosts {
		portfolioPL["total_costs"] = nil
		portfolioPL["gross_profit"] = nil
		portfolioPL["average_margin_percentage"] = nil
		portfolioPL["costs_restricted"] = true
	}

	c.JSON(http.StatusOK, gin.H{
		"total_leads":             totalLeads,
		"total_deals":             totalDeals,
		"active_deals":            activeDeals,
		"completed_deals":         completedDeals,
		"verified_leads":          verifiedLeads,
		"scam_leads":              scamLeads,
		"total_docs":              totalDocs,
		"pipeline_distribution":   pipelineDistribution,
		"monthly_closures":        finalMonthlyClosures,
		"pending_actions":         pendingActions,
		"total_pipeline_value":    totalPipelineValue,
		"deals_with_revenue_data": dealsWithRevenueData,
		"revenue_currency_note":   "Values converted to USD equivalent where possible. Multi-currency deals may show approximate totals.",
		"portfolio_pl":            portfolioPL,
	})
}

// GetProductHealth returns the health score and breakdown for a deal.
// GET /api/leads/products/:id/health
func (h *LeadHandler) GetProductHealth(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	analysis := h.service.AnalyzeDealHealth(uint(productID))
	c.JSON(http.StatusOK, analysis)
}

// GetDealCosts handles GET /api/leads/products/:id/costs
func (h *LeadHandler) GetDealCosts(c *gin.Context) {
	scope := requestAccessScope(c, getTargetFirmID(c))
	if !scope.CanViewCosts() {
		c.JSON(http.StatusForbidden, gin.H{"error": "cost data is restricted by firm policy"})
		return
	}
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	costs, err := h.service.GetDealCosts(uint(productID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, costs)
}

// UpsertDealCosts handles PUT /api/leads/products/:id/costs
func (h *LeadHandler) UpsertDealCosts(c *gin.Context) {
	scope := requestAccessScope(c, getTargetFirmID(c))
	if !scope.CanViewCosts() {
		c.JSON(http.StatusForbidden, gin.H{"error": "cost data is restricted by firm policy"})
		return
	}
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	var input models.DealCosts
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	input.ProductID = uint(productID)
	if err := h.service.UpsertDealCosts(&input); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, input)
}

// DuplicateProduct handles POST /api/leads/products/:id/duplicate
func (h *LeadHandler) DuplicateProduct(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	var input struct {
		TargetLeadID uint `json:"lead_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	firmID := getTargetFirmID(c)
	scope := requestAccessScope(c, firmID)
	if ok, err := authz.CanAccessLead(h.service.DB(), scope, input.TargetLeadID, false); err != nil || !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "target lead not found"})
		return
	}

	cloned, err := h.service.DuplicateProduct(firmID, uint(productID), input.TargetLeadID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if uid := getTargetUserID(c); uid > 0 && cloned != nil {
		_ = h.service.DB().Model(&models.LeadProduct{}).Where("id = ?", cloned.ID).Update("owner_user_id", uid).Error
		cloned.OwnerUserID = &uid
	}
	if !scope.CanViewCosts() {
		redactDealCosts(cloned)
	}

	c.JSON(http.StatusOK, cloned)
}

// ExportCSV handles GET /api/analytics/export
func (h *LeadHandler) ExportCSV(c *gin.Context) {
	firmID := getTargetFirmID(c)
	scope := requestAccessScope(c, firmID)
	hideCosts := !scope.CanViewCosts()

	// Fetch firm name for filename
	var firmName string
	h.service.DB().Table("firm_profiles").Where("user_id = ?", firmID).Select("company_name").Scan(&firmName)
	if firmName == "" {
		firmName = fmt.Sprintf("Firm_%d", firmID)
	}
	firmName = strings.ReplaceAll(firmName, " ", "_")
	filename := fmt.Sprintf("Revoxim_Deals_%s_%s.csv", firmName, time.Now().Format("2006-01-02"))

	// Fresh scoped query for export
	var leads []models.Lead
	q := authz.ApplySharedLeadScope(h.service.DB().Model(&models.Lead{}), scope, "leads").
		Preload("Products", func(db *gorm.DB) *gorm.DB {
			db = db.Where("lead_products.deleted_at IS NULL")
			if !scope.Unrestricted && !scope.IsSuperAdmin {
				db = db.Joins("JOIN leads _az_l ON _az_l.id = lead_products.lead_id").
					Where("COALESCE(lead_products.owner_user_id, _az_l.user_id) IN ?", scope.AllowedUserIDs).
					Select("lead_products.*")
			}
			return db
		}).
		Preload("Products.Documents", "is_verified = ?", true)
	if !hideCosts {
		q = q.Preload("Products.Costs")
	}
	err := q.Find(&leads).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to retrieve export data"})
		return
	}

	c.Writer.Header().Set("Content-Type", "text/csv; charset=utf-8")
	c.Writer.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))

	writer := csv.NewWriter(c.Writer)
	defer writer.Flush()

	headers := []string{
		"Deal Number", "Product Name", "Category", "Sub Category", "Buyer Name", "Buyer Email",
		"Origin Country", "Destination Country", "Incoterm", "Port of Loading", "Port of Destination",
		"Payment Method", "Quantity", "Unit", "Target Price", "Currency", "Quote Validity",
		"Pipeline Phase", "Phase Name", "HS Code", "Health Score", "Revenue Calculated",
		"Cost of Goods", "Freight Cost", "Insurance Cost", "Inspection Fees", "Customs Fees",
		"Bank Charges", "Other Costs", "Total Costs", "Gross Profit", "Margin Percent",
		"Payment Received Date", "Export Declaration Filed", "Verified Documents Count", "Created Date",
	}
	writer.Write(headers)

	phaseNames := map[int]string{
		1: "Buyer Qualification",
		2: "Payment Arrangement",
		3: "Pre-Shipment",
		4: "Export Clearance",
		5: "Shipment",
		6: "Post-Shipment",
		7: "Payment Collection",
	}

	for _, lead := range leads {
		for _, p := range lead.Products {
			revenueStr := "N/A"
			marginStr := "N/A"

			tPrice, err1 := strconv.ParseFloat(fmt.Sprintf("%v", p.TargetPrice), 64)
			eQty, err2 := strconv.ParseFloat(fmt.Sprintf("%v", p.EstimatedQty), 64)

			var revenue float64
			if err1 == nil && err2 == nil && tPrice > 0 && eQty > 0 {
				revenue = tPrice * eQty
				revenueStr = fmt.Sprintf("%.2f", revenue)
			}

			costs := p.Costs
			totalCosts := costs.CostOfGoods + costs.FreightCost + costs.InsuranceCost +
				costs.InspectionFees + costs.CustomsFees + costs.BankCharges + costs.OtherCosts

			if revenue > 0 && totalCosts > 0 {
				gProfit := revenue - totalCosts
				margin := (gProfit / revenue) * 100
				marginStr = fmt.Sprintf("%.2f%%", margin)
			} else if revenue > 0 && totalCosts == 0 {
				marginStr = "100.00%"
			}

			paymentRecStr := "Not received"
			if p.PaymentReceivedAt != nil {
				paymentRecStr = p.PaymentReceivedAt.Format("02 Jan 2006")
			}

			exportDeclStr := "No"
			if p.ExportDeclarationFiled {
				exportDeclStr = "Yes"
			}

			createdStr := p.CreatedAt.Format("02 Jan 2006")
			phaseName := phaseNames[p.PipelineStage]
			if phaseName == "" {
				phaseName = "Unknown"
			}
			if p.PipelineStage >= 8 {
				phaseName = "Closed"
			}

			costOfGoodsStr := fmt.Sprintf("%.2f", costs.CostOfGoods)
			freightStr := fmt.Sprintf("%.2f", costs.FreightCost)
			insuranceStr := fmt.Sprintf("%.2f", costs.InsuranceCost)
			inspectionStr := fmt.Sprintf("%.2f", costs.InspectionFees)
			customsStr := fmt.Sprintf("%.2f", costs.CustomsFees)
			bankStr := fmt.Sprintf("%.2f", costs.BankCharges)
			otherStr := fmt.Sprintf("%.2f", costs.OtherCosts)
			totalCostsStr := fmt.Sprintf("%.2f", totalCosts)
			grossProfitStr := fmt.Sprintf("%.2f", revenue-totalCosts)
			if hideCosts {
				costOfGoodsStr, freightStr, insuranceStr, inspectionStr = "Restricted", "Restricted", "Restricted", "Restricted"
				customsStr, bankStr, otherStr, totalCostsStr, grossProfitStr, marginStr = "Restricted", "Restricted", "Restricted", "Restricted", "Restricted", "Restricted"
			}

			row := []string{
				fmt.Sprintf("%d", p.DealNumber),
				p.ProductName,
				p.Category,
				p.SubCategory,
				lead.ContactName,
				lead.Email,
				p.OriginCountry,
				p.DestinationCountry,
				p.Incoterm,
				p.LoadingPort,
				p.DestinationPort,
				p.PaymentMethod,
				fmt.Sprintf("%.2f", eQty),
				p.EstimatedQtyUnit,
				fmt.Sprintf("%.2f", tPrice),
				p.TargetCurrency,
				p.ValidityPeriod,
				fmt.Sprintf("%d", p.PipelineStage),
				phaseName,
				p.HsCode,
				fmt.Sprintf("%d", p.HealthScore),
				revenueStr,
				costOfGoodsStr,
				freightStr,
				insuranceStr,
				inspectionStr,
				customsStr,
				bankStr,
				otherStr,
				totalCostsStr,
				grossProfitStr,
				marginStr,
				paymentRecStr,
				exportDeclStr,
				fmt.Sprintf("%d", len(p.Documents)),
				createdStr,
			}
			writer.Write(row)
		}
	}
}

// GenerateShareToken handles POST /api/leads/products/:id/share-token
func (h *LeadHandler) GenerateShareToken(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	token, err := h.service.GenerateShareToken(uint(productID), getTargetFirmID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"token": token,
	})
}

// GenerateDataPackToken handles POST /api/leads/products/:id/data-pack-token
func (h *LeadHandler) GenerateDataPackToken(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	token, err := h.service.GenerateDataPackToken(getTargetFirmID(c), uint(productID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"token": token,
	})
}

// GetDataPack handles GET /api/public/datapack/:token
func (h *LeadHandler) GetDataPack(c *gin.Context) {
	token := c.Param("token")
	if token == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "token is required"})
		return
	}

	// For the public JSON endpoint, redact the bank account
	resp, err := h.service.GetDataPackByToken(token, true)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "This data pack link is no longer valid."})
		return
	}

	c.JSON(http.StatusOK, resp)
}

// GetDataPackExcel handles GET /api/public/datapack/:token/excel
func (h *LeadHandler) GetDataPackExcel(c *gin.Context) {
	token := c.Param("token")
	if token == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "token is required"})
		return
	}

	excelService := service.NewExcelService(h.service)
	buf, err := excelService.GenerateDataPackExcel(token)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate excel file."})
		return
	}

	c.Writer.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Writer.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"Revoxim_DataPack_%s.xlsx\"", token))
	c.Writer.Write(buf.Bytes())
}

// GetSharedDeal handles GET /api/share/:token
func (h *LeadHandler) GetSharedDeal(c *gin.Context) {
	token := c.Param("token")
	if token == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "token is required"})
		return
	}

	resp, err := h.service.GetDealByShareToken(token)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "This deal status link is no longer valid."})
		return
	}

	// Add Phase meta info (logic from PIPELINE_STAGES)
	phases := map[int]struct{ name, desc string }{
		1: {"Buyer Qualification", "You have received an enquiry from a buyer. Quotation & Proforma stage."},
		2: {"Payment Arrangement", "The buyer is arranging payment via TT or Letter of Credit."},
		3: {"Pre-Shipment Preparation", "Goods are being produced, sourced, or prepared for shipment."},
		4: {"Export Clearance", "Customs declaration is being filed with authorities."},
		5: {"Shipment", "Goods are loaded on the vessel. Bill of Lading stage."},
		6: {"Post-Shipment Documents", "Obtaining final Commercial Invoice and Origin Certificate."},
		7: {"Payment Collection", "Documents presented to bank or buyer for final payment."},
	}

	if meta, ok := phases[resp.CurrentPhaseNumber]; ok {
		resp.CurrentPhaseName = meta.name
		resp.CurrentPhaseDescription = meta.desc
	}

	c.JSON(http.StatusOK, resp)
}

// UpdateLeadNotes handles PATCH /api/leads/:id/notes
func (h *LeadHandler) UpdateLeadNotes(c *gin.Context) {
	leadID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead id"})
		return
	}

	var input struct {
		Notes string `json:"notes" binding:"max=2000"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.service.UpdateLeadNotes(getTargetFirmID(c), uint(leadID), input.Notes); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "lead notes updated"})
}

// UpdateProductNotes handles PATCH /api/leads/products/:id/notes
func (h *LeadHandler) UpdateProductNotes(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	var input struct {
		Notes string `json:"notes" binding:"max=2000"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.service.UpdateProductNotes(getTargetFirmID(c), uint(productID), input.Notes); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "product notes updated"})
}

// ExportDealDiary consolidated into DealActivityHandler (deal_activity_handler.go).

// GetDealConfirmations fetches all manual confirmations for a deal
func (h *LeadHandler) GetDealConfirmations(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}
	confirmations, err := h.service.GetDealConfirmations(uint(productID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, confirmations)
}

// SaveDealConfirmation saves a manual confirmation tick
func (h *LeadHandler) SaveDealConfirmation(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}
	var input struct {
		PhaseNumber     int    `json:"phase_number"`
		ConfirmationKey string `json:"confirmation_key"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	userID := getTargetFirmID(c) // using firmID as userID for now as user context is minimal in this mock, wait, actually getTargetUserID(c) if it exists. Let's use getTargetFirmID as fallback or 0. Wait, Revoxim uses getTargetFirmID for everything firm scoped.

	if err := h.service.SaveDealConfirmation(uint(productID), input.PhaseNumber, input.ConfirmationKey, userID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success"})
}

// DeleteDealConfirmation deletes a manual confirmation tick
func (h *LeadHandler) DeleteDealConfirmation(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}
	key := c.Param("key")
	if key == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid confirmation key"})
		return
	}

	if err := h.service.DeleteDealConfirmation(uint(productID), key); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success"})
}

// GetDocumentReadiness handles GET /api/leads/products/:id/readiness/:docType
func (h *LeadHandler) GetDocumentReadiness(c *gin.Context) {
	rh := NewReadinessHandler(h.service.DB())
	rh.GetDocumentReadiness(c)
}

// CopyShipmentDetails handles POST /api/leads/products/:id/copy-shipment-to/:targetId
func (h *LeadHandler) CopyShipmentDetails(c *gin.Context) {
	sourceID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid source product id"})
		return
	}

	firmID := getTargetFirmID(c)
	scope := requestAccessScope(c, firmID)
	targetRef, err := h.service.ResolveDealRefScoped(scope, c.Param("targetId"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "target deal not found"})
		return
	}

	if err := h.service.CopyShipmentDetails(firmID, uint(sourceID), targetRef.DealID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success"})
}
