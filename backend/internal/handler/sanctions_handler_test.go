package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"exim-backend/internal/models"
	"exim-backend/internal/service"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupSanctionsHandlerTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open failed: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	if err := db.AutoMigrate(
		&models.User{},
		&models.FirmProfile{},
		&models.Lead{},
		&models.LeadProduct{},
		&models.DealCosts{},
		&models.DealActivity{},
		&models.DealCommitment{},
		&models.ProductStageHistory{},
		&models.ProductDocument{},
		&models.GeneratedDocument{},
		&models.LcComplianceRecord{},
		&models.Shipment{},
		&models.SanctionsScreeningLog{},
		&models.SanctionsOverride{},
		&models.LeadKybDocument{},
		&models.WatchlistEntity{},
		&models.Notification{},
	); err != nil {
		t.Fatalf("automigrate failed: %v", err)
	}
	return db
}

func TestSanctionsHandler_LeadTenantIsolationAndOverrideSync(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupSanctionsHandlerTestDB(t)

	lead := models.Lead{
		FirmID:           10,
		UserID:           1,
		OrganizationName: "Meridian Commodities Ltd",
		ContactName:      "Ali Hassan",
		MobileNo:         "+971501234567",
		Status:           "potential",
		SanctionsStatus:  "POSSIBLE",
	}
	db.Create(&lead)
	deal := models.LeadProduct{
		LeadID:                  lead.ID,
		ProductName:             "Basmati Rice",
		OverallComplianceStatus: "POSSIBLE",
	}
	db.Create(&deal)

	score := 0.84
	logRec := models.SanctionsScreeningLog{
		LeadID:     &lead.ID,
		EntityName: lead.OrganizationName,
		EntityType: "BUYER",
		MatchedID:  "Q314650",
		Result:     "POSSIBLE",
		Score:      &score,
		IsLatest:   true,
	}
	db.Create(&logRec)

	h := NewSanctionsHandler(db, nil, nil, nil, nil)

	newCtx := func(method, url string, body []byte, firmID uint, userID uint, role string) (*gin.Context, *httptest.ResponseRecorder) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req, _ := http.NewRequest(method, url, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		c.Request = req
		c.Set("firm_id", firmID)
		c.Set("user_id", userID)
		c.Set("role", role)
		return c, w
	}

	// 1. Cross-firm access on GetLeadStatus & GetDealStatus must return 403
	c, w := newCtx("GET", "/api/compliance/lead/"+strconv.Itoa(int(lead.ID))+"/status", nil, 99, 2, "firm_owner")
	c.Params = gin.Params{{Key: "leadId", Value: strconv.Itoa(int(lead.ID))}}
	h.GetLeadStatus(c)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on cross-firm GetLeadStatus, got %d", w.Code)
	}

	c2, w2 := newCtx("GET", "/api/compliance/deal/"+strconv.Itoa(int(deal.ID))+"/status", nil, 99, 2, "firm_owner")
	c2.Params = gin.Params{{Key: "dealId", Value: strconv.Itoa(int(deal.ID))}}
	h.GetDealStatus(c2)
	if w2.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on cross-firm GetDealStatus, got %d", w2.Code)
	}

	cHist, wHist := newCtx("GET", "/api/compliance/deal/"+strconv.Itoa(int(deal.ID))+"/history", nil, 99, 2, "firm_owner")
	cHist.Params = gin.Params{{Key: "dealId", Value: strconv.Itoa(int(deal.ID))}}
	h.GetDealHistory(cHist)
	if wHist.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on cross-firm GetDealHistory, got %d", wHist.Code)
	}

	// 2. Owner firm GetLeadStatus returns complete BUYER details & id
	c3, w3 := newCtx("GET", "/api/compliance/lead/"+strconv.Itoa(int(lead.ID))+"/status", nil, 10, 1, "firm_owner")
	c3.Params = gin.Params{{Key: "leadId", Value: strconv.Itoa(int(lead.ID))}}
	h.GetLeadStatus(c3)
	if w3.Code != http.StatusOK {
		t.Fatalf("expected 200 on owner GetLeadStatus, got %d (%s)", w3.Code, w3.Body.String())
	}
	var statusPayload map[string]interface{}
	_ = json.Unmarshal(w3.Body.Bytes(), &statusPayload)
	if statusPayload["status"] != "POSSIBLE" || statusPayload["id"] == nil || statusPayload["matched_id"] != "Q314650" {
		t.Fatalf("unexpected GetLeadStatus payload: %+v", statusPayload)
	}

	// 3. Lead-level FALSE_POSITIVE override promotes lead -> verified and deal -> CLEAR
	ovBody, _ := json.Marshal(map[string]interface{}{
		"screening_log_id": logRec.ID,
		"decision":         "FALSE_POSITIVE",
		"reason":           "Verified UAE commercial license & incorporation numbers do not match sanctioned individual.",
	})
	c4, w4 := newCtx("POST", "/api/compliance/override", ovBody, 10, 1, "firm_owner")
	h.CreateOverride(c4)
	if w4.Code != http.StatusCreated {
		t.Fatalf("expected 201 on CreateOverride, got %d (%s)", w4.Code, w4.Body.String())
	}

	db.First(&lead, lead.ID)
	db.First(&deal, deal.ID)
	if lead.Status != "verified" || lead.SanctionsStatus != "CLEAR" {
		t.Errorf("expected overridden buyer lead status='verified' sanctions='CLEAR', got status=%q sanctions=%q", lead.Status, lead.SanctionsStatus)
	}
	if deal.OverallComplianceStatus != "CLEAR" {
		t.Errorf("expected deal overall_compliance_status='CLEAR' after buyer override, got %q", deal.OverallComplianceStatus)
	}
}

