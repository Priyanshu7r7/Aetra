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

	"github.com/mmcdole/gofeed"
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
		"value": val,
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

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return
	}

	var responseData struct {
		Count   int `json:"count"`
		Results []struct {
			DocumentNumber  string    `json:"document_number"`
			Title           string    `json:"title"`
			Type            string    `json:"type"`
			PublicationDate string    `json:"publication_date"`
			Abstract        string    `json:"abstract"`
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

			// Layer 1 & 2: Proactive Alert & Rescan
			CheckActiveDealsAgainstSanction(db, event)
		}
	}
}

// FetchOFACRSSFeed polls the official OFAC XML RSS feed as a secondary check.
func FetchOFACRSSFeed(db *gorm.DB) {
	log.Println("[OFAC Monitor] Fetching OFAC RSS Feed...")

	fp := gofeed.NewParser()
	feed, err := fp.ParseURL("https://www.treasury.gov/resource-center/sanctions/OFAC-Enforcement/Documents/ofac.xml")
	if err != nil {
		log.Printf("[OFAC Monitor] OFAC RSS parsing failed: %v", err)
		count := getConsecutiveZeroCount(db, "OFAC_RSS_ZERO_COUNT")
		updateConsecutiveZeroCount(db, "OFAC_RSS_ZERO_COUNT", count+1)
		checkMonitorAlerts(db)
		return
	}

	if len(feed.Items) == 0 {
		count := getConsecutiveZeroCount(db, "OFAC_RSS_ZERO_COUNT")
		updateConsecutiveZeroCount(db, "OFAC_RSS_ZERO_COUNT", count+1)
		checkMonitorAlerts(db)
		return
	}

	// Reset counter
	updateConsecutiveZeroCount(db, "OFAC_RSS_ZERO_COUNT", 0)

	for _, item := range feed.Items {
		descLower := strings.ToLower(item.Description)
		
		actionType := "UPDATED"
		if strings.Contains(descLower, "removal") || strings.Contains(descLower, "unblocked") {
			actionType = "DELISTED"
		} else if strings.Contains(descLower, "designation") {
			actionType = "DESIGNATED"
		}

		// Use the GUID or link as the ID
		docID := item.GUID
		if docID == "" {
			docID = item.Link
		}

		var count int64
		db.Model(&models.OFACDelistingEvent{}).Where("source_document_id = ?", docID).Count(&count)
		
		if count == 0 {
			pubTime := time.Now()
			if item.PublishedParsed != nil {
				pubTime = *item.PublishedParsed
			}
			event := models.OFACDelistingEvent{
				Source:           "OFAC_RSS",
				SourceDocumentID: docID,
				EntityName:       item.Title,
				ActionType:       actionType,
				ReasonText:       item.Description,
				PublishedAt:      pubTime,
			}
			db.Create(&event)
			log.Printf("[OFAC Monitor] Saved RSS Event: %s (%s)", docID, actionType)

			// Layer 1 & 2: Proactive Alert & Rescan
			CheckActiveDealsAgainstSanction(db, event)
		}
	}
}

// FetchEURLexRSS polls the EU Official Journal for EU delistings.
func FetchEURLexRSS(db *gorm.DB) {
	log.Println("[OFAC Monitor] Fetching EUR-Lex RSS Feed...")
	fp := gofeed.NewParser()
	feed, err := fp.ParseURL("https://eur-lex.europa.eu/RSSFL")
	if err != nil {
		log.Printf("[OFAC Monitor] EUR-Lex RSS parsing failed: %v", err)
		return
	}

	for _, item := range feed.Items {
		descLower := strings.ToLower(item.Title) // EUR-Lex puts main details in title
		
		if strings.Contains(descLower, "restrictive measures") {
			actionType := "UPDATED"
			if strings.Contains(descLower, "repealing") || strings.Contains(descLower, "delisting") {
				actionType = "DELISTED"
			} else if strings.Contains(descLower, "implementing") {
				actionType = "DESIGNATED"
			}

			docID := item.GUID
			if docID == "" {
				docID = item.Link
			}

			var count int64
			db.Model(&models.OFACDelistingEvent{}).Where("source_document_id = ?", docID).Count(&count)
			
			if count == 0 {
				pubTime := time.Now()
				if item.PublishedParsed != nil {
					pubTime = *item.PublishedParsed
				}
				event := models.OFACDelistingEvent{
					Source:           "EUR_LEX",
					SourceDocumentID: docID,
					EntityName:       item.Title,
					ActionType:       actionType,
					ReasonText:       item.Description,
					PublishedAt:      pubTime,
				}
				db.Create(&event)

				// Layer 1 & 2: Proactive Alert & Rescan
				CheckActiveDealsAgainstSanction(db, event)
			}
		}
	}
}

// checkMonitorAlerts fires if both OFAC sources return 0 documents for 3 consecutive runs.
func checkMonitorAlerts(db *gorm.DB) {
	frCount := getConsecutiveZeroCount(db, "OFAC_FR_API_ZERO_COUNT")
	rssCount := getConsecutiveZeroCount(db, "OFAC_RSS_ZERO_COUNT")
	
	if frCount >= 3 && rssCount >= 3 {
		log.Println("🚨 [CRITICAL ALERT] BOTH OFAC Data Sources returned 0 documents for 3 consecutive runs. Sanctions monitoring is effectively blind.")
		// In a real system, send to Slack/PagerDuty here.
	}
}

