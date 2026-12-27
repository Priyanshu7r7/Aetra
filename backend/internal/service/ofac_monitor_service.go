package service

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"exim-backend/internal/models"

	"gorm.io/gorm"
)

// getConsecutiveZeroCount retrieves a counter from the system_settings table.
func getConsecutiveZeroCount(db *gorm.DB, key string) int {
	var setting models.SystemSetting
	if err := db.Where("key = ?", key).First(&setting).Error; err != nil {
		return 0
	}
	var count int
	fmt.Sscanf(setting.Value, "%d", &count)
	return count
}

// updateConsecutiveZeroCount saves the counter back to the system_settings table.
func updateConsecutiveZeroCount(db *gorm.DB, key string, count int) {
	val := fmt.Sprintf("%d", count)

	// Try to update first, if no rows affected, create it
	res := db.Model(&models.SystemSetting{}).Where("key = ?", key).Updates(map[string]interface{}{
		"value":      val,
		"updated_at": time.Now(),
	})

	if res.RowsAffected == 0 {
		db.Create(&models.SystemSetting{Key: key, Value: val, UpdatedAt: time.Now()})
	}
}

// FetchFederalRegisterOFACNotices polls the Federal Register JSON API for OFAC actions.
func FetchFederalRegisterOFACNotices(db *gorm.DB) {
	log.Println("[OFAC Monitor] Fetching Federal Register API...")

	url := "https://www.federalregister.gov/api/v1/documents.json?agencies[]=office-of-foreign-assets-control&per_page=20"

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		log.Printf("[OFAC Monitor] FR API Request Failed: %v", err)
		count := getConsecutiveZeroCount(db, "OFAC_FR_API_ZERO_COUNT")
		updateConsecutiveZeroCount(db, "OFAC_FR_API_ZERO_COUNT", count+1)
		checkMonitorAlerts(db)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		log.Printf("[OFAC Monitor] FR API returned %d", resp.StatusCode)
		count := getConsecutiveZeroCount(db, "OFAC_FR_API_ZERO_COUNT")
		updateConsecutiveZeroCount(db, "OFAC_FR_API_ZERO_COUNT", count+1)
		checkMonitorAlerts(db)
		return
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return
	}

	var responseData struct {
		Count   int `json:"count"`
		Results []struct {
			DocumentNumber  string `json:"document_number"`
			Title           string `json:"title"`
			Type            string `json:"type"`
			PublicationDate string `json:"publication_date"`
			Abstract        string `json:"abstract"`
		} `json:"results"`
	}

	if err := json.Unmarshal(body, &responseData); err != nil {
		log.Printf("[OFAC Monitor] JSON Parse error: %v", err)
		return
	}

	if len(responseData.Results) == 0 {
		count := getConsecutiveZeroCount(db, "OFAC_FR_API_ZERO_COUNT")
		updateConsecutiveZeroCount(db, "OFAC_FR_API_ZERO_COUNT", count+1)
		checkMonitorAlerts(db)
		return
	}

	// We got documents, reset the counter
	updateConsecutiveZeroCount(db, "OFAC_FR_API_ZERO_COUNT", 0)

	// Lazily load local watchlist client AT MOST ONCE across all newly designated FR docs.
	var sharedOS *OpenSanctionsClient

	for _, doc := range responseData.Results {
		abstractLower := strings.ToLower(doc.Abstract)

		actionType := "UPDATED"
		if strings.Contains(abstractLower, "removed from the sdn list") || strings.Contains(abstractLower, "unblocked") {
			actionType = "DELISTED"
		} else if strings.Contains(abstractLower, "placed on ofac's") || strings.Contains(abstractLower, "blocked pursuant to") {
			actionType = "DESIGNATED"
		}

		// Store in database
		var count int64
		db.Model(&models.OFACDelistingEvent{}).Where("source_document_id = ?", doc.DocumentNumber).Count(&count)

		if count == 0 {
			pubDate, err := time.Parse("2006-01-02", doc.PublicationDate)
			if err != nil {
				pubDate = time.Now() // fallback
			}
			event := models.OFACDelistingEvent{
				Source:           "FEDERAL_REGISTER",
				SourceDocumentID: doc.DocumentNumber,
				EntityName:       doc.Title, // The exact entity name usually requires regex extraction from the text, but the title contains the main subject.
				ActionType:       actionType,
				ReasonText:       doc.Abstract,
				PublishedAt:      pubDate,
			}
			db.Create(&event)
			log.Printf("[OFAC Monitor] Saved FR Event: %s (%s)", doc.DocumentNumber, actionType)

			if actionType == "DESIGNATED" {
				if sharedOS == nil {
					sharedOS = NewOpenSanctionsClient()
					wl := NewWatchlistSyncService(db)
					_, _ = wl.LoadFromDB()
					sharedOS.SetLocalWatchlists(wl)
				}
				CheckActiveDealsAgainstSanctionWithClient(db, sharedOS, event)
			}
		}
	}
}