func TestSanctionsHandler_ManualScreenDealPartiesZeroTokenAndZeroOpenSanctionsBurn(t *testing.T) {
	t.Setenv("USE_SIMULATOR", "false")
	gin.SetMode(gin.TestMode)
	db := setupSanctionsHandlerTestDB(t)

	db.Create(&models.FirmProfile{UserID: 10, CompanyName: "Test Exporter", ScreeningTokensBalance: 5})
	lead := models.Lead{
		FirmID:           10,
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
		DestinationCountry:      "RU",
		BankName:                "Bank Rossiya",
		VesselName:              "MV Clean Carrier",
		NotifyPartyName:         "Clean Notify LLC",
		OverallComplianceStatus: "CLEAR",
	}
	db.Create(&deal)

	// Buyer already screened on Contact Page
	db.Create(&models.SanctionsScreeningLog{
		LeadID:     &lead.ID,
		EntityName: lead.OrganizationName,
		EntityType: "BUYER",
		Result:     "CLEAR",
		EngineMode: service.EngineModeLive,
		IsLatest:   true,
	})

	// Seed Bank Rossiya in local official watchlist
	db.Create(&models.WatchlistEntity{
		Source:         service.SourceOFAC,
		ExternalID:     "sdn-bank-rossiya",
		Schema:         "Company",
		PrimaryName:    "Bank Rossiya",
		NormalizedName: "bank rossiya",
		AliasesJSON:    `[]`,
		CountriesJSON:  `["ru"]`,
		ProgramsJSON:   `["RUSSIA"]`,
		RegNumbersJSON: `[]`,
		SyncedAt:       time.Now(),
	})
	wlSvc := service.NewWatchlistSyncService(db)
	if _, err := wlSvc.LoadFromDB(); err != nil {
		t.Fatalf("LoadFromDB failed: %v", err)
	}

	var apiCalls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&apiCalls, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	osClient := &service.OpenSanctionsClient{BaseURL: srv.URL, APIKey: "valid", HTTPClient: srv.Client()}
	osClient.SetLocalWatchlists(wlSvc)

	h := NewSanctionsHandler(db, osClient, nil, nil, nil)

	body, _ := json.Marshal(map[string]string{"entity_type": "DEAL_PARTIES"})
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req, _ := http.NewRequest("POST", "/api/compliance/deal/"+strconv.Itoa(int(deal.ID))+"/screen/manual", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	c.Request = req
	c.Params = gin.Params{{Key: "dealId", Value: strconv.Itoa(int(deal.ID))}}
	c.Set("firm_id", uint(10))
	c.Set("user_id", uint(1))
	c.Set("role", "firm_owner")

	h.ManualScreen(c)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on DEAL_PARTIES ManualScreen, got %d (%s)", w.Code, w.Body.String())
	}

	// Zero external OpenSanctions calls & zero token deduction!
	if got := atomic.LoadInt32(&apiCalls); got != 0 {
		t.Errorf("expected 0 OpenSanctions API calls for DEAL_PARTIES, got %d", got)
	}
	var fp models.FirmProfile
	db.Where("user_id = ?", 10).First(&fp)
	if fp.ScreeningTokensBalance != 5 {
		t.Errorf("expected token balance untouched (5), got %d", fp.ScreeningTokensBalance)
	}

	// Deal compliance status escalated because BANK (Bank Rossiya) matched local OFAC list
	db.First(&deal, deal.ID)
	if deal.OverallComplianceStatus != "MATCH" {
		t.Errorf("expected deal OverallComplianceStatus='MATCH' from BANK hit, got %q", deal.OverallComplianceStatus)
	}

	// Empty payload {} when BUYER is already screened also defaults to DEAL_PARTIES (0 tokens, 0 OpenSanctions calls)
	wEmpty := httptest.NewRecorder()
	cEmpty, _ := gin.CreateTestContext(wEmpty)
	reqEmpty, _ := http.NewRequest("POST", "/api/compliance/deal/"+strconv.Itoa(int(deal.ID))+"/screen/manual", bytes.NewReader([]byte("{}")))
	reqEmpty.Header.Set("Content-Type", "application/json")
	cEmpty.Request = reqEmpty
	cEmpty.Params = gin.Params{{Key: "dealId", Value: strconv.Itoa(int(deal.ID))}}
	cEmpty.Set("firm_id", uint(10))
	cEmpty.Set("user_id", uint(1))
	cEmpty.Set("role", "firm_owner")

	h.ManualScreen(cEmpty)
	if wEmpty.Code != http.StatusOK {
		t.Fatalf("expected 200 on empty-body ManualScreen with screened buyer, got %d (%s)", wEmpty.Code, wEmpty.Body.String())
	}
	if got := atomic.LoadInt32(&apiCalls); got != 0 {
		t.Errorf("expected 0 OpenSanctions API calls on default DEAL_PARTIES fallback, got %d", got)
	}
	db.Where("user_id = ?", 10).First(&fp)
	if fp.ScreeningTokensBalance != 5 {
		t.Errorf("expected token balance untouched (5) on default DEAL_PARTIES fallback, got %d", fp.ScreeningTokensBalance)
	}
}

