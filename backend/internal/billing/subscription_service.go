package billing

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"exim-backend/internal/authz"
	"exim-backend/internal/models"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SubscriptionService manages global pricing plans, tenant subscriptions,
// individual->firm_owner promotion, and immutable admin audit logs.
type SubscriptionService struct {
	db            *gorm.DB
	resolver      *Resolver
	authzResolver *authz.Resolver
}

func NewSubscriptionService(db *gorm.DB, resolver *Resolver, authzResolver *authz.Resolver) *SubscriptionService {
	return &SubscriptionService{
		db:            db,
		resolver:      resolver,
		authzResolver: authzResolver,
	}
}

func (s *SubscriptionService) DB() *gorm.DB {
	return s.db
}

func (s *SubscriptionService) Resolver() *Resolver {
	return s.resolver
}

// PlanInput holds validated fields for creating or updating a pricing plan.
type PlanInput struct {
	Code                   string          `json:"code"`
	Name                   string          `json:"name"`
	PriceMonthly           float64         `json:"price_monthly"`
	PriceYearly            float64         `json:"price_yearly"`
	Currency               string          `json:"currency"`
	MaxSeats               int             `json:"max_seats"`
	IsUnlimitedSeats       bool            `json:"is_unlimited_seats"`
	MonthlyScreeningTokens int             `json:"monthly_screening_tokens"`
	Features               map[string]bool `json:"features"`
	IsActive               *bool           `json:"is_active"`
	SortOrder              int             `json:"sort_order"`
}

func sanitizeFeaturesJSON(in map[string]bool) (datatypes.JSON, error) {
	clean := make(map[string]bool)
	for k, v := range in {
		norm := strings.ToLower(strings.TrimSpace(k))
		if _, ok := ValidFeatureKeys[norm]; !ok {
			return nil, fmt.Errorf("unknown feature flag: %q", k)
		}
		clean[norm] = v
	}
	b, err := json.Marshal(clean)
	if err != nil {
		return nil, err
	}
	return datatypes.JSON(b), nil
}

// ListPlans returns all plans ordered by sort_order.
func (s *SubscriptionService) ListPlans() ([]models.Plan, error) {
	var plans []models.Plan
	err := s.db.Order("sort_order ASC, id ASC").Find(&plans).Error
	return plans, err
}

// CreatePlan creates a new plan and records an immutable admin_audit_events row.
func (s *SubscriptionService) CreatePlan(actorID uint, in PlanInput, clientIP string) (*models.Plan, error) {
	code := strings.ToLower(strings.TrimSpace(in.Code))
	name := strings.TrimSpace(in.Name)
	if code == "" || name == "" {
		return nil, errors.New("plan code and name are required")
	}
	if in.PriceMonthly < 0 || in.PriceYearly < 0 || in.MaxSeats < 1 || in.MonthlyScreeningTokens < 0 {
		return nil, errors.New("invalid plan pricing, seat, or token bounds")
	}
	featJSON, err := sanitizeFeaturesJSON(in.Features)
	if err != nil {
		return nil, err
	}
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	if currency == "" {
		currency = "USD"
	}
	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}
	plan := &models.Plan{
		Code:                   code,
		Name:                   name,
		PriceMonthly:           in.PriceMonthly,
		PriceYearly:            in.PriceYearly,
		Currency:               currency,
		MaxSeats:               in.MaxSeats,
		IsUnlimitedSeats:       in.IsUnlimitedSeats,
		MonthlyScreeningTokens: in.MonthlyScreeningTokens,
		FeaturesJSON:           featJSON,
		IsActive:               isActive,
		SortOrder:              in.SortOrder,
	}
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(plan).Error; err != nil {
			return err
		}
		after, _ := json.Marshal(plan)
		return tx.Create(&models.AdminAuditEvent{
			ActorUserID: actorID,
			Action:      "plan_created",
			BeforeJSON:  datatypes.JSON([]byte(`{}`)),
			AfterJSON:   datatypes.JSON(after),
			ClientIP:    strings.TrimSpace(clientIP),
		}).Error
	}); err != nil {
		return nil, err
	}
	if s.resolver != nil {
		s.resolver.InvalidateAll()
	}
	return plan, nil
}

