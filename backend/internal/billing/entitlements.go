package billing

import (
	"encoding/json"
	"sort"
	"strings"
	"time"
)

// Canonical subscription status values.
const (
	StatusTrial     = "trial"
	StatusActive    = "active"
	StatusPastDue   = "past_due"
	StatusSuspended = "suspended"
	StatusExpired   = "expired"
)

// Canonical feature keys evaluated in O(1) via map[string]struct{}.
const (
	FeatureTeamPrivate         = "team_private"
	FeatureCostPrivacy         = "cost_privacy"
	FeatureMakerChecker        = "maker_checker"
	FeatureFunctionalDesks     = "functional_desks"
	FeatureOOODelegation       = "ooo_delegation"
	FeatureSLAEscalation       = "sla_escalation"
	FeatureBankChangeApproval  = "bank_change_approval"
	FeatureOFAC50Traversal     = "ofac50_traversal"
	FeatureAdvancedPermissions = "advanced_permissions"
	FeatureMandatoryFourEyes   = "mandatory_four_eyes"
)

// ValidFeatureKeys whitelists feature flags accepted by super_admin plan & override APIs.
var ValidFeatureKeys = map[string]struct{}{
	FeatureTeamPrivate:         {},
	FeatureCostPrivacy:         {},
	FeatureMakerChecker:        {},
	FeatureFunctionalDesks:     {},
	FeatureOOODelegation:       {},
	FeatureSLAEscalation:       {},
	FeatureBankChangeApproval:  {},
	FeatureOFAC50Traversal:     {},
	FeatureAdvancedPermissions: {},
	FeatureMandatoryFourEyes:   {},
}

// Entitlements is an immutable per-firm view of effective plan limits and features.
type Entitlements struct {
	FirmID           uint
	PlanID           uint
	PlanCode         string
	PlanName         string
	Status           string
	BillingCycle     string
	MaxSeats         int
	IsUnlimitedSeats bool
	ActiveSeats      int
	OverSeatLimit    bool
	MonthlyTokens    int
	TokensBalance    int
	EffectivePrice   float64
	Currency         string
	CurrentPeriodEnd *time.Time
	TrialEndsAt      *time.Time
	features         map[string]struct{}
}

// HasFeature checks a feature flag in O(1). Fails closed on unknown keys or nil/empty map.
func (e Entitlements) HasFeature(key string) bool {
	if len(e.features) == 0 {
		return false
	}
	_, ok := e.features[strings.ToLower(strings.TrimSpace(key))]
	return ok
}

// CanWrite returns true only when the firm subscription permits mutating API requests.
// Suspended, expired, or missing subscriptions fall back to read-only grace mode.
func (e Entitlements) CanWrite() bool {
	switch strings.ToLower(strings.TrimSpace(e.Status)) {
	case StatusTrial, StatusActive, StatusPastDue:
		if e.Status == StatusTrial && e.TrialEndsAt != nil && time.Now().UTC().After(*e.TrialEndsAt) {
			return false
		}
		return true
	default:
		return false
	}
}

// CanAddSeat returns true when the firm is writable and has remaining seat capacity.
func (e Entitlements) CanAddSeat(activeSeats int) bool {
	if !e.CanWrite() {
		return false
	}
	if e.IsUnlimitedSeats {
		return true
	}
	return activeSeats < e.MaxSeats
}

// FeatureList returns a sorted slice of enabled feature keys for JSON serialization.
func (e Entitlements) FeatureList() []string {
	if len(e.features) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(e.features))
	for k := range e.features {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// DTO returns a safe JSON payload representing the firm's entitlements and live usage meter.
func (e Entitlements) DTO(canManageBilling bool) map[string]any {
	return map[string]any{
		"firm_id":            e.FirmID,
		"plan_id":            e.PlanID,
		"plan_code":          e.PlanCode,
		"plan_name":          e.PlanName,
		"status":             e.Status,
		"billing_cycle":      e.BillingCycle,
		"max_seats":          e.MaxSeats,
		"is_unlimited_seats": e.IsUnlimitedSeats,
		"active_seats":       e.ActiveSeats,
		"over_seat_limit":    e.OverSeatLimit,
		"monthly_tokens":     e.MonthlyTokens,
		"tokens_balance":     e.TokensBalance,
		"effective_price":    e.EffectivePrice,
		"currency":           e.Currency,
		"current_period_end": e.CurrentPeriodEnd,
		"trial_ends_at":      e.TrialEndsAt,
		"features":           e.FeatureList(),
		"can_write":          e.CanWrite(),
		"can_manage_billing": canManageBilling,
	}
}

func isValidStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case StatusTrial, StatusActive, StatusPastDue, StatusSuspended, StatusExpired:
		return true
	default:
		return false
	}
}

func isValidBillingCycle(cycle string) bool {
	switch strings.ToLower(strings.TrimSpace(cycle)) {
	case "monthly", "yearly", "custom":
		return true
	default:
		return false
	}
}

func parseFeatureBoolMap(raw []byte) map[string]bool {
	out := make(map[string]bool)
	if len(raw) == 0 || string(raw) == "null" {
		return out
	}
	var m map[string]bool
	if err := json.Unmarshal(raw, &m); err == nil {
		for k, v := range m {
			norm := strings.ToLower(strings.TrimSpace(k))
			if _, ok := ValidFeatureKeys[norm]; ok {
				out[norm] = v
			}
		}
	}
	return out
}

func mergeFeatures(planRaw, overrideRaw []byte) map[string]struct{} {
	merged := make(map[string]struct{})
	for k, enabled := range parseFeatureBoolMap(planRaw) {
		if enabled {
			merged[k] = struct{}{}
		}
	}
	for k, enabled := range parseFeatureBoolMap(overrideRaw) {
		if enabled {
			merged[k] = struct{}{}
		} else {
			delete(merged, k)
		}
	}
	return merged
}

func failClosedEntitlements(firmID uint) Entitlements {
	return Entitlements{
		FirmID:   firmID,
		PlanCode: "none",
		PlanName: "No Active Plan",
		Status:   StatusExpired,
		MaxSeats: 1,
		Currency: "USD",
		features: map[string]struct{}{},
	}
}
