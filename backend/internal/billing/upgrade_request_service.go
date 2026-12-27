package billing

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

// UpgradeRequestResult tells the caller whether the request went to super_admin
// or internally to the firm owner (employees/managers never spam super_admin).
type UpgradeRequestResult struct {
	RoutedTo string                 `json:"routed_to"` // "super_admin" or "firm_owner"
	Deduped  bool                   `json:"deduped"`
	Request  *models.UpgradeRequest `json:"request,omitempty"`
	Message  string                 `json:"message"`
}

// RequestUpgrade handles upgrade requests safely by role:
//   - firm_owner / individual -> deduplicated OPEN row in upgrade_requests for super_admin
//   - manager / employee      -> internal bell notification to their Firm Owner only
func (s *SubscriptionService) RequestUpgrade(firmID, actorID uint, actorName, actorRole, planCode, note string) (*UpgradeRequestResult, error) {
	planCode = strings.ToLower(strings.TrimSpace(planCode))
	if planCode == "" {
		planCode = "team_10"
	}
	var plan models.Plan
	if err := s.db.Where("code = ? AND is_active = ?", planCode, true).First(&plan).Error; err != nil {
		return nil, fmt.Errorf("requested plan %q not found", planCode)
	}

	role := strings.ToLower(strings.TrimSpace(actorRole))
	if role != "firm_owner" && role != "individual" {
		who := strings.TrimSpace(actorName)
		if who == "" {
			who = fmt.Sprintf("User #%d", actorID)
		}
		msg := fmt.Sprintf("%s requested upgrading your workspace to %s.", who, plan.Name)
		if strings.TrimSpace(note) != "" {
			msg += " Note: " + strings.TrimSpace(note)
		}
		if err := s.db.Create(&models.Notification{
			UserID:   firmID,
			FirmID:   firmID,
			Type:     "upgrade_requested_internal",
			Title:    "Team Upgrade Request",
			Message:  msg,
			Severity: "info",
		}).Error; err != nil {
			return nil, err
		}
		return &UpgradeRequestResult{
			RoutedTo: "firm_owner",
			Message:  "Request sent to your Firm Owner.",
		}, nil
	}

	var existing models.UpgradeRequest
	if err := s.db.Where("firm_id = ? AND requested_plan_code = ? AND status = 'OPEN'", firmID, planCode).
		First(&existing).Error; err == nil {
		return &UpgradeRequestResult{
			RoutedTo: "super_admin",
			Deduped:  true,
			Request:  &existing,
			Message:  fmt.Sprintf("An upgrade request for %s is already open.", plan.Name),
		}, nil
	}

	actor := actorID
	req := &models.UpgradeRequest{
		FirmID:            firmID,
		RequestedByUserID: &actor,
		RequestedPlanCode: planCode,
		Note:              strings.TrimSpace(note),
		Status:            "OPEN",
	}
	if err := s.db.Create(req).Error; err != nil {
		// Handle concurrent double-click race cleanly via partial unique index.
		if strings.Contains(err.Error(), "uq_upgrade_req_open") || strings.Contains(err.Error(), "UNIQUE") || strings.Contains(err.Error(), "23505") {
			if fErr := s.db.Where("firm_id = ? AND requested_plan_code = ? AND status = 'OPEN'", firmID, planCode).First(&existing).Error; fErr == nil {
				return &UpgradeRequestResult{
					RoutedTo: "super_admin",
					Deduped:  true,
					Request:  &existing,
					Message:  fmt.Sprintf("An upgrade request for %s is already open.", plan.Name),
				}, nil
			}
		}
		return nil, err
	}
	return &UpgradeRequestResult{
		RoutedTo: "super_admin",
		Request:  req,
		Message:  fmt.Sprintf("Upgrade request for %s sent to Revoxim billing.", plan.Name),
	}, nil
}

