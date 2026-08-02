package service

import (
	"exim-backend/internal/models"
	"fmt"
	"log"
	"time"
)

type ScannerService struct {
	leadService  *LeadService
	notifService *NotificationService
}

func NewScannerService(leadService *LeadService, notifService *NotificationService) *ScannerService {
	return &ScannerService{
		leadService:  leadService,
		notifService: notifService,
	}
}

// StartScanner begins the background scanning goroutine.
func (s *ScannerService) StartScanner() {
	go func() {
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()

		// Initial scan
		s.RunScan()

		for range ticker.C {
			s.RunScan()
		}
	}()
}

func (s *ScannerService) RunScan() {
	log.Println("[Scanner] Starting background deal scan...")

	// 1. Query all active deals across all firms (Stage 1-7)
	var deals []models.LeadProduct
	db := s.leadService.repo.GetDB()
	err := db.Preload("Documents").Preload("Activities").Preload("StageHistory").
		Where("pipeline_stage >= 1 AND pipeline_stage <= 7").
		Find(&deals).Error
	if err != nil {
		log.Printf("[Scanner] Error fetching deals: %v\n", err)
		return
	}

	for _, deal := range deals {
		// Get lead info for user_id and firm_id

		var leadRec models.Lead
		if err := db.Unscoped().First(&leadRec, deal.LeadID).Error; err != nil {
			continue
		}

		s.checkDealIdle(&deal, &leadRec)
		s.checkPhaseStuck(&deal, &leadRec)
		s.checkDocExpiry(&deal, &leadRec)
		s.checkWTOAlerts(&deal, &leadRec)
	}

	// PHASE 9: Trigger continuous background compliance rescreening
	// We execute this synchronously within the cron so that it logs correctly.
	// The function itself uses a goroutine worker pool internally.
	RunMidFlightRescan(s.leadService, s.leadService.osClient)

	log.Println("[Scanner] Deal scan completed.")
}

func (s *ScannerService) checkDealIdle(deal *models.LeadProduct, lead *models.Lead) {
	// Rule DEAL_IDLE: created > 48h ago && no activities in last 5 days
	if time.Since(deal.CreatedAt) < 48*time.Hour {
		return
	}

	fiveDaysAgo := time.Now().AddDate(0, 0, -5)
	hasRecentActivity := false
	for _, a := range deal.Activities {
		if a.CreatedAt.After(fiveDaysAgo) {
			hasRecentActivity = true
			break
		}
	}

	if !hasRecentActivity {
		notif := &models.Notification{
			UserID:        lead.UserID,
			FirmID:        lead.FirmID,
			Type:          "deal_idle",
			Severity:      "warning",
			Title:         "No activity on: " + deal.ProductName,
			Message:       "This deal has had no updates in 5 days. Your buyer may be waiting. Log a follow-up to keep the deal moving forward.",
			DealProductID: &deal.ID,
		}
		s.notifService.CreateNotification(notif, 5*24*time.Hour)
	}
}

func (s *ScannerService) checkPhaseStuck(deal *models.LeadProduct, lead *models.Lead) {
	// Rule PHASE_STUCK: Most recent stage history > 7 days ago
	var lastMove time.Time
	if len(deal.StageHistory) > 0 {
		lastMove = deal.StageHistory[len(deal.StageHistory)-1].CreatedAt
	} else {
		lastMove = deal.CreatedAt
	}

	if time.Since(lastMove) > 7*24*time.Hour {
		daysCount := int(time.Since(lastMove).Hours() / 24)
		title := "Deal not advancing: " + deal.ProductName
		message := fmt.Sprintf("This deal has been at phase %d for %d days. Deals that stall at this stage often lose buyer confidence.", deal.PipelineStage, daysCount)

		notif := &models.Notification{
			UserID:        lead.UserID,
			FirmID:        lead.FirmID,
			Type:          "phase_stuck",
			Severity:      "warning",
			Title:         title,
			Message:       message,
			DealProductID: &deal.ID,
		}

		// CreateNotification handles duplicate window (7 days)
		err := s.notifService.CreateNotification(notif, 7*24*time.Hour)
		if err == nil {
			// Send email logic (requires user email)
			var user models.User
			if err := s.leadService.repo.GetDB().Where("id = ?", lead.UserID).Limit(1).Find(&user).Error; err == nil && user.ID != 0 {
				s.notifService.SendStuckPhaseEmail(user.Email, deal.ProductName, title, message)
			}
		}
	}
}

func (s *ScannerService) checkDocExpiry(deal *models.LeadProduct, lead *models.Lead) {
	// Rule DOC_EXPIRY: expires_at within 14 days
	for _, doc := range deal.Documents {
		if doc.ExpiresAt == nil {
			continue
		}

		expiresIn := time.Until(*doc.ExpiresAt)
		if expiresIn > 0 && expiresIn <= 14*24*time.Hour {
			severity := "info"
			if expiresIn <= 3*24*time.Hour {
				severity = "critical"
			} else if expiresIn <= 7*24*time.Hour {
				severity = "warning"
			}

			docName := doc.FileName
			if doc.DocSlot != "" {
				docName = doc.DocSlot
			}

			notif := &models.Notification{
				UserID:        lead.UserID,
				FirmID:        lead.FirmID,
				Type:          "doc_expiry",
				Severity:      severity,
				Title:         "Document expiring soon: " + docName,
				Message:       fmt.Sprintf("Your %s for this deal expires on %s. Renew it before shipping to avoid port holds.", docName, doc.ExpiresAt.Format("Jan 02, 2006")),
				DealProductID: &deal.ID,
			}
			s.notifService.CreateNotification(notif, 3*24*time.Hour)
		}
	}
}

func (s *ScannerService) checkWTOAlerts(deal *models.LeadProduct, lead *models.Lead) {
	// Simulated WTO ePing zero-day alert for demo purposes
	// In production, this hits the WTO API daily
	if deal.OriginCountry == "IN" && deal.DestinationCountry == "JP" && deal.PipelineStage < 6 {
		// Mock a sudden Japan MAFF alert
		notif := &models.Notification{
			UserID:        lead.UserID,
			FirmID:        lead.FirmID,
			Type:          "wto_zero_day",
			Severity:      "critical",
			Title:         "🚨 WTO ZERO-DAY ALERT: Japan (JP)",
			Message:       "The Japanese Ministry of Agriculture (MAFF) just published an emergency SPS regulation affecting imports from India. Required documents may have changed.",
			DealProductID: &deal.ID,
		}
		
		s.notifService.CreateNotification(notif, 24*time.Hour)
	}
}
