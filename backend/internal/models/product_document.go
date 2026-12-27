package models

import (
	"time"

	"gorm.io/datatypes"
)

// ProductDocument represents an official trade document for a product at a specific pipeline stage.
type ProductDocument struct {
	ID            uint                   `gorm:"primaryKey" json:"id"`
	ProductID     uint                   `gorm:"not null" json:"product_id"`
	ShipmentID    *uint                  `gorm:"index" json:"shipment_id"`
	Stage         int                    `gorm:"not null" json:"stage"`
	DocSlot       string                 `json:"doc_slot"`
	FileName      string                 `gorm:"not null" json:"file_name"`
	FilePath      string                 `gorm:"not null" json:"file_path"`
	Notes         string                 `json:"notes"`
	IsVerified       bool           `gorm:"default:false" json:"is_verified"`
	VerifiedAt       *time.Time     `json:"verified_at"`
	UploadedByUserID *uint          `gorm:"column:uploaded_by_user_id" json:"uploaded_by_user_id,omitempty"`
	VerifiedByUserID *uint          `gorm:"column:verified_by_user_id" json:"verified_by_user_id,omitempty"`
	FileSHA256       string         `gorm:"column:file_sha256;type:char(64);not null;default:''" json:"file_sha256,omitempty"`
	ExpiresAt        *time.Time     `json:"expires_at"`
	CreatedAt     time.Time              `json:"created_at"`
	UpdatedAt     time.Time              `json:"updated_at"`
	ExtractedData datatypes.JSON         `json:"extracted_data,omitempty" gorm:"type:jsonb"`
}
