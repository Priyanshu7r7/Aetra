package service

import (
	"encoding/json"
	"exim-backend/internal/compliance"
	"exim-backend/internal/models"
	"fmt"
	"log"
	"strings"
	"time"

	"gorm.io/gorm"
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

func safeRunBackgroundJob(name string, fn func()) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[Scanner] Recovered panic in %s: %v", name, r)
		}
	}()
	fn()
}

// StartScanner begins the background scanning and 15-minute commitment reminder goroutines.
func (s *ScannerService) StartScanner() {
	go func() {
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()

		// Initial startup scan skips mid-flight compliance rescan to avoid boot spikes
		safeRunBackgroundJob("startup-deal-scan", func() { s.RunScanWithOptions(false) })

		for range ticker.C {
			safeRunBackgroundJob("deal-scan", s.RunScan)
		}
	}()

	go func() {
		remTicker := time.NewTicker(15 * time.Minute)
		defer remTicker.Stop()

		safeRunBackgroundJob("commitment-sweep", s.RunCommitmentReminderSweep)
		for range remTicker.C {
			safeRunBackgroundJob("commitment-sweep", s.RunCommitmentReminderSweep)
		}
	}()
}

func (s *ScannerService) RunScan() {
	s.RunScanWithOptions(true)
}

// activeDealSQLCondition matches strictly open deals (Stage 1–7, excluding soft-deleted
// deals and Stage 7 deals that are already paid AND export-filed, matching lead_pagination_repo).
const (
	activeDealSQLCondition       = "pipeline_stage >= 1 AND pipeline_stage <= 7 AND deleted_at IS NULL AND NOT (pipeline_stage = 7 AND payment_received_at IS NOT NULL AND COALESCE(export_declaration_filed, false) = ?)"
	activeDealJoinedSQLCondition = "lp.pipeline_stage >= 1 AND lp.pipeline_stage <= 7 AND lp.deleted_at IS NULL AND NOT (lp.pipeline_stage = 7 AND lp.payment_received_at IS NOT NULL AND COALESCE(lp.export_declaration_filed, false) = ?)"
	scannerBatchSize             = 100
)

func (s *ScannerService) RunScanWithOptions(runComplianceRescan bool) {
	if s.leadService == nil || s.leadService.repo == nil || s.notifService == nil {
		return
	}
	log.Println("[Scanner] Starting background deal scan...")

	db := s.leadService.repo.GetDB()
	now := time.Now()
	expiryHorizon := now.Add(14 * 24 * time.Hour)

	// Check optional tables and cache WTO notices once per scan run (not once per 100-deal batch)
	hasActivities := db.Migrator().HasTable(&models.DealActivity{})
	hasStageHistory := db.Migrator().HasTable(&models.ProductStageHistory{})
	hasDocuments := db.Migrator().HasTable(&models.ProductDocument{})
	hasComplianceUpdates := db.Migrator().HasTable(&models.ComplianceUpdate{})
	wtoByDest := make(map[string][]models.ComplianceUpdate)
	wtoQueried := make(map[string]bool)

	var lastID uint
	for {
		var deals []models.LeadProduct
		err := db.Select("id", "lead_id", "product_name", "hs_code", "origin_country", "destination_country", "pipeline_stage", "created_at").
			Where(activeDealSQLCondition, true).
			Where("id > ?", lastID).
			Order("id ASC").
			Limit(scannerBatchSize).
			Find(&deals).Error
		if err != nil {
			log.Printf("[Scanner] Error fetching deals batch after id=%d: %v\n", lastID, err)
			break
		}
		if len(deals) == 0 {
			break
		}
		lastID = deals[len(deals)-1].ID

		dealIDs := make([]uint, 0, len(deals))
		leadIDSet := make(map[uint]struct{}, len(deals))
		leadIDs := make([]uint, 0, len(deals))
		for _, d := range deals {
			dealIDs = append(dealIDs, d.ID)
			if _, seen := leadIDSet[d.LeadID]; !seen {
				leadIDSet[d.LeadID] = struct{}{}
				leadIDs = append(leadIDs, d.LeadID)
			}
		}

		// Batch-load non-deleted leads only (soft-deleted leads never trigger alerts)
		var leads []models.Lead
		db.Where("id IN ?", leadIDs).Find(&leads)
		leadsByID := make(map[uint]models.Lead, len(leads))
		for _, l := range leads {
			leadsByID[l.ID] = l
		}

		latestActivityByDeal := make(map[uint]time.Time, len(deals))
		if hasActivities {
			latestActivityByDeal = loadMaxCreatedAtByDeal(db, &models.DealActivity{}, dealIDs)
		}

		latestStageByDeal := make(map[uint]time.Time, len(deals))
		if hasStageHistory {
			latestStageByDeal = loadMaxCreatedAtByDeal(db, &models.ProductStageHistory{}, dealIDs)
		}

		// Batch-load ONLY documents expiring within the next 14 days
		expiringDocsByDeal := make(map[uint][]models.ProductDocument)
		if hasDocuments {
			var expDocs []models.ProductDocument
			db.Where("product_id IN ? AND expires_at IS NOT NULL AND expires_at > ? AND expires_at <= ?", dealIDs, now, expiryHorizon).
				Find(&expDocs)
			for _, doc := range expDocs {
				expiringDocsByDeal[doc.ProductID] = append(expiringDocsByDeal[doc.ProductID], doc)
			}
		}

		// Query recent WTO ePing notices at most once per unique destination across the whole scan
		if hasComplianceUpdates {
			for _, d := range deals {
				if d.DestinationCountry == "" || wtoQueried[d.DestinationCountry] {
					continue
				}
				wtoQueried[d.DestinationCountry] = true
				var updates []models.ComplianceUpdate
				if err := db.Where("destination_country = ? AND source = ?", d.DestinationCountry, "WTO_EPING").
					Order("id desc").
					Limit(20).
					Find(&updates).Error; err == nil {
					wtoByDest[d.DestinationCountry] = updates
				}
			}
		}

		for i := range deals {
			deal := &deals[i]
			leadRec, ok := leadsByID[deal.LeadID]
			if !ok {
				continue
			}

			s.checkDealIdleAt(deal, &leadRec, latestActivityByDeal[deal.ID])
			s.checkPhaseStuckAt(deal, &leadRec, latestStageByDeal[deal.ID])
			s.checkDocExpirySlice(deal, &leadRec, expiringDocsByDeal[deal.ID])
			s.checkWTOAlertsFromUpdates(deal, &leadRec, wtoByDest[deal.DestinationCountry])
		}

		if len(deals) < scannerBatchSize {
			break
		}
	}

	// Continuous background compliance rescreening (local official watchlists only, $0 tokens)
	if runComplianceRescan {
		RunMidFlightRescan(s.leadService, s.leadService.osClient)
	}

	log.Println("[Scanner] Deal scan completed.")
}

