package governance

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"exim-backend/internal/models"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Decision action constants.
const (
	DecisionApprove    = "APPROVE"
	DecisionReturn     = "RETURN"
	DecisionReject     = "REJECT"
	DecisionCancel     = "CANCEL"
	DecisionBreakGlass = "BREAK_GLASS"

	BreakGlassConfirmPhrase = "BREAK_GLASS_OVERRIDE"
)

var (
	ErrSuperAdminIsolated = errors.New("super_admin cannot act as maker or checker inside a customer firm")
	ErrSelfApproval       = errors.New("maker cannot approve their own request")
	ErrTouchedByConflict  = errors.New("user who previously edited or touched this request cannot approve it")
	ErrInsufficientCaps   = errors.New("actor lacks required checker capability for this request")
	ErrStalePayload       = errors.New("payload changed after submission; request has been voided as stale")
	ErrReasonRequired     = errors.New("reason is required for this decision")
	ErrBreakGlassConfirm  = errors.New("exact typed confirmation BREAK_GLASS_OVERRIDE is required")
	ErrNotPending         = errors.New("approval request is no longer pending")
	ErrRequestNotFound    = errors.New("approval request not found")
	ErrInvalidDecision    = errors.New("invalid approval decision")
	ErrNotMaker           = errors.New("only the request maker can cancel a pending request")
	ErrOnlyOwnerBreak     = errors.New("only the firm owner can perform a break-glass override")
	ErrPendingDuplicate   = errors.New("a pending approval request already exists for this entity and action")
	ErrIdempotencyConflict = errors.New("idempotency key was already used for a different request")
)

// ActorMeta describes the authenticated human taking a governance action.
type ActorMeta struct {
	UserID    uint
	Role      string
	Desk      string
	FirmID    uint
	ClientIP  string
	UserAgent string
	Caps      map[string]struct{}
}

// SubmitInput describes a new approval request submission.
type SubmitInput struct {
	FirmID            uint
	EntityType        string
	EntityID          uint
	Action            string
	LeadID            *uint
	ProductID         *uint
	MakerUserID       uint
	PreferredChecker  uint
	TouchedByUserIDs  []uint
	ProposedJSON      datatypes.JSON
	Diff              []FieldDiff
	PayloadSHA256     string
	Summary           string
	Reason            string
	CutOffAt          *time.Time
	SLAHours          int
	IdempotencyKey    string
	ClientIP          string
	UserAgent         string
	MakerRole         string
	ForceAllowSingle  bool // reserved for non-strict flows
}

// DecideInput describes a checker decision on an existing approval request.
type DecideInput struct {
	RequestID       uint
	Decision        string
	Reason          string
	ConfirmPhrase   string
	LivePayloadHash string // recomputed hash of live record for TOCTOU guard
	Actor           ActorMeta
}

// LedgerCallback optionally writes an immutable SHA-256 hash-chained DealActivity row inside tx.
type LedgerCallback func(tx *gorm.DB, req *models.ApprovalRequest, eventType string, actor ActorMeta, reason string) error

// ApplyApprovedCallback executes the domain side effect (e.g. finalize doc, apply bank change) inside the SAME tx.
type ApplyApprovedCallback func(tx *gorm.DB, req *models.ApprovalRequest, actor ActorMeta) error

// Engine coordinates strict Four-Eyes approval workflows with pessimistic row locking.
type Engine struct {
	db            *gorm.DB
	onLedgerEvent LedgerCallback
	onApproved    ApplyApprovedCallback
}

func NewEngine(db *gorm.DB) *Engine {
	return &Engine{db: db}
}

func (e *Engine) SetLedgerCallback(cb LedgerCallback) {
	e.onLedgerEvent = cb
}

func (e *Engine) SetApplyApprovedCallback(cb ApplyApprovedCallback) {
	e.onApproved = cb
}

// ParseTouchedBySet deserializes touched_by_json into an O(1) lookup set.
func ParseTouchedBySet(raw datatypes.JSON) map[uint]struct{} {
	set := make(map[uint]struct{})
	if len(raw) == 0 {
		return set
	}
	var ids []uint
	if err := json.Unmarshal(raw, &ids); err != nil {
		return set
	}
	for _, id := range ids {
		if id > 0 {
			set[id] = struct{}{}
		}
	}
	return set
}

