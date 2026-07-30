package models

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// EmergencyAlert represents real-time bans from customs RSS feeds (Gap 4 fix).
type EmergencyAlert struct {
	ID              uint           `gorm:"primaryKey" json:"id"`
	Country         string         `gorm:"index" json:"country"`
	HSCodesAffected datatypes.JSON `gorm:"type:jsonb" json:"hs_codes_affected"`
	AlertText       string         `gorm:"type:text" json:"alert_text"`
	SourceURL       string         `json:"source_url"`
	IsActive        bool           `gorm:"default:true;index" json:"is_active"`
	ResolvedAt      *time.Time     `json:"resolved_at"`

	gorm.Model `json:"-"`
}
