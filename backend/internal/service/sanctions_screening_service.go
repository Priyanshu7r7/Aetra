package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/service/ledger"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type ScreeningResult struct {
	EntityName         string
	EntityType         string
	Result             string
	EngineMode         string
	ErrorMessage       string
	Score              *float64
	MatchedCaption     string
	MatchedID          string
	MatchedDatasets    []string
	MatchedAliases     []string
	MatchedCountries   []string
	MatchedPrograms    []string
	TriggeredAlias     string
	OFAC50Status       string
	OFAC50OwnerName    string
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

var corporateSuffixes = []string{
	"pvt. ltd.", "pvt ltd", "private limited", "l.l.c.", "llc", "ltd.", "ltd",
	"limited", "inc.", "inc", "corp.", "corp", "gmbh", "fze", "fzc", "plc", "co.", "co", "s.a.", "sa",
}

func stripCorporateSuffixes(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	for _, suffix := range corporateSuffixes {
		if strings.HasSuffix(s, " "+suffix) {
			s = strings.TrimSpace(strings.TrimSuffix(s, " "+suffix))
		}
	}
	return s
}

func matchesCountryContext(matchCountries []string, contextCountry string) bool {
	ctxISO := normalizeCountryISO2(contextCountry)
	ctxRaw := strings.TrimSpace(contextCountry)
	if ctxISO == "" && ctxRaw == "" {
		return false
	}
	for _, c := range matchCountries {
		if strings.EqualFold(c, ctxRaw) || (ctxISO != "" && strings.EqualFold(normalizeCountryISO2(c), ctxISO)) {
			return true
		}
	}
	return false
}

func sanctionsStatusRank(status string) int {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "MATCH":
		return 5
	case "POSSIBLE":
		return 4
	case "ERROR":
		return 3
	case "CLEAR":
		return 2
	default: // UNSCREENED
		return 1
	}
}

func worstSanctionsStatus(statuses []string) string {
	worst := "UNSCREENED"
	bestRank := 1
	for _, s := range statuses {
		r := sanctionsStatusRank(s)
		if r > bestRank {
			bestRank = r
			worst = strings.ToUpper(strings.TrimSpace(s))
		}
	}
	return worst
}

func ScreenEntity(client *OpenSanctionsClient, name string, entityType string, contextCountry string) (ScreeningResult, error) {
	return ScreenEntityWithIdentifiers(client, name, entityType, contextCountry, "", "")
}

func ScreenEntityWithIdentifiers(client *OpenSanctionsClient, name string, entityType string, contextCountry string, taxNumber string, regNumber string) (ScreeningResult, error) {
	return screenEntityCore(client, name, entityType, contextCountry, taxNumber, regNumber, false)
}

// ResolveDealVesselIMOAndName inspects the deal and ALL of its shipments to pick the
// highest-risk vessel IMO (preferring MATCH, then POSSIBLE, then first non-empty IMO)
// so shipment #2/#3 can never hide a sanctioned vessel during manual, auto, or cron checks.
func ResolveDealVesselIMOAndName(db *gorm.DB, osClient *OpenSanctionsClient, deal models.LeadProduct) (string, string) {
	vesselName := strings.TrimSpace(deal.VesselName)
	var firstIMO, firstIMOName string
	var possibleIMO, possibleName string

	var ships []models.Shipment
	if db != nil && db.Where("product_id = ?", deal.ID).Order("id ASC").Find(&ships).Error == nil {
		for _, sh := range ships {
			shName := strings.TrimSpace(sh.VesselName)
			shIMO := strings.TrimSpace(sh.VesselImo)
			if vesselName == "" && shName != "" {
				vesselName = shName
			}
			if shIMO == "" {
				continue
			}
			if firstIMO == "" {
				firstIMO = shIMO
				firstIMOName = shName
			}
			if osClient != nil {
				if r, err := ScreenEntityLocalOnlyWithIDs(osClient, shName, "VESSEL", deal.DestinationCountry, shIMO, ""); err == nil {
					if r.Result == "MATCH" {
						if shName != "" {
							return shName, shIMO
						}
						return vesselName, shIMO
					}
					if r.Result == "POSSIBLE" && possibleIMO == "" {
						possibleIMO = shIMO
						possibleName = shName
					}
				}
			}
		}
	}

	if possibleIMO != "" {
		if possibleName != "" {
			return possibleName, possibleIMO
		}
		return vesselName, possibleIMO
	}
	if firstIMO != "" && vesselName == "" && firstIMOName != "" {
		return firstIMOName, firstIMO
	}
	return vesselName, firstIMO
}

