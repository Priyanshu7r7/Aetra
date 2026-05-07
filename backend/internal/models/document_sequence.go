package models

import (
	"time"

	"gorm.io/gorm"
)

// DocumentSequence tracks the sequence numbers of documents generated per firm and document type
// This enables deterministic, formatted alphanumeric document generation like PI-IN-AETR-2026-0001
type DocumentSequence struct {
	ID                 uint           `gorm:"primaryKey" json:"id"`
	FirmID             uint           `gorm:"not null;index:idx_firm_doctype,unique" json:"firm_id"`
	DocType            string         `gorm:"not null;index:idx_firm_doctype,unique" json:"doc_type"`
	LastSequenceNumber int            `gorm:"default:0;not null" json:"last_sequence_number"`
	CreatedAt          time.Time      `json:"created_at"`
	UpdatedAt          time.Time      `json:"updated_at"`
	DeletedAt          gorm.DeletedAt `gorm:"index" json:"-"`
}
