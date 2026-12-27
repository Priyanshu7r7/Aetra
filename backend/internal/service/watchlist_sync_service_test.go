package service

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"
)

func seedWatchlistTestRecords(t testing.TB, svc *WatchlistSyncService) {
	t.Helper()
	now := time.Now()
	entries := []models.WatchlistEntity{
		{
			Source:         SourceOFAC,
			ExternalID:     "sdn-bank-russia",
			Schema:         "Company",
			PrimaryName:    "Bank of Russia",
			NormalizedName: normalizeWatchlistText("Bank of Russia"),
			AliasesJSON:    `[]`,
			CountriesJSON:  `["ru"]`,
			ProgramsJSON:   `["RUSSIA"]`,
			RegNumbersJSON: `[]`,
			SyncedAt:       now,
		},
		{
			Source:         SourceOFAC,
			ExternalID:     "sdn-bank-rossiya",
			Schema:         "Company",
			PrimaryName:    "Bank Rossiya",
			NormalizedName: normalizeWatchlistText("Bank Rossiya"),
			AliasesJSON:    `[]`,
			CountriesJSON:  `["ru"]`,
			ProgramsJSON:   `["RUSSIA"]`,
			RegNumbersJSON: `[]`,
			SyncedAt:       now,
		},
		{
			Source:         SourceOFAC,
			ExternalID:     "sdn-acs-trading",
			Schema:         "Company",
			PrimaryName:    "ACS TRADING LLC",
			NormalizedName: normalizeWatchlistText("ACS TRADING LLC"),
			AliasesJSON:    `[]`,
			CountriesJSON:  `["ir"]`,
			ProgramsJSON:   `["IRAN"]`,
			RegNumbersJSON: `[]`,
			SyncedAt:       now,
		},
		{
			Source:         SourceOFAC,
			ExternalID:     "sdn-global-tech-marine",
			Schema:         "Company",
			PrimaryName:    "Global Tech Marine",
			NormalizedName: normalizeWatchlistText("Global Tech Marine"),
			AliasesJSON:    `[]`,
			CountriesJSON:  `["ir"]`,
			ProgramsJSON:   `["IFSR"]`,
			RegNumbersJSON: `[]`,
			SyncedAt:       now,
		},
		{
			Source:         SourceOFAC,
			ExternalID:     "sdn-global-central-logistics",
			Schema:         "Company",
			PrimaryName:    "Global Central Logistics",
			NormalizedName: normalizeWatchlistText("Global Central Logistics"),
			AliasesJSON:    `[]`,
			CountriesJSON:  `["by"]`,
			ProgramsJSON:   `["BELARUS"]`,
			RegNumbersJSON: `[]`,
			SyncedAt:       now,
		},
		{
			Source:         SourceEU,
			ExternalID:     "eu-john-ioannides",
			Schema:         "Person",
			PrimaryName:    "John Ioannides",
			NormalizedName: normalizeWatchlistText("John Ioannides"),
			AliasesJSON:    `[]`,
			CountriesJSON:  `["cy"]`,
			ProgramsJSON:   `["EU-SANCTION"]`,
			RegNumbersJSON: `[]`,
			SyncedAt:       now,
		},
		{
			Source:         SourceOFAC,
			ExternalID:     "sdn-banco-cuba",
			Schema:         "Company",
			PrimaryName:    "Banco Nacional de Cuba",
			NormalizedName: normalizeWatchlistText("Banco Nacional de Cuba"),
			AliasesJSON:    `["NATIONAL BANK OF CUBA"]`,
			CountriesJSON:  `["cu"]`,
			ProgramsJSON:   `["CUBA"]`,
			RegNumbersJSON: `[]`,
			SyncedAt:       now,
		},
		{
			Source:         SourceOFAC,
			ExternalID:     "sdn-sergei-volkov",
			Schema:         "Person",
			PrimaryName:    "Sergei Volkov",
			NormalizedName: normalizeWatchlistText("Sergei Volkov"),
			AliasesJSON:    `[]`,
			CountriesJSON:  `["ru"]`,
			ProgramsJSON:   `["RUSSIA"]`,
			RegNumbersJSON: `[]`,
			SyncedAt:       now,
		},
		{
			Source:         SourceUN,
			ExternalID:     "un-vessel-9998887",
			Schema:         "Vessel",
			PrimaryName:    "MV Dark Horizon",
			NormalizedName: normalizeWatchlistText("MV Dark Horizon"),
			AliasesJSON:    `[]`,
			CountriesJSON:  `["kp"]`,
			ProgramsJSON:   `["DPRK"]`,
			RegNumbersJSON: `["IMO9998887"]`,
			SyncedAt:       now,
		},
	}
	if err := svc.db.Create(&entries).Error; err != nil {
		t.Fatalf("failed seeding watchlist entities: %v", err)
	}
	if _, err := svc.LoadFromDB(); err != nil {
		t.Fatalf("LoadFromDB failed: %v", err)
	}
}

