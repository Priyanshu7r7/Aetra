package models

import (
	"time"

	"gorm.io/datatypes"
)

const (
	ApprovalEntityGeneratedDoc      = "generated_doc"
	ApprovalEntityProductDoc        = "product_doc"
	ApprovalEntitySanctionsOverride = "sanctions_override"
	ApprovalEntityBankChange        = "bank_change"

	ApprovalStatusPending     = "PENDING"
	ApprovalStatusApproved    = "APPROVED"
	ApprovalStatusReturned    = "RETURNED"
	ApprovalStatusRejected    = "REJECTED"
	ApprovalStatusVoidedStale = "VOIDED_STALE"
	ApprovalStatusCancelled   = "CANCELLED"
)

// ApprovalRequest tracks a Maker-Checker four-eyes request with immutable payload hashing.
type ApprovalRequest struct {
	ID                  uint           `gorm:"primaryKey" json:"id"`
	FirmID              uint           `gorm:"not null;index" json:"firm_id"`
	EntityType          string         `gorm:"type:varchar(40);not null" json:"entity_type"`
	EntityID            uint           `gorm:"not null" json:"entity_id"`
	Action              string         `gorm:"type:varchar(40);not null" json:"action"`
	LeadID              *uint          `json:"lead_id,omitempty"`
	ProductID           *uint          `json:"product_id,omitempty"`
	MakerUserID         uint           `gorm:"not null" json:"maker_user_id"`
	AssignedCheckerID   *uint          `json:"assigned_checker_id,omitempty"`
	DelegatedFromUserID *uint          `json:"delegated_from_user_id,omitempty"`
	TouchedByJSON       datatypes.JSON `gorm:"column:touched_by_json;type:jsonb;not null;default:'[]'" json:"touched_by_json"`
	Status              string         `gorm:"type:varchar(24);not null;default:'PENDING'" json:"status"`
	ProposedJSON        datatypes.JSON `gorm:"column:proposed_json;type:jsonb;not null;default:'{}'" json:"proposed_json"`
	DiffJSON            datatypes.JSON `gorm:"column:diff_json;type:jsonb;not null;default:'[]'" json:"diff_json"`
	PayloadSHA256       string         `gorm:"column:payload_sha256;type:char(64);not null;default:''" json:"payload_sha256"`
	Summary             string         `gorm:"type:text;not null;default:''" json:"summary"`
	Reason              string         `gorm:"type:text;not null;default:''" json:"reason"`
	DecisionReason      string         `gorm:"type:text;not null;default:''" json:"decision_reason"`
	CutOffAt            *time.Time     `json:"cut_off_at,omitempty"`
	SLADueAt            *time.Time     `json:"sla_due_at,omitempty"`
	EscalationLevel     int            `gorm:"not null;default:0" json:"escalation_level"`
	NextEscalationAt    *time.Time     `json:"next_escalation_at,omitempty"`
	IdempotencyKey      *string        `gorm:"type:varchar(128)" json:"idempotency_key,omitempty"`
	Version             int            `gorm:"not null;default:1" json:"version"`
	ResolvedByUserID    *uint          `json:"resolved_by_user_id,omitempty"`
	ResolvedAt          *time.Time     `json:"resolved_at,omitempty"`
	CreatedAt           time.Time      `json:"created_at"`
	UpdatedAt           time.Time      `json:"updated_at"`

	// Non-persisted display fields enriched in batched handler queries.
	MakerName   string `gorm:"-" json:"maker_name,omitempty"`
	CheckerName string `gorm:"-" json:"checker_name,omitempty"`
}

func (ApprovalRequest) TableName() string {
	return "approval_requests"
}

// ApprovalEvent is an append-only immutable audit row for every approval state transition.
type ApprovalEvent struct {
	ID                  uint      `gorm:"primaryKey" json:"id"`
	RequestID           uint      `gorm:"not null;index" json:"request_id"`
	FirmID              uint      `gorm:"not null" json:"firm_id"`
	EventType           string    `gorm:"type:varchar(40);not null" json:"event_type"`
	ActorUserID         *uint     `json:"actor_user_id,omitempty"`
	ActorRole           string    `gorm:"type:varchar(32);not null;default:''" json:"actor_role"`
	DelegatedFromUserID *uint     `json:"delegated_from_user_id,omitempty"`
	Reason              string    `gorm:"type:text;not null;default:''" json:"reason"`
	ClientIP            string    `gorm:"type:varchar(64);not null;default:''" json:"client_ip"`
	UserAgent           string    `gorm:"type:text;not null;default:''" json:"user_agent"`
	CreatedAt           time.Time `json:"created_at"`
}

func (ApprovalEvent) TableName() string {
	return "approval_events"
}
