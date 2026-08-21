package service

import (
	"log"
	"time"

	"exim-backend/internal/repository"
)

type ArchivalService struct {
	repo      repository.ShipmentRepository
	r2Service *R2Service
}

func NewArchivalService(repo repository.ShipmentRepository, r2Service *R2Service) *ArchivalService {
	return &ArchivalService{
		repo:      repo,
		r2Service: r2Service,
	}
}

// StartArchivalCron begins the background archival sweep every 24 hours.
func (s *ArchivalService) StartArchivalCron() {
	go func() {
		// Run once on startup (optional, good for testing/cleaning up backlogs)
		s.RunArchival()

		// Then run every 24 hours
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()

		for range ticker.C {
			s.RunArchival()
		}
	}()
}

// RunArchival performs a single sweep to find and archive 7-day-old shipments.
func (s *ArchivalService) RunArchival() {
	if s.r2Service == nil || s.r2Service.client == nil {
		log.Println("[Archival] R2 Service not configured or in local mode. Skipping GPS archival sweep.")
		return
	}

	log.Println("[Archival] Starting daily sweep for 7-day-old completed shipments...")

	// Fetch shipments that hit terminal milestones > 7 days ago
	shipments, err := s.repo.GetShipmentsForArchival(7)
	if err != nil {
		log.Printf("[Archival] Error fetching shipments for archival: %v\n", err)
		return
	}

	if len(shipments) == 0 {
		log.Println("[Archival] No old shipments found to archive today.")
		return
	}

	archivedCount := 0
	for _, shipment := range shipments {
		// 1. Get the massive array of track points from PostgreSQL
		points, err := s.repo.GetTrackHistory(shipment.ID)
		if err != nil {
			log.Printf("[Archival] Failed to get track history for shipment %s: %v\n", shipment.PublicID, err)
			continue
		}

		if len(points) == 0 {
			// No points exist (maybe it was manually completed without ever tracking)
			continue
		}

		// 2. Upload to Cloudflare R2 (Hot -> Cold Tiering)
		r2Key, err := s.r2Service.UploadTrack(shipment.BlNumber, points)
		if err != nil {
			log.Printf("[Archival] R2 upload failed for shipment %s: %v\n", shipment.PublicID, err)
			continue
		}

		// 3. Purge from PostgreSQL and link the R2 key
		if err := s.repo.ClearTrackHistory(shipment.ID, r2Key); err != nil {
			log.Printf("[Archival] DB purge failed for shipment %s after R2 upload: %v\n", shipment.PublicID, err)
			continue
		}

		archivedCount++
	}

	log.Printf("[Archival] Sweep complete. Successfully archived %d shipments off PostgreSQL.\n", archivedCount)
}
