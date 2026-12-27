package service

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const defaultUKTariffBaseURL = "https://www.trade-tariff.service.gov.uk/api/v2"

type ukTradeTariffProvider struct {
	baseURL    string
	httpClient *http.Client
}

func newUKTradeTariffProvider(baseURL string, client *http.Client) *ukTradeTariffProvider {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultUKTariffBaseURL
	}
	if client == nil {
		client = &http.Client{Timeout: 6 * time.Second}
	}
	return &ukTradeTariffProvider{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: client,
	}
}

type ukJSONAPIDoc struct {
	Data     ukResource   `json:"data"`
	Included []ukResource `json:"included"`
}

type ukResource struct {
	ID            string          `json:"id"`
	Type          string          `json:"type"`
	Attributes    json.RawMessage `json:"attributes"`
	Relationships struct {
		DutyExpression struct {
			Data *ukRelRef `json:"data"`
		} `json:"duty_expression"`
		MeasureType struct {
			Data *ukRelRef `json:"data"`
		} `json:"measure_type"`
		GeographicalArea struct {
			Data *ukRelRef `json:"data"`
		} `json:"geographical_area"`
		ExcludedCountries struct {
			Data []ukRelRef `json:"data"`
		} `json:"excluded_countries"`
		ChildrenGeoAreas struct {
			Data []ukRelRef `json:"data"`
		} `json:"children_geographical_areas"`
	} `json:"relationships"`
}

type ukRelRef struct {
	ID   string `json:"id"`
	Type string `json:"type"`
}

type ukCommodityAttrs struct {
	GoodsNomenclatureItemID string `json:"goods_nomenclature_item_id"`
	Description             string `json:"description"`
	FormattedDescription    string `json:"formatted_description"`
	Declarable              bool   `json:"declarable"`
	ValidityEndDate         string `json:"validity_end_date"`
}

type ukMeasureAttrs struct {
	Import           bool   `json:"import"`
	EffectiveEndDate string `json:"effective_end_date"`
	Excise           bool   `json:"excise"`
	VAT              bool   `json:"vat"`
}

type ukDutyExprAttrs struct {
	Base        string `json:"base"`
	VerboseDuty string `json:"verbose_duty"`
}

type ukMeasureTypeAttrs struct {
	Description         string   `json:"description"`
	MeasureTypeSeriesID string   `json:"measure_type_series_id"`
	SemanticRoles       []string `json:"semantic_roles"`
}

type ukGeoAttrs struct {
	ID                 string `json:"id"`
	GeographicalAreaID string `json:"geographical_area_id"`
	Description        string `json:"description"`
}

type ukGeoEntry struct {
	code        string
	description string
	children    map[string]bool
}

