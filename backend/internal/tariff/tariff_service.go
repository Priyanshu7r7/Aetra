package tariff

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"

	"exim-backend/internal/models"
	"gorm.io/gorm"
)

// TariffBenefitResult contains the calculation outcome of statutory export incentives.
type TariffBenefitResult struct {
	CountryCode  string   `json:"country_code"`
	SchemeType   string   `json:"scheme_type"`
	HsnCode      string   `json:"hsn_code"`
	Description  string   `json:"description"`
	RateType     string   `json:"rate_type"` // 'PERCENT', 'FIXED_PER_UQC', 'NIL', 'OVERRIDE', 'NOT_FOUND'
	RateValue    float64  `json:"rate_value"`
	CapPerUnit   *float64 `json:"cap_per_unit,omitempty"`
	StatutoryUQC string   `json:"statutory_uqc"`
	RateLabel    string   `json:"rate_label"`
	CapLabel     string   `json:"cap_label"`
	BenefitLocal float64  `json:"benefit_local"`
	BenefitFC    float64  `json:"benefit_fc"`
	CapApplied   bool     `json:"cap_applied"`
	MatchLevel   string   `json:"match_level"` // 'EXACT_8_DIGIT', 'SUBHEADING_6_DIGIT', 'HEADING_4_DIGIT', 'FIRM_OVERRIDE', 'NONE'
	Notification string   `json:"notification,omitempty"`
	UnitMismatch bool     `json:"unit_mismatch,omitempty"`
	StatusNote   string   `json:"status_note"`
}

type TariffScheduleService struct {
	db    *gorm.DB
	cache sync.Map // in-memory cache for ultra-fast nanosecond lookups
}

var (
	tariffSvcOnce     sync.Once
	tariffSvcInstance *TariffScheduleService
)

func NewTariffScheduleService(db *gorm.DB) *TariffScheduleService {
	return &TariffScheduleService{db: db}
}

func GetGlobalTariffScheduleService(db *gorm.DB) *TariffScheduleService {
	tariffSvcOnce.Do(func() {
		tariffSvcInstance = NewTariffScheduleService(db)
	})
	return tariffSvcInstance
}

// NormalizeHsn strips non-digits and returns clean 4-8 digit string
func NormalizeHsn(hsn string) string {
	var sb strings.Builder
	for _, ch := range hsn {
		if ch >= '0' && ch <= '9' {
			sb.WriteRune(ch)
		}
	}
	return sb.String()
}

// StandardizeUQC normalizes incoming user unit strings to official customs UQCs
func StandardizeUQC(unit string) string {
	u := strings.ToUpper(strings.TrimSpace(unit))
	switch u {
	case "KG", "KGS", "KILOGRAM", "KILOGRAMS":
		return "KGS"
	case "MT", "TON", "TONS", "METRIC TON", "METRIC TONS", "METRIC TONNE", "METRIC TONNES":
		return "MT"
	case "M2", "SQM", "SQ.M", "SQUARE METER", "SQUARE METERS", "SQ METER", "SQ METERS":
		return "SQM"
	case "M3", "CBM", "CUBIC METER", "CUBIC METERS":
		return "CBM"
	case "U", "UNT", "UNIT", "UNITS", "PC", "PCS", "PIECE", "PIECES", "NO", "NOS":
		return "UNT"
	case "L", "LTR", "LITRE", "LITRES", "LITER", "LITERS":
		return "LTR"
	case "G", "GM", "GMS", "GRAM", "GRAMS":
		return "GMS"
	case "M", "MTR", "METER", "METERS":
		return "MTR"
	case "PA", "PRS", "PAIR", "PAIRS":
		return "PRS"
	case "TU", "THU", "THOUSAND", "THOUSANDS":
		return "THU"
	case "C/K", "CRK", "CARAT", "CARATS":
		return "CRK"
	case "GI F/S", "GIF":
		return "GIF"
	default:
		return u
	}
}

