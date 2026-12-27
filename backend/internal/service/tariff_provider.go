package service

import (
	"errors"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	TariffSourceUKLive     = "uk_hmrc_live"
	TariffSourceUSLive     = "us_itc_live"
	TariffSourceCALive     = "ca_cbsa_live"
	TariffSourceEUTaric    = "eu_taric_local"
	TariffSourceSimplyDuty = "simplyduty_api"
	TariffSourceWTOLive    = "wto_live"
	TariffSourceWITSLive   = "wits_live"
	TariffSourceFallback   = "estimated_fallback"
	TariffSourceUnavail    = "unavailable"

	DutyKindAdValorem = "ad_valorem"
	DutyKindFree      = "free"
	DutyKindSpecific  = "specific"
	DutyKindCompound  = "compound"
	DutyKindUnknown   = "unknown"
)

var (
	rePurePercent   = regexp.MustCompile(`^\s*(\d+(?:\.\d+)?)\s*%\s*$`)
	reSpecificToken = regexp.MustCompile(`(?i)(/|¢|£|\$|€|\bgbp\b|\busd\b|\beur\b|\bper\b|\bkg\b|\blb\b|\bliter\b|\blitre\b|\bgallon\b|\beach\b|\bpair\b|\bdoz|\bno\.|\bunit\b|\bmin\b|\bmax\b|\btonne\b|\b100\s*kg|\b1000\s*kg)`)
	reNonDigits     = regexp.MustCompile(`[^0-9]`)
)

// TariffCandidate describes one selectable 8/10-digit national tariff line returned
// when a broad HS6 code matches multiple official sub-lines.
type TariffCandidate struct {
	Code        string   `json:"code"`         // Digits only, e.g. "1006302110"
	DisplayCode string   `json:"display_code"` // Formatted, e.g. "1006.30.21.10"
	Description string   `json:"description"`
	Language    string   `json:"language"` // "en" | "fr"
	RawMFNText  string   `json:"raw_mfn_text,omitempty"`
	DutyKind    string   `json:"duty_kind,omitempty"`
	MFNRate     *float64 `json:"mfn_rate,omitempty"`
	Source      string   `json:"source"`
}

// TariffQuote is the normalized output returned by any official national tariff API
// (UK HMRC Trade Tariff v2, USITC HTS REST) or the World Bank WITS fallback.
// MFNRate and FTARate are nullable so non-ad-valorem duties (specific/compound) are
// NEVER silently coerced to 0%.
type TariffQuote struct {
	NationalCode   string
	MFNRate        *float64
	FTARate        *float64
	VATRate        *float64
	VATSource      string // "simplyduty_api" | ""
	RawMFNText     string
	RawFTAText     string
	DutyKind       string // "ad_valorem" | "free" | "specific" | "compound" | "unknown"
	FTADutyKind    string // "ad_valorem" | "free" | "specific" | "compound" | "unknown" | ""
	ProgramMatched string
	Footnotes      []string
	HSCandidates   []TariffCandidate
	Source         string // "uk_hmrc_live" | "us_itc_live" | "wits_live" | "estimated_fallback" | "unavailable"
	FTARateSource  string // "uk_hmrc_live" | "us_itc_live" | "wits_live" | "unavailable"
	SourceLabel    string
	DataYear       int
}

var eu27ISO2 = map[string]bool{
	"AT": true, "BE": true, "BG": true, "HR": true, "CY": true, "CZ": true,
	"DK": true, "EE": true, "FI": true, "FR": true, "DE": true, "GR": true,
	"HU": true, "IE": true, "IT": true, "LV": true, "LT": true, "LU": true,
	"MT": true, "NL": true, "PL": true, "PT": true, "RO": true, "SK": true,
	"SI": true, "ES": true, "SE": true,
}

