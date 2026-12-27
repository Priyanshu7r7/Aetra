package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"exim-backend/internal/billing"
	"exim-backend/internal/models"

	"github.com/gin-gonic/gin"
)

// BillingAdminHandler serves firm entitlement/usage endpoints and super_admin billing controls.
type BillingAdminHandler struct {
	svc *billing.SubscriptionService
}

func NewBillingAdminHandler(svc *billing.SubscriptionService) *BillingAdminHandler {
	return &BillingAdminHandler{svc: svc}
}

// GetEntitlements handles GET /api/billing/entitlements.
func (h *BillingAdminHandler) GetEntitlements(c *gin.Context) {
	role := strings.ToLower(strings.TrimSpace(c.GetString("role")))
	if role == "buyer" || role == "super_admin" {
		c.JSON(http.StatusOK, gin.H{"role": role, "can_manage_billing": role == "super_admin"})
		return
	}
	firmID := getTargetFirmID(c)
	if firmID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "firm_id unavailable"})
		return
	}
	ent, err := h.svc.Resolver().Resolve(firmID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load subscription entitlements"})
		return
	}
	// Always read live screening_tokens_balance so the Usage Meter never lags after a scan.
	var tokenRow struct {
		Balance int `gorm:"column:screening_tokens_balance"`
	}
	if qErr := h.svc.DB().Table("firm_profiles").
		Select("screening_tokens_balance").
		Where("user_id = ? AND deleted_at IS NULL", firmID).
		Limit(1).
		Take(&tokenRow).Error; qErr == nil {
		ent.TokensBalance = tokenRow.Balance
	}
	canManage := role == "firm_owner" || role == "individual"
	c.JSON(http.StatusOK, ent.DTO(canManage))
}

// RequestUpgrade handles POST /api/billing/upgrade-request.
func (h *BillingAdminHandler) RequestUpgrade(c *gin.Context) {
	actorID, ok := extractAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	role := strings.ToLower(strings.TrimSpace(c.GetString("role")))
	if role == "buyer" || role == "super_admin" {
		c.JSON(http.StatusForbidden, gin.H{"error": "not allowed for this role"})
		return
	}
	firmID := getTargetFirmID(c)
	if firmID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "firm_id unavailable"})
		return
	}

	var req struct {
		RequestedPlanCode string `json:"requested_plan_code"`
		Note              string `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var actor models.User
	_ = h.svc.DB().Select("id, name").First(&actor, actorID).Error

	res, err := h.svc.RequestUpgrade(firmID, actorID, actor.Name, role, req.RequestedPlanCode, req.Note)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

// ListPlans handles GET /api/admin/plans.
func (h *BillingAdminHandler) ListPlans(c *gin.Context) {
	plans, err := h.svc.ListPlans()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load plans"})
		return
	}
	c.JSON(http.StatusOK, plans)
}

// CreatePlan handles POST /api/admin/plans.
func (h *BillingAdminHandler) CreatePlan(c *gin.Context) {
	actorID, ok := extractAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	var in billing.PlanInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	plan, err := h.svc.CreatePlan(actorID, in, c.ClientIP())
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, plan)
}

// UpdatePlan handles PUT /api/admin/plans/:id.
func (h *BillingAdminHandler) UpdatePlan(c *gin.Context) {
	actorID, ok := extractAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	planID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || planID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid plan id"})
		return
	}
	var in billing.PlanInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	plan, err := h.svc.UpdatePlan(actorID, uint(planID), in, c.ClientIP())
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, plan)
}

// ListTenantSubscriptions handles GET /api/admin/subscriptions.
func (h *BillingAdminHandler) ListTenantSubscriptions(c *gin.Context) {
	rows, err := h.svc.ListTenantSubscriptions()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load subscriptions"})
		return
	}
	c.JSON(http.StatusOK, rows)
}

// AssignFirmSubscription handles PUT /api/admin/firms/:firmId/subscription.
func (h *BillingAdminHandler) AssignFirmSubscription(c *gin.Context) {
	actorID, ok := extractAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	firmID, err := strconv.ParseUint(c.Param("firmId"), 10, 32)
	if err != nil || firmID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid firmId"})
		return
	}
	var in billing.AssignSubscriptionInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ent, err := h.svc.AssignFirmSubscription(actorID, uint(firmID), in, c.ClientIP())
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, ent.DTO(true))
}

// AdjustFirmTokens handles POST /api/admin/firms/:firmId/tokens.
func (h *BillingAdminHandler) AdjustFirmTokens(c *gin.Context) {
	actorID, ok := extractAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	firmID, err := strconv.ParseUint(c.Param("firmId"), 10, 32)
	if err != nil || firmID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid firmId"})
		return
	}
	var req struct {
		Delta     int    `json:"delta" binding:"required"`
		Reason    string `json:"reason" binding:"required"`
		PeriodKey string `json:"period_key"`
		Note      string `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	txRow, err := h.svc.AdjustFirmTokens(actorID, uint(firmID), req.Delta, req.Reason, req.PeriodKey, req.Note, c.ClientIP())
	if err != nil {
		switch {
		case errors.Is(err, billing.ErrDuplicateTokenGrant):
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		case errors.Is(err, billing.ErrNegativeBalance):
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		default:
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		}
		return
	}
	c.JSON(http.StatusCreated, txRow)
}

// ListTokenLedger handles GET /api/admin/firms/:firmId/token-ledger.
func (h *BillingAdminHandler) ListTokenLedger(c *gin.Context) {
	firmID, err := strconv.ParseUint(c.Param("firmId"), 10, 32)
	if err != nil || firmID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid firmId"})
		return
	}
	rows, err := h.svc.ListTokenTransactions(uint(firmID), 100)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load token ledger"})
		return
	}
	c.JSON(http.StatusOK, rows)
}

// ListUpgradeRequests handles GET /api/admin/upgrade-requests.
func (h *BillingAdminHandler) ListUpgradeRequests(c *gin.Context) {
	rows, err := h.svc.ListUpgradeRequests(c.Query("status"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load upgrade requests"})
		return
	}
	c.JSON(http.StatusOK, rows)
}

// ResolveUpgradeRequest handles POST /api/admin/upgrade-requests/:id/resolve.
func (h *BillingAdminHandler) ResolveUpgradeRequest(c *gin.Context) {
	actorID, ok := extractAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	reqID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || reqID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request id"})
		return
	}
	var req struct {
		Action string `json:"action" binding:"required"`
		Note   string `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	row, err := h.svc.ResolveUpgradeRequest(actorID, uint(reqID), req.Action, req.Note, c.ClientIP())
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, row)
}

// ListAdminAuditEvents handles GET /api/admin/audit-events.
func (h *BillingAdminHandler) ListAdminAuditEvents(c *gin.Context) {
	var firmIDPtr *uint
	if raw := strings.TrimSpace(c.Query("firm_id")); raw != "" {
		if parsed, err := strconv.ParseUint(raw, 10, 32); err == nil && parsed > 0 {
			val := uint(parsed)
			firmIDPtr = &val
		}
	}
	rows, err := h.svc.ListAdminAuditEvents(firmIDPtr, 100)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load audit events"})
		return
	}
	c.JSON(http.StatusOK, rows)
}
