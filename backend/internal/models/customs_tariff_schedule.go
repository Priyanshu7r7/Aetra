package models

import (
	"time"
)

// CustomsTariffSchedule represents official statutory customs tariff rates,
// such as Indian RoDTEP / Drawback schedules or foreign export tax rebate schedules.
type CustomsTariffSchedule struct {
	ID            uint       `gorm:"primaryKey" json:"id"`
	CountryCode   string     `gorm:"type:varchar(2);not null;default:'IN'" json:"country_code"`
	SchemeType    string     `gorm:"type:varchar(30);not null;default:'RODTEP'" json:"scheme_type"` // 'RODTEP', 'DRAWBACK'
	EntryNumber   int        `gorm:"not null" json:"entry_number"`
	HsCode        string     `gorm:"column:hsn_code;type:varchar(12);not null;index" json:"hsn_code"`
	Description   string     `gorm:"type:text" json:"description"`
	RateType      string     `gorm:"type:varchar(20);not null;default:'PERCENT'" json:"rate_type"` // 'PERCENT', 'FIXED_PER_UQC', 'NIL'
	RateValue     float64    `gorm:"type:numeric(10,2);not null;default:0.00" json:"rate_value"`
	CapPerUnit    *float64   `gorm:"type:numeric(12,2)" json:"cap_per_unit"`
	Uqc           string     `gorm:"type:varchar(10)" json:"uqc"` // Standard UQC (e.g. KGS, MT, SQM, UNT)
	EffectiveFrom time.Time  `gorm:"type:date;not null;default:'2024-10-10'" json:"effective_from"`
	Notification  string     `gorm:"type:varchar(120)" json:"notification"`
	IsActive      bool       `gorm:"not null;default:true" json:"is_active"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// TableName specifies table name for GORM
func (CustomsTariffSchedule) TableName() string {
	return "customs_tariff_schedules"
}
