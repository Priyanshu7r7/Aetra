package models

import (
	"crypto/rand"
	"encoding/hex"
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
	PipelineMode   string         `gorm:"default:'physical'" json:"pipeline_mode"`
	PaymentMethod  string         `gorm:"default:''" json:"payment_method"`
	DestinationPort string         `gorm:"column:destination_port" json:"destination_port"`
	Specifications string         `json:"specifications"`
	Incoterm       string            `json:"incoterm"`
	RfqQuantity    string            `json:"rfq_quantity"`
	RfqQuality     string            `json:"rfq_quality"`
	RfqDuration    string            `json:"rfq_duration"`
	EstimatedQty     float64         `json:"estimated_qty"`
	EstimatedQtyUnit string          `json:"estimated_qty_unit"`
	TargetPrice      float64         `json:"target_price"`
	TargetCurrency   string          `json:"target_currency"`
	DestinationCountry string        `json:"destination_country"`
	OriginCountry    string          `json:"origin_country"`
	PackagingType    string          `json:"packaging_type"`
	LoadingPort      string          `json:"loading_port"`
	ValidityPeriod   string          `json:"validity_period"`
	HsCode           string          `json:"hs_code"`
	DealNotes        string          `json:"deal_notes"`
	HealthScore      int             `gorm:"default:0" json:"health_score"`
	Documents      []ProductDocument `gorm:"foreignKey:ProductID" json:"documents"`
	Activities     []DealActivity    `gorm:"foreignKey:ProductID" json:"activities"`
	StageHistory   []ProductStageHistory `gorm:"foreignKey:ProductID" json:"stage_history"`
	Costs          DealCosts         `gorm:"foreignKey:ProductID" json:"costs"`
	// India Compliance fields
	PaymentReceivedAt *time.Time     `json:"payment_received_at"`
	EbrcFiled         bool           `gorm:"default:false" json:"ebrc_filed"`
	EbrcFiledAt       *time.Time     `json:"ebrc_filed_at"`
	ShareToken        string         `gorm:"uniqueIndex;type:varchar(32)" json:"share_token"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
}

type UpdateProductInput struct {
	ProductName        string  `json:"product_name" binding:"required"`
	Category           string  `json:"category"`
	SubCategory        string  `json:"sub_category"`
	PipelineStage      int     `json:"pipeline_stage"`
	DestinationPort    string  `json:"destination_port"`
	Specifications     string  `json:"specifications"`
	Incoterm           string  `json:"incoterm"`
	OriginCountry      string  `json:"origin_country"`
	DestinationCountry string  `json:"destination_country"`
	LoadingPort        string  `json:"loading_port"`
	PackagingType      string  `json:"packaging_type"`
	TargetPrice        float64 `json:"target_price"`
	TargetCurrency     string  `json:"target_currency"`
	EstimatedQty       float64 `json:"estimated_qty"`
	EstimatedQtyUnit   string  `json:"estimated_qty_unit"`
	ValidityPeriod     string  `json:"validity_period"`
	PaymentMethod      string  `json:"payment_method"`
	HsCode             string  `json:"hs_code"`
}

// HealthCriterion represents a single item in the health score breakdown.
type HealthCriterion struct {
	Name            string `json:"name"`
	PointsEarned    int    `json:"points_earned"`
	PointsPossible  int    `json:"points_possible"`
	ActionIfNotMet  string `json:"action_if_not_met"`
	Met             bool   `json:"met"`
}

// BeforeCreate is a GORM hook that runs before a record is created.
// It generates a secure random 32-character hex share token if one is not already set.
func (lp *LeadProduct) BeforeCreate(tx *gorm.DB) error {
	if lp.ShareToken == "" {
		bytes := make([]byte, 16)
		if _, err := rand.Read(bytes); err != nil {
			return err
		}
		lp.ShareToken = hex.EncodeToString(bytes)
	}
	return nil
}
