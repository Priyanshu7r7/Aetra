package models

import (
	"time"

	"gorm.io/gorm"
)

// GeneratedDocument tracks system-generated trade documents (PI, SPA, Packing List, etc.)
// linked to a specific deal (LeadProduct).
type GeneratedDocument struct {
	ID           uint           `gorm:"primaryKey" json:"id"`
	ProductID    uint           `gorm:"not null;index" json:"product_id"`
	ShipmentID   *uint          `gorm:"index" json:"shipment_id"`   // NULL for master-level docs (Quotation, PI, SPA), set for shipment-level docs
	DocType      string         `gorm:"not null" json:"doc_type"`   // PI, SPA, PackingList, CommercialInvoice, CoO, ShippingInstructions, BillOfExchange, etc.
	DocNumber    string         `gorm:"size:255" json:"doc_number"` // Formatted sequence like PI-IN-AETR-2026-0001
	Version      int            `gorm:"column:version;default:1" json:"version"`
	Status       string         `gorm:"default:draft" json:"status"` // draft, finalized, superseded, void
	SnapshotData string         `gorm:"type:jsonb;default:'{}'" json:"snapshot_data"`
	SupersededBy *uint          `json:"superseded_by"`
	FinalizedAt  *time.Time     `json:"finalized_at"`
	SupersededAt *time.Time     `json:"superseded_at"`
	FilePath     string         `json:"file_path"`                 // Path to generated PDF if applicable
	DocData      string         `gorm:"type:text" json:"doc_data"` // JSON blob of the document content for rendering
	GeneratedAt  time.Time      `json:"generated_at"`
	SentAt             *time.Time     `json:"sent_at"`
	SentToEmail        string         `json:"sent_to_email"`
	CreatedByUserID    *uint          `gorm:"column:created_by_user_id" json:"created_by_user_id,omitempty"`
	LastEditedByUserID *uint          `gorm:"column:last_edited_by_user_id" json:"last_edited_by_user_id,omitempty"`
	ApprovalStatus     string         `gorm:"column:approval_status;type:varchar(24);not null;default:'none'" json:"approval_status"`
	LeadID             uint           `gorm:"-" json:"lead_id,omitempty"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`
}
