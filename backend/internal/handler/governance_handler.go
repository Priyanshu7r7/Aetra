package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"exim-backend/internal/authz"
	"exim-backend/internal/billing"
	"exim-backend/internal/cache"
	"exim-backend/internal/governance"
	"exim-backend/internal/models"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// GovernanceHandler exposes scoped Four-Eyes approvals, Desk presets, OOO delegation,
// governance policy, and bank-change revert/acknowledge endpoints.
type GovernanceHandler struct {
	db              *gorm.DB
	engine          *governance.Engine
	billingResolver *billing.Resolver
}

func NewGovernanceHandler(db *gorm.DB, engine *governance.Engine, billingResolver *billing.Resolver) *GovernanceHandler {
	if engine == nil {
		engine = governance.NewEngine(db)
	}
	return &GovernanceHandler{db: db, engine: engine, billingResolver: billingResolver}
}

func (h *GovernanceHandler) loadActorMeta(c *gin.Context, firmID uint) (governance.ActorMeta, error) {
	uid, ok := extractAuthenticatedUserID(c)
	if !ok {
		return governance.ActorMeta{}, errors.New("unauthorized")
	}
	role := strings.ToLower(strings.TrimSpace(c.GetString("role")))
	var row struct {
		Desk            string `gorm:"column:desk"`
		PermissionsJSON []byte `gorm:"column:permissions_json"`
	}
	if err := h.db.Table("users").
		Select("desk, permissions_json").
		Where("id = ? AND deleted_at IS NULL", uid).
		Limit(1).Take(&row).Error; err != nil {
		return governance.ActorMeta{}, err
	}
	return governance.ActorMeta{
		UserID:    uid,
		Role:      role,
		Desk:      governance.NormalizeDesk(row.Desk),
		FirmID:    firmID,
		ClientIP:  c.ClientIP(),
		UserAgent: c.Request.UserAgent(),
		Caps:      governance.ResolveCapabilities(role, row.Desk, row.PermissionsJSON),
	}, nil
}

func (h *GovernanceHandler) hasFeature(firmID uint, featureKey string) bool {
	if h.billingResolver == nil {
		return true
	}
	ent, err := h.billingResolver.Resolve(firmID)
	if err != nil {
		return false
	}
	return ent.HasFeature(featureKey)
}

func (h *GovernanceHandler) populateApprovalNames(rows []models.ApprovalRequest) {
	if len(rows) == 0 {
		return
	}
	seen := make(map[uint]struct{}, len(rows)*2)
	ids := make([]uint, 0, len(rows)*2)
	add := func(id uint) {
		if id == 0 {
			return
		}
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	for i := range rows {
		add(rows[i].MakerUserID)
		if rows[i].AssignedCheckerID != nil {
			add(*rows[i].AssignedCheckerID)
		}
	}
	if len(ids) == 0 {
		return
	}
	var users []struct {
		ID   uint   `gorm:"column:id"`
		Name string `gorm:"column:name"`
	}
	if err := h.db.Table("users").Select("id, name").Where("id IN ?", ids).Scan(&users).Error; err != nil {
		return
	}
	nameMap := make(map[uint]string, len(users))
	for _, u := range users {
		nameMap[u.ID] = u.Name
	}
	for i := range rows {
		rows[i].MakerName = nameMap[rows[i].MakerUserID]
		if rows[i].AssignedCheckerID != nil {
			rows[i].CheckerName = nameMap[*rows[i].AssignedCheckerID]
		}
		maskApprovalSensitiveFields(&rows[i])
	}
}

// maskApprovalSensitiveFields ensures raw bank account/IBAN/SWIFT values are NEVER returned in API JSON.
func maskApprovalSensitiveFields(req *models.ApprovalRequest) {
	if req == nil || req.EntityType != models.ApprovalEntityBankChange || len(req.ProposedJSON) == 0 {
		return
	}
	var m map[string]interface{}
	if err := json.Unmarshal(req.ProposedJSON, &m); err != nil {
		req.ProposedJSON = datatypes.JSON([]byte(`{}`))
		return
	}
	for _, k := range []string{"bank_account_no", "bank_iban", "bank_swift"} {
		if s, ok := m[k].(string); ok {
			m[k] = governance.MaskBankValue(s)
		}
	}
	if b, err := json.Marshal(m); err == nil {
		req.ProposedJSON = datatypes.JSON(b)
	}
}

func mapGovernanceErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, governance.ErrSuperAdminIsolated),
		errors.Is(err, governance.ErrSelfApproval),
		errors.Is(err, governance.ErrTouchedByConflict),
		errors.Is(err, governance.ErrInsufficientCaps),
		errors.Is(err, governance.ErrNotMaker),
		errors.Is(err, governance.ErrOnlyOwnerBreak),
		errors.Is(err, governance.ErrSoDConflict):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, governance.ErrRequestNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, governance.ErrStalePayload),
		errors.Is(err, governance.ErrNotPending),
		errors.Is(err, governance.ErrPendingDuplicate),
		errors.Is(err, governance.ErrIdempotencyConflict):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, governance.ErrReasonRequired),
		errors.Is(err, governance.ErrBreakGlassConfirm),
		errors.Is(err, governance.ErrInvalidDecision),
		errors.Is(err, governance.ErrInvalidDesk),
		errors.Is(err, governance.ErrDelegationCycle),
		errors.Is(err, governance.ErrDelegationDepth),
		errors.Is(err, governance.ErrInvalidDelegate),
		errors.Is(err, governance.ErrDelegateCannotChk):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

