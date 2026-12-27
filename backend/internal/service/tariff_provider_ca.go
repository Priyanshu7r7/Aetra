package service

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const defaultCBSATariffBaseURL = "https://ccapi-ipacc.cbsa-asfc.cloud-nuage.canada.ca/v1/tariff-srv/tariffClassifications"

// Official CBSA Tariff Treatment Codes (Memorandum D17-1-10) mapped strictly
// to unambiguous partner countries/agreements.
var caGeneralTariffOrigins = map[string]bool{
	"BY": true, // Belarus (MFN revoked)
	"KP": true, // North Korea
	"RU": true, // Russia (MFN revoked)
}

var caCPTPPMembers = map[string]bool{
	"AU": true, "BN": true, "CL": true, "JP": true, "MX": true,
	"MY": true, "NZ": true, "PE": true, "SG": true, "VN": true,
}

type caCBSATariffProvider struct {
	baseURL    string
	httpClient *http.Client
}

func newCACBSATariffProvider(baseURL string, client *http.Client) *caCBSATariffProvider {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultCBSATariffBaseURL
	}
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	return &caCBSATariffProvider{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: client,
	}
}

type caODataResponse struct {
	D struct {
		Results []caTariffRow `json:"results"`
	} `json:"d"`
}

type caTariffRow struct {
	TariffNumber            string `json:"TariffNumber"`
	TariffItemNumber        string `json:"TariffItemNumber"`
	Description             string `json:"Description"`
	GSTIndicator            bool   `json:"GSTIndicator"`
	PermitRequiredIndicator bool   `json:"PermitRequiredIndicator"`
	QuotaIndicator          bool   `json:"QuotaIndicator"`
	InactiveIndicator       bool   `json:"InactiveIndicator"`
	ToCustomsDuties         struct {
		Results []caCustomsDutyRow `json:"results"`
	} `json:"to_customsDuties"`
}

type caCustomsDutyRow struct {
	TariffTreatmentCode    string `json:"TariffTreatmentCode"`
	FreeQualifierIndicator string `json:"FreeQualifierIndicator"`
	AdValoremRateRegValue  string `json:"AdValoremRateRegValue"`
	SpecificRateRegValue   string `json:"SpecificRateRegValue"`
	UnitOfMeasureCode      string `json:"UnitOfMeasureCode"`
	InactiveIndicator      bool   `json:"InactiveIndicator"`
}

// formatCADottedPrefix converts raw HS digits into CBSA's dotted TariffNumber prefix (e.g. "100630" -> "1006.30").
func formatCADottedPrefix(hsDigits string) string {
	d := reNonDigits.ReplaceAllString(strings.TrimSpace(hsDigits), "")
	switch {
	case len(d) >= 10:
		return fmt.Sprintf("%s.%s.%s.%s", d[0:4], d[4:6], d[6:8], d[8:10])
	case len(d) >= 8:
		return fmt.Sprintf("%s.%s.%s", d[0:4], d[4:6], d[6:8])
	case len(d) >= 6:
		return fmt.Sprintf("%s.%s", d[0:4], d[4:6])
	case len(d) >= 4:
		return d[0:4]
	default:
		return d
	}
}

func (p *caCBSATariffProvider) Lookup(originISO2, hsDigits string) (TariffQuote, bool) {
	if len(hsDigits) < 4 {
		return TariffQuote{}, false
	}
	prefix := formatCADottedPrefix(hsDigits)
	// Build query string carefully: CBSA SAP OData expects literal '$filter'/'$expand' and header 'Accept-Language: EN'.
	filterExpr := url.QueryEscape(fmt.Sprintf("startswith(TariffNumber,'%s')", prefix))
	endpoint := fmt.Sprintf(
		"%s?$filter=%s&$expand=to_customsDuties&$top=20&sap-language=EN&$format=json",
		p.baseURL, filterExpr,
	)

	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return TariffQuote{}, false
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", "EN")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return TariffQuote{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return TariffQuote{}, false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return TariffQuote{}, false
	}
	var payload caODataResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return TariffQuote{}, false
	}
	return parseCACBSARows(payload.D.Results, originISO2, hsDigits)
}

