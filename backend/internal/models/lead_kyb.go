package models

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"gorm.io/gorm"
)

// LeadKybDocument stores Contact-level KYB verification proofs (Trade License, Tax ID, UBO Declaration, Bank Reference).
type LeadKybDocument struct {
	ID               uint           `gorm:"primaryKey" json:"id"`
	PublicID         string         `gorm:"uniqueIndex;type:varchar(32)" json:"public_id"`
	LeadID           uint           `gorm:"not null;index" json:"lead_id"`
	FirmID           uint           `gorm:"not null;default:0;index" json:"firm_id"`
	DocType          string         `gorm:"not null;type:varchar(40);index" json:"doc_type"` // trade_license | tax_registration | ubo_declaration | bank_reference
	FileName         string         `gorm:"not null;size:255" json:"file_name"`
	FilePath         string         `gorm:"not null;size:500" json:"file_path"`
	IsVerified       bool           `gorm:"not null;default:false" json:"is_verified"`
	VerifiedByUserID *uint          `json:"verified_by_user_id,omitempty"`
	VerifiedByName   string         `gorm:"size:150;default:''" json:"verified_by_name,omitempty"`
	VerifiedAt       *time.Time     `json:"verified_at,omitempty"`
	ExpiresAt        *time.Time     `json:"expires_at,omitempty"`
	Notes            string         `gorm:"type:text;default:''" json:"notes,omitempty"`
	CreatedAt        time.Time      `json:"created_at"`
	UpdatedAt        time.Time      `json:"updated_at"`
	DeletedAt        gorm.DeletedAt `gorm:"index" json:"-"`
}

// BeforeCreate generates a kyb_ prefixed PublicID.
func (d *LeadKybDocument) BeforeCreate(tx *gorm.DB) error {
	if d.PublicID == "" {
		b := make([]byte, 12)
		if _, err := rand.Read(b); err != nil {
			return err
		}
		d.PublicID = "kyb_" + hex.EncodeToString(b)
	}
	return nil
}
