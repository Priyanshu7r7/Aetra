package handler

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"exim-backend/internal/authz"
	"exim-backend/internal/cache"
	"exim-backend/internal/middleware"
	"exim-backend/internal/models"
	"exim-backend/internal/service"
	"exim-backend/internal/service/ledger"

	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// AccessControlHandler manages firm-level deal visibility policy and deal owner reassignment.
type AccessControlHandler struct {
	db            *gorm.DB
	authzResolver *authz.Resolver
}

func NewAccessControlHandler(db *gorm.DB, resolver *authz.Resolver) *AccessControlHandler {
	return &AccessControlHandler{db: db, authzResolver: resolver}
}

type assignableOwnerDTO struct {
	ID    uint   `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

// GetAccessPolicy handles GET /api/firm/access-policy.
func (h *AccessControlHandler) GetAccessPolicy(c *gin.Context) {
	firmID := getTargetFirmID(c)
	scope := requestAccessScope(c, firmID)

	mode := authz.VisibilityTeamPrivate
	hideCosts := false
	var row struct {
		DealVisibilityMode     string `gorm:"column:deal_visibility_mode"`
		HideCostsFromEmployees bool   `gorm:"column:hide_costs_from_employees"`
	}
	if err := h.db.Table("firm_profiles").
		Select("deal_visibility_mode, hide_costs_from_employees").
		Where("user_id = ? AND deleted_at IS NULL", firmID).
		Limit(1).
		Take(&row).Error; err == nil {
		if strings.EqualFold(strings.TrimSpace(row.DealVisibilityMode), authz.VisibilityOpen) {
			mode = authz.VisibilityOpen
		} else if strings.EqualFold(strings.TrimSpace(row.DealVisibilityMode), authz.VisibilityTeamPrivate) {
			mode = authz.VisibilityTeamPrivate
		}
		hideCosts = row.HideCostsFromEmployees
	}

	c.JSON(http.StatusOK, gin.H{
		"deal_visibility_mode":      mode,
		"hide_costs_from_employees": hideCosts,
		"can_manage_policy":         scope.IsOwnerLike(),
		"can_manage_team":           scope.CanManageTeam(),
		"can_view_costs":            scope.CanViewCosts(),
	})
}

// UpdateAccessPolicy handles PUT /api/firm/access-policy (firm_owner/individual only).
func (h *AccessControlHandler) UpdateAccessPolicy(c *gin.Context) {
	firmID := getTargetFirmID(c)
	scope := requestAccessScope(c, firmID)
	if scope.IsSuperAdmin || (scope.Role != "firm_owner" && scope.Role != "individual") {
		c.JSON(http.StatusForbidden, gin.H{"error": "only the firm owner can update visibility policy"})
		return
	}
	if firmID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid firm identifier"})
		return
	}

	var req struct {
		DealVisibilityMode     string `json:"deal_visibility_mode" binding:"required"`
		HideCostsFromEmployees bool   `json:"hide_costs_from_employees"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	mode := strings.ToLower(strings.TrimSpace(req.DealVisibilityMode))
	if mode != authz.VisibilityOpen && mode != authz.VisibilityTeamPrivate {
		c.JSON(http.StatusBadRequest, gin.H{"error": "deal_visibility_mode must be 'open' or 'team_private'"})
		return
	}

	profile := models.FirmProfile{
		UserID:                 firmID,
		DealVisibilityMode:     mode,
		HideCostsFromEmployees: req.HideCostsFromEmployees,
		SectorLicenses:         datatypes.JSON([]byte(`{}`)),
	}
	if err := h.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.Assignments(map[string]any{
			"deal_visibility_mode":      mode,
			"hide_costs_from_employees": req.HideCostsFromEmployees,
			"updated_at":                time.Now().UTC(),
		}),
	}).Create(&profile).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update visibility policy"})
		return
	}

	if h.authzResolver != nil {
		h.authzResolver.InvalidateFirm(firmID)
	}
	service.EvictFirmProfileCache(cache.GetClient(), firmID)

	c.JSON(http.StatusOK, gin.H{
		"deal_visibility_mode":      mode,
		"hide_costs_from_employees": req.HideCostsFromEmployees,
		"can_manage_policy":         true,
		"can_manage_team":           true,
		"can_view_costs":            true,
	})
}

