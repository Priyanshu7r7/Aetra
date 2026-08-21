package service

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"math/rand"
	"net/http"
	"sync"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// ApiKeyManager implements a thread-safe circular queue (Round-Robin) for API keys
type ApiKeyManager struct {
	keys  []string
	index int
	mu    sync.Mutex
}

func NewApiKeyManager(keys []string) *ApiKeyManager {
	if len(keys) == 0 {
		// Fallback for development if no keys are provided yet
		keys = []string{"DEV_KEY_1", "DEV_KEY_2", "DEV_KEY_3"}
	}
	return &ApiKeyManager{
		keys:  keys,
		index: 0,
	}
}

func (m *ApiKeyManager) GetNextKey() string {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := m.keys[m.index]
	m.index = (m.index + 1) % len(m.keys) // Circular Queue logic
	return key
}

type ShipmentService interface {
	TrackShipment(firmID uint, productID *uint, blNumber string) (*models.Shipment, error)
	GetShipmentByID(shipmentID uint, firmID uint) (*models.Shipment, error)
	GetShipmentByPublicID(publicID string, firmID uint) (*models.Shipment, error)
	GetDealShipment(productID uint, firmID uint) (*models.Shipment, error)
	GetGlobalShipments(firmID uint) ([]models.Shipment, error)
	UpdateShipmentMMSI(publicID string, firmID uint, mmsi string) error
	UpdateTransportMode(publicID string, firmID uint, mode string) error
	GetTrackHistory(publicID string, firmID uint) ([][]float64, *string, error)
	// HandleWebhook(payload []byte) error // for future Terminal49 live webhook
}

type shipmentService struct {
	repo         repository.ShipmentRepository
	keyManager   *ApiKeyManager
	useSimulator bool
	aisStream    *AISStreamService
}

func NewShipmentService(repo repository.ShipmentRepository, keys []string, useSimulator bool, aisStream *AISStreamService) ShipmentService {
	return &shipmentService{
		repo:         repo,
		keyManager:   NewApiKeyManager(keys),
		useSimulator: useSimulator,
		aisStream:    aisStream,
	}
}

func (s *shipmentService) UpdateShipmentMMSI(publicID string, firmID uint, mmsi string) error {
	shipment, err := s.repo.GetShipmentByPublicID(publicID, firmID)
	if err != nil {
		return err
	}
	// We no longer need the app-level check since the DB guarantees it.

	err = s.repo.UpdateShipmentMMSI(shipment.ID, mmsi)
	if err == nil && s.aisStream != nil {
		s.aisStream.ReloadSubscriptions()
	}
	return err
}

func (s *shipmentService) UpdateTransportMode(publicID string, firmID uint, mode string) error {
	shipment, err := s.repo.GetShipmentByPublicID(publicID, firmID)
	if err != nil {
		return err
	}
	// We no longer need the app-level check since the DB guarantees it.

	err = s.repo.UpdateTransportMode(shipment.ID, mode)
	if err == nil && s.aisStream != nil {
		s.aisStream.ReloadSubscriptions()
	}
	return err
}

// ─── Terminal49 JSON:API Response Models ───
type T49TrackingResponse struct {
	Data struct {
		ID         string `json:"id"`
		Type       string `json:"type"`
		Attributes struct {
			Status           string `json:"status"`
			PodEtaAt         string `json:"pod_eta_at"`
			ShippingLineName string `json:"shipping_line_name"`
			PortOfLading     string `json:"pol_name"`
			PortOfDischarge  string `json:"pod_name"`
			VesselName       string `json:"vessel_name"`
		} `json:"attributes"`
	} `json:"data"`
}

func (s *shipmentService) GetShipmentByID(shipmentID uint, firmID uint) (*models.Shipment, error) {
	shipment, err := s.repo.GetShipmentByID(shipmentID, firmID)
	if err != nil {
		return nil, err
	}
	return shipment, nil
}