// ListApprovals handles GET /api/approvals (strictly scoped via authz.AccessScope).
func (h *GovernanceHandler) ListApprovals(c *gin.Context) {
	if strings.EqualFold(strings.TrimSpace(c.GetString("role")), "super_admin") {
		c.JSON(http.StatusForbidden, gin.H{"error": governance.ErrSuperAdminIsolated.Error()})
		return
	}
	firmID := getTargetFirmID(c)
	scope := requestAccessScope(c, firmID)
	if scope.IsDenied() {
		c.JSON(http.StatusOK, []models.ApprovalRequest{})
		return
	}

	q := h.db.Model(&models.ApprovalRequest{}).Where("firm_id = ?", firmID)
	if !scope.Unrestricted {
		q = q.Where("(maker_user_id IN ? OR assigned_checker_id IN ?)", scope.AllowedUserIDs, scope.AllowedUserIDs)
	}
	if status := strings.ToUpper(strings.TrimSpace(c.Query("status"))); status != "" {
		q = q.Where("status = ?", status)
	}
	if et := strings.ToLower(strings.TrimSpace(c.Query("entity_type"))); et != "" {
		q = q.Where("entity_type = ?", et)
	}
	if c.Query("mine") == "1" {
		if uid, ok := extractAuthenticatedUserID(c); ok {
			q = q.Where("(maker_user_id = ? OR assigned_checker_id = ?)", uid, uid)
		}
	}

	var rows []models.ApprovalRequest
	if err := q.Order("CASE WHEN status = 'PENDING' THEN 0 ELSE 1 END, cut_off_at ASC NULLS LAST, created_at DESC").
		Limit(100).Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load approvals"})
		return
	}
	h.populateApprovalNames(rows)
	c.JSON(http.StatusOK, rows)
}

// GetApprovalDetail handles GET /api/approvals/:id.
func (h *GovernanceHandler) GetApprovalDetail(c *gin.Context) {
	if strings.EqualFold(strings.TrimSpace(c.GetString("role")), "super_admin") {
		c.JSON(http.StatusForbidden, gin.H{"error": governance.ErrSuperAdminIsolated.Error()})
		return
	}
	firmID := getTargetFirmID(c)
	scope := requestAccessScope(c, firmID)
	if scope.IsDenied() {
		c.JSON(http.StatusNotFound, gin.H{"error": "approval request not found"})
		return
	}
	reqID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || reqID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid approval id"})
		return
	}

	var req models.ApprovalRequest
	q := h.db.Where("id = ? AND firm_id = ?", uint(reqID), firmID)
	if !scope.Unrestricted {
		q = q.Where("(maker_user_id IN ? OR assigned_checker_id IN ?)", scope.AllowedUserIDs, scope.AllowedUserIDs)
	}
	if err := q.First(&req).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "approval request not found"})
		return
	}
	single := []models.ApprovalRequest{req}
	h.populateApprovalNames(single)
	req = single[0]

	var events []models.ApprovalEvent
	_ = h.db.Where("request_id = ?", req.ID).Order("created_at ASC").Find(&events).Error

	c.JSON(http.StatusOK, gin.H{
		"request": req,
		"events":  events,
	})
}

