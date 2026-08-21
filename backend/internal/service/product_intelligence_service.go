package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"exim-backend/internal/models"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type ProductIntelligenceService struct {
	db     *gorm.DB
	gemini *GeminiService
	serper *SerperService
}

func NewProductIntelligenceService(db *gorm.DB, gemini *GeminiService, serper *SerperService) *ProductIntelligenceService {
	return &ProductIntelligenceService{
		db:     db,
		gemini: gemini,
		serper: serper,
	}
}

// ExtractComponentCompliance takes a product name and destination and returns detailed component rules
func (s *ProductIntelligenceService) ExtractComponentCompliance(productID uint, productName, hsCode, origin, destination string) (*models.ProductIntelligence, error) {
	// First check if we already have it cached
	var existing models.ProductIntelligence
	if err := s.db.Where("product_name = ? AND destination_country = ?", productName, destination).First(&existing).Error; err == nil {
		// Found it, return cached version
		// Update product ID in case it's shared across deals
		if existing.ProductID != productID {
			existing.ProductID = productID
			s.db.Save(&existing)
		}
		return &existing, nil
	}

	// Not found, generate it!
	
	// 1. Search for live tariff data (simplified for this demo)
	query := fmt.Sprintf("import duty and taxes for HS code %s %s to %s customs", hsCode, productName, destination)
	searchResults, err := s.serper.Search(query, 3)
	if err != nil {
		return nil, fmt.Errorf("failed to search tariff data: %v", err)
	}

	searchContext := ""
	for _, res := range searchResults {
		searchContext += fmt.Sprintf("Title: %s\nSnippet: %s\n\n", res.Title, res.Snippet)
	}

	// 2. Gemini Prompt for 10x Elite Trade Intelligence
	prompt := fmt.Sprintf(`You are an elite, 50x Global Trade Compliance AI Consultant advising a Small/Medium Enterprise (SME).
Analyze the following product being shipped from %s to %s:
Product Name: "%s"
HS Code: %s

SMEs need absolute clarity to avoid massive financial losses. We need a comprehensive "Intelligence Vault" for this route.
Identify:
1. Standard tariffs (Import Duty, VAT, Anti-dumping).
2. Export Taxes from the origin country.
3. Prohibited/Restricted Status (Is this legally allowed to be exported/imported?).
4. Free Trade Agreements (FTAs) that exist between the origin and destination that could lower duties.
5. Non-Tariff Barriers (NTBs) like quotas, embargoes, ISPM-15 packaging rules, or specific import licenses.
6. Hidden Component Triggers (e.g., Lithium -> UN3481, Wood -> Fumigation, Agricultural -> Phytosanitary).
7. Required Certificates and the exact Governing Agencies issuing them.
8. Workflow Steps: A chronological 3-5 step playbook of exactly what the SME must do (Pre-shipment -> Customs -> Post-clearance).

Based on the product name and the following search results about tariffs:
%s

Return ONLY a valid JSON object matching this schema exactly (no markdown, no extra text).
CRITICAL: DO NOT return the placeholder values (like "CEPA" or "component_1"). You MUST replace them with real data from your global trade knowledge base for the specific product and route requested. If there are no FTAs, NTBs, or Certificates required, return empty arrays [].

{
  "import_duty_percent": 0.0,
  "vat_percent": 0.0,
  "anti_dumping_duty": 0.0,
  "export_taxes": 0.0,
  "prohibited_status": "string (Allowed, Restricted, or Prohibited)",
  "free_trade_agreements": [
    {"agreement_name": "string", "duty_percent": 0.0}
  ],
  "non_tariff_barriers": ["string"],
  "workflow_steps": ["string"],
  "identified_components": ["string"],
  "required_certificates": ["string"],
  "clearing_agencies": ["string"],
  "summary": "string"
}`, origin, destination, productName, hsCode, searchContext)

	var aiResponse string
	maxRetries := 3
	for i := 0; i < maxRetries; i++ {
		aiResponse, err = s.gemini.GenerateContent(prompt, false)
		if err == nil {
			break
		}
		if i == maxRetries-1 {
			break
		}
		// Exponential backoff: 2s, 4s
		time.Sleep(time.Duration(2<<i) * time.Second)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to generate AI compliance: %v", err)
	}

	// Clean up markdown block if present
	cleanJSON := strings.TrimPrefix(aiResponse, "```json\n")
	cleanJSON = strings.TrimPrefix(cleanJSON, "```\n")
	cleanJSON = strings.TrimSuffix(cleanJSON, "\n```")
	cleanJSON = strings.TrimSuffix(cleanJSON, "```")

	type FTA struct {
		AgreementName string  `json:"agreement_name"`
		DutyPercent   float64 `json:"duty_percent"`
	}

	var result struct {
		ImportDutyPercent    float64  `json:"import_duty_percent"`
		VATPercent           float64  `json:"vat_percent"`
		AntiDumpingDuty      float64  `json:"anti_dumping_duty"`
		ExportTaxes          float64  `json:"export_taxes"`
		ProhibitedStatus     string   `json:"prohibited_status"`
		FreeTradeAgreements  []FTA    `json:"free_trade_agreements"`
		NonTariffBarriers    []string `json:"non_tariff_barriers"`
		WorkflowSteps        []string `json:"workflow_steps"`
		IdentifiedComponents []string `json:"identified_components"`
		RequiredCertificates []string `json:"required_certificates"`
		ClearingAgencies     []string `json:"clearing_agencies"`
		Summary              string   `json:"summary"`
	}

	if err := json.Unmarshal([]byte(cleanJSON), &result); err != nil {
		fmt.Printf("Error unmarshaling AI JSON: %v\nJSON string: %s\n", err, cleanJSON)
		return nil, fmt.Errorf("failed to parse AI JSON: %v", err)
	}

	// Convert structs and slices to datatypes.JSON
	ftaJSON, _ := json.Marshal(result.FreeTradeAgreements)
	ntbJSON, _ := json.Marshal(result.NonTariffBarriers)
	workflowJSON, _ := json.Marshal(result.WorkflowSteps)
	componentsJSON, _ := json.Marshal(result.IdentifiedComponents)
	certsJSON, _ := json.Marshal(result.RequiredCertificates)
	agenciesJSON, _ := json.Marshal(result.ClearingAgencies)

	// Create and save the new intelligence record
	intelligence := models.ProductIntelligence{
		ProductID:            productID,
		ProductName:          productName,
		HsCode:               hsCode,
		OriginCountry:        origin,
		DestinationCountry:   destination,
		ImportDutyPercent:    result.ImportDutyPercent,
		VATPercent:           result.VATPercent,
		AntiDumpingDuty:      result.AntiDumpingDuty,
		ExportTaxes:          result.ExportTaxes,
		ProhibitedStatus:     result.ProhibitedStatus,
		FreeTradeAgreements:  datatypes.JSON(ftaJSON),
		NonTariffBarriers:    datatypes.JSON(ntbJSON),
		WorkflowSteps:        datatypes.JSON(workflowJSON),
		IdentifiedComponents: datatypes.JSON(componentsJSON),
		RequiredCertificates: datatypes.JSON(certsJSON),
		ClearingAgencies:     datatypes.JSON(agenciesJSON),
		Summary:              result.Summary,
		LastUpdated:          time.Now(),
	}

	if err := s.db.Create(&intelligence).Error; err != nil {
		return nil, fmt.Errorf("failed to save product intelligence: %v", err)
	}

	return &intelligence, nil
}
