package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/url"
	"sync"
	"time"

	"exim-backend/internal/repository"
	"github.com/gorilla/websocket"
)

// haversine formula to calculate distance between two coordinates in km
func haversine(lat1, lon1, lat2, lon2 float64) float64 {
	const R = 6371.0 // Earth radius in km
	dLat := (lat2 - lat1) * math.Pi / 180.0
	dLon := (lon2 - lon1) * math.Pi / 180.0

	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*math.Pi/180.0)*math.Cos(lat2*math.Pi/180.0)*
			math.Sin(dLon/2)*math.Sin(dLon/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))

	return R * c
}

type vesselTrackState struct {
	LastLat     float64
	LastLng     float64
	LastSavedAt time.Time
}

type AISStreamService struct {
	apiKey     string
	repo       repository.ShipmentRepository
	ctx        context.Context
	cancel     context.CancelFunc
	mu         sync.Mutex
	conn       *websocket.Conn
	mmsiCache  map[string]bool
	trackCache map[string]*vesselTrackState
	r2         *R2Service
}

// AISStreamSubscription represents the subscription payload
type AISStreamSubscription struct {
	APIKey          string       `json:"APIKey"`
	BoundingBoxes   [][][]float64 `json:"BoundingBoxes"`
	FiltersShipMMSI []string     `json:"FiltersShipMMSI"`
}

// AISStreamMessage represents the incoming WebSocket message
type AISStreamMessage struct {
	MessageType string `json:"MessageType"`
	MetaData    struct {
		MMSI      int     `json:"MMSI"`
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	} `json:"MetaData"`
	Message struct {
		PositionReport struct {
			Latitude  float64 `json:"Latitude"`
			Longitude float64 `json:"Longitude"`
		} `json:"PositionReport"`
	} `json:"Message"`
}

func NewAISStreamService(apiKey string, repo repository.ShipmentRepository, r2 *R2Service) *AISStreamService {
	ctx, cancel := context.WithCancel(context.Background())
	return &AISStreamService{
		apiKey:     apiKey,
		repo:       repo,
		ctx:        ctx,
		cancel:     cancel,
		mmsiCache:  make(map[string]bool),
		trackCache: make(map[string]*vesselTrackState),
		r2:         r2,
	}
}

func (s *AISStreamService) Start() {
	if s.apiKey == "" {
		log.Println("[AISStream] API Key is missing. Disabling live tracking worker.")
	} else {
		log.Println("[AISStream] Starting worker...")
		go s.runWorker()
	}
	
	// Start Archival Cron regardless of API key (R2 handles archival)
	log.Println("[ArchivalCron] Starting background archival worker...")
	go s.StartArchivalCron()
}

func (s *AISStreamService) Stop() {
	log.Println("[AISStream] Stopping worker...")
	s.cancel()
}

// ReloadSubscriptions tells the worker to fetch latest MMSIs from DB and resubscribe if changed.
func (s *AISStreamService) ReloadSubscriptions() {
	if s.conn == nil {
		return // Connection not established yet, or worker is dead
	}
	
	mmsis, err := s.repo.GetActiveMMSIs()
	if err != nil {
		log.Printf("[AISStream] Error loading MMSIs: %v", err)
		return
	}

	// Check if we actually need to resubscribe (compare with cache)
	changed := false
	s.mu.Lock()
	if len(mmsis) != len(s.mmsiCache) {
		changed = true
	} else {
		for _, m := range mmsis {
			if !s.mmsiCache[m] {
				changed = true
				break
			}
		}
	}
	s.mu.Unlock()

	if !changed {
		return // No new MMSIs
	}

	s.sendSubscription(mmsis)
}

func (s *AISStreamService) runWorker() {
	u := url.URL{Scheme: "wss", Host: "stream.aisstream.io", Path: "/v0/stream"}

	for {
		select {
		case <-s.ctx.Done():
			return
		default:
			log.Printf("[AISStream] Connecting to %s", u.String())
			conn, _, err := websocket.DefaultDialer.Dial(u.String(), nil)
			if err != nil {
				log.Printf("[AISStream] Dial error: %v. Retrying in 10s...", err)
				time.Sleep(10 * time.Second)
				continue
			}

			s.mu.Lock()
			s.conn = conn
			s.mu.Unlock()

			// Initial subscription
			mmsis, _ := s.repo.GetActiveMMSIs()
			s.sendSubscription(mmsis)

			s.readLoop(conn)

			s.mu.Lock()
			s.conn.Close()
			s.conn = nil
			s.mu.Unlock()

			log.Println("[AISStream] Connection closed. Reconnecting in 5s...")
			time.Sleep(5 * time.Second)
		}
	}
}

