package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"exim-backend/internal/compliance"
	"exim-backend/internal/models"
	"exim-backend/internal/service/ledger"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type RedFlag struct {
	PatternCode      string `json:"pattern_code"`
	PatternName      string `json:"pattern_name"`
	Severity         string `json:"severity"` // 'HIGH', 'MEDIUM'
	Explanation      string `json:"explanation"`
	ActionRequired   string `json:"action_required"`
	Acknowledged     bool   `json:"acknowledged,omitempty"`
	AcknowledgedBy   string `json:"acknowledged_by,omitempty"`
	AcknowledgedNote string `json:"acknowledged_note,omitempty"`
	AcknowledgedAt   string `json:"acknowledged_at,omitempty"`
}

var HIGH_RISK_TRANSIT_HUBS = map[string]bool{
	"AE": true, "TR": true, "GE": true, "AM": true, "KZ": true,
	"RS": true, "UZ": true, "TM": true, "AZ": true, "BY": true,
}

var SANCTIONED_COUNTRIES = map[string]bool{
	"IR": true, "KP": true, "CU": true, "SY": true, "RU": true,
	"BY": true, "MM": true, "VE": true, "YE": true, "SD": true, "ZW": true,
}

var DUAL_USE_HS_CHAPTERS = map[string]bool{
	"28": true, "29": true, "30": true, "36": true, "38": true,
	"47": true, "58": true, "60": true, "70": true, "71": true,
	"76": true, "84": true, "85": true, "86": true, "87": true,
	"88": true, "89": true, "90": true, "91": true, "93": true,
}

var SHADOW_FLEET_FLAGS = map[string]bool{
	"Palau": true, "Cameroon": true, "Gabon": true, "Tanzania": true,
	"Equatorial Guinea": true, "Sierra Leone": true, "Togo": true,
	"Comoros": true, "Belize": true, "Saint Kitts and Nevis": true,
}

var ISO_TO_FULL_NAME = map[string]string{
	"IR": "iran", "KP": "north korea", "CU": "cuba", "SY": "syria",
	"RU": "russia", "BY": "belarus", "MM": "myanmar", "VE": "venezuela",
	"YE": "yemen", "SD": "sudan", "ZW": "zimbabwe",
}

var SANCTIONED_CITY_TERMS = map[string]string{
	"tehran":       "IR",
	"bandar abbas": "IR",
	"moscow":       "RU",
	"pyongyang":    "KP",
	"damascus":     "SY",
	"minsk":        "BY",
	"caracas":      "VE",
	"yangon":       "MM",
	"khartoum":     "SD",
	"harare":       "ZW",
	"havana":       "CU",
	"sanaa":        "YE",
}

func matchesWholeTerm(haystackLower, termLower string) bool {
	if haystackLower == "" || termLower == "" {
		return false
	}
	pat := `\b` + regexp.QuoteMeta(termLower) + `\b`
	ok, _ := regexp.MatchString(pat, haystackLower)
	return ok
}