// GetAssignableOwners handles GET /api/leads/products/:id/assignable-owners.
func (h *AccessControlHandler) GetAssignableOwners(c *gin.Context) {
	firmID := getTargetFirmID(c)
	scope := requestAccessScope(c, firmID)
	if !scope.CanManageTeam() || scope.IsDenied() {
		c.JSON(http.StatusForbidden, gin.H{"error": "insufficient permissions"})
		return
	}

	productID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || productID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid deal identifier"})
		return
	}
	var deal struct {
		FirmID      uint  `gorm:"column:firm_id"`
		OwnerUserID *uint `gorm:"column:owner_user_id"`
		LeadUserID  uint  `gorm:"column:lead_user_id"`
	}
	if err := h.db.Table("lead_products lp").
		Select("l.firm_id, lp.owner_user_id, l.user_id AS lead_user_id").
		Joins("JOIN leads l ON l.id = lp.lead_id").
		Where("lp.id = ? AND lp.deleted_at IS NULL AND l.deleted_at IS NULL", uint(productID)).
		Limit(1).Take(&deal).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "deal not found"})
		return
	}

	targetFirm := scope.FirmID
	if scope.IsSuperAdmin {
		targetFirm = deal.FirmID
	}
	q := h.db.Table("users").
		Select("id, name, email, role").
		Where("deleted_at IS NULL AND LOWER(role) IN ('firm_owner', 'individual', 'manager', 'employee')").
		Where("(id = ? OR firm_id = ?)", targetFirm, targetFirm)
	if !scope.Unrestricted && !scope.IsSuperAdmin {
		q = q.Where("id IN ?", scope.AllowedUserIDs)
	}

	owners := make([]assignableOwnerDTO, 0)
	if err := q.Order("CASE LOWER(role) WHEN 'firm_owner' THEN 1 WHEN 'individual' THEN 1 WHEN 'manager' THEN 2 ELSE 3 END, name ASC").
		Scan(&owners).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load assignable owners"})
		return
	}

	currentOwnerID := deal.LeadUserID
	if deal.OwnerUserID != nil && *deal.OwnerUserID > 0 {
		currentOwnerID = *deal.OwnerUserID
	}

	c.JSON(http.StatusOK, gin.H{
		"current_owner_user_id": currentOwnerID,
		"owners":                owners,
	})
}

