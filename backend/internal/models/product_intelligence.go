package models

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ProductIntelligence stores highly specific, component-level compliance data for a specific product.
type ProductIntelligence struct {
	ID                 uint           `gorm:"primaryKey" json:"id"`
	ProductID          uint           `gorm:"index" json:"product_id"`
	ProductName        string         `json:"product_name"`
	HsCode             string         `json:"hs_code"`
	OriginCountry      string         `json:"origin_country"`
	DestinationCountry string         `json:"destination_country"`

	// Financials
	ImportDutyPercent float64 `json:"import_duty_percent"`
	VATPercent        float64 `json:"vat_percent"`
	AntiDumpingDuty   float64 `json:"anti_dumping_duty"`
	ExportTaxes       float64 `json:"export_taxes"`

	// 10x Trade Intelligence
	ProhibitedStatus     string         `json:"prohibited_status"`     // e.g. "Allowed", "Restricted", "Prohibited"
	FreeTradeAgreements  datatypes.JSON `gorm:"type:jsonb" json:"free_trade_agreements"`  // Array of {agreement_name, duty_percent}
	NonTariffBarriers    datatypes.JSON `gorm:"type:jsonb" json:"non_tariff_barriers"`    // Array of strings (quotas, bans, etc)
	WorkflowSteps        datatypes.JSON `gorm:"type:jsonb" json:"workflow_steps"`         // Array of strings (step by step)
	
	// Component-Level Analysis
	IdentifiedComponents datatypes.JSON `gorm:"type:jsonb" json:"identified_components"` 
	RequiredCertificates datatypes.JSON `gorm:"type:jsonb" json:"required_certificates"` 
	ClearingAgencies     datatypes.JSON `gorm:"type:jsonb" json:"clearing_agencies"`

	// Regulatory text
	Summary string `gorm:"type:text" json:"summary"`

	LastUpdated time.Time `json:"last_updated"`

	gorm.Model `json:"-"`
}
