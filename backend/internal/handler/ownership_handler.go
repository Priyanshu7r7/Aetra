package handler

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"exim-backend/internal/authz"
	"exim-backend/internal/billing"
	"exim-backend/internal/models"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// OwnershipHandler manages general assignable-user listings, team workload summaries,
// lead-level owner reassignment, and safe atomic employee/manager offboarding.
type OwnershipHandler struct {
	db              *gorm.DB
	authzResolver   *authz.Resolver
	billingResolver *billing.Resolver
	authService     *service.AuthService
}

func NewOwnershipHandler(db *gorm.DB, resolver *authz.Resolver, authService *service.AuthService) *OwnershipHandler {
	return &OwnershipHandler{db: db, authzResolver: resolver, authService: authService}
}

// SetBillingResolver attaches billing.Resolver so deactivating a user immediately frees their seat in cache.
func (h *OwnershipHandler) SetBillingResolver(r *billing.Resolver) {
	h.billingResolver = r
}

type teamSummaryMember struct {
	ID        uint   `json:"id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	Desk      string `json:"desk"`
	TeamSize  int64  `json:"team_size"`
	LeadCount int64  `json:"lead_count"`
	DealCount int64  `json:"deal_count"`
}

// GetAssignableUsers handles GET /api/users/assignable.
func (h *OwnershipHandler) GetAssignableUsers(c *gin.Context) {
	firmID := getTargetFirmID(c)
	scope := requestAccessScope(c, firmID)
	if !scope.CanManageTeam() || scope.IsDenied() {
		c.JSON(http.StatusForbidden, gin.H{"error": "insufficient permissions"})
		return
	}

	q := h.db.Table("users").
		Select("id, name, email, role").
		Where("deleted_at IS NULL AND LOWER(role) IN ('firm_owner', 'individual', 'manager', 'employee')")
	if !scope.IsSuperAdmin {
		q = q.Where("(id = ? OR firm_id = ?)", scope.FirmID, scope.FirmID)
	}
	if !scope.Unrestricted && !scope.IsSuperAdmin {
		q = q.Where("id IN ?", scope.AllowedUserIDs)
	}

	users := make([]assignableOwnerDTO, 0)
	if err := q.Order("CASE LOWER(role) WHEN 'firm_owner' THEN 1 WHEN 'individual' THEN 1 WHEN 'manager' THEN 2 ELSE 3 END, name ASC").
		Scan(&users).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load assignable users"})
		return
	}
	c.JSON(http.StatusOK, users)
}

// GetMyTeamSummary handles GET /api/users/my-team-summary.
// Returns direct team members plus active team_size, lead_count, and deal_count in O(N) grouped queries.
func (h *OwnershipHandler) GetMyTeamSummary(c *gin.Context) {
	firmID := getTargetFirmID(c)
	actorID := getTargetUserID(c)
	scope := requestAccessScope(c, firmID)
	if !scope.CanManageTeam() || scope.IsDenied() {
		c.JSON(http.StatusForbidden, gin.H{"error": "insufficient permissions"})
		return
	}

	var rows []struct {
		ID    uint   `gorm:"column:id"`
		Name  string `gorm:"column:name"`
		Email string `gorm:"column:email"`
		Role  string `gorm:"column:role"`
		Desk  string `gorm:"column:desk"`
	}
	if err := h.db.Table("users").
		Select("id, name, email, role, COALESCE(NULLIF(LOWER(desk), ''), 'general') AS desk").
		Where("created_by_id = ? AND deleted_at IS NULL AND LOWER(role) IN ('manager', 'employee')", actorID).
		Order("name ASC").
		Scan(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load team summary"})
		return
	}

	out := make([]teamSummaryMember, 0, len(rows))
	if len(rows) == 0 {
		c.JSON(http.StatusOK, out)
		return
	}

	ids := make([]uint, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}

	type countRow struct {
		UID uint  `gorm:"column:uid"`
		Cnt int64 `gorm:"column:cnt"`
	}
	teamMap := make(map[uint]int64, len(ids))
	leadMap := make(map[uint]int64, len(ids))
	dealMap := make(map[uint]int64, len(ids))

	var tRows, lRows, dRows []countRow
	_ = h.db.Table("users").Select("created_by_id AS uid, COUNT(*) AS cnt").
		Where("created_by_id IN ? AND deleted_at IS NULL", ids).Group("created_by_id").Scan(&tRows).Error
	_ = h.db.Table("leads").Select("user_id AS uid, COUNT(*) AS cnt").
		Where("firm_id = ? AND user_id IN ? AND deleted_at IS NULL", scope.FirmID, ids).Group("user_id").Scan(&lRows).Error
	_ = h.db.Table("lead_products lp").Select("COALESCE(lp.owner_user_id, l.user_id) AS uid, COUNT(*) AS cnt").
		Joins("JOIN leads l ON l.id = lp.lead_id AND l.deleted_at IS NULL").
		Where("l.firm_id = ? AND COALESCE(lp.owner_user_id, l.user_id) IN ? AND lp.deleted_at IS NULL", scope.FirmID, ids).
		Group("COALESCE(lp.owner_user_id, l.user_id)").Scan(&dRows).Error

	for _, r := range tRows {
		teamMap[r.UID] = r.Cnt
	}
	for _, r := range lRows {
		leadMap[r.UID] = r.Cnt
	}
	for _, r := range dRows {
		dealMap[r.UID] = r.Cnt
	}

	for _, r := range rows {
		out = append(out, teamSummaryMember{
			ID:        r.ID,
			Name:      r.Name,
			Email:     r.Email,
			Role:      r.Role,
			Desk:      r.Desk,
			TeamSize:  teamMap[r.ID],
			LeadCount: leadMap[r.ID],
			DealCount: dealMap[r.ID],
		})
	}
	c.JSON(http.StatusOK, out)
}

// ReassignLeadOwner handles PATCH /api/leads/:id/owner.
func (h *OwnershipHandler) ReassignLeadOwner(c *gin.Context) {
	firmID := getTargetFirmID(c)
	scope := requestAccessScope(c, firmID)
	if !scope.CanManageTeam() || scope.IsDenied() {
		c.JSON(http.StatusForbidden, gin.H{"error": "only firm owners and managers can reassign leads"})
		return
	}

	leadID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || leadID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead identifier"})
		return
	}

	var req struct {
		OwnerUserID uint `json:"owner_user_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "owner_user_id is required"})
		return
	}

	var lead struct {
		ID          uint   `gorm:"column:id"`
		FirmID      uint   `gorm:"column:firm_id"`
		UserID      uint   `gorm:"column:user_id"`
		ContactName string `gorm:"column:contact_name"`
	}
	if err := h.db.Table("leads").
		Select("id, firm_id, user_id, contact_name").
		Where("id = ? AND deleted_at IS NULL", uint(leadID)).
		Limit(1).Take(&lead).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "lead not found"})
		return
	}

	targetScope := scope
	if scope.IsSuperAdmin {
		targetScope = authz.AccessScope{
			FirmID:       lead.FirmID,
			UserID:       scope.UserID,
			Role:         scope.Role,
			Mode:         authz.VisibilityOpen,
			Unrestricted: true,
		}
	}
	allowed, err := authz.CanReassignTarget(h.db, targetScope, req.OwnerUserID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to validate target owner"})
		return
	}
	if !allowed {
		c.JSON(http.StatusForbidden, gin.H{"error": "target user is outside your firm or team"})
		return
	}

	var newName, actorName string
	actorID := getTargetUserID(c)
	_ = h.db.Table("users").Select("name").Where("id = ?", req.OwnerUserID).Take(&newName).Error
	if actorID > 0 {
		_ = h.db.Table("users").Select("name").Where("id = ?", actorID).Take(&actorName).Error
	}
	if actorName == "" {
		actorName = "a team manager"
	}
	if req.OwnerUserID == lead.UserID {
		c.JSON(http.StatusOK, gin.H{"lead_id": lead.ID, "owner_user_id": lead.UserID, "owner_name": newName, "unchanged": true})
		return
	}

	if err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.Lead{}).Where("id = ?", lead.ID).Update("user_id", req.OwnerUserID).Error; err != nil {
			return err
		}
		if req.OwnerUserID != actorID {
			lid := lead.ID
			if err := tx.Create(&models.Notification{
				UserID:   req.OwnerUserID,
				FirmID:   lead.FirmID,
				Type:     "lead_reassigned",
				Title:    "Buyer Lead Assigned to You",
				Message:  fmt.Sprintf("%s was assigned to you by %s.", lead.ContactName, actorName),
				LeadID:   &lid,
				Severity: "info",
			}).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to reassign lead owner"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"lead_id":       lead.ID,
		"owner_user_id": req.OwnerUserID,
		"owner_name":    newName,
	})
}