// FetchOFACRSSFeed is retained as a harmless no-op because US Treasury permanently
// retired ofac.xml on January 31, 2025. Real OFAC additions & removals are now tracked
// via WatchlistSyncService diffing (official SLS SDN.CSV) + FetchFederalRegisterOFACNotices.
func FetchOFACRSSFeed(db *gorm.DB) {}

// FetchEURLexRSS is retained as a harmless no-op because https://eur-lex.europa.eu/RSSFL
// is no longer a valid static RSS feed. Real EU additions & removals are now tracked
// via WatchlistSyncService diffing (official EU FSF CSV).
func FetchEURLexRSS(db *gorm.DB) {}

// checkMonitorAlerts fires if the Federal Register API returns 0 documents for 3 consecutive runs.
func checkMonitorAlerts(db *gorm.DB) {
	frCount := getConsecutiveZeroCount(db, "OFAC_FR_API_ZERO_COUNT")
	if frCount >= 3 {
		log.Println("[OFAC Monitor] Warning: Federal Register OFAC API returned 0 documents for 3 consecutive runs; relying on direct SLS watchlist diffing.")
	}
}

// SearchDelistingEvent tries to find if an entity was recently delisted.
func SearchDelistingEvent(db *gorm.DB, entityName string) *models.OFACDelistingEvent {
	var event models.OFACDelistingEvent

	// We look for events in the last 30 days where ActionType = 'DELISTED'
	thirtyDaysAgo := time.Now().Add(-30 * 24 * time.Hour)

	// Case-insensitive match portable across both PostgreSQL and SQLite (avoids ILIKE syntax error).
	query := "%" + strings.ToLower(strings.TrimSpace(entityName)) + "%"
	err := db.Where("action_type = ? AND published_at >= ? AND (LOWER(entity_name) LIKE ? OR LOWER(reason_text) LIKE ?)",
		"DELISTED", thirtyDaysAgo, query, query).First(&event).Error

	if err != nil {
		return nil
	}
	return &event
}

// CheckActiveDealsAgainstSanction is Layer 1: Country/Sector Alert
func CheckActiveDealsAgainstSanction(db *gorm.DB, event models.OFACDelistingEvent) {
	CheckActiveDealsAgainstSanctionWithClient(db, nil, event)
}