// SubmitApproval handles POST /api/approvals.
func (h *GovernanceHandler) SubmitApproval(c *gin.Context) {
	firmID := getTargetFirmID(c)
	actor, err := h.loadActorMeta(c, firmID)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	if actor.Role == "super_admin" {
		c.JSON(http.StatusForbidden, gin.H{"error": governance.ErrSuperAdminIsolated.Error()})
		return
	}
	if !h.hasFeature(firmID, "maker_checker") {
		c.JSON(http.StatusPaymentRequired, gin.H{
			"error":         "Approval Inbox & Maker-Checker requires Team 10 or Enterprise.",
			"code":          "FEATURE_LOCKED",
			"required_plan": "team_10",
		})
		return
	}

	var body struct {
		EntityType       string                 `json:"entity_type" binding:"required"`
		EntityID         uint                   `json:"entity_id" binding:"required"`
		Action           string                 `json:"action"`
		LeadID           *uint                  `json:"lead_id"`
		ProductID        *uint                  `json:"product_id"`
		PreferredChecker uint                   `json:"preferred_checker_id"`
		Summary          string                 `json:"summary"`
		Reason           string                 `json:"reason"`
		CutOffAt         *time.Time             `json:"cut_off_at"`
		Proposed         map[string]interface{} `json:"proposed"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	scope := requestAccessScope(c, firmID)
	var touched []uint
	var payloadHash string
	switch body.EntityType {
	case models.ApprovalEntityGeneratedDoc:
		if ok, _ := authz.CanAccessGeneratedDoc(h.db, scope, body.EntityID); !ok {
			c.JSON(http.StatusNotFound, gin.H{"error": "document not found"})
			return
		}
		var doc models.GeneratedDocument
		if err := h.db.First(&doc, body.EntityID).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "document not found"})
			return
		}
		if strings.ToLower(strings.TrimSpace(doc.Status)) != "draft" {
			c.JSON(http.StatusConflict, gin.H{"error": "only draft documents can be submitted for approval"})
			return
		}
		if doc.CreatedByUserID != nil && *doc.CreatedByUserID > 0 {
			touched = append(touched, *doc.CreatedByUserID)
		}
		if doc.LastEditedByUserID != nil && *doc.LastEditedByUserID > 0 {
			touched = append(touched, *doc.LastEditedByUserID)
		}
		payloadHash, _ = governance.CanonicalJSONSHA256(doc.DocData)
		if body.ProductID == nil {
			pid := doc.ProductID
			body.ProductID = &pid
		}
		if body.LeadID == nil && body.ProductID != nil && *body.ProductID > 0 {
			var lid uint
			if err := h.db.Table("lead_products").Select("lead_id").Where("id = ?", *body.ProductID).Limit(1).Scan(&lid).Error; err == nil && lid > 0 {
				body.LeadID = &lid
			}
		}
	case models.ApprovalEntityProductDoc:
		if ok, _ := authz.CanAccessDocument(h.db, scope, body.EntityID); !ok {
			c.JSON(http.StatusNotFound, gin.H{"error": "document not found"})
			return
		}
		var pd models.ProductDocument
		if err := h.db.First(&pd, body.EntityID).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "document not found"})
			return
		}
		if pd.UploadedByUserID != nil && *pd.UploadedByUserID > 0 {
			touched = append(touched, *pd.UploadedByUserID)
		}
		payloadHash = strings.TrimSpace(pd.FileSHA256)
		if body.ProductID == nil {
			pid := pd.ProductID
			body.ProductID = &pid
		}
		if body.LeadID == nil && body.ProductID != nil && *body.ProductID > 0 {
			var lid uint
			if err := h.db.Table("lead_products").Select("lead_id").Where("id = ?", *body.ProductID).Limit(1).Scan(&lid).Error; err == nil && lid > 0 {
				body.LeadID = &lid
			}
		}
	case models.ApprovalEntitySanctionsOverride:
		if ok, _ := authz.CanAccessScreeningLog(h.db, scope, body.EntityID); !ok {
			c.JSON(http.StatusNotFound, gin.H{"error": "screening log not found"})
			return
		}
		var logEntry models.SanctionsScreeningLog
		if err := h.db.First(&logEntry, body.EntityID).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "screening log not found"})
			return
		}
		if strings.EqualFold(strings.TrimSpace(logEntry.Result), "ERROR") {
			c.JSON(http.StatusConflict, gin.H{"error": "cannot request an override for a failed (ERROR) screening log; re-run screening first"})
			return
		}
		if body.LeadID == nil && logEntry.LeadID != nil {
			body.LeadID = logEntry.LeadID
		}
		if body.ProductID == nil && logEntry.DealID != nil {
			body.ProductID = logEntry.DealID
		}
		dec, _ := body.Proposed["decision"].(string)
		dec = strings.ToUpper(strings.TrimSpace(dec))
		if dec != "FALSE_POSITIVE" && dec != "CONFIRMED_MATCH" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "proposed.decision must be FALSE_POSITIVE or CONFIRMED_MATCH"})
			return
		}
		if strings.TrimSpace(body.Reason) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "reason is required for sanctions override requests"})
			return
		}
		body.Proposed = map[string]interface{}{
			"screening_log_id": body.EntityID,
			"decision":         dec,
			"reason":           strings.TrimSpace(body.Reason),
		}
	case models.ApprovalEntityBankChange:
		// Bank changes MUST be initiated via PUT /api/firm/profile so the server captures the authoritative snapshot & hash.
		c.JSON(http.StatusBadRequest, gin.H{"error": "bank change requests must be submitted through Firm Profile settings"})
		return
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid entity_type"})
		return
	}

	var fp models.FirmProfile
	_ = h.db.Select("approval_sla_hours").Where("user_id = ?", firmID).First(&fp).Error
	slaHours := fp.ApprovalSLAHours
	if slaHours < 1 || slaHours > 72 {
		slaHours = 24
	}

	var proposedJSON datatypes.JSON
	if body.Proposed != nil {
		if b, err := json.Marshal(body.Proposed); err == nil {
			proposedJSON = datatypes.JSON(b)
		}
	}

	created, err := h.engine.Submit(governance.SubmitInput{
		FirmID:           firmID,
		EntityType:       body.EntityType,
		EntityID:         body.EntityID,
		Action:           body.Action,
		LeadID:           body.LeadID,
		ProductID:        body.ProductID,
		MakerUserID:      actor.UserID,
		MakerRole:        actor.Role,
		PreferredChecker: body.PreferredChecker,
		TouchedByUserIDs: touched,
		ProposedJSON:     proposedJSON,
		PayloadSHA256:    payloadHash,
		Summary:          body.Summary,
		Reason:           body.Reason,
		CutOffAt:         body.CutOffAt,
		SLAHours:         slaHours,
		IdempotencyKey:   c.GetHeader("Idempotency-Key"),
		ClientIP:         actor.ClientIP,
		UserAgent:        actor.UserAgent,
	})
	if err != nil {
		mapGovernanceErr(c, err)
		return
	}
	if body.EntityType == models.ApprovalEntityGeneratedDoc {
		_ = h.db.Model(&models.GeneratedDocument{}).Where("id = ?", body.EntityID).Update("approval_status", "pending").Error
	}
	maskApprovalSensitiveFields(created)
	c.JSON(http.StatusCreated, created)
}

// DecideApproval handles POST /api/approvals/:id/decide.
func (h *GovernanceHandler) DecideApproval(c *gin.Context) {
	firmID := getTargetFirmID(c)
	actor, err := h.loadActorMeta(c, firmID)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	reqID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || reqID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid approval id"})
		return
	}

	var body struct {
		Decision      string `json:"decision" binding:"required"`
		Reason        string `json:"reason"`
		ConfirmPhrase string `json:"confirm_phrase"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	scope := requestAccessScope(c, firmID)
	if scope.IsDenied() {
		c.JSON(http.StatusNotFound, gin.H{"error": "approval request not found"})
		return
	}
	var req models.ApprovalRequest
	q := h.db.Where("id = ? AND firm_id = ?", uint(reqID), firmID)
	if !scope.Unrestricted && !scope.IsSuperAdmin {
		q = q.Where("(maker_user_id IN ? OR assigned_checker_id IN ?)", scope.AllowedUserIDs, scope.AllowedUserIDs)
	}
	if err := q.First(&req).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "approval request not found"})
		return
	}
	liveHash := ""
	if strings.EqualFold(strings.TrimSpace(body.Decision), governance.DecisionApprove) {
		if hsh, hErr := governance.ComputeLivePayloadHash(h.db, &req); hErr == nil {
			liveHash = hsh
		}
	}

	updated, err := h.engine.Decide(governance.DecideInput{
		RequestID:       uint(reqID),
		Decision:        body.Decision,
		Reason:          body.Reason,
		ConfirmPhrase:   body.ConfirmPhrase,
		LivePayloadHash: liveHash,
		Actor:           actor,
	})
	if err != nil {
		if errors.Is(err, governance.ErrStalePayload) && req.EntityType == models.ApprovalEntityGeneratedDoc {
			_ = h.db.Model(&models.GeneratedDocument{}).Where("id = ?", req.EntityID).Update("approval_status", "voided_stale").Error
		}
		mapGovernanceErr(c, err)
		return
	}
	if req.EntityType == models.ApprovalEntityGeneratedDoc {
		statusMap := map[string]string{
			models.ApprovalStatusApproved:  "approved",
			models.ApprovalStatusReturned:  "returned",
			models.ApprovalStatusRejected:  "rejected",
			models.ApprovalStatusCancelled: "none",
		}
		if s, ok := statusMap[updated.Status]; ok {
			_ = h.db.Model(&models.GeneratedDocument{}).Where("id = ?", req.EntityID).Update("approval_status", s).Error
		}
	}
	if req.EntityType == models.ApprovalEntityBankChange {
		if updated.Status == models.ApprovalStatusApproved {
			service.EvictFirmProfileCache(cache.GetClient(), firmID)
		} else if updated.Status == models.ApprovalStatusRejected || updated.Status == models.ApprovalStatusCancelled || updated.Status == models.ApprovalStatusVoidedStale {
			_ = h.db.Model(&models.FirmProfile{}).
				Where("user_id = ?", firmID).
				Update("pending_bank_snapshot_json", datatypes.JSON([]byte(`{}`))).Error
			service.EvictFirmProfileCache(cache.GetClient(), firmID)
		}
	}
	maskApprovalSensitiveFields(updated)
	c.JSON(http.StatusOK, updated)
}

