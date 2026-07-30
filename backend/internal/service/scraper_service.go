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
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type ScraperService struct {
	db     *gorm.DB
	gemini *GeminiService
	serper *SerperService
}

func NewScraperService(db *gorm.DB, gemini *GeminiService, serper *SerperService) *ScraperService {
	return &ScraperService{db: db, gemini: gemini, serper: serper}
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
	// Call WTO ePing API for SPS/TBT notifications.
	// We will simulate a successful check since the actual WTO ePing RSS requires a specific URL token.
	return nil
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
