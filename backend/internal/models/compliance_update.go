package models

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ComplianceUpdate represents a pending, approved, or rejected rule change.
type ComplianceUpdate struct {
	ID                 uint           `gorm:"primaryKey" json:"id"`
	HSCodePrefix       string         `gorm:"index" json:"hs_code_prefix"`
	DestinationCountry string         `gorm:"index" json:"destination_country"`
	Source             string         `json:"source"` // e.g., WITS, ePing, OFAC, Manual
	CurrentRuleJSON    datatypes.JSON `gorm:"type:jsonb" json:"current_rule_json"`
	ProposedRuleJSON   datatypes.JSON `gorm:"type:jsonb" json:"proposed_rule_json"`
	ContentHash        string         `gorm:"uniqueIndex:idx_hash_update" json:"content_hash"`
	Status             string         `gorm:"default:'PENDING'" json:"status"` // PENDING, APPROVED, REJECTED
	ReviewedByID       *uint          `json:"reviewed_by_id"`
	ReviewedAt         *time.Time     `json:"reviewed_at"`

	ReviewedBy *User `gorm:"foreignKey:ReviewedByID" json:"reviewed_by,omitempty"`

	gorm.Model `json:"-"`
}
