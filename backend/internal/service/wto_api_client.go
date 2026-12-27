package service

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	defaultWTOQRBaseURL         = "https://api.wto.org/qrs/qrs"
	defaultWTOMembersBaseURL    = "https://api.wto.org/qrs/members"
	defaultWTOTimeseriesBaseURL = "https://api.wto.org/timeseries/v1/data"
)

// wtoISO2ToMemberCode maps common ISO-2 codes to WTO ISO-3166 numeric member codes (C<NNN>).
// Note: WTO QR uses ISO-3166 numeric (e.g. IN=C356, US=C840), NOT WITS trade codes (699, 842).
var wtoISO2ToMemberCode = map[string]string{
	"AE": "C784", "AU": "C036", "BD": "C050", "BH": "C048", "BR": "C076",
	"CA": "C124", "CH": "C756", "CL": "C152", "CN": "C156", "CO": "C170",
	"EG": "C818", "GB": "C826", "GH": "C288", "HK": "C344", "ID": "C360",
	"IL": "C376", "IN": "C356", "JP": "C392", "KE": "C404", "KR": "C410",
	"KW": "C414", "LK": "C144", "MA": "C504", "MX": "C484", "MY": "C458",
	"NG": "C566", "NO": "C578", "NZ": "C554", "OM": "C512", "PA": "C591",
	"PE": "C604", "PH": "C608", "PK": "C586", "QA": "C634", "SA": "C682",
	"SG": "C702", "TH": "C764", "TR": "C792", "TW": "C158", "TZ": "C834",
	"US": "C840", "VN": "C704", "ZA": "C710",
	// EU member states map to individual ISO-3166 codes for Timeseries; WTO QR uses collective C899 via resolveWTOQRMemberCode
	"AT": "C040", "BE": "C056", "BG": "C100", "CY": "C196", "CZ": "C203",
	"DE": "C276", "DK": "C208", "EE": "C233", "ES": "C724", "FI": "C246",
	"FR": "C250", "GR": "C300", "HR": "C191", "HU": "C348", "IE": "C372",
	"IT": "C380", "LT": "C440", "LU": "C442", "LV": "C428", "MT": "C470",
	"NL": "C528", "PL": "C616", "PT": "C620", "RO": "C642", "SE": "C752",
	"SI": "C705", "SK": "C703",
}

const wtoQREUCollectiveCode = "C899"

func resolveWTOMemberCode(countryInput string) string {
	iso2 := resolveTariffISO2(countryInput)
	if code, ok := wtoISO2ToMemberCode[iso2]; ok {
		return code
	}
	if m49, err := ToWITSCode(countryInput); err == nil && m49 != "" && m49 != "000" {
		if m49 == "699" {
			return "C356"
		}
		if m49 == "842" {
			return "C840"
		}
		return "C" + m49
	}
	return ""
}

// resolveWTOQRMemberCode resolves WTO Quantitative Restrictions member codes.
// EU27 members notify collectively under C899 (verified live via api.wto.org/qrs/members).
func resolveWTOQRMemberCode(countryInput string) string {
	iso2 := resolveTariffISO2(countryInput)
	if isEU27ISO2(iso2) {
		return wtoQREUCollectiveCode
	}
	return resolveWTOMemberCode(countryInput)
}

func resolveWTONumericReporterCode(countryInput string) string {
	code := resolveWTOMemberCode(countryInput)
	return strings.TrimPrefix(code, "C")
}

type wtoQRCacheEntry struct {
	alerts    []NTMAlert
	expiresAt time.Time
}

type inflightWTOQRCall struct {
	wg     sync.WaitGroup
	alerts []NTMAlert
}

// WTOAPIClient wraps official WTO API Portal endpoints (Quantitative Restrictions & Timeseries)
// authenticated with WTO_API_KEY. It maintains a 15-minute circuit-breaker cooldown per product
// after a 401 (subscription missing) or 5xx (upstream outage), plus 24h in-memory QR caching and
// single-flight coalescing so repeated trade lookups stay fast.
type WTOAPIClient struct {
	qrBaseURL  string
	tsBaseURL  string
	apiKey     string
	httpClient *http.Client

	mu              sync.Mutex
	qrBackoffUntil  time.Time
	qrMemberBackoff map[string]time.Time
	qrWarned        bool
	tsBackoffUntil  time.Time
	tsWarned        bool

	qrCacheMu  sync.RWMutex
	qrCache    map[string]wtoQRCacheEntry
	qrFlightMu sync.Mutex
	qrInflight map[string]*inflightWTOQRCall
}