func TestSanctionsHandler_RefreshLeadOSINTTenantAndZeroTokens(t *testing.T) {
	t.Setenv("USE_SIMULATOR", "false")
	gin.SetMode(gin.TestMode)
	db := setupSanctionsHandlerTestDB(t)

	db.Create(&models.FirmProfile{UserID: 10, CompanyName: "Test Exporter", ScreeningTokensBalance: 5})
	lead := models.Lead{
		FirmID:           10,
		UserID:           1,
		OrganizationName: "Alpha Grain Exporters Llc",
		ContactName:      "Robert Chen",
		BuyerCountry:     "United States",
		MobileNo:         "+15550199234",
		Status:           "verified",
		SanctionsStatus:  "CLEAR",
	}
	db.Create(&lead)

	staleOSINT, _ := json.Marshal(service.OSINTResult{
		EntityName:  lead.OrganizationName,
		Status:      "UNAVAILABLE",
		Risk:        "UNKNOWN",
		ErrorReason: "all 5 Gemini API keys exhausted",
		SearchedAt:  time.Now().Add(-10 * time.Minute),
	})
	db.Create(&models.SanctionsScreeningLog{
		LeadID:      &lead.ID,
		EntityName:  lead.OrganizationName,
		EntityType:  "BUYER",
		Result:      "CLEAR",
		EngineMode:  service.EngineModeLive,
		OsintResult: staleOSINT,
		IsLatest:    true,
	})

	serperSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"organic": []interface{}{}})
	}))
	defer serperSrv.Close()

	var osCalls int32
	osSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&osCalls, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer osSrv.Close()

	osClient := &service.OpenSanctionsClient{BaseURL: osSrv.URL, APIKey: "valid", HTTPClient: osSrv.Client()}
	serperSvc := service.NewSerperServiceWithConfig([]string{"serp-k"}, serperSrv.URL, serperSrv.Client())
	geminiSvc := service.NewGeminiServiceWithConfig([]string{"gem-k"}, "http://127.0.0.1:0", nil)
	h := NewSanctionsHandler(db, osClient, nil, serperSvc, geminiSvc)

	// 1. Cross-firm access blocked with 403
	w403 := httptest.NewRecorder()
	c403, _ := gin.CreateTestContext(w403)
	req403, _ := http.NewRequest("POST", "/api/compliance/lead/"+strconv.Itoa(int(lead.ID))+"/osint/refresh", nil)
	c403.Request = req403
	c403.Params = gin.Params{{Key: "leadId", Value: strconv.Itoa(int(lead.ID))}}
	c403.Set("firm_id", uint(99))
	c403.Set("user_id", uint(2))
	c403.Set("role", "firm_owner")
	h.RefreshLeadOSINT(c403)
	if w403.Code != http.StatusForbidden {
		t.Fatalf("expected 403 cross-firm RefreshLeadOSINT, got %d", w403.Code)
	}

	// 2. Owner refresh heals stale UNAVAILABLE -> CLEAR with 0 tokens & 0 OpenSanctions calls
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req, _ := http.NewRequest("POST", "/api/compliance/lead/"+strconv.Itoa(int(lead.ID))+"/osint/refresh", nil)
	c.Request = req
	c.Params = gin.Params{{Key: "leadId", Value: strconv.Itoa(int(lead.ID))}}
	c.Set("firm_id", uint(10))
	c.Set("user_id", uint(1))
	c.Set("role", "firm_owner")
	h.RefreshLeadOSINT(c)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on RefreshLeadOSINT, got %d (%s)", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	osRes, _ := resp["osint_result"].(map[string]interface{})
	if osRes["status"] != "CLEAR" || osRes["risk"] != "LOW" {
		t.Fatalf("expected healed osint_result status=CLEAR risk=LOW, got %+v", osRes)
	}
	if atomic.LoadInt32(&osCalls) != 0 {
		t.Errorf("expected 0 OpenSanctions calls during RefreshLeadOSINT, got %d", osCalls)
	}
	var fp models.FirmProfile
	db.Where("user_id = ?", 10).First(&fp)
	if fp.ScreeningTokensBalance != 5 {
		t.Errorf("expected 0 token deduction (balance=5), got %d", fp.ScreeningTokensBalance)
	}
}