func TestWatchlistSearch_FalsePositivesRejected(t *testing.T) {
	t.Setenv("USE_SIMULATOR", "false")
	db := setupKybServiceTestDB(t)
	svc := NewWatchlistSyncService(db)
	seedWatchlistTestRecords(t, svc)

	cleanCases := []struct {
		name    string
		schema  string
		country string
	}{
		{"Bank of America", "Company", "US"},
		{"Acme Trading Co", "Company", "US"},
		{"Global Tech Imports LLC", "Company", "AE"},
		{"Global Tech Logistics Dept", "Company", "SG"},
		{"John Doe", "Person", "US"},
	}

	for _, tc := range cleanCases {
		matches, err := svc.SearchWatchlists(tc.name, tc.schema, tc.country, "", "")
		if err != nil {
			t.Fatalf("SearchWatchlists(%q) error: %v", tc.name, err)
		}
		if len(matches) > 0 {
			t.Errorf("FALSE POSITIVE for %q (%s): matched %q (score %.2f)", tc.name, tc.schema, matches[0].Caption, matches[0].Score)
		}
	}

	truePositives := []struct {
		name    string
		schema  string
		country string
		regID   string
		minScr  float64
	}{
		{"Banco Nacional de Cuba", "Company", "CU", "", 0.99},
		{"National Bank of Cuba", "Company", "CU", "", 0.99},
		{"Bank Rossiya", "Company", "RU", "", 0.99},
		{"Sergei Volkov", "Person", "RU", "", 0.99},
		{"MV Dark Horizon", "Vessel", "KP", "", 0.99},
		{"Completely Renamed Tanker", "Vessel", "", "IMO9998887", 0.98},
	}

	for _, tp := range truePositives {
		matches, err := svc.SearchWatchlists(tp.name, tp.schema, tp.country, "", tp.regID)
		if err != nil {
			t.Fatalf("SearchWatchlists(%q) error: %v", tp.name, err)
		}
		if len(matches) == 0 || matches[0].Score < tp.minScr {
			t.Errorf("missed TRUE POSITIVE %q (reg=%q): got matches=%+v", tp.name, tp.regID, matches)
		}
	}
}