// loadMaxCreatedAtByDeal fetches MAX(created_at) per product_id safely across both
// PostgreSQL (time.Time) and SQLite (TEXT timestamp strings) using sql.Rows.
func loadMaxCreatedAtByDeal(db *gorm.DB, model any, dealIDs []uint) map[uint]time.Time {
	out := make(map[uint]time.Time, len(dealIDs))
	rows, err := db.Model(model).
		Select("product_id, MAX(created_at)").
		Where("product_id IN ?", dealIDs).
		Group("product_id").
		Rows()
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var productID uint
		var raw any
		if err := rows.Scan(&productID, &raw); err != nil {
			continue
		}
		if ts, ok := parseSQLTimeValue(raw); ok {
			out[productID] = ts
		}
	}
	return out
}

func parseSQLTimeValue(v any) (time.Time, bool) {
	switch t := v.(type) {
	case time.Time:
		return t, !t.IsZero()
	case string:
		s := strings.TrimSpace(t)
		for _, layout := range []string{
			time.RFC3339Nano,
			time.RFC3339,
			"2006-01-02 15:04:05.999999999-07:00",
			"2006-01-02 15:04:05.999999999+00:00",
			"2006-01-02 15:04:05.999999999",
			"2006-01-02 15:04:05-07:00",
			"2006-01-02 15:04:05",
		} {
			if parsed, err := time.Parse(layout, s); err == nil {
				return parsed, true
			}
		}
	case []byte:
		return parseSQLTimeValue(string(t))
	}
	return time.Time{}, false
}

func (s *ScannerService) checkDealIdle(deal *models.LeadProduct, lead *models.Lead) {
	var latest time.Time
	for _, a := range deal.Activities {
		if a.CreatedAt.After(latest) {
			latest = a.CreatedAt
		}
	}
	s.checkDealIdleAt(deal, lead, latest)
}

func (s *ScannerService) checkDealIdleAt(deal *models.LeadProduct, lead *models.Lead, latestActivity time.Time) {
	// Rule DEAL_IDLE: created > 48h ago && no activities in last 5 days
	if time.Since(deal.CreatedAt) < 48*time.Hour {
		return
	}

	fiveDaysAgo := time.Now().AddDate(0, 0, -5)
	if !latestActivity.IsZero() && latestActivity.After(fiveDaysAgo) {
		return
	}

	notif := &models.Notification{
		UserID:        dealAlertRecipient(deal, lead),
		FirmID:        lead.FirmID,
		Type:          "deal_idle",
		Severity:      "warning",
		Title:         "No activity on: " + deal.ProductName,
		Message:       "This deal has had no updates in 5 days. Your buyer may be waiting. Log a follow-up to keep the deal moving forward.",
		LeadID:        &lead.ID,
		DealProductID: &deal.ID,
	}
	s.notifService.CreateNotification(notif, 5*24*time.Hour)
}