// UpdatePlan edits an existing plan's pricing, seats, tokens, or features and audits the diff.
func (s *SubscriptionService) UpdatePlan(actorID uint, planID uint, in PlanInput, clientIP string) (*models.Plan, error) {
	if in.PriceMonthly < 0 || in.PriceYearly < 0 || in.MaxSeats < 1 || in.MonthlyScreeningTokens < 0 {
		return nil, errors.New("invalid plan pricing, seat, or token bounds")
	}
	featJSON, err := sanitizeFeaturesJSON(in.Features)
	if err != nil {
		return nil, err
	}
	var updated models.Plan
	err = s.db.Transaction(func(tx *gorm.DB) error {
		var existing models.Plan
		if err := tx.First(&existing, planID).Error; err != nil {
			return err
		}
		before, _ := json.Marshal(existing)

		name := strings.TrimSpace(in.Name)
		if name == "" {
			name = existing.Name
		}
		currency := strings.ToUpper(strings.TrimSpace(in.Currency))
		if currency == "" {
			currency = existing.Currency
		}
		isActive := existing.IsActive
		if in.IsActive != nil {
			isActive = *in.IsActive
		}
		if err := tx.Model(&existing).Updates(map[string]any{
			"name":                     name,
			"price_monthly":            in.PriceMonthly,
			"price_yearly":             in.PriceYearly,
			"currency":                 currency,
			"max_seats":                in.MaxSeats,
			"is_unlimited_seats":       in.IsUnlimitedSeats,
			"monthly_screening_tokens": in.MonthlyScreeningTokens,
			"features_json":            featJSON,
			"is_active":                isActive,
			"sort_order":               in.SortOrder,
			"updated_at":               time.Now().UTC(),
		}).Error; err != nil {
			return err
		}
		if err := tx.First(&updated, planID).Error; err != nil {
			return err
		}
		after, _ := json.Marshal(updated)
		return tx.Create(&models.AdminAuditEvent{
			ActorUserID: actorID,
			Action:      "plan_updated",
			BeforeJSON:  datatypes.JSON(before),
			AfterJSON:   datatypes.JSON(after),
			ClientIP:    strings.TrimSpace(clientIP),
		}).Error
	})
	if err != nil {
		return nil, err
	}
	if s.resolver != nil {
		s.resolver.InvalidateAll()
	}
	return &updated, nil
}

// TenantSubscriptionDTO summarizes a firm/individual account with live seat & token usage for super_admin.
type TenantSubscriptionDTO struct {
	FirmID                 uint            `json:"firm_id"`
	OwnerName              string          `json:"owner_name"`
	OwnerEmail             string          `json:"owner_email"`
	OwnerRole              string          `json:"owner_role"`
	CompanyName            string          `json:"company_name"`
	PlanCode               string          `json:"plan_code"`
	PlanName               string          `json:"plan_name"`
	Status                 string          `json:"status"`
	BillingCycle           string          `json:"billing_cycle"`
	ActiveSeats            int             `json:"active_seats"`
	MaxSeats               int             `json:"max_seats"`
	IsUnlimitedSeats       bool            `json:"is_unlimited_seats"`
	OverSeatLimit          bool            `json:"over_seat_limit"`
	TokensBalance          int             `json:"tokens_balance"`
	MonthlyTokens          int             `json:"monthly_tokens"`
	EffectivePrice         float64         `json:"effective_price"`
	CustomMaxSeats         *int            `json:"custom_max_seats,omitempty"`
	CustomIsUnlimitedSeats *bool           `json:"custom_is_unlimited_seats,omitempty"`
	CustomMonthlyTokens    *int            `json:"custom_monthly_tokens,omitempty"`
	CustomPrice            *float64        `json:"custom_price,omitempty"`
	FeatureOverrides       map[string]bool `json:"feature_overrides"`
	CurrentPeriodEnd       *time.Time      `json:"current_period_end,omitempty"`
	TrialEndsAt            *time.Time      `json:"trial_ends_at,omitempty"`
	AdminNotes             string          `json:"admin_notes"`
}