// ScreenEntityLocalOnlyWithIDs checks entity name + exact IMO (7-digit) or SWIFT/BIC (8/11-char)
// exclusively against local official watchlists with zero OpenSanctions API calls.
func ScreenEntityLocalOnlyWithIDs(client *OpenSanctionsClient, name string, entityType string, contextCountry string, exactIMO string, exactSWIFT string) (ScreeningResult, error) {
	return screenEntityCoreWithIDs(client, name, entityType, contextCountry, "", "", exactIMO, exactSWIFT, true)
}

// ScreenEntityLocalOnly checks the entity exclusively against local synced official government
// watchlists (OFAC, UK FCDO, EU FSF, UN SC) with zero OpenSanctions API credit consumption.
func ScreenEntityLocalOnly(client *OpenSanctionsClient, name string, entityType string, contextCountry string) (ScreeningResult, error) {
	return ScreenEntityWithIdentifiersLocalOnly(client, name, entityType, contextCountry, "", "")
}

// ScreenEntityWithIdentifiersLocalOnly checks entity name + Tax/Registration ID exclusively
// against local official watchlists with zero OpenSanctions API calls.
func ScreenEntityWithIdentifiersLocalOnly(client *OpenSanctionsClient, name string, entityType string, contextCountry string, taxNumber string, regNumber string) (ScreeningResult, error) {
	return screenEntityCoreWithIDs(client, name, entityType, contextCountry, taxNumber, regNumber, "", "", true)
}

func screenEntityCore(client *OpenSanctionsClient, name string, entityType string, contextCountry string, taxNumber string, regNumber string, localOnly bool) (ScreeningResult, error) {
	return screenEntityCoreWithIDs(client, name, entityType, contextCountry, taxNumber, regNumber, "", "", localOnly)
}

