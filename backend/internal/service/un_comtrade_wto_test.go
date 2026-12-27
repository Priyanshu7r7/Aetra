package service

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestUNComtradeClient_ParsesRealMarketShareAndYoY(t *testing.T) {
	var gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("Ocp-Apim-Subscription-Key")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"count": 4,
			"data": [
				{"period": "2022", "refYear": 2022, "reporterCode": 784, "partnerCode": 0, "primaryValue": 540471931.86},
				{"period": "2022", "refYear": 2022, "reporterCode": 784, "partnerCode": 699, "primaryValue": 361484833.75},
				{"period": "2023", "refYear": 2023, "reporterCode": 784, "partnerCode": 0, "primaryValue": 629940736.63},
				{"period": "2023", "refYear": 2023, "reporterCode": 784, "partnerCode": 699, "primaryValue": 459227541.73}
			]
		}`))
	}))
	defer srv.Close()

	c := NewUNComtradeClient(srv.URL, "test-comtrade-key", srv.Client())
	mi, ok := c.FetchMarketIntelligence("IN", "AE", "100630")
	if !ok || mi == nil {
		t.Fatal("expected UN Comtrade market intel to succeed")
	}
	if gotKey != "test-comtrade-key" {
		t.Fatalf("expected subscription key header, got %q", gotKey)
	}
	if mi.Source != "un_comtrade_live" || mi.DataYear != 2023 {
		t.Fatalf("unexpected source/year: %+v", mi)
	}
	if mi.OriginMarketSharePct != 72.9 || mi.YoYGrowthPct != 16.6 {
		t.Fatalf("expected share=72.9 yoy=16.6, got share=%v yoy=%v", mi.OriginMarketSharePct, mi.YoYGrowthPct)
	}
}

func TestWTOAPIClient_QRBackoffAndTimeseriesParsing(t *testing.T) {
	var qrHits int32
	qrSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&qrHits, 1)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer qrSrv.Close()

	tsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"Dataset":[{"Year":2022,"Value":6.5},{"Year":2024,"Value":5.0}]}`))
	}))
	defer tsSrv.Close()

	c := NewWTOAPIClient(qrSrv.URL, tsSrv.URL, "test-wto-key", qrSrv.Client())

	// First QR hit returns 401 and trips 15m backoff -> second call does NOT hit server again
	if alerts := c.FetchQRAlerts("AE", "100630"); len(alerts) != 0 {
		t.Fatalf("expected empty alerts on 401, got %v", alerts)
	}
	if alerts := c.FetchQRAlerts("AE", "100630"); len(alerts) != 0 {
		t.Fatalf("expected empty alerts on backoff, got %v", alerts)
	}
	if hits := atomic.LoadInt32(&qrHits); hits != 1 {
		t.Fatalf("expected circuit breaker to stop after 1 hit, got %d", hits)
	}

	// Timeseries MFN returns latest year 2024 / 5.0%
	res, ok := c.LookupTimeseriesMFN("AE", "610910")
	if !ok || res.Year != 2024 || res.Rate != 5.0 || res.Source != TariffSourceWTOLive {
		t.Fatalf("unexpected WTO timeseries result: %+v ok=%v", res, ok)
	}
}

func TestParseWTOQRAlerts_RealSchemaFiltersExportAndTerminated(t *testing.T) {
	body := []byte(`{
		"data": [
			{
				"id": 1,
				"in_force_from": "2014-10-01",
				"termination_dt": "2016-09-30",
				"general_description": "Old terminated ban",
				"measures": [{"flow": "import", "symbol": "P", "mast_codes": ["P31"], "description": {"en": "Prohibition"}}],
				"products": [{"product_code": "100630"}]
			},
			{
				"id": 2,
				"in_force_from": "2020-01-01",
				"termination_dt": null,
				"general_description": "Export prohibition on non-basmati rice",
				"measures": [{"flow": "export", "symbol": "P-X", "mast_codes": ["P31"], "description": {"en": "Prohibition"}}],
				"products": [{"product_code": "100630"}]
			},
			{
				"id": 3,
				"in_force_from": "2022-01-01",
				"termination_dt": null,
				"general_description": "Import license required for milled rice",
				"measures": [{"flow": "import", "symbol": "NAL", "mast_codes": ["E100"], "description": {"en": "Non-automatic licensing"}}],
				"products": [{"product_code": "100630"}],
				"notified_in": [{"document_symbol": "G/MA/QR/N/IND/3"}]
			}
		]
	}`)

	alerts := parseWTOQRAlerts(body, "100630")
	if len(alerts) != 1 {
		t.Fatalf("expected exactly 1 active import alert, got %d: %+v", len(alerts), alerts)
	}
	if alerts[0].Code != "WTO-QR E100" || !strings.Contains(alerts[0].Description, "G/MA/QR/N/IND/3") {
		t.Fatalf("unexpected alert: %+v", alerts[0])
	}
}

