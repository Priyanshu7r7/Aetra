package service

import (
	"encoding/json"
	"strings"

	"exim-backend/internal/models"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type ScreeningResult struct {
	EntityName       string
	EntityType       string
	Result           string
	Score            *float64
	MatchedCaption   string
	MatchedID        string
	MatchedDatasets  []string
	MatchedAliases   []string
	MatchedCountries []string
	MatchedPrograms  []string
	TriggeredAlias   string
}

// getTrigrams generates trigrams for similarity scoring
func getTrigrams(s string) map[string]int {
	s = strings.ToLower(strings.TrimSpace(s))
	trigrams := make(map[string]int)
	if len(s) < 3 {
		if len(s) > 0 {
			trigrams[s] = 1
		}
		return trigrams
	}
	for i := 0; i <= len(s)-3; i++ {
		trigrams[s[i:i+3]]++
	}
	return trigrams
}

// calculateSimilarity computes the Jaccard similarity of trigrams between two strings
func calculateSimilarity(s1, s2 string) float64 {
	t1 := getTrigrams(s1)
	t2 := getTrigrams(s2)

	if len(t1) == 0 && len(t2) == 0 {
		return 0
	}

	intersection := 0
	union := 0

	for k, v1 := range t1 {
		v2 := t2[k]
		if v1 < v2 {
			intersection += v1
		} else {
			intersection += v2
		}
		union += v1
	}

	for k, v2 := range t2 {
		v1 := t1[k]
		if v1 == 0 {
			union += v2
		}
	}

	if union == 0 {
		return 0
	}
	return float64(intersection) / float64(union)
}

func ScreenEntity(client *OpenSanctionsClient, name string, entityType string) (ScreeningResult, error) {
	trimmedName := strings.TrimSpace(name)
	if len(trimmedName) < 3 {
		return ScreeningResult{EntityName: name, EntityType: entityType, Result: "CLEAR", Score: nil}, nil
	}

	schemaMap := map[string]string{
		"BUYER":        "Company",
		"BANK":         "Company",
		"VESSEL":       "Vessel",
		"NOTIFY_PARTY": "Company",
	}

	schema, ok := schemaMap[entityType]
	if !ok {
		schema = "LegalEntity"
	}

	results, err := client.MatchEntity(trimmedName, schema)
	if err != nil {
		return ScreeningResult{}, err
	}

	if len(results) == 0 {
		return ScreeningResult{EntityName: name, EntityType: entityType, Result: "CLEAR", Score: nil}, nil
	}

	var bestMatch OSMatchResult
	bestScore := -1.0
	for _, r := range results {
		if r.Score > bestScore {
			bestScore = r.Score
			bestMatch = r
		}
	}

	resultTier := "CLEAR"
	if bestScore >= 0.85 {
		resultTier = "MATCH"
	} else if bestScore >= 0.65 {
		resultTier = "POSSIBLE"
	}

	var triggeredAlias string
	highestSimilarity := -1.0

	if len(bestMatch.Properties.Alias) > 0 {
		for _, alias := range bestMatch.Properties.Alias {
			sim := calculateSimilarity(trimmedName, alias)
			if sim > highestSimilarity {
				highestSimilarity = sim
				triggeredAlias = alias
			}
		}
	} else {
		triggeredAlias = bestMatch.Caption
	}

	scorePtr := new(float64)
	*scorePtr = bestScore

	return ScreeningResult{
		EntityName:       name,
		EntityType:       entityType,
		Result:           resultTier,
		Score:            scorePtr,
		MatchedCaption:   bestMatch.Caption,
		MatchedID:        bestMatch.ID,
		MatchedDatasets:  bestMatch.Datasets,
		MatchedAliases:   bestMatch.Properties.Alias,
		MatchedCountries: bestMatch.Properties.Country,
		MatchedPrograms:  bestMatch.Properties.Program,
		TriggeredAlias:   triggeredAlias,
	}, nil
}

func stringsToJSON(strs []string) datatypes.JSON {
	if strs == nil {
		strs = []string{}
	}
	b, _ := json.Marshal(strs)
	return datatypes.JSON(b)
}

func SaveScreeningResult(
	db *gorm.DB,
	result ScreeningResult,
	dealID *uint,
	leadID *uint,
	triggeredBy *uint,
	triggerEvent string,
) (*models.SanctionsScreeningLog, error) {

	var logRecord models.SanctionsScreeningLog

	err := db.Transaction(func(tx *gorm.DB) error {
		// 1. Invalidate previous latest screening
		query := tx.Model(&models.SanctionsScreeningLog{}).
			Where("entity_type = ? AND is_latest = true", result.EntityType)

		if dealID != nil {
			query = query.Where("deal_id = ?", *dealID)
		} else if leadID != nil {
			query = query.Where("lead_id = ?", *leadID)
		}

		if err := query.Update("is_latest", false).Error; err != nil {
			return err
		}

		// 2. Save the new screening record
		logRecord = models.SanctionsScreeningLog{
			DealID:           dealID,
			LeadID:           leadID,
			EntityName:       result.EntityName,
			EntityType:       result.EntityType,
			Result:           result.Result,
			Score:            result.Score,
			MatchedCaption:   result.MatchedCaption,
			MatchedID:        result.MatchedID,
			TriggeredAlias:   result.TriggeredAlias,
			ScreenedByUser:   triggeredBy,
			TriggerEvent:     triggerEvent,
			IsLatest:         true,
			MatchedDatasets:  stringsToJSON(result.MatchedDatasets),
			MatchedAliases:   stringsToJSON(result.MatchedAliases),
			MatchedCountries: stringsToJSON(result.MatchedCountries),
			MatchedPrograms:  stringsToJSON(result.MatchedPrograms),
		}

		if err := tx.Create(&logRecord).Error; err != nil {
			return err
		}

		// 3. Update related models
		if result.EntityType == "BUYER" && leadID != nil {
			if err := tx.Model(&models.Lead{}).Where("id = ?", *leadID).
				Updates(map[string]interface{}{
					"sanctions_status":      result.Result,
					"sanctions_score":       result.Score,
					"sanctions_screened_at": logRecord.ScreenedAt,
				}).Error; err != nil {
				return err
			}
		} else if dealID != nil {
			updateMap := make(map[string]interface{})
			if result.EntityType == "BANK" {
				updateMap["bank_sanctions_status"] = result.Result
			} else if result.EntityType == "VESSEL" {
				updateMap["vessel_sanctions_status"] = result.Result
			} else if result.EntityType == "NOTIFY_PARTY" {
				updateMap["notify_party_sanctions_status"] = result.Result
			}

			// Fetch states to compute overall compliance
			var deal models.LeadProduct
			if err := tx.First(&deal, *dealID).Error; err != nil {
				return err
			}
			var lead models.Lead
			if err := tx.First(&lead, deal.LeadID).Error; err != nil {
				return err
			}

			// Apply the current transaction update locally for comparison
			if result.EntityType == "BANK" {
				deal.BankSanctionsStatus = result.Result
			} else if result.EntityType == "VESSEL" {
				deal.VesselSanctionsStatus = result.Result
			} else if result.EntityType == "NOTIFY_PARTY" {
				deal.NotifyPartySanctionsStatus = result.Result
			}

			statuses := []string{
				lead.SanctionsStatus,
				deal.BankSanctionsStatus,
				deal.VesselSanctionsStatus,
				deal.NotifyPartySanctionsStatus,
			}

			worstStatus := "UNSCREENED"
			for _, s := range statuses {
				if s == "MATCH" {
					worstStatus = "MATCH"
					break // worst possible status
				} else if s == "POSSIBLE" && worstStatus != "MATCH" {
					worstStatus = "POSSIBLE"
				} else if s == "CLEAR" && worstStatus == "UNSCREENED" {
					worstStatus = "CLEAR"
				}
			}

			updateMap["overall_compliance_status"] = worstStatus

			if err := tx.Model(&models.LeadProduct{}).Where("id = ?", *dealID).Updates(updateMap).Error; err != nil {
				return err
			}
		}
		return nil
	})

	return &logRecord, err
}

func GetDealComplianceStatus(db *gorm.DB, dealID uint, leadID uint) (map[string]string, error) {
	statusMap := map[string]string{
		"BUYER":        "UNSCREENED",
		"BANK":         "UNSCREENED",
		"VESSEL":       "UNSCREENED",
		"NOTIFY_PARTY": "UNSCREENED",
	}

	var logs []models.SanctionsScreeningLog
	if err := db.Where("(deal_id = ? OR lead_id = ?) AND is_latest = true", dealID, leadID).Find(&logs).Error; err != nil {
		return statusMap, err
	}

	for _, log := range logs {
		if _, exists := statusMap[log.EntityType]; exists {
			statusMap[log.EntityType] = log.Result
		}
	}

	return statusMap, nil
}

// RecalculateOverallComplianceStatus updates the overall_compliance_status for a deal,
// taking into account any approved FALSE_POSITIVE overrides.
func RecalculateOverallComplianceStatus(db *gorm.DB, dealID uint) error {
	var deal models.LeadProduct
	if err := db.First(&deal, dealID).Error; err != nil {
		return err
	}
	var lead models.Lead
	if err := db.First(&lead, deal.LeadID).Error; err != nil {
		return err
	}

	// Re-evaluate statuses taking overrides into account
	entities := []string{"BUYER", "BANK", "VESSEL", "NOTIFY_PARTY"}
	worstStatus := "UNSCREENED"

	for _, entityType := range entities {
		var log models.SanctionsScreeningLog
		if err := db.Where("deal_id = ? AND entity_type = ? AND is_latest = true", dealID, entityType).First(&log).Error; err == nil {
			status := log.Result

			// Check for override
			if status != "CLEAR" && status != "UNSCREENED" {
				var overrideCount int64
				db.Model(&models.SanctionsOverride{}).
					Where("screening_log_id = ? AND decision = 'FALSE_POSITIVE'", log.ID).
					Count(&overrideCount)
				
				if overrideCount > 0 {
					status = "CLEAR" // Overridden matches count as CLEAR for overall progression
				}
			}

			if status == "MATCH" {
				worstStatus = "MATCH"
			} else if status == "POSSIBLE" && worstStatus != "MATCH" {
				worstStatus = "POSSIBLE"
			} else if status == "CLEAR" && worstStatus == "UNSCREENED" {
				worstStatus = "CLEAR"
			}
		} else if entityType == "BUYER" { // Check lead-level for buyer
			if err := db.Where("lead_id = ? AND entity_type = 'BUYER' AND is_latest = true", deal.LeadID).First(&log).Error; err == nil {
				status := log.Result
				if status != "CLEAR" && status != "UNSCREENED" {
					var overrideCount int64
					db.Model(&models.SanctionsOverride{}).
						Where("screening_log_id = ? AND decision = 'FALSE_POSITIVE'", log.ID).
						Count(&overrideCount)
					if overrideCount > 0 {
						status = "CLEAR"
					}
				}
				if status == "MATCH" {
					worstStatus = "MATCH"
				} else if status == "POSSIBLE" && worstStatus != "MATCH" {
					worstStatus = "POSSIBLE"
				} else if status == "CLEAR" && worstStatus == "UNSCREENED" {
					worstStatus = "CLEAR"
				}
			}
		}
	}

	return db.Model(&models.LeadProduct{}).Where("id = ?", dealID).Update("overall_compliance_status", worstStatus).Error
}