func screenEntityCoreWithIDs(client *OpenSanctionsClient, name string, entityType string, contextCountry string, taxNumber string, regNumber string, exactIMO string, exactSWIFT string, localOnly bool) (ScreeningResult, error) {
	trimmedName := strings.TrimSpace(name)
	engineMode := EngineModeLive
	if localOnly {
		engineMode = EngineModeGovLists
	} else if client != nil {
		engineMode = client.EngineMode()
	}
	if len(trimmedName) < 3 && strings.TrimSpace(exactIMO) == "" && strings.TrimSpace(exactSWIFT) == "" {
		return ScreeningResult{EntityName: name, EntityType: entityType, Result: "CLEAR", EngineMode: engineMode, Score: nil}, nil
	}
	if client == nil {
		return ScreeningResult{
			EntityName:   name,
			EntityType:   entityType,
			Result:       "ERROR",
			EngineMode:   EngineModeAPIError,
			ErrorMessage: "OpenSanctions client is not initialized",
		}, fmt.Errorf("opensanctions client is nil")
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

	var results []OSMatchResult
	var usedMode string
	var err error
	if localOnly {
		results, usedMode, err = client.MatchEntityLocalOnlyWithIDs(trimmedName, schema, contextCountry, taxNumber, regNumber, exactIMO, exactSWIFT)
	} else {
		results, usedMode, err = client.MatchEntityWithIdentifiers(trimmedName, schema, contextCountry, taxNumber, regNumber)
	}
	if usedMode != "" {
		engineMode = usedMode
	}
	if err != nil {
		return ScreeningResult{
			EntityName:   name,
			EntityType:   entityType,
			Result:       "ERROR",
			EngineMode:   EngineModeAPIError,
			ErrorMessage: err.Error(),
		}, err
	}

	var bestMatch OSMatchResult
	bestScore := -1.0
	for _, r := range results {
		if r.Score < 0.65 {
			continue
		}
		// Person false-positive suppression: require >= 0.78 OR matching country when in [0.65, 0.77]
		if entityType == "PERSON" && r.Score < 0.78 && contextCountry != "" && len(r.Properties.Country) > 0 && !matchesCountryContext(r.Properties.Country, contextCountry) {
			continue
		}
		if r.Score > bestScore {
			bestScore = r.Score
			bestMatch = r
		}
	}

	if bestScore < 0.65 {
		return ScreeningResult{EntityName: name, EntityType: entityType, Result: "CLEAR", EngineMode: engineMode, Score: nil}, nil
	}

	resultTier := "POSSIBLE"
	matchThreshold := 0.85
	if engineMode == EngineModeGovLists {
		matchThreshold = 0.88
	}
	if bestScore >= matchThreshold {
		resultTier = "MATCH"
	}

	isExactDeterministicID := bestScore >= 1.0 && bestMatch.Match &&
		len(bestMatch.Properties.Alias) > 0 &&
		(strings.HasPrefix(bestMatch.Properties.Alias[0], "IMO ") ||
			strings.HasPrefix(bestMatch.Properties.Alias[0], "SWIFT ") ||
			strings.HasPrefix(bestMatch.Properties.Alias[0], "ID "))

	// Context-Aware Tiering (False Positive Discounting)
	// NEVER downgrade an exact deterministic IMO or SWIFT/BIC sanctions hit because the deal's
	// destination country (e.g. transit hub AE) differs from the ship/bank's country (e.g. IR/RU).
	if resultTier == "MATCH" && !isExactDeterministicID {
		hasSanctionTopic := false
		for _, topic := range bestMatch.Properties.Topics {
			if strings.EqualFold(topic, "sanction") {
				hasSanctionTopic = true
				break
			}
		}

		if !hasSanctionTopic {
			resultTier = "POSSIBLE"
		} else if contextCountry != "" && len(bestMatch.Properties.Country) > 0 && !matchesCountryContext(bestMatch.Properties.Country, contextCountry) {
			resultTier = "POSSIBLE"
		}
	}

	var triggeredAlias string
	highestSimilarity := -1.0
	strippedQuery := stripCorporateSuffixes(trimmedName)

	if isExactDeterministicID {
		triggeredAlias = bestMatch.Properties.Alias[0]
	} else if len(bestMatch.Properties.Alias) > 0 {
		for _, alias := range bestMatch.Properties.Alias {
			sim := jaroWinkler(trimmedName, alias)
			if entityType != "PERSON" && strippedQuery != "" {
				if altSim := jaroWinkler(strippedQuery, stripCorporateSuffixes(alias)); altSim > sim {
					sim = altSim
				}
			}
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
		EngineMode:       engineMode,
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

		engineMode := result.EngineMode
		if engineMode == "" {
			engineMode = EngineModeLive
		}

		billingTier := BillingTierIncluded
		if triggerEvent == "CRON_RESCAN" || triggerEvent == "CRON_ELEVATED" {
			billingTier = BillingTierSystemMonitor
		} else if result.Result == "ERROR" {
			billingTier = BillingTierFailedNoCharge
		}

		// 2. Save the new screening record
		logRecord = models.SanctionsScreeningLog{
			DealID:           dealID,
			LeadID:           leadID,
			EntityName:       result.EntityName,
			EntityType:       result.EntityType,
			Result:           result.Result,
			EngineMode:       engineMode,
			ErrorMessage:     result.ErrorMessage,
			TokensUsed:       0,
			BillingTier:      billingTier,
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
			var leadStatuses []string
			var siblingLogs []models.SanctionsScreeningLog
			if err := tx.Where("lead_id = ? AND entity_type IN ('BUYER','PERSON') AND is_latest = true", *leadID).Find(&siblingLogs).Error; err == nil {
				for _, sl := range siblingLogs {
					leadStatuses = append(leadStatuses, sl.Result)
				}
			}
			if len(leadStatuses) == 0 {
				leadStatuses = append(leadStatuses, result.Result)
			}
			worstLeadStatus := worstSanctionsStatus(leadStatuses)

			if err := tx.Model(&models.Lead{}).Where("id = ?", *leadID).
				Updates(map[string]interface{}{
					"sanctions_status":      worstLeadStatus,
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
			worstStatus := worstSanctionsStatus(statuses)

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
		"PERSON":       "UNSCREENED",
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

// effectiveEntityStatus returns an entity log's effective compliance status (considering OFAC50, CONFIRMED_MATCH, and FALSE_POSITIVE overrides).
func effectiveEntityStatus(db *gorm.DB, log models.SanctionsScreeningLog) (string, bool) {
	status := log.Result
	if log.OFAC50Status != nil && *log.OFAC50Status == "OFAC50_MATCH" {
		status = "MATCH"
	}
	if status != "CLEAR" && status != "UNSCREENED" {
		var fpCount int64
		db.Model(&models.SanctionsOverride{}).
			Where("screening_log_id = ? AND decision = 'FALSE_POSITIVE'", log.ID).
			Count(&fpCount)
		if fpCount > 0 {
			return "CLEAR", true
		}
		var confirmedCount int64
		db.Model(&models.SanctionsOverride{}).
			Where("screening_log_id = ? AND decision = 'CONFIRMED_MATCH'", log.ID).
			Count(&confirmedCount)
		if confirmedCount > 0 {
			return "MATCH", false
		}
	}
	return status, false
}

// SyncLeadAndDealsFromBuyerScreening synchronizes a contact's effective BUYER + PERSON sanctions status
// to lead.Status (promoting CLEAR -> verified while preserving explicit 'scam' flags) and
// refreshes compliance status + Deal Health on every active deal for that buyer.
func SyncLeadAndDealsFromBuyerScreening(db *gorm.DB, leadID uint) error {
	return SyncLeadAndDealsFromBuyerScreeningWithActor(db, leadID, ledger.ActorContext{SourceEngine: ledger.SourceSanctionsEngine})
}

// SyncLeadAndDealsFromBuyerScreeningWithActor attributes any resulting deal compliance status changes
// to a real user when triggered manually from the UI, while keeping background syncs system-attributed.
func SyncLeadAndDealsFromBuyerScreeningWithActor(db *gorm.DB, leadID uint, actor ledger.ActorContext) error {
	var lead models.Lead
	if err := db.First(&lead, leadID).Error; err != nil {
		return err
	}

	var leadLogs []models.SanctionsScreeningLog
	effectiveStatuses := []string{}
	if err := db.Where("lead_id = ? AND entity_type IN ('BUYER','PERSON') AND is_latest = true", leadID).Find(&leadLogs).Error; err == nil {
		for _, lg := range leadLogs {
			eff, _ := effectiveEntityStatus(db, lg)
			effectiveStatuses = append(effectiveStatuses, eff)
		}
	}
	effectiveStatus := worstSanctionsStatus(effectiveStatuses)

	leadUpdates := map[string]interface{}{
		"sanctions_status": effectiveStatus,
	}
	// Never automatically clear an explicit manual 'scam' flag, and never verify on ERROR/UNSCREENED.
	if strings.ToLower(strings.TrimSpace(lead.Status)) != "scam" {
		switch effectiveStatus {
		case "CLEAR":
			leadUpdates["status"] = "verified"
		case "POSSIBLE", "MATCH", "ERROR":
			leadUpdates["status"] = "potential"
		}
	}
	if err := db.Model(&models.Lead{}).Where("id = ?", leadID).Updates(leadUpdates).Error; err != nil {
		return err
	}

	var activeDeals []models.LeadProduct
	if err := db.Select("id").Where("lead_id = ? AND deleted_at IS NULL", leadID).Find(&activeDeals).Error; err == nil {
		for _, d := range activeDeals {
			_ = RecalculateOverallComplianceStatusWithActor(db, d.ID, actor)
		}
	}
	return nil
}

// ScreenLeadBuyer runs dual BUYER (Organization) + PERSON (Contact) screening with fail-closed ERROR logging,
// OSINT adverse media check, OFAC 50% UBO traversal, and syncs lead + deal statuses.
func ScreenLeadBuyer(
	db *gorm.DB,
	osClient *OpenSanctionsClient,
	serper *SerperService,
	gemini *GeminiService,
	leadID uint,
	userID uint,
	countryHint string,
	triggerEvent string,
) (*models.SanctionsScreeningLog, error) {
	var lead models.Lead
	if err := db.First(&lead, leadID).Error; err != nil {
		return nil, err
	}

	orgName := strings.TrimSpace(lead.OrganizationName)
	personName := strings.TrimSpace(lead.ContactName)
	buyerName := orgName
	if buyerName == "" {
		buyerName = personName
	}
	if buyerName == "" {
		return nil, fmt.Errorf("buyer organization or contact name is required for screening")
	}

	buyerCountry := strings.TrimSpace(countryHint)
	if buyerCountry == "" {
		buyerCountry = strings.TrimSpace(lead.BuyerCountry)
	}

	var maxDealValue float64
	var deals []models.LeadProduct
	if err := db.Select("target_price, estimated_qty, destination_country").
		Where("lead_id = ? AND deleted_at IS NULL", lead.ID).Find(&deals).Error; err == nil {
		for _, d := range deals {
			val := d.TargetPrice * d.EstimatedQty
			if val > maxDealValue {
				maxDealValue = val
			}
			if buyerCountry == "" && strings.TrimSpace(d.DestinationCountry) != "" {
				buyerCountry = strings.TrimSpace(d.DestinationCountry)
			}
		}
	}

	// 1. Screen Company (BUYER) with Tax/Reg numbers — fail closed on API errors
	buyerRes, _ := ScreenEntityWithIdentifiers(osClient, buyerName, "BUYER", buyerCountry, lead.TaxID, lead.RegistrationNumber)
	buyerLog, err := SaveScreeningResult(db, buyerRes, nil, &lead.ID, &userID, triggerEvent)
	if err != nil {
		return nil, err
	}

	// 2. Screen Key Person (PERSON) if distinct from BUYER entity
	if orgName != "" && personName != "" && !strings.EqualFold(orgName, personName) {
		personRes, _ := ScreenEntity(osClient, personName, "PERSON", buyerCountry)
		if _, err := SaveScreeningResult(db, personRes, nil, &lead.ID, &userID, triggerEvent); err != nil {
			return nil, err
		}
	}

	// 3. Run Adverse Media OSINT (synchronously on MANUAL trigger so UI sees results right away)
	probeDeal := models.LeadProduct{DestinationCountry: buyerCountry, TargetPrice: maxDealValue, EstimatedQty: 1}
	runOSINTNow := triggerEvent == "MANUAL" || ShouldRunOSINT(buyerRes, probeDeal)
	if runOSINTNow && serper != nil && gemini != nil {
		executeOSINT := func(logID uint, currentLead models.Lead, searchName, ctry string) {
			osintRes, _ := RunAdverseMediaSearch(serper, gemini, searchName, ctry)
			if osintRes != nil {
				b, _ := json.Marshal(osintRes)
				db.Model(&models.SanctionsScreeningLog{}).Where("id = ?", logID).Update("osint_result", b)
				if osintRes.Risk == "HIGH" {
					db.Model(&models.Lead{}).Where("id = ? AND sanctions_status = 'CLEAR'", currentLead.ID).Update("sanctions_status", "POSSIBLE")
					_ = SyncLeadAndDealsFromBuyerScreening(db, currentLead.ID)
				}
			}
		}
		if triggerEvent == "MANUAL" {
			executeOSINT(buyerLog.ID, lead, buyerName, buyerCountry)
		} else {
			go executeOSINT(buyerLog.ID, lead, buyerName, buyerCountry)
		}
	} else if triggerEvent == "MANUAL" {
		osintRes, _ := RunAdverseMediaSearch(serper, gemini, buyerName, buyerCountry)
		if osintRes != nil {
			b, _ := json.Marshal(osintRes)
			db.Model(&models.SanctionsScreeningLog{}).Where("id = ?", buyerLog.ID).Update("osint_result", b)
		}
	}

	if buyerRes.EngineMode == EngineModeLive && buyerRes.MatchedID != "" && buyerRes.Score != nil && *buyerRes.Score >= 0.85 && osClient != nil {
		go TraverseOwnershipAsync(osClient, buyerRes.MatchedID, buyerLog.ID, db)
	}

	if strings.EqualFold(strings.TrimSpace(triggerEvent), "MANUAL") && userID > 0 {
		actor := ledger.ResolveActorFromDB(db, userID, lead.FirmID, "", ledger.SourceUserUI, "")
		_ = SyncLeadAndDealsFromBuyerScreeningWithActor(db, lead.ID, actor)
	} else {
		_ = SyncLeadAndDealsFromBuyerScreening(db, lead.ID)
	}
	return buyerLog, nil
}

// RecalculateOverallComplianceStatus updates the overall_compliance_status for a deal,
// taking into account any approved FALSE_POSITIVE overrides.
func RecalculateOverallComplianceStatus(db *gorm.DB, dealID uint) error {
	return RecalculateOverallComplianceStatusWithActor(db, dealID, ledger.ActorContext{SourceEngine: ledger.SourceSanctionsEngine})
}

// RecalculateOverallComplianceStatusWithActor updates overall_compliance_status and attributes
// ledger changes strictly to the human actor when called from a manual UI action.
func RecalculateOverallComplianceStatusWithActor(db *gorm.DB, dealID uint, actor ledger.ActorContext) error {
	var deal models.LeadProduct
	if err := db.First(&deal, dealID).Error; err != nil {
		return err
	}
	var lead models.Lead
	if err := db.First(&lead, deal.LeadID).Error; err != nil {
		return err
	}

	entities := []string{"BUYER", "PERSON", "BANK", "VESSEL", "NOTIFY_PARTY"}
	collected := make([]string, 0, len(entities))

	for _, entityType := range entities {
		var log models.SanctionsScreeningLog
		found := false
		if entityType == "BUYER" || entityType == "PERSON" {
			if err := db.Where("lead_id = ? AND entity_type = ? AND is_latest = true", deal.LeadID, entityType).First(&log).Error; err == nil {
				found = true
			}
		} else if err := db.Where("deal_id = ? AND entity_type = ? AND is_latest = true", dealID, entityType).First(&log).Error; err == nil {
			found = true
		}
		if !found {
			continue
		}

		status, _ := effectiveEntityStatus(db, log)
		collected = append(collected, status)
	}
	worstStatus := worstSanctionsStatus(collected)

	oldStatus := deal.OverallComplianceStatus
	if err := db.Model(&models.LeadProduct{}).Where("id = ?", dealID).Update("overall_compliance_status", worstStatus).Error; err != nil {
		return err
	}
	if oldStatus != worstStatus {
		diffJSON, _ := json.Marshal([]models.FieldDiff{{
			Field: "overall_compliance_status",
			Label: "Sanctions Compliance Status",
			Old:   oldStatus,
			New:   worstStatus,
		}})
		isManualHuman := actor.UserID > 0 && strings.EqualFold(strings.TrimSpace(actor.SourceEngine), ledger.SourceUserUI)
		activityType := "Sanctions Screening"
		resolvedActor := ledger.ResolveActorFromDB(db, 0, 0, "system", ledger.SourceSanctionsEngine, "")
		if isManualHuman {
			activityType = "Manual Screening"
			resolvedActor = actor
			if resolvedActor.Name == "" {
				resolvedActor = ledger.ResolveActorFromDB(db, actor.UserID, lead.FirmID, actor.Role, ledger.SourceUserUI, actor.ClientIP)
			}
		}
		_, _ = NewDealLedgerService(db).AppendEvent(AppendLedgerEventInput{
			ProductID:    dealID,
			StageID:      deal.PipelineStage,
			EventClass:   models.EventClassComplianceAudit,
			Visibility:   models.VisibilityComplianceLocked,
			Platform:     "System Audit",
			ActivityType: activityType,
			Direction:    "INTERNAL",
			Outcome:      worstStatus,
			Summary:      fmt.Sprintf("Sanctions compliance status updated from %s to %s", oldStatus, worstStatus),
			DiffJSON:     string(diffJSON),
			Actor:        resolvedActor,
		})
	} else {
		_ = RecalculateDealHealthDB(db, dealID)
	}
	return nil
}
