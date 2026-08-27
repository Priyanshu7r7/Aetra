package models

import (
	"time"

	"gorm.io/gorm"
)

// Notification represents a system-generated alert for a specific user.
type Notification struct {
	ID            uint           `gorm:"primaryKey" json:"id"`
	UserID        uint           `gorm:"not null;index" json:"user_id"`
	FirmID        uint           `gorm:"not null;index" json:"firm_id"`
	Type          string         `gorm:"not null" json:"type"` // e.g., deal_idle, phase_stuck, doc_expiry
	Title         string         `gorm:"not null" json:"title"`
	Message       string         `gorm:"not null" json:"message"`
	LeadID        *uint          `json:"lead_id,omitempty"`
	DealProductID *uint          `json:"deal_product_id,omitempty"`
	Severity      string         `gorm:"not null;default:'info'" json:"severity"` // info, warning, critical
	IsRead        bool           `gorm:"default:false" json:"is_read"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	DeletedAt     gorm.DeletedAt `gorm:"index" json:"-"`
}
