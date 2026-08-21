package service

import (
	"encoding/json"
	"strings"

	"exim-backend/internal/models"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type RedFlag struct {
	PatternCode    string `json:"pattern_code"`
	PatternName    string `json:"pattern_name"`
	Severity       string `json:"severity"` // 'HIGH', 'MEDIUM'
	Explanation    string `json:"explanation"`
	ActionRequired string `json:"action_required"`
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

func DetectRedFlags(product models.LeadProduct, lead models.Lead) []RedFlag {
	// Initialize as empty slice so it serializes to "[]" instead of null
	flags := make([]RedFlag, 0)

	destCountry := strings.ToUpper(product.DestinationCountry)

	// PATTERN 1: Transshipment Mismatch
	if HIGH_RISK_TRANSIT_HUBS[destCountry] {
		notifyAddressLower := strings.ToLower(product.NotifyPartyAddress)
		for code, fullName := range ISO_TO_FULL_NAME {
			if SANCTIONED_COUNTRIES[code] && strings.Contains(notifyAddressLower, fullName) {
				flags = append(flags, RedFlag{
					PatternCode:    "RF001",
					PatternName:    "High-Risk Transshipment Route",
					Severity:       "HIGH",
					Explanation:    "Your buyer is in " + product.DestinationCountry + ", a known transit hub. The notify party address contains a reference to a sanctioned country. This routing pattern is commonly used to bypass sanctions controls.",
					ActionRequired: "Request a signed End-User Certificate from your buyer confirming the goods will not be re-exported to any sanctioned country. Consult a trade compliance attorney before proceeding.",
				})
				break
			}
		}
	}

	// PATTERN 2: Third-Party Payment Mismatch
	if product.PaymentMethod == "TT" && len(product.BankSwift) >= 6 {
		bankCountry := strings.ToUpper(product.BankSwift[4:6])
		// Only flag if the payment bank is in a SANCTIONED country
		if SANCTIONED_COUNTRIES[bankCountry] {
			flags = append(flags, RedFlag{
				PatternCode:    "RF002",
				PatternName:    "Payment Bank in Sanctioned Jurisdiction",
				Severity:       "HIGH",
				Explanation:    "The payment bank SWIFT code indicates a bank in " + bankCountry + ", which is a sanctioned jurisdiction. This is a common indicator of sanctions evasion.",
				ActionRequired: "Verify why the payment originates from a sanctioned country. Request a letter from the buyer explaining the payment arrangement. Your bank will likely flag this transaction independently.",
			})
		}
	}

	// PATTERN 3: Dual-Use Goods + High-Risk Destination
	if len(product.HsCode) >= 2 && DUAL_USE_HS_CHAPTERS[product.HsCode[:2]] && product.DestinationCountry != "" {
		if HIGH_RISK_TRANSIT_HUBS[strings.ToUpper(product.DestinationCountry)] {
			flags = append(flags, RedFlag{
				PatternCode:    "RF003",
				PatternName:    "Dual-Use Goods to High-Risk Destination",
				Severity:       "MEDIUM",
				Explanation:    "HS code " + product.HsCode + " falls under a chapter that commonly contains dual-use goods (products with both civilian and military applications). The destination country is a known transit hub for controlled goods.",
				ActionRequired: "Check if your specific product requires an export license under your country's Export Control regulations. If required, obtain the license before shipment. An End-User Certificate from the buyer is strongly recommended.",
			})
		}
	}

	// PATTERN 4: Shadow Fleet Vessel Flag (Advisory)
	if product.VesselName != "" && (product.ContainerType == "20GP" || product.ContainerType == "40GP" || product.ContainerType == "40HC") {
		if product.VesselSanctionsStatus == "CLEAR" || product.VesselSanctionsStatus == "UNSCREENED" {
			flags = append(flags, RedFlag{
				PatternCode:    "RF004",
				PatternName:    "Ocean Vessel — Manual Flag Check Recommended",
				Severity:       "MEDIUM",
				Explanation:    "Your shipment uses an ocean vessel. Vessels registered in certain countries (Palau, Cameroon, Gabon, Tanzania, others) are frequently used by shadow fleets to move sanctioned goods. Revoxim cannot verify vessel flags automatically.",
				ActionRequired: "Search '" + product.VesselName + "' on MarineTraffic.com and verify the vessel flag country. If the flag is Palau, Cameroon, Gabon, Tanzania, or Equatorial Guinea, consult your freight forwarder before proceeding.",
			})
		}
	}

	return flags
}

func SaveRedFlags(db *gorm.DB, dealID uint, flags []RedFlag) error {
	if flags == nil {
		flags = make([]RedFlag, 0)
	}
	
	jsonBytes, err := json.Marshal(flags)
	if err != nil {
		return err
	}

	return db.Transaction(func(tx *gorm.DB) error {
		var deal models.LeadProduct
		if err := tx.First(&deal, dealID).Error; err != nil {
			return err
		}

		updateMap := map[string]interface{}{
			"red_flag_count": len(flags),
			"red_flags":      datatypes.JSON(jsonBytes),
		}

		if len(flags) > 0 && deal.OverallComplianceStatus == "CLEAR" {
			updateMap["overall_compliance_status"] = "POSSIBLE"
		}

		return tx.Model(&models.LeadProduct{}).Where("id = ?", dealID).Updates(updateMap).Error
	})
}
