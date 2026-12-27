package service

import (
	"errors"
	"regexp"

	"exim-backend/internal/compliance"
	"exim-backend/internal/models"

	"gorm.io/gorm"
)

type RuleEngineService struct {
	db            *gorm.DB
	schemaBuilder *compliance.SchemaBuilder
	engine        *compliance.DeterministicEngine
}

func NewRuleEngineService(db *gorm.DB) *RuleEngineService {
	return &RuleEngineService{
		db:            db,
		schemaBuilder: compliance.SharedSchemaBuilder(),
		engine:        compliance.NewDeterministicEngine(),
	}
}

// ResolveFirmDefaults loads pre-fillable standing exporter sector licenses from FirmProfile in O(K) time.
func (s *RuleEngineService) ResolveFirmDefaults(firmID uint, uiSchema map[string]interface{}) map[string]string {
	if s.db == nil || firmID == 0 || uiSchema == nil {
		return map[string]string{}
	}
	var firm models.FirmProfile
	if err := s.db.Select("firm_country, sector_licenses").Where("user_id = ?", firmID).First(&firm).Error; err != nil {
		return map[string]string{}
	}
	return ResolveSchemaFirmDefaults(&firm, uiSchema)
}

// ResolveFirmCountry returns the uppercase ISO-2 legal domicile country for a firm.
func (s *RuleEngineService) ResolveFirmCountry(firmID uint) string {
	if s.db == nil || firmID == 0 {
		return ""
	}
	var firm models.FirmProfile
	if err := s.db.Select("firm_country").Where("user_id = ?", firmID).First(&firm).Error; err != nil {
		return ""
	}
	return s.schemaBuilder.NormalizeCountry(firm.FirmCountry)
}

// GetSectorLicenseCatalog returns all localized exporter sector license fields across all 97 HS chapters for a country.
func (s *RuleEngineService) GetSectorLicenseCatalog(countryCode string) []compliance.SchemaFieldDef {
	return s.schemaBuilder.GetSectorLicenseCatalog(countryCode)
}

// GetComplianceMatrixWithCorridor dynamically resolves 4 LEGO blocks (Commodity, Origin, Dispatch, Destination, Bilateral)
// in O(1) + O(L) time without monolithic database scanning loops.
func (s *RuleEngineService) GetComplianceMatrixWithCorridor(hsCode, origin, dispatch, destinationCountry string) ([]string, map[string]interface{}, error) {
	cleanHs := compliance.CleanHsCode(hsCode)
	if len(cleanHs) < 2 {
		return nil, nil, errors.New("invalid HS code: must be at least 2 digits")
	}

	// 1. Build Dynamic UI Schema (including dispatch_<key> re-exporter permits when Dispatch != Origin)
	uiSchema := s.schemaBuilder.BuildSchemaWithDispatch(cleanHs, origin, dispatch, destinationCountry)

	// 2. Resolve Statutory Document Requirements via DeterministicEngine
	evalCtx := &compliance.EvaluationContext{
		HsCode:             cleanHs,
		CleanHs:            cleanHs,
		OriginCountry:      origin,
		DispatchCountry:    dispatch,
		DestinationCountry: destinationCountry,
	}
	matrix := s.engine.Evaluate(evalCtx)

	var finalDocs []string
	seenDocs := make(map[string]bool)
	for _, req := range matrix.Checklist {
		docIdentifier := req.Name
		if !seenDocs[docIdentifier] {
			seenDocs[docIdentifier] = true
			finalDocs = append(finalDocs, docIdentifier)
		}
	}

	return finalDocs, uiSchema, nil
}

// GetComplianceMatrixWithOrigin maintains backwards-compatibility for callers without explicit dispatch country.
func (s *RuleEngineService) GetComplianceMatrixWithOrigin(hsCode, origin, destinationCountry string) ([]string, map[string]interface{}, error) {
	return s.GetComplianceMatrixWithCorridor(hsCode, origin, "", destinationCountry)
}

// GetComplianceMatrix maintains backwards-compatibility with legacy 2-parameter callers.
func (s *RuleEngineService) GetComplianceMatrix(hsCode, destinationCountry string) ([]string, map[string]interface{}, error) {
	return s.GetComplianceMatrixWithOrigin(hsCode, "", destinationCountry)
}

// GetArchetypeForHSCode recursively walks up the HS Code tree (8->6->4->2 digits) to find the most specific governing archetype for a destination.
func (s *RuleEngineService) GetArchetypeForHSCode(hsCode string, destinationCountry string) (*models.ProductArchetype, error) {
	// Sanitize: strip dots, spaces, dashes — accept any global format (8471.50, 8471-50-00, etc.)
	hsCode = regexp.MustCompile(`[^0-9]`).ReplaceAllString(hsCode, "")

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