// SearchDelistingEvent tries to find if an entity was recently delisted.
func SearchDelistingEvent(db *gorm.DB, entityName string) *models.OFACDelistingEvent {
	var event models.OFACDelistingEvent
	
	// We look for events in the last 30 days where ActionType = 'DELISTED'
	thirtyDaysAgo := time.Now().Add(-30 * 24 * time.Hour)
	
	// A simple ILIKE search in the text. In production, trigram or full-text search is better.
	query := "%" + entityName + "%"
	err := db.Where("action_type = ? AND published_at >= ? AND (entity_name ILIKE ? OR reason_text ILIKE ?)", 
		"DELISTED", thirtyDaysAgo, query, query).First(&event).Error

	if err != nil {
		return nil
	}
	return &event
}

// CheckActiveDealsAgainstSanction is Layer 1: Country/Sector Alert
func CheckActiveDealsAgainstSanction(db *gorm.DB, event models.OFACDelistingEvent) {
	if event.ActionType != "DESIGNATED" {
		return
	}

	// 1. Get unique destination countries for active deals
	var uniqueCountries []string
	db.Model(&models.LeadProduct{}).
		Where("pipeline_stage < 9 AND deleted_at IS NULL AND destination_country IS NOT NULL AND destination_country != ''").
		Distinct("destination_country").
		Pluck("destination_country", &uniqueCountries)

	sanctionText := event.EntityName + " " + event.ReasonText
	matchedCountries := []string{}

	for _, country := range uniqueCountries {
		if country == "" {
			continue
		}
		
		// Use regex for word-boundary matching so "US" doesn't match inside "Russia"
		pattern := `(?i)\b` + regexp.QuoteMeta(country) + `\b`
		if matched, _ := regexp.MatchString(pattern, sanctionText); matched {
			matchedCountries = append(matchedCountries, country)
		}
	}

	if len(matchedCountries) == 0 {
		return
	}

	// 2. Find specific open deals for matched countries
	var affectedDeals []models.LeadProduct
	db.Where("pipeline_stage < 9 AND deleted_at IS NULL AND destination_country IN ?", matchedCountries).Find(&affectedDeals)

	for _, deal := range affectedDeals {
		// Prevent duplicate notification for the same event and deal
		var notifCount int64
		db.Model(&models.Notification{}).
			Where("deal_product_id = ? AND type = 'ofac_country_alert' AND title LIKE ?", deal.ID, "%"+event.SourceDocumentID+"%").
			Count(&notifCount)

		if notifCount > 0 {
			continue
		}

		var lead models.Lead
		if err := db.First(&lead, deal.LeadID).Error; err != nil {
			continue
		}

		// Insert Notification
		notif := models.Notification{
			UserID:        lead.UserID,
			FirmID:        lead.FirmID,
			Type:          "ofac_country_alert",
			Title:         fmt.Sprintf("🚨 New OFAC Designation — %s (%s)", deal.DestinationCountry, event.SourceDocumentID),
			Message:       fmt.Sprintf("A new OFAC designation mentions %s. Your active deal '%s' ships to this region. Consider pausing shipment.", deal.DestinationCountry, deal.ProductName),
			LeadID:        &lead.ID,
			DealProductID: &deal.ID,
			Severity:      "critical",
		}
		db.Create(&notif)
		log.Printf("[OFAC Monitor] Alert fired for Deal #%d (Country: %s)", deal.ID, deal.DestinationCountry)

		// Layer 2: Trigger full re-screen of the person/entity
		TriggerComplianceRescanForDeal(db, deal, lead)
	}
}

// TriggerComplianceRescanForDeal is Layer 2: Person/Entity Re-Screen
func TriggerComplianceRescanForDeal(db *gorm.DB, deal models.LeadProduct, lead models.Lead) {
	nameToScreen := lead.OrganizationName
	if nameToScreen == "" {
		nameToScreen = lead.ContactName
	}
	if nameToScreen == "" {
		return
	}

	client := NewOpenSanctionsClient()
	res, err := ScreenEntity(client, nameToScreen, "company", deal.DestinationCountry)
	if err != nil {
		log.Printf("[OFAC Monitor] Rescan failed for Lead #%d: %v", lead.ID, err)
		return
	}

	if res.Result == "POSSIBLE" || res.Result == "MATCH" {
		// Update lead status
		db.Model(&lead).Update("sanctions_status", res.Result)
		
		// Insert critical notification
		notif := models.Notification{
			UserID:        lead.UserID,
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

	// Log the screening result
	logRecord := models.SanctionsScreeningLog{
		DealID:           &deal.ID,
		LeadID:           &lead.ID,
		EntityName:       nameToScreen,
		EntityType:       "BUYER",
		Result:           res.Result,
		Score:            res.Score,
		MatchedCaption:   res.MatchedCaption,
		MatchedID:        res.MatchedID,
		MatchedDatasets:  stringsToJSON(res.MatchedDatasets),
		MatchedAliases:   stringsToJSON(res.MatchedAliases),
		MatchedCountries: stringsToJSON(res.MatchedCountries),
		MatchedPrograms:  stringsToJSON(res.MatchedPrograms),
		TriggeredAlias:   res.TriggeredAlias,
		TriggerEvent:     "OFAC_MONITOR",
	}
	db.Create(&logRecord)
}