// GetMyOOO handles GET /api/users/me/ooo.
func (h *GovernanceHandler) GetMyOOO(c *gin.Context) {
	uid, ok := extractAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	var row struct {
		DelegateUserID *uint      `gorm:"column:delegate_user_id" json:"delegate_user_id"`
		OOOUntil       *time.Time `gorm:"column:ooo_until" json:"ooo_until"`
	}
	if err := h.db.Table("users").Select("delegate_user_id, ooo_until").Where("id = ? AND deleted_at IS NULL", uid).Take(&row).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}
	c.JSON(http.StatusOK, row)
}

// GetOOOCandidates handles GET /api/users/ooo-candidates.
// Returns minimal metadata (id, name, role, desk — no emails or deal data) for same-firm
// Checker-eligible peers so Owners, Managers, and Checker Employees can assign backups safely.
func (h *GovernanceHandler) GetOOOCandidates(c *gin.Context) {
	firmID := getTargetFirmID(c)
	uid, ok := extractAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	role := strings.ToLower(strings.TrimSpace(c.GetString("role")))
	if role == "super_admin" {
		c.JSON(http.StatusForbidden, gin.H{"error": governance.ErrSuperAdminIsolated.Error()})
		return
	}
	var rows []struct {
		ID   uint   `gorm:"column:id" json:"id"`
		Name string `gorm:"column:name" json:"name"`
		Role string `gorm:"column:role" json:"role"`
		Desk string `gorm:"column:desk" json:"desk"`
	}
	if err := h.db.Table("users").
		Select("id, name, role, COALESCE(NULLIF(LOWER(desk), ''), 'general') AS desk").
		Where("(id = ? OR firm_id = ?) AND id <> ? AND deleted_at IS NULL AND (LOWER(role) IN ('firm_owner', 'individual', 'manager') OR LOWER(desk) IN ('compliance', 'finance'))", firmID, firmID, uid).
		Order("CASE LOWER(role) WHEN 'firm_owner' THEN 1 WHEN 'individual' THEN 1 WHEN 'manager' THEN 2 ELSE 3 END, name ASC").
		Scan(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load delegate candidates"})
		return
	}
	if rows == nil {
		rows = []struct {
			ID   uint   `gorm:"column:id" json:"id"`
			Name string `gorm:"column:name" json:"name"`
			Role string `gorm:"column:role" json:"role"`
			Desk string `gorm:"column:desk" json:"desk"`
		}{}
	}
	c.JSON(http.StatusOK, rows)
}