func (s *shipmentService) GetShipmentByPublicID(publicID string, firmID uint) (*models.Shipment, error) {
	shipment, err := s.repo.GetShipmentByPublicID(publicID, firmID)
	if err != nil {
		return nil, err
	}
	return shipment, nil
}

func (s *shipmentService) GetDealShipment(productID uint, firmID uint) (*models.Shipment, error) {
	shipment, err := s.repo.GetShipmentByProductID(productID)
	if err != nil {
		return nil, err
	}
	if shipment.FirmID != firmID {
		return nil, errors.New("unauthorized access to shipment")
	}
	return shipment, nil
}

func (s *shipmentService) GetGlobalShipments(firmID uint) ([]models.Shipment, error) {
	return s.repo.GetAllShipments(firmID)
}

func (s *shipmentService) TrackShipment(firmID uint, productID *uint, blNumber string) (*models.Shipment, error) {
	// 1. Check if we already have it in DB
	shipment, err := s.repo.GetShipmentByBL(firmID, blNumber)
	if err == nil {
		// Found it, return from our fast DB (₹0 cost)
		// If it's a new link to a Deal, update the productID
		if productID != nil && shipment.ProductID == nil {
			shipment.ProductID = productID
			s.repo.UpdateShipmentStatus(shipment)
		}
		return shipment, nil
	}

	// 2. If not found, simulate calling Terminal49 (The Simulator)
	
	// ---> NEW: Get the next available Terminal49 API key from our Thread-Safe Round-Robin Queue
	currentApiKey := s.keyManager.GetNextKey()
	log.Printf("[TERMINAL49 API] Using API Key: %s for tracking BL: %s", currentApiKey, blNumber)

	apiSuccess := false

	// Attempt real Terminal49 API call if Simulator is OFF
	if !s.useSimulator {
		log.Printf("[TERMINAL49 API] Executing LIVE HTTP request to api.terminal49.com")

		req, err := http.NewRequest("GET", "https://api.terminal49.com/v2/shipments?filter[bl_number]="+blNumber, nil)
		if err == nil {
			req.Header.Add("Authorization", "Token "+currentApiKey)
			req.Header.Add("Accept", "application/vnd.api+json")
			
			client := &http.Client{Timeout: 10 * time.Second}
			res, err := client.Do(req)
			if err == nil {
				defer res.Body.Close()
				if res.StatusCode == http.StatusOK {
					bodyBytes, err := io.ReadAll(res.Body)
					if err == nil {
						parsedPayload, err := ParseTerminal49Payload(bodyBytes)
						if err == nil && parsedPayload != nil {
							apiSuccess = true
							log.Printf("[TERMINAL49 API] SUCCESS! Parsed live JSON payload for %s", blNumber)
							
							shipment, containers, events := MapToDatabaseModels(parsedPayload, firmID, productID, blNumber)
							
							// Upsert into DB
							if err := s.repo.UpsertShipment(shipment); err == nil {
								dbShipment, _ := s.repo.GetShipmentByBL(firmID, blNumber)
								if dbShipment != nil {
									for _, c := range containers {
										c.ShipmentID = dbShipment.ID
										s.repo.UpsertContainer(&c)
									}
									for _, e := range events {
										e.ShipmentID = dbShipment.ID
										s.repo.UpsertEvent(&e)
									}
								}
							}
							
						} else {
							log.Printf("[TERMINAL49 API] JSON Parse Error: %v", err)
						}
					}
				} else {
					log.Printf("[TERMINAL49 API] HTTP %d returned by Terminal49", res.StatusCode)
				}
			} else {
				log.Printf("[TERMINAL49 API] HTTP Request Failed: %v", err)
			}
		}
	} else {
		log.Printf("[TERMINAL49 API] USE_SIMULATOR is true. Skipping live HTTP request.")
	}

	if apiSuccess {
		return s.repo.GetShipmentByBL(firmID, blNumber)
	}

	// Generate fake shipment (Simulator Fallback if API fails or Simulator is ON)
	log.Printf("[SIMULATOR] Generating dramatic UI fallback data for BL: %s", blNumber)
	publicID := "shp_" + uuid.New().String()[:8]
	lfd := time.Now().AddDate(0, 0, rand.Intn(10)+2) // 2 to 12 days in future
	now := time.Now()
	
	// Pre-generate container ID for simulator
	containerNo := "MSKU" + uuid.New().String()[:7]

	newShipment := &models.Shipment{
		PublicID:         publicID,
		FirmID:           firmID,
		ProductID:        productID,
		BlNumber:         blNumber,
		CarrierScac:      "MAEU", // Maersk
		VesselName:       "MSC ISABELLA",
		VesselMmsi:       "351347000",
		VoyageNumber:     "234W",
		CurrentMilestone: "OCEAN_TRANSIT", // In transit so Live Tracking field shows up
		LastFreeDay:      &lfd,
		CustomsStatus:    "CLEARED",
		EstimatedArrival: &now, 
		CurrentLat:       34.0522, 
		CurrentLng:       -118.2437,
		WebhookActive:    true,
	}

	if err := s.repo.CreateShipment(newShipment); err != nil {
		return nil, errors.New("failed to save shipment")
	}

	// Create a dummy container for the simulation
	container := &models.ShipmentContainer{
		ShipmentID:       newShipment.ID,
		ContainerNo:      containerNo,
		EquipmentType:    "40HC",
		CurrentMilestone: "OCEAN_TRANSIT",
	}
	s.repo.UpsertContainer(container)

	// 3. Generate fake history (all 10 milestones up to current)
	events := []struct {
		Code  string
		Label string
		Days  int
	}{
		{"EMPTY_OUT", "Empty Container Picked Up", -20},
		{"GATE_IN_POL", "Gated In (Shanghai)", -18},
		{"VESSEL_DEPARTED", "Vessel Departed (ATD)", -15},
		{"OCEAN_TRANSIT", "In Transit (Pacific Ocean)", -10},
		{"VESSEL_ARRIVED", "Vessel Arrived (Port of LA)", -4},
		{"DISCHARGED", "Container Discharged", -3},
		{"CUSTOMS_CLEARED", "Customs Released", -2},
		{"GATE_OUT_POD", "Gated Out (LA)", -1},
		{"EMPTY_IN", "Empty Container Returned", 0},
	}

	for _, e := range events {
		occAt := now.AddDate(0, 0, e.Days)
		raw, _ := json.Marshal(map[string]string{"simulated": "true", "event": e.Code})
		
		evt := &models.ShipmentEvent{
			ShipmentID:  newShipment.ID,
			ContainerID: &container.ID,
			EventCode:   e.Code,
			EventLabel:  e.Label,
			OccurredAt:  occAt,
			RawPayload:  datatypes.JSON(raw),
		}
		s.repo.AddShipmentEvent(evt)
	}

	// 4. Generate fake GPS Tracking Points for a beautiful map
	for i := 0; i <= 20; i++ {
		// Linearly interpolate between Shanghai and LA
		t := float64(i) / 20.0
		lat := 31.2304 + (34.0522 - 31.2304) * t
		lng := 121.4737 + (-118.2437 - 121.4737) * t
		
		_ = s.repo.AppendTrackPoint(newShipment.ID, []float64{lat, lng})
	}

	// Reload with events
	return s.repo.GetShipmentByBL(firmID, blNumber)
}

func (s *shipmentService) GetTrackHistory(publicID string, firmID uint) ([][]float64, *string, error) {
	shipment, err := s.repo.GetShipmentByPublicID(publicID, firmID)
	if err != nil {
		return nil, nil, err
	}
	// App-level check is technically redundant now, but harmless if kept, or we can just remove it.

	if shipment.TrackR2Key != nil {
		return nil, shipment.TrackR2Key, nil
	}

	points, err := s.repo.GetTrackHistory(shipment.ID)
	if err != nil {
		return nil, nil, err
	}
	return points, nil, nil
}
