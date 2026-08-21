package service

import (
	"encoding/json"
	"log"
	"os"
	"strconv"
	"strings"

	"exim-backend/internal/models"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// TraverseOwnership walks the ownership graph up to depth 2 looking for a sanctioned owner (>=50%).
func TraverseOwnership(client *OpenSanctionsClient, matchedEntityID string, matchedEntityName string, depth int, visited map[string]bool, logID uint, db *gorm.DB) (bool, string, float64, int) {
	if depth > 2 {
		return false, "", 0, 0
	}

	if visited[matchedEntityID] {
		return false, "", 0, 0
	}
	visited[matchedEntityID] = true

	entity, err := client.GetEntity(matchedEntityID)
	if err != nil || entity == nil {
		log.Printf("[OFAC50] Error fetching entity %s: %v", matchedEntityID, err)
		return false, "", 0, 0
	}

	for _, link := range entity.Properties.Ownership {
		if len(link.Properties.Owner) == 0 || len(link.Properties.Percentage) == 0 {
			continue
		}

		ownerID := link.Properties.Owner[0]
		pctStr := link.Properties.Percentage[0]
		// Clean percentage string (e.g., "60%", "60.5")
		pctStr = strings.ReplaceAll(pctStr, "%", "")
		pctStr = strings.TrimSpace(pctStr)
		
		pct, err := strconv.ParseFloat(pctStr, 64)
		if err != nil || pct < 50.0 {
			continue // Skip if unparseable or < 50%
		}

		// Fetch owner entity
		ownerEntity, err := client.GetEntity(ownerID)
		if err != nil || ownerEntity == nil {
			continue
		}

		ownerName := ownerID
		if len(ownerEntity.Properties.Name) > 0 {
			ownerName = ownerEntity.Properties.Name[0]
		}

		isSanctioned := false
		for _, topic := range ownerEntity.Properties.Topics {
			if strings.EqualFold(topic, "sanction") {
				isSanctioned = true
				break
			}
		}

		// Save the raw traversal evidence
		rawResp, _ := json.Marshal(ownerEntity)
		datasetsJSON, _ := json.Marshal(ownerEntity.Properties.Datasets)

		traversalLog := models.OwnershipTraversalLog{
			ScreeningLogID:      logID,
			Depth:               depth,
			ScreenedEntityID:    matchedEntityID,
			OwnerEntityID:       ownerID,
			OwnerEntityName:     ownerName,
			OwnershipPercentage: &pct,
			OwnerIsSanctioned:   isSanctioned,
			OwnerDatasets:       datatypes.JSON(datasetsJSON),
			TriggeredFlag:       isSanctioned,
			RawAPIResponse:      datatypes.JSON(rawResp),
		}
		db.Create(&traversalLog)

		if isSanctioned {
			return true, ownerName, pct, depth
		}

		// Recurse to next level
		found, foundName, foundPct, foundDepth := TraverseOwnership(client, ownerID, ownerName, depth+1, visited, logID, db)
		if found {
			return true, foundName, foundPct, foundDepth
		}
	}

	return false, "", 0, 0
}

// TraverseOwnershipAsync is the goroutine entrypoint.
func TraverseOwnershipAsync(client *OpenSanctionsClient, matchedEntityID string, logID uint, db *gorm.DB) {
	// Feature Flag check
	if os.Getenv("OFAC_50_TRAVERSAL_ENABLED") != "true" {
		return
	}

	log.Printf("[OFAC50] Starting traversal for screening log %d (Entity %s)", logID, matchedEntityID)

	// 1. Mark as PENDING
	pendingStatus := "PENDING"
	db.Model(&models.SanctionsScreeningLog{}).Where("id = ?", logID).Update("ofac50_status", pendingStatus)

	visited := make(map[string]bool)
	found, ownerName, pct, depth := TraverseOwnership(client, matchedEntityID, matchedEntityID, 1, visited, logID, db)

	// 2. Save final outcome
	status := "CLEAR"
	var updates map[string]interface{}
	
	if found {
		status = "OFAC50_MATCH"
		updates = map[string]interface{}{
			"ofac50_status":          status,
			"ofac50_owner_name":      ownerName,
			"ofac50_ownership_pct":   pct,
			"ofac50_traversal_depth": depth,
		}
		log.Printf("[OFAC50] ⚠️ MATCH FOUND for log %d: %s owns %.2f%% at depth %d", logID, ownerName, pct, depth)
	} else {
		updates = map[string]interface{}{
			"ofac50_status": status,
		}
		log.Printf("[OFAC50] Clear for log %d", logID)
	}

	db.Model(&models.SanctionsScreeningLog{}).Where("id = ?", logID).Updates(updates)

	// 3. Recalculate Deal compliance status if it's a match
	if found {
		var sLog models.SanctionsScreeningLog
		if err := db.First(&sLog, logID).Error; err == nil && sLog.DealID != nil {
			RecalculateOverallComplianceStatus(db, *sLog.DealID)
		}
	}
}