// ReassignAndDeactivate handles POST /api/users/:id/reassign-and-deactivate.
// Atomically transfers all active leads & deals to target_user_id, soft-deactivates old user,
// revokes all refresh tokens, and invalidates the firm's authz cache immediately.
func (h *OwnershipHandler) ReassignAndDeactivate(c *gin.Context) {
	firmID := getTargetFirmID(c)
	actorID := getTargetUserID(c)
	scope := requestAccessScope(c, firmID)
	if !scope.CanManageTeam() || scope.IsDenied() {
		c.JSON(http.StatusForbidden, gin.H{"error": "only firm owners and managers can deactivate team members"})
		return
	}

	oldID64, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || oldID64 == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user identifier"})
		return
	}
	oldUserID := uint(oldID64)
	if oldUserID == actorID {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot deactivate your own account"})
		return
	}

	var req struct {
		TargetUserID uint `json:"target_user_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "target_user_id is required"})
		return
	}
	if req.TargetUserID == oldUserID {
		c.JSON(http.StatusBadRequest, gin.H{"error": "target_user_id must differ from the deactivated user"})
		return
	}

	var oldUser struct {
		ID          uint   `gorm:"column:id"`
		Role        string `gorm:"column:role"`
		FirmID      *uint  `gorm:"column:firm_id"`
		CreatedByID *uint  `gorm:"column:created_by_id"`
	}
	if err := h.db.Table("users").
		Select("id, role, firm_id, created_by_id").
		Where("id = ? AND deleted_at IS NULL", oldUserID).
		Limit(1).Take(&oldUser).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}

	normOldRole := strings.ToLower(strings.TrimSpace(oldUser.Role))
	if normOldRole != "manager" && normOldRole != "employee" {
		c.JSON(http.StatusForbidden, gin.H{"error": "only manager and employee accounts can be deactivated here"})
		return
	}
	if oldUser.FirmID == nil || *oldUser.FirmID == 0 {
		c.JSON(http.StatusForbidden, gin.H{"error": "user does not belong to a firm"})
		return
	}
	targetFirmID := *oldUser.FirmID
	if !scope.IsSuperAdmin && targetFirmID != scope.FirmID {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}
	if !scope.Unrestricted && !scope.IsSuperAdmin && !scope.CanAccessUser(oldUserID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}
	// Managers may only deactivate employees, not sibling/parent managers.
	if scope.Role == "manager" && normOldRole != "employee" {
		c.JSON(http.StatusForbidden, gin.H{"error": "managers can only deactivate employees on their team"})
		return
	}

	targetScope := scope
	if scope.IsSuperAdmin {
		targetScope = authz.AccessScope{
			FirmID:       targetFirmID,
			UserID:       scope.UserID,
			Role:         scope.Role,
			Mode:         authz.VisibilityOpen,
			Unrestricted: true,
		}
	}
	okTarget, err := authz.CanReassignTarget(h.db, targetScope, req.TargetUserID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to validate target owner"})
		return
	}
	if !okTarget {
		c.JSON(http.StatusForbidden, gin.H{"error": "target user is outside your firm or team"})
		return
	}

	var leadsMoved, dealsMoved int64
	now := time.Now().UTC()
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		lRes := tx.Model(&models.Lead{}).
			Where("firm_id = ? AND user_id = ? AND deleted_at IS NULL", targetFirmID, oldUserID).
			Update("user_id", req.TargetUserID)
		if lRes.Error != nil {
			return lRes.Error
		}
		leadsMoved = lRes.RowsAffected

		var dealIDs []uint
		if err := tx.Table("lead_products lp").
			Select("lp.id").
			Joins("JOIN leads l ON l.id = lp.lead_id").
			Where("l.firm_id = ? AND lp.owner_user_id = ? AND lp.deleted_at IS NULL", targetFirmID, oldUserID).
			Pluck("lp.id", &dealIDs).Error; err != nil {
			return err
		}
		if len(dealIDs) > 0 {
			dRes := tx.Model(&models.LeadProduct{}).
				Where("id IN ?", dealIDs).
				Update("owner_user_id", req.TargetUserID)
			if dRes.Error != nil {
				return dRes.Error
			}
			dealsMoved = dRes.RowsAffected
		}

		// Re-parent direct reports without ever creating a self-loop (target.created_by_id == target.id).
		if err := tx.Model(&models.User{}).
			Where("firm_id = ? AND created_by_id = ? AND id != ? AND deleted_at IS NULL", targetFirmID, oldUserID, req.TargetUserID).
			Update("created_by_id", req.TargetUserID).Error; err != nil {
			return err
		}
		// If the replacement owner previously reported to oldUser, promote them to oldUser's parent
		// (or firm owner) so they remain reachable in the org hierarchy.
		fallbackParent := targetFirmID
		if oldUser.CreatedByID != nil && *oldUser.CreatedByID > 0 && *oldUser.CreatedByID != oldUserID && *oldUser.CreatedByID != req.TargetUserID {
			fallbackParent = *oldUser.CreatedByID
		}
		if err := tx.Model(&models.User{}).
			Where("firm_id = ? AND id = ? AND created_by_id = ? AND deleted_at IS NULL", targetFirmID, req.TargetUserID, oldUserID).
			Update("created_by_id", fallbackParent).Error; err != nil {
			return err
		}

		return tx.Table("users").Where("id = ?", oldUserID).Update("deleted_at", now).Error
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to reassign and deactivate user"})
		return
	}

	if h.authService != nil {
		_ = h.authService.RevokeAllUserTokens(oldUserID)
	}
	if h.authzResolver != nil {
		h.authzResolver.InvalidateFirm(targetFirmID)
	}
	if h.billingResolver != nil {
		h.billingResolver.InvalidateFirm(targetFirmID)
	}

	c.JSON(http.StatusOK, gin.H{
		"deactivated_user_id": oldUserID,
		"reassigned_to_id":    req.TargetUserID,
		"leads_moved":         leadsMoved,
		"deals_moved":         dealsMoved,
	})
}