func (p *ukTradeTariffProvider) fetchDoc(path string) (*ukJSONAPIDoc, error) {
	url := p.baseURL + path
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("uk tariff HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var doc ukJSONAPIDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	return &doc, nil
}

func (p *ukTradeTariffProvider) Lookup(originISO2, hsDigits string) (TariffQuote, bool) {
	if len(hsDigits) < 4 {
		return TariffQuote{}, false
	}

	var commodityDoc *ukJSONAPIDoc
	var footnotes []string
	var candidates []TariffCandidate
	var matchedCode string

	// Exact 10-digit code lookup when provided
	if len(hsDigits) == 10 {
		if doc, err := p.fetchDoc("/commodities/" + hsDigits); err == nil {
			commodityDoc = doc
			matchedCode = hsDigits
		}
	}

	// Otherwise resolve declarable leaf codes from heading endpoint
	if commodityDoc == nil {
		headingCode := hsDigits[:4]
		headingDoc, err := p.fetchDoc("/headings/" + headingCode)
		if err != nil {
			return TariffQuote{}, false
		}
		targetPrefix := hsDigits
		if len(targetPrefix) > 10 {
			targetPrefix = targetPrefix[:10]
		}
		leafItems := findUKDeclarableLeafItems(headingDoc, targetPrefix)
		if len(leafItems) == 0 && len(targetPrefix) > 6 {
			leafItems = findUKDeclarableLeafItems(headingDoc, targetPrefix[:6])
		}
		if len(leafItems) == 0 {
			return TariffQuote{}, false
		}
		matchedCode = leafItems[0].Code
		if len(leafItems) > 1 {
			prefix := targetPrefix
			if len(prefix) > 6 {
				prefix = prefix[:6]
			}
			footnotes = appendUniqueStr(footnotes, fmt.Sprintf("Multiple UK 10-digit commodity codes (%d lines) exist under HS %s — select your exact product code below to lock the duty.", len(leafItems), prefix), 8)
			candidates = leafItems
			if len(candidates) > 20 {
				candidates = candidates[:20]
			}
		}
		doc, err := p.fetchDoc("/commodities/" + matchedCode)
		if err != nil {
			return TariffQuote{}, false
		}
		commodityDoc = doc
	}

	q, ok := parseUKCommodityDoc(commodityDoc, originISO2, matchedCode, footnotes)
	if ok && len(candidates) > 0 {
		q.HSCandidates = candidates
	}
	return q, ok
}

func findUKDeclarableLeafItems(doc *ukJSONAPIDoc, prefix string) []TariffCandidate {
	var leaves []TariffCandidate
	seen := make(map[string]bool)
	for _, res := range doc.Included {
		if res.Type != "commodity" {
			continue
		}
		var attrs ukCommodityAttrs
		if err := json.Unmarshal(res.Attributes, &attrs); err != nil {
			continue
		}
		if !attrs.Declarable || attrs.ValidityEndDate != "" {
			continue
		}
		code := strings.TrimSpace(attrs.GoodsNomenclatureItemID)
		if code == "" || !strings.HasPrefix(code, prefix) || seen[code] {
			continue
		}
		seen[code] = true
		desc := strings.TrimSpace(attrs.Description)
		if desc == "" {
			desc = strings.TrimSpace(attrs.FormattedDescription)
		}
		leaves = append(leaves, TariffCandidate{
			Code:        code,
			DisplayCode: formatUKCode(code),
			Description: desc,
			Language:    "en",
			Source:      TariffSourceUKLive,
		})
	}
	return leaves
}

func parseUKCommodityDoc(doc *ukJSONAPIDoc, originISO2, fallbackCode string, footnotes []string) (TariffQuote, bool) {
	if doc == nil {
		return TariffQuote{}, false
	}

	var rootAttrs ukCommodityAttrs
	_ = json.Unmarshal(doc.Data.Attributes, &rootAttrs)
	natCode := strings.TrimSpace(rootAttrs.GoodsNomenclatureItemID)
	if natCode == "" {
		natCode = fallbackCode
	}

	dutyExprByID := make(map[string]ukDutyExprAttrs)
	measureTypeByID := make(map[string]ukMeasureTypeAttrs)
	geoByID := make(map[string]ukGeoEntry)

	for _, res := range doc.Included {
		switch res.Type {
		case "duty_expression":
			var a ukDutyExprAttrs
			if json.Unmarshal(res.Attributes, &a) == nil {
				dutyExprByID[res.ID] = a
			}
		case "measure_type":
			var a ukMeasureTypeAttrs
			if json.Unmarshal(res.Attributes, &a) == nil {
				measureTypeByID[res.ID] = a
			}
		case "geographical_area":
			var a ukGeoAttrs
			if json.Unmarshal(res.Attributes, &a) == nil {
				entry := ukGeoEntry{
					code:        strings.ToUpper(strings.TrimSpace(a.GeographicalAreaID)),
					description: strings.TrimSpace(a.Description),
					children:    make(map[string]bool),
				}
				if entry.code == "" {
					entry.code = strings.ToUpper(strings.TrimSpace(a.ID))
				}
				for _, ch := range res.Relationships.ChildrenGeoAreas.Data {
					entry.children[strings.ToUpper(strings.TrimSpace(ch.ID))] = true
				}
				geoByID[res.ID] = entry
			}
		}
	}

	origin := strings.ToUpper(strings.TrimSpace(originISO2))
	var mfnRaw string
	var prefRaw, prefProgram string
	var quotaRaw, quotaProgram string
	var controls []string

	for _, res := range doc.Included {
		if res.Type != "measure" {
			continue
		}
		var m ukMeasureAttrs
		if err := json.Unmarshal(res.Attributes, &m); err != nil {
			continue
		}
		if !m.Import || m.VAT || m.Excise || m.EffectiveEndDate != "" {
			continue
		}
		if res.Relationships.MeasureType.Data == nil {
			continue
		}
		mtID := res.Relationships.MeasureType.Data.ID
		mt := measureTypeByID[mtID]

		// Capture active import controls / prohibitions / conditions
		isControl := mt.MeasureTypeSeriesID == "B"
		if !isControl {
			for _, role := range mt.SemanticRoles {
				if role == "prohibitive" {
					isControl = true
					break
				}
			}
		}
		if isControl && mt.Description != "" {
			controls = appendUniqueStr(controls, "UK Control: "+mt.Description, 4)
		}

		// Read duty expression when attached
		var dutyText string
		if res.Relationships.DutyExpression.Data != nil {
			de := dutyExprByID[res.Relationships.DutyExpression.Data.ID]
			dutyText = strings.TrimSpace(de.VerboseDuty)
			if dutyText == "" {
				dutyText = strings.TrimSpace(de.Base)
			}
		}

		if mtID == "103" && dutyText != "" && mfnRaw == "" {
			mfnRaw = dutyText
			continue
		}

		if (mtID == "142" || mtID == "143") && dutyText != "" && origin != "" && res.Relationships.GeographicalArea.Data != nil {
			geoID := res.Relationships.GeographicalArea.Data.ID
			excluded := make(map[string]bool)
			for _, ex := range res.Relationships.ExcludedCountries.Data {
				excluded[strings.ToUpper(strings.TrimSpace(ex.ID))] = true
			}
			if ukGeoMatchesOrigin(geoID, origin, geoByID, excluded) {
				geoDesc := geoByID[geoID].description
				if geoDesc == "" {
					geoDesc = "UK Preferential Arrangement"
				}
				if mtID == "142" && prefRaw == "" {
					prefRaw = dutyText
					prefProgram = geoDesc
				} else if mtID == "143" && quotaRaw == "" {
					quotaRaw = dutyText
					quotaProgram = geoDesc + " (Tariff Quota)"
				}
			}
		}
	}

	if mfnRaw == "" {
		return TariffQuote{}, false
	}

	mfnRate, mfnKind := classifyAndParseDuty(mfnRaw)
	q := TariffQuote{
		NationalCode:  formatUKCode(natCode),
		MFNRate:       mfnRate,
		RawMFNText:    mfnRaw,
		DutyKind:      mfnKind,
		Source:        TariffSourceUKLive,
		FTARateSource: TariffSourceUnavail,
		SourceLabel:   "Official Live · UK HMRC",
		DataYear:      time.Now().Year(),
		Footnotes:     footnotes,
	}

	if prefRaw != "" {
		fRate, fKind := classifyAndParseDuty(prefRaw)
		q.FTARate = fRate
		q.RawFTAText = prefRaw
		q.FTADutyKind = fKind
		q.ProgramMatched = prefProgram
		q.FTARateSource = TariffSourceUKLive
	} else if quotaRaw != "" {
		fRate, fKind := classifyAndParseDuty(quotaRaw)
		q.FTARate = fRate
		q.RawFTAText = quotaRaw
		q.FTADutyKind = fKind
		q.ProgramMatched = quotaProgram
		q.FTARateSource = TariffSourceUKLive
		q.Footnotes = appendUniqueStr(q.Footnotes, "Preferential UK rate is subject to a Tariff Quota — verify remaining quota balance before shipping.", 8)
	}

	for _, c := range controls {
		q.Footnotes = appendUniqueStr(q.Footnotes, c, 8)
	}
	return q, true
}

func ukGeoMatchesOrigin(geoID, originISO2 string, geoByID map[string]ukGeoEntry, excluded map[string]bool) bool {
	if excluded[originISO2] {
		return false
	}
	if strings.EqualFold(geoID, originISO2) {
		return true
	}
	g, ok := geoByID[geoID]
	if !ok {
		return false
	}
	if g.code == originISO2 {
		return true
	}
	return g.children[originISO2]
}

func formatUKCode(digits string) string {
	d := reNonDigits.ReplaceAllString(digits, "")
	if len(d) == 10 {
		return fmt.Sprintf("%s.%s.%s.%s", d[0:4], d[4:6], d[6:8], d[8:10])
	}
	return digits
}
