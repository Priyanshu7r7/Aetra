package models

import (
	"time"

	"gorm.io/gorm"
)

// OFACDelistingEvent stores events parsed from the Federal Register, OFAC RSS, or EUR-Lex.
type OFACDelistingEvent struct {
	ID               uint           `gorm:"primaryKey" json:"id"`
	Source           string         `gorm:"not null;type:varchar(50)" json:"source"` // FEDERAL_REGISTER, OFAC_RSS, EUR_LEX
	SourceDocumentID string         `gorm:"type:varchar(100);index" json:"source_document_id"`
	EntityName       string         `gorm:"not null;type:text" json:"entity_name"`
	EntityOfacID     string         `gorm:"type:varchar(100)" json:"entity_ofac_id"`
	ActionType       string         `gorm:"not null;type:varchar(50)" json:"action_type"` // DELISTED, DESIGNATED, UPDATED
	ReasonText       string         `gorm:"type:text" json:"reason_text"`
	PublishedAt      time.Time      `json:"published_at"`
	FetchedAt        time.Time      `gorm:"not null;default:CURRENT_TIMESTAMP" json:"fetched_at"`

	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}
