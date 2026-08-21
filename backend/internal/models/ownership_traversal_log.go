package models

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type OwnershipTraversalLog struct {
	ID                  uint           `gorm:"primaryKey" json:"id"`
	PublicID            string         `gorm:"uniqueIndex;type:varchar(32)" json:"public_id"`
	ScreeningLogID      uint           `gorm:"index;not null" json:"screening_log_id"`
	Depth               int            `gorm:"not null" json:"depth"`
	ScreenedEntityID    string         `gorm:"not null;type:varchar(100)" json:"screened_entity_id"`
	OwnerEntityID       string         `gorm:"not null;type:varchar(100)" json:"owner_entity_id"`
	OwnerEntityName     string         `gorm:"type:text" json:"owner_entity_name,omitempty"`
	OwnershipPercentage *float64       `gorm:"type:decimal(5,2)" json:"ownership_percentage,omitempty"`
	OwnerIsSanctioned   bool           `gorm:"not null;default:false" json:"owner_is_sanctioned"`
	OwnerDatasets       datatypes.JSON `gorm:"type:jsonb" json:"owner_datasets,omitempty"`
	TriggeredFlag       bool           `gorm:"not null;default:false" json:"triggered_flag"`
	RawAPIResponse      datatypes.JSON `gorm:"type:jsonb" json:"raw_api_response,omitempty"`

	CreatedAt time.Time      `json:"created_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

func (s *OwnershipTraversalLog) BeforeCreate(tx *gorm.DB) error {
	if s.PublicID == "" {
		bytes := make([]byte, 12)
		if _, err := rand.Read(bytes); err != nil {
			return err
		}
		s.PublicID = "ubo_" + hex.EncodeToString(bytes)
	}
	return nil
}
