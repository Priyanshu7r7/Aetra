package models

import "time"

// SCO represents a Soft Corporate Offer document with pricing and validity.
type SCO struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	LeadID       uint      `gorm:"not null" json:"lead_id"`
	Price        float64   `gorm:"not null" json:"price"`
	TimelineDays int       `gorm:"not null" json:"timeline_days"`
	FileURL      string    `gorm:"not null" json:"file_url"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}
