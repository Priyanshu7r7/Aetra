package models

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"gorm.io/gorm"
)

// Lead represents a tracked contact/company and their product interest.
type Lead struct {
	ID               uint              `gorm:"primaryKey" json:"id"`
	PublicID         string            `gorm:"uniqueIndex;type:varchar(32)" json:"public_id"`
	FirmID           uint              `gorm:"not null;default:0;index" json:"firm_id"`
	OrganizationName string            `gorm:"not null;default:''" json:"organization_name"`
	UserID           uint              `gorm:"not null" json:"user_id"`
	OwnerName        string            `gorm:"-" json:"owner_name,omitempty"`
	OwnerRole        string            `gorm:"-" json:"owner_role,omitempty"`
	OwnerManagerName string            `gorm:"-" json:"owner_manager_name,omitempty"`
	ContactName      string            `gorm:"not null" json:"contact_name"`
	Product          string            `gorm:"column:product;default:''" json:"product"` // Legacy field
	MobileNo         string            `gorm:"not null" json:"mobile_no"`
	PhoneNo          string            `gorm:"default:''" json:"phone_no"`
	BuyerAddress     string            `gorm:"size:500" json:"buyer_address"`
	BuyerCountry     string            `gorm:"default:''" json:"buyer_country"`
	Email              string            `gorm:"size:255" json:"email"`
	TaxID              string            `gorm:"default:''" json:"tax_id"`
	RegistrationNumber string            `gorm:"size:120;default:''" json:"registration_number"`
	CurrentPlatform    string            `gorm:"not null" json:"current_platform"`
	Products         []LeadProduct     `gorm:"foreignKey:LeadID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE" json:"products"`
	LastDealNumber   int               `gorm:"not null;default:0" json:"-"`
	LeadRole         string            `gorm:"default:Exporter" json:"lead_role"`
	Status           string            `gorm:"default:potential" json:"status"`
	ScamReason       string            `json:"scam_reason"`
	Remarks          string            `json:"remarks"`
	LeadNotes        string            `json:"lead_notes"`
	PlatformHistory  []PlatformHistory `gorm:"foreignKey:LeadID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE" json:"platform_history"`
	SCOs             []SCO             `gorm:"foreignKey:LeadID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE" json:"scos"`

	// Compliance & KYB Fields
	SanctionsStatus         string     `gorm:"default:'UNSCREENED'" json:"sanctions_status"`
	SanctionsScore          *float64   `json:"sanctions_score"`
	SanctionsScreenedAt     *time.Time `json:"sanctions_screened_at"`
	MonitoringElevated      bool       `gorm:"default:false" json:"monitoring_elevated"`
	MonitoringElevatedSince *time.Time `json:"monitoring_elevated_since,omitempty"`
	KybTier                 string     `gorm:"not null;type:varchar(20);default:'STANDARD'" json:"kyb_tier"`
	EmailMxStatus           string     `gorm:"not null;type:varchar(24);default:'UNCHECKED'" json:"email_mx_status"`
	KybCheckedAt            *time.Time `json:"kyb_checked_at,omitempty"`

	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	DeletedAt       gorm.DeletedAt `gorm:"index" json:"-"`
	DeletedByUserID *uint          `gorm:"column:deleted_by_user_id" json:"deleted_by_user_id,omitempty"`
	DeletedByName   string         `gorm:"column:deleted_by_name;size:150;default:''" json:"deleted_by_name,omitempty"`
	DeleteReason    string         `gorm:"column:delete_reason;size:500;default:''" json:"delete_reason,omitempty"`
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
