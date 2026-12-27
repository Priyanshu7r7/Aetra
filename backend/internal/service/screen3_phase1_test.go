package service

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"exim-backend/internal/compliance"
)

func TestScreen3Phase1_WTOTimeseriesUsesISO3166NumericNotWITS(t *testing.T) {
	var gotReporter string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotReporter = r.URL.Query().Get("r")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"Dataset":[{"Year":2024,"Value":30.0}]}`))
	}))
	defer srv.Close()

	c := NewWTOAPIClient("", srv.URL, "test-key", srv.Client())

	res, ok := c.LookupTimeseriesMFN("IND", "100630")
	if !ok || res.Rate != 30.0 || res.Year != 2024 {
		t.Fatalf("expected India timeseries lookup ok, got %+v ok=%v", res, ok)
	}
	if gotReporter != "356" {
		t.Fatalf("expected ISO-3166 numeric 356 for India (NOT WITS 699), got %q", gotReporter)
	}

	if _, ok := c.LookupTimeseriesMFN("USA", "100630"); !ok {
		t.Fatal("expected US timeseries lookup ok")
	}
	if gotReporter != "840" {
		t.Fatalf("expected ISO-3166 numeric 840 for US (NOT WITS 842), got %q", gotReporter)
	}

	wf := &TariffWaterfall{
		wto: c,
		witsLookup: func(reporter, partner, hsCode string) (WITSTariffResult, error) {
			return WITSTariffResult{Source: TariffSourceUnavail}, nil
		},
	}
	q := wf.Resolve("IN", "US", "100630")
	if q.Source != TariffSourceWTOLive || !strings.Contains(q.SourceLabel, "WTO Applied MFN Avg") {
		t.Fatalf("expected honest WTO Applied MFN Avg label, got source=%q label=%q", q.Source, q.SourceLabel)
	}
	if len(q.Footnotes) == 0 || !strings.Contains(strings.ToLower(q.Footnotes[0]), "simple average") {
		t.Fatalf("expected simple-average footnote, got %+v", q.Footnotes)
	}
}

func TestScreen3Phase1_WTOQRMapsEUCollectiveC899ExportFlowHS4AndCaches(t *testing.T) {
	if got := resolveWTOQRMemberCode("DE"); got != "C899" {
		t.Fatalf("expected DE -> C899 for WTO QR, got %q", got)
	}
	if got := resolveWTOQRMemberCode("FRA"); got != "C899" {
		t.Fatalf("expected FRA -> C899 for WTO QR, got %q", got)
	}
	if got := resolveWTONumericReporterCode("IND"); got != "356" {
		t.Fatalf("expected IND -> 356, got %q", got)
	}

	var hits int32
	qrSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Header().Set("Content-Type", "application/json")
		member := r.URL.Query().Get("reporter_member_code")
		prod := r.URL.Query().Get("product_codes")
		if member == "C356" && prod == "1006" {
			_, _ = w.Write([]byte(`{
				"data": [{
					"id": 7092,
					"in_force_from": "2020-10-01",
					"termination_dt": null,
					"general_description": "Export Restriction",
					"national_legal_bases": "Foreign Trade Policy, 2015-20",
					"administrative_mechanisms": "DGFT Notification No. 23 dated 07.10.2015",
					"measures": [{"flow": "export", "symbol": "CP-X", "mast_codes": ["P31"], "description": {"en": "Prohibition except under defined conditions"}}],
					"products": [{"product_code": "100610"}],
					"notified_in": [{"notification_dt": "2021-09-29", "document_symbol": "G/MA/QR/N/IND/3", "document_url": "https://docs.wto.org/dol2fe/test"}]
				}]
			}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer qrSrv.Close()

	c := NewWTOAPIClient(qrSrv.URL, "", "test-key", qrSrv.Client())
	alerts := c.FetchQRAlertsForLane("IN", "AE", "100630")
	if len(alerts) != 1 {
		t.Fatalf("expected 1 export alert via HS4 fallback, got %d: %+v", len(alerts), alerts)
	}
	a := alerts[0]
	if a.Source != "wto_qr" || a.Flow != "export" || a.MatchLevel != "hs4" {
		t.Fatalf("unexpected QR provenance: %+v", a)
	}
	if a.OfficialURL != "https://docs.wto.org/dol2fe/test" || a.Symbol != "G/MA/QR/N/IND/3" {
		t.Fatalf("expected official URL & symbol, got %+v", a)
	}
	if !strings.Contains(a.Description, "Prohibition except under defined conditions") || !strings.Contains(a.Description, "DGFT Notification No. 23") {
		t.Fatalf("expected rich legal description instead of generic label, got %q", a.Description)
	}

	// Verify WTO QR's stringified measures[].description bug (live on IND/4 id 11171) never drops rows
	// and newest notification_dt is selected over oldest-first notified_in[0].
	weird := []byte(`{"data":[{
		"id": 11171,
		"in_force_from": "2023-07-20",
		"termination_dt": null,
		"general_description": "Prohibition/ restriction on Rice and Wheat",
		"measures": [{"flow":"export","symbol":"P-X","mast_codes":["P31"],"description":"{\"en\": \"Prohibition\"}"}],
		"products": [{"product_code":"100610"}],
		"notified_in": [
			{"notification_dt":"2021-09-29","document_symbol":"G/MA/QR/N/IND/3","document_url":"https://docs.wto.org/old"},
			{"notification_dt":"2026-07-21","document_symbol":"G/MA/QR/N/IND/4","document_url":"https://docs.wto.org/new"}
		]
	}]}`)
	parsed := parseWTOQRAlertsWithOptions(weird, "1006", "export", "hs4")
	if len(parsed) != 1 || parsed[0].Symbol != "G/MA/QR/N/IND/4" || parsed[0].OfficialURL != "https://docs.wto.org/new" {
		t.Fatalf("expected stringified description parsed & newest IND/4 picked, got %+v", parsed)
	}

	before := atomic.LoadInt32(&hits)
	cached := c.FetchQRAlertsForLane("IN", "AE", "100630")
	if len(cached) != 1 || atomic.LoadInt32(&hits) != before {
		t.Fatalf("expected 24h in-memory QR cache hit with 0 extra HTTP calls (before=%d after=%d)", before, atomic.LoadInt32(&hits))
	}

	// Verify multi-flow measure picks ONLY the MAST code & description belonging to wantFlow
	mixed := []byte(`{"data":[{
		"id": 9999,
		"in_force_from": "2024-01-01",
		"termination_dt": null,
		"general_description": "Mixed rule",
		"measures": [
			{"flow":"import","symbol":"CP","mast_codes":["E311"],"description":{"en":"Import licensing"}},
			{"flow":"export","symbol":"P-X","mast_codes":["P31"],"description":{"en":"Export ban"}}
		],
		"products": [{"product_code":"100630"}]
	}]}`)
	expAlerts := parseWTOQRAlertsWithOptions(mixed, "100630", "export", "hs6")
	if len(expAlerts) != 1 || expAlerts[0].Code != "WTO-QR P31" || !strings.Contains(expAlerts[0].Description, "Export ban") {
		t.Fatalf("expected export flow to select P31 / Export ban (not import E311), got %+v", expAlerts)
	}
	impAlerts := parseWTOQRAlertsWithOptions(mixed, "100630", "import", "hs6")
	if len(impAlerts) != 1 || impAlerts[0].Code != "WTO-QR E311" || !strings.Contains(impAlerts[0].Description, "Import licensing") {
		t.Fatalf("expected import flow to select E311 / Import licensing, got %+v", impAlerts)
	}
}