// UpdateMyOOO handles PUT /api/users/me/ooo.
func (h *GovernanceHandler) UpdateMyOOO(c *gin.Context) {
	firmID := getTargetFirmID(c)
	uid, ok := extractAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	if !h.hasFeature(firmID, "ooo_delegation") {
		c.JSON(http.StatusPaymentRequired, gin.H{
			"error":         "OOO Backup Delegate requires Team 10 or Enterprise.",
			"code":          "FEATURE_LOCKED",
			"required_plan": "team_10",
		})
		return
	}
	var body struct {
		DelegateUserID *uint      `json:"delegate_user_id"`
		OOOUntil       *time.Time `json:"ooo_until"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if body.DelegateUserID != nil && *body.DelegateUserID > 0 {
		if body.OOOUntil == nil || !body.OOOUntil.After(time.Now().UTC()) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "ooo_until must be a future date/time when setting a backup delegate"})
			return
		}
	}
	if err := governance.SetOOODelegate(h.db, firmID, uid, body.DelegateUserID, body.OOOUntil); err != nil {
		mapGovernanceErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"delegate_user_id": body.DelegateUserID, "ooo_until": body.OOOUntil})
}

// UpdateUserDesk handles PUT /api/users/:id/desk (Firm Owner / Manager).
func (h *GovernanceHandler) UpdateUserDesk(c *gin.Context) {
	firmID := getTargetFirmID(c)
	scope := requestAccessScope(c, firmID)
	if !scope.CanManageTeam() || scope.IsDenied() {
		c.JSON(http.StatusForbidden, gin.H{"error": "insufficient permissions"})
		return
	}
	if !h.hasFeature(firmID, "functional_desks") {
		c.JSON(http.StatusPaymentRequired, gin.H{
			"error":         "Functional Desk Presets require Team 10 or Enterprise.",
			"code":          "FEATURE_LOCKED",
			"required_plan": "team_10",
		})
		return
	}
	targetID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || targetID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user id"})
		return
	}
	actorID, _ := extractAuthenticatedUserID(c)
	actorRole := strings.ToLower(strings.TrimSpace(c.GetString("role")))
	if uint(targetID) == actorID && actorRole != "firm_owner" && actorRole != "individual" {
		c.JSON(http.StatusForbidden, gin.H{"error": "you cannot modify your own desk or permissions"})
		return
	}
	var targetUser struct {
		Role string `gorm:"column:role"`
	}
	if err := h.db.Table("users").Select("role").Where("id = ? AND deleted_at IS NULL", uint(targetID)).Take(&targetUser).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}
	targetRole := strings.ToLower(strings.TrimSpace(targetUser.Role))
	if actorRole == "manager" && (targetRole == "firm_owner" || targetRole == "individual" || targetRole == "super_admin") {
		c.JSON(http.StatusForbidden, gin.H{"error": "managers cannot modify owner desks"})
		return
	}
	var body struct {
		Desk        string           `json:"desk" binding:"required"`
		Permissions *map[string]bool `json:"permissions,omitempty"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	var permsToValidate map[string]bool
	if body.Permissions != nil {
		permsToValidate = *body.Permissions
	}
	if len(permsToValidate) > 0 && !h.hasFeature(firmID, "advanced_permissions") {
		c.JSON(http.StatusPaymentRequired, gin.H{
			"error":         "Advanced custom permission overrides require Enterprise.",
			"code":          "FEATURE_LOCKED",
			"required_plan": "enterprise",
		})
		return
	}
	if err := governance.ValidateDeskAndOverrides(body.Desk, permsToValidate); err != nil {
		mapGovernanceErr(c, err)
		return
	}
	ok, err := authz.CanReassignTarget(h.db, scope, uint(targetID))
	if err != nil || !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "target user is outside your firm or team"})
		return
	}
	updates := map[string]interface{}{
		"desk":       governance.NormalizeDesk(body.Desk),
		"updated_at": time.Now().UTC(),
	}
	if body.Permissions != nil {
		permBytes := []byte(`{}`)
		if len(*body.Permissions) > 0 {
			permBytes, _ = json.Marshal(*body.Permissions)
		}
		updates["permissions_json"] = datatypes.JSON(permBytes)
	}
	if err := h.db.Table("users").
		Where("id = ? AND deleted_at IS NULL", uint(targetID)).
		Updates(updates).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update desk"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"user_id": uint(targetID), "desk": governance.NormalizeDesk(body.Desk)})
}

