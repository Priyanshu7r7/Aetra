package models

import (
	"time"

	"gorm.io/datatypes"
)

// TariffSnapshot stores an immutable, tamper-evident audit snapshot of the exact
// tariff source, rate, HS code, footnotes, and optional P&L duty applied to a deal.
// Snapshots are strictly append-only (never updated or overwritten).
type TariffSnapshot struct {
	ID                  uint           `gorm:"primaryKey" json:"id"`
	ProductID           uint           `gorm:"not null;index:idx_tariff_snapshots_product_created" json:"product_id"`
	FirmID              uint           `gorm:"not null;default:0;index:idx_tariff_snapshots_firm" json:"firm_id"`
	CapturedByUserID    uint           `gorm:"not null;default:0" json:"captured_by_user_id"`
	CapturedByName      string         `gorm:"type:varchar(150);not null;default:''" json:"captured_by_name"`
	OriginCountry       string         `gorm:"type:varchar(16);not null;default:''" json:"origin_country"`
	DestinationCountry  string         `gorm:"type:varchar(16);not null;default:''" json:"destination_country"`
	HsCode              string         `gorm:"type:varchar(32);not null;default:''" json:"hs_code"`
	NationalHSCode      string         `gorm:"type:varchar(32);not null;default:''" json:"national_hs_code,omitempty"`
	DutyKind            string         `gorm:"type:varchar(24);not null;default:'unknown'" json:"duty_kind"`
	FTADutyKind         string         `gorm:"type:varchar(24);not null;default:''" json:"fta_duty_kind,omitempty"`
	MFNRatePercent      *float64       `json:"mfn_rate_percent"`
	FTARatePercent      *float64       `json:"fta_rate_percent"`
	RawMFNText          string         `gorm:"type:text;not null;default:''" json:"raw_mfn_text,omitempty"`
	RawFTAText          string         `gorm:"type:text;not null;default:''" json:"raw_fta_text,omitempty"`
	AppliedRateType     string         `gorm:"type:varchar(16);not null;default:''" json:"applied_rate_type,omitempty"`
	AppliedDutyAmount   *float64       `json:"applied_duty_amount,omitempty"`
	DealValue           float64        `gorm:"not null;default:0" json:"deal_value"`
	Currency            string         `gorm:"type:varchar(12);not null;default:'USD'" json:"currency"`
	Source              string         `gorm:"type:varchar(40);not null;default:'unavailable'" json:"source"`
	SourceLabel         string         `gorm:"type:varchar(120);not null;default:''" json:"source_label,omitempty"`
	DataYear            int            `gorm:"not null;default:0" json:"data_year,omitempty"`
	FTAName             string         `gorm:"type:text;not null;default:''" json:"fta_name,omitempty"`
	ProgramMatched      string         `gorm:"type:text;not null;default:''" json:"program_matched,omitempty"`
	CertificateRequired string         `gorm:"type:text;not null;default:''" json:"certificate_required,omitempty"`
	FootnotesJSON       datatypes.JSON `gorm:"type:jsonb;default:'[]'" json:"footnotes"`
	Note                string         `gorm:"type:text;not null;default:''" json:"note,omitempty"`
	SnapshotSHA256      string         `gorm:"type:varchar(64);not null;default:''" json:"snapshot_sha256"`
	CreatedAt           time.Time      `json:"created_at"`
}
