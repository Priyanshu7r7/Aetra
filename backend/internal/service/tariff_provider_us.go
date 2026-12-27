package service

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const defaultUSITCBaseURL = "https://hts.usitc.gov/reststop/search"

var (
	reUSSpecialClause = regexp.MustCompile(`([^()]+?)\s*\(([^)]+)\)`)
)

// usExplicitBilateralCodes maps US HTS "special" program codes ONLY when the code
// maps unambiguously to specific partner countries under active statutory agreements.
// Non-guaranteed/expiring unilateral programs (A, A+, D, E, S) are surfaced as notes
// instead of falsely auto-claiming 0% duty.
var usExplicitBilateralCodes = map[string]string{
	"AU": "US-Australia FTA",
	"BH": "US-Bahrain FTA",
	"CA": "USMCA (Canada)",
	"CL": "US-Chile FTA",
	"CO": "US-Colombia TPA",
	"CR": "CAFTA-DR (Costa Rica)",
	"DO": "CAFTA-DR (Dominican Republic)",
	"GT": "CAFTA-DR (Guatemala)",
	"HN": "CAFTA-DR (Honduras)",
	"IL": "US-Israel FTA",
	"JO": "US-Jordan FTA",
	"KR": "KORUS FTA (South Korea)",
	"MA": "US-Morocco FTA",
	"MX": "USMCA (Mexico)",
	"NI": "CAFTA-DR (Nicaragua)",
	"OM": "US-Oman FTA",
	"PA": "US-Panama TPA",
	"PE": "US-Peru TPA",
	"SG": "US-Singapore FTA",
	"SV": "CAFTA-DR (El Salvador)",
}

var usCAFTACountries = map[string]string{
	"CR": "CAFTA-DR", "DO": "CAFTA-DR", "GT": "CAFTA-DR",
	"HN": "CAFTA-DR", "NI": "CAFTA-DR", "SV": "CAFTA-DR",
}

var usColumn2NonNTR = map[string]bool{
	"BY": true, // Belarus
	"CU": true, // Cuba
	"KP": true, // North Korea
	"RU": true, // Russia
}

type usITCTariffProvider struct {
	baseURL    string
	httpClient *http.Client
}

func newUSITCTariffProvider(baseURL string, client *http.Client) *usITCTariffProvider {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultUSITCBaseURL
	}
	if client == nil {
		client = &http.Client{Timeout: 6 * time.Second}
	}
	return &usITCTariffProvider{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: client,
	}
}

type usITCRow struct {
	HTSNo            string            `json:"htsno"`
	Description      string            `json:"description"`
	Indent           string            `json:"indent"`
	General          *string           `json:"general"`
	Special          *string           `json:"special"`
	Other            *string           `json:"other"`
	AdditionalDuties json.RawMessage   `json:"additionalDuties"`
	Footnotes        []json.RawMessage `json:"footnotes"`
}