// GetGovernancePolicy handles GET /api/firm/governance-policy.
func (h *GovernanceHandler) GetGovernancePolicy(c *gin.Context) {
	firmID := getTargetFirmID(c)
	var fp models.FirmProfile
	if err := h.db.Select("governance_mode, approval_sla_hours, require_bank_change_approval, bank_changed_unacked, pending_bank_snapshot_json").
		Where("user_id = ?", firmID).First(&fp).Error; err != nil {
		c.JSON(http.StatusOK, gin.H{
			"governance_mode":              "standard",
			"approval_sla_hours":           24,
			"require_bank_change_approval": false,
			"bank_changed_unacked":         false,
			"has_pending_bank_change":      false,
			"active_checkers_count":        1,
		})
		return
	}
	checkers, _ := governance.CountActiveCheckers(h.db, firmID)
	hasPending := len(fp.PendingBankSnapshotJSON) > 0 && string(fp.PendingBankSnapshotJSON) != "{}" && string(fp.PendingBankSnapshotJSON) != "null"
	c.JSON(http.StatusOK, gin.H{
		"governance_mode":              fp.GovernanceMode,
		"approval_sla_hours":           fp.ApprovalSLAHours,
		"require_bank_change_approval": fp.RequireBankChangeApproval,
		"bank_changed_unacked":         fp.BankChangedUnacked,
		"has_pending_bank_change":      hasPending,
		"active_checkers_count":        checkers,
	})
}

