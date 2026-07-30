package service

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"exim-backend/internal/models"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type RssMonitorService struct {
	db     *gorm.DB
	gemini *GeminiService
}

func NewRssMonitorService(db *gorm.DB, gemini *GeminiService) *RssMonitorService {
	return &RssMonitorService{db: db, gemini: gemini}
}

// PollRSSFeeds checks customs RSS feeds for emergency bans
func (s *RssMonitorService) PollRSSFeeds() {
	// Simulator: pretend we fetched a new alert from US CBP CSMS RSS feed
	alertText := "U.S. CBP has issued an immediate suspension of all poultry imports (Chapter 02) from Region X due to avian influenza outbreak."
	sourceURL := "https://www.cbp.gov/newsroom/rss/alert-123"

	// Deduplication
	var count int64
	s.db.Model(&models.EmergencyAlert{}).Where("source_url = ?", sourceURL).Count(&count)
	if count > 0 {
		return // Already processed
	}

	s.ClassifyAlert(alertText, sourceURL)
}

func (s *RssMonitorService) ClassifyAlert(alertText, sourceURL string) {
	prompt := fmt.Sprintf(`Analyze this customs RSS alert: "%s"
Does this alert announce an IMMEDIATE import ban, suspension, or emergency action? 
If YES, return strictly this JSON: {"is_emergency": true, "hs_codes_affected": ["02"], "country": "US"}
If NO, return: {"is_emergency": false}`, alertText)

	resp, err := s.gemini.GenerateContent(prompt, false)
	if err != nil {
		log.Printf("Gemini RSS classification failed: %v", err)
		return
	}

	// Clean JSON
	resp = strings.TrimSpace(resp)
	resp = strings.TrimPrefix(resp, "```json")
	resp = strings.TrimPrefix(resp, "```")
	resp = strings.TrimSuffix(resp, "```")

	type AlertResult struct {
		IsEmergency     bool     `json:"is_emergency"`
		HSCodesAffected []string `json:"hs_codes_affected"`
		Country         string   `json:"country"`
	}

	var result AlertResult
	if err := json.Unmarshal([]byte(resp), &result); err != nil {
		log.Printf("Failed to parse Gemini RSS result: %v", err)
		return
	}

	if result.IsEmergency {
		hsJSON, _ := json.Marshal(result.HSCodesAffected)
		alert := models.EmergencyAlert{
			Country:         result.Country,
			HSCodesAffected: datatypes.JSON(hsJSON),
			AlertText:       alertText,
			SourceURL:       sourceURL,
			IsActive:        true,
		}

		s.db.Create(&alert)
		log.Printf("🚨 EMERGENCY ALERT CREATED: %s", alertText)

		s.BroadcastEmergency(alert)
	}
}

func (s *RssMonitorService) BroadcastEmergency(alert models.EmergencyAlert) {
	// Stub for WebSocket broadcast to active frontend users
	log.Printf("Broadcasting alert to active sessions for %s", alert.Country)
}
