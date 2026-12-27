package models

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// SanctionsScreeningLog stores the result of every individual API call to Yente.
type SanctionsScreeningLog struct {
	ID                   uint           `gorm:"primaryKey" json:"id"`
	PublicID             string         `gorm:"uniqueIndex;type:varchar(32)" json:"public_id"`
	DealID               *uint          `gorm:"index" json:"deal_id,omitempty"` // Nullable Foreign Key to LeadProduct
	LeadID               *uint          `gorm:"index" json:"lead_id,omitempty"` // Nullable Foreign Key to Lead
	EntityName           string         `gorm:"not null" json:"entity_name"`
	EntityType           string         `gorm:"not null;type:varchar(20)" json:"entity_type"`  // BUYER, BANK, VESSEL, NOTIFY_PARTY
	Result               string         `gorm:"not null;type:varchar(20);index" json:"result"` // CLEAR, POSSIBLE, MATCH
	Score                *float64       `gorm:"type:decimal(5,4)" json:"score,omitempty"`
	MatchedCaption       string         `json:"matched_caption,omitempty"`
	MatchedID            string         `json:"matched_id,omitempty"`
	MatchedDatasets      datatypes.JSON `gorm:"type:jsonb" json:"matched_datasets,omitempty"`
	MatchedAliases       datatypes.JSON `gorm:"type:jsonb" json:"matched_aliases,omitempty"`
	MatchedCountries     datatypes.JSON `gorm:"type:jsonb" json:"matched_countries,omitempty"`
	MatchedPrograms      datatypes.JSON `gorm:"type:jsonb" json:"matched_programs,omitempty"`
	TriggeredAlias       string         `json:"triggered_alias,omitempty"`
	ScreenedAt           time.Time      `gorm:"not null;default:CURRENT_TIMESTAMP" json:"screened_at"`
	ScreenedByUser       *uint          `json:"screened_by_user,omitempty"`
	TriggerEvent         string         `gorm:"not null;type:varchar(50)" json:"trigger_event"` // LEAD_CREATE, LEAD_UPDATE, BANK_ENTRY, SI_GENERATE, CRON_RESCAN, MANUAL
	EngineMode           string         `gorm:"not null;type:varchar(32);default:'LIVE_OPENSANCTIONS'" json:"engine_mode"`
	ErrorMessage         string         `gorm:"type:text;default:''" json:"error_message,omitempty"`
	TokensUsed           int            `gorm:"not null;default:0" json:"tokens_used"`
	BillingTier          string         `gorm:"not null;type:varchar(24);default:'INCLUDED'" json:"billing_tier"`
	IsLatest             bool           `gorm:"not null;default:true" json:"is_latest"`
	RedFlagPatterns      datatypes.JSON `gorm:"type:jsonb;default:'[]'" json:"red_flag_patterns"`
	OsintResult          datatypes.JSON `gorm:"type:jsonb;default:null" json:"osint_result,omitempty"`
	StatusChange         string         `gorm:"type:varchar(20)" json:"status_change,omitempty"` // FIRST_SCREEN, WORSENED, IMPROVED, UNCHANGED
	DelistingReasonHint  string         `gorm:"type:text" json:"delisting_reason_hint,omitempty"`
	OFAC50Status         *string        `gorm:"type:varchar(20)" json:"ofac50_status,omitempty"`
	OFAC50OwnerName      *string        `gorm:"type:text" json:"ofac50_owner_name,omitempty"`
	OFAC50OwnershipPct   *float64       `gorm:"type:decimal(5,2)" json:"ofac50_ownership_pct,omitempty"`
	OFAC50TraversalDepth *int           `gorm:"type:int" json:"ofac50_traversal_depth,omitempty"`

	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

// BeforeCreate generates the log_ prefixed PublicID
func (s *SanctionsScreeningLog) BeforeCreate(tx *gorm.DB) error {
	if s.PublicID == "" {
		bytes := make([]byte, 12)
		if _, err := rand.Read(bytes); err != nil {
			return err
		}
		s.PublicID = "log_" + hex.EncodeToString(bytes)
	}
	return nil
}
