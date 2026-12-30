package dto

import (
	"time"

	"exim-backend/internal/models"
)

// ShipmentDTO is the secure presentation model for a Shipment.
// It excludes the internal FirmID, internal ID, TrackR2Key (AWS/GCP bucket references), and Webhook statuses.
type ShipmentDTO struct {
	PublicID           string     `json:"public_id"`
	ProductID          *uint      `json:"product_id"`
	TransportMode      string     `json:"transport_mode"`
	BlNumber           string     `json:"bl_number"`
	CarrierScac        string     `json:"carrier_scac"`
	VesselName         string     `json:"vessel_name"`
	VesselImo          string     `json:"vessel_imo"`
	VesselMmsi         string     `json:"vessel_mmsi"`
	VoyageNumber       string     `json:"voyage_number"`
	CurrentMilestone   string     `json:"current_milestone"`
	LastFreeDay        *time.Time `json:"last_free_day"`
	CustomsStatus      string     `json:"customs_status"`
	EstimatedArrival   *time.Time `json:"estimated_arrival"`
	CurrentLat         float64    `json:"current_lat"`
	CurrentLng         float64    `json:"current_lng"`
	ExternalShipmentID string     `json:"external_shipment_id"`
	LastSyncedAt       *time.Time `json:"last_synced_at"`

	// Deal & Lead Enrichment (for Dashboard / navigation links)
	ProductName     string `json:"product_name,omitempty"`
	ProductPublicID string `json:"product_public_id,omitempty"`
	LeadID          uint   `json:"lead_id,omitempty"`
	LeadPublicID    string `json:"lead_public_id,omitempty"`

	// Logistics Fields
	NotifyPartyName    string      `json:"notify_party_name"`
	NotifyPartyAddress string      `json:"notify_party_address"`
	AlsoNotifyName     string      `json:"also_notify_name"`
	AlsoNotifyAddress  string      `json:"also_notify_address"`
	BankName           string      `json:"bank_name"`
	IsHazardous        bool        `json:"is_hazardous"`
	UnNumber           string      `json:"un_number"`
	ImdgClass          string      `json:"imdg_class"`
	PackingGroup       string      `json:"packing_group"`
	DgProperShippingName string    `json:"dg_proper_shipping_name"`
	DgEmergencyContact string      `json:"dg_emergency_contact"`
	PortOfLoading    string      `json:"port_of_loading"`
	PortOfDischarge  string      `json:"port_of_discharge"`
	GrossWeight      float64     `json:"gross_weight"`
	NetWeight        float64     `json:"net_weight"`
	WeightUnit       string      `json:"weight_unit"`
	TotalPackages    int         `json:"total_packages"`
	PackageType      string      `json:"package_type"`
	ShippingMarks    string      `json:"shipping_marks"`
	Cbm              float64     `json:"cbm"`
	DimensionsCm     string      `json:"dimensions_cm"`
	ContainerType    string      `json:"container_type"`
	ContainersData   interface{} `json:"containers_data"`
	LineItems        []models.ShipmentLineItem `json:"line_items"`

	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`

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
		PortOfLoading:      s.PortOfLoading,
		NotifyPartyName:    s.NotifyPartyName,
		NotifyPartyAddress: s.NotifyPartyAddress,
		AlsoNotifyName:     s.AlsoNotifyName,
		AlsoNotifyAddress:  s.AlsoNotifyAddress,
		BankName:           s.BankName,
		IsHazardous:        s.IsHazardous,
		UnNumber:           s.UnNumber,
		ImdgClass:          s.ImdgClass,
		PackingGroup:       s.PackingGroup,
		DgProperShippingName: s.DgProperShippingName,
		DgEmergencyContact: s.DgEmergencyContact,
		PortOfDischarge:    s.PortOfDischarge,
		GrossWeight:        s.GrossWeight,
		NetWeight:          s.NetWeight,
		WeightUnit:         s.WeightUnit,
		TotalPackages:      s.TotalPackages,
		PackageType:        s.PackageType,
		ShippingMarks:      s.ShippingMarks,
		Cbm:                s.Cbm,
		DimensionsCm:       s.DimensionsCm,
		ContainerType:      s.ContainerType,
		ContainersData:     s.ContainersData,
		LineItems:          s.LineItems,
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
