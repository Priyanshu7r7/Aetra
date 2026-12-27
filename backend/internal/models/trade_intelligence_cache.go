package models

import (
	"time"
)

// TradeIntelligenceCache stores WITS trade intelligence results for a specific route.
// This is used for JIT (Just-In-Time) caching to avoid hammering external APIs.
type TradeIntelligenceCache struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	CacheKey  string    `gorm:"type:varchar(255);uniqueIndex;not null" json:"cache_key"`
	DataJSON  string    `gorm:"type:jsonb" json:"data_json"`
	ExpiresAt time.Time `gorm:"index" json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
