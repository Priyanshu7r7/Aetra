package models

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"gorm.io/gorm"
)

// SanctionsOverride stores the manager's decision when bypassing a POSSIBLE or MATCH status.
type SanctionsOverride struct {
	ID                 uint      `gorm:"primaryKey" json:"id"`
	PublicID           string    `gorm:"uniqueIndex;type:varchar(32)" json:"public_id"`
	ScreeningLogID     uint      `gorm:"uniqueIndex;not null" json:"screening_log_id"`
	DealID             *uint     `gorm:"index" json:"deal_id,omitempty"`
	LeadID             *uint     `gorm:"index" json:"lead_id,omitempty"`
	Decision           string    `gorm:"not null;type:varchar(20)" json:"decision"` // FALSE_POSITIVE, CONFIRMED_MATCH
	Reason             string    `gorm:"not null;type:text" json:"reason"`
	ReferenceDocument  string    `gorm:"type:text" json:"reference_document,omitempty"`
	OverrideBy         uint      `gorm:"not null" json:"override_by"`
	User               User      `gorm:"foreignKey:OverrideBy" json:"user,omitempty"`
	OverrideAt         time.Time `gorm:"not null;default:CURRENT_TIMESTAMP" json:"override_at"`

	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

// BeforeCreate generates the ovr_ prefixed PublicID
func (s *SanctionsOverride) BeforeCreate(tx *gorm.DB) error {
	if s.PublicID == "" {
		bytes := make([]byte, 12)
		if _, err := rand.Read(bytes); err != nil {
			return err
		}
		s.PublicID = "ovr_" + hex.EncodeToString(bytes)
	}
	return nil
}