// UpdateGovernancePolicy handles PUT /api/firm/governance-policy (Owner only).
func (h *GovernanceHandler) UpdateGovernancePolicy(c *gin.Context) {
	firmID := getTargetFirmID(c)
	var body struct {
		GovernanceMode            string `json:"governance_mode"`
		ApprovalSLAHours          int    `json:"approval_sla_hours"`
		RequireBankChangeApproval *bool  `json:"require_bank_change_approval"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	mode := strings.ToLower(strings.TrimSpace(body.GovernanceMode))
	if mode == "" {
		mode = "standard"
	}
	if mode != "standard" && mode != "strict_four_eyes" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "governance_mode must be 'standard' or 'strict_four_eyes'"})
		return
	}
	if mode == "standard" && h.hasFeature(firmID, "mandatory_four_eyes") {
		c.JSON(http.StatusForbidden, gin.H{"error": "strict four-eyes governance is mandatory on your Enterprise policy and cannot be disabled"})
		return
	}
	if mode == "strict_four_eyes" {
		if !h.hasFeature(firmID, "maker_checker") {
			c.JSON(http.StatusPaymentRequired, gin.H{
				"error":         "Four-Eyes Maker-Checker requires Team 10 or Enterprise.",
				"code":          "FEATURE_LOCKED",
				"required_plan": "team_10",
			})
			return
		}
		// Solo-owner anti-deadlock guard: refuse strict_four_eyes if < 2 active Checkers exist.
		checkers, err := governance.CountActiveCheckers(h.db, firmID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to count active checkers"})
			return
		}
		if checkers < 2 {
			c.JSON(http.StatusConflict, gin.H{
				"error": fmt.Sprintf("Cannot enable Strict Four-Eyes with only %d active Checker(s). Add a Manager or assign a Compliance/Finance Desk user first to prevent locking out your firm.", checkers),
			})
			return
		}
	}
	sla := body.ApprovalSLAHours
	if sla == 0 {
		sla = 24
	}
	if sla < 1 || sla > 72 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "approval_sla_hours must be between 1 and 72"})
		return
	}
	updates := map[string]interface{}{
		"governance_mode":    mode,
		"approval_sla_hours": sla,
		"updated_at":         time.Now().UTC(),
	}
	if body.RequireBankChangeApproval != nil {
		if !*body.RequireBankChangeApproval && h.hasFeature(firmID, "mandatory_four_eyes") {
			c.JSON(http.StatusForbidden, gin.H{"error": "bank change approval hold is mandatory on your Enterprise policy"})
			return
		}
		if *body.RequireBankChangeApproval && !h.hasFeature(firmID, "bank_change_approval") {
			c.JSON(http.StatusPaymentRequired, gin.H{
				"error":         "Bank Change Approval Hold requires Team 10 or Enterprise.",
				"code":          "FEATURE_LOCKED",
				"required_plan": "team_10",
			})
			return
		}
		updates["require_bank_change_approval"] = *body.RequireBankChangeApproval
	}
	res := h.db.Model(&models.FirmProfile{}).Where("user_id = ?", firmID).Updates(updates)
	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update governance policy"})
		return
	}
	if res.RowsAffected == 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "complete your firm profile before updating governance policy"})
		return
	}
	service.EvictFirmProfileCache(cache.GetClient(), firmID)
	h.GetGovernancePolicy(c)
}

// RevertBankChange handles POST /api/firm/bank-change/revert (Owner 1-click safety net).
func (h *GovernanceHandler) RevertBankChange(c *gin.Context) {
	firmID := getTargetFirmID(c)
	actorID, ok := extractAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	err := h.db.Transaction(func(tx *gorm.DB) error {
		var fp models.FirmProfile
		q := tx.Where("user_id = ?", firmID)
		if tx.Dialector.Name() == "postgres" {
			q = q.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		if err := q.First(&fp).Error; err != nil {
			return err
		}
		if len(fp.PrevBankSnapshotJSON) == 0 || string(fp.PrevBankSnapshotJSON) == "{}" || string(fp.PrevBankSnapshotJSON) == "null" {
			return errors.New("no previous bank snapshot available to revert")
		}
		var prev governance.BankSnapshot
		if err := json.Unmarshal(fp.PrevBankSnapshotJSON, &prev); err != nil {
			return err
		}
		if err := tx.Model(&models.FirmProfile{}).
			Where("user_id = ?", firmID).
			Updates(map[string]interface{}{
				"bank_name":                  prev.BankName,
				"bank_branch":                prev.BankBranch,
				"bank_account_no":            prev.BankAccountNo,
				"bank_swift":                 prev.BankSWIFT,
				"bank_iban":                  prev.BankIBAN,
				"prev_bank_snapshot_json":    datatypes.JSON([]byte(`{}`)),
				"pending_bank_snapshot_json": datatypes.JSON([]byte(`{}`)),
				"bank_changed_unacked":       false,
				"updated_at":                 time.Now().UTC(),
			}).Error; err != nil {
			return err
		}
		_, _ = governance.VoidPendingForEntityTx(tx, firmID, models.ApprovalEntityBankChange, fp.ID, actorID, c.GetString("role"), "Owner reverted bank details")
		_ = tx.Create(&models.Notification{
			UserID:   firmID,
			FirmID:   firmID,
			Type:     "bank_details_reverted",
			Title:    "Bank Details Reverted",
			Message:  fmt.Sprintf("Bank coordinates restored to %s / SWIFT %s by user #%d.", governance.MaskBankValue(prev.BankAccountNo), governance.MaskBankValue(prev.BankSWIFT), actorID),
			Severity: "info",
		}).Error
		return nil
	})
	if err != nil {
		if strings.Contains(err.Error(), "no previous bank snapshot") {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	service.EvictFirmProfileCache(cache.GetClient(), firmID)
	c.JSON(http.StatusOK, gin.H{"message": "bank details reverted to previous verified snapshot"})
}

// AcknowledgeBankChange handles POST /api/firm/bank-change/acknowledge.
func (h *GovernanceHandler) AcknowledgeBankChange(c *gin.Context) {
	firmID := getTargetFirmID(c)
	if err := h.db.Model(&models.FirmProfile{}).
		Where("user_id = ?", firmID).
		Updates(map[string]interface{}{
			"bank_changed_unacked":    false,
			"prev_bank_snapshot_json": datatypes.JSON([]byte(`{}`)),
			"updated_at":              time.Now().UTC(),
		}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to acknowledge bank change"})
		return
	}
	service.EvictFirmProfileCache(cache.GetClient(), firmID)
	c.JSON(http.StatusOK, gin.H{"message": "bank change acknowledged"})
}