// MarshalTouchedBySet converts a user ID set into deterministic JSON array.
func MarshalTouchedBySet(ids []uint, makerID uint) datatypes.JSON {
	seen := make(map[uint]struct{}, len(ids)+1)
	out := make([]uint, 0, len(ids)+1)
	add := func(id uint) {
		if id == 0 {
			return
		}
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	add(makerID)
	for _, id := range ids {
		add(id)
	}
	b, _ := json.Marshal(out)
	return datatypes.JSON(b)
}

func lockForUpdate(tx *gorm.DB) *gorm.DB {
	if tx.Dialector.Name() == "postgres" {
		return tx.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	return tx
}

// Submit creates a PENDING approval request (or returns existing on matching Idempotency-Key).
func (e *Engine) Submit(in SubmitInput) (*models.ApprovalRequest, error) {
	if strings.EqualFold(strings.TrimSpace(in.MakerRole), "super_admin") {
		return nil, ErrSuperAdminIsolated
	}
	if in.FirmID == 0 || in.EntityID == 0 || in.MakerUserID == 0 || strings.TrimSpace(in.EntityType) == "" {
		return nil, errors.New("firm_id, entity_type, entity_id, and maker_user_id are required")
	}
	action := strings.ToLower(strings.TrimSpace(in.Action))
	if action == "" {
		action = "approve"
	}

	var out *models.ApprovalRequest
	err := e.db.Transaction(func(tx *gorm.DB) error {
		created, err := e.SubmitTx(tx, in)
		if err != nil {
			return err
		}
		out = created
		return nil
	})
	return out, err
}

// SubmitTx creates a PENDING approval request inside a caller-supplied transaction.
func (e *Engine) SubmitTx(tx *gorm.DB, in SubmitInput) (*models.ApprovalRequest, error) {
	if strings.EqualFold(strings.TrimSpace(in.MakerRole), "super_admin") {
		return nil, ErrSuperAdminIsolated
	}
	idemKey := strings.TrimSpace(in.IdempotencyKey)
	if idemKey != "" {
		var existing models.ApprovalRequest
		if err := tx.Where("idempotency_key = ? AND firm_id = ?", idemKey, in.FirmID).First(&existing).Error; err == nil {
			if existing.MakerUserID != in.MakerUserID || existing.EntityType != in.EntityType || existing.EntityID != in.EntityID {
				return nil, ErrIdempotencyConflict
			}
			return &existing, nil
		}
	}

	action := strings.ToLower(strings.TrimSpace(in.Action))
	if action == "" {
		action = "approve"
	}

	// Fast check for competing pending request (DB partial unique index also enforces under race).
	var dup int64
	if err := tx.Model(&models.ApprovalRequest{}).
		Where("firm_id = ? AND entity_type = ? AND entity_id = ? AND action = ? AND status = ?",
			in.FirmID, in.EntityType, in.EntityID, action, models.ApprovalStatusPending).
		Count(&dup).Error; err != nil {
		return nil, err
	}
	if dup > 0 {
		return nil, ErrPendingDuplicate
	}

	touchedJSON := MarshalTouchedBySet(in.TouchedByUserIDs, in.MakerUserID)
	touchedSet := ParseTouchedBySet(touchedJSON)

	proposed := in.ProposedJSON
	if len(proposed) == 0 {
		proposed = datatypes.JSON([]byte(`{}`))
	}
	payloadHash := strings.TrimSpace(in.PayloadSHA256)
	if payloadHash == "" {
		h, err := CanonicalJSONSHA256(proposed)
		if err != nil {
			return nil, err
		}
		payloadHash = h
	}
	diffBytes := []byte(`[]`)
	if len(in.Diff) > 0 {
		if b, err := json.Marshal(in.Diff); err == nil {
			diffBytes = b
		}
	}

	now := time.Now().UTC()
	slaHours := in.SLAHours
	if slaHours < 1 || slaHours > 72 {
		slaHours = 24
	}
	slaDue := now.Add(time.Duration(slaHours) * time.Hour)
	if in.CutOffAt != nil && in.CutOffAt.Before(slaDue) && in.CutOffAt.After(now) {
		slaDue = in.CutOffAt.UTC()
	}
	nextEsc := slaDue.Add(-time.Duration(slaHours/2) * time.Hour)
	if nextEsc.Before(now.Add(15 * time.Minute)) {
		nextEsc = now.Add(15 * time.Minute)
	}

	checkerID, delegatedFrom := ResolveEffectiveChecker(tx, in.FirmID, in.PreferredChecker, in.MakerUserID, touchedSet, now)
	var checkerPtr *uint
	if checkerID > 0 {
		c := checkerID
		checkerPtr = &c
	}
	var idemPtr *string
	if idemKey != "" {
		k := idemKey
		idemPtr = &k
	}

	req := &models.ApprovalRequest{
		FirmID:              in.FirmID,
		EntityType:          in.EntityType,
		EntityID:            in.EntityID,
		Action:              action,
		LeadID:              in.LeadID,
		ProductID:           in.ProductID,
		MakerUserID:         in.MakerUserID,
		AssignedCheckerID:   checkerPtr,
		DelegatedFromUserID: delegatedFrom,
		TouchedByJSON:       touchedJSON,
		Status:              models.ApprovalStatusPending,
		ProposedJSON:        proposed,
		DiffJSON:            datatypes.JSON(diffBytes),
		PayloadSHA256:       payloadHash,
		Summary:             strings.TrimSpace(in.Summary),
		Reason:              strings.TrimSpace(in.Reason),
		CutOffAt:            in.CutOffAt,
		SLADueAt:            &slaDue,
		NextEscalationAt:    &nextEsc,
		IdempotencyKey:      idemPtr,
		Version:             1,
	}
	if err := tx.Create(req).Error; err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "uq_approval_pending_entity") ||
			strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, ErrPendingDuplicate
		}
		return nil, err
	}

	makerID := in.MakerUserID
	if err := tx.Create(&models.ApprovalEvent{
		RequestID:           req.ID,
		FirmID:              req.FirmID,
		EventType:           "SUBMITTED",
		ActorUserID:         &makerID,
		ActorRole:           in.MakerRole,
		DelegatedFromUserID: delegatedFrom,
		Reason:              req.Reason,
		ClientIP:            in.ClientIP,
		UserAgent:           in.UserAgent,
	}).Error; err != nil {
		return nil, err
	}

	if checkerPtr != nil {
		severity := "info"
		title := "Approval Required"
		if in.CutOffAt != nil && time.Until(*in.CutOffAt) < 24*time.Hour {
			severity = "warning"
			title = "Urgent Approval · Port Cut-Off < 24h"
		}
		_ = tx.Create(&models.Notification{
			UserID:   *checkerPtr,
			FirmID:   req.FirmID,
			Type:     "approval_requested",
			Title:    title,
			Message:  fmt.Sprintf("Review pending for %s (#%d): %s", req.EntityType, req.EntityID, req.Summary),
			LeadID:   req.LeadID,
			Severity: severity,
		}).Error
	}

	if e.onLedgerEvent != nil && req.ProductID != nil && *req.ProductID > 0 {
		_ = tx.SavePoint("sp_gov_ledger_submit")
		if lErr := e.onLedgerEvent(tx, req, "SUBMITTED", ActorMeta{
			UserID:    in.MakerUserID,
			Role:      in.MakerRole,
			FirmID:    in.FirmID,
			ClientIP:  in.ClientIP,
			UserAgent: in.UserAgent,
		}, req.Reason); lErr != nil {
			_ = tx.RollbackTo("sp_gov_ledger_submit")
		}
	}
	return req, nil
}

