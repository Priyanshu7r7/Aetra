package models

import (
	"time"

	"gorm.io/gorm"
)

// LeadProduct represents a product interest for a lead.
type LeadProduct struct {
	ID          uint           `gorm:"primaryKey" json:"id"`
	LeadID      uint           `gorm:"not null" json:"lead_id"`
	DealNumber  int            `gorm:"default:1" json:"deal_number"`
	ProductName string         `gorm:"not null" json:"product_name"`
	Category    string         `json:"category"`
	SubCategory    string         `json:"sub_category"`
	PipelineStage  int            `gorm:"default:1" json:"pipeline_stage"`
	DestinationPort string         `gorm:"column:destination_port" json:"destination_port"`
	Specifications string         `json:"specifications"`
	Incoterm       string            `json:"incoterm"`
	RfqQuantity    string            `json:"rfq_quantity"`
	RfqQuality     string            `json:"rfq_quality"`
	RfqDuration    string            `json:"rfq_duration"`
	EstimatedQty     string          `json:"estimated_qty"`
	EstimatedQtyUnit string          `json:"estimated_qty_unit"`
	TargetPrice      string          `json:"target_price"`
	TargetCurrency   string          `json:"target_currency"`
	DestinationCountry string        `json:"destination_country"`
	OriginCountry    string          `json:"origin_country"`
	PackagingType    string          `json:"packaging_type"`
	LoadingPort      string          `json:"loading_port"`
	ValidityPeriod   string          `json:"validity_period"`
	Documents      []ProductDocument `gorm:"foreignKey:ProductID" json:"documents"`
	Activities     []DealActivity    `gorm:"foreignKey:ProductID" json:"activities"`
	StageHistory   []ProductStageHistory `gorm:"foreignKey:ProductID" json:"stage_history"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
}