// ListTenantSubscriptions returns all active firm_owner/individual tenants with resolved billing metrics.
func (s *SubscriptionService) ListTenantSubscriptions() ([]TenantSubscriptionDTO, error) {
	var owners []models.User
	if err := s.db.Where("deleted_at IS NULL AND LOWER(role) IN ('firm_owner', 'individual')").
		Order("created_at DESC, id DESC").Find(&owners).Error; err != nil {
		return nil, err
	}
	out := make([]TenantSubscriptionDTO, 0, len(owners))
	if len(owners) == 0 {
		return out, nil
	}

	firmIDs := make([]uint, 0, len(owners))
	for _, o := range owners {
		firmIDs = append(firmIDs, o.ID)
	}

	var subs []models.FirmSubscription
	_ = s.db.Preload("Plan").Where("firm_id IN ?", firmIDs).Find(&subs).Error
	subByFirm := make(map[uint]models.FirmSubscription, len(subs))
	for _, sub := range subs {
		subByFirm[sub.FirmID] = sub
	}

	var profiles []struct {
		UserID      uint   `gorm:"column:user_id"`
		CompanyName string `gorm:"column:company_name"`
		Tokens      int    `gorm:"column:screening_tokens_balance"`
	}
	_ = s.db.Table("firm_profiles").Select("user_id, company_name, screening_tokens_balance").
		Where("user_id IN ? AND deleted_at IS NULL", firmIDs).Scan(&profiles).Error
	profByFirm := make(map[uint]struct {
		CompanyName string
		Tokens      int
	}, len(profiles))
	for _, p := range profiles {
		profByFirm[p.UserID] = struct {
			CompanyName string
			Tokens      int
		}{p.CompanyName, p.Tokens}
	}

	for _, o := range owners {
		ent, _ := s.resolver.Resolve(o.ID)
		sub := subByFirm[o.ID]
		prof := profByFirm[o.ID]
		out = append(out, TenantSubscriptionDTO{
			FirmID:                 o.ID,
			OwnerName:              o.Name,
			OwnerEmail:             o.Email,
			OwnerRole:              o.Role,
			CompanyName:            prof.CompanyName,
			PlanCode:               ent.PlanCode,
			PlanName:               ent.PlanName,
			Status:                 ent.Status,
			BillingCycle:           ent.BillingCycle,
			ActiveSeats:            ent.ActiveSeats,
			MaxSeats:               ent.MaxSeats,
			IsUnlimitedSeats:       ent.IsUnlimitedSeats,
			OverSeatLimit:          ent.OverSeatLimit,
			TokensBalance:          prof.Tokens,
			MonthlyTokens:          ent.MonthlyTokens,
			EffectivePrice:         ent.EffectivePrice,
			CustomMaxSeats:         sub.CustomMaxSeats,
			CustomIsUnlimitedSeats: sub.CustomIsUnlimitedSeats,
			CustomMonthlyTokens:    sub.CustomMonthlyTokens,
			CustomPrice:            sub.CustomPrice,
			FeatureOverrides:       parseFeatureBoolMap(sub.FeatureOverridesJSON),
			CurrentPeriodEnd:       sub.CurrentPeriodEnd,
			TrialEndsAt:            sub.TrialEndsAt,
			AdminNotes:             sub.AdminNotes,
		})
	}
	return out, nil
}

// AssignSubscriptionInput specifies a super_admin assignment or override for a firm.
type AssignSubscriptionInput struct {
	PlanCode               string          `json:"plan_code"`
	Status                 string          `json:"status"`
	BillingCycle           string          `json:"billing_cycle"`
	CustomMaxSeats         *int            `json:"custom_max_seats"`
	CustomIsUnlimitedSeats *bool           `json:"custom_is_unlimited_seats"`
	ResetCustomUnlimited   bool            `json:"reset_custom_unlimited"`
	CustomMonthlyTokens    *int            `json:"custom_monthly_tokens"`
	CustomPrice            *float64        `json:"custom_price"`
	FeatureOverrides       map[string]bool `json:"feature_overrides"`
	CurrentPeriodEnd       *time.Time      `json:"current_period_end"`
	TrialEndsAt            *time.Time      `json:"trial_ends_at"`
	AdminNotes             string          `json:"admin_notes"`
	Reason                 string          `json:"reason"`
}

