package service

import (
	"encoding/json"
	"fmt"
	"strings"

	"exim-backend/internal/models"
	"gorm.io/gorm"
)

type ComplianceRule struct {
	OriginCountry      string   `json:"origin_country"`
	DestinationCountry string   `json:"destination_country"`
	RequiredVaultSlots []string `json:"required_vault_slots"`
	AdvisoryNotes      []string `json:"advisory_notes"`
	SpecialNote        string   `json:"special_note"`
}

type ComplianceResult struct {
	Rule    *ComplianceRule `json:"rule"`
	Message string          `json:"message"`
}

type ComplianceService struct {
	db              *gorm.DB
	baselineService *BaselineService
}

func NewComplianceService(db *gorm.DB, baselineService *BaselineService) *ComplianceService {
	return &ComplianceService{db: db, baselineService: baselineService}
}



func (s *ComplianceService) GetComplianceRule(origin, destination string) ComplianceResult {
	if origin == "" || destination == "" {
		return ComplianceResult{
			Rule:    nil,
			Message: "Origin or destination country is missing.",
		}
	}

	origin = strings.ToUpper(origin)
	destination = strings.ToUpper(destination)

	// Fetch Country Baseline for Destination
	var baseline models.CountryBaseline
	err := s.db.Where("country_code = ?", destination).First(&baseline).Error

	if err != nil {
		// Fallback: Generate it on the fly using Gemini!
		genErr := s.baselineService.GenerateBaseline(destination, getCountryName(destination))
		if genErr == nil {
			// Successfully generated, fetch it again
			err = s.db.Where("country_code = ?", destination).First(&baseline).Error
		}
		
		if err != nil {
			// Ultimate fallback if generation fails
			return ComplianceResult{
				Rule: &ComplianceRule{
					OriginCountry:      origin,
					DestinationCountry: destination,
					RequiredVaultSlots: []string{},
					AdvisoryNotes:      []string{"Compliance data not yet synced for this country."},
					SpecialNote:        "",
				},
				Message: "No specific compliance rules found. Consult your licensed freight forwarder.",
			}
		}
	}

	// Build the rule dynamically
	rule := ComplianceRule{
		OriginCountry:      origin,
		DestinationCountry: destination,
		RequiredVaultSlots: []string{"commercial_invoice", "packing_list", "coo"}, // Base docs
		AdvisoryNotes:      []string{},
		SpecialNote:        "",
	}

	if baseline.SPSAgency != "" {
		rule.AdvisoryNotes = append(rule.AdvisoryNotes, fmt.Sprintf("Regulated goods must be cleared by %s.", baseline.SPSAgency))
	}
	if baseline.CustomsAuthority != "" {
		rule.AdvisoryNotes = append(rule.AdvisoryNotes, fmt.Sprintf("Import declarations managed by %s.", baseline.CustomsAuthority))
	}
	if baseline.ImporterRegistration != "" {
		rule.AdvisoryNotes = append(rule.AdvisoryNotes, fmt.Sprintf("Importer must be registered with %s.", baseline.ImporterRegistration))
	}

	if len(baseline.MandatoryBankingForms) > 0 {
		var forms []string
		if err := json.Unmarshal(baseline.MandatoryBankingForms, &forms); err == nil {
			for _, form := range forms {
				// Format to typical vault slot snake_case, e.g. "Form M" -> "form_m"
				slot := strings.ToLower(strings.ReplaceAll(form, " ", "_"))
				// Remove punctuation if any (optional, but good for simple IDs)
				slot = strings.ReplaceAll(slot, "-", "_")
				rule.RequiredVaultSlots = append(rule.RequiredVaultSlots, slot)
			}
		}
	}

	return ComplianceResult{Rule: &rule, Message: ""}
}