func parseCACBSARows(rows []caTariffRow, originISO2, hsDigits string) (TariffQuote, bool) {
	active := make([]caTariffRow, 0, len(rows))
	for _, r := range rows {
		if r.InactiveIndicator || len(r.ToCustomsDuties.Results) == 0 {
			continue
		}
		active = append(active, r)
	}
	if len(active) == 0 {
		return TariffQuote{}, false
	}

	// Pick exact match when 8-10 digits supplied, else longest matching prefix, else first active row.
	chosen := active[0]
	for _, r := range active {
		rDigits := reNonDigits.ReplaceAllString(r.TariffNumber, "")
		if len(hsDigits) >= 8 && strings.HasPrefix(rDigits, hsDigits) {
			chosen = r
			break
		}
		if len(rDigits) > len(reNonDigits.ReplaceAllString(chosen.TariffNumber, "")) && strings.HasPrefix(hsDigits, rDigits) {
			chosen = r
		}
	}

	byCode := make(map[string]caCustomsDutyRow, len(chosen.ToCustomsDuties.Results))
	for _, d := range chosen.ToCustomsDuties.Results {
		if d.InactiveIndicator {
			continue
		}
		code := strings.TrimSpace(d.TariffTreatmentCode)
		if code != "" {
			byCode[code] = d
		}
	}

	origin := strings.ToUpper(strings.TrimSpace(originISO2))
	var footnotes []string
	if len(active) > 1 {
		prefix6 := hsDigits
		if len(prefix6) > 6 {
			prefix6 = prefix6[:6]
		}
		footnotes = appendUniqueStr(footnotes, fmt.Sprintf("Multiple Canadian 10-digit tariff lines (%d rows) match HS %s — confirm final classification with a Canadian customs broker.", len(active), prefix6), 8)
	}

	isGeneral := caGeneralTariffOrigins[origin]
	mfnRow, hasMFN := byCode["002"]
	if isGeneral {
		if genRow, ok := byCode["003"]; ok {
			mfnRow = genRow
			hasMFN = true
			footnotes = appendUniqueStr(footnotes, fmt.Sprintf("Canada General Tariff (Code 003) applies to origin %s instead of MFN.", origin), 8)
		}
	}
	if !hasMFN {
		return TariffQuote{}, false
	}

	rawMFN, mfnRate, mfnKind := parseCADutyRow(mfnRow)
	if rawMFN == "" {
		return TariffQuote{}, false
	}

	q := TariffQuote{
		NationalCode:  strings.TrimSpace(chosen.TariffNumber),
		MFNRate:       mfnRate,
		RawMFNText:    rawMFN,
		DutyKind:      mfnKind,
		Source:        TariffSourceCALive,
		FTARateSource: TariffSourceUnavail,
		SourceLabel:   "Official Live · Canada CBSA",
		DataYear:      time.Now().Year(),
	}

	// Match explicit Canadian bilateral/regional FTA treatment code (never guess unilateral eligibility).
	if !isGeneral && origin != "" {
		for _, cand := range candidateCAFTATreatments(origin) {
			if row, ok := byCode[cand.code]; ok {
				rawFTA, fRate, fKind := parseCADutyRow(row)
				if rawFTA != "" {
					q.FTARate = fRate
					q.RawFTAText = rawFTA
					q.FTADutyKind = fKind
					q.ProgramMatched = cand.program
					q.FTARateSource = TariffSourceCALive
					break
				}
			}
		}
	}

	if chosen.GSTIndicator {
		footnotes = appendUniqueStr(footnotes, "Canadian GST applies at import (verify GST/HST applicability for your importer of record).", 8)
	}
	if chosen.PermitRequiredIndicator {
		footnotes = appendUniqueStr(footnotes, "CBSA Permit Required flag is ON — import permit required prior to customs release.", 8)
	}
	if chosen.QuotaIndicator {
		footnotes = appendUniqueStr(footnotes, "CBSA Tariff Rate Quota (TRQ) flag is ON — confirm quota allocation with Global Affairs Canada.", 8)
	}
	if len(active) > 1 {
		limit := len(active)
		if limit > 20 {
			limit = 20
		}
		q.HSCandidates = make([]TariffCandidate, 0, limit)
		for i := 0; i < limit; i++ {
			r := active[i]
			rDigits := reNonDigits.ReplaceAllString(r.TariffNumber, "")
			rRaw, rRate, rKind := "", (*float64)(nil), DutyKindUnknown
			for _, d := range r.ToCustomsDuties.Results {
				if d.InactiveIndicator {
					continue
				}
				code := strings.TrimSpace(d.TariffTreatmentCode)
				if (isGeneral && code == "003") || (!isGeneral && code == "002") {
					rRaw, rRate, rKind = parseCADutyRow(d)
					break
				}
			}
			q.HSCandidates = append(q.HSCandidates, TariffCandidate{
				Code:        rDigits,
				DisplayCode: strings.TrimSpace(r.TariffNumber),
				Description: strings.TrimSpace(r.Description),
				Language:    "en",
				RawMFNText:  rRaw,
				DutyKind:    rKind,
				MFNRate:     rRate,
				Source:      TariffSourceCALive,
			})
		}
	}
	q.Footnotes = footnotes
	return q, true
}