var iso3ToISO2Fallback = map[string]string{
	"GBR": "GB", "UK": "GB", "USA": "US", "IND": "IN", "ARE": "AE", "UAE": "AE",
	"DEU": "DE", "FRA": "FR", "ITA": "IT", "ESP": "ES", "NLD": "NL", "BEL": "BE",
	"POL": "PL", "SWE": "SE", "AUT": "AT", "DNK": "DK", "FIN": "FI", "PRT": "PT",
	"GRC": "GR", "CZE": "CZ", "ROU": "RO", "HUN": "HU", "IRL": "IE", "BGR": "BG",
	"HRV": "HR", "SVK": "SK", "SVN": "SI", "LTU": "LT", "LVA": "LV", "EST": "EE",
	"LUX": "LU", "MLT": "MT", "CYP": "CY", "VNM": "VN", "CHN": "CN", "JPN": "JP",
	"KOR": "KR", "SGP": "SG", "AUS": "AU", "NZL": "NZ", "CAN": "CA", "MEX": "MX",
	"BRA": "BR", "CHL": "CL", "COL": "CO", "PER": "PE", "ISR": "IL", "JOR": "JO",
	"ARG": "AR", "URY": "UY", "KHM": "KH", "MMR": "MM", "UKR": "UA",
	"MAR": "MA", "OMN": "OM", "BHR": "BH", "SAU": "SA", "QAT": "QA", "KWT": "KW",
	"PAN": "PA", "BGD": "BD", "PAK": "PK", "LKA": "LK", "IDN": "ID", "MYS": "MY",
	"THA": "TH", "PHL": "PH", "TUR": "TR", "EGY": "EG", "ZAF": "ZA", "NGA": "NG",
	"KEN": "KE", "ETH": "ET", "GHA": "GH", "TZA": "TZ", "CHE": "CH", "NOR": "NO",
	"RUS": "RU", "BLR": "BY", "CUB": "CU", "PRK": "KP",
}

// resolveTariffISO2 resolves ISO-2, ISO-3, UK aliases, or country names to uppercase ISO-2
// by reusing the package's existing normalizeCountryISO2 map.
func resolveTariffISO2(input string) string {
	clean := strings.TrimSpace(input)
	if clean == "" {
		return ""
	}
	upper := strings.ToUpper(clean)
	if upper == "UK" {
		return "GB"
	}
	if mapped, ok := iso3ToISO2Fallback[upper]; ok {
		return mapped
	}
	norm := normalizeCountryISO2(clean)
	if norm == "UK" {
		return "GB"
	}
	if mapped, ok := iso3ToISO2Fallback[norm]; ok {
		return mapped
	}
	return norm
}

func isEU27ISO2(iso2 string) bool {
	return eu27ISO2[strings.ToUpper(strings.TrimSpace(iso2))]
}

func isAuthoritativeTariffSource(src string) bool {
	return src == TariffSourceUKLive || src == TariffSourceUSLive || src == TariffSourceCALive || src == TariffSourceEUTaric || src == TariffSourceWTOLive || src == TariffSourceWITSLive
}

func isLiveNationalTariffSource(src string) bool {
	return src == TariffSourceUKLive || src == TariffSourceUSLive || src == TariffSourceCALive || src == TariffSourceEUTaric
}

// classifyAndParseDuty safely parses an official customs duty string into a numeric percentage
// ONLY when it is unambiguously ad valorem or Free. Specific/compound duties return nil so
// downstream math and UI never coerce e.g. "1.4¢/kg" or "£121.00 / 1,000 kg" into 0%.
func classifyAndParseDuty(raw string) (*float64, string) {
	s := strings.TrimSpace(raw)
	if s == "" || s == "-" || strings.EqualFold(s, "n/a") {
		return nil, DutyKindUnknown
	}
	lower := strings.ToLower(s)
	if lower == "free" || lower == "duty-free" || lower == "duty free" {
		z := 0.0
		return &z, DutyKindFree
	}
	if m := rePurePercent.FindStringSubmatch(s); len(m) == 2 {
		val, err := strconv.ParseFloat(m[1], 64)
		if err == nil {
			if val == 0 {
				z := 0.0
				return &z, DutyKindFree
			}
			return &val, DutyKindAdValorem
		}
	}
	hasPct := strings.Contains(s, "%")
	hasSpecific := reSpecificToken.MatchString(s) || strings.Contains(s, "+")
	if hasPct && hasSpecific {
		return nil, DutyKindCompound
	}
	if hasSpecific {
		return nil, DutyKindSpecific
	}
	return nil, DutyKindUnknown
}