func dealAlertRecipient(deal *models.LeadProduct, lead *models.Lead) uint {
	if deal != nil && deal.OwnerUserID != nil && *deal.OwnerUserID > 0 {
		return *deal.OwnerUserID
	}
	return lead.UserID
}

func (s *ScannerService) checkPhaseStuck(deal *models.LeadProduct, lead *models.Lead) {
	var lastMove time.Time
	for _, h := range deal.StageHistory {
		if h.CreatedAt.After(lastMove) {
			lastMove = h.CreatedAt
		}
	}
	s.checkPhaseStuckAt(deal, lead, lastMove)
}

func (s *ScannerService) checkPhaseStuckAt(deal *models.LeadProduct, lead *models.Lead, lastMove time.Time) {
	// Rule PHASE_STUCK: Most recent stage history > 7 days ago
	if lastMove.IsZero() {
		lastMove = deal.CreatedAt
	}

	if time.Since(lastMove) > 7*24*time.Hour {
		daysCount := int(time.Since(lastMove).Hours() / 24)
		title := "Deal not advancing: " + deal.ProductName
		message := fmt.Sprintf("This deal has been at phase %d for %d days. Deals that stall at this stage often lose buyer confidence.", deal.PipelineStage, daysCount)

		notif := &models.Notification{
			UserID:        dealAlertRecipient(deal, lead),
			FirmID:        lead.FirmID,
			Type:          "phase_stuck",
			Severity:      "warning",
			Title:         title,
			Message:       message,
			LeadID:        &lead.ID,
			DealProductID: &deal.ID,
		}

		// Only send stuck-phase email when a NEW notification row was actually created
		// (prevents emailing every 6 hours inside the 7-day dedupe window).
		created, err := s.notifService.CreateNotificationWithStatus(notif, 7*24*time.Hour)
		if err == nil && created {
			var user models.User
			if err := s.leadService.repo.GetDB().Where("id = ?", dealAlertRecipient(deal, lead)).Limit(1).Find(&user).Error; err == nil && user.ID != 0 {
				s.notifService.SendStuckPhaseEmail(user.Email, deal.ProductName, title, message)
			}
		}
	}
}

func (s *ScannerService) checkDocExpiry(deal *models.LeadProduct, lead *models.Lead) {
	s.checkDocExpirySlice(deal, lead, deal.Documents)
}

func (s *ScannerService) checkDocExpirySlice(deal *models.LeadProduct, lead *models.Lead, docs []models.ProductDocument) {
	// Rule DOC_EXPIRY: expires_at within 14 days
	for _, doc := range docs {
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
				UserID:        dealAlertRecipient(deal, lead),
				FirmID:        lead.FirmID,
				Type:          "doc_expiry",
				Severity:      severity,
				Title:         "Document expiring soon: " + docName,
				Message:       fmt.Sprintf("Your %s for this deal expires on %s. Renew it before shipping to avoid port holds.", docName, doc.ExpiresAt.Format("Jan 02, 2006")),
				LeadID:        &lead.ID,
				DealProductID: &deal.ID,
			}
			s.notifService.CreateNotification(notif, 3*24*time.Hour)
		}
	}
}

func (s *ScannerService) checkWTOAlerts(deal *models.LeadProduct, lead *models.Lead) {
	dest := deal.DestinationCountry
	if dest == "" || s.leadService == nil || s.leadService.repo == nil {
		return
	}
	var wtoUpdates []models.ComplianceUpdate
	if err := s.leadService.repo.GetDB().
		Where("destination_country = ? AND source = ?", dest, "WTO_EPING").
		Order("id desc").
		Limit(20).
		Find(&wtoUpdates).Error; err != nil {
		return
	}
	s.checkWTOAlertsFromUpdates(deal, lead, wtoUpdates)
}

