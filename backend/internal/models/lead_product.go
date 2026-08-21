package models

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// LeadProduct represents a product interest for a lead.
type LeadProduct struct {
	ID                 uint                  `gorm:"primaryKey" json:"id"`
	PublicID           string                `gorm:"uniqueIndex;type:varchar(32)" json:"public_id"`
	LeadID             uint                  `gorm:"not null" json:"lead_id"`
	DealNumber         int                   `gorm:"default:1" json:"deal_number"`
	ProductName        string                `gorm:"not null" json:"product_name"`
	Category           string                `json:"category"`
	SubCategory        string                `json:"sub_category"`
	CategoryData       datatypes.JSON        `gorm:"type:jsonb" json:"category_data"`
	PipelineStage      int                   `gorm:"default:1" json:"pipeline_stage"`
	PipelineMode       string                `gorm:"default:'physical'" json:"pipeline_mode"`
	PaymentMethod      string                `gorm:"default:''" json:"payment_method"`
	BankName           string                `gorm:"type:varchar(200)" json:"bank_name"`
	BankSwift          string                `gorm:"type:varchar(20)" json:"bank_swift"`
	DestinationPort    string                `gorm:"column:destination_port" json:"destination_port"`
	Specifications     string                `json:"specifications"`
	Incoterm           string                `json:"incoterm"`
	RfqQuantity        string                `json:"rfq_quantity"`
	RfqQuality         string                `json:"rfq_quality"`
	RfqDuration        string                `json:"rfq_duration"`
	EstimatedQty       float64               `json:"estimated_qty"`
	EstimatedQtyUnit   string                `json:"estimated_qty_unit"`
	EstimatedUnitCost  float64               `json:"estimated_unit_cost"`
	UnitCostCurrency   string                `json:"unit_cost_currency"`
	TargetPrice        float64               `json:"target_price"`
	TargetCurrency     string                `json:"target_currency"`
	DestinationCountry string                `json:"destination_country"`
	OriginCountry      string                `json:"origin_country"`
	PackagingType      string                `json:"packaging_type"`
	LoadingPort        string                `json:"loading_port"`
	ValidityPeriod     string                `json:"validity_period"`
	HsCode             string                `json:"hs_code"`
	DealNotes          string                `json:"deal_notes"`
	HealthScore        int                   `gorm:"default:0" json:"health_score"`
	Documents          []ProductDocument     `gorm:"foreignKey:ProductID" json:"documents"`
	Activities         []DealActivity        `gorm:"foreignKey:ProductID" json:"activities"`
	StageHistory       []ProductStageHistory `gorm:"foreignKey:ProductID" json:"stage_history"`
	Costs              DealCosts             `gorm:"foreignKey:ProductID" json:"costs"`
	// Shipment Details
	VesselName         string   `gorm:"type:varchar(200)" json:"vessel_name"`
	VoyageNumber       string   `gorm:"type:varchar(100)" json:"voyage_number"`
	ContainerNumber    string   `gorm:"type:varchar(100)" json:"container_number"`
	SealNo             string   `gorm:"type:varchar(100)" json:"seal_no"`
	BlAwbNumber        string   `gorm:"type:varchar(100)" json:"bl_awb_number"`
	NotifyPartyName    string   `gorm:"type:varchar(300)" json:"notify_party_name"`
	NotifyPartyAddress string   `gorm:"type:text" json:"notify_party_address"`
	GrossWeight        float64  `gorm:"type:decimal(12,3)" json:"gross_weight"`
	NetWeight          float64  `gorm:"type:decimal(12,3)" json:"net_weight"`
	WeightUnit         string   `gorm:"type:varchar(10)" json:"weight_unit"`
	TotalPackages      int      `json:"total_packages"`
	PackageType        string   `gorm:"type:varchar(100)" json:"package_type"`
	ShippingMarks      string   `gorm:"type:text" json:"shipping_marks"`
	Cbm                float64  `gorm:"type:decimal(10,3)" json:"cbm"`
	DimensionsCm       string   `gorm:"type:varchar(100)" json:"dimensions_cm"`
	ContainerType      string   `gorm:"type:varchar(50)" json:"container_type"`
	ManualFxRate       *float64 `gorm:"type:decimal(18,6)" json:"manual_fx_rate"`
	FxRateNote         string   `gorm:"type:varchar(200)" json:"fx_rate_note"`

	// Compliance
	LcComplianceRecord *LcComplianceRecord `gorm:"foreignKey:ProductID" json:"lc_compliance_record,omitempty"`
	
	// Sanctions Ecosystem Fields
	BankSanctionsStatus        string `gorm:"default:'UNSCREENED'" json:"bank_sanctions_status"`
	VesselSanctionsStatus      string `gorm:"default:'UNSCREENED'" json:"vessel_sanctions_status"`
	NotifyPartySanctionsStatus string `gorm:"default:'UNSCREENED'" json:"notify_party_sanctions_status"`
	RedFlagCount               int    `gorm:"default:0" json:"red_flag_count"`
	RedFlags                   datatypes.JSON `gorm:"type:jsonb;default:'[]'" json:"red_flags"`
	OverallComplianceStatus    string `gorm:"default:'UNSCREENED'" json:"overall_compliance_status"`

	// Global Compliance fields
	PaymentReceivedAt         *time.Time     `json:"payment_received_at"`
	ExportDeclarationStatus   string         `gorm:"default:'PENDING'" json:"export_declaration_status"`
	ExportDeclarationFiled    bool           `gorm:"default:false" json:"export_declaration_filed"`
	ExportDeclarationFiledAt  *time.Time     `json:"export_declaration_filed_at"`
	ShareToken        string         `gorm:"uniqueIndex;type:varchar(32)" json:"share_token"`
	DataPackToken     string         `gorm:"uniqueIndex;type:varchar(32)" json:"data_pack_token"`
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
	DeletedAt         gorm.DeletedAt `gorm:"index" json:"-"`
}

