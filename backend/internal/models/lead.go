package models

import (
	"time"

	"gorm.io/gorm"
)

// Lead represents a tracked contact/company and their product interest.
type Lead struct {
	ID              uint              `gorm:"primaryKey" json:"id"`
	FirmID          uint              `gorm:"not null;default:0;index" json:"firm_id"`
	UserID          uint              `gorm:"not null" json:"user_id"`
	ContactName     string            `gorm:"not null" json:"contact_name"`
	Product         string            `gorm:"column:product;default:''" json:"product"` // Legacy field
	MobileNo        string            `gorm:"not null" json:"mobile_no"`
	BuyerAddress    string            `gorm:"size:500" json:"buyer_address"`
	Email           string            `gorm:"size:255" json:"email"`
	CurrentPlatform string            `gorm:"not null" json:"current_platform"`
	Products        []LeadProduct     `gorm:"foreignKey:LeadID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE" json:"products"`
	LeadRole        string            `gorm:"default:Exporter" json:"lead_role"`
	Status          string            `gorm:"default:potential" json:"status"`
	ScamReason      string            `json:"scam_reason"`
	Remarks         string            `json:"remarks"`
	LeadNotes       string            `json:"lead_notes"`
	PlatformHistory []PlatformHistory `gorm:"foreignKey:LeadID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE" json:"platform_history"`
	SCOs            []SCO             `gorm:"foreignKey:LeadID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE" json:"scos"`
	CreatedAt       time.Time         `json:"created_at"`
	UpdatedAt       time.Time         `json:"updated_at"`
	DeletedAt       gorm.DeletedAt    `gorm:"index" json:"-"`
}
