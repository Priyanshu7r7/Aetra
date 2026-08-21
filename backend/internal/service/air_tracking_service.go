package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"gorm.io/gorm"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"
)

type AirTrackingService struct {
	apiKey       string
	repo         repository.ShipmentRepository
	db           *gorm.DB // needed to find air shipments
	ctx          context.Context
	cancel       context.CancelFunc
	useSimulator bool
}

func NewAirTrackingService(apiKey string, repo repository.ShipmentRepository, db *gorm.DB, useSimulator bool) *AirTrackingService {
	ctx, cancel := context.WithCancel(context.Background())
	return &AirTrackingService{
		apiKey:       apiKey,
		repo:         repo,
		db:           db,
		ctx:          ctx,
		cancel:       cancel,
		useSimulator: useSimulator,
	}
}

func (s *AirTrackingService) Start() {
	log.Println("[AirTracking] Starting worker...")
	go s.runWorker()
}

func (s *AirTrackingService) Stop() {
	log.Println("[AirTracking] Stopping worker...")
	s.cancel()
}

func (s *AirTrackingService) runWorker() {
	ticker := time.NewTicker(30 * time.Second) // Poll every 30 seconds for MVP
	defer ticker.Stop()

	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.pollFlights()
		}
	}
}

// AirLabs Response
type AirLabsResponse struct {
	Response []struct {
		Lat float64 `json:"lat"`
		Lng float64 `json:"lng"`
	} `json:"response"`
}

func (s *AirTrackingService) pollFlights() {
	var activeFlights []models.Shipment
	if err := s.db.Where("transport_mode = 'AIR' AND vessel_mmsi != ''").Find(&activeFlights).Error; err != nil {
		log.Printf("[AirTracking] Error fetching active flights: %v", err)
		return
	}

	for _, shipment := range activeFlights {
		flightNo := shipment.VesselMmsi // Used for flight number in AIR mode

		var lat, lng float64
		apiSuccess := false

		if !s.useSimulator && s.apiKey != "" {
			req, _ := http.NewRequest("GET", fmt.Sprintf("https://airlabs.co/api/v9/flights?api_key=%s&flight_iata=%s", s.apiKey, flightNo), nil)

			client := &http.Client{Timeout: 10 * time.Second}
			res, err := client.Do(req)
			if err == nil && res.StatusCode == http.StatusOK {
				bodyBytes, _ := io.ReadAll(res.Body)
				var airLabsRes AirLabsResponse
				if err := json.Unmarshal(bodyBytes, &airLabsRes); err == nil && len(airLabsRes.Response) > 0 {
					// Assume first flight in response is current
					lat = airLabsRes.Response[0].Lat
					lng = airLabsRes.Response[0].Lng
					if lat != 0 && lng != 0 {
						apiSuccess = true
					}
				}
				res.Body.Close()
			}
		}

		if !apiSuccess {
			// Simulator: just increment coordinates slightly to simulate movement
			lat = shipment.CurrentLat + 0.1
			lng = shipment.CurrentLng + 0.1
			if shipment.CurrentLat == 0 {
				lat = 25.2532 // Dubai
				lng = 55.3657 
			}
		}

		// Update DB
		s.repo.UpdateShipmentLocationByMMSI(flightNo, lat, lng)
		s.repo.AppendTrackPointByMMSI(flightNo, []float64{lat, lng})
		log.Printf("[AirTracking] Updated flight %s to %f, %f", flightNo, lat, lng)
	}
}