func TestScreenEntity_ZeroBackgroundBurnAnd402CircuitBreaker(t *testing.T) {
	t.Setenv("USE_SIMULATOR", "false")
	db := setupKybServiceTestDB(t)
	wlSvc := NewWatchlistSyncService(db)
	seedWatchlistTestRecords(t, wlSvc)

	var apiCalls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&apiCalls, 1)
		w.WriteHeader(http.StatusPaymentRequired)
		_, _ = w.Write([]byte(`{"detail":"Your organization has run out of API credits."}`))
	}))
	defer srv.Close()

	osClient := &OpenSanctionsClient{
		BaseURL:    srv.URL,
		APIKey:     "test-exhausted-key",
		HTTPClient: srv.Client(),
	}
	osClient.SetLocalWatchlists(wlSvc)

	// 1. Local-only screening for BANK, VESSEL, NOTIFY_PARTY makes ZERO external HTTP calls
	bankRes, err := ScreenEntityLocalOnly(osClient, "Bank Rossiya", "BANK", "RU")
	if err != nil {
		t.Fatalf("ScreenEntityLocalOnly BANK failed: %v", err)
	}
	if bankRes.Result != "MATCH" || bankRes.EngineMode != EngineModeGovLists {
		t.Errorf("expected Bank Rossiya MATCH via LIVE_GOV_WATCHLISTS, got Result=%q Mode=%q", bankRes.Result, bankRes.EngineMode)
	}

	vesselRes, err := ScreenEntityWithIdentifiersLocalOnly(osClient, "MV Dark Horizon", "VESSEL", "KP", "", "IMO9998887")
	if err != nil {
		t.Fatalf("ScreenEntityWithIdentifiersLocalOnly VESSEL failed: %v", err)
	}
	if vesselRes.Result != "MATCH" || vesselRes.EngineMode != EngineModeGovLists {
		t.Errorf("expected MV Dark Horizon MATCH via LIVE_GOV_WATCHLISTS, got Result=%q Mode=%q", vesselRes.Result, vesselRes.EngineMode)
	}

	// Elevated cron also runs strictly local-only -> ZERO OpenSanctions API calls
	db.Create(&models.Lead{
		FirmID:             1,
		UserID:             1,
		OrganizationName:   "Global Tech Imports LLC",
		BuyerCountry:       "AE",
		SanctionsStatus:    "CLEAR",
		MonitoringElevated: true,
	})
	RescanElevatedLeads(db, osClient)

	if got := atomic.LoadInt32(&apiCalls); got != 0 {
		t.Fatalf("expected ZERO OpenSanctions calls from local-only + cron paths, got %d", got)
	}

	// 2. Manual Screen hits OpenSanctions ONCE -> receives 402 -> trips atomic circuit breaker & falls back to local gov lists
	res1, err := ScreenEntityWithIdentifiers(osClient, "Bank Rossiya", "BUYER", "RU", "", "")
	if err != nil {
		t.Fatalf("expected 402 fallback to local gov lists without error, got %v", err)
	}
	if res1.Result != "MATCH" || res1.EngineMode != EngineModeGovLists {
		t.Errorf("expected 402 fallback MATCH via LIVE_GOV_WATCHLISTS, got Result=%q Mode=%q", res1.Result, res1.EngineMode)
	}
	if osClient.EngineMode() != EngineModeGovLists {
		t.Errorf("expected EngineMode() == LIVE_GOV_WATCHLISTS after 402, got %q", osClient.EngineMode())
	}

	// 3. Subsequent manual calls must NOT hit api.opensanctions.org again once 402 is cached
	_, err = ScreenEntityWithIdentifiers(osClient, "Acme Clean Imports LLC", "BUYER", "US", "", "")
	if err != nil {
		t.Fatalf("unexpected error after circuit breaker tripped: %v", err)
	}
	if got := atomic.LoadInt32(&apiCalls); got != 1 {
		t.Fatalf("expected exactly 1 HTTP call before 402 circuit breaker stopped further retries, got %d", got)
	}
}