func NewWTOAPIClient(qrBaseURL, tsBaseURL, apiKey string, client *http.Client) *WTOAPIClient {
	if strings.TrimSpace(qrBaseURL) == "" {
		qrBaseURL = defaultWTOQRBaseURL
	}
	if strings.TrimSpace(tsBaseURL) == "" {
		tsBaseURL = defaultWTOTimeseriesBaseURL
	}
	if strings.TrimSpace(apiKey) == "" {
		apiKey = strings.TrimSpace(os.Getenv("WTO_API_KEY"))
	}
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	return &WTOAPIClient{
		qrBaseURL:  strings.TrimRight(qrBaseURL, "/"),
		tsBaseURL:  strings.TrimRight(tsBaseURL, "/"),
		apiKey:     apiKey,
		httpClient: client,
		qrCache:    make(map[string]wtoQRCacheEntry, 64),
		qrInflight: make(map[string]*inflightWTOQRCall),
	}
}

func (c *WTOAPIClient) Configured() bool {
	return c != nil && strings.TrimSpace(c.apiKey) != ""
}

// FetchQRAlerts returns active destination-country import Quantitative Restrictions
// (bans, quotas, non-automatic licensing) formatted as NTMAlert entries.
func (c *WTOAPIClient) FetchQRAlerts(destInput, hsCode string) []NTMAlert {
	return c.fetchQRAlertsForFlow(destInput, hsCode, "import")
}

// FetchQRAlertsForLane fetches BOTH destination import restrictions AND origin export
// restrictions (e.g., DGFT rice export controls on India) in parallel.
func (c *WTOAPIClient) FetchQRAlertsForLane(originInput, destInput, hsCode string) []NTMAlert {
	if !c.Configured() {
		return nil
	}
	originMember := resolveWTOQRMemberCode(originInput)
	destMember := resolveWTOQRMemberCode(destInput)

	var wg sync.WaitGroup
	var importAlerts, exportAlerts []NTMAlert
	if destMember != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			importAlerts = c.fetchQRAlertsForFlow(destInput, hsCode, "import")
		}()
	}
	if originMember != "" && originMember != destMember {
		wg.Add(1)
		go func() {
			defer wg.Done()
			exportAlerts = c.fetchQRAlertsForFlow(originInput, hsCode, "export")
		}()
	}
	wg.Wait()

	out := make([]NTMAlert, 0, len(importAlerts)+len(exportAlerts))
	out = append(out, importAlerts...)
	out = append(out, exportAlerts...)
	return out
}

func (c *WTOAPIClient) fetchQRAlertsForFlow(countryInput, hsCode, flowFilter string) []NTMAlert {
	if !c.Configured() {
		return nil
	}
	c.mu.Lock()
	if time.Now().Before(c.qrBackoffUntil) {
		c.mu.Unlock()
		return nil
	}
	c.mu.Unlock()

	memberCode := resolveWTOQRMemberCode(countryInput)
	if memberCode == "" {
		return nil
	}
	c.mu.Lock()
	if until, ok := c.qrMemberBackoff[memberCode]; ok && time.Now().Before(until) {
		c.mu.Unlock()
		return nil
	}
	c.mu.Unlock()
	hs6 := nonDigitFTARegex.ReplaceAllString(strings.TrimSpace(hsCode), "")
	if len(hs6) > 6 {
		hs6 = hs6[:6]
	}
	if hs6 == "" {
		return nil
	}
	flow := strings.ToLower(strings.TrimSpace(flowFilter))
	if flow != "export" {
		flow = "import"
	}

	cacheKey := memberCode + ":" + hs6 + ":" + flow
	c.qrCacheMu.RLock()
	if entry, ok := c.qrCache[cacheKey]; ok && time.Now().Before(entry.expiresAt) {
		cp := append([]NTMAlert(nil), entry.alerts...)
		c.qrCacheMu.RUnlock()
		return cp
	}
	c.qrCacheMu.RUnlock()

	c.qrFlightMu.Lock()
	if c.qrInflight == nil {
		c.qrInflight = make(map[string]*inflightWTOQRCall)
	}
	if call, running := c.qrInflight[cacheKey]; running {
		c.qrFlightMu.Unlock()
		call.wg.Wait()
		return append([]NTMAlert(nil), call.alerts...)
	}
	call := &inflightWTOQRCall{}
	call.wg.Add(1)
	c.qrInflight[cacheKey] = call
	c.qrFlightMu.Unlock()

	defer func() {
		call.wg.Done()
		c.qrFlightMu.Lock()
		delete(c.qrInflight, cacheKey)
		c.qrFlightMu.Unlock()
	}()

	alerts, ok := c.queryQRByProduct(memberCode, hs6, flow, "hs6")
	if ok && len(alerts) == 0 && len(hs6) > 4 {
		// Fall back to HS4 heading (clearly tagged MatchLevel="hs4") so heading-level
		// notifications like India's 1006 rice restriction are not missed silently.
		if headingAlerts, hOK := c.queryQRByProduct(memberCode, hs6[:4], flow, "hs4"); hOK {
			alerts = headingAlerts
		} else {
			ok = false
		}
	}
	if ok {
		c.qrCacheMu.Lock()
		if c.qrCache == nil {
			c.qrCache = make(map[string]wtoQRCacheEntry, 64)
		}
		c.qrCache[cacheKey] = wtoQRCacheEntry{
			alerts:    append([]NTMAlert(nil), alerts...),
			expiresAt: time.Now().Add(24 * time.Hour),
		}
		c.qrCacheMu.Unlock()
	}
	call.alerts = alerts
	return append([]NTMAlert(nil), alerts...)
}

