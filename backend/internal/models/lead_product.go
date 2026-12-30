package models

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// FirmDealCounter holds the monotonic firm-wide high-water mark for deal_number allocation.
// Isolated in its own table so firm_profiles updates can never reset or tamper with it.
type FirmDealCounter struct {
	FirmID         uint `gorm:"primaryKey;autoIncrement:false" json:"-"`
	LastDealNumber int  `gorm:"not null;default:0" json:"-"`
}

// TableName overrides the table name for FirmDealCounter.
func (FirmDealCounter) TableName() string {
	return "firm_deal_counters"
}

// LeadProduct represents a product interest for a lead.
type LeadProduct struct {
	ID                 uint                  `gorm:"primaryKey" json:"id"`
	PublicID           string                `gorm:"uniqueIndex;type:varchar(32)" json:"public_id"`
	FirmID             uint                  `gorm:"not null;default:0;uniqueIndex:idx_lead_products_firm_deal_number" json:"-"`
	LeadID             uint                  `gorm:"not null;index" json:"lead_id"`
	OwnerUserID        *uint                 `gorm:"column:owner_user_id;index" json:"owner_user_id,omitempty"`
	OwnerName          string                `gorm:"-" json:"owner_name,omitempty"`
	OwnerRole          string                `gorm:"-" json:"owner_role,omitempty"`
	OwnerManagerName   string                `gorm:"-" json:"owner_manager_name,omitempty"`
	LeadPublicID       string                `gorm:"-" json:"lead_public_id,omitempty"`
	BuyerName          string                `gorm:"-" json:"buyer_name,omitempty"`
	DealNumber         int                   `gorm:"not null;default:1;uniqueIndex:idx_lead_products_firm_deal_number" json:"deal_number"`
	ProductName        string                `gorm:"not null" json:"product_name"`
	Category           string                `json:"category"`
	SubCategory        string                `json:"sub_category"`
	CategoryData       datatypes.JSON        `gorm:"type:jsonb" json:"category_data"`
	PipelineStage      int                   `gorm:"default:1" json:"pipeline_stage"`
	PipelineMode       string                `gorm:"default:'physical'" json:"pipeline_mode"`
	PaymentMethod      string                `gorm:"default:''" json:"payment_method"`
	BankName           string                `gorm:"type:varchar(200)" json:"bank_name"`
	BankSwift          string                `gorm:"type:varchar(20)" json:"bank_swift"`
	CollectingBankBranch  string             `gorm:"type:varchar(255)" json:"collecting_bank_branch"`
	CollectingBankAddress string             `gorm:"type:text" json:"collecting_bank_address"`
	PaymentTenor          string             `gorm:"type:varchar(100)" json:"payment_tenor"`
	PaymentReference      string             `gorm:"type:varchar(100)" json:"payment_reference"`
	PaymentVerifiedAt     *time.Time         `json:"payment_verified_at"`
	PaymentDepositPercent float64            `gorm:"type:numeric(5,2);default:100" json:"payment_deposit_percent"`
	BalancePaymentReference  string         `gorm:"type:varchar(100)" json:"balance_payment_reference"`
	BalancePaymentVerifiedAt *time.Time     `json:"balance_payment_verified_at"`
	BalancePaymentConfirmed  bool           `gorm:"default:false" json:"balance_payment_confirmed"`
	TelexReleaseAuthorized   bool           `gorm:"default:false" json:"telex_release_authorized"`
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
	DispatchCountry    string                `gorm:"type:varchar(8);default:''" json:"dispatch_country"`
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
	AlsoNotifyName     string   `gorm:"type:varchar(300)" json:"also_notify_name"`
	AlsoNotifyAddress  string   `gorm:"type:text" json:"also_notify_address"`
	IsHazardous          bool   `gorm:"default:false" json:"is_hazardous"`
	UnNumber             string `gorm:"type:varchar(30)" json:"un_number"`
	ImdgClass            string `gorm:"type:varchar(50)" json:"imdg_class"`
	PackingGroup         string `gorm:"type:varchar(20)" json:"packing_group"`
	DgProperShippingName string `gorm:"type:varchar(255)" json:"dg_proper_shipping_name"`
	DgEmergencyContact   string `gorm:"type:varchar(100)" json:"dg_emergency_contact"`
	GrossWeight        float64  `gorm:"type:decimal(12,3)" json:"gross_weight"`
	NetWeight          float64  `gorm:"type:decimal(12,3)" json:"net_weight"`
	WeightUnit         string   `gorm:"type:varchar(10)" json:"weight_unit"`
	TotalPackages      int      `json:"total_packages"`
	PackageType        string   `gorm:"type:varchar(100)" json:"package_type"`
	ShippingMarks      string   `gorm:"type:text" json:"shipping_marks"`
	Cbm                float64  `gorm:"type:decimal(10,3)" json:"cbm"`
	DimensionsCm       string   `gorm:"type:varchar(100)" json:"dimensions_cm"`
	ContainerType      string         `gorm:"type:varchar(50)" json:"container_type"`
	TransportMode      string         `gorm:"type:varchar(50);default:'Sea'" json:"transport_mode"`
	PurchaseOrderRef   string         `gorm:"type:varchar(200)" json:"purchase_order_ref"`
	VgmMethod          string         `gorm:"type:varchar(100);default:'Method 2 — Calculation'" json:"vgm_method"`
	ManualFxRate       *float64       `gorm:"type:decimal(18,6)" json:"manual_fx_rate"`
	FxRateNote         string         `gorm:"type:varchar(200)" json:"fx_rate_note"`
	ClosingFxCurrency  string         `gorm:"column:closing_fx_currency;type:varchar(8);not null;default:''" json:"closing_fx_currency,omitempty"`
	ClosingFxRate      *float64       `gorm:"column:closing_fx_rate;type:decimal(18,6)" json:"closing_fx_rate,omitempty"`
	ClosingFxLockedAt  *time.Time     `gorm:"column:closing_fx_locked_at" json:"closing_fx_locked_at,omitempty"`

	// Centralized JSON Shipment Data (Phase 3)
	ContainersData     datatypes.JSON `gorm:"type:jsonb" json:"containers_data"` // DEPRECATED: Move to Shipments
	LineItemsData      datatypes.JSON `gorm:"type:jsonb" json:"line_items_data"`
	ThirdPartyCertNo   string         `gorm:"column:third_party_cert_no" json:"third_party_cert_no"`

	// Shipments (The 1-to-N logistics layer)
	Shipments []Shipment `gorm:"foreignKey:ProductID" json:"shipments"`

	// Compliance
	LcComplianceRecord *LcComplianceRecord `gorm:"foreignKey:ProductID" json:"lc_compliance_record,omitempty"`

	// Sanctions Ecosystem Fields
	BankSanctionsStatus        string         `gorm:"default:'UNSCREENED'" json:"bank_sanctions_status"`
	VesselSanctionsStatus      string         `gorm:"default:'UNSCREENED'" json:"vessel_sanctions_status"`
	NotifyPartySanctionsStatus string         `gorm:"default:'UNSCREENED'" json:"notify_party_sanctions_status"`
	RedFlagCount               int            `gorm:"default:0" json:"red_flag_count"`
	RedFlags                   datatypes.JSON `gorm:"type:jsonb;default:'[]'" json:"red_flags"`
	OverallComplianceStatus    string         `gorm:"default:'UNSCREENED'" json:"overall_compliance_status"`

	// Global Compliance fields
	PaymentReceivedAt        *time.Time     `json:"payment_received_at"`
	ExportDeclarationStatus  string         `gorm:"default:'PENDING'" json:"export_declaration_status"`
	ExportDeclarationFiled   bool           `gorm:"default:false" json:"export_declaration_filed"`
	ExportDeclarationFiledAt *time.Time     `json:"export_declaration_filed_at"`
	IsSample                 bool           `gorm:"default:false" json:"is_sample"`
	HasWoodPackaging         *bool          `json:"has_wood_packaging"`
	CustomDocSlots           datatypes.JSON `gorm:"type:jsonb;default:'[]'" json:"custom_doc_slots"`
	DismissedAdvisories      datatypes.JSON `gorm:"type:jsonb;default:'[]'" json:"dismissed_advisories"`
	BuyerAcknowledgedAt      *time.Time     `json:"buyer_acknowledged_at"`
	AcknowledgedByBuyerID    *uint          `json:"acknowledged_by_buyer_id"`
	ShareToken               string         `gorm:"uniqueIndex;type:varchar(32)" json:"share_token"`
	DataPackToken            string         `gorm:"uniqueIndex;type:varchar(32)" json:"data_pack_token"`
	CreatedAt                time.Time      `json:"created_at"`
	UpdatedAt                time.Time      `json:"updated_at"`
	DeletedAt                gorm.DeletedAt `gorm:"index" json:"-"`
	DeletedByUserID          *uint          `gorm:"column:deleted_by_user_id" json:"deleted_by_user_id,omitempty"`
	DeletedByName            string         `gorm:"column:deleted_by_name;size:150;default:''" json:"deleted_by_name,omitempty"`
	DeleteReason             string         `gorm:"column:delete_reason;size:500;default:''" json:"delete_reason,omitempty"`
}