func TestEPingClient_UsesAuthenticatedWTOSearchFirst(t *testing.T) {
	var gotHeader, gotQuery string
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Get("Ocp-Apim-Subscription-Key")
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[{"id":"122067","documentSymbol":"G/TBT/N/ARE/728","titlePlain":"UAE Notice"}],"totalCount":1}`))
	}))
	defer authSrv.Close()

	c := &EPingClient{
		baseURL:     "http://127.0.0.1:1/unused",
		apiBaseURL:  authSrv.URL,
		apiKey:      "test-eping-key",
		httpClient:  authSrv.Client(),
		hsCodeToID:  map[string]string{"1006": "45038"},
		hsFetchedAt: time.Now(),
	}

	res, err := c.SearchNotifications(EPingSearchParams{Country: "AE", HSCode: "1006", PageSize: 2})
	if err != nil {
		t.Fatalf("SearchNotifications failed: %v", err)
	}
	if gotHeader != "test-eping-key" || !strings.Contains(gotQuery, "countryIds=C784") || !strings.Contains(gotQuery, "hsCodes=45038") {
		t.Fatalf("expected auth header + countryIds=C784 + hsCodes=45038, got hdr=%q q=%q", gotHeader, gotQuery)
	}
	if len(res.Items) != 1 || res.Items[0].DocumentSymbol != "G/TBT/N/ARE/728" {
		t.Fatalf("unexpected items: %+v", res.Items)
	}
}

func TestEPingClient_FixesIndiaUSAndPublicFallbackCountryIDsAndHSTaxonomyError(t *testing.T) {
	var authQueries []string
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authQueries = append(authQueries, r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[],"totalCount":0}`))
	}))
	defer authSrv.Close()

	var pubQueries []string
	pubSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pubQueries = append(pubQueries, r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[],"totalCount":0}`))
	}))
	defer pubSrv.Close()

	// Auth path must send C356 for India and C840 for US (NOT C699 / C842)
	authClient := &EPingClient{
		baseURL:     pubSrv.URL,
		apiBaseURL:  authSrv.URL,
		apiKey:      "test-key",
		httpClient:  authSrv.Client(),
		hsCodeToID:  map[string]string{"1006": "45038"},
		hsFetchedAt: time.Now(),
	}
	if _, err := authClient.SearchNotifications(EPingSearchParams{Country: "IN", HSCode: "1006"}); err != nil {
		t.Fatalf("unexpected IN error: %v", err)
	}
	if _, err := authClient.SearchNotifications(EPingSearchParams{Country: "US", HSCode: "1006"}); err != nil {
		t.Fatalf("unexpected US error: %v", err)
	}
	if len(authQueries) != 2 || !strings.Contains(authQueries[0], "countryIds=C356") || !strings.Contains(authQueries[1], "countryIds=C840") {
		t.Fatalf("expected C356 and C840 in auth queries, got %v", authQueries)
	}

	// Public fallback must use countryIds=C356 (NOT notifyingMembers=IN)
	pubClient := &EPingClient{
		baseURL:     pubSrv.URL,
		httpClient:  pubSrv.Client(),
		hsCodeToID:  map[string]string{"1006": "45038"},
		hsFetchedAt: time.Now(),
	}
	if _, err := pubClient.SearchNotifications(EPingSearchParams{Country: "IN", HSCode: "1006"}); err != nil {
		t.Fatalf("unexpected public IN error: %v", err)
	}
	if len(pubQueries) != 1 || !strings.Contains(pubQueries[0], "countryIds=C356") || strings.Contains(pubQueries[0], "notifyingMembers=") {
		t.Fatalf("expected countryIds=C356 without notifyingMembers, got %v", pubQueries)
	}

	// Already-formatted C784 and EU U918 pass through / resolve cleanly
	if got := resolveEPingCountryID("C784"); got != "C784" {
		t.Fatalf("expected C784 passthrough, got %q", got)
	}
	if got := resolveEPingCountryID("European Union"); got != "U918" {
		t.Fatalf("expected European Union -> U918, got %q", got)
	}
	if got := resolveEPingCountryID("SA"); got != "C682" {
		t.Fatalf("expected SA -> C682, got %q", got)
	}
	if got := resolveEPingCountryID("KR"); got != "C410" {
		t.Fatalf("expected KR -> C410, got %q", got)
	}

	// Live epingalert.org HS taxonomy failure must return error (never cache empty as success)
	deadEPing := &EPingClient{
		baseURL:    "https://epingalert.org/api/v1",
		httpClient: &http.Client{Timeout: 100 * time.Millisecond},
	}
	if _, err := deadEPing.SearchNotifications(EPingSearchParams{Country: "IN", HSCode: "1006"}); err == nil {
		t.Fatal("expected error when ePing HS taxonomy cannot be resolved")
	}
}

func TestUNComtradeClient_ConsecutiveYoYMaxRowAndShareCap(t *testing.T) {
	// Non-consecutive years (2021 and 2023) must NOT report 2-year growth as YoY.
	miGap, ok := parseComtradeMarketIntel([]comtradeRow{
		{RefYear: 2021, PartnerCode: 0, PrimaryValue: 100},
		{RefYear: 2023, PartnerCode: 0, PrimaryValue: 200},
		{RefYear: 2023, PartnerCode: 0, PrimaryValue: 50},  // smaller duplicate must NOT overwrite 200
		{RefYear: 2023, PartnerCode: 699, PrimaryValue: 250}, // origin > world must NOT produce >100% share
	}, 699)
	if !ok {
		t.Fatal("expected valid parse")
	}
	if miGap.TotalImportsUSD != 200 {
		t.Fatalf("expected max duplicate-year value 200, got %v", miGap.TotalImportsUSD)
	}
	if miGap.YoYGrowthPct != 0 {
		t.Fatalf("expected 0%% YoY on non-consecutive years (2021->2023), got %v", miGap.YoYGrowthPct)
	}
	if miGap.OriginMarketSharePct != 0 {
		t.Fatalf("expected share suppressed when origin > world, got %v", miGap.OriginMarketSharePct)
	}
}
