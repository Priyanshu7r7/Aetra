package models

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// CountryBaseline holds country-level agency names and banking rules (Gap 1 & 2 fix).
type CountryBaseline struct {
	ID                    uint           `gorm:"primaryKey" json:"id"`
	CountryCode           string         `gorm:"uniqueIndex" json:"country_code"`
	SPSAgency             string         `json:"sps_agency"`
	TechStandardsAgency   string         `json:"tech_standards_agency"`
	CustomsAuthority      string         `json:"customs_authority"`
	MandatoryBankingForms datatypes.JSON `gorm:"type:jsonb" json:"mandatory_banking_forms"`
	ImporterRegistration  string         `json:"importer_registration"`
	ContentHash           string         `json:"content_hash"`
	Source                string         `json:"source"` // e.g., gemini_grounded
	LastVerified          time.Time      `json:"last_verified"`

	gorm.Model `json:"-"`
}