func (c *WTOAPIClient) queryQRByProduct(memberCode, productCode, flowFilter, matchLevel string) ([]NTMAlert, bool) {
	endpoint := fmt.Sprintf("%s?reporter_member_code=%s&in_force_only=true&product_codes=%s", c.qrBaseURL, memberCode, productCode)
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, false
	}
	req.Header.Set("Ocp-Apim-Subscription-Key", c.apiKey)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		// Isolate timeouts/network errors per member so one slow country (e.g. C784)
		// never disables fast healthy members like India (C356) or EU (C899).
		c.tripQRMemberBackoff(memberCode, 2*time.Minute, fmt.Sprintf("request error: %v", err))
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		c.tripQRBackoff(15*time.Minute, fmt.Sprintf("HTTP %d — subscribe WTO_API_KEY to the Quantitative Restrictions (QR) API on apiportal.wto.org", resp.StatusCode))
		return nil, false
	}
	if resp.StatusCode >= 500 {
		c.tripQRBackoff(15*time.Minute, fmt.Sprintf("HTTP %d upstream error", resp.StatusCode))
		return nil, false
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, false
	}
	return parseWTOQRAlertsWithOptions(body, productCode, flowFilter, matchLevel), true
}

func (c *WTOAPIClient) tripQRBackoff(d time.Duration, reason string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.qrBackoffUntil = time.Now().Add(d)
	if !c.qrWarned {
		c.qrWarned = true
		log.Printf("[WTO-QR] soft-disabled for %v: %s", d, reason)
	}
}

func (c *WTOAPIClient) tripQRMemberBackoff(memberCode string, d time.Duration, reason string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.qrMemberBackoff == nil {
		c.qrMemberBackoff = make(map[string]time.Time)
	}
	c.qrMemberBackoff[memberCode] = time.Now().Add(d)
	log.Printf("[WTO-QR] member %s paused for %v: %s", memberCode, d, reason)
}

func parseWTOQRAlerts(body []byte, hs6 string) []NTMAlert {
	return parseWTOQRAlertsWithOptions(body, hs6, "import", "hs6")
}

func safeHTTPSURL(raw string) string {
	u := strings.TrimSpace(raw)
	if strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://") {
		return u
	}
	return ""
}

// localizedText handles WTO QR's inconsistent measures[].description field, which arrives
// as either a JSON object ({"en":"..."}) or a JSON-encoded string ("{\"en\":\"...\"}")
// (verified live on India's G/MA/QR/N/IND/4 notification, id 11171).
type localizedText struct {
	EN string `json:"en"`
}

func (lt *localizedText) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	if strings.HasPrefix(trimmed, "\"") {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return nil
		}
		var inner localizedText
		if err := json.Unmarshal([]byte(s), &inner); err == nil && inner.EN != "" {
			lt.EN = inner.EN
			return nil
		}
		lt.EN = s
		return nil
	}
	var obj struct {
		EN string `json:"en"`
	}
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil
	}
	lt.EN = obj.EN
	return nil
}