// Decide executes a strict FSM transition under SELECT ... FOR UPDATE.
func (e *Engine) Decide(in DecideInput) (*models.ApprovalRequest, error) {
	role := strings.ToLower(strings.TrimSpace(in.Actor.Role))
	if role == "super_admin" {
		return nil, ErrSuperAdminIsolated
	}
	decision := strings.ToUpper(strings.TrimSpace(in.Decision))
	reason := strings.TrimSpace(in.Reason)

	switch decision {
	case DecisionApprove, DecisionReturn, DecisionReject, DecisionCancel, DecisionBreakGlass:
	default:
		return nil, fmt.Errorf("%w: %q", ErrInvalidDecision, in.Decision)
	}

	var updated *models.ApprovalRequest
	var staleErr error
	err := e.db.Transaction(func(tx *gorm.DB) error {
		var req models.ApprovalRequest
		if err := lockForUpdate(tx).
			Where("id = ? AND firm_id = ?", in.RequestID, in.Actor.FirmID).
			First(&req).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrRequestNotFound
			}
			return err
		}
		if req.Status != models.ApprovalStatusPending {
			return ErrNotPending
		}

		// Cancel: only maker may cancel their own pending request.
		if decision == DecisionCancel {
			if in.Actor.UserID != req.MakerUserID {
				return ErrNotMaker
			}
			return e.finishDecisionTx(tx, &req, models.ApprovalStatusCancelled, "CANCELLED", in.Actor, reason)
		}

		// Return / Reject require non-empty reason to prevent WhatsApp back-channel confusion.
		if (decision == DecisionReturn || decision == DecisionReject) && reason == "" {
			return ErrReasonRequired
		}

		// Break-glass: Firm Owner / Individual only, typed confirmation + mandatory reason + alerts ALL other Checkers.
		if decision == DecisionBreakGlass {
			if role != "firm_owner" && role != "individual" {
				return ErrOnlyOwnerBreak
			}
			if strings.TrimSpace(in.ConfirmPhrase) != BreakGlassConfirmPhrase {
				return ErrBreakGlassConfirm
			}
			if reason == "" {
				return ErrReasonRequired
			}
			if e.onApproved != nil {
				if err := e.onApproved(tx, &req, in.Actor); err != nil {
					return err
				}
			}
			if err := e.finishDecisionTx(tx, &req, models.ApprovalStatusApproved, "BREAK_GLASS_OVERRIDE", in.Actor, reason); err != nil {
				return err
			}
			e.alertAllOtherCheckersTx(tx, &req, in.Actor, reason)
			updated = &req
			return nil
		}

		// Checker capability check.
		reqCap := RequiredCheckerCapability(req.EntityType)
		if !HasCapability(in.Actor.Caps, reqCap) && !HasCapability(in.Actor.Caps, CapApprovalsDecide) {
			return ErrInsufficientCaps
		}

		// Four-Eyes enforcement for APPROVE: actor != maker AND actor not in touched_by set!
		if decision == DecisionApprove {
			if in.Actor.UserID == req.MakerUserID {
				return ErrSelfApproval
			}
			touched := ParseTouchedBySet(req.TouchedByJSON)
			if _, hit := touched[in.Actor.UserID]; hit {
				return ErrTouchedByConflict
			}
			// TOCTOU live payload SHA-256 verification.
			if liveHash := strings.TrimSpace(in.LivePayloadHash); liveHash != "" && strings.TrimSpace(req.PayloadSHA256) != "" {
				if !strings.EqualFold(liveHash, strings.TrimSpace(req.PayloadSHA256)) {
					_ = e.finishDecisionTx(tx, &req, models.ApprovalStatusVoidedStale, "VOIDED_STALE", in.Actor, "Payload hash mismatch detected during approval (TOCTOU guard)")
					// Commit the VOIDED_STALE transition before returning ErrStalePayload!
					staleErr = ErrStalePayload
					updated = &req
					return nil
				}
			}
			if e.onApproved != nil {
				if err := e.onApproved(tx, &req, in.Actor); err != nil {
					return err
				}
			}
			if err := e.finishDecisionTx(tx, &req, models.ApprovalStatusApproved, "APPROVED", in.Actor, reason); err != nil {
				return err
			}
			updated = &req
			return nil
		}

		newStatus := models.ApprovalStatusReturned
		eventType := "RETURNED"
		if decision == DecisionReject {
			newStatus = models.ApprovalStatusRejected
			eventType = "REJECTED"
		}
		if err := e.finishDecisionTx(tx, &req, newStatus, eventType, in.Actor, reason); err != nil {
			return err
		}
		updated = &req
		return nil
	})
	if err != nil {
		return nil, err
	}
	if staleErr != nil {
		return updated, staleErr
	}
	return updated, nil
}