type UpdateProductInput struct {
	ProductName        string         `json:"product_name"`
	Category           string         `json:"category"`
	SubCategory        string         `json:"sub_category"`
	CategoryData       datatypes.JSON `json:"category_data"`
	PipelineStage      int            `json:"pipeline_stage"`
	DestinationPort    string         `json:"destination_port"`
	Specifications     string         `json:"specifications"`
	Incoterm           string         `json:"incoterm"`
	OriginCountry      string         `json:"origin_country"`
	DispatchCountry    string         `json:"dispatch_country"`
	DestinationCountry string         `json:"destination_country"`
	LoadingPort        string         `json:"loading_port"`
	PackagingType      string         `json:"packaging_type"`
	TargetPrice        float64        `json:"target_price"`
	TargetCurrency     string         `json:"target_currency"`
	EstimatedUnitCost  float64        `json:"estimated_unit_cost"`
	UnitCostCurrency   string         `json:"unit_cost_currency"`
	EstimatedQty       float64        `json:"estimated_qty"`
	EstimatedQtyUnit   string         `json:"estimated_qty_unit"`
	ValidityPeriod     string         `json:"validity_period"`
	PaymentMethod      string         `json:"payment_method"`
	BankName           string         `json:"bank_name"`
	BankSwift          string         `json:"bank_swift"`
	CollectingBankBranch  string      `json:"collecting_bank_branch"`
	CollectingBankAddress string      `json:"collecting_bank_address"`
	PaymentTenor          string      `json:"payment_tenor"`
	PaymentReference      string      `json:"payment_reference"`
	PaymentDepositPercent *float64    `json:"payment_deposit_percent"`
	BalancePaymentReference string    `json:"balance_payment_reference"`
	BalancePaymentConfirmed *bool     `json:"balance_payment_confirmed"`
	TelexReleaseAuthorized  *bool     `json:"telex_release_authorized"`
	HsCode             string         `json:"hs_code"`
	GrossWeight        float64        `json:"gross_weight"`
	NetWeight          float64        `json:"net_weight"`
	WeightUnit         string         `json:"weight_unit"`
	TotalPackages      int            `json:"total_packages"`
	PackageType        string         `json:"package_type"`
	Cbm                float64        `json:"cbm"`
	ContainerType      string         `json:"container_type"`
	NotifyPartyName    string         `json:"notify_party_name"`
	NotifyPartyAddress string         `json:"notify_party_address"`
	AlsoNotifyName     string         `json:"also_notify_name"`
	AlsoNotifyAddress  string         `json:"also_notify_address"`
	IsHazardous          *bool          `json:"is_hazardous"`
	UnNumber             string         `json:"un_number"`
	ImdgClass            string         `json:"imdg_class"`
	PackingGroup         string         `json:"packing_group"`
	DgProperShippingName string         `json:"dg_proper_shipping_name"`
	DgEmergencyContact   string         `json:"dg_emergency_contact"`
	ManualFxRate       *float64       `json:"manual_fx_rate"`
	FxRateNote         string         `json:"fx_rate_note"`
	ShippingMarks      string         `json:"shipping_marks"`
	VesselName         string         `json:"vessel_name"`
	VoyageNumber       string         `json:"voyage_number"`
	ContainerNumber    string         `json:"container_number"`
	SealNo             string         `json:"seal_no"`
	BlAwbNumber        string         `json:"bl_awb_number"`
	DimensionsCm       string         `json:"dimensions_cm"`
	ContainersData     datatypes.JSON `json:"containers_data"`
	LineItemsData      datatypes.JSON `json:"line_items_data"`
	ThirdPartyCertNo   *string        `json:"third_party_cert_no"`
	TransportMode      string         `json:"transport_mode"`
	PurchaseOrderRef   string         `json:"purchase_order_ref"`
	VgmMethod          string         `json:"vgm_method"`
	IsSample           *bool          `json:"is_sample"`
	HasWoodPackaging   *bool          `json:"has_wood_packaging"`
	UpdatedBy          string         `json:"updated_by"`
	UpdatedByUserID    uint           `json:"-"`
	UpdatedByRole      string         `json:"-"`
	UpdatedByIP        string         `json:"-"`
	SyncFirmSectorKeys []string       `json:"sync_firm_sector_keys,omitempty"`
	// RawKeys tracks which JSON keys were explicitly sent so partial PATCHes don't zero omitted fields while full form clears persist.
	RawKeys            map[string]bool `json:"-"`
}

