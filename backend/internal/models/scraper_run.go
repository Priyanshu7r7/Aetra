package models

import (
	"time"

	"gorm.io/gorm"
)

// ScraperRun logs the execution history of the automated scraper.
type ScraperRun struct {
	ID                 uint       `gorm:"primaryKey" json:"id"`
	StartedAt          time.Time  `json:"started_at"`
	CompletedAt        *time.Time `json:"completed_at"`
	TriggerType        string     `json:"trigger_type"` // e.g., scheduled, manual
	CountriesProcessed int        `json:"countries_processed"`
	ChangesDetected    int        `json:"changes_detected"`
	ErrorLog           string     `gorm:"type:text" json:"error_log"`

	gorm.Model `json:"-"`
}
