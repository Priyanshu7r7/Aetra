package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupTokenTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	if err := db.AutoMigrate(
		&models.FirmProfile{},
		&models.Lead{},
		&models.LeadProduct{},
		&models.SanctionsScreeningLog{},
		&models.SanctionsOverride{},
		&models.OFACDelistingEvent{},
		&models.WatchlistEntity{},
		&models.User{},
		&models.Notification{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

func TestScreeningTokenPolicyAndBillingLifecycle(t *testing.T) {
	db := setupTokenTestDB(t)
	firm := models.FirmProfile{UserID: 7, CompanyName: "Test Exporter", ScreeningTokensBalance: 2}
	db.Create(&firm)

	lead := models.Lead{
		UserID:           7,
		FirmID:           7,
		OrganizationName: "Alpha Grain Exporters LLC",
		ContactName:      "Robert Chen",
		BuyerCountry:     "US",
	}
	db.Create(&lead)

	// 1. Before any scan: 1st scan costs 1 token, balance = 2
	p0 := GetLeadTokenPolicy(db, lead.FirmID, lead.ID)
	if !p0.IsFirstScan || p0.NextScanTokenCost != 1 || p0.TokensBalance != 2 {
		t.Fatalf("expected initial policy with cost=1 and balance=2, got %+v", p0)
	}

	// 2. Failed scan (ERROR) does NOT charge tokens; balance remains 2
	errLog, _ := SaveScreeningResult(db, ScreeningResult{
		EntityName:   lead.OrganizationName,
		EntityType:   "BUYER",
		Result:       "ERROR",
		EngineMode:   EngineModeAPIError,
		ErrorMessage: "timeout",
	}, nil, &lead.ID, &firm.UserID, "MANUAL")
	used, tier, err := FinalizeManualLeadScreenBilling(db, lead.FirmID, p0, errLog.ID, "ERROR")
	if err != nil || used != 0 || tier != BillingTierFailedNoCharge {
		t.Fatalf("expected 0 tokens on ERROR, got used=%d tier=%s err=%v", used, tier, err)
	}
	pAfterErr := GetLeadTokenPolicy(db, lead.FirmID, lead.ID)
	if !pAfterErr.IsFirstScan || pAfterErr.NextScanTokenCost != 1 || pAfterErr.TokensBalance != 2 {
		t.Fatalf("expected balance=2 and cost=1 after error, got %+v", pAfterErr)
	}

	// 3. 1st & 2nd valid manual scans deduct 1 token each -> balance drops 2 -> 1 -> 0
	for i := 0; i < 2; i++ {
		pBefore, err := EnsureManualScreenTokenAllowance(db, lead.FirmID, lead.ID)
		if err != nil {
			t.Fatalf("scan %d should be allowed: %v", i+1, err)
		}
		reLog, _ := SaveScreeningResult(db, ScreeningResult{
			EntityName: lead.OrganizationName,
			EntityType: "BUYER",
			Result:     "CLEAR",
			EngineMode: EngineModeLive,
		}, nil, &lead.ID, &firm.UserID, "MANUAL")
		usedRe, tierRe, err := FinalizeManualLeadScreenBilling(db, lead.FirmID, pBefore, reLog.ID, "CLEAR")
		if err != nil || usedRe != 1 || tierRe != BillingTierTokenCharged {
			t.Fatalf("expected TOKEN_CHARGED 1 on scan %d, got used=%d tier=%s err=%v", i+1, usedRe, tierRe, err)
		}
	}

	pEmpty := GetLeadTokenPolicy(db, lead.FirmID, lead.ID)
	if pEmpty.IsFirstScan || pEmpty.TokensBalance != 0 || pEmpty.TokensSpentOnLead != 2 {
		t.Fatalf("expected balance=0 and spent=2, got %+v", pEmpty)
	}

	// 4. 3rd scan blocked with ErrInsufficientScreeningTokens when balance == 0
	if _, err := EnsureManualScreenTokenAllowance(db, lead.FirmID, lead.ID); err != ErrInsufficientScreeningTokens {
		t.Fatalf("expected ErrInsufficientScreeningTokens, got %v", err)
	}
}

func TestRunMidFlightRescan_DeduplicatesPerLeadAndMarksSystemZeroTokens(t *testing.T) {
	db := setupTokenTestDB(t)
	lead := models.Lead{
		UserID:           9,
		FirmID:           9,
		OrganizationName: "Alpha Grain Exporters LLC",
		ContactName:      "Robert Chen",
		BuyerCountry:     "US",
	}
	db.Create(&lead)

	// 3 active deals under the same buyer
	for i := 0; i < 3; i++ {
		db.Create(&models.LeadProduct{
			LeadID:                  lead.ID,
			ProductName:             "Wheat",
			PipelineStage:           2,
			DestinationCountry:      "US",
			OverallComplianceStatus: "POSSIBLE",
		})
	}

	// Initial POSSIBLE logs (so IMPROVED -> CLEAR writes CRON_RESCAN logs)
	SaveScreeningResult(db, ScreeningResult{EntityName: lead.OrganizationName, EntityType: "BUYER", Result: "POSSIBLE", EngineMode: EngineModeLive}, nil, &lead.ID, &lead.UserID, "MANUAL")
	SaveScreeningResult(db, ScreeningResult{EntityName: lead.ContactName, EntityType: "PERSON", Result: "POSSIBLE", EngineMode: EngineModeLive}, nil, &lead.ID, &lead.UserID, "MANUAL")

	var apiCalls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&apiCalls, 1)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"responses": map[string]interface{}{
				"q1": map[string]interface{}{"results": []interface{}{}},
			},
		})
	}))
	defer srv.Close()

	wlSvc := NewWatchlistSyncService(db)
	wlSvc.LoadFromDB()
	osClient := &OpenSanctionsClient{BaseURL: srv.URL, APIKey: "valid", HTTPClient: srv.Client()}
	osClient.SetLocalWatchlists(wlSvc)
	leadSvc := NewLeadService(repository.NewLeadRepository(db), nil, nil, nil, osClient, nil, nil, nil, nil)

	RunMidFlightRescan(leadSvc, osClient)

	// Strictly 0 external OpenSanctions API calls during cron (uses free local watchlists) and strictly 2 CRON_RESCAN logs for 3 deals!
	if got := atomic.LoadInt32(&apiCalls); got != 0 {
		t.Fatalf("expected 0 OpenSanctions API calls across 3 deals during cron rescan, got %d", got)
	}

	var cronLogs []models.SanctionsScreeningLog
	db.Where("lead_id = ? AND trigger_event = 'CRON_RESCAN'", lead.ID).Find(&cronLogs)
	if len(cronLogs) != 2 {
		t.Fatalf("expected strictly 2 CRON_RESCAN logs (1 BUYER + 1 PERSON), got %d", len(cronLogs))
	}
	for _, lg := range cronLogs {
		if lg.TokensUsed != 0 || lg.BillingTier != BillingTierSystemMonitor {
			t.Fatalf("expected 0 tokens & SYSTEM_MONITOR on cron log, got %+v", lg)
		}
	}
}