// ReassignDealOwner handles PUT /api/leads/products/:id/owner.
func (h *AccessControlHandler) ReassignDealOwner(c *gin.Context) {
	firmID := getTargetFirmID(c)
	scope, hasScope := middleware.GetAccessScope(c)
	if !hasScope {
		scope = authz.SystemScope(firmID)
	}
	if !scope.CanManageTeam() || scope.IsDenied() {
		c.JSON(http.StatusForbidden, gin.H{"error": "only firm owners and managers can reassign deals"})
		return
	}

	productID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || productID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid deal identifier"})
		return
	}

	var req struct {
		OwnerUserID uint   `json:"owner_user_id" binding:"required"`
		Reason      string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "owner_user_id is required"})
		return
	}

	// Verify deal belongs to caller's scope and fetch prior metadata for audit trail.
	var deal struct {
		ID          uint   `gorm:"column:id"`
		LeadID      uint   `gorm:"column:lead_id"`
		FirmID      uint   `gorm:"column:firm_id"`
		ProductName string `gorm:"column:product_name"`
		DealNumber  int    `gorm:"column:deal_number"`
		Stage       int    `gorm:"column:pipeline_stage"`
		OwnerUserID *uint  `gorm:"column:owner_user_id"`
		LeadUserID  uint   `gorm:"column:lead_user_id"`
	}
	if err := h.db.Table("lead_products lp").
		Select("lp.id, lp.lead_id, l.firm_id, lp.product_name, lp.deal_number, lp.pipeline_stage, lp.owner_user_id, l.user_id AS lead_user_id").
		Joins("JOIN leads l ON l.id = lp.lead_id").
		Where("lp.id = ? AND lp.deleted_at IS NULL AND l.deleted_at IS NULL", uint(productID)).
		Limit(1).Take(&deal).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "deal not found"})
		return
	}

	targetScope := scope
	if scope.IsSuperAdmin {
		targetScope = authz.AccessScope{
			FirmID:       deal.FirmID,
			UserID:       scope.UserID,
			Role:         scope.Role,
			Mode:         authz.VisibilityOpen,
			Unrestricted: true,
			IsSuperAdmin: false, // enforce target user belongs to the deal's own firm!
		}
	}
	allowedTarget, err := authz.CanReassignTarget(h.db, targetScope, req.OwnerUserID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to validate target owner"})
		return
	}
	if !allowedTarget {
		c.JSON(http.StatusForbidden, gin.H{"error": "target user is outside your firm or team"})
		return
	}

	prevOwnerID := deal.LeadUserID
	if deal.OwnerUserID != nil && *deal.OwnerUserID > 0 {
		prevOwnerID = *deal.OwnerUserID
	}

	var prevName, newName, actorName string
	actorID := getTargetUserID(c)
	if prevOwnerID > 0 {
		_ = h.db.Table("users").Select("name").Where("id = ?", prevOwnerID).Take(&prevName).Error
	}
	_ = h.db.Table("users").Select("name").Where("id = ?", req.OwnerUserID).Take(&newName).Error
	if actorID > 0 {
		_ = h.db.Table("users").Select("name").Where("id = ?", actorID).Take(&actorName).Error
	}
	if actorName == "" {
		actorName = "a team manager"
	}
	if prevName == "" {
		prevName = fmt.Sprintf("User #%d", prevOwnerID)
	}
	if newName == "" {
		newName = fmt.Sprintf("User #%d", req.OwnerUserID)
	}
	if req.OwnerUserID == prevOwnerID {
		c.JSON(http.StatusOK, gin.H{
			"deal_id":       deal.ID,
			"owner_user_id": req.OwnerUserID,
			"owner_name":    newName,
			"previous_name": prevName,
			"unchanged":     true,
		})
		return
	}

	reason := strings.TrimSpace(req.Reason)
	if len(reason) > 300 {
		reason = reason[:300]
	}

	now := time.Now().UTC()
	ledgerSvc := service.NewDealLedgerService(h.db)
	actorRole := strings.ToLower(c.GetString("role"))
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.LeadProduct{}).
			Where("id = ?", deal.ID).
			Update("owner_user_id", req.OwnerUserID).Error; err != nil {
			return err
		}

		summary := fmt.Sprintf("Deal ownership reassigned from %s to %s.", prevName, newName)
		if reason != "" {
			summary += " Note: " + reason
		}
		stageID := deal.Stage
		if stageID <= 0 {
			stageID = 1
		}
		if _, err := ledgerSvc.AppendEventTx(tx, service.AppendLedgerEventInput{
			ProductID:    deal.ID,
			StageID:      stageID,
			EventClass:   models.EventClassSystemDiff,
			Visibility:   models.VisibilityTeamInternal,
			Platform:     "System",
			ActivityType: "Ownership",
			Summary:      summary,
			OccurredAt:   &now,
			Actor: ledger.ActorContext{
				UserID:       actorID,
				FirmID:       deal.FirmID,
				Name:         actorName,
				Role:         actorRole,
				ClientIP:     c.ClientIP(),
				SourceEngine: "USER_UI",
			},
		}); err != nil {
			return err
		}

		if req.OwnerUserID != actorID {
			dealID := deal.ID
			leadID := deal.LeadID
			msg := fmt.Sprintf("DEAL-%03d (%s) was assigned to you by %s.", deal.DealNumber, deal.ProductName, actorName)
			if reason != "" {
				msg += " Note: " + reason
			}
			if err := tx.Create(&models.Notification{
				UserID:        req.OwnerUserID,
				FirmID:        deal.FirmID,
				Type:          "deal_reassigned",
				Title:         "Deal Assigned to You",
				Message:       msg,
				LeadID:        &leadID,
				DealProductID: &dealID,
				Severity:      "info",
			}).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to reassign deal owner"})
		return
	}

	_, newRole, newManagerName := resolveLeadOwnerMeta(h.db, req.OwnerUserID)
	c.JSON(http.StatusOK, gin.H{
		"deal_id":            deal.ID,
		"owner_user_id":      req.OwnerUserID,
		"owner_name":         newName,
		"owner_role":         newRole,
		"owner_manager_name": newManagerName,
		"previous_name":      prevName,
	})
}
