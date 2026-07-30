package service

import (
	"encoding/json"
	"errors"

	"exim-backend/internal/models"

	"gorm.io/gorm"
)

type RuleEngineService struct {
	db *gorm.DB
}

func NewRuleEngineService(db *gorm.DB) *RuleEngineService {
	return &RuleEngineService{db: db}
}

// GetArchetypeForHSCode recursively walks up the HS Code tree (8->6->4->2 digits) to find the most specific governing archetype for a destination.
func (s *RuleEngineService) GetArchetypeForHSCode(hsCode string, destinationCountry string) (*models.ProductArchetype, error) {
	if len(hsCode) < 2 {
		return nil, errors.New("invalid HS code: must be at least 2 digits")
	}

	// Normalize to even length — HS boundaries are 2, 4, 6, 8
	if len(hsCode)%2 != 0 {
		hsCode = hsCode[:len(hsCode)-1]
	}

	// Create a list of lengths to check, stepping down by 2 digits at a time (e.g., 8, 6, 4, 2)
	lengths := []int{}
	for i := len(hsCode); i >= 2; i -= 2 {
		// Cap at 10 digits for standard HTS codes
		if i > 10 {
			i = 10
		}
		lengths = append(lengths, i)
	}

	// Try to find the most specific archetype first, falling back to broader chapters
	for _, l := range lengths {
		prefix := hsCode[:l]
		var archetype models.ProductArchetype
		if err := s.db.Where("hs_code_prefix = ? AND destination_country = ?", prefix, destinationCountry).First(&archetype).Error; err == nil {
			return &archetype, nil
		}
	}

	return nil, errors.New("no archetype found")
}

// GetComplianceMatrix dynamically resolves and merges Global and Country-Specific trade requirements.
func (s *RuleEngineService) GetComplianceMatrix(hsCode, destinationCountry string) ([]string, map[string]interface{}, error) {
	var finalDocs []string
	finalSchema := map[string]interface{}{
		"type":       "object",
		"properties": map[string]interface{}{},
	}
	docSet := make(map[string]bool)

	// Helper to merge an archetype's rules
	mergeArchetype := func(arch *models.ProductArchetype) {
		if arch == nil {
			return
		}

		// Merge Docs
		var docs []string
		if err := json.Unmarshal(arch.RequiredDocuments, &docs); err == nil {
			for _, d := range docs {
				if !docSet[d] {
					docSet[d] = true
					finalDocs = append(finalDocs, d)
				}
			}
		}

		// Merge Schema Properties
		var schema map[string]interface{}
		if err := json.Unmarshal(arch.UISchema, &schema); err == nil {
			if props, ok := schema["properties"].(map[string]interface{}); ok {
				finalProps := finalSchema["properties"].(map[string]interface{})
				for k, v := range props {
					finalProps[k] = v // Override or add property
				}
			}
		}
	}

	// 1. Fetch Global Rule
	globalArch, _ := s.GetArchetypeForHSCode(hsCode, "")
	mergeArchetype(globalArch)

	// 2. Fetch Country-Specific Rule (if destination is provided)
	if destinationCountry != "" {
		countryArch, _ := s.GetArchetypeForHSCode(hsCode, destinationCountry)
		mergeArchetype(countryArch)
	}

	if globalArch == nil && (destinationCountry == "" || docSet == nil || len(docSet) == 0) {
		return nil, nil, errors.New("no compliance rules found for this HS code")
	}

	return finalDocs, finalSchema, nil
}
