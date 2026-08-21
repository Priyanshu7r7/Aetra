package service

import (
	"encoding/json"
	"strings"
	"time"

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
	OFAC50Status     string
	OFAC50OwnerName  string
	OFAC50OwnershipPct float64
}

// WaitForPendingTraversals polls the database to check if any logs for the given deal/lead are still PENDING.
func WaitForPendingTraversals(db *gorm.DB, dealID uint, leadID uint, timeout time.Duration) {
	start := time.Now()
	for {
		if time.Since(start) > timeout {
			return
		}

		var count int64
		db.Model(&models.SanctionsScreeningLog{}).
			Where("(deal_id = ? OR lead_id = ?) AND ofac50_status = 'PENDING'", dealID, leadID).
			Count(&count)

		if count == 0 {
			return // All done
		}

		time.Sleep(500 * time.Millisecond)
	}
}

// jaroWinkler computes the Jaro-Winkler distance between two strings
func jaroWinkler(s1, s2 string) float64 {
	s1 = strings.ToLower(strings.TrimSpace(s1))
	s2 = strings.ToLower(strings.TrimSpace(s2))
	if s1 == s2 {
		return 1.0
	}
	len1 := len(s1)
	len2 := len(s2)
	if len1 == 0 || len2 == 0 {
		return 0.0
	}

	matchDistance := (max(len1, len2) / 2) - 1
	if matchDistance < 0 {
		matchDistance = 0
	}

	s1Matches := make([]bool, len1)
	s2Matches := make([]bool, len2)
	matches := 0
	transpositions := 0

	for i := 0; i < len1; i++ {
		start := max(0, i-matchDistance)
		end := min(i+matchDistance+1, len2)
		for j := start; j < end; j++ {
			if s2Matches[j] {
				continue
			}
			if s1[i] != s2[j] {
				continue
			}
			s1Matches[i] = true
			s2Matches[j] = true
			matches++
			break
		}
	}

	if matches == 0 {
		return 0.0
	}

	k := 0
	for i := 0; i < len1; i++ {
		if !s1Matches[i] {
			continue
		}
		for !s2Matches[k] {
			k++
		}
		if s1[i] != s2[k] {
			transpositions++
		}
		k++
	}
	transpositions /= 2

	m := float64(matches)
	jaro := (m/float64(len1) + m/float64(len2) + (m-float64(transpositions))/m) / 3.0

	// Winkler extension
	prefix := 0
	for i := 0; i < min(len1, min(len2, 4)); i++ {
		if s1[i] == s2[i] {
			prefix++
		} else {
			break
		}
	}
	jaroWinkler := jaro + (float64(prefix) * 0.1 * (1.0 - jaro))
	return jaroWinkler
}

func ScreenEntity(client *OpenSanctionsClient, name string, entityType string, contextCountry string) (ScreeningResult, error) {
	trimmedName := strings.TrimSpace(name)
	if len(trimmedName) < 3 {
		return ScreeningResult{EntityName: name, EntityType: entityType, Result: "CLEAR", Score: nil}, nil
	}

	schemaMap := map[string]string{
		"BUYER":        "Company",
		"BANK":         "Company",
		"VESSEL":       "Vessel",
		"NOTIFY_PARTY": "Company",
		"PERSON":       "Person",
	}

	schema, ok := schemaMap[entityType]
	if !ok {
		schema = "LegalEntity"
	}

	results, err := client.MatchEntity(trimmedName, schema, contextCountry)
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

	// Context-Aware Tiering (False Positive Discounting)
	if resultTier == "MATCH" {
		// 1. Discount if the entity has no 'sanction' topic (e.g. it's just a regulatory fine or PEP)
		hasSanctionTopic := false
		for _, topic := range bestMatch.Properties.Topics {
			if strings.EqualFold(topic, "sanction") {
				hasSanctionTopic = true
				break
			}
		}

		if !hasSanctionTopic {
			resultTier = "POSSIBLE"
		} else if contextCountry != "" && len(bestMatch.Properties.Country) > 0 {
			// 2. Discount if the entity has a known country list, but our context country is not in it
			matchFound := false
			for _, c := range bestMatch.Properties.Country {
				if strings.EqualFold(c, contextCountry) {
					matchFound = true
					break
				}
			}
			if !matchFound {
				resultTier = "POSSIBLE"
			}
		}
	}

	var triggeredAlias string
	highestSimilarity := -1.0

	if len(bestMatch.Properties.Alias) > 0 {
		for _, alias := range bestMatch.Properties.Alias {
			sim := jaroWinkler(trimmedName, alias)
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
		if (result.EntityType == "BUYER" || result.EntityType == "PERSON") && leadID != nil {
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

			// OFAC 50% Rule: if UBO traversal found a sanctioned owner, treat as MATCH
			if log.OFAC50Status != nil && *log.OFAC50Status == "OFAC50_MATCH" {
				status = "MATCH"
			}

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
				
				// OFAC 50% Rule
				if log.OFAC50Status != nil && *log.OFAC50Status == "OFAC50_MATCH" {
					status = "MATCH"
				}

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
