package models

import (
	"time"

	"gorm.io/gorm"
)

// Buyer-wide playbook note categories shared across all future deals for a contact.
const (
	LeadNoteCategoryPaymentRisk = "PAYMENT_RISK"
	LeadNoteCategoryPreference  = "PREFERENCE"
	LeadNoteCategoryInspection  = "INSPECTION"
	LeadNoteCategoryGeneral     = "GENERAL"
)

// LeadNoteEntry stores an individual author-stamped, categorized, pinnable team note for a buyer contact.
type LeadNoteEntry struct {
	ID           uint           `gorm:"primaryKey" json:"id"`
	LeadID       uint           `gorm:"not null;index" json:"lead_id"`
	FirmID       uint           `gorm:"not null;index" json:"firm_id"`
	AuthorUserID uint           `gorm:"not null;default:0" json:"author_user_id"`
	AuthorName   string         `gorm:"type:varchar(150);not null;default:''" json:"author_name"`
	AuthorRole   string         `gorm:"type:varchar(64);not null;default:''" json:"author_role"`
	Category     string         `gorm:"type:varchar(32);not null;default:'GENERAL'" json:"category"`
	Body         string         `gorm:"type:text;not null" json:"body"`
	IsPinned     bool           `gorm:"not null;default:false" json:"is_pinned"`
	Version      int            `gorm:"not null;default:1" json:"version"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`
}