func (s *ScannerService) checkWTOAlertsFromUpdates(deal *models.LeadProduct, lead *models.Lead, wtoUpdates []models.ComplianceUpdate) {
	// Check live WTO ePing alerts stored in ComplianceUpdates matching destination + HS code.
	// Note: hardcoded IN -> JP MAFF demo alert removed so real exporters never receive fake critical alerts.
	if deal.DestinationCountry == "" || len(wtoUpdates) == 0 {
		return
	}
	cleanHs := compliance.CleanHsCode(deal.HsCode)
	for _, wtoUpdate := range wtoUpdates {
		var rulePayload map[string]interface{}
		_ = json.Unmarshal(wtoUpdate.ProposedRuleJSON, &rulePayload)

		hsTxt, _ := rulePayload["hs_code"].(string)
		if len(cleanHs) >= 2 {
			prefixMatched := wtoUpdate.HSCodePrefix != "" && wtoUpdate.HSCodePrefix != "GENERAL" && hsTextMatchesTarget(cleanHs, wtoUpdate.HSCodePrefix)
			payloadMatched := hsTxt != "" && hsTextMatchesTarget(cleanHs, hsTxt)
			if !prefixMatched && !payloadMatched {
				continue
			}
		}

		title, _ := rulePayload["title"].(string)
		if title == "" {
			title = "Updated technical regulations reported"
		}
		area, _ := rulePayload["area"].(string)
		if area == "" {
			area = "SPS/TBT"
		}
		symbol, _ := rulePayload["document_symbol"].(string)

		notifTitle := fmt.Sprintf("🚨 WTO %s ALERT: %s", area, deal.DestinationCountry)
		if symbol != "" {
			notifTitle = fmt.Sprintf("🚨 WTO %s ALERT: %s (%s)", area, deal.DestinationCountry, symbol)
		}
		notifMsg := fmt.Sprintf("WTO published a new %s regulation for %s: %s. Verify import conformity before dispatch.", area, deal.DestinationCountry, title)

		notif := &models.Notification{
			UserID:        dealAlertRecipient(deal, lead),
			FirmID:        lead.FirmID,
			Type:          "wto_zero_day",
			Severity:      "critical",
			Title:         notifTitle,
			Message:       notifMsg,
			LeadID:        &lead.ID,
			DealProductID: &deal.ID,
		}
		s.notifService.CreateNotification(notif, 24*time.Hour)
		return
	}
}

// RunCommitmentReminderSweep checks active deals for overdue or <60m imminent follow-up reminders every 15 minutes.
func (s *ScannerService) RunCommitmentReminderSweep() {
	if s.leadService == nil || s.leadService.repo == nil || s.notifService == nil {
		return
	}
	db := s.leadService.repo.GetDB()
	now := time.Now().UTC()
	horizon := now.Add(60 * time.Minute)

	type row struct {
		ID               uint      `gorm:"column:id"`
		ProductID        uint      `gorm:"column:product_id"`
		ProductName      string    `gorm:"column:product_name"`
		LeadID           uint      `gorm:"column:lead_id"`
		FirmID           uint      `gorm:"column:firm_id"`
		LeadUserID       uint      `gorm:"column:lead_user_id"`
		AssignedToUserID uint      `gorm:"column:assigned_to_user_id"`
		Title            string    `gorm:"column:title"`
		DueAt            time.Time `gorm:"column:due_at"`
	}

	var rows []row
	if err := db.Table("deal_commitments c").
		Select("c.id, c.product_id, lp.product_name, lp.lead_id, l.firm_id, COALESCE(lp.owner_user_id, l.user_id) AS lead_user_id, c.assigned_to_user_id, c.title, c.due_at").
		Joins("JOIN lead_products lp ON lp.id = c.product_id AND lp.deleted_at IS NULL").
		Joins("JOIN leads l ON l.id = lp.lead_id AND l.deleted_at IS NULL").
		Where("c.status = ? AND "+activeDealJoinedSQLCondition+" AND c.due_at <= ?", models.CommitmentOpen, true, horizon).
		Order("c.due_at ASC").
		Limit(200).
		Find(&rows).Error; err != nil {
		return
	}

	for _, r := range rows {
		targetUserID := r.LeadUserID
		if r.AssignedToUserID > 0 {
			targetUserID = r.AssignedToUserID
		}
		if targetUserID == 0 {
			continue
		}
		prodID := r.ProductID
		leadID := r.LeadID
		tier, remSec := ClassifyCommitmentUrgency(r.DueAt, now)
		if tier == UrgencyOverdue {
			notif := &models.Notification{
				UserID:        targetUserID,
				FirmID:        r.FirmID,
				Type:          "overdue_commitment",
				Severity:      "high",
				Title:         fmt.Sprintf("OVERDUE Reminder: %s", r.ProductName),
				Message:       fmt.Sprintf("\"%s\" is overdue (was due %s).", r.Title, r.DueAt.Format("02 Jan 15:04 UTC")),
				LeadID:        &leadID,
				DealProductID: &prodID,
			}
			_ = s.notifService.CreateNotification(notif, 4*time.Hour)
		} else if tier == UrgencyCritical {
			mins := maxInt64(1, remSec/60)
			notif := &models.Notification{
				UserID:        targetUserID,
				FirmID:        r.FirmID,
				Type:          "due_soon_commitment",
				Severity:      "warning",
				Title:         fmt.Sprintf("Reminder Due in %dm: %s", mins, r.ProductName),
				Message:       fmt.Sprintf("\"%s\" is due in %d minute(s).", r.Title, mins),
				LeadID:        &leadID,
				DealProductID: &prodID,
			}
			_ = s.notifService.CreateNotification(notif, 2*time.Hour)
		}
	}
}