// HealthCriterion represents a single item in the enterprise deal health score breakdown.
// Preserves legacy fields (name, points_earned, points_possible, action_if_not_met, met)
// while adding rich UI metadata (key, pillar, label, description, type, impact, severity, action_label, action_tab, target_stage).
type HealthCriterion struct {
	Key            string `json:"key"`
	Pillar         string `json:"pillar"`
	Name           string `json:"name"`
	Label          string `json:"label"`
	Description    string `json:"description"`
	Type           string `json:"type"`   // "positive" | "warning" | "negative"
	Impact         string `json:"impact"` // e.g. "+18" or "-12"
	PointsEarned   int    `json:"points_earned"`
	PointsPossible int    `json:"points_possible"`
	ActionIfNotMet string `json:"action_if_not_met"`
	Met            bool   `json:"met"`
	Severity       string `json:"severity"`     // "ok" | "warning" | "blocker"
	ActionLabel    string `json:"action_label"` // e.g. "Fix in Compliance"
	ActionTab      string `json:"action_tab"`   // "workflow" | "shipments" | "compliance" | "pnl" | "activity"
	TargetStage    int    `json:"target_stage,omitempty"`
}

// HealthPillarSummary represents one of the 4 weighted EXIM health pillars.
type HealthPillarSummary struct {
	Key      string `json:"key"`    // "compliance" | "documents" | "commercial" | "logistics"
	Label    string `json:"label"`
	Earned   int    `json:"earned"`
	Possible int    `json:"possible"`
	Status   string `json:"status"` // "healthy" | "attention" | "at_risk" | "blocked"
}

