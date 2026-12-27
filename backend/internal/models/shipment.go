package models

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// Shipment represents a tracked Bill of Lading (Ocean)
type Shipment struct {
	ID        uint   `gorm:"primaryKey" json:"id"`
	PublicID  string `gorm:"uniqueIndex;type:varchar(32)" json:"public_id"`
	FirmID    uint   `gorm:"not null;uniqueIndex:idx_shipments_firm_bl" json:"firm_id"`
	ProductID *uint  `gorm:"index" json:"product_id"`
	ShipmentSeq  int    `gorm:"not null;default:1" json:"shipment_seq"`
	ShipmentCode string `gorm:"type:varchar(8);not null;default:'A'" json:"shipment_code"`
	ShipmentQty float64 `gorm:"type:decimal(12,3)" json:"shipment_qty"`

	TransportMode string `gorm:"type:varchar(50);default:'OCEAN'" json:"transport_mode"`

	// Core Identifiers
	BlNumber     string `gorm:"type:varchar(50)" json:"bl_awb_number"` // Note JSON mapping is bl_awb_number to match frontend form!
	CarrierScac  string `gorm:"type:varchar(10)" json:"carrier_scac"`
	VesselName   string `gorm:"type:varchar(200)" json:"vessel_name"`
	VesselImo    string `gorm:"type:varchar(50)" json:"vessel_imo"`
	VesselMmsi   string `gorm:"type:varchar(50)" json:"vessel_mmsi"`
	VoyageNumber string `gorm:"type:varchar(50)" json:"voyage_number"`

	PurchaseOrderRef   string `gorm:"type:varchar(100)" json:"purchase_order_ref"`
	VGMMethod          string `gorm:"type:varchar(50)" json:"vgm_method"`
	NotifyPartyName    string `gorm:"type:varchar(255)" json:"notify_party_name"`
	NotifyPartyAddress string `gorm:"type:text" json:"notify_party_address"`
	AlsoNotifyName     string `gorm:"type:varchar(255)" json:"also_notify_name"`
	AlsoNotifyAddress  string `gorm:"type:text" json:"also_notify_address"`
	BankName           string `gorm:"type:varchar(255)" json:"bank_name"`

	// Dangerous Goods (IMDG / IATA Declaration)
	IsHazardous          bool   `gorm:"default:false" json:"is_hazardous"`
	UnNumber             string `gorm:"type:varchar(30)" json:"un_number"`
	ImdgClass            string `gorm:"type:varchar(50)" json:"imdg_class"`
	PackingGroup         string `gorm:"type:varchar(20)" json:"packing_group"`
	DgProperShippingName string `gorm:"type:varchar(255)" json:"dg_proper_shipping_name"`
	DgEmergencyContact   string `gorm:"type:varchar(100)" json:"dg_emergency_contact"`

	// Logistics Execution Fields
	PortOfLoading    string         `gorm:"type:varchar(200)" json:"port_of_loading"`
	PortOfDischarge  string         `gorm:"type:varchar(200)" json:"port_of_discharge"`
	GrossWeight      float64        `gorm:"type:decimal(12,3)" json:"gross_weight"`
	NetWeight        float64        `gorm:"type:decimal(12,3)" json:"net_weight"`
	WeightUnit       string         `gorm:"type:varchar(10)" json:"weight_unit"`
	TotalPackages    int            `json:"total_packages"`
	PackageType       string         `gorm:"type:varchar(100)" json:"package_type"`
	ShippingMarks     string         `gorm:"type:text" json:"shipping_marks"`
	TraceabilityMode  string         `gorm:"type:varchar(24);default:'NONE'" json:"traceability_mode"`
	TraceabilityRef   string         `gorm:"type:varchar(500)" json:"traceability_ref"`
	TraceabilityMeta  datatypes.JSON `gorm:"type:jsonb" json:"traceability_meta"`
	Cbm               float64        `gorm:"type:decimal(10,3)" json:"cbm"`
	DimensionsCm     string         `gorm:"type:varchar(100)" json:"dimensions_cm"`
	ContainerType    string         `gorm:"type:varchar(50)" json:"container_type"`
	ContainersData   datatypes.JSON `gorm:"type:jsonb" json:"containers_data"`

	// Current Status (Aggregated for the BL)
	CurrentMilestone string     `gorm:"type:varchar(50);default:'GATE_IN_POL'" json:"current_milestone"`
	LastFreeDay      *time.Time `gorm:"type:date;index" json:"last_free_day"`
	CustomsStatus    string     `gorm:"type:varchar(50);default:'PENDING'" json:"customs_status"`
	EstimatedArrival *time.Time `json:"estimated_arrival"`

	// Map Tracking Data (Last known position of the vessel)
	CurrentLat float64 `gorm:"type:decimal(10,6)" json:"current_lat"`
	CurrentLng float64 `gorm:"type:decimal(10,6)" json:"current_lng"`

	// Track History (Hot/Cold Tiering)
	TrackR2Key *string `gorm:"type:varchar(255)" json:"track_r2_key"`

	// API Integration Data
	ExternalShipmentID string     `gorm:"type:varchar(100)" json:"external_shipment_id"`
	WebhookActive      bool       `gorm:"default:false" json:"webhook_active"`
	LastSyncedAt       *time.Time `json:"last_synced_at"`

	// Relations
	Containers []ShipmentContainer `gorm:"foreignKey:ShipmentID" json:"containers"`
	Events     []ShipmentEvent     `gorm:"foreignKey:ShipmentID" json:"events"`
	LineItems  []ShipmentLineItem  `gorm:"foreignKey:ShipmentID" json:"line_items"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ShipmentLineItem represents a physically allocated line item linked to the master deal
type ShipmentLineItem struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	ShipmentID  uint      `gorm:"not null;index" json:"shipment_id"`
	ProductID   uint      `gorm:"not null" json:"product_id"`
	ContainerNo string    `gorm:"type:varchar(50)" json:"container_no"`
	Description   string    `gorm:"type:varchar(255)" json:"description"`
	HsCode        string    `gorm:"type:varchar(50)" json:"hs_code"`
	ShippingMarks string    `gorm:"type:varchar(255)" json:"shipping_marks"`
	Quantity      float64   `gorm:"type:decimal(12,3)" json:"quantity"`
	Unit          string    `gorm:"type:varchar(50)" json:"unit"`
	GrossWeight   float64   `gorm:"type:decimal(12,3)" json:"gross_weight"`
	NetWeight     float64   `gorm:"type:decimal(12,3)" json:"net_weight"`
	TotalPkgs     int       `json:"pkgs"`
	PackageType   string    `gorm:"type:varchar(100)" json:"pkg_type"`
	UnitsPerPkg   float64   `json:"units_per_pkg"`
	Cbm           float64   `gorm:"type:decimal(10,3)" json:"cbm"`
	Dimensions    string    `gorm:"type:varchar(100)" json:"dimensions"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// ShipmentContainer represents a physical container within a BL
type ShipmentContainer struct {
	ID               uint      `gorm:"primaryKey" json:"id"`
	ShipmentID       uint      `gorm:"not null;uniqueIndex:idx_container_shipment" json:"shipment_id"`
	ContainerNo      string    `gorm:"type:varchar(50);not null;uniqueIndex:idx_container_shipment" json:"container_no"`
	ExternalID       string    `gorm:"type:varchar(100)" json:"external_id"`
	EquipmentType    string    `gorm:"type:varchar(50)" json:"equipment_type"`
	EquipmentLength  int       `json:"equipment_length"`
	WeightLbs        int       `json:"weight_lbs"`
	CurrentMilestone string    `gorm:"type:varchar(50)" json:"current_milestone"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// ShipmentEvent represents a single append-only milestone in the journey
type ShipmentEvent struct {
	ID          uint           `gorm:"primaryKey" json:"id"`
	ShipmentID  uint           `gorm:"not null;index:idx_events_shipment_time" json:"shipment_id"`
	ContainerID *uint          `gorm:"index" json:"container_id"` // Nullable: some events are at the BL/Vessel level
	EventCode   string         `gorm:"type:varchar(50);not null" json:"event_code"`
	EventLabel  string         `gorm:"type:varchar(200);not null" json:"event_label"`
	Location    string         `gorm:"type:varchar(300)" json:"location"`
	IsException bool           `gorm:"default:false" json:"is_exception"` // True for rollovers, holds, etc.
	OccurredAt  time.Time      `gorm:"not null;index:idx_events_shipment_time" json:"occurred_at"`
	RawPayload  datatypes.JSON `gorm:"type:jsonb" json:"raw_payload"`
	CreatedAt   time.Time      `json:"created_at"`
}

// ShipmentTrackPoint represents a single GPS ping for a vessel (Normalized for 10k scale)
type ShipmentTrackPoint struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	ShipmentID uint      `gorm:"not null;index:idx_track_shipment_time" json:"shipment_id"`
	Lat        float64   `gorm:"type:decimal(10,6);not null" json:"lat"`
	Lng        float64   `gorm:"type:decimal(10,6);not null" json:"lng"`
	CreatedAt time.Time `gorm:"not null;index:idx_track_shipment_time" json:"created_at"`
}

// FormatShipmentCode formats 1-based sequence into A, B, ... Z, AA, AB...
func FormatShipmentCode(seq int) string {
	if seq <= 0 {
		return "A"
	}
	res := ""
	for seq > 0 {
		rem := (seq - 1) % 26
		res = string(rune('A'+rem)) + res
		seq = (seq - 1) / 26
	}
	return res
}

// BeforeCreate generates a secure random 32-character hex token for PublicID and ensures shipment sequence
func (s *Shipment) BeforeCreate(tx *gorm.DB) error {
	if s.PublicID == "" {
		bytes := make([]byte, 12)
		if _, err := rand.Read(bytes); err == nil {
			s.PublicID = "ship_" + hex.EncodeToString(bytes)
		}
	}
	if s.ShipmentSeq <= 0 {
		if s.ProductID != nil && tx != nil {
			var maxSeq int
			row := tx.Session(&gorm.Session{NewDB: true}).Table("shipments").
				Where("product_id = ?", *s.ProductID).
				Select("COALESCE(MAX(shipment_seq), 0)").
				Row()
			_ = row.Scan(&maxSeq)
			s.ShipmentSeq = maxSeq + 1
		} else {
			s.ShipmentSeq = 1
		}
	}
	if s.ShipmentCode == "" {
		s.ShipmentCode = FormatShipmentCode(s.ShipmentSeq)
	}
	return nil
}
