package models

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"gorm.io/gorm"
)

// Lead represents a tracked contact/company and their product interest.
type Lead struct {
	ID              uint              `gorm:"primaryKey" json:"id"`
	PublicID        string            `gorm:"uniqueIndex;type:varchar(32)" json:"public_id"`
	FirmID          uint              `gorm:"not null;default:0;index" json:"firm_id"`
	OrganizationName string           `gorm:"not null;default:''" json:"organization_name"`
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
	
	// Compliance Fields
	SanctionsStatus    string         `gorm:"default:'UNSCREENED'" json:"sanctions_status"`
	SanctionsScore     *float64       `json:"sanctions_score"`
	SanctionsScreenedAt *time.Time    `json:"sanctions_screened_at"`
	MonitoringElevated bool           `gorm:"default:false" json:"monitoring_elevated"`
	MonitoringElevatedSince *time.Time `json:"monitoring_elevated_since,omitempty"`
	
	CreatedAt       time.Time         `json:"created_at"`
	UpdatedAt       time.Time         `json:"updated_at"`
	DeletedAt       gorm.DeletedAt    `gorm:"index" json:"-"`
}

// BeforeCreate is a GORM hook that runs before a record is created.
func (l *Lead) BeforeCreate(tx *gorm.DB) error {
	if l.PublicID == "" {
		bytes := make([]byte, 12) // 24 hex characters
		if _, err := rand.Read(bytes); err != nil {
			return err
		}
		l.PublicID = "lead_" + hex.EncodeToString(bytes)
	}
	return nil
}
