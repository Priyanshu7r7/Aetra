package models

import "time"

// EUTaricLine represents one versioned EU 10-digit TARIC duty row.
// Rows are NEVER deleted when tariffs change: old rows get ValidTo set to yesterday
// and new rows are inserted with ValidFrom = today and ValidTo = nil.
type EUTaricLine struct {
	ID              uint       `gorm:"primaryKey" json:"id"`
	TaricCode       string     `gorm:"type:varchar(16);not null;index:idx_eu_taric_active_lookup" json:"taric_code"`
	OriginGeo       string     `gorm:"type:varchar(16);not null;default:'1011';index:idx_eu_taric_active_lookup" json:"origin_geo"`
	MeasureType     string     `gorm:"type:varchar(24);not null;default:'MFN'" json:"measure_type"`
	DutyExpr        string     `gorm:"type:text;not null;default:''" json:"duty_expr"`
	DutyKind        string     `gorm:"type:varchar(24);not null;default:'unknown'" json:"duty_kind"`
	DutyRatePercent *float64   `json:"duty_rate_percent"`
	FrVatPercent    *float64   `json:"fr_vat_percent"`
	Description     string     `gorm:"type:text;not null;default:''" json:"description"`
	SourceTag       string     `gorm:"type:varchar(64);not null;default:''" json:"source_tag"`
	ValidFrom       time.Time  `gorm:"type:date;not null" json:"valid_from"`
	ValidTo         *time.Time `gorm:"type:date" json:"valid_to"`
	CreatedAt       time.Time  `json:"created_at"`
}

func (EUTaricLine) TableName() string { return "eu_taric_lines" }

// EUTaricStaging is the disposable side table used for crash-safe monthly TARIC imports.
type EUTaricStaging struct {
	TaricCode       string   `gorm:"type:varchar(16);not null"`
	OriginGeo       string   `gorm:"type:varchar(16);not null;default:'1011'"`
	MeasureType     string   `gorm:"type:varchar(24);not null;default:'MFN'"`
	DutyExpr        string   `gorm:"type:text;not null;default:''"`
	DutyKind        string   `gorm:"type:varchar(24);not null;default:'unknown'"`
	DutyRatePercent *float64
	FrVatPercent    *float64
	Description     string `gorm:"type:text;not null;default:''"`
	SourceTag       string `gorm:"type:varchar(64);not null;default:''"`
}

func (EUTaricStaging) TableName() string { return "eu_taric_staging" }

// EUTaricSyncRun records audit history for each monthly/manual EU TARIC sync.
type EUTaricSyncRun struct {
	ID           uint       `gorm:"primaryKey" json:"id"`
	SourceTag    string     `gorm:"type:varchar(64);not null;default:''" json:"source_tag"`
	SourceDate   string     `gorm:"type:varchar(32);not null;default:''" json:"source_date"`
	Status       string     `gorm:"type:varchar(24);not null;default:'running'" json:"status"`
	StagedRows   int        `gorm:"not null;default:0" json:"staged_rows"`
	InsertedRows int        `gorm:"not null;default:0" json:"inserted_rows"`
	RetiredRows  int        `gorm:"not null;default:0" json:"retired_rows"`
	ErrorMessage string     `gorm:"type:text;not null;default:''" json:"error_message"`
	StartedAt    time.Time  `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
}

func (EUTaricSyncRun) TableName() string { return "eu_taric_sync_runs" }