func (e *Engine) finishDecisionTx(tx *gorm.DB, req *models.ApprovalRequest, status, eventType string, actor ActorMeta, reason string) error {
	now := time.Now().UTC()
	actorID := actor.UserID
	if err := tx.Model(&models.ApprovalRequest{}).
		Where("id = ? AND status = ?", req.ID, models.ApprovalStatusPending).
		Updates(map[string]interface{}{
			"status":              status,
			"decision_reason":     reason,
			"resolved_by_user_id": &actorID,
			"resolved_at":         &now,
			"next_escalation_at":  nil,
			"version":             gorm.Expr("version + 1"),
			"updated_at":          now,
		}).Error; err != nil {
		return err
	}

	req.Status = status
	req.DecisionReason = reason
	req.ResolvedByUserID = &actorID
	req.ResolvedAt = &now
	req.NextEscalationAt = nil

	if err := tx.Create(&models.ApprovalEvent{
		RequestID:           req.ID,
		FirmID:              req.FirmID,
		EventType:           eventType,
		ActorUserID:         &actorID,
		ActorRole:           actor.Role,
		DelegatedFromUserID: req.DelegatedFromUserID,
		Reason:              reason,
		ClientIP:            actor.ClientIP,
		UserAgent:           actor.UserAgent,
	}).Error; err != nil {
		return err
	}

	// Notify maker of decision (never silently ignore returns/rejects).
	if req.MakerUserID != actor.UserID {
		sev := "info"
		if status == models.ApprovalStatusReturned || status == models.ApprovalStatusRejected || status == models.ApprovalStatusVoidedStale {
			sev = "warning"
		}
		msg := fmt.Sprintf("Your %s request (#%d) was marked %s.", req.EntityType, req.EntityID, status)
		if reason != "" {
			msg += " Reason: " + reason
		}
		_ = tx.Create(&models.Notification{
			UserID:   req.MakerUserID,
			FirmID:   req.FirmID,
			Type:     "approval_decided",
			Title:    fmt.Sprintf("Approval %s", status),
			Message:  msg,
			LeadID:   req.LeadID,
			Severity: sev,
		}).Error
	}

	if e.onLedgerEvent != nil && req.ProductID != nil && *req.ProductID > 0 {
		_ = tx.SavePoint("sp_gov_ledger_decide")
		if lErr := e.onLedgerEvent(tx, req, eventType, actor, reason); lErr != nil {
			_ = tx.RollbackTo("sp_gov_ledger_decide")
		}
	}
	return nil
}

