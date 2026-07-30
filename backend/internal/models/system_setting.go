package models

import (
	"time"
)

// SystemSetting stores global configuration flags, state markers, and metrics
// that must persist across stateless server restarts (e.g. OFAC API consecutive failure counts).
type SystemSetting struct {
	Key       string    `gorm:"primaryKey;type:varchar(100)" json:"key"`
	Value     string    `gorm:"type:text" json:"value"`
	UpdatedAt time.Time `json:"updated_at"`
}
