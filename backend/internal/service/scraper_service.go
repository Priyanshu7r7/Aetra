package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/utils"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type ScraperService struct {
	db     *gorm.DB
	gemini *GeminiService
	serper *SerperService
	eping  *EPingClient
}

func NewScraperService(db *gorm.DB, gemini *GeminiService, serper *SerperService) *ScraperService {
	return &ScraperService{
		db:     db,
		gemini: gemini,
		serper: serper,
		eping:  NewEPingClient(),
	}
}

// RunWeeklyScrape triggers the entire pipeline: Global Customs, ePing, Sanctions
func (s *ScraperService) RunWeeklyScrape() error {
	run := models.ScraperRun{
		StartedAt:   time.Now(),
		TriggerType: "scheduled",
	}
	s.db.Create(&run)

	var errorLogs []string
	changes := 0

	// 1. Scrape ePing
	if err := s.scrapeEPing(); err != nil {
		errorLogs = append(errorLogs, fmt.Sprintf("ePing scrape failed: %v", err))
	}

	// 3. Scrape Tier 1 Countries using Serper + Gemini Intelligence
	tier1Countries := []string{"US", "GB", "DE", "FR", "JP", "CN", "AE", "SA", "BR", "ZA", "NG", "IN", "SG", "MY", "ID", "AU"}
	chapters := []string{"01", "02", "09", "30", "84"} // Key chapters

	for _, country := range tier1Countries {
		for _, chapter := range chapters {
			changed, err := s.ProcessCountryChapter(country, chapter)
			if err != nil {
				errorLogs = append(errorLogs, fmt.Sprintf("AI Scraper [%s-%s] failed: %v", country, chapter, err))
			}
			if changed {
				changes++
			}
		}
		run.CountriesProcessed++
	}

	now := time.Now()
	run.CompletedAt = &now
	run.ChangesDetected = changes
	if len(errorLogs) > 0 {
		run.ErrorLog = strings.Join(errorLogs, "\n")
	}

	s.db.Save(&run)
	return nil
}

func (s *ScraperService) scrapeEPing() error {
	if s.eping == nil {
		s.eping = NewEPingClient()
	}

	items, err := s.eping.FetchLatestNotifications(30)
	if err != nil {
		log.Printf("[WTO ePing] Error fetching live notifications: %v", err)
		return err
	}

	log.Printf("[WTO ePing] Successfully fetched %d live WTO notifications", len(items))

	for _, item := range items {
		// Calculate a deterministic hash to prevent duplicate insertions
		rawHashData := fmt.Sprintf("%s|%s|%s", item.DocumentSymbol, item.DistributionDate, item.TitlePlain)
		hash := sha256.Sum256([]byte(rawHashData))
		hashStr := hex.EncodeToString(hash[:])

		var existing models.ComplianceUpdate
		if err := s.db.Where("content_hash = ?", hashStr).First(&existing).Error; err == nil {
			// Already tracked, skip (Zero-growth deduplication)
			continue
		}

		countryCode := utils.NormalizeCountry(item.NotifyingMember)
		hsPrefix := "GENERAL"
		if item.HsCodeText != "" {
			parts := strings.Split(item.HsCodeText, ",")
			if len(parts) > 0 {
				cleanCode := strings.TrimSpace(parts[0])
				cleanCode = strings.ReplaceAll(cleanCode, ".", "")
				if len(cleanCode) >= 2 {
					if len(cleanCode) > 4 {
						hsPrefix = cleanCode[:4]
					} else {
						hsPrefix = cleanCode
					}
				}
			}
		}

		// Prepare structured proposed rule
		rulePayload := map[string]interface{}{
			"category_name":       fmt.Sprintf("WTO %s Alert (%s)", item.Area, item.NotifyingMember),
			"document_symbol":     item.DocumentSymbol,
			"notifying_member":    item.NotifyingMember,
			"distribution_date":   item.DistributionDate,
			"notification_type":   item.NotificationType,
			"title":               item.TitlePlain,
			"description":         item.DescriptionPlain,
			"products":            item.ProductsFreeTextPlain,
			"hs_code":             item.HsCodeText,
			"link_to_wto_doc":     item.LinkToNotification,
			"area":                item.Area,
			"advisory_notes": []string{
				fmt.Sprintf("WTO %s notification issued by %s on %s under document symbol %s.", item.Area, item.NotifyingMember, item.DistributionDate, item.DocumentSymbol),
			},
			"special_warning": fmt.Sprintf("Emergency or technical compliance update reported to WTO by %s. Verify import conformity before dispatch.", item.NotifyingMember),
		}

		ruleBytes, _ := json.Marshal(rulePayload)

		update := models.ComplianceUpdate{
			HSCodePrefix:       hsPrefix,
			DestinationCountry: countryCode,
			Source:             "WTO_EPING",
			ProposedRuleJSON:   datatypes.JSON(ruleBytes),
			ContentHash:        hashStr,
			Status:             "PENDING",
		}

		if err := s.db.Create(&update).Error; err != nil {
			log.Printf("[WTO ePing] Error creating compliance update for %s: %v", item.DocumentSymbol, err)
			continue
		}

		log.Printf("[WTO ePing] Stored new compliance update: %s (%s - %s)", item.DocumentSymbol, countryCode, item.Area)
	}

	return nil
}