func (e *Engine) alertAllOtherCheckersTx(tx *gorm.DB, req *models.ApprovalRequest, actor ActorMeta, reason string) {
	nodes, err := loadFirmUsersMap(tx, req.FirmID)
	if err != nil {
		return
	}
	for uid, n := range nodes {
		if uid == actor.UserID {
			continue
		}
		if HasCapability(ResolveCapabilities(n.Role, n.Desk, n.PermissionsJSON), CapApprovalsDecide) {
			_ = tx.Create(&models.Notification{
				UserID:   uid,
				FirmID:   req.FirmID,
				Type:     "break_glass_override",
				Title:    "CRITICAL: Break-Glass Override Used",
				Message:  fmt.Sprintf("User #%d used emergency BREAK_GLASS_OVERRIDE on %s (#%d). Reason: %s", actor.UserID, req.EntityType, req.EntityID, reason),
				LeadID:   req.LeadID,
				Severity: "critical",
			}).Error
		}
	}
}

// VoidPendingForEntityTx atomically voids any PENDING approval request when the underlying
// document/file is edited, overwritten, or deleted (prevents TOCTOU bait-and-switch).
func VoidPendingForEntityTx(tx *gorm.DB, firmID uint, entityType string, entityID, actorID uint, actorRole, reason string) (int64, error) {
	var pending []models.ApprovalRequest
	q := lockForUpdate(tx).
		Where("entity_type = ? AND entity_id = ? AND status = ?", entityType, entityID, models.ApprovalStatusPending)
	if firmID > 0 {
		q = q.Where("firm_id = ?", firmID)
	}
	if err := q.Find(&pending).Error; err != nil {
		return 0, err
	}
	if len(pending) == 0 {
		return 0, nil
	}

	now := time.Now().UTC()
	var actorPtr *uint
	if actorID > 0 {
		a := actorID
		actorPtr = &a
	}
	for i := range pending {
		r := &pending[i]
		if err := tx.Model(&models.ApprovalRequest{}).
			Where("id = ? AND status = ?", r.ID, models.ApprovalStatusPending).
			Updates(map[string]interface{}{
				"status":              models.ApprovalStatusVoidedStale,
				"decision_reason":     reason,
				"resolved_by_user_id": actorPtr,
				"resolved_at":         &now,
				"next_escalation_at":  nil,
				"version":             gorm.Expr("version + 1"),
				"updated_at":          now,
			}).Error; err != nil {
			return 0, err
		}
		_ = tx.Create(&models.ApprovalEvent{
			RequestID:   r.ID,
			FirmID:      r.FirmID,
			EventType:   "VOIDED_STALE",
			ActorUserID: actorPtr,
			ActorRole:   actorRole,
			Reason:      reason,
		}).Error
		_ = tx.Create(&models.Notification{
			UserID:   r.MakerUserID,
			FirmID:   r.FirmID,
			Type:     "approval_voided_stale",
			Title:    "Pending Approval Voided (Edited)",
			Message:  fmt.Sprintf("Your pending %s request (#%d) was voided because the record changed: %s. Re-submit when ready.", r.EntityType, r.EntityID, reason),
			LeadID:   r.LeadID,
			Severity: "warning",
		}).Error
	}
	return int64(len(pending)), nil
}

// CountActiveCheckers counts distinct active firm users who hold CapApprovalsDecide (excluding super_admin/buyer).
// Used to block strict_four_eyes activation on solo-owner accounts (anti-deadlock guard).
func CountActiveCheckers(db *gorm.DB, firmID uint) (int, error) {
	nodes, err := loadFirmUsersMap(db, firmID)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, n := range nodes {
		if HasCapability(ResolveCapabilities(n.Role, n.Desk, n.PermissionsJSON), CapApprovalsDecide) {
			count++
		}
	}
	return count, nil
}