func TestScreen3Phase1_WTOQRTimeoutBackoffIsPerMemberNotGlobal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("reporter_member_code") == "C784" {
			hj, ok := w.(http.Hijacker)
			if ok {
				if conn, _, err := hj.Hijack(); err == nil {
					_ = conn.Close()
					return
				}
			}
			w.WriteHeader(http.StatusGatewayTimeout)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":1,"in_force_from":"2024-01-01","termination_dt":null,"general_description":"India ban","measures":[{"flow":"export","mast_codes":["P31"],"description":{"en":"Export prohibition"}}],"products":[{"product_code":"100630"}]}]}`))
	}))
	defer srv.Close()

	c := NewWTOAPIClient(srv.URL, "", "test-key", srv.Client())
	if alerts := c.FetchQRAlerts("AE", "100630"); len(alerts) != 0 {
		t.Fatalf("expected empty alerts on C784 network drop, got %+v", alerts)
	}
	// Fast healthy member C356 (India) must NOT be silenced by C784's timeout
	inAlerts := c.FetchQRAlertsForLane("IN", "AE", "100630")
	if len(inAlerts) != 1 || inAlerts[0].Code != "WTO-QR P31" {
		t.Fatalf("expected healthy India C356 to still return P31 despite C784 drop, got %+v", inAlerts)
	}
}

