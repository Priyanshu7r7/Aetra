package models

import (
	"time"

	"gorm.io/datatypes"
)

// Shipment represents a tracked Bill of Lading (Ocean)
type Shipment struct {
	ID        uint   `gorm:"primaryKey" json:"id"`
	PublicID  string `gorm:"uniqueIndex;type:varchar(32)" json:"public_id"`
	FirmID    uint   `gorm:"not null;uniqueIndex:idx_shipments_firm_bl" json:"firm_id"`
	ProductID *uint  `gorm:"index" json:"product_id"`
	
	TransportMode string `gorm:"type:varchar(20);default:'OCEAN'" json:"transport_mode"`

	// Core Identifiers
	BlNumber     string `gorm:"type:varchar(50);not null;uniqueIndex:idx_shipments_firm_bl" json:"bl_number"`
	CarrierScac  string `gorm:"type:varchar(10)" json:"carrier_scac"`
	VesselName   string `gorm:"type:varchar(200)" json:"vessel_name"`
	VesselImo    string `gorm:"type:varchar(50)" json:"vessel_imo"`
	VesselMmsi   string `gorm:"type:varchar(50)" json:"vessel_mmsi"`
	VoyageNumber string `gorm:"type:varchar(50)" json:"voyage_number"`

	// Current Status (Aggregated for the BL)
	CurrentMilestone string     `gorm:"type:varchar(50);default:'GATE_IN_POL'" json:"current_milestone"`
	LastFreeDay      *time.Time `gorm:"type:date;index" json:"last_free_day"`
	CustomsStatus    string     `gorm:"type:varchar(50);default:'PENDING'" json:"customs_status"`
	EstimatedArrival *time.Time `json:"estimated_arrival"`

	// Map Tracking Data (Last known position of the vessel)
	CurrentLat float64 `gorm:"type:decimal(10,6)" json:"current_lat"`
	CurrentLng float64 `gorm:"type:decimal(10,6)" json:"current_lng"`
	
	// Track History (Hot/Cold Tiering)
	TrackR2Key   *string        `gorm:"type:varchar(255)" json:"track_r2_key"`

	// API Integration Data
	ExternalShipmentID string     `gorm:"type:varchar(100)" json:"external_shipment_id"`
	WebhookActive      bool       `gorm:"default:false" json:"webhook_active"`
	LastSyncedAt       *time.Time `json:"last_synced_at"`

	// Relations
	Containers []ShipmentContainer `gorm:"foreignKey:ShipmentID" json:"containers"`
	Events     []ShipmentEvent     `gorm:"foreignKey:ShipmentID" json:"events"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ShipmentContainer represents a physical container within a BL
type ShipmentContainer struct {
	ID                 uint      `gorm:"primaryKey" json:"id"`
	ShipmentID         uint      `gorm:"not null;uniqueIndex:idx_container_shipment" json:"shipment_id"`
	ContainerNo        string    `gorm:"type:varchar(50);not null;uniqueIndex:idx_container_shipment" json:"container_no"`
	ExternalID         string    `gorm:"type:varchar(100)" json:"external_id"`
	EquipmentType      string    `gorm:"type:varchar(50)" json:"equipment_type"`
	EquipmentLength    int       `json:"equipment_length"`
	WeightLbs          int       `json:"weight_lbs"`
	CurrentMilestone   string    `gorm:"type:varchar(50)" json:"current_milestone"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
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
	CreatedAt  time.Time `gorm:"not null;index:idx_track_shipment_time" json:"created_at"`
}