func canComputeAuthoritativeDutySaved(q TariffQuote) bool {
	if !isAuthoritativeTariffSource(q.Source) || !isAuthoritativeTariffSource(q.FTARateSource) {
		return false
	}
	if q.MFNRate == nil || q.FTARate == nil {
		return false
	}
	mfnOK := q.DutyKind == DutyKindAdValorem || q.DutyKind == DutyKindFree
	ftaOK := q.FTADutyKind == DutyKindAdValorem || q.FTADutyKind == DutyKindFree
	return mfnOK && ftaOK
}

// TariffWaterfall orchestrates ranked official live tariff providers with automatic
// fallback to World Bank WITS / UNCTAD TRAINS for EU27 and the rest of the world.
type TariffWaterfall struct {
	uk         *ukTradeTariffProvider
	us         *usITCTariffProvider
	ca         *caCBSATariffProvider
	eu         *euTaricDBProvider
	simplyDuty *simplyDutyProvider
	wto        *WTOAPIClient
	witsLookup func(reporter, partner, hsCode string) (WITSTariffResult, error)
}

func newDefaultTariffWaterfall() *TariffWaterfall {
	return &TariffWaterfall{
		uk:         newUKTradeTariffProvider("", nil),
		us:         newUSITCTariffProvider("", nil),
		ca:         newCACBSATariffProvider("", nil),
		simplyDuty: newSimplyDutyProvider("", "", nil),
		wto:        NewWTOAPIClient("", "", "", nil),
		witsLookup: FetchTariffRate,
	}
}