func (s *AISStreamService) sendSubscription(mmsis []string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.conn == nil {
		return
	}

	// Bounding box for the whole world
	bbox := [][][]float64{{{-90.0, -180.0}, {90.0, 180.0}}}
	
	// If no MMSIs, we must provide empty array to not get everything
	filters := mmsis
	if len(filters) == 0 {
		filters = []string{"999999999"} // Fake MMSI so we don't get flooded with the whole world
	}

	sub := AISStreamSubscription{
		APIKey:          s.apiKey,
		BoundingBoxes:   bbox,
		FiltersShipMMSI: filters,
	}

	log.Printf("[AISStream] Subscribing to %d active MMSIs", len(mmsis))
	if err := s.conn.WriteJSON(sub); err != nil {
		log.Printf("[AISStream] Error sending subscription: %v", err)
	} else {
		// Update cache
		s.mmsiCache = make(map[string]bool)
		for _, m := range mmsis {
			s.mmsiCache[m] = true
		}
	}
}

func (s *AISStreamService) readLoop(conn *websocket.Conn) {
	for {
		_, message, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("[AISStream] Unexpected close error: %v", err)
			}
			break
		}

		var msg AISStreamMessage
		if err := json.Unmarshal(message, &msg); err != nil {
			log.Printf("[AISStream] JSON parse error: %v", err)
			continue
		}

		if msg.MessageType == "PositionReport" {
			lat := msg.Message.PositionReport.Latitude
			lng := msg.Message.PositionReport.Longitude
			mmsi := fmt.Sprintf("%d", msg.MetaData.MMSI)
			
			if mmsi == "0" || mmsi == "999999999" {
				continue
			}

			// Guard against invalid 0,0 coordinates
			if lat == 0 && lng == 0 {
				continue
			}
			
			log.Printf("🚢 [LIVE PING RECEIVED] MMSI: %s | Lat: %.4f, Lng: %.4f", mmsi, lat, lng)

			// Update current location in DB always
			if err := s.repo.UpdateShipmentLocationByMMSI(mmsi, lat, lng); err != nil {
				log.Printf("[AISStream] Error updating DB for MMSI %s: %v", mmsi, err)
			}

			// Downsampling (Hot Tier JSONB Append)
			s.mu.Lock()
			state, exists := s.trackCache[mmsi]
			if !exists {
				state = &vesselTrackState{
					LastLat:     lat,
					LastLng:     lng,
					LastSavedAt: time.Now(),
				}
				s.trackCache[mmsi] = state
				// First point, save it
				s.repo.AppendTrackPointByMMSI(mmsi, []float64{lat, lng})
			} else {
				dist := haversine(state.LastLat, state.LastLng, lat, lng)
				timeDiff := time.Since(state.LastSavedAt)

				if dist > 3.0 || timeDiff.Hours() >= 1.0 {
					state.LastLat = lat
					state.LastLng = lng
					state.LastSavedAt = time.Now()
					s.repo.AppendTrackPointByMMSI(mmsi, []float64{lat, lng})
				}
			}
			s.mu.Unlock()
		}
	}
}

// ArchiveTrack is called when a shipment reaches a terminal state (e.g., EMPTY_IN, DISCHARGED)
func (s *AISStreamService) ArchiveTrack(shipmentID uint, blNumber string) {
	if s.r2 == nil {
		log.Printf("[AISStream] R2 Service not configured, skipping archive for %s", blNumber)
		return
	}

	track, err := s.repo.GetTrackHistory(shipmentID)
	if err != nil {
		log.Printf("[AISStream] Failed to fetch track history for %s: %v", blNumber, err)
		return
	}
	
	if len(track) == 0 {
		return // Nothing to archive
	}

	key, err := s.r2.UploadTrack(blNumber, track)
	if err != nil { 
		log.Printf("[AISStream] R2 Upload failed for %s: %v", blNumber, err)
		return 
	}
	
	if err := s.repo.ClearTrackHistory(shipmentID, key); err != nil {
		log.Printf("[AISStream] Failed to clear DB track history for %s: %v", blNumber, err)
		return
	}
	
	log.Printf("[AISStream] Successfully archived track for %s to R2 -> %s", blNumber, key)
}

// StartArchivalCron runs once a day to clean up old tracking data
func (s *AISStreamService) StartArchivalCron() {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.runArchivalJob()
		}
	}
}

func (s *AISStreamService) runArchivalJob() {
	log.Println("[ArchivalCron] Running daily track archival job...")
	
	// Find shipments in terminal states older than 7 days
	shipments, err := s.repo.GetShipmentsForArchival(7)
	if err != nil {
		log.Printf("[ArchivalCron] Error finding shipments: %v", err)
		return
	}
	
	if len(shipments) == 0 {
		log.Println("[ArchivalCron] No shipments require archival today.")
		return
	}
	
	for _, shipment := range shipments {
		s.ArchiveTrack(shipment.ID, shipment.BlNumber)
		// Small delay to prevent hammering R2
		time.Sleep(500 * time.Millisecond)
	}
	
	log.Printf("[ArchivalCron] Finished archiving %d shipments.", len(shipments))
}
