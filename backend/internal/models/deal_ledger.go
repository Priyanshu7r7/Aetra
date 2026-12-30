package models

import (
	"time"

	"gorm.io/gorm"
)

// Ledger event classes govern immutability and privacy boundaries.
const (
	EventClassComplianceAudit   = "COMPLIANCE_AUDIT"
	EventClassSystemDiff        = "SYSTEM_DIFF"
	EventClassMilestone         = "MILESTONE"
	EventClassTradeComms        = "TRADE_COMMS"
	EventClassRetraction        = "RETRACTION"
	EventClassGovernanceApproval = "GOVERNANCE_APPROVAL"
)

// Ledger visibility scopes.
const (
	VisibilityComplianceLocked = "COMPLIANCE_LOCKED"
	VisibilityTradeRecord      = "TRADE_RECORD"
	VisibilityTeamInternal     = "TEAM_INTERNAL"
	VisibilityAuditEligible    = "AUDIT_ELIGIBLE"
)

// Ledger entry statuses.
const (
	LedgerStatusActive    = "ACTIVE"
	LedgerStatusAmended   = "AMENDED"
	LedgerStatusRetracted = "RETRACTED"
)

// Commitment statuses.
const (
	CommitmentOpen      = "OPEN"
	CommitmentDone      = "DONE"
	CommitmentCancelled = "CANCELLED"
)

// Note categories for structured internal deal collaboration.
const (
	NoteCategoryCommercial = "COMMERCIAL"
	NoteCategoryBankingLC  = "BANKING_LC"
	NoteCategoryCompliance = "CUSTOMS_COMPLIANCE"
	NoteCategoryLogistics  = "LOGISTICS"
	NoteCategoryRisk       = "RISK"
	NoteCategoryGeneral    = "GENERAL"
)

// IsImmutableClass returns true when an event class cannot be edited or deleted once recorded.
func IsImmutableClass(eventClass string) bool {
	switch eventClass {
	case EventClassComplianceAudit, EventClassSystemDiff, EventClassMilestone, EventClassRetraction, EventClassGovernanceApproval:
		return true
	default:
		return false
	}
}

// FieldDiff captures a canonical deterministic field change for SYSTEM_DIFF events.
type FieldDiff struct {
	Field string `json:"field"`
	Label string `json:"label"`
	Old   string `json:"old"`
	New   string `json:"new"`
}

// DealNoteEntry stores an individual authored, categorized, versioned team note for a deal.
type DealNoteEntry struct {
	ID           uint           `gorm:"primaryKey" json:"id"`
	ProductID    uint           `gorm:"not null;index" json:"product_id"`
	FirmID       uint           `gorm:"not null;index" json:"firm_id"`
	AuthorUserID uint           `gorm:"not null;default:0" json:"author_user_id"`
	AuthorName   string         `gorm:"type:varchar(150);not null;default:''" json:"author_name"`
	AuthorRole   string         `gorm:"type:varchar(64);not null;default:''" json:"author_role"`
	Category     string         `gorm:"type:varchar(32);not null;default:'GENERAL'" json:"category"`
	Body         string         `gorm:"type:text;not null" json:"body"`
	IsPinned     bool           `gorm:"not null;default:false" json:"is_pinned"`
	Visibility   string         `gorm:"type:varchar(24);not null;default:'TEAM_INTERNAL'" json:"visibility"`
	Version      int            `gorm:"not null;default:1" json:"version"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`
}

// DealCommitment stores a closed-loop follow-up promise linked to a deal and optionally an activity.
type DealCommitment struct {
	ID               uint       `gorm:"primaryKey" json:"id"`
	ProductID        uint       `gorm:"not null;index" json:"product_id"`
	FirmID           uint       `gorm:"not null;index" json:"firm_id"`
	ActivityID       *uint      `json:"activity_id,omitempty"`
	Title            string     `gorm:"type:varchar(255);not null" json:"title"`
	DueAt            time.Time  `gorm:"not null;index" json:"due_at"`
	Status           string     `gorm:"type:varchar(24);not null;default:'OPEN'" json:"status"`
	AssignedToUserID uint       `gorm:"not null;default:0" json:"assigned_to_user_id"`
	AssignedToName   string     `gorm:"type:varchar(150);not null;default:''" json:"assigned_to_name"`
	CreatedByUserID  uint       `gorm:"not null;default:0" json:"created_by_user_id"`
	CreatedByName    string     `gorm:"type:varchar(150);not null;default:''" json:"created_by_name"`
	CompletedAt      *time.Time `json:"completed_at,omitempty"`
	CompletedByName  string     `gorm:"type:varchar(150);not null;default:''" json:"completed_by_name,omitempty"`
	Version          int        `gorm:"not null;default:1" json:"version"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// DealAuditPack records cryptographic metadata for each exported External or Internal Audit Pack PDF.
type DealAuditPack struct {
	ID               uint      `gorm:"primaryKey" json:"id"`
	PackUUID         string    `gorm:"type:varchar(64);not null;uniqueIndex" json:"pack_uuid"`
	ProductID        uint      `gorm:"not null;index" json:"product_id"`
	FirmID           uint      `gorm:"not null" json:"firm_id"`
	Mode             string    `gorm:"type:varchar(20);not null" json:"mode"`
	ExportedByUserID uint      `gorm:"not null;default:0" json:"exported_by_user_id"`
	ExportedByName   string    `gorm:"type:varchar(150);not null;default:''" json:"exported_by_name"`
	ChainHeadSeq     int64     `gorm:"not null;default:0" json:"chain_head_seq"`
	ChainHeadHash    string    `gorm:"type:varchar(80);not null;default:''" json:"chain_head_hash"`
	IncludedCount    int       `gorm:"not null;default:0" json:"included_count"`
	RedactedCount    int       `gorm:"not null;default:0" json:"redacted_count"`
	PDFSHA256        string    `gorm:"column:pdf_sha256;type:varchar(64);not null" json:"pdf_sha256"`
	CreatedAt        time.Time `json:"created_at"`
}

// LedgerChainReport summarizes O(N) hash-chain integrity verification for a deal.
type LedgerChainReport struct {
	Valid       bool   `json:"valid"`
	TotalEvents int    `json:"total_events"`
	LegacyCount int    `json:"legacy_count"`
	HeadSeq     int64  `json:"head_seq"`
	HeadHash    string `json:"head_hash"`
	BrokenAtSeq int64  `json:"broken_at_seq,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

// LedgerCursorPage represents an O(log N + K) keyset-paginated ledger slice + workspace state.
type LedgerCursorPage struct {
	Events      []DealActivity    `json:"events"`
	NextCursor  int64             `json:"next_cursor"`
	HasMore     bool              `json:"has_more"`
	ChainStatus LedgerChainReport `json:"chain_status"`
	Commitments []DealCommitment  `json:"commitments"`
	Notes       []DealNoteEntry   `json:"notes"`
}