// Resolve fetches the highest-accuracy tariff quote available for (origin, dest, hsCode).
func (w *TariffWaterfall) Resolve(originInput, destInput, hsCode string) TariffQuote {
	originISO2 := resolveTariffISO2(originInput)
	destISO2 := resolveTariffISO2(destInput)
	hsDigits := reNonDigits.ReplaceAllString(strings.TrimSpace(hsCode), "")

	// Layer 1: Official Live National Customs REST APIs
	if len(hsDigits) >= 4 {
		switch destISO2 {
		case "GB":
			if w.uk != nil {
				if q, ok := w.uk.Lookup(originISO2, hsDigits); ok {
					return q
				}
				log.Printf("[TariffWaterfall] UK live API miss for %s->%s/%s — falling back to WITS", originISO2, destISO2, hsDigits)
			}
		case "US":
			if w.us != nil {
				if q, ok := w.us.Lookup(originISO2, hsDigits); ok {
					return q
				}
				log.Printf("[TariffWaterfall] USITC live API miss for %s->%s/%s — falling back to WITS", originISO2, destISO2, hsDigits)
			}
		case "CA":
			if w.ca != nil {
				if q, ok := w.ca.Lookup(originISO2, hsDigits); ok {
					return q
				}
				log.Printf("[TariffWaterfall] Canada CBSA live API miss for %s->%s/%s — falling back to WITS", originISO2, destISO2, hsDigits)
			}
		}
		if isEU27ISO2(destISO2) && w.eu != nil {
			if q, ok := w.eu.Lookup(originISO2, destISO2, hsDigits); ok {
				return q
			}
		}
	}

	// Layer 1b: SimplyDuty commercial fallback (ONLY for non-UK/US/CA/EU corridors when SIMPLYDUTY_API_KEY is configured,
	// so free/limited credits are never wasted on corridors already served by official live government feeds).
	hasFreeLiveFeed := destISO2 == "GB" || destISO2 == "US" || destISO2 == "CA" || isEU27ISO2(destISO2)
	if !hasFreeLiveFeed && len(hsDigits) >= 6 && w.simplyDuty != nil && w.simplyDuty.Configured() {
		if q, ok := w.simplyDuty.Lookup(originISO2, destISO2, hsDigits); ok && q.Source == TariffSourceSimplyDuty {
			return q
		}
	}

	// Layer 2: World Bank WITS / UNCTAD TRAINS (global fallback covering 190+ economies including EU27)
	q := w.resolveViaWITS(originInput, destInput, destISO2, hsDigits)
	// Layer 2b: If WITS returned unavailable/fallback (and NOT a proven specific/mixed non-ad-valorem heading),
	// try official WTO Timeseries applied MFN average. Never overwrite a WITS non-ad-valorem guard with WTO 0.0%.
	isProvenNonAdValorem := q.DutyKind == DutyKindSpecific || q.DutyKind == DutyKindCompound
	if (q.Source == TariffSourceUnavail || q.Source == TariffSourceFallback) && !isProvenNonAdValorem && w.wto != nil {
		if wtoRes, ok := w.wto.LookupTimeseriesMFN(destISO2, hsDigits); ok {
			val := wtoRes.Rate
			q.MFNRate = &val
			q.RawMFNText = formatPercentRaw(val)
			if val == 0 {
				// Without WITS NBR_NA_LINES verification, WTO HS_A_0010 0.0% can hide per-kg/TRQ duties
				// (verified live on Japan rice 100630). Keep DutyKindUnknown so P&L auto-apply stays locked.
				q.DutyKind = DutyKindUnknown
				q.Footnotes = append(q.Footnotes, "WTO Timeseries reports a 0.0% average without non-ad-valorem line counts — verify whether weight/unit or tariff-quota duties apply before treating as duty-free or applying to P&L.")
			} else {
				q.DutyKind = DutyKindAdValorem
			}
			q.Source = TariffSourceWTOLive
			q.DataYear = wtoRes.Year
			q.SourceLabel = witsLabel("WTO Applied MFN Avg", wtoRes.Year)
			q.Footnotes = append(q.Footnotes, "WTO Timeseries HS_A_0010 is a simple average applied MFN rate across national sub-lines — verify the exact 8/10-digit customs line duty and check for specific/weight-based duties.")
		}
	}
	return q
}