func DetectRedFlags(db *gorm.DB, product models.LeadProduct, lead models.Lead) []RedFlag {
	// Initialize as empty slice so it serializes to "[]" instead of null
	flags := make([]RedFlag, 0)

	destCountry := resolveTariffISO2(product.DestinationCountry)
	if destCountry == "" {
		destCountry = strings.ToUpper(strings.TrimSpace(product.DestinationCountry))
	}

	// Load shipments once for both RF001 (notify/also-notify addresses) and RF004 (vessel MMSI flags).
	var shipments []models.Shipment
	if db != nil {
		_ = db.Where("product_id = ?", product.ID).Order("id ASC").Find(&shipments).Error
	}

	// PATTERN 1: Transshipment Mismatch (word-boundary safe — checks deal AND every shipment notify address)
	if HIGH_RISK_TRANSIT_HUBS[destCountry] {
		var addrParts []string
		if s := strings.TrimSpace(product.NotifyPartyAddress); s != "" {
			addrParts = append(addrParts, s)
		}
		for _, sh := range shipments {
			if s := strings.TrimSpace(sh.NotifyPartyAddress); s != "" {
				addrParts = append(addrParts, s)
			}
			if s := strings.TrimSpace(sh.AlsoNotifyAddress); s != "" {
				addrParts = append(addrParts, s)
			}
		}
		notifyAddressLower := strings.ToLower(strings.Join(addrParts, " | "))
		matchedLabel := ""
		for code, fullName := range ISO_TO_FULL_NAME {
			if SANCTIONED_COUNTRIES[code] && matchesWholeTerm(notifyAddressLower, fullName) {
				matchedLabel = strings.Title(fullName) //nolint:staticcheck
				break
			}
		}
		if matchedLabel == "" {
			for city, code := range SANCTIONED_CITY_TERMS {
				if SANCTIONED_COUNTRIES[code] && matchesWholeTerm(notifyAddressLower, city) {
					matchedLabel = fmt.Sprintf("%s (%s)", strings.Title(city), code) //nolint:staticcheck
					break
				}
			}
		}
		if matchedLabel != "" {
			flags = append(flags, RedFlag{
				PatternCode:    "RF001",
				PatternName:    "High-Risk Transshipment Route",
				Severity:       "HIGH",
				Explanation:    fmt.Sprintf("Your buyer is in %s, a known transit hub. The notify party address references %s (sanctioned jurisdiction). This routing pattern is commonly used to bypass sanctions controls.", destCountry, matchedLabel),
				ActionRequired: "Request a signed End-User Certificate from your buyer confirming the goods will not be re-exported to any sanctioned country. Consult a trade compliance attorney before proceeding.",
			})
		}
	}

	// PATTERN 2: Payment Bank in Sanctioned Jurisdiction (checks ALL payment methods: TT, TT Advance, LC, DP, DA, etc.)
	swiftClean := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(product.BankSwift), " ", ""))
	if len(swiftClean) >= 6 {
		bankCountry := swiftClean[4:6]
		if SANCTIONED_COUNTRIES[bankCountry] {
			methodLabel := strings.TrimSpace(product.PaymentMethod)
			if methodLabel == "" {
				methodLabel = "deal payment"
			}
			flags = append(flags, RedFlag{
				PatternCode:    "RF002",
				PatternName:    "Payment Bank in Sanctioned Jurisdiction",
				Severity:       "HIGH",
				Explanation:    fmt.Sprintf("The %s settlement bank SWIFT code (%s) belongs to %s, which is a sanctioned jurisdiction. This is a common indicator of sanctions evasion.", methodLabel, swiftClean, bankCountry),
				ActionRequired: "Verify why the payment originates from a sanctioned country. Request a letter from the buyer explaining the payment arrangement. Your bank will likely flag this transaction independently.",
			})
		}
	}

	// PATTERN 3: Dual-Use Goods + High-Risk Destination
	cleanHS := compliance.CleanHsCode(product.HsCode)
	if len(cleanHS) >= 2 && DUAL_USE_HS_CHAPTERS[cleanHS[:2]] && destCountry != "" {
		if HIGH_RISK_TRANSIT_HUBS[destCountry] {
			flags = append(flags, RedFlag{
				PatternCode:    "RF003",
				PatternName:    "Dual-Use Goods to High-Risk Destination",
				Severity:       "MEDIUM",
				Explanation:    fmt.Sprintf("HS code %s falls under chapter %s, which commonly contains dual-use goods (civilian + military applications). %s is a known transit hub for controlled goods.", cleanHS, cleanHS[:2], destCountry),
				ActionRequired: "Check if your specific product requires an export license under your country's Export Control regulations. If required, obtain the license before shipment. An End-User Certificate from the buyer is strongly recommended.",
			})
		}
	}

	// PATTERN 4: Ocean Vessel Flag Check (ALL shipments, ALL sea modes, offline ITU MMSI prefix lookup)
	isAir := strings.Contains(strings.ToLower(strings.TrimSpace(product.TransportMode)), "air")
	checkedAnyShipment := false
	seenFlag := make(map[string]bool)
	var missingMMSIVessels []string

	for _, sh := range shipments {
		vName := strings.TrimSpace(sh.VesselName)
		if vName == "" {
			vName = strings.TrimSpace(product.VesselName)
		}
		if vName == "" && strings.TrimSpace(sh.VesselMmsi) == "" {
			continue
		}
		if strings.Contains(strings.ToLower(strings.TrimSpace(sh.TransportMode)), "air") {
			continue
		}
		checkedAnyShipment = true

		mmsi := strings.TrimSpace(sh.VesselMmsi)
		if flagCountry, ok := LookupFlagByMMSI(mmsi); ok {
			if IsShadowFleetFlag(flagCountry) || SANCTIONED_COUNTRIES[flagCountryCode(flagCountry)] {
				key := strings.ToLower(vName + "|" + flagCountry)
				if !seenFlag[key] {
					seenFlag[key] = true
					flags = append(flags, RedFlag{
						PatternCode:    "RF004",
						PatternName:    fmt.Sprintf("High-Risk Vessel Flag: %s", flagCountry),
						Severity:       "HIGH",
						Explanation:    fmt.Sprintf("Vessel '%s' (MMSI %s) resolves via the ITU MID prefix to %s, which is linked to high-risk/shadow-fleet registries or sanctions evasion.", nonEmpty(vName, "Unnamed vessel"), mmsi, flagCountry),
						ActionRequired: "Confirm the vessel's official IMO registry, current flag certificate, and P&I insurance on MarineTraffic/Equasis before loading. Consider switching carriers if unverified.",
					})
				}
			}
			// Note: Non-flagged MMSI is NOT marked "Guaranteed Safe" since ships can spoof MMSI or reflag.
			continue
		}
		if vName != "" {
			missingMMSIVessels = appendUniqueStr(missingMMSIVessels, vName, 5)
		}
	}

	// Fallback if no shipment rows exist yet but the deal specifies a vessel name on a non-air shipment
	if !checkedAnyShipment && !isAir && strings.TrimSpace(product.VesselName) != "" {
		missingMMSIVessels = appendUniqueStr(missingMMSIVessels, strings.TrimSpace(product.VesselName), 5)
	}

	if len(missingMMSIVessels) > 0 && (product.VesselSanctionsStatus == "CLEAR" || product.VesselSanctionsStatus == "UNSCREENED" || product.VesselSanctionsStatus == "") {
		label := strings.Join(missingMMSIVessels, ", ")
		flags = append(flags, RedFlag{
			PatternCode:    "RF004",
			PatternName:    "Ocean Vessel — Add MMSI or Check Flag Manually",
			Severity:       "MEDIUM",
			Explanation:    fmt.Sprintf("No 9-digit MMSI is recorded for %s, so Revoxim cannot auto-check the ship's flag registry. Vessels registered in Palau, Cameroon, Gabon, Tanzania, or Comoros are frequently linked to shadow fleets.", label),
			ActionRequired: "Enter the vessel's 9-digit MMSI in Shipments & Containers for instant ITU flag checking, or verify '" + missingMMSIVessels[0] + "' manually on MarineTraffic.com.",
		})
	}

	return flags
}