func TestScreen3Phase1_CacheKeyV9ExternalLinksAndEPingMapping(t *testing.T) {
	_, _, _, key := normalizeTradeIntelKey("in", "ae", "1006.30")
	if !strings.HasPrefix(key, "trade_intel:v9:") {
		t.Fatalf("expected cache key prefix trade_intel:v9:, got %q", key)
	}

	linksNonEU := buildTradeIntelExternalLinks("IN", "AE", "100630")
	if linksNonEU == nil || !strings.Contains(linksNonEU.ITCRooURL, "reporter=784&partner=699&product=100630") {
		t.Fatalf("expected ITC RoO reporter=784&partner=699&product=100630, got %+v", linksNonEU)
	}
	if linksNonEU.EUAccess2MarketsURL != "" {
		t.Fatalf("did not expect EU Access2Markets link for AE corridor, got %q", linksNonEU.EUAccess2MarketsURL)
	}

	linksEU := buildTradeIntelExternalLinks("IN", "DE", "100630")
	if linksEU == nil || linksEU.EUAccess2MarketsURL != "https://trade.ec.europa.eu/access-to-markets/en/home" {
		t.Fatalf("expected EU Access2Markets link for DE corridor, got %+v", linksEU)
	}

	advs := []compliance.ComplianceAdvisory{{
		DocumentSymbol: "G/TBT/N/ARE/655",
		Area:           "TBT",
		Title:          "Nutri-Mark food labeling",
		Summary:        "New mandatory guideline for packaged goods.",
		NoticeURL:      "https://epingalert.org/en/Search/Index?distributionDate=2025-02-03",
		PublishedDate:  "2025-02-03T00:00:00Z",
		Source:         "WTO_EPING",
	}}
	mapped := mapEPingAdvisoriesToNTMAlerts(advs)
	if len(mapped) != 1 || mapped[0].Source != "wto_eping" || mapped[0].Symbol != "G/TBT/N/ARE/655" || mapped[0].OfficialURL == "" || mapped[0].PublishedAt != "2025-02-03" {
		t.Fatalf("unexpected mapped ePing NTMAlert: %+v", mapped)
	}
}

func TestScreen3Phase1_Screen1SkipsDuplicateEPingAndKeepsQR(t *testing.T) {
	// Verify the exact Screen 1 filtering rule guarantees zero duplicate ePing entries
	// while keeping WTO QR bans/quotas and AI advisories flowing into Screen 1.
	ftaRes := &TradeIntelligenceResult{
		NTMAlerts: []NTMAlert{
			{Code: "WTO-QR P31", Type: "WTO Export Restriction", Description: "DGFT rule", Source: "wto_qr"},
			{Code: "G/TBT/N/ARE/655", Type: "WTO ePing TBT Notice", Description: "Dup notice", Source: "wto_eping"},
			{Code: "A31", Type: "Labeling", Description: "Arabic label", Source: "ai_advisory"},
		},
	}
	ntbs := appendFTANTMsToProductIntel(nil, ftaRes)
	if len(ntbs) != 2 {
		t.Fatalf("expected Screen 1 to keep QR + AI only (skip wto_eping), got %d: %+v", len(ntbs), ntbs)
	}
	if !strings.Contains(ntbs[0], "WTO Export Restriction") || !strings.Contains(ntbs[1], "Labeling") {
		t.Fatalf("unexpected Screen 1 NTB list: %+v", ntbs)
	}
}
