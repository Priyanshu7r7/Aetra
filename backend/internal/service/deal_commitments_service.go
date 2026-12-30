package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"exim-backend/internal/authz"
	"exim-backend/internal/models"
	"exim-backend/internal/service/ledger"

	"gorm.io/gorm"
)

const (
	UrgencyOverdue  = "OVERDUE"
	UrgencyCritical = "CRITICAL"
	UrgencyDueSoon  = "DUE_SOON"
	UrgencyCalm     = "CALM"
)

// CommitmentAlertItem is a flat, O(1)-renderable commitment alert joined with deal & buyer names.
type CommitmentAlertItem struct {
	ID               uint      `json:"id"`
	ProductID        uint      `json:"product_id"`
	ProductPublicID  string    `json:"product_public_id"`
	DealNumber       int       `json:"deal_number"`
	ProductName      string    `json:"product_name"`
	LeadID           uint      `json:"lead_id"`
	LeadPublicID     string    `json:"lead_public_id"`
	LeadName         string    `json:"lead_name"`
	Title            string    `json:"title"`
	DueAt            time.Time `json:"due_at"`
	Status           string    `json:"status"`
	UrgencyTier      string    `json:"urgency_tier"`
	RemainingSeconds int64     `json:"remaining_seconds"`
	AssignedToUserID      *uint     `json:"assigned_to_user_id,omitempty"`
	AssignedToName        string    `json:"assigned_to_name"`
	AssignedToRole        string    `json:"assigned_to_role,omitempty"`
	AssignedToManagerName string    `json:"assigned_to_manager_name,omitempty"`
	OwnerUserID           uint      `json:"owner_user_id,omitempty"`
	OwnerName             string    `json:"owner_name,omitempty"`
	OwnerRole             string    `json:"owner_role,omitempty"`
	OwnerManagerName      string    `json:"owner_manager_name,omitempty"`
}

// ClassifyCommitmentUrgency categorizes an open commitment into 4 escalating urgency tiers.
func ClassifyCommitmentUrgency(dueAt, now time.Time) (string, int64) {
	rem := int64(dueAt.Sub(now).Seconds())
	if rem <= 0 {
		return UrgencyOverdue, rem
	}
	if rem <= 3600 {
		return UrgencyCritical, rem
	}
	if rem <= 86400 {
		return UrgencyDueSoon, rem
	}
	return UrgencyCalm, rem
}

// DealCommitmentsService manages follow-up promises, SLA due dates, and completion states.
type DealCommitmentsService struct {
	db *gorm.DB
}

// NewDealCommitmentsService creates a DealCommitmentsService backed by db.
func NewDealCommitmentsService(db *gorm.DB) *DealCommitmentsService {
	return &DealCommitmentsService{db: db}
}