// HealthCapInfo reports when a hard compliance/risk circuit breaker caps the deal score.
type HealthCapInfo struct {
	Capped    bool   `json:"capped"`
	MaxScore  int    `json:"max_score"`
	Reason    string `json:"reason"`
	TargetTab string `json:"target_tab"`
}

// DealHealthAnalysis is the full enterprise response returned by GET /api/leads/products/:id/health.
type DealHealthAnalysis struct {
	Score          int                   `json:"score"`
	RawScore       int                   `json:"raw_score"`
	RiskBand       string                `json:"risk_band"` // "HEALTHY" | "ATTENTION" | "AT_RISK" | "BLOCKED"
	StageEvaluated int                   `json:"stage_evaluated"`
	CapApplied     *HealthCapInfo        `json:"cap_applied,omitempty"`
	Pillars        []HealthPillarSummary `json:"pillars"`
	Breakdown      []HealthCriterion     `json:"breakdown"`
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
	if lp.LeadID > 0 && tx != nil {
		baseTx := tx.Session(&gorm.Session{NewDB: true})
		isPostgres := tx.Dialector != nil && tx.Dialector.Name() == "postgres"

		// Always derive FirmID from the parent Lead so callers cannot spoof cross-tenant firm_id.
		var leadMeta struct {
			FirmID uint
		}
		res := baseTx.Table("leads").
			Select("firm_id").
			Where("id = ?", lp.LeadID).
			Scan(&leadMeta)
		if res.Error != nil && isPostgres {
			return res.Error
		}
		if res.Error == nil && res.RowsAffected > 0 {
			lp.FirmID = leadMeta.FirmID
		}

		if lp.DealNumber <= 0 {
			var lastDealNum int
			hasCounter := isPostgres || baseTx.Migrator().HasTable(&FirmDealCounter{})

			if isPostgres {
				if err := baseTx.Exec(
					"INSERT INTO firm_deal_counters (firm_id, last_deal_number) VALUES (?, 0) ON CONFLICT (firm_id) DO NOTHING",
					lp.FirmID,
				).Error; err != nil {
					return err
				}
				var locked struct {
					LastDealNumber int
				}
				if err := baseTx.Table("firm_deal_counters").
					Select("last_deal_number").
					Where("firm_id = ?", lp.FirmID).
					Clauses(clause.Locking{Strength: "UPDATE"}).
					Scan(&locked).Error; err != nil {
					return err
				}
				lastDealNum = locked.LastDealNumber
			} else if hasCounter {
				_ = baseTx.Table("firm_deal_counters").
					Select("COALESCE(last_deal_number, 0)").
					Where("firm_id = ?", lp.FirmID).
					Scan(&lastDealNum).Error
			}

			var maxExisting int
			if err := baseTx.Unscoped().Table("lead_products").
				Where("firm_id = ?", lp.FirmID).
				Select("COALESCE(MAX(deal_number), 0)").
				Scan(&maxExisting).Error; err != nil && isPostgres {
				return err
			}

			nextNum := lastDealNum
			if maxExisting > nextNum {
				nextNum = maxExisting
			}
			nextNum++
			lp.DealNumber = nextNum

			if isPostgres {
				if err := baseTx.Table("firm_deal_counters").
					Where("firm_id = ?", lp.FirmID).
					UpdateColumn("last_deal_number", nextNum).Error; err != nil {
					return err
				}
			} else if hasCounter {
				_ = baseTx.Exec(
					"INSERT INTO firm_deal_counters (firm_id, last_deal_number) VALUES (?, ?) ON CONFLICT (firm_id) DO UPDATE SET last_deal_number = excluded.last_deal_number",
					lp.FirmID, nextNum,
				).Error
			}
		}
	}
	return nil
}
