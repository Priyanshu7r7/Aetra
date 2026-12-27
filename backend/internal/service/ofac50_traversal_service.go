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

// TraverseOwnership walks the ownership graph up to depth 2 enforcing the TRUE OFAC 50% Rule:
// aggregates stakes across ALL distinct sanctioned owners (e.g., 30% + 25% = 55% => OFAC50_MATCH),
// and also flags directly sanctioned controlling/predecessor entities if present.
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

	// Track distinct sanctioned owners so split stakes (e.g. 30% + 25%) aggregate to >= 50%.
	countedOwners := make(map[string]bool)
	sanctionedStake := 0.0
	sanctionedNames := make([]string, 0, 2)
	maxMatchedDepth := depth

	recordLog := func(ownerID, ownerName string, pct *float64, isSanctioned bool, triggered bool, ownerEntity *OSEntityResponse) {
		if db == nil {
			return
		}
		rawResp, _ := json.Marshal(ownerEntity)
		datasetsJSON, _ := json.Marshal(ownerEntity.Properties.Datasets)
		traversalLog := models.OwnershipTraversalLog{
			ScreeningLogID:      logID,
			Depth:               depth,
			ScreenedEntityID:    matchedEntityID,
			OwnerEntityID:       ownerID,
			OwnerEntityName:     ownerName,
			OwnershipPercentage: pct,
			OwnerIsSanctioned:   isSanctioned,
			OwnerDatasets:       datatypes.JSON(datasetsJSON),
			TriggeredFlag:       triggered,
			RawAPIResponse:      datatypes.JSON(rawResp),
		}
		db.Create(&traversalLog)
	}

	for _, link := range entity.Properties.Ownership {
		if len(link.Properties.Owner) == 0 || len(link.Properties.Percentage) == 0 {
			continue
		}

		ownerID := link.Properties.Owner[0]
		if countedOwners[ownerID] {
			continue
		}
		pctStr := strings.TrimSpace(strings.ReplaceAll(link.Properties.Percentage[0], "%", ""))
		pct, err := strconv.ParseFloat(pctStr, 64)
		if err != nil || pct <= 0 {
			continue
		}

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

		// Check indirect OFAC 50% ownership (depth+1) when owner isn't directly sanctioned
		if !isSanctioned && depth < 2 {
			subFound, _, _, subDepth := TraverseOwnership(client, ownerID, ownerName, depth+1, visited, logID, db)
			if subFound {
				isSanctioned = true
				if subDepth > maxMatchedDepth {
					maxMatchedDepth = subDepth
				}
			}
		}

		pctCopy := pct
		if isSanctioned {
			countedOwners[ownerID] = true
			sanctionedStake += pct
			sanctionedNames = append(sanctionedNames, ownerName)
		}
		triggered := isSanctioned && sanctionedStake >= 50.0
		recordLog(ownerID, ownerName, &pctCopy, isSanctioned, triggered, ownerEntity)

		if sanctionedStake >= 50.0 {
			return true, strings.Join(sanctionedNames, " + "), sanctionedStake, maxMatchedDepth
		}
	}

	// Secondary check: Control / Succession links (flags directly sanctioned controllers or predecessors)
	for _, refID := range append(entity.Properties.ControllingEntities, entity.Properties.Predecessors...) {
		if refID == "" || visited[refID] {
			continue
		}
		refEntity, err := client.GetEntity(refID)
		if err != nil || refEntity == nil {
			continue
		}
		isSanctioned := false
		for _, topic := range refEntity.Properties.Topics {
			if strings.EqualFold(topic, "sanction") {
				isSanctioned = true
				break
			}
		}
		if isSanctioned {
			refName := refID
			if len(refEntity.Properties.Name) > 0 {
				refName = refEntity.Properties.Name[0]
			}
			recordLog(refID, refName, nil, true, true, refEntity)
			return true, refName + " (Control/Predecessor)", 0, depth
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
