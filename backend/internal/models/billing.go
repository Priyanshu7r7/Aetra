package models

import (
	"time"

	"gorm.io/datatypes"
)

// Plan defines a global pricing & feature tier managed by super_admin.
type Plan struct {
	ID                     uint           `gorm:"primaryKey" json:"id"`
	Code                   string         `gorm:"type:varchar(32);uniqueIndex;not null" json:"code"`
	Name                   string         `gorm:"type:varchar(100);not null" json:"name"`
	PriceMonthly           float64        `gorm:"type:numeric(12,2);not null;default:0" json:"price_monthly"`
	PriceYearly            float64        `gorm:"type:numeric(12,2);not null;default:0" json:"price_yearly"`
	Currency               string         `gorm:"type:varchar(10);not null;default:'USD'" json:"currency"`
	MaxSeats               int            `gorm:"not null;default:1" json:"max_seats"`
	IsUnlimitedSeats       bool           `gorm:"not null;default:false" json:"is_unlimited_seats"`
	MonthlyScreeningTokens int            `gorm:"not null;default:0" json:"monthly_screening_tokens"`
	FeaturesJSON           datatypes.JSON `gorm:"column:features_json;type:jsonb;not null;default:'{}'" json:"features_json"`
	IsActive               bool           `gorm:"not null;default:true" json:"is_active"`
	SortOrder              int            `gorm:"not null;default:0" json:"sort_order"`
	CreatedAt              time.Time      `json:"created_at"`
	UpdatedAt              time.Time      `json:"updated_at"`
}

// FirmSubscription binds a tenant firm (firm_owner or individual user.ID) to a Plan with optional overrides.
type FirmSubscription struct {
	ID                     uint           `gorm:"primaryKey" json:"id"`
	FirmID                 uint           `gorm:"uniqueIndex;not null" json:"firm_id"`
	PlanID                 uint           `gorm:"not null" json:"plan_id"`
	Plan                   *Plan          `gorm:"foreignKey:PlanID" json:"plan,omitempty"`
	Status                 string         `gorm:"type:varchar(24);not null;default:'active'" json:"status"`
	BillingCycle           string         `gorm:"type:varchar(20);not null;default:'monthly'" json:"billing_cycle"`
	CustomMaxSeats         *int           `json:"custom_max_seats,omitempty"`
	CustomIsUnlimitedSeats *bool          `json:"custom_is_unlimited_seats,omitempty"`
	CustomMonthlyTokens    *int           `json:"custom_monthly_tokens,omitempty"`
	CustomPrice            *float64       `gorm:"type:numeric(12,2)" json:"custom_price,omitempty"`
	FeatureOverridesJSON   datatypes.JSON `gorm:"column:feature_overrides_json;type:jsonb;not null;default:'{}'" json:"feature_overrides_json"`
	CurrentPeriodEnd       *time.Time     `json:"current_period_end,omitempty"`
	TrialEndsAt            *time.Time     `json:"trial_ends_at,omitempty"`
	AdminNotes             string         `gorm:"not null;default:''" json:"admin_notes"`
	CreatedAt              time.Time      `json:"created_at"`
	UpdatedAt              time.Time      `json:"updated_at"`
}

// TokenTransaction is an append-only ledger entry for screening token credits and adjustments.
type TokenTransaction struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	FirmID       uint      `gorm:"not null;index" json:"firm_id"`
	Delta        int       `gorm:"not null" json:"delta"`
	BalanceAfter int       `gorm:"not null" json:"balance_after"`
	Reason       string    `gorm:"type:varchar(64);not null" json:"reason"`
	PeriodKey    string    `gorm:"type:varchar(32);not null;default:''" json:"period_key"`
	ActorUserID  *uint     `json:"actor_user_id,omitempty"`
	Note         string    `gorm:"not null;default:''" json:"note"`
	CreatedAt    time.Time `json:"created_at"`
}

// AdminAuditEvent records every privileged super_admin billing/entitlement mutation immutably.
type AdminAuditEvent struct {
	ID           uint           `gorm:"primaryKey" json:"id"`
	ActorUserID  uint           `gorm:"not null" json:"actor_user_id"`
	TargetFirmID *uint          `gorm:"index" json:"target_firm_id,omitempty"`
	Action       string         `gorm:"type:varchar(64);not null" json:"action"`
	BeforeJSON   datatypes.JSON `gorm:"column:before_json;type:jsonb;not null;default:'{}'" json:"before_json"`
	AfterJSON    datatypes.JSON `gorm:"column:after_json;type:jsonb;not null;default:'{}'" json:"after_json"`
	Reason       string         `gorm:"not null;default:''" json:"reason"`
	ClientIP     string         `gorm:"type:varchar(64);not null;default:''" json:"client_ip"`
	CreatedAt    time.Time      `json:"created_at"`
}

// UpgradeRequest tracks deduplicated Firm Owner -> super_admin plan upgrade leads.
type UpgradeRequest struct {
	ID                uint       `gorm:"primaryKey" json:"id"`
	FirmID            uint       `gorm:"not null;index" json:"firm_id"`
	RequestedByUserID *uint      `json:"requested_by_user_id,omitempty"`
	RequestedPlanCode string     `gorm:"type:varchar(32);not null" json:"requested_plan_code"`
	Note              string     `gorm:"not null;default:''" json:"note"`
	Status            string     `gorm:"type:varchar(20);not null;default:'OPEN'" json:"status"`
	ResolvedByUserID  *uint      `json:"resolved_by_user_id,omitempty"`
	ResolvedAt        *time.Time `json:"resolved_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}