// ScrapeEPingNow allows triggering an immediate live sync of WTO ePing notifications.
func (s *ScraperService) ScrapeEPingNow() (int, error) {
	if s.eping == nil {
		s.eping = NewEPingClient()
	}

	items, err := s.eping.FetchLatestNotifications(30)
	if err != nil {
		return 0, err
	}

	newCount := 0
	for _, item := range items {
		rawHashData := fmt.Sprintf("%s|%s|%s", item.DocumentSymbol, item.DistributionDate, item.TitlePlain)
		hash := sha256.Sum256([]byte(rawHashData))
		hashStr := hex.EncodeToString(hash[:])

		var existing models.ComplianceUpdate
		if err := s.db.Where("content_hash = ?", hashStr).First(&existing).Error; err == nil {
			continue
		}

		countryCode := utils.NormalizeCountry(item.NotifyingMember)
		hsPrefix := "GENERAL"
		if item.HsCodeText != "" {
			parts := strings.Split(item.HsCodeText, ",")
			if len(parts) > 0 {
				cleanCode := strings.TrimSpace(parts[0])
				cleanCode = strings.ReplaceAll(cleanCode, ".", "")
				if len(cleanCode) >= 2 {
					if len(cleanCode) > 4 {
						hsPrefix = cleanCode[:4]
					} else {
						hsPrefix = cleanCode
					}
				}
			}
		}

		rulePayload := map[string]interface{}{
			"category_name":       fmt.Sprintf("WTO %s Alert (%s)", item.Area, item.NotifyingMember),
			"document_symbol":     item.DocumentSymbol,
			"notifying_member":    item.NotifyingMember,
			"distribution_date":   item.DistributionDate,
			"notification_type":   item.NotificationType,
			"title":               item.TitlePlain,
			"description":         item.DescriptionPlain,
			"products":            item.ProductsFreeTextPlain,
			"hs_code":             item.HsCodeText,
			"link_to_wto_doc":     item.LinkToNotification,
			"area":                item.Area,
			"advisory_notes": []string{
				fmt.Sprintf("WTO %s notification issued by %s on %s under document symbol %s.", item.Area, item.NotifyingMember, item.DistributionDate, item.DocumentSymbol),
			},
			"special_warning": fmt.Sprintf("Emergency or technical compliance update reported to WTO by %s. Verify import conformity before dispatch.", item.NotifyingMember),
		}

		ruleBytes, _ := json.Marshal(rulePayload)

		update := models.ComplianceUpdate{
			HSCodePrefix:       hsPrefix,
			DestinationCountry: countryCode,
			Source:             "WTO_EPING",
			ProposedRuleJSON:   datatypes.JSON(ruleBytes),
			ContentHash:        hashStr,
			Status:             "PENDING",
		}

		if err := s.db.Create(&update).Error; err == nil {
			newCount++
		}
	}

	return newCount, nil
}