// UpgradeRequestDTO enriches upgrade_requests with firm/owner details for super_admin.
type UpgradeRequestDTO struct {
	ID                uint       `json:"id"`
	FirmID            uint       `json:"firm_id"`
	OwnerName         string     `json:"owner_name"`
	OwnerEmail        string     `json:"owner_email"`
	CompanyName       string     `json:"company_name"`
	CurrentPlanCode   string     `json:"current_plan_code"`
	RequestedPlanCode string     `json:"requested_plan_code"`
	Note              string     `json:"note"`
	Status            string     `json:"status"`
	ResolvedAt        *time.Time `json:"resolved_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
}

// ListUpgradeRequests returns upgrade requests filtered optionally by status ("OPEN", "APPROVED", "DISMISSED").
func (s *SubscriptionService) ListUpgradeRequests(status string) ([]UpgradeRequestDTO, error) {
	q := s.db.Order("CASE WHEN status = 'OPEN' THEN 0 ELSE 1 END, created_at DESC")
	if st := strings.ToUpper(strings.TrimSpace(status)); st != "" && st != "ALL" {
		q = q.Where("status = ?", st)
	}
	var rows []models.UpgradeRequest
	if err := q.Limit(200).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]UpgradeRequestDTO, 0, len(rows))
	for _, r := range rows {
		var owner models.User
		_ = s.db.Select("id, name, email").First(&owner, r.FirmID).Error
		var prof struct {
			CompanyName string `gorm:"column:company_name"`
		}
		_ = s.db.Table("firm_profiles").Select("company_name").Where("user_id = ?", r.FirmID).Limit(1).Take(&prof).Error
		ent, _ := s.resolver.Resolve(r.FirmID)
		out = append(out, UpgradeRequestDTO{
			ID:                r.ID,
			FirmID:            r.FirmID,
			OwnerName:         owner.Name,
			OwnerEmail:        owner.Email,
			CompanyName:       prof.CompanyName,
			CurrentPlanCode:   ent.PlanCode,
			RequestedPlanCode: r.RequestedPlanCode,
			Note:              r.Note,
			Status:            r.Status,
			ResolvedAt:        r.ResolvedAt,
			CreatedAt:         r.CreatedAt,
		})
	}
	return out, nil
}

// ResolveUpgradeRequest atomically locks the OPEN request, assigns the requested plan (on APPROVED),
// updates request status, logs admin_audit_events, and notifies the Firm Owner inside ONE transaction.
func (s *SubscriptionService) ResolveUpgradeRequest(actorID, reqID uint, action, note, clientIP string) (*models.UpgradeRequest, error) {
	action = strings.ToUpper(strings.TrimSpace(action))
	if action != "APPROVED" && action != "DISMISSED" {
		return nil, errors.New("action must be APPROVED or DISMISSED")
	}

	var req models.UpgradeRequest
	now := time.Now().UTC()
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		q := tx.Where("id = ?", reqID)
		if tx.Dialector.Name() == "postgres" {
			q = q.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		if err := q.First(&req).Error; err != nil {
			return errors.New("upgrade request not found")
		}
		if req.Status != "OPEN" {
			return fmt.Errorf("upgrade request is already %s", req.Status)
		}

		res := tx.Model(&models.UpgradeRequest{}).
			Where("id = ? AND status = 'OPEN'", req.ID).
			Updates(map[string]any{
				"status":              action,
				"resolved_by_user_id": actorID,
				"resolved_at":         &now,
				"updated_at":          now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errors.New("upgrade request was already resolved")
		}

		if action == "APPROVED" {
			periodEnd := now.AddDate(0, 1, 0)
			reason := strings.TrimSpace(note)
			if reason == "" {
				reason = fmt.Sprintf("Approved upgrade request #%d", req.ID)
			}
			// FeatureOverrides left nil intentionally so existing per-firm overrides are preserved.
			if _, err := assignFirmSubscriptionTx(tx, actorID, req.FirmID, AssignSubscriptionInput{
				PlanCode:         req.RequestedPlanCode,
				Status:           StatusActive,
				BillingCycle:     "monthly",
				CurrentPeriodEnd: &periodEnd,
				Reason:           reason,
			}, clientIP); err != nil {
				return err
			}
		}

		after, _ := json.Marshal(map[string]any{"request_id": req.ID, "status": action, "plan": req.RequestedPlanCode})
		target := req.FirmID
		if err := tx.Create(&models.AdminAuditEvent{
			ActorUserID:  actorID,
			TargetFirmID: &target,
			Action:       "upgrade_request_" + strings.ToLower(action),
			BeforeJSON:   datatypes.JSON([]byte(`{"status":"OPEN"}`)),
			AfterJSON:    datatypes.JSON(after),
			Reason:       strings.TrimSpace(note),
			ClientIP:     strings.TrimSpace(clientIP),
		}).Error; err != nil {
			return err
		}
		msg := fmt.Sprintf("Your upgrade request to %s was approved and is now active.", req.RequestedPlanCode)
		if action == "DISMISSED" {
			msg = fmt.Sprintf("Your upgrade request to %s was closed by billing.", req.RequestedPlanCode)
		}
		return tx.Create(&models.Notification{
			UserID:   req.FirmID,
			FirmID:   req.FirmID,
			Type:     "upgrade_request_resolved",
			Title:    "Subscription Update",
			Message:  msg,
			Severity: "info",
		}).Error
	}); err != nil {
		return nil, err
	}

	if action == "APPROVED" {
		if s.resolver != nil {
			s.resolver.InvalidateFirm(req.FirmID)
		}
		if s.authzResolver != nil {
			s.authzResolver.InvalidateFirm(req.FirmID)
		}
	}
	_ = s.db.First(&req, req.ID).Error
	return &req, nil
}
