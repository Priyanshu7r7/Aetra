package service

import (
	"encoding/json"
	"fmt"
	"log"

	"exim-backend/internal/models"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type BaselineService struct {
	db     *gorm.DB
	gemini *GeminiService
	serper *SerperService
}

func NewBaselineService(db *gorm.DB, gemini *GeminiService, serper *SerperService) *BaselineService {
	return &BaselineService{db: db, gemini: gemini, serper: serper}
}

// GenerateBaseline uses Serper.dev and Gemini to find local agency names.
func (s *BaselineService) GenerateBaseline(countryCode, countryName string) error {
	// 1. Search Google using Serper
	query := fmt.Sprintf("official regulatory agency customs central bank forms import commercial goods %s 2026", countryName)
	results, err := s.serper.Search(query, 5)
	if err != nil {
		return fmt.Errorf("serper search failed: %v", err)
	}

	var searchContext string
	for _, res := range results {
		searchContext += fmt.Sprintf("Title: %s\nSnippet: %s\n\n", res.Title, res.Snippet)
	}

	// 2. Pass to Gemini
	prompt := fmt.Sprintf(`You are a global customs expert. Based ONLY on the following search results, extract the exact local regulatory agency names and mandatory central bank/financial registration forms required to import commercial goods into %s.

Search Results:
%s

Return strictly this JSON format, nothing else:
{
  "country_code": "%s",
  "sps_agency": "Name of the food/animal/plant safety agency",
  "tech_standards_agency": "Name of product standards body",
  "customs_authority": "Name of the customs authority",
  "mandatory_banking_forms": ["Form Name 1"],
  "importer_registration": "Name of registration system if any"
}`, countryName, searchContext, countryCode)

	respText, err := s.gemini.GenerateContent(prompt, false)
	if err != nil {
		return fmt.Errorf("gemini call failed: %v", err)
	}

	respText = CleanJSON(respText)

	// Temporary struct to capture the string array before converting to datatypes.JSON
	type TempBaseline struct {
		CountryCode           string   `json:"country_code"`
		SPSAgency             string   `json:"sps_agency"`
		TechStandardsAgency   string   `json:"tech_standards_agency"`
		CustomsAuthority      string   `json:"customs_authority"`
		MandatoryBankingForms []string `json:"mandatory_banking_forms"`
		ImporterRegistration  string   `json:"importer_registration"`
	}

	var temp TempBaseline
	if err := json.Unmarshal([]byte(respText), &temp); err != nil {
		return fmt.Errorf("failed to parse JSON from gemini: %v, raw: %s", err, respText)
	}

	formsJSON, _ := json.Marshal(temp.MandatoryBankingForms)

	baseline := models.CountryBaseline{
		CountryCode:           temp.CountryCode,
		SPSAgency:             temp.SPSAgency,
		TechStandardsAgency:   temp.TechStandardsAgency,
		CustomsAuthority:      temp.CustomsAuthority,
		MandatoryBankingForms: datatypes.JSON(formsJSON),
		ImporterRegistration:  temp.ImporterRegistration,
		Source:                "serper_gemini",
	}

	// Upsert into DB
	if err := s.db.Where("country_code = ?", countryCode).Assign(baseline).FirstOrCreate(&baseline).Error; err != nil {
		return fmt.Errorf("db save failed: %v", err)
	}

	log.Printf("Successfully generated and saved baseline for %s", countryCode)
	return nil
}

// GetBaseline retrieves the cached baseline for a country
func (s *BaselineService) GetBaseline(countryCode string) (*models.CountryBaseline, error) {
	var baseline models.CountryBaseline
	if err := s.db.Where("country_code = ?", countryCode).First(&baseline).Error; err != nil {
		return nil, err
	}
	return &baseline, nil
}