// ListCommitments returns all follow-up commitments for a deal sorted open/earliest-due first.
func (s *DealCommitmentsService) ListCommitments(productID, firmID uint, role string) ([]models.DealCommitment, error) {
	if _, _, err := ledger.VerifyDealOwnership(s.db, productID, firmID, role, true); err != nil {
		return nil, err
	}
	var items []models.DealCommitment
	if err := s.db.Where("product_id = ?", productID).
		Order("CASE WHEN status = 'OPEN' THEN 0 ELSE 1 END ASC, due_at ASC").
		Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

// CreateCommitment adds a tracked follow-up commitment for a deal.
func (s *DealCommitmentsService) CreateCommitment(productID, firmID uint, title string, dueAt time.Time, assignedUserID uint, actor ledger.ActorContext) (*models.DealCommitment, error) {
	_, lead, err := ledger.VerifyDealOwnership(s.db, productID, firmID, actor.Role, true)
	if err != nil {
		return nil, err
	}
	cleanTitle := strings.TrimSpace(title)
	if cleanTitle == "" {
		return nil, errors.New("commitment title is required")
	}
	if dueAt.IsZero() {
		dueAt = time.Now().UTC().AddDate(0, 0, 3)
	}

	assigneeName := actor.Name
	assigneeID := assignedUserID
	if assigneeID > 0 {
		assigneeCtx := ledger.ResolveActorFromDB(s.db, assigneeID, lead.FirmID, actor.Role, ledger.SourceUserUI, "")
		assigneeName = assigneeCtx.Name
	} else {
		assigneeID = actor.UserID
	}

	now := time.Now().UTC()
	item := &models.DealCommitment{
		ProductID:        productID,
		FirmID:           lead.FirmID,
		Title:            truncateStr(cleanTitle, 250),
		DueAt:            dueAt.UTC(),
		Status:           models.CommitmentOpen,
		AssignedToUserID: assigneeID,
		AssignedToName:   assigneeName,
		CreatedByUserID:  actor.UserID,
		CreatedByName:    actor.Name,
		Version:          1,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := s.db.Create(item).Error; err != nil {
		return nil, err
	}
	RecalculateDealHealthDB(s.db, productID)
	return item, nil
}

func (s *DealCommitmentsService) applyCommitmentUpdate(commitmentID, firmID uint, actor ledger.ActorContext, updates map[string]interface{}) (*models.DealCommitment, error) {
	var item models.DealCommitment
	if err := s.db.First(&item, commitmentID).Error; err != nil {
		return nil, err
	}
	if _, _, err := ledger.VerifyDealOwnership(s.db, item.ProductID, firmID, actor.Role, true); err != nil {
		return nil, err
	}
	updates["version"] = item.Version + 1
	updates["updated_at"] = time.Now().UTC()

	if err := s.db.Model(&models.DealCommitment{}).Where("id = ?", commitmentID).Updates(updates).Error; err != nil {
		return nil, err
	}
	if err := s.db.First(&item, commitmentID).Error; err != nil {
		return nil, err
	}
	RecalculateDealHealthDB(s.db, item.ProductID)
	return &item, nil
}

// UpdateStatus transitions a commitment between OPEN, DONE, and CANCELLED safely.
func (s *DealCommitmentsService) UpdateStatus(commitmentID, firmID uint, newStatus string, actor ledger.ActorContext) (*models.DealCommitment, error) {
	normalized := strings.ToUpper(strings.TrimSpace(newStatus))
	if normalized != models.CommitmentOpen && normalized != models.CommitmentDone && normalized != models.CommitmentCancelled {
		return nil, errors.New("invalid commitment status")
	}

	now := time.Now().UTC()
	updates := map[string]interface{}{
		"status": normalized,
	}
	if normalized == models.CommitmentDone {
		updates["completed_at"] = now
		updates["completed_by_name"] = actor.Name
	} else {
		updates["completed_at"] = nil
		updates["completed_by_name"] = ""
	}
	return s.applyCommitmentUpdate(commitmentID, firmID, actor, updates)
}

// SnoozeCommitment reschedules an open (or reopened) reminder to a new future UTC timestamp.
func (s *DealCommitmentsService) SnoozeCommitment(commitmentID, firmID uint, newDueAt time.Time, actor ledger.ActorContext) (*models.DealCommitment, error) {
	if newDueAt.IsZero() {
		return nil, errors.New("valid due_at or snooze_minutes is required")
	}
	updates := map[string]interface{}{
		"due_at":            newDueAt.UTC(),
		"status":            models.CommitmentOpen,
		"completed_at":      nil,
		"completed_by_name": "",
	}
	return s.applyCommitmentUpdate(commitmentID, firmID, actor, updates)
}

// ListGlobalCommitmentAlerts returns all OPEN commitments across active deals for the firm sorted earliest-due first.
func (s *DealCommitmentsService) ListGlobalCommitmentAlerts(firmID uint, role string) ([]CommitmentAlertItem, error) {
	return s.ListGlobalCommitmentAlertsScoped(authz.SystemScope(firmID), role)
}

func (s *DealCommitmentsService) ListGlobalCommitmentAlertsScoped(scope authz.AccessScope, role string) ([]CommitmentAlertItem, error) {
	if role == "buyer" {
		return nil, ledger.ErrForbiddenBuyer
	}
	if scope.IsDenied() {
		return []CommitmentAlertItem{}, nil
	}

	type rawRow struct {
		ID              uint      `gorm:"column:id"`
		ProductID       uint      `gorm:"column:product_id"`
		ProductPublicID string    `gorm:"column:product_public_id"`
		DealNumber      int       `gorm:"column:deal_number"`
		ProductName     string    `gorm:"column:product_name"`
		LeadID          uint      `gorm:"column:lead_id"`
		LeadPublicID    string    `gorm:"column:lead_public_id"`
		LeadName        string    `gorm:"column:lead_name"`
		Title           string    `gorm:"column:title"`
		DueAt           time.Time `gorm:"column:due_at"`
		Status          string    `gorm:"column:status"`
		AssignedToUserID *uint     `gorm:"column:assigned_to_user_id"`
		AssignedToName   string    `gorm:"column:assigned_to_name"`
		OwnerUserID      uint      `gorm:"column:owner_user_id"`
	}

	q := s.db.Table("deal_commitments c").
		Select("c.id, c.product_id, lp.public_id AS product_public_id, lp.deal_number, lp.product_name, lp.lead_id, l.public_id AS lead_public_id, l.contact_name AS lead_name, c.title, c.due_at, c.status, c.assigned_to_user_id, c.assigned_to_name, COALESCE(lp.owner_user_id, l.user_id) AS owner_user_id").
		Joins("JOIN lead_products lp ON lp.id = c.product_id AND lp.deleted_at IS NULL").
		Joins("JOIN leads l ON l.id = lp.lead_id AND l.deleted_at IS NULL").
		Where("c.status = ? AND lp.pipeline_stage BETWEEN 1 AND 7", models.CommitmentOpen)
	q = authz.ApplyDealScope(q, scope, "l", "lp")

	var rows []rawRow
	if err := q.Order("c.due_at ASC").Limit(100).Find(&rows).Error; err != nil {
		return nil, err
	}

	ownerNameMap := make(map[uint]string, len(rows))
	ownerRoleMap := make(map[uint]string, len(rows))
	ownerManagerMap := make(map[uint]string, len(rows))
	ownerIDs := make([]uint, 0, len(rows))
	ownerSeen := make(map[uint]struct{}, len(rows))
	addUserID := func(uid uint) {
		if uid == 0 {
			return
		}
		if _, seen := ownerSeen[uid]; !seen {
			ownerSeen[uid] = struct{}{}
			ownerIDs = append(ownerIDs, uid)
		}
	}
	for _, r := range rows {
		addUserID(r.OwnerUserID)
		if r.AssignedToUserID != nil {
			addUserID(*r.AssignedToUserID)
		}
	}
	if len(ownerIDs) > 0 {
		type userMetaRow struct {
			ID          uint   `gorm:"column:id"`
			Name        string `gorm:"column:name"`
			Role        string `gorm:"column:role"`
			FirmID      *uint  `gorm:"column:firm_id"`
			CreatedByID *uint  `gorm:"column:created_by_id"`
		}
		var users []userMetaRow
		if err := s.db.Table("users").Select("id, name, role, firm_id, created_by_id").Where("id IN ? AND deleted_at IS NULL", ownerIDs).Scan(&users).Error; err == nil {
			mgrIDs := make([]uint, 0)
			mgrSeen := make(map[uint]struct{})
			for _, u := range users {
				ownerNameMap[u.ID] = u.Name
				ownerRoleMap[u.ID] = u.Role
				if strings.ToLower(strings.TrimSpace(u.Role)) == "employee" && u.CreatedByID != nil && *u.CreatedByID > 0 {
					if _, seen := mgrSeen[*u.CreatedByID]; !seen {
						mgrSeen[*u.CreatedByID] = struct{}{}
						mgrIDs = append(mgrIDs, *u.CreatedByID)
					}
				}
			}
			if len(mgrIDs) > 0 {
				var mgrs []userMetaRow
				if err := s.db.Table("users").Select("id, name, role, firm_id").Where("id IN ? AND deleted_at IS NULL", mgrIDs).Scan(&mgrs).Error; err == nil {
					mgrMap := make(map[uint]userMetaRow, len(mgrs))
					for _, m := range mgrs {
						mgrMap[m.ID] = m
					}
					for _, u := range users {
						if strings.ToLower(strings.TrimSpace(u.Role)) != "employee" || u.CreatedByID == nil || *u.CreatedByID == 0 {
							continue
						}
						mgr, ok := mgrMap[*u.CreatedByID]
						if !ok || strings.ToLower(strings.TrimSpace(mgr.Role)) != "manager" {
							continue
						}
						if u.FirmID != nil && *u.FirmID > 0 {
							if mgr.ID != *u.FirmID && (mgr.FirmID == nil || *mgr.FirmID != *u.FirmID) {
								continue
							}
						}
						ownerManagerMap[u.ID] = mgr.Name
					}
				}
			}
		}
	}

	now := time.Now().UTC()
	out := make([]CommitmentAlertItem, 0, len(rows))
	for _, r := range rows {
		tier, rem := ClassifyCommitmentUrgency(r.DueAt, now)
		assignedRole := ""
		assignedManager := ""
		if r.AssignedToUserID != nil && *r.AssignedToUserID > 0 {
			assignedRole = ownerRoleMap[*r.AssignedToUserID]
			assignedManager = ownerManagerMap[*r.AssignedToUserID]
		}
		assignedName := r.AssignedToName
		if assignedName == "" && r.AssignedToUserID != nil && *r.AssignedToUserID > 0 {
			assignedName = ownerNameMap[*r.AssignedToUserID]
		}
		out = append(out, CommitmentAlertItem{
			ID:                    r.ID,
			ProductID:             r.ProductID,
			ProductPublicID:       r.ProductPublicID,
			DealNumber:            r.DealNumber,
			ProductName:           r.ProductName,
			LeadID:                r.LeadID,
			LeadPublicID:          r.LeadPublicID,
			LeadName:              r.LeadName,
			Title:                 r.Title,
			DueAt:                 r.DueAt.UTC(),
			Status:                r.Status,
			UrgencyTier:           tier,
			RemainingSeconds:      rem,
			AssignedToUserID:      r.AssignedToUserID,
			AssignedToName:        assignedName,
			AssignedToRole:        assignedRole,
			AssignedToManagerName: assignedManager,
			OwnerUserID:           r.OwnerUserID,
			OwnerName:             ownerNameMap[r.OwnerUserID],
			OwnerRole:             ownerRoleMap[r.OwnerUserID],
			OwnerManagerName:      ownerManagerMap[r.OwnerUserID],
		})
	}
	return out, nil
}

// AppendCommitmentPendingActions prepends urgent/due-soon (overdue or <=24h) reminders into Dashboard & Action Alerts pending_actions.
func (s *DealCommitmentsService) AppendCommitmentPendingActions(firmID uint, role string, existing []map[string]interface{}) []map[string]interface{} {
	return s.AppendCommitmentPendingActionsScoped(authz.SystemScope(firmID), role, existing)
}

func (s *DealCommitmentsService) AppendCommitmentPendingActionsScoped(scope authz.AccessScope, role string, existing []map[string]interface{}) []map[string]interface{} {
	alerts, err := s.ListGlobalCommitmentAlertsScoped(scope, role)
	if err != nil || len(alerts) == 0 {
		return existing
	}

	urgent := make([]map[string]interface{}, 0, len(alerts))
	for _, a := range alerts {
		var actionType, prefix string
		switch a.UrgencyTier {
		case UrgencyOverdue:
			actionType = "commitment_overdue"
			prefix = "Overdue reminder: "
		case UrgencyCritical:
			actionType = "commitment_critical"
			prefix = fmt.Sprintf("Due in %d min: ", maxInt64(1, a.RemainingSeconds/60))
		case UrgencyDueSoon:
			actionType = "commitment_due_soon"
			hours := maxInt64(1, a.RemainingSeconds/3600)
			prefix = fmt.Sprintf("Due in ~%dh: ", hours)
		default:
			// Keep CALM (>24h) reminders out of urgent Dashboard pending_actions counters.
			continue
		}
		ownerID := a.OwnerUserID
		ownerName := a.OwnerName
		ownerRole := a.OwnerRole
		ownerManager := a.OwnerManagerName
		if a.AssignedToUserID != nil && *a.AssignedToUserID > 0 {
			ownerID = *a.AssignedToUserID
			if strings.TrimSpace(a.AssignedToName) != "" {
				ownerName = a.AssignedToName
			}
			ownerRole = a.AssignedToRole
			ownerManager = a.AssignedToManagerName
		} else if strings.TrimSpace(a.AssignedToName) != "" {
			ownerName = a.AssignedToName
			ownerRole = ""
			ownerManager = ""
		}
		urgent = append(urgent, map[string]interface{}{
			"commitment_id":      a.ID,
			"product_id":         a.ProductID,
			"product_public_id":  a.ProductPublicID,
			"deal_number":        a.DealNumber,
			"product_name":       a.ProductName,
			"lead_id":            a.LeadID,
			"lead_public_id":     a.LeadPublicID,
			"lead_name":          a.LeadName,
			"owner_user_id":      ownerID,
			"owner_name":         ownerName,
			"owner_role":         ownerRole,
			"owner_manager_name": ownerManager,
			"action_type":        actionType,
			"urgency_tier":       a.UrgencyTier,
			"due_at":             a.DueAt,
			"remaining_seconds":  a.RemainingSeconds,
			"message":            prefix + a.Title,
		})
	}
	return append(urgent, existing...)
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// CountOverdueByProduct returns O(log N) indexed count of overdue open commitments for Deal Health & Alerts.
func (s *DealCommitmentsService) CountOverdueByProduct(productID uint) int64 {
	var count int64
	_ = s.db.Model(&models.DealCommitment{}).
		Where("product_id = ? AND status = ? AND due_at < ?", productID, models.CommitmentOpen, time.Now().UTC()).
		Count(&count).Error
	return count
}
