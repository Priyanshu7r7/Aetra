package service

import (
	"encoding/json"
	"exim-backend/internal/models"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// Terminal49Payload represents the JSON:API structure from T49
type Terminal49Payload struct {
	Data     T49Data       `json:"data"`
	Included []T49Included `json:"included"`
}

type T49Data struct {
	ID            string           `json:"id"`
	Type          string           `json:"type"`
	Attributes    T49Attributes    `json:"attributes"`
	Relationships T49Relationships `json:"relationships"`
}

type T49Attributes struct {
	Status           string `json:"status"`
	BlNumber         string `json:"bl_number"` // Top-level attribute for shipments
	ShippingLineName string `json:"shipping_line_name"`
	VesselName       string `json:"vessel_name"`
	VesselImo        string `json:"vessel_imo"` // Add IMO for AIS tracking
	PodEtaAt         string `json:"pod_eta_at"`
	Number           string `json:"number"` // For containers
	EquipmentLength  int    `json:"equipment_length"`
	EquipmentType    string `json:"equipment_type"`
	WeightInLbs      int    `json:"weight_in_lbs"`
	EventCode        string `json:"event_code"` // For events
	LocationName     string `json:"location_name"`
	CreatedAt        string `json:"created_at"`
}

type T49Relationships struct {
	Containers      *T49RelationData `json:"containers"`
	TransportEvents *T49RelationData `json:"transport_events"`
}

type T49RelationData struct {
	Data []T49ResourceIdentifier `json:"data"`
}

type T49ResourceIdentifier struct {
	ID   string `json:"id"`
	Type string `json:"type"`
}

type T49Included struct {
	ID            string           `json:"id"`
	Type          string           `json:"type"`
	Attributes    T49Attributes    `json:"attributes"`
	Relationships T49Relationships `json:"relationships"`
}

// ParsedShipment represents our unified extracted data
type ParsedShipment struct {
	ShipmentAttributes T49Attributes
	Containers         []ParsedContainer
}

type ParsedContainer struct {
	ID         string
	Attributes T49Attributes
	Events     []ParsedEvent
}

type ParsedEvent struct {
	ID         string
	Attributes T49Attributes
	Raw        []byte
}

// ParseTerminal49Payload extracts the relevant relations from a JSON:API payload
func ParseTerminal49Payload(raw []byte) (*ParsedShipment, error) {
	var payload Terminal49Payload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}

	result := &ParsedShipment{
		ShipmentAttributes: payload.Data.Attributes,
	}

	// Map of included items by ID
	includedMap := make(map[string]T49Included)
	for _, inc := range payload.Included {
		includedMap[inc.ID] = inc
	}

	// Extract containers
	if payload.Data.Relationships.Containers != nil {
		for _, cRef := range payload.Data.Relationships.Containers.Data {
			if containerInc, ok := includedMap[cRef.ID]; ok {
				pc := ParsedContainer{
					ID:         containerInc.ID,
					Attributes: containerInc.Attributes,
				}

				// Extract events for this container
				if containerInc.Relationships.TransportEvents != nil {
					for _, eRef := range containerInc.Relationships.TransportEvents.Data {
						if eventInc, ok := includedMap[eRef.ID]; ok {
							rawEvt, _ := json.Marshal(eventInc)
							pc.Events = append(pc.Events, ParsedEvent{
								ID:         eventInc.ID,
								Attributes: eventInc.Attributes,
								Raw:        rawEvt,
							})
						}
					}
				}
				result.Containers = append(result.Containers, pc)
			}
		}
	}

	return result, nil
}

// MapTerminal49EventCode translates the messy real-world codes into our 10 milestones
func MapTerminal49EventCode(code string) (string, string, bool) {
	switch code {
	case "empty_out":
		return "EMPTY_OUT", "Empty Container Picked Up", false
	case "gate_in_full":
		return "GATE_IN_POL", "Gated In at Origin Port", false
	case "vessel_departure":
		return "VESSEL_DEPARTED", "Vessel Departed (ATD)", false
	case "vessel_arrival":
		return "VESSEL_ARRIVED", "Vessel Arrived (ATA)", false
	case "discharge_full":
		return "DISCHARGED", "Container Discharged", false
	case "customs_release":
		return "CUSTOMS_CLEARED", "Customs Released", false
	case "gate_out_full":
		return "GATE_OUT_POD", "Gated Out at Destination", false
	case "empty_in":
		return "EMPTY_IN", "Empty Container Returned", false
	case "rollover":
		return "EXCEPTION", "Vessel Rollover Warning", true
	case "hold":
		return "EXCEPTION", "Customs / Terminal Hold", true
	default:
		// Default map everything else to OCEAN_TRANSIT or UNKNOWN
		return "OCEAN_TRANSIT", "In Transit", false
	}
}

// MapToDatabaseModels converts the parsed data into our GORM models
func MapToDatabaseModels(parsed *ParsedShipment, firmID uint, productID *uint, blNumber string) (*models.Shipment, []models.ShipmentContainer, []models.ShipmentEvent) {
	publicID := "shp_" + uuid.New().String()[:8]
	var eta *time.Time
	if parsed.ShipmentAttributes.PodEtaAt != "" {
		if parsedEta, err := time.Parse(time.RFC3339, parsed.ShipmentAttributes.PodEtaAt); err == nil {
			eta = &parsedEta
		}
	}

	shipment := &models.Shipment{
		PublicID:         publicID,
		FirmID:           firmID,
		ProductID:        productID,
		BlNumber:         blNumber,
		CarrierScac:      parsed.ShipmentAttributes.ShippingLineName,
		VesselName:       parsed.ShipmentAttributes.VesselName,
		VesselImo:        parsed.ShipmentAttributes.VesselImo,
		CurrentMilestone: parsed.ShipmentAttributes.Status,
		EstimatedArrival: eta,
		WebhookActive:    true,
	}

	var containers []models.ShipmentContainer
	var events []models.ShipmentEvent

	for _, pc := range parsed.Containers {
		container := models.ShipmentContainer{
			ContainerNo:      pc.Attributes.Number,
			ExternalID:       pc.ID,
			EquipmentType:    pc.Attributes.EquipmentType,
			EquipmentLength:  pc.Attributes.EquipmentLength,
			WeightLbs:        pc.Attributes.WeightInLbs,
			CurrentMilestone: pc.Attributes.Status,
		}
		containers = append(containers, container)

		for _, pe := range pc.Events {
			eventCode, eventLabel, isException := MapTerminal49EventCode(pe.Attributes.EventCode)
			
			occAt := time.Now() // default
			if pe.Attributes.CreatedAt != "" {
				if parsedAt, err := time.Parse(time.RFC3339, pe.Attributes.CreatedAt); err == nil {
					occAt = parsedAt
				}
			}

			event := models.ShipmentEvent{
				EventCode:   eventCode,
				EventLabel:  eventLabel,
				Location:    pe.Attributes.LocationName,
				IsException: isException,
				OccurredAt:  occAt,
				RawPayload:  datatypes.JSON(pe.Raw),
			}
			events = append(events, event)
		}
	}

	return shipment, containers, events
}