// CheckActiveDealsAgainstSanctionWithClient reuses a single local watchlist client across
// all matching deals so bulk diffs never reload 60k+ watchlist rows per deal.
func CheckActiveDealsAgainstSanctionWithClient(db *gorm.DB, osClient *OpenSanctionsClient, event models.OFACDelistingEvent) {
	if event.ActionType != "DESIGNATED" {
		return
	}

	// 1. Get unique destination countries for active deals (excludes Stage 8+ and paid+filed Stage 7)
	var uniqueCountries []string
	db.Model(&models.LeadProduct{}).
		Where(activeDealSQLCondition+" AND destination_country IS NOT NULL AND destination_country != ''", true).
		Distinct("destination_country").
		Pluck("destination_country", &uniqueCountries)

	// Exclude our own boilerplate fallback text so words like "in"/"at" never cause false alerts.
	reasonText := event.ReasonText
	if strings.HasPrefix(reasonText, "Detected via official ") {
		reasonText = ""
	}
	sanctionText := event.EntityName + " " + reasonText
	matchedCountries := []string{}

	for _, country := range uniqueCountries {
		trimmed := strings.TrimSpace(country)
		if trimmed == "" {
			continue
		}
		// Match 2-letter ISO codes strictly UPPERCASE (case-sensitive) so "IN"/"IT"/"NO"/"AT"
		// never false-positive on English words "in", "it", "no", "at".
		// Longer country names match case-insensitively with word boundaries.
		var pattern string
		if len(trimmed) == 2 {
			pattern = `\b` + regexp.QuoteMeta(strings.ToUpper(trimmed)) + `\b`
		} else {
			pattern = `(?i)\b` + regexp.QuoteMeta(trimmed) + `\b`
		}
		if matched, _ := regexp.MatchString(pattern, sanctionText); matched {
			matchedCountries = append(matchedCountries, country)
		}
	}

	if len(matchedCountries) == 0 {
		return
	}

	// 2. Find specific open deals for matched countries
	var affectedDeals []models.LeadProduct
	db.Where(activeDealSQLCondition+" AND destination_country IN ?", true, matchedCountries).Find(&affectedDeals)
	if len(affectedDeals) == 0 {
		return
	}

	// Load local watchlist client AT MOST ONCE for all affected deals in this event.
	sharedClient := osClient
	if sharedClient == nil {
		sharedClient = NewOpenSanctionsClient()
		wl := NewWatchlistSyncService(db)
		_, _ = wl.LoadFromDB()
		sharedClient.SetLocalWatchlists(wl)
	}

	for _, deal := range affectedDeals {
		// Prevent duplicate notification for the same event and deal (guard empty docID so "%%" never suppresses all alerts)
		if docID := strings.TrimSpace(event.SourceDocumentID); docID != "" {
			var notifCount int64
			db.Model(&models.Notification{}).
				Where("deal_product_id = ? AND type = 'ofac_country_alert' AND title LIKE ?", deal.ID, "%"+docID+"%").
				Count(&notifCount)
			if notifCount > 0 {
				continue
			}
		}

		var lead models.Lead
		if err := db.First(&lead, deal.LeadID).Error; err != nil {
			continue
		}

		// Insert Notification
		srcLabel := "OFAC"
		switch {
		case strings.Contains(strings.ToUpper(event.Source), "EU_FSF") || strings.Contains(strings.ToUpper(event.Source), "EUR_LEX"):
			srcLabel = "EU Sanctions"
		case strings.Contains(strings.ToUpper(event.Source), "UK_FCDO"):
			srcLabel = "UK FCDO"
		case strings.Contains(strings.ToUpper(event.Source), "UN_SC"):
			srcLabel = "UN SC"
		case strings.Contains(strings.ToUpper(event.Source), "CA_SEMA"):
			srcLabel = "CA SEMA"
		case strings.Contains(strings.ToUpper(event.Source), "CH_SECO"):
			srcLabel = "CH SECO"
		case strings.Contains(strings.ToUpper(event.Source), "AU_DFAT"):
			srcLabel = "AU DFAT"
		case strings.Contains(strings.ToUpper(event.Source), "US_TRADE_CSL"):
			srcLabel = "US BIS / CSL"
		}
		notif := models.Notification{
			UserID:        dealAlertRecipient(&deal, &lead),
			FirmID:        lead.FirmID,
			Type:          "ofac_country_alert",
			Title:         fmt.Sprintf("🚨 New %s Designation — %s (%s)", srcLabel, deal.DestinationCountry, event.SourceDocumentID),
			Message:       fmt.Sprintf("A new %s designation mentions %s. Your active deal '%s' ships to this region. Consider pausing shipment.", srcLabel, deal.DestinationCountry, deal.ProductName),
			LeadID:        &lead.ID,
			DealProductID: &deal.ID,
			Severity:      "critical",
		}
		db.Create(&notif)
		log.Printf("[OFAC Monitor] Alert fired for Deal #%d (Country: %s)", deal.ID, deal.DestinationCountry)

		// Layer 2: Trigger local re-screen reusing the already-loaded watchlist client
		TriggerComplianceRescanForDealWithClient(db, sharedClient, deal, lead)
	}
}