func parseWTOQRAlertsWithOptions(body []byte, hsFilter, flowFilter, matchLevel string) []NTMAlert {
	var payload struct {
		Data []struct {
			ID                       int      `json:"id"`
			InForceFrom              string   `json:"in_force_from"`
			TerminationDt            *string  `json:"termination_dt"`
			GeneralDescription       string   `json:"general_description"`
			Description              string   `json:"description"`
			NationalLegalBases       string   `json:"national_legal_bases"`
			AdministrativeMechanisms string   `json:"administrative_mechanisms"`
			Restrictions             []string `json:"restrictions"`
			Measures                 []struct {
				Code        string        `json:"code"`
				Flow        string        `json:"flow"`
				Symbol      string        `json:"symbol"`
				MASTCodes   []string      `json:"mast_codes"`
				Description localizedText `json:"description"`
			} `json:"measures"`
			Products []struct {
				ProductCode string `json:"product_code"`
			} `json:"products"`
			NotifiedIn []struct {
				NotificationDt string `json:"notification_dt"`
				DocumentSymbol string `json:"document_symbol"`
				DocumentURL    string `json:"document_url"`
			} `json:"notified_in"`
			HSCodes []string `json:"hsCodes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || len(payload.Data) == 0 {
		return nil
	}
	wantFlow := strings.ToLower(strings.TrimSpace(flowFilter))
	if wantFlow != "export" {
		wantFlow = "import"
	}
	nowStr := time.Now().UTC().Format("2006-01-02")
	out := make([]NTMAlert, 0, 3)
	for _, row := range payload.Data {
		// Skip already-terminated measures
		if row.TerminationDt != nil && strings.TrimSpace(*row.TerminationDt) != "" && *row.TerminationDt < nowStr {
			continue
		}
		hasMatchingFlow := len(row.Measures) == 0
		measureDesc := ""
		code := "WTO-QR"
		for _, m := range row.Measures {
			flow := strings.ToLower(strings.TrimSpace(m.Flow))
			flowMatches := flow == "" || flow == wantFlow || flow == "both"
			if !flowMatches {
				continue
			}
			hasMatchingFlow = true
			if measureDesc == "" && strings.TrimSpace(m.Description.EN) != "" {
				measureDesc = strings.TrimSpace(m.Description.EN)
			}
			if code == "WTO-QR" {
				if len(m.MASTCodes) > 0 && strings.TrimSpace(m.MASTCodes[0]) != "" {
					code = "WTO-QR " + strings.TrimSpace(m.MASTCodes[0])
				} else if strings.TrimSpace(m.Symbol) != "" {
					code = "WTO-QR " + strings.TrimSpace(m.Symbol)
				} else if strings.TrimSpace(m.Code) != "" {
					code = "WTO-QR " + strings.TrimSpace(m.Code)
				}
			}
		}
		if !hasMatchingFlow {
			continue
		}
		// Double-check HS match if product list is returned
		if hsFilter != "" && len(row.Products) > 0 {
			prefix := hsFilter
			if len(prefix) > 4 {
				prefix = prefix[:4]
			}
			matched := false
			for _, p := range row.Products {
				clean := nonDigitFTARegex.ReplaceAllString(p.ProductCode, "")
				if clean != "" && (strings.HasPrefix(clean, prefix) || strings.HasPrefix(hsFilter, clean)) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}

		// Prefer specific measure wording + legal basis over generic "Export Restriction"
		genDesc := strings.TrimSpace(row.GeneralDescription)
		if genDesc == "" {
			genDesc = strings.TrimSpace(row.Description)
		}
		isGeneric := strings.EqualFold(genDesc, "export restriction") || strings.EqualFold(genDesc, "import restriction")
		var parts []string
		if measureDesc != "" && (isGeneric || genDesc == "") {
			parts = append(parts, measureDesc)
		} else if genDesc != "" {
			parts = append(parts, genDesc)
			if measureDesc != "" && !strings.Contains(strings.ToLower(genDesc), strings.ToLower(measureDesc)) {
				parts = append(parts, measureDesc)
			}
		}
		if legal := strings.TrimSpace(row.NationalLegalBases); legal != "" {
			parts = append(parts, legal)
		}
		if admin := strings.TrimSpace(strings.ReplaceAll(row.AdministrativeMechanisms, "\n", " ")); admin != "" {
			if len(admin) > 140 {
				admin = admin[:140] + "…"
			}
			parts = append(parts, admin)
		}
		desc := strings.Join(parts, " — ")
		if desc == "" {
			continue
		}

		symbol := ""
		officialURL := ""
		publishedAt := strings.TrimSpace(row.InForceFrom)
		if len(row.NotifiedIn) > 0 {
			// Pick the newest notification_dt (WTO returns notified_in oldest-first).
			best := row.NotifiedIn[0]
			for _, n := range row.NotifiedIn[1:] {
				if strings.TrimSpace(n.NotificationDt) >= strings.TrimSpace(best.NotificationDt) {
					best = n
				}
			}
			symbol = strings.TrimSpace(best.DocumentSymbol)
			officialURL = safeHTTPSURL(best.DocumentURL)
			if publishedAt == "" {
				publishedAt = strings.TrimSpace(best.NotificationDt)
			}
		}
		if symbol != "" && !strings.Contains(desc, symbol) {
			desc = fmt.Sprintf("%s (%s)", desc, symbol)
		}
		alertType := "WTO Import Restriction"
		if wantFlow == "export" {
			alertType = "WTO Export Restriction"
		}
		out = append(out, NTMAlert{
			Code:        code,
			Type:        alertType,
			Description: desc,
			Severity:    "high",
			Source:      "wto_qr",
			OfficialURL: officialURL,
			PublishedAt: publishedAt,
			Flow:        wantFlow,
			MatchLevel:  matchLevel,
			Symbol:      symbol,
		})
		if len(out) >= 3 {
			break
		}
	}
	return out
}

// LookupTimeseriesMFN queries the WTO Timeseries API for applied MFN simple average duty
// (indicator HS_A_0010) when WTO_API_KEY is active and the gateway is healthy.
func (c *WTOAPIClient) LookupTimeseriesMFN(destInput, hsCode string) (WITSTariffResult, bool) {
	if !c.Configured() {
		return WITSTariffResult{}, false
	}
	c.mu.Lock()
	if time.Now().Before(c.tsBackoffUntil) {
		c.mu.Unlock()
		return WITSTariffResult{}, false
	}
	c.mu.Unlock()

	// WTO Timeseries requires ISO-3166 numeric codes (India=356, US=840), NOT WITS trade codes (699, 842).
	reporterNumeric := resolveWTONumericReporterCode(destInput)
	if reporterNumeric == "" {
		return WITSTariffResult{}, false
	}
	hs6 := nonDigitFTARegex.ReplaceAllString(strings.TrimSpace(hsCode), "")
	if len(hs6) > 6 {
		hs6 = hs6[:6]
	}
	if len(hs6) < 4 {
		return WITSTariffResult{}, false
	}

	curYear := time.Now().Year()
	endpoint := fmt.Sprintf("%s?i=HS_A_0010&r=%s&pc=%s&ps=%d-%d&fmt=json&mode=codes&max=10",
		c.tsBaseURL, reporterNumeric, hs6, curYear-5, curYear)
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return WITSTariffResult{}, false
	}
	req.Header.Set("Ocp-Apim-Subscription-Key", c.apiKey)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		c.tripTSBackoff(2*time.Minute, fmt.Sprintf("request error: %v", err))
		return WITSTariffResult{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		c.tripTSBackoff(15*time.Minute, fmt.Sprintf("HTTP %d — subscribe WTO_API_KEY to Timeseries API on apiportal.wto.org", resp.StatusCode))
		return WITSTariffResult{}, false
	}
	if resp.StatusCode >= 500 {
		c.tripTSBackoff(15*time.Minute, fmt.Sprintf("HTTP %d upstream error", resp.StatusCode))
		return WITSTariffResult{}, false
	}
	if resp.StatusCode != http.StatusOK {
		return WITSTariffResult{}, false
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return WITSTariffResult{}, false
	}
	var payload struct {
		Dataset []struct {
			Year  int      `json:"Year"`
			Value *float64 `json:"Value"`
		} `json:"Dataset"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || len(payload.Dataset) == 0 {
		return WITSTariffResult{}, false
	}
	var latestYr int
	var latestVal float64
	found := false
	for _, row := range payload.Dataset {
		if row.Value == nil {
			continue
		}
		if !found || row.Year >= latestYr {
			found = true
			latestYr = row.Year
			latestVal = *row.Value
		}
	}
	if !found {
		return WITSTariffResult{}, false
	}
	return WITSTariffResult{Rate: latestVal, Year: latestYr, Source: TariffSourceWTOLive}, true
}

func (c *WTOAPIClient) tripTSBackoff(d time.Duration, reason string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tsBackoffUntil = time.Now().Add(d)
	if !c.tsWarned {
		c.tsWarned = true
		log.Printf("[WTO-Timeseries] soft-disabled for %v: %s", d, reason)
	}
}
