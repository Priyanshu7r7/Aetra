package dto

import (
	"time"

	"exim-backend/internal/models"
)

// ShipmentDTO is the secure presentation model for a Shipment.
// It excludes the internal FirmID, internal ID, TrackR2Key (AWS/GCP bucket references), and Webhook statuses.
type ShipmentDTO struct {
	PublicID         string     `json:"public_id"`
	ProductID        *uint      `json:"product_id"`
	TransportMode    string     `json:"transport_mode"`
	BlNumber         string     `json:"bl_number"`
	CarrierScac      string     `json:"carrier_scac"`
	VesselName       string     `json:"vessel_name"`
	VesselImo        string     `json:"vessel_imo"`
	VesselMmsi       string     `json:"vessel_mmsi"`
	VoyageNumber     string     `json:"voyage_number"`
	CurrentMilestone string     `json:"current_milestone"`
	LastFreeDay      *time.Time `json:"last_free_day"`
	CustomsStatus    string     `json:"customs_status"`
	EstimatedArrival *time.Time `json:"estimated_arrival"`
	CurrentLat       float64    `json:"current_lat"`
	CurrentLng       float64    `json:"current_lng"`
	ExternalShipmentID string   `json:"external_shipment_id"`
	LastSyncedAt     *time.Time `json:"last_synced_at"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`

	Containers []models.ShipmentContainer `json:"containers,omitempty"`
	Events     []models.ShipmentEvent     `json:"events,omitempty"`
}

// ToShipmentDTO maps a database Shipment to a secure DTO.
func ToShipmentDTO(s *models.Shipment) ShipmentDTO {
	if s == nil {
		return ShipmentDTO{}
	}
	return ShipmentDTO{
		PublicID:           s.PublicID,
		ProductID:          s.ProductID,
		TransportMode:      s.TransportMode,
		BlNumber:           s.BlNumber,
		CarrierScac:        s.CarrierScac,
		VesselName:         s.VesselName,
		VesselImo:          s.VesselImo,
		VesselMmsi:         s.VesselMmsi,
		VoyageNumber:       s.VoyageNumber,
		CurrentMilestone:   s.CurrentMilestone,
		LastFreeDay:        s.LastFreeDay,
		CustomsStatus:      s.CustomsStatus,
		EstimatedArrival:   s.EstimatedArrival,
		CurrentLat:         s.CurrentLat,
		CurrentLng:         s.CurrentLng,
		ExternalShipmentID: s.ExternalShipmentID,
		LastSyncedAt:       s.LastSyncedAt,
		CreatedAt:          s.CreatedAt,
		UpdatedAt:          s.UpdatedAt,
		Containers:         s.Containers,
		Events:             s.Events,
	}
}

// ToShipmentDTOs maps a slice of database Shipments to a slice of secure DTOs.
func ToShipmentDTOs(shipments []models.Shipment) []ShipmentDTO {
	dtos := make([]ShipmentDTO, len(shipments))
	for i, s := range shipments {
		dtos[i] = ToShipmentDTO(&s)
	}
	return dtos
}