// TriggerComplianceRescanForDeal is Layer 2: Person/Entity Re-Screen (uses free local official watchlists only).
func TriggerComplianceRescanForDeal(db *gorm.DB, deal models.LeadProduct, lead models.Lead) {
	TriggerComplianceRescanForDealWithClient(db, nil, deal, lead)
}

// TriggerComplianceRescanForDealWithClient re-screens a deal's buyer against synced official government watchlists
// without consuming paid OpenSanctions API credits. Only writes logs/alerts when status changes or no prior log exists.
func TriggerComplianceRescanForDealWithClient(db *gorm.DB, osClient *OpenSanctionsClient, deal models.LeadProduct, lead models.Lead) {
	nameToScreen := lead.OrganizationName
	if nameToScreen == "" {
		nameToScreen = lead.ContactName
	}
	if nameToScreen == "" {
		return
	}

	client := osClient
	if client == nil {
		client = NewOpenSanctionsClient()
		wl := NewWatchlistSyncService(db)
		_, _ = wl.LoadFromDB()
		client.SetLocalWatchlists(wl)
	}

	countryCtx := strings.TrimSpace(lead.BuyerCountry)
	if countryCtx == "" {
		countryCtx = strings.TrimSpace(deal.DestinationCountry)
	}
	res, err := ScreenEntityWithIdentifiersLocalOnly(client, nameToScreen, "BUYER", countryCtx, lead.TaxID, lead.RegistrationNumber)
	if err != nil {
		log.Printf("[OFAC Monitor] Local rescan failed for Lead #%d: %v", lead.ID, err)
		return
	}

	var prev models.SanctionsScreeningLog
	hasPrev := db.Where("lead_id = ? AND entity_type = ? AND is_latest = true", lead.ID, "BUYER").First(&prev).Error == nil
	statusChanged := !hasPrev || prev.Result != res.Result

	if statusChanged && (res.Result == "POSSIBLE" || res.Result == "MATCH") {
		var recent int64
		db.Model(&models.Notification{}).
			Where("deal_product_id = ? AND type = 'ofac_rescan_alert' AND created_at >= ?", deal.ID, time.Now().Add(-24*time.Hour)).
			Count(&recent)
		if recent == 0 {
			notif := models.Notification{
				UserID:        dealAlertRecipient(&deal, &lead),
				FirmID:        lead.FirmID,
				Type:          "ofac_rescan_alert",
				Title:         "🚨 Sanctions Rescan Match",
				Message:       fmt.Sprintf("A proactive re-screen triggered by new OFAC rules found a match for '%s'. Review immediately.", nameToScreen),
				LeadID:        &lead.ID,
				DealProductID: &deal.ID,
				Severity:      "critical",
			}
			db.Create(&notif)
		}
	}

	if statusChanged {
		if logRec, saveErr := SaveScreeningResult(db, res, nil, &lead.ID, &lead.UserID, "OFAC_MONITOR"); saveErr == nil && logRec != nil {
			db.Model(&models.SanctionsScreeningLog{}).Where("id = ?", logRec.ID).Updates(map[string]interface{}{
				"tokens_used":  0,
				"billing_tier": BillingTierSystemMonitor,
			})
		}
		_ = SyncLeadAndDealsFromBuyerScreening(db, lead.ID)
	}
}