func flagCountryCode(flagName string) string {
	switch flagName {
	case "Iran":
		return "IR"
	case "North Korea":
		return "KP"
	case "Cuba":
		return "CU"
	case "Syria":
		return "SY"
	case "Russia":
		return "RU"
	case "Belarus":
		return "BY"
	case "Venezuela":
		return "VE"
	case "Myanmar":
		return "MM"
	case "Sudan":
		return "SD"
	case "Zimbabwe":
		return "ZW"
	case "Yemen":
		return "YE"
	default:
		return ""
	}
}

func SaveRedFlags(db *gorm.DB, dealID uint, flags []RedFlag) error {
	if flags == nil {
		flags = make([]RedFlag, 0)
	}

	if err := db.Transaction(func(tx *gorm.DB) error {
		var deal models.LeadProduct
		if err := tx.First(&deal, dealID).Error; err != nil {
			return err
		}

		// Preserve prior advisory acknowledgements unless the underlying entity/action changed.
		var prevFlags []RedFlag
		if len(deal.RedFlags) > 0 {
			_ = json.Unmarshal(deal.RedFlags, &prevFlags)
		}
		prevByCode := make(map[string]RedFlag, len(prevFlags))
		for _, pf := range prevFlags {
			if pf.Acknowledged && strings.ToUpper(pf.Severity) != "HIGH" {
				prevByCode[pf.PatternCode] = pf
			}
		}
		activeCount := 0
		for i := range flags {
			if pf, ok := prevByCode[flags[i].PatternCode]; ok && pf.ActionRequired == flags[i].ActionRequired {
				flags[i].Acknowledged = true
				flags[i].AcknowledgedBy = pf.AcknowledgedBy
				flags[i].AcknowledgedNote = pf.AcknowledgedNote
				flags[i].AcknowledgedAt = pf.AcknowledgedAt
			} else {
				activeCount++
			}
		}

		jsonBytes, err := json.Marshal(flags)
		if err != nil {
			return err
		}

		updateMap := map[string]interface{}{
			"red_flag_count": activeCount,
			"red_flags":      datatypes.JSON(jsonBytes),
		}

		if err := tx.Model(&models.LeadProduct{}).Where("id = ?", dealID).Updates(updateMap).Error; err != nil {
			return err
		}
		if activeCount != deal.RedFlagCount {
			diffBytes, _ := json.Marshal([]models.FieldDiff{{
				Field: "red_flag_count",
				Label: "Behavioral Risk Flags",
				Old:   fmt.Sprintf("%d", deal.RedFlagCount),
				New:   fmt.Sprintf("%d", activeCount),
			}})
			_, err := NewDealLedgerService(tx).AppendEventTx(tx, AppendLedgerEventInput{
				ProductID:    dealID,
				StageID:      deal.PipelineStage,
				EventClass:   models.EventClassComplianceAudit,
				Visibility:   models.VisibilityComplianceLocked,
				Platform:     "System Audit",
				ActivityType: "Behavioral Risk Alert",
				Direction:    "INTERNAL",
				Outcome:      "INFO",
				Summary:      fmt.Sprintf("Active corridor red-flag count changed from %d to %d", deal.RedFlagCount, activeCount),
				DiffJSON:     string(diffBytes),
				Actor:        ledger.ResolveActorFromDB(tx, 0, 0, "system", ledger.SourceSanctionsEngine, ""),
			})
			return err
		}
		return nil
	}); err != nil {
		return err
	}
	_ = RecalculateDealHealthDB(db, dealID)
	return nil
}

