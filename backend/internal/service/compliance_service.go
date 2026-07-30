package service

import (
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
	db *gorm.DB
}

func NewComplianceService(db *gorm.DB) *ComplianceService {
	return &ComplianceService{db: db}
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
		// Fallback if no baseline exists yet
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

	return ComplianceResult{Rule: &rule, Message: ""}
}