// ConvertQuantity converts cargo quantity into the statutory UQC of the tariff record
func ConvertQuantity(qty float64, fromUnit, toUnit string) (float64, bool) {
	normFrom := StandardizeUQC(fromUnit)
	normTo := StandardizeUQC(toUnit)

	if normFrom == normTo || normTo == "" {
		return qty, true
	}

	// Weight conversions
	if normFrom == "MT" && normTo == "KGS" {
		return qty * 1000.0, true
	}
	if normFrom == "KGS" && normTo == "MT" {
		return qty / 1000.0, true
	}
	if normFrom == "GMS" && normTo == "KGS" {
		return qty / 1000.0, true
	}
	if normFrom == "KGS" && normTo == "GMS" {
		return qty * 1000.0, true
	}
	if normFrom == "MT" && normTo == "GMS" {
		return qty * 1000000.0, true
	}

	// Unit count conversions
	if normFrom == "THU" && normTo == "UNT" {
		return qty * 1000.0, true
	}
	if normFrom == "UNT" && normTo == "THU" {
		return qty / 1000.0, true
	}
	if normFrom == "PRS" && normTo == "UNT" {
		return qty * 2.0, true
	}
	if normFrom == "UNT" && normTo == "PRS" {
		return qty / 2.0, true
	}

	// Area / Volume / Length (direct match expected)
	return qty, false
}

// LookupTariffRecord queries PostgreSQL with hierarchical matching: 8-digit -> 6-digit -> 4-digit
func (s *TariffScheduleService) LookupTariffRecord(ctx context.Context, countryCode, schemeType, hsn string) (*models.CustomsTariffSchedule, string, error) {
	if s == nil || s.db == nil {
		return nil, "NONE", nil
	}

	cleanHsn := NormalizeHsn(hsn)
	if cleanHsn == "" {
		return nil, "NONE", nil
	}

	cacheKey := fmt.Sprintf("%s:%s:%s", countryCode, schemeType, cleanHsn)
	if val, ok := s.cache.Load(cacheKey); ok {
		if res, ok := val.(*models.CustomsTariffSchedule); ok {
			return res, "EXACT_8_DIGIT", nil
		}
	}

	// 1. Exact 8-digit match
	var record models.CustomsTariffSchedule
	err := s.db.WithContext(ctx).
		Where("country_code = ? AND scheme_type = ? AND hsn_code = ? AND is_active = true", countryCode, schemeType, cleanHsn).
		First(&record).Error

	if err == nil {
		s.cache.Store(cacheKey, &record)
		return &record, "EXACT_8_DIGIT", nil
	}

	// 2. Fallback to 6-digit subheading match if user provided partial code
	if len(cleanHsn) >= 6 {
		prefix6 := cleanHsn[:6]
		err = s.db.WithContext(ctx).
			Where("country_code = ? AND scheme_type = ? AND hsn_code LIKE ? AND is_active = true", countryCode, schemeType, prefix6+"%").
			Order("hsn_code ASC").
			First(&record).Error
		if err == nil {
			return &record, "SUBHEADING_6_DIGIT", nil
		}
	}

	// 3. Fallback to 4-digit heading match
	if len(cleanHsn) >= 4 {
		prefix4 := cleanHsn[:4]
		err = s.db.WithContext(ctx).
			Where("country_code = ? AND scheme_type = ? AND hsn_code LIKE ? AND is_active = true", countryCode, schemeType, prefix4+"%").
			Order("hsn_code ASC").
			First(&record).Error
		if err == nil {
			return &record, "HEADING_4_DIGIT", nil
		}
	}

	return nil, "NONE", nil
}