// ProcessCountryChapter uses Serper.dev to find the latest customs rules, replacing the broken WITS API.
func (s *ScraperService) ProcessCountryChapter(country, chapter string) (bool, error) {
	// 1. Serper Search for the exact regulations across premium portals (MacMap, TARIC, DGFT, Access2Markets)
	query := fmt.Sprintf("import regulations customs required documents site:macmap.org OR site:ec.europa.eu OR site:dgft.gov.in OR site:trade.ec.europa.eu HS Chapter %s %s 2026", chapter, country)
	results, err := s.serper.Search(query, 5)
	if err != nil {
		return false, fmt.Errorf("serper search failed: %v", err)
	}

	var rawNTMData string
	for _, res := range results {
		rawNTMData += fmt.Sprintf("Title: %s\nSnippet: %s\nLink: %s\n\n", res.Title, res.Snippet, res.Link)
	}

	// 2. Hash the raw data to check if it changed (Zero-Growth Architecture)
	hash := sha256.Sum256([]byte(rawNTMData))
	hashStr := hex.EncodeToString(hash[:])

	var existing models.ProductArchetype
	err = s.db.Where("destination_country = ? AND hs_code_prefix = ?", country, chapter).First(&existing).Error
	if err == nil {
		var lastUpdate models.ComplianceUpdate
		if err := s.db.Where("destination_country = ? AND hs_code_prefix = ?", country, chapter).Order("created_at desc").First(&lastUpdate).Error; err == nil {
			if lastUpdate.ContentHash == hashStr {
				// No change, skip completely. Save API cost and admin time.
				return false, nil
			}
		}
	}

	// 3. It changed (or is new). Send to Gemini for structuring.
	prompt := fmt.Sprintf(`You are a global trade compliance expert. Based ONLY on these live search results from official sources (MacMap, EU TARIC, India DGFT, Access2Markets) for %s importing HS chapter %s:

%s

Extract the compliance requirements into this exact JSON format. Include standard docs like Commercial_Invoice. Do not hallucinate. Only output JSON:
{
  "hs_code_prefix": "%s",
  "destination_country": "%s",
  "category_name": "Import Requirements",
  "required_documents": ["Veterinary_Certificate", "Import_License"],
  "ui_schema": {
    "type": "object",
    "properties": {
      "import_license_no": {"type": "string", "label": "Import License No"}
    }
  },
  "advisory_notes": ["Requires pre-arrival notification"],
  "special_warning": ""
}`, country, chapter, rawNTMData, chapter, country)

	structuredJSON, err := s.gemini.GenerateContent(prompt, false)
	if err != nil {
		return false, err
	}

	// Clean JSON output
	structuredJSON = CleanJSON(structuredJSON)

	// 4. Create a PENDING update for Super Admin approval
	update := models.ComplianceUpdate{
		HSCodePrefix:       chapter,
		DestinationCountry: country,
		Source:             "SERPER_GEMINI",
		ProposedRuleJSON:   datatypes.JSON([]byte(structuredJSON)),
		ContentHash:        hashStr,
		Status:             "PENDING",
	}

	if existing.ID != 0 {
		currentJSON, _ := json.Marshal(existing)
		update.CurrentRuleJSON = datatypes.JSON(currentJSON)
	}

	if err := s.db.Create(&update).Error; err != nil {
		return false, err
	}

	log.Printf("Created PENDING compliance update for %s-%s", country, chapter)
	return true, nil
}
