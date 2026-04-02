package models

import "time"

// PlatformHistory tracks which platforms a lead has been contacted on over time.
type PlatformHistory struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	LeadID    uint      `gorm:"not null" json:"lead_id"`
	Platform  string    `gorm:"not null" json:"platform"`
	DateAdded time.Time `gorm:"autoCreateTime" json:"date_added"`
}
