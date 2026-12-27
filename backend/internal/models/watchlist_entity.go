package models

import "time"

// WatchlistEntity stores an official government sanctions list entry synced from OFAC, UK FCDO, UN SC, or EU FSF.
type WatchlistEntity struct {
	ID             uint      `gorm:"primaryKey" json:"id"`
	Source         string    `gorm:"not null;size:40;uniqueIndex:idx_watchlist_src_ext" json:"source"`
	ExternalID     string    `gorm:"not null;size:120;uniqueIndex:idx_watchlist_src_ext" json:"external_id"`
	Schema         string    `gorm:"not null;size:32;index" json:"schema"` // Company | Person | Vessel
	PrimaryName    string    `gorm:"not null;size:500;index" json:"primary_name"`
	NormalizedName string    `gorm:"not null;size:500;index" json:"normalized_name"`
	AliasesJSON    string    `gorm:"type:text;default:'[]'" json:"aliases_json"`
	CountriesJSON  string    `gorm:"type:text;default:'[]'" json:"countries_json"`
	ProgramsJSON   string    `gorm:"type:text;default:'[]'" json:"programs_json"`
	RegNumbersJSON string    `gorm:"type:text;default:'[]'" json:"reg_numbers_json"`
	Remarks        string    `gorm:"type:text;default:''" json:"remarks"`
	SyncedAt       time.Time `gorm:"not null;index" json:"synced_at"`
}
