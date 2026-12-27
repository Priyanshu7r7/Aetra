package models

import (
	"time"

	"gorm.io/datatypes"
)

// WtoEpingCache stores deterministic 24-hour cached WTO ePing SPS/TBT lookup results per destination & HS prefix.
type WtoEpingCache struct {
	ID          uint           `gorm:"primaryKey" json:"id"`
	CountryISO  string         `gorm:"uniqueIndex:idx_wto_country_hs;type:varchar(8);not null" json:"country_iso"`
	HsPrefix    string         `gorm:"uniqueIndex:idx_wto_country_hs;type:varchar(12);not null" json:"hs_prefix"`
	PayloadJSON datatypes.JSON `gorm:"type:jsonb" json:"payload_json"`
	FetchedAt   time.Time      `gorm:"not null;index" json:"fetched_at"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
}