type UpdateProductInput struct {
	ProductName        string         `json:"product_name" binding:"required"`
	Category           string         `json:"category"`
	SubCategory        string         `json:"sub_category"`
	CategoryData       datatypes.JSON `json:"category_data"`
	PipelineStage      int            `json:"pipeline_stage"`
	DestinationPort    string         `json:"destination_port"`
	Specifications     string         `json:"specifications"`
	Incoterm           string         `json:"incoterm"`
	OriginCountry      string         `json:"origin_country"`
	DestinationCountry string         `json:"destination_country"`
	LoadingPort        string         `json:"loading_port"`
	PackagingType      string         `json:"packaging_type"`
	TargetPrice        float64        `json:"target_price"`
	TargetCurrency     string         `json:"target_currency"`
	EstimatedQty       float64        `json:"estimated_qty"`
	EstimatedQtyUnit   string         `json:"estimated_qty_unit"`
	ValidityPeriod     string         `json:"validity_period"`
	PaymentMethod      string         `json:"payment_method"`
	BankName           string         `json:"bank_name"`
	BankSwift          string         `json:"bank_swift"`
	HsCode             string         `json:"hs_code"`
	VesselName         string         `json:"vessel_name"`
	VoyageNumber       string         `json:"voyage_number"`
	ContainerNumber    string         `json:"container_number"`
	SealNo             string         `json:"seal_no"`
	BlAwbNumber        string         `json:"bl_awb_number"`
	NotifyPartyName    string         `json:"notify_party_name"`
	NotifyPartyAddress string         `json:"notify_party_address"`
	GrossWeight        float64        `json:"gross_weight"`
	NetWeight          float64        `json:"net_weight"`
	WeightUnit         string         `json:"weight_unit"`
	TotalPackages      int            `json:"total_packages"`
	PackageType        string         `json:"package_type"`
	ShippingMarks      string         `json:"shipping_marks"`
	Cbm                float64        `json:"cbm"`
	DimensionsCm       string         `json:"dimensions_cm"`
	ContainerType      string         `json:"container_type"`
	ManualFxRate       *float64       `json:"manual_fx_rate"`
	FxRateNote         string         `json:"fx_rate_note"`
}

// HealthCriterion represents a single item in the health score breakdown.
type HealthCriterion struct {
	Name           string `json:"name"`
	PointsEarned   int    `json:"points_earned"`
	PointsPossible int    `json:"points_possible"`
	ActionIfNotMet string `json:"action_if_not_met"`
	Met            bool   `json:"met"`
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
	if lp.DataPackToken == "" {
		bytes := make([]byte, 16)
		if _, err := rand.Read(bytes); err != nil {
			return err
		}
		lp.DataPackToken = hex.EncodeToString(bytes)
	}
	if lp.PublicID == "" {
		bytes := make([]byte, 12)
		if _, err := rand.Read(bytes); err != nil {
			return err
		}
		lp.PublicID = "deal_" + hex.EncodeToString(bytes)
	}
	return nil
}