// assignFirmSubscriptionTx applies a subscription assignment/override inside caller-managed tx.
// Returns (promotedToOwner, error). Preserves existing feature_overrides_json when in.FeatureOverrides is nil.
func assignFirmSubscriptionTx(
	tx *gorm.DB,
	actorID uint,
	firmID uint,
	in AssignSubscriptionInput,
	clientIP string,
) (bool, error) {
	planCode := strings.ToLower(strings.TrimSpace(in.PlanCode))
	status := strings.ToLower(strings.TrimSpace(in.Status))
	if status == "" {
		status = StatusActive
	}
	cycle := strings.ToLower(strings.TrimSpace(in.BillingCycle))
	if cycle == "" {
		cycle = "monthly"
	}
	if !isValidStatus(status) {
		return false, fmt.Errorf("invalid status %q", status)
	}
	if !isValidBillingCycle(cycle) {
		return false, fmt.Errorf("invalid billing_cycle %q", cycle)
	}
	if in.CustomMaxSeats != nil && *in.CustomMaxSeats < 1 {
		return false, errors.New("custom_max_seats must be >= 1")
	}
	if in.CustomMonthlyTokens != nil && *in.CustomMonthlyTokens < 0 {
		return false, errors.New("custom_monthly_tokens must be >= 0")
	}
	if in.CustomPrice != nil && *in.CustomPrice < 0 {
		return false, errors.New("custom_price must be >= 0")
	}

	var owner models.User
	if err := tx.Where("id = ? AND deleted_at IS NULL", firmID).First(&owner).Error; err != nil {
		return false, fmt.Errorf("tenant account not found: %w", err)
	}
	if strings.ToLower(owner.Role) != "firm_owner" && strings.ToLower(owner.Role) != "individual" {
		return false, errors.New("subscriptions can only be assigned to firm_owner or individual accounts")
	}

	var plan models.Plan
	if err := tx.Where("code = ?", planCode).First(&plan).Error; err != nil {
		return false, fmt.Errorf("plan %q not found", planCode)
	}

	var existing models.FirmSubscription
	beforeJSON := datatypes.JSON([]byte(`{}`))
	hasExisting := false
	if err := tx.Where("firm_id = ?", firmID).First(&existing).Error; err == nil {
		hasExisting = true
		if b, mErr := json.Marshal(existing); mErr == nil {
			beforeJSON = datatypes.JSON(b)
		}
	}

	var overridesJSON datatypes.JSON
	if in.FeatureOverrides != nil {
		var err error
		overridesJSON, err = sanitizeFeaturesJSON(in.FeatureOverrides)
		if err != nil {
			return false, err
		}
	} else if hasExisting && len(existing.FeatureOverridesJSON) > 0 && string(existing.FeatureOverridesJSON) != "null" {
		overridesJSON = existing.FeatureOverridesJSON
	} else {
		overridesJSON = datatypes.JSON([]byte(`{}`))
	}

	customUnlimited := in.CustomIsUnlimitedSeats
	currentPeriodEnd := in.CurrentPeriodEnd
	trialEndsAt := in.TrialEndsAt
	if hasExisting {
		if in.ResetCustomUnlimited {
			customUnlimited = nil
		} else if customUnlimited == nil && existing.CustomIsUnlimitedSeats != nil {
			customUnlimited = existing.CustomIsUnlimitedSeats
		}
		if currentPeriodEnd == nil && existing.CurrentPeriodEnd != nil {
			currentPeriodEnd = existing.CurrentPeriodEnd
		}
		if trialEndsAt == nil && status == StatusTrial && existing.TrialEndsAt != nil {
			trialEndsAt = existing.TrialEndsAt
		}
	}

	sub := models.FirmSubscription{
		FirmID:                 firmID,
		PlanID:                 plan.ID,
		Status:                 status,
		BillingCycle:           cycle,
		CustomMaxSeats:         in.CustomMaxSeats,
		CustomIsUnlimitedSeats: customUnlimited,
		CustomMonthlyTokens:    in.CustomMonthlyTokens,
		CustomPrice:            in.CustomPrice,
		FeatureOverridesJSON:   overridesJSON,
		CurrentPeriodEnd:       currentPeriodEnd,
		TrialEndsAt:            trialEndsAt,
		AdminNotes:             strings.TrimSpace(in.AdminNotes),
	}
	if err := tx.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "firm_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"plan_id", "status", "billing_cycle", "custom_max_seats",
			"custom_is_unlimited_seats", "custom_monthly_tokens", "custom_price",
			"feature_overrides_json", "current_period_end", "trial_ends_at",
			"admin_notes", "updated_at",
		}),
	}).Create(&sub).Error; err != nil {
		return false, err
	}

	// Auto-promote individual -> firm_owner when upgraded to a multi-seat plan.
	promoted := false
	if strings.ToLower(owner.Role) == "individual" && (plan.IsUnlimitedSeats || plan.MaxSeats > 1 || (in.CustomMaxSeats != nil && *in.CustomMaxSeats > 1)) {
		if err := tx.Model(&models.User{}).Where("id = ?", owner.ID).Update("role", "firm_owner").Error; err != nil {
			return false, err
		}
		promoted = true
	}

	// Non-destructive downgrade: never flip team_private off or delete users!
	afterPayload, _ := json.Marshal(map[string]any{
		"plan_code":          plan.Code,
		"status":             status,
		"billing_cycle":      cycle,
		"custom_max_seats":   in.CustomMaxSeats,
		"custom_price":       in.CustomPrice,
		"feature_overrides":  parseFeatureBoolMap(overridesJSON),
		"current_period_end": in.CurrentPeriodEnd,
		"promoted_to_owner":  promoted,
	})
	target := firmID
	if err := tx.Create(&models.AdminAuditEvent{
		ActorUserID:  actorID,
		TargetFirmID: &target,
		Action:       "subscription_assigned",
		BeforeJSON:   beforeJSON,
		AfterJSON:    datatypes.JSON(afterPayload),
		Reason:       strings.TrimSpace(in.Reason),
		ClientIP:     strings.TrimSpace(clientIP),
	}).Error; err != nil {
		return false, err
	}
	return promoted, nil
}