type caFTACandidate struct {
	code    string
	program string
}

func candidateCAFTATreatments(originISO2 string) []caFTACandidate {
	switch originISO2 {
	case "US":
		return []caFTACandidate{{code: "010", program: "CUSMA / USMCA (United States)"}}
	case "MX":
		return []caFTACandidate{{code: "011", program: "CUSMA / USMCA (Mexico)"}, {code: "033", program: "CPTPP"}}
	case "GB":
		return []caFTACandidate{{code: "034", program: "Canada-UK TCA (UKT)"}, {code: "035", program: "CPTPP (UK)"}}
	case "KR":
		return []caFTACandidate{{code: "030", program: "Canada-Korea FTA (CKFTA)"}}
	case "CO":
		return []caFTACandidate{{code: "026", program: "Canada-Colombia FTA"}}
	case "UA":
		return []caFTACandidate{{code: "032", program: "Canada-Ukraine FTA (CUFTA)"}}
	}
	if isEU27ISO2(originISO2) {
		return []caFTACandidate{{code: "031", program: "CETA (Canada-EU)"}}
	}
	if caCPTPPMembers[originISO2] {
		return []caFTACandidate{{code: "033", program: "CPTPP"}}
	}
	return nil
}

func parseCADutyRow(d caCustomsDutyRow) (raw string, rate *float64, kind string) {
	adVal, _ := strconv.ParseFloat(strings.TrimSpace(d.AdValoremRateRegValue), 64)
	spec, _ := strconv.ParseFloat(strings.TrimSpace(d.SpecificRateRegValue), 64)
	isFree := strings.EqualFold(strings.TrimSpace(d.FreeQualifierIndicator), "X")
	uom := strings.TrimSpace(d.UnitOfMeasureCode)
	if uom == "-" {
		uom = ""
	}

	if isFree && adVal == 0 && spec == 0 {
		z := 0.0
		return "Free", &z, DutyKindFree
	}
	if adVal > 0 && spec > 0 {
		if uom != "" {
			return fmt.Sprintf("%s + CAD %.4g / %s", formatPercentRaw(adVal), spec, uom), nil, DutyKindCompound
		}
		return fmt.Sprintf("%s + CAD %.4g specific", formatPercentRaw(adVal), spec), nil, DutyKindCompound
	}
	if spec > 0 {
		if uom != "" {
			return fmt.Sprintf("CAD %.4g / %s", spec, uom), nil, DutyKindSpecific
		}
		return fmt.Sprintf("CAD %.4g specific", spec), nil, DutyKindSpecific
	}
	if adVal > 0 {
		v := adVal
		return formatPercentRaw(v), &v, DutyKindAdValorem
	}
	if adVal == 0 && spec == 0 && isFree {
		z := 0.0
		return "Free", &z, DutyKindFree
	}
	return "", nil, DutyKindUnknown
}