// AcknowledgeRedFlag documents manual verification for a MEDIUM behavioral advisory flag (e.g. RF004 vessel check),
// writes an immutable COMPLIANCE_AUDIT entry to the deal ledger, and refreshes Deal Health.
// HIGH-severity flags remain non-acknowledgeable via this endpoint.
func AcknowledgeRedFlag(db *gorm.DB, dealID, firmID uint, patternCode, note string, actor ledger.ActorContext) ([]RedFlag, error) {
	if _, _, err := ledger.VerifyDealOwnership(db, dealID, firmID, actor.Role, true); err != nil {
		return nil, err
	}
	cleanCode := strings.ToUpper(strings.TrimSpace(patternCode))
	cleanNote := strings.TrimSpace(note)
	if cleanCode == "" {
		return nil, errors.New("pattern_code is required")
	}
	if len(cleanNote) < 5 {
		return nil, errors.New("verification note must be at least 5 characters")
	}

	var updatedFlags []RedFlag
	err := db.Transaction(func(tx *gorm.DB) error {
		var deal models.LeadProduct
		if err := tx.First(&deal, dealID).Error; err != nil {
			return err
		}
		if len(deal.RedFlags) > 0 {
			if err := json.Unmarshal(deal.RedFlags, &updatedFlags); err != nil {
				return err
			}
		}

		found := false
		activeCount := 0
		var flagTitle string
		nowUTC := time.Now().UTC().Format(time.RFC3339)

		for i := range updatedFlags {
			if strings.EqualFold(updatedFlags[i].PatternCode, cleanCode) {
				if strings.ToUpper(updatedFlags[i].Severity) == "HIGH" {
					return errors.New("high-severity compliance alerts require formal sanctions/document clearance and cannot be dismissed")
				}
				found = true
				flagTitle = updatedFlags[i].PatternName
				updatedFlags[i].Acknowledged = true
				updatedFlags[i].AcknowledgedBy = actor.Name
				updatedFlags[i].AcknowledgedNote = cleanNote
				updatedFlags[i].AcknowledgedAt = nowUTC
			}
			if !updatedFlags[i].Acknowledged {
				activeCount++
			}
		}
		if !found {
			return gorm.ErrRecordNotFound
		}

		jsonBytes, err := json.Marshal(updatedFlags)
		if err != nil {
			return err
		}
		if err := tx.Model(&models.LeadProduct{}).Where("id = ?", dealID).Updates(map[string]interface{}{
			"red_flag_count": activeCount,
			"red_flags":      datatypes.JSON(jsonBytes),
		}).Error; err != nil {
			return err
		}

		diffBytes, _ := json.Marshal([]models.FieldDiff{{
			Field: "red_flag_" + cleanCode,
			Label: flagTitle,
			Old:   "OPEN ADVISORY",
			New:   "VERIFIED (" + cleanNote + ")",
		}})
		_, err = NewDealLedgerService(tx).AppendEventTx(tx, AppendLedgerEventInput{
			ProductID:    dealID,
			StageID:      deal.PipelineStage,
			EventClass:   models.EventClassComplianceAudit,
			Visibility:   models.VisibilityComplianceLocked,
			Platform:     "System Audit",
			ActivityType: "Advisory Verification",
			Direction:    "INTERNAL",
			Outcome:      "CONFIRMED",
			Summary:      fmt.Sprintf("%s verified advisory check %s (%s): %s", actor.Name, cleanCode, flagTitle, cleanNote),
			DiffJSON:     string(diffBytes),
			Actor:        actor,
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	_ = RecalculateDealHealthDB(db, dealID)
	return updatedFlags, nil
}