func TestUpdateProductAndShippingInstructions_ZeroOpenSanctionsCalls(t *testing.T) {
	t.Setenv("USE_SIMULATOR", "false")
	db := setupKybServiceTestDB(t)
	_ = db.AutoMigrate(&models.ShipmentContainer{}, &models.ShipmentLineItem{}, &models.SpaClauseOverride{})
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}

	wlSvc := NewWatchlistSyncService(db)
	seedWatchlistTestRecords(t, wlSvc)

	var apiCalls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&apiCalls, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	osClient := &OpenSanctionsClient{BaseURL: srv.URL, APIKey: "valid", HTTPClient: srv.Client()}
	osClient.SetLocalWatchlists(wlSvc)

	firm := models.FirmProfile{
		UserID:         1,
		CompanyName:    "Test Exporter Ltd",
		CompanyAddress: "100 Harbor Way",
	}
	db.Create(&firm)

	lead := models.Lead{
		FirmID:           1,
		UserID:           1,
		OrganizationName: "Alpha Grain Exporters LLC",
		ContactName:      "Robert Chen",
		BuyerCountry:     "US",
		MobileNo:         "+15550199234",
		Status:           "verified",
		SanctionsStatus:  "CLEAR",
	}
	db.Create(&lead)

	deal := models.LeadProduct{
		LeadID:                  lead.ID,
		ProductName:             "Basmati Rice",
		OriginCountry:           "IN",
		DestinationCountry:      "RU",
		NotifyPartyName:         "Bank Rossiya",
		OverallComplianceStatus: "CLEAR",
	}
	db.Create(&deal)

	leadRepo := repository.NewLeadRepository(db)
	firmRepo := repository.NewFirmRepository(db)
	docRepo := repository.NewGeneratedDocRepository(db)
	shipRepo := repository.NewShipmentRepository(db)
	leadSvc := NewLeadService(leadRepo, firmRepo, nil, nil, osClient, nil, shipRepo, nil, nil)
	productSvc := NewProductService(leadRepo, firmRepo, nil, osClient, shipRepo, nil, NewDealHealthService(leadRepo))
	genDocSvc := NewGeneratedDocService(docRepo, leadRepo, firmRepo, leadSvc)

	// 1. UpdateProduct with BankName + VesselName screens locally in background -> 0 OpenSanctions calls
	if _, err := productSvc.UpdateLeadProduct(deal.ID, models.UpdateProductInput{
		BankName:   "Bank Rossiya",
		VesselName: "MV Dark Horizon",
	}); err != nil {
		t.Fatalf("UpdateLeadProduct failed: %v", err)
	}

	// Wait briefly for the background BANK & VESSEL goroutines to finish writing logs
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var cnt int64
		db.Model(&models.SanctionsScreeningLog{}).
			Where("deal_id = ? AND entity_type IN ('BANK','VESSEL') AND is_latest = true", deal.ID).
			Count(&cnt)
		if cnt == 2 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	var bankLog, vesselLog models.SanctionsScreeningLog
	if err := db.Where("deal_id = ? AND entity_type = 'BANK' AND is_latest = true", deal.ID).First(&bankLog).Error; err != nil {
		t.Fatalf("expected BANK screening log saved after UpdateLeadProduct: %v", err)
	}
	if err := db.Where("deal_id = ? AND entity_type = 'VESSEL' AND is_latest = true", deal.ID).First(&vesselLog).Error; err != nil {
		t.Fatalf("expected VESSEL screening log saved after UpdateLeadProduct: %v", err)
	}
	if bankLog.Result != "MATCH" || bankLog.EngineMode != EngineModeGovLists {
		t.Errorf("expected BANK MATCH via LIVE_GOV_WATCHLISTS, got Result=%q Mode=%q", bankLog.Result, bankLog.EngineMode)
	}
	if vesselLog.Result != "POSSIBLE" || vesselLog.EngineMode != EngineModeGovLists {
		t.Errorf("expected VESSEL POSSIBLE (country-context discounted) via LIVE_GOV_WATCHLISTS, got Result=%q Mode=%q", vesselLog.Result, vesselLog.EngineMode)
	}

	// 2. Clean deal with sanctioned NOTIFY_PARTY: ShippingInstructions blocks synchronously via LIVE_GOV_WATCHLISTS -> 0 OpenSanctions calls
	deal2 := models.LeadProduct{
		LeadID:                  lead.ID,
		ProductName:             "Soybeans",
		OriginCountry:           "IN",
		DestinationCountry:      "RU",
		NotifyPartyName:         "Bank Rossiya",
		OverallComplianceStatus: "CLEAR",
	}
	db.Create(&deal2)

	_, genErr := genDocSvc.GenerateDocument(lead.UserID, deal2.ID, "ShippingInstructions", map[string]string{
		"forwarder_name": "DHL Global Forwarding",
	})
	if genErr == nil || !strings.Contains(genErr.Error(), "SANCTIONS_MATCH:NOTIFY_PARTY") {
		t.Fatalf("expected SANCTIONS_MATCH:NOTIFY_PARTY block from ShippingInstructions, got %v", genErr)
	}

	var notifyLog models.SanctionsScreeningLog
	if err := db.Where("deal_id = ? AND entity_type = 'NOTIFY_PARTY' AND is_latest = true", deal2.ID).First(&notifyLog).Error; err != nil {
		t.Fatalf("expected NOTIFY_PARTY screening log saved: %v", err)
	}
	if notifyLog.Result != "MATCH" || notifyLog.EngineMode != EngineModeGovLists {
		t.Errorf("expected NOTIFY_PARTY MATCH via LIVE_GOV_WATCHLISTS, got Result=%q Mode=%q", notifyLog.Result, notifyLog.EngineMode)
	}

	if got := atomic.LoadInt32(&apiCalls); got != 0 {
		t.Fatalf("expected ZERO OpenSanctions API calls across UpdateLeadProduct + ShippingInstructions, got %d", got)
	}
}