// CalculateBenefit computes the statutory or firm-override RoDTEP/Drawback claim
func (s *TariffScheduleService) CalculateBenefit(
	ctx context.Context,
	countryCode, schemeType, rawHsn string,
	qty float64,
	qtyUnit string,
	fobLocal float64,
	fxRate float64,
	firmOverrideRate string,
) *TariffBenefitResult {
	if countryCode == "" {
		countryCode = "IN"
	}
	if schemeType == "" {
		schemeType = "RODTEP"
	}

	// Check if firm profile specifies a deliberate manual override rate
	cleanOverride := strings.TrimSpace(firmOverrideRate)
	if cleanOverride != "" && cleanOverride != "1.50%" && cleanOverride != "1.5%" {
		var overrideVal float64
		numStr := strings.TrimSuffix(cleanOverride, "%")
		if _, err := fmt.Sscanf(numStr, "%f", &overrideVal); err == nil && overrideVal > 0 {
			benefitLocal := (fobLocal * overrideVal) / 100.0
			benefitFC := 0.0
			if fxRate > 0 {
				benefitFC = benefitLocal / fxRate
			}
			return &TariffBenefitResult{
				CountryCode:  countryCode,
				SchemeType:   schemeType,
				HsnCode:      rawHsn,
				RateType:     "OVERRIDE",
				RateValue:    overrideVal,
				RateLabel:    fmt.Sprintf("%.2f%%", overrideVal),
				BenefitLocal: benefitLocal,
				BenefitFC:    benefitFC,
				MatchLevel:   "FIRM_OVERRIDE",
				StatusNote:   "Firm Profile Custom Override Applied",
			}
		}
	}

	// Lookup official tariff schedule from database
	record, matchLevel, err := s.LookupTariffRecord(ctx, countryCode, schemeType, rawHsn)
	if err != nil || record == nil {
		return &TariffBenefitResult{
			CountryCode:  countryCode,
			SchemeType:   schemeType,
			HsnCode:      rawHsn,
			RateType:     "NOT_FOUND",
			RateValue:    0.0,
			RateLabel:    "Not Available",
			BenefitLocal: 0.0,
			BenefitFC:    0.0,
			MatchLevel:   "NONE",
			StatusNote:   "Tariff rate not notified in Appendix 4R",
		}
	}

	res := &TariffBenefitResult{
		CountryCode:  record.CountryCode,
		SchemeType:   record.SchemeType,
		HsnCode:      record.HsCode,
		Description:  record.Description,
		RateType:     record.RateType,
		RateValue:    record.RateValue,
		CapPerUnit:   record.CapPerUnit,
		StatutoryUQC: record.Uqc,
		MatchLevel:   matchLevel,
		Notification: record.Notification,
	}

	// Convert cargo quantity to statutory UQC
	convertedQty, unitOK := ConvertQuantity(qty, qtyUnit, record.Uqc)
	if !unitOK && record.Uqc != "" && strings.TrimSpace(qtyUnit) != "" {
		res.UnitMismatch = true
	}

	switch record.RateType {
	case "NIL":
		res.RateLabel = "NIL"
		res.BenefitLocal = 0.0
		res.BenefitFC = 0.0
		res.StatusNote = "Product is explicitly ineligible (RoDTEP = NIL)"

	case "FIXED_PER_UQC":
		res.RateLabel = fmt.Sprintf("₹ %.2f / %s", record.RateValue, record.Uqc)
		if res.UnitMismatch {
			res.BenefitLocal = 0.0
			res.BenefitFC = 0.0
			res.StatusNote = fmt.Sprintf("Unit mismatch (deal in %s, statutory rate in %s) — enter quantity in %s to calculate", StandardizeUQC(qtyUnit), record.Uqc, record.Uqc)
			break
		}
		res.BenefitLocal = convertedQty * record.RateValue
		if fxRate > 0 {
			res.BenefitFC = res.BenefitLocal / fxRate
		}
		res.StatusNote = fmt.Sprintf("Fixed rate applied: ₹%.2f per %s", record.RateValue, record.Uqc)

	case "PERCENT":
		res.RateLabel = fmt.Sprintf("%.2f%%", record.RateValue)
		uncappedBenefit := (fobLocal * record.RateValue) / 100.0

		if record.CapPerUnit != nil && *record.CapPerUnit > 0 {
			res.CapLabel = fmt.Sprintf("Max ₹ %.2f / %s", *record.CapPerUnit, record.Uqc)
			if res.UnitMismatch {
				res.BenefitLocal = uncappedBenefit
				res.StatusNote = fmt.Sprintf("Notified rate: %.2f%% (cap check skipped: deal unit %s != %s)", record.RateValue, StandardizeUQC(qtyUnit), record.Uqc)
			} else {
				maxCapLimit := convertedQty * (*record.CapPerUnit)
				if uncappedBenefit > maxCapLimit && maxCapLimit > 0 {
					res.BenefitLocal = maxCapLimit
					res.CapApplied = true
					res.StatusNote = fmt.Sprintf("Statutory cap limit applied (Max ₹%.2f/%s)", *record.CapPerUnit, record.Uqc)
				} else {
					res.BenefitLocal = uncappedBenefit
					res.StatusNote = fmt.Sprintf("Notified gazette rate: %.2f%%", record.RateValue)
				}
			}
		} else {
			res.BenefitLocal = uncappedBenefit
			res.StatusNote = fmt.Sprintf("Notified gazette rate: %.2f%%", record.RateValue)
		}

		if fxRate > 0 {
			res.BenefitFC = res.BenefitLocal / fxRate
		}
	}

	// Round to 2 decimal places for financial precision
	res.BenefitLocal = math.Round(res.BenefitLocal*100) / 100
	res.BenefitFC = math.Round(res.BenefitFC*100) / 100

	return res
}