func (w *TariffWaterfall) resolveViaWITS(originInput, destInput, destISO2, hsDigits string) TariffQuote {
	quote := TariffQuote{
		DutyKind:      DutyKindUnknown,
		FTADutyKind:   "",
		Source:        TariffSourceUnavail,
		FTARateSource: TariffSourceUnavail,
		SourceLabel:   "Rate Unavailable",
	}
	if isEU27ISO2(destISO2) {
		quote.Footnotes = append(quote.Footnotes, "EU TARIC has no free public live REST API — showing World Bank WITS / UNCTAD HS6 data. Verify exact 10-digit EU duty on Access2Markets.")
	}

	reporterCode, rErr := ToWITSCode(destInput)
	if rErr != nil {
		if destISO2 != "" {
			reporterCode, rErr = ToWITSCode(destISO2)
		}
	}
	partnerCode, pErr := ToWITSCode(originInput)
	if pErr != nil {
		if o2 := resolveTariffISO2(originInput); o2 != "" {
			partnerCode, pErr = ToWITSCode(o2)
		}
	}
	if rErr != nil || reporterCode == "" || w.witsLookup == nil || hsDigits == "" {
		return quote
	}

	// WITS expects HS6
	hs6 := hsDigits
	if len(hs6) > 6 {
		hs6 = hs6[:6]
	}

	type resPair struct {
		res WITSTariffResult
		err error
	}
	mfnCh := make(chan resPair, 1)
	ftaCh := make(chan resPair, 1)

	go func() {
		r, err := w.witsLookup(reporterCode, "000", hs6)
		mfnCh <- resPair{res: r, err: err}
	}()
	go func() {
		if pErr != nil || partnerCode == "" {
			ftaCh <- resPair{res: WITSTariffResult{Source: TariffSourceUnavail}}
			return
		}
		r, err := w.witsLookup(reporterCode, partnerCode, hs6)
		ftaCh <- resPair{res: r, err: err}
	}()

	mfnRes := <-mfnCh
	ftaRes := <-ftaCh

	if errors.Is(mfnRes.err, errWITSAllNonAdValorem) {
		quote.Source = TariffSourceUnavail
		quote.DutyKind = DutyKindSpecific
		quote.DataYear = mfnRes.res.Year
		quote.SourceLabel = witsLabel("Specific / Non-Ad-Valorem", quote.DataYear)
		quote.Footnotes = append(quote.Footnotes, "All tariff sub-lines in WITS are non-ad-valorem (weight/unit-based) — verify exact duty with your customs broker.")
		return quote
	}
	if errors.Is(mfnRes.err, errWITSMixedNonAdValorem) {
		quote.Source = TariffSourceUnavail
		quote.DutyKind = DutyKindCompound
		quote.DataYear = mfnRes.res.Year
		quote.SourceLabel = witsLabel("Mixed / Verify Duty", quote.DataYear)
		quote.Footnotes = append(quote.Footnotes, "WITS indicates non-ad-valorem (weight/unit-based) sub-line(s) exist under this HS6 heading — cannot safely report a % average or 0% free. Verify exact duty with your customs broker.")
		return quote
	}

	if mfnRes.res.Source != "" {
		quote.Source = mfnRes.res.Source
	}
	if ftaRes.res.Source != "" {
		quote.FTARateSource = ftaRes.res.Source
	}
	quote.DataYear = mfnRes.res.Year

	if quote.Source != TariffSourceUnavail {
		val := mfnRes.res.Rate
		quote.MFNRate = &val
		quote.RawMFNText = formatPercentRaw(val)
		if val == 0 {
			quote.DutyKind = DutyKindFree
		} else {
			quote.DutyKind = DutyKindAdValorem
		}
	}
	if quote.FTARateSource != TariffSourceUnavail {
		val := ftaRes.res.Rate
		quote.FTARate = &val
		quote.RawFTAText = formatPercentRaw(val)
		if val == 0 {
			quote.FTADutyKind = DutyKindFree
		} else {
			quote.FTADutyKind = DutyKindAdValorem
		}
	}

	switch quote.Source {
	case TariffSourceWITSLive:
		if quote.FTARateSource != TariffSourceWITSLive {
			// MFN live, bilateral rate missing — surface honest label without falsely asserting FTA savings
			quote.SourceLabel = witsLabel("WITS / UNCTAD", quote.DataYear)
		} else {
			quote.SourceLabel = witsLabel("WITS Live", quote.DataYear)
		}
	case TariffSourceFallback:
		quote.SourceLabel = witsLabel("Est. Fallback", quote.DataYear)
	default:
		quote.SourceLabel = "Rate Unavailable"
	}

	return quote
}

func formatPercentRaw(v float64) string {
	if v == float64(int64(v)) {
		return fmt.Sprintf("%.1f%%", v)
	}
	return fmt.Sprintf("%.2f%%", v)
}

func witsLabel(prefix string, year int) string {
	if year > 1990 && year <= time.Now().Year()+1 {
		return fmt.Sprintf("%s · %d", prefix, year)
	}
	return prefix
}

func appendUniqueStr(dst []string, val string, maxLen int) []string {
	v := strings.TrimSpace(val)
	if v == "" || (maxLen > 0 && len(dst) >= maxLen) {
		return dst
	}
	for _, existing := range dst {
		if strings.EqualFold(existing, v) {
			return dst
		}
	}
	return append(dst, v)
}