func TestOFACMonitorRescan_ZeroOpenSanctionsCalls(t *testing.T) {
	t.Setenv("USE_SIMULATOR", "false")
	db := setupKybServiceTestDB(t)
	wlSvc := NewWatchlistSyncService(db)
	seedWatchlistTestRecords(t, wlSvc)

	var apiCalls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&apiCalls, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	osClient := &OpenSanctionsClient{BaseURL: srv.URL, APIKey: "valid", HTTPClient: srv.Client()}
	osClient.SetLocalWatchlists(wlSvc)

	lead := models.Lead{
		FirmID:           1,
		UserID:           1,
		OrganizationName: "Bank Rossiya",
		BuyerCountry:     "RU",
		Status:           "verified",
		SanctionsStatus:  "CLEAR",
	}
	db.Create(&lead)
	deal := models.LeadProduct{
		LeadID:                  lead.ID,
		ProductName:             "Wheat",
		DestinationCountry:      "RU",
		OverallComplianceStatus: "CLEAR",
	}
	db.Create(&deal)

	TriggerComplianceRescanForDealWithClient(db, osClient, deal, lead)

	if got := atomic.LoadInt32(&apiCalls); got != 0 {
		t.Fatalf("expected ZERO OpenSanctions API calls from OFAC monitor rescan, got %d", got)
	}

	var logRec models.SanctionsScreeningLog
	if err := db.Where("lead_id = ? AND trigger_event = 'OFAC_MONITOR'", lead.ID).First(&logRec).Error; err != nil {
		t.Fatalf("expected OFAC_MONITOR log saved: %v", err)
	}
	if logRec.Result != "MATCH" || logRec.EngineMode != EngineModeGovLists || logRec.TokensUsed != 0 || logRec.BillingTier != BillingTierSystemMonitor {
		t.Fatalf("unexpected OFAC_MONITOR log record: %+v", logRec)
	}
}

func BenchmarkWatchlistSearch(b *testing.B) {
	b.Setenv("USE_SIMULATOR", "false")
	db := setupKybServiceTestDB(b)
	svc := NewWatchlistSyncService(db)
	seedWatchlistTestRecords(b, svc)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := svc.SearchWatchlists("Bank of America", "Company", "US", "", ""); err != nil {
			b.Fatal(err)
		}
		if _, err := svc.SearchWatchlists("Bank Rossiya", "Company", "RU", "", ""); err != nil {
			b.Fatal(err)
		}
	}
}