// AssignFirmSubscription assigns/updates a firm's subscription non-destructively,
// promotes individual -> firm_owner on team/enterprise upgrade, and audits before/after JSON.
func (s *SubscriptionService) AssignFirmSubscription(
	actorID uint,
	firmID uint,
	in AssignSubscriptionInput,
	clientIP string,
) (Entitlements, error) {
	err := s.db.Transaction(func(tx *gorm.DB) error {
		_, txErr := assignFirmSubscriptionTx(tx, actorID, firmID, in, clientIP)
		return txErr
	})
	if err != nil {
		return failClosedEntitlements(firmID), err
	}

	if s.resolver != nil {
		s.resolver.InvalidateFirm(firmID)
	}
	if s.authzResolver != nil {
		s.authzResolver.InvalidateFirm(firmID)
	}
	return s.resolver.Resolve(firmID)
}

// ListAdminAuditEvents returns recent immutable super_admin audit events (newest first).
func (s *SubscriptionService) ListAdminAuditEvents(firmID *uint, limit int) ([]models.AdminAuditEvent, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := s.db.Order("created_at DESC, id DESC").Limit(limit)
	if firmID != nil && *firmID > 0 {
		q = q.Where("target_firm_id = ?", *firmID)
	}
	var rows []models.AdminAuditEvent
	err := q.Find(&rows).Error
	return rows, err
}