func (p *usITCTariffProvider) Lookup(originISO2, hsDigits string) (TariffQuote, bool) {
	if len(hsDigits) < 6 {
		return TariffQuote{}, false
	}
	hs6 := hsDigits[:6]
	searchURL := fmt.Sprintf("%s?keyword=%s", p.baseURL, url.QueryEscape(hs6))

	req, err := http.NewRequest(http.MethodGet, searchURL, nil)
	if err != nil {
		return TariffQuote{}, false
	}
	req.Header.Set("Accept", "application/json")
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return TariffQuote{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return TariffQuote{}, false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return TariffQuote{}, false
	}
	var rows []usITCRow
	if err := json.Unmarshal(body, &rows); err != nil {
		return TariffQuote{}, false
	}
	return parseUSITCRows(rows, originISO2, hsDigits)
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

func parseUSITCRows(rows []usITCRow, originISO2, hsDigits string) (TariffQuote, bool) {
	if len(rows) == 0 {
		return TariffQuote{}, false
	}
	hs6 := hsDigits
	if len(hs6) > 6 {
		hs6 = hs6[:6]
	}

	type candidate struct {
		htsno            string
		digits           string
		description      string
		general          string
		special          string
		other            string
		footnotes        []string
		additionalDuties string
	}

	var candidates []candidate
	for _, r := range rows {
		htsno := strings.TrimSpace(r.HTSNo)
		digits := reNonDigits.ReplaceAllString(htsno, "")
		if digits == "" || !strings.HasPrefix(digits, hs6) {
			continue
		}
		general := derefStr(r.General)
		special := derefStr(r.Special)
		other := derefStr(r.Other)
		addDuties := parseUSAdditionalDuties(r.AdditionalDuties)
		fns := parseUSFootnotes(r.Footnotes)
		if general == "" && other == "" && special == "" {
			continue
		}
		candidates = append(candidates, candidate{
			htsno:            htsno,
			digits:           digits,
			description:      strings.TrimSpace(r.Description),
			general:          general,
			special:          special,
			other:            other,
			footnotes:        fns,
			additionalDuties: addDuties,
		})
	}
	if len(candidates) == 0 {
		return TariffQuote{}, false
	}

	// Pick the best matching candidate: exact hsDigits match first, else longest prefix match, else first rate-bearing row.
	chosen := candidates[0]
	for _, c := range candidates {
		if len(hsDigits) >= 8 && strings.HasPrefix(hsDigits, c.digits) && len(c.digits) >= len(chosen.digits) {
			chosen = c
		} else if len(hsDigits) >= 8 && strings.HasPrefix(c.digits, hsDigits) {
			chosen = c
			break
		}
	}

	var footnotes []string
	if len(candidates) > 1 {
		distinctRates := make(map[string]bool)
		for _, c := range candidates {
			distinctRates[strings.ToLower(c.general)] = true
		}
		if len(distinctRates) > 1 {
			footnotes = appendUniqueStr(footnotes, fmt.Sprintf("Multiple US HTS sub-lines (%d rate lines) exist under HS %s — confirm exact 8/10-digit code with a licensed customs broker.", len(candidates), hs6), 8)
		}
	}

	origin := strings.ToUpper(strings.TrimSpace(originISO2))
	rawMFN := chosen.general
	isCol2 := usColumn2NonNTR[origin]
	if isCol2 && chosen.other != "" {
		rawMFN = chosen.other
		footnotes = appendUniqueStr(footnotes, fmt.Sprintf("US Column 2 (non-NTR) duty rate applies to origin %s.", origin), 8)
	}
	if rawMFN == "" {
		return TariffQuote{}, false
	}

	mfnRate, mfnKind := classifyAndParseDuty(rawMFN)
	q := TariffQuote{
		NationalCode:  chosen.htsno,
		MFNRate:       mfnRate,
		RawMFNText:    rawMFN,
		DutyKind:      mfnKind,
		Source:        TariffSourceUSLive,
		FTARateSource: TariffSourceUnavail,
		SourceLabel:   "Official Live · USITC HTS",
		DataYear:      time.Now().Year(),
	}

	// Match special preferential rate STRICTLY against confirmed partner codes
	if !isCol2 && origin != "" && chosen.special != "" {
		matchedRate, matchedProg, unilateralHint := matchUSSpecialRate(chosen.special, origin)
		if matchedRate != "" {
			fRate, fKind := classifyAndParseDuty(matchedRate)
			q.FTARate = fRate
			q.RawFTAText = matchedRate
			q.FTADutyKind = fKind
			q.ProgramMatched = matchedProg
			q.FTARateSource = TariffSourceUSLive
		} else if unilateralHint != "" {
			footnotes = appendUniqueStr(footnotes, unilateralHint, 8)
		}
	}

	if chosen.additionalDuties != "" {
		footnotes = appendUniqueStr(footnotes, "US Additional Duties: "+chosen.additionalDuties, 8)
	}
	for _, fn := range chosen.footnotes {
		footnotes = appendUniqueStr(footnotes, fn, 8)
	}
	if len(candidates) > 1 {
		limit := len(candidates)
		if limit > 20 {
			limit = 20
		}
		q.HSCandidates = make([]TariffCandidate, 0, limit)
		for i := 0; i < limit; i++ {
			c := candidates[i]
			cRaw := c.general
			if isCol2 && c.other != "" {
				cRaw = c.other
			}
			cRate, cKind := classifyAndParseDuty(cRaw)
			q.HSCandidates = append(q.HSCandidates, TariffCandidate{
				Code:        c.digits,
				DisplayCode: c.htsno,
				Description: c.description,
				Language:    "en",
				RawMFNText:  cRaw,
				DutyKind:    cKind,
				MFNRate:     cRate,
				Source:      TariffSourceUSLive,
			})
		}
	}
	q.Footnotes = footnotes
	return q, true
}

func matchUSSpecialRate(special, originISO2 string) (rate, program, unilateralHint string) {
	matches := reUSSpecialClause.FindAllStringSubmatch(special, -1)
	if len(matches) == 0 {
		return "", "", ""
	}
	var hasProgramNotes []string
	for _, m := range matches {
		clauseRate := strings.TrimSpace(strings.TrimLeft(m[1], ";, "))
		codesRaw := m[2]
		tokens := strings.Split(codesRaw, ",")
		for _, tok := range tokens {
			code := strings.ToUpper(strings.TrimSpace(tok))
			if code == "" {
				continue
			}
			// Direct partner code match (e.g. "AU", "KR", "SG")
			if code == originISO2 {
				if prog, ok := usExplicitBilateralCodes[code]; ok {
					return clauseRate, prog, ""
				}
			}
			// CAFTA-DR collective code "P" / "P+"
			if code == "P" || code == "P+" {
				if prog, ok := usCAFTACountries[originISO2]; ok {
					return clauseRate, prog, ""
				}
			}
			// USMCA collective code "S" / "S+"
			if (code == "S" || code == "S+") && (originISO2 == "CA" || originISO2 == "MX") {
				return clauseRate, "USMCA", ""
			}
			// Track unilateral programs without blindly claiming eligibility
			if code == "A" || code == "A+" || code == "A*" || code == "D" || code == "E" {
				hasProgramNotes = appendUniqueStr(hasProgramNotes, code, 5)
			}
		}
	}
	if len(hasProgramNotes) > 0 {
		return "", "", fmt.Sprintf("US special programs listed (%s) — verify current program eligibility (e.g. GSP/AGOA/CBI) with your customs broker before quoting preferential duty.", strings.Join(hasProgramNotes, ", "))
	}
	return "", "", ""
}

func parseUSAdditionalDuties(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	var arr []string
	if json.Unmarshal(raw, &arr) == nil && len(arr) > 0 {
		return strings.Join(arr, "; ")
	}
	return ""
}

func parseUSFootnotes(rawList []json.RawMessage) []string {
	var out []string
	for _, raw := range rawList {
		trimmed := strings.TrimSpace(string(raw))
		if trimmed == "" || trimmed == "null" {
			continue
		}
		var s string
		if json.Unmarshal(raw, &s) == nil {
			out = appendUniqueStr(out, formatUSFootnoteText(s), 4)
			continue
		}
		var obj struct {
			Value string `json:"value"`
			Text  string `json:"text"`
		}
		if json.Unmarshal(raw, &obj) == nil {
			txt := strings.TrimSpace(obj.Value)
			if txt == "" {
				txt = strings.TrimSpace(obj.Text)
			}
			if txt != "" {
				out = appendUniqueStr(out, formatUSFootnoteText(txt), 4)
			}
		}
	}
	return out
}

func formatUSFootnoteText(s string) string {
	clean := strings.TrimSpace(s)
	if clean == "" {
		return ""
	}
	lower := strings.ToLower(clean)
	if strings.Contains(lower, "9903") || strings.Contains(lower, "301") || strings.Contains(lower, "232") {
		return "US Trade Remedy / Chapter 99 Notice: " + clean
	}
	return "US HTS Footnote: " + clean
}
