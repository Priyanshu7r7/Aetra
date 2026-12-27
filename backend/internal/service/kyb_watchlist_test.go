package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupKybServiceTestDB(t testing.TB) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open failed: %v", err)
	}
	if err := db.AutoMigrate(
		&models.User{},
		&models.FirmProfile{},
		&models.Lead{},
		&models.LeadProduct{},
		&models.DealCosts{},
		&models.DealActivity{},
		&models.DealCommitment{},
		&models.PlatformHistory{},
		&models.SCO{},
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

func TestKybIdentityService_EmailMxAndEddTiering(t *testing.T) {
	svc := NewKybIdentityServiceWithLookup(func(ctx context.Context, domain string) ([]string, error) {
		switch domain {
		case "alphagrain.com":
			return []string{"aspmx.l.google.com"}, nil
		case "dead-typo-domain.invalid":
			return nil, fmt.Errorf("no such host")
		default:
			return nil, fmt.Errorf("lookup failed")
		}
	})

	// 1. Clean corporate buyer with verified MX + $120k Sight L/C deal -> STANDARD, ProofsRequired=false
	cleanLead := models.Lead{
		ID:           1,
		Email:        "r.chen@alphagrain.com",
		TaxID:        "DE123456789",
		BuyerAddress: "12 Harbor Way, Hamburg",
		BuyerCountry: "Germany",
		MobileNo:     "+4940123456",
	}
	sightDeals := []models.LeadProduct{{
		TargetPrice:   1200,
		EstimatedQty:  100, // $120,000
		PaymentMethod: "L/C",
		PaymentTenor:  "At Sight",
	}}
	res := svc.EvaluateContactKYB(cleanLead, sightDeals, nil, nil, true)
	if res.EmailCheck.Status != "VERIFIED" {
		t.Fatalf("expected VERIFIED MX, got %q", res.EmailCheck.Status)
	}
	if res.KybTier != "STANDARD" || res.ProofsRequired {
		t.Fatalf("expected STANDARD tier and ProofsRequired=false for $120k Sight L/C, got tier=%q proofs=%v (reasons=%v)", res.KybTier, res.ProofsRequired, res.TierReasons)
	}
	if res.Ubo.Status != "UNVERIFIED" {
		t.Fatalf("expected UNVERIFIED UBO without uploaded proof, got %q", res.Ubo.Status)
	}
	if res.TaxValidation.FormatStatus != "VALID_FORMAT" {
		t.Fatalf("expected VALID_FORMAT for DE VAT DE123456789, got %q (%s)", res.TaxValidation.FormatStatus, res.TaxValidation.FormatNote)
	}

	// 1c. Invalid UAE TRN format caught cleanly without asking for certificate PDF
	badUae := cleanLead
	badUae.BuyerCountry = "AE"
	badUae.TaxID = "12345"
	badUaeRes := svc.EvaluateContactKYB(badUae, nil, nil, nil, true)
	if badUaeRes.TaxValidation.FormatStatus != "INVALID_FORMAT" {
		t.Fatalf("expected INVALID_FORMAT for fake UAE TRN, got %q", badUaeRes.TaxValidation.FormatStatus)
	}

	// Valid UAE TRN (15 digits starting with 100)
	goodUae := badUae
	goodUae.TaxID = "100234567800003"
	if gRes := svc.EvaluateContactKYB(goodUae, nil, nil, nil, true); gRes.TaxValidation.FormatStatus != "VALID_FORMAT" {
		t.Fatalf("expected VALID_FORMAT for 100234567800003, got %q", gRes.TaxValidation.FormatStatus)
	}

	// 1b. Letter of Credit or Deal payment terms on a deal must NOT falsely trigger Contact EDD
	lcDeals := []models.LeadProduct{{
		TargetPrice:   1000,
		EstimatedQty:  50,
		PaymentMethod: "Letter of Credit",
		PaymentTenor:  "At Sight",
	}}
	lcRes := svc.EvaluateContactKYB(cleanLead, lcDeals, nil, nil, true)
	if lcRes.KybTier != "STANDARD" || lcRes.ProofsRequired {
		t.Fatalf("expected STANDARD + ProofsRequired=false when deal uses Letter of Credit, got tier=%q proofs=%v (reasons=%v)", lcRes.KybTier, lcRes.ProofsRequired, lcRes.TierReasons)
	}

	// 2. Gmail webmail or AE transit hub or missing TaxID -> EDD
	gmailLead := cleanLead
	gmailLead.Email = "robert.chen99@gmail.com"
	gmailLead.TaxID = ""
	gmailLead.BuyerCountry = "United Arab Emirates"
	eddRes := svc.EvaluateContactKYB(gmailLead, nil, nil, nil, true)
	if eddRes.EmailCheck.Status != "FREE_WEBMAIL" {
		t.Fatalf("expected FREE_WEBMAIL, got %q", eddRes.EmailCheck.Status)
	}
	if eddRes.KybTier != "EDD" || eddRes.CountryRisk != "HIGH_RISK_TRANSIT" {
		t.Fatalf("expected EDD + HIGH_RISK_TRANSIT for AE, got tier=%q risk=%q", eddRes.KybTier, eddRes.CountryRisk)
	}

	// 3. Dead domain -> INVALID_DOMAIN
	deadLead := cleanLead
	deadLead.Email = "buyer@dead-typo-domain.invalid"
	deadRes := svc.EvaluateContactKYB(deadLead, nil, nil, nil, true)
	if deadRes.EmailCheck.Status != "INVALID_DOMAIN" {
		t.Fatalf("expected INVALID_DOMAIN, got %q", deadRes.EmailCheck.Status)
	}

	// 4. Verified UBO proof -> Ubo.Status == DECLARED_VERIFIED
	now := time.Now()
	future := now.Add(180 * 24 * time.Hour)
	docs := []models.LeadKybDocument{{
		ID:         77,
		DocType:    "ubo_declaration",
		IsVerified: true,
		VerifiedAt: &now,
		ExpiresAt:  &future,
	}}
	uboRes := svc.EvaluateContactKYB(cleanLead, nil, docs, nil, true)
	if uboRes.Ubo.Status != "DECLARED_VERIFIED" {
		t.Fatalf("expected DECLARED_VERIFIED, got %q", uboRes.Ubo.Status)
	}
}

func TestScreenEntity_FalsePositiveSuppressionAndFailClosed(t *testing.T) {
	t.Setenv("USE_SIMULATOR", "false")

	// Server 1: returns low-score Person hit in RU while buyer is in US (suppressed), and 401 for error check
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload OSMatchRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		name := ""
		schema := ""
		if q, ok := payload.Queries["q1"]; ok {
			if len(q.Properties.Name) > 0 {
				name = q.Properties.Name[0]
			}
			schema = q.Schema
		}

		if name == "API Error Corp" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"detail":"Invalid API key"}`))
			return
		}

		resp := OSMatchResponse{Responses: map[string]OSQueryResponse{"q1": {Results: []OSMatchResult{}}}}
		if schema == "Person" && name == "Robert Chen" {
			// Score 0.72 in CN vs buyer US -> should be suppressed as noise
			resp.Responses["q1"] = OSQueryResponse{Results: []OSMatchResult{{
				ID:       "p-noise",
				Caption:  "Robert Chen",
				Schema:   "Person",
				Score:    0.72,
				Datasets: []string{"us_ofac_sdn"},
				Properties: OSResultProperties{
					Country: []string{"cn"},
					Topics:  []string{"sanction"},
				},
			}}}
		} else if schema == "Person" && name == "Ivan Petrov" {
			// Score 0.72 in RU matching RU -> should trigger POSSIBLE
			resp.Responses["q1"] = OSQueryResponse{Results: []OSMatchResult{{
				ID:       "p-match",
				Caption:  "Ivan Petrov",
				Schema:   "Person",
				Score:    0.72,
				Datasets: []string{"us_ofac_sdn"},
				Properties: OSResultProperties{
					Country: []string{"ru"},
					Topics:  []string{"sanction"},
				},
			}}}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	client := &OpenSanctionsClient{
		BaseURL:    srv.URL,
		APIKey:     "test-key",
		HTTPClient: srv.Client(),
	}

	// Person noise in different country suppressed at 0.72 -> CLEAR
	r1, err := ScreenEntity(client, "Robert Chen", "PERSON", "United States")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r1.Result != "CLEAR" {
		t.Errorf("expected suppressed surname hit to be CLEAR, got %q", r1.Result)
	}

	// Person in matching country at 0.72 -> POSSIBLE
	r2, err := ScreenEntity(client, "Ivan Petrov", "PERSON", "Russia")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r2.Result != "POSSIBLE" {
		t.Errorf("expected same-country 0.72 hit to be POSSIBLE, got %q", r2.Result)
	}

	// Fail-closed on 401 -> Result == ERROR, EngineMode == API_ERROR
	rErr, err := ScreenEntity(client, "API Error Corp", "BUYER", "US")
	if err == nil {
		t.Fatalf("expected error on 401 response")
	}
	if rErr.Result != "ERROR" || rErr.EngineMode != EngineModeAPIError {
		t.Errorf("expected fail-closed Result=ERROR EngineMode=API_ERROR, got Result=%q Mode=%q", rErr.Result, rErr.EngineMode)
	}
}

func TestSanctionsRescan_ScreensOrgAndPersonAcrossAllActiveStages(t *testing.T) {
	t.Setenv("USE_SIMULATOR", "false")
	db := setupKybServiceTestDB(t)

	// Seed local official watchlists so mid-flight cron uses FREE local lists & burns 0 OpenSanctions credits.
	now := time.Now()
	db.Create(&models.WatchlistEntity{
		Source:         SourceOFAC,
		ExternalID:     "sdn-volga-org",
		Schema:         "Company",
		PrimaryName:    "Volga Grain LLC",
		NormalizedName: normalizeWatchlistText("Volga Grain LLC"),
		AliasesJSON:    `[]`,
		CountriesJSON:  `["ru"]`,
		ProgramsJSON:   `["RUSSIA-EO14024"]`,
		RegNumbersJSON: `[]`,
		SyncedAt:       now,
	})
	db.Create(&models.WatchlistEntity{
		Source:         SourceOFAC,
		ExternalID:     "sdn-volga-person",
		Schema:         "Person",
		PrimaryName:    "Sergei Volkov",
		NormalizedName: normalizeWatchlistText("Sergei Volkov"),
		AliasesJSON:    `[]`,
		CountriesJSON:  `["ru"]`,
		ProgramsJSON:   `["RUSSIA-EO14024"]`,
		RegNumbersJSON: `[]`,
		SyncedAt:       now,
	})
	wlSvc := NewWatchlistSyncService(db)
	wlSvc.LoadFromDB()

	var externalAPICalls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&externalAPICalls, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	osClient := &OpenSanctionsClient{BaseURL: srv.URL, APIKey: "k", HTTPClient: srv.Client()}
	osClient.SetLocalWatchlists(wlSvc)

	lead := models.Lead{
		FirmID:           1,
		UserID:           1,
		OrganizationName: "Volga Grain LLC",
		ContactName:      "Sergei Volkov",
		BuyerCountry:     "Russia",
		MobileNo:         "+79990001122",
		Status:           "verified",
		SanctionsStatus:  "CLEAR",
	}
	db.Create(&lead)

	// Pipeline stage 1 (early RFQ) — previously missed by `pipeline_stage > 3` bug!
	deal := models.LeadProduct{
		LeadID:                  lead.ID,
		ProductName:             "Barley",
		DestinationCountry:      "RU",
		PipelineStage:           1,
		OverallComplianceStatus: "CLEAR",
	}
	db.Create(&deal)

	// Seed previous CLEAR logs for both BUYER and PERSON
	_, _ = SaveScreeningResult(db, ScreeningResult{EntityName: lead.OrganizationName, EntityType: "BUYER", Result: "CLEAR"}, nil, &lead.ID, nil, "MANUAL")
	_, _ = SaveScreeningResult(db, ScreeningResult{EntityName: lead.ContactName, EntityType: "PERSON", Result: "CLEAR"}, nil, &lead.ID, nil, "MANUAL")

	leadSvc := NewLeadService(repository.NewLeadRepository(db), nil, nil, nil, osClient, nil, nil, nil, nil)
	RunMidFlightRescan(leadSvc, osClient)

	if got := atomic.LoadInt32(&externalAPICalls); got != 0 {
		t.Errorf("expected 0 OpenSanctions API calls during cron rescan, got %d", got)
	}

	var personLog models.SanctionsScreeningLog
	db.Where("lead_id = ? AND entity_type = 'PERSON' AND is_latest = true", lead.ID).First(&personLog)
	if personLog.Result != "MATCH" || personLog.EngineMode != EngineModeGovLists {
		t.Errorf("expected PERSON Serge Volkov MATCH via LIVE_GOV_WATCHLISTS, got Result=%q Mode=%q", personLog.Result, personLog.EngineMode)
	}

	db.First(&lead, lead.ID)
	db.First(&deal, deal.ID)
	if lead.SanctionsStatus != "MATCH" || lead.Status != "potential" {
		t.Errorf("expected rescan worsening lead to sanctions_status=MATCH & status=potential, got %q/%q", lead.SanctionsStatus, lead.Status)
	}
	if deal.OverallComplianceStatus != "MATCH" {
		t.Errorf("expected stage-1 deal escalated to MATCH, got %q", deal.OverallComplianceStatus)
	}
}

func TestUpdateLeadDetails_DoesNotTouchImmutableDealActivities(t *testing.T) {
	db := setupKybServiceTestDB(t)
	lead := models.Lead{
		FirmID:           1,
		UserID:           1,
		OrganizationName: "Alpha Grain Exporters Llc",
		ContactName:      "Robert Chen",
		MobileNo:         "+15550199234",
		BuyerCountry:     "United States",
		TaxID:            "89856854897564",
	}
	db.Create(&lead)

	deal := models.LeadProduct{
		LeadID:        lead.ID,
		ProductName:   "Rice",
		PipelineStage: 1,
	}
	db.Create(&deal)

	// Insert an immutable COMPLIANCE_AUDIT row on the deal
	db.Create(&models.DealActivity{
		ProductID:  deal.ID,
		SeqNo:      1,
		EventClass: models.EventClassComplianceAudit,
		Visibility: models.VisibilityComplianceLocked,
		Platform:   "System Audit",
		Summary:    "Initial compliance audit row",
		EventHash:  "hash_abc",
	})

	repo := repository.NewLeadRepository(db)
	svc := NewLeadService(repo, nil, nil, nil, nil, nil, nil, nil, nil)

	newTax := "12-3456789"
	newReg := "DE-998877"
	updated, err := svc.UpdateLeadDetails(1, lead.ID, nil, nil, nil, nil, nil, nil, nil, nil, nil, &newTax, &newReg)
	if err != nil {
		t.Fatalf("UpdateLeadDetails failed: %v", err)
	}
	if updated.TaxID != newTax || updated.RegistrationNumber != newReg {
		t.Fatalf("expected tax=%q reg=%q, got tax=%q reg=%q", newTax, newReg, updated.TaxID, updated.RegistrationNumber)
	}
}

func TestHybridWatchlistFallback_GovListsOn401AndExactMatches(t *testing.T) {
	t.Setenv("USE_SIMULATOR", "false")
	db := setupKybServiceTestDB(t)

	now := time.Now()
	db.Create(&models.WatchlistEntity{
		Source:         SourceOFAC,
		ExternalID:     "306",
		Schema:         "Company",
		PrimaryName:    "BANCO NACIONAL DE CUBA",
		NormalizedName: normalizeWatchlistText("BANCO NACIONAL DE CUBA"),
		AliasesJSON:    `["NATIONAL BANK OF CUBA"]`,
		CountriesJSON:  `["ch","cu"]`,
		ProgramsJSON:   `["CUBA"]`,
		RegNumbersJSON: `["CU99887766"]`,
		SyncedAt:       now,
	})
	db.Create(&models.WatchlistEntity{
		Source:         SourceUK,
		ExternalID:     "RUS999",
		Schema:         "Person",
		PrimaryName:    "SERGEI VOLKOV",
		NormalizedName: normalizeWatchlistText("SERGEI VOLKOV"),
		AliasesJSON:    `[]`,
		CountriesJSON:  `["ru"]`,
		ProgramsJSON:   `["Russia"]`,
		RegNumbersJSON: `[]`,
		SyncedAt:       now,
	})

	ws := NewWatchlistSyncService(db)
	if count, err := ws.LoadFromDB(); err != nil || count != 2 {
		t.Fatalf("expected 2 loaded watchlist entries, got %d (err=%v)", count, err)
	}

	// OpenSanctions server returning 401 -> automatic fallback to LIVE_GOV_WATCHLISTS
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"detail":"Invalid API key"}`))
	}))
	defer srv.Close()

	client := &OpenSanctionsClient{
		BaseURL:    srv.URL,
		APIKey:     "expired-key",
		HTTPClient: srv.Client(),
	}
	client.SetLocalWatchlists(ws)

	// 1. Clean buyer -> CLEAR with EngineModeGovLists (NOT 401 API Error!)
	cleanRes, err := ScreenEntityWithIdentifiers(client, "Alpha Grain Exporters LLC", "BUYER", "United States", "89856854897564", "")
	if err != nil {
		t.Fatalf("expected clean fallback without error, got %v", err)
	}
	if cleanRes.Result != "CLEAR" || cleanRes.EngineMode != EngineModeGovLists {
		t.Fatalf("expected Result=CLEAR EngineMode=LIVE_GOV_WATCHLISTS, got Result=%q Mode=%q", cleanRes.Result, cleanRes.EngineMode)
	}

	// 2. Sanctioned company by alias -> MATCH from us_ofac_sdn
	hitRes, err := ScreenEntity(client, "National Bank of Cuba", "BUYER", "Cuba")
	if err != nil {
		t.Fatalf("unexpected error screening alias hit: %v", err)
	}
	if hitRes.Result != "MATCH" || hitRes.EngineMode != EngineModeGovLists || len(hitRes.MatchedDatasets) == 0 || hitRes.MatchedDatasets[0] != SourceOFAC {
		t.Fatalf("expected MATCH from us_ofac_sdn, got %+v", hitRes)
	}

	// 3. Exact Tax/Reg number match even under slightly different spelling -> MATCH (>= 0.98)
	regHit, err := ScreenEntityWithIdentifiers(client, "BNC Trading", "BUYER", "CU", "CU99887766", "")
	if err != nil {
		t.Fatalf("unexpected error screening reg number hit: %v", err)
	}
	if regHit.Result != "MATCH" {
		t.Fatalf("expected reg number match to produce MATCH, got %+v", regHit)
	}

	// 4. Clean person -> CLEAR (does not false-match unrelated entities)
	personClear, err := ScreenEntity(client, "Robert Chen", "PERSON", "United States")
	if err != nil {
		t.Fatalf("unexpected error screening person: %v", err)
	}
	if personClear.Result != "CLEAR" || personClear.EngineMode != EngineModeGovLists {
		t.Fatalf("expected Robert Chen CLEAR in LIVE_GOV_WATCHLISTS, got %+v", personClear)
	}
}

func TestValidateBuyerTaxAndRegNumbers_USOpenCorporatesURL(t *testing.T) {
	lead := models.Lead{
		OrganizationName: "Alpha Grain Exporters Llc",
		BuyerCountry:     "United States",
		TaxID:            "790305589",
	}
	res := validateBuyerTaxAndRegNumbers(lead, "US")
	wantURL := "https://opencorporates.com/companies?q=Alpha+Grain+Exporters+Llc"
	if res.RegistryURL != wantURL {
		t.Fatalf("expected US OpenCorporates search URL %q, got %q", wantURL, res.RegistryURL)
	}
	if res.FormatStatus != "VALID_FORMAT" {
		t.Fatalf("expected VALID_FORMAT for 9-digit US EIN, got %q", res.FormatStatus)
	}

	inLead := models.Lead{
		OrganizationName: "Acme Corp Ltd",
		BuyerCountry:     "India",
		TaxID:            "27AAPFU0939F1ZV",
	}
	inRes := validateBuyerTaxAndRegNumbers(inLead, "IN")
	wantInURL := "https://services.gst.gov.in/services/searchtp"
	if inRes.RegistryURL != wantInURL || inRes.RegistryName != "GST Taxpayer Registry" || inRes.TaxLabel != "India GSTIN" || inRes.FormatStatus != "VALID_FORMAT" {
		t.Fatalf("unexpected India GSTIN validation result: %+v", inRes)
	}

	inBadIec := models.Lead{
		OrganizationName: "Acme Corp Ltd",
		BuyerCountry:     "India",
		TaxID:            "AAPFU0939F",
	}
	inBadRes := validateBuyerTaxAndRegNumbers(inBadIec, "IN")
	if inBadRes.FormatStatus != "INVALID_FORMAT" {
		t.Fatalf("expected 10-char PAN/IEC to fail GSTIN-only check, got %q", inBadRes.FormatStatus)
	}

	// Global countries coverage across every region
	globalCases := []struct {
		country       string
		taxID         string
		wantISO       string
		wantLabel     string
		wantStatus    string
		wantURLSubstr string
	}{
		{"Australia", "51824753556", "AU", "Australia ABN / GST", "VALID_FORMAT", "abr.business.gov.au"},
		{"Germany", "DE123456789", "DE", "Germany USt-IdNr (VAT)", "VALID_FORMAT", "ec.europa.eu/taxation_customs/vies"},
		{"United Kingdom", "GB123456789", "GB", "UK VAT / EORI No", "VALID_FORMAT", "find-and-update.company-information.service.gov.uk"},
		{"Brazil", "12.345.678/0001-95", "BR", "Brazil CNPJ", "VALID_FORMAT", "opencorporates.com/companies?q="},
		{"Kenya", "P051234567Z", "KE", "Kenya KRA PIN", "VALID_FORMAT", "opencorporates.com/companies?q="},
		{"Switzerland", "CHE-123.456.789", "CH", "Switzerland UID / VAT", "VALID_FORMAT", "zefix.ch"},
		{"Japan", "T1234567890123", "JP", "Japan Corporate / JCT No", "VALID_FORMAT", "houjin-bangou.nta.go.jp"},
		{"Bolivia", "1020304050", "BO", "Bolivia NIT", "RECORDED", "opencorporates.com/companies?q="},
		{"Zambia", "1001234567", "ZM", "Zambia TPIN", "RECORDED", "opencorporates.com/companies?q="},
	}
	for _, tc := range globalCases {
		iso := normalizeCountryISO2(tc.country)
		if iso != tc.wantISO {
			t.Fatalf("country %q normalized to %q, want %q", tc.country, iso, tc.wantISO)
		}
		got := validateBuyerTaxAndRegNumbers(models.Lead{OrganizationName: "Global Buyer Ltd", TaxID: tc.taxID}, iso)
		if got.TaxLabel != tc.wantLabel || got.FormatStatus != tc.wantStatus || got.TaxPlaceholder == "" || got.RegistryURL == "" {
			t.Fatalf("country %s mismatch: %+v", tc.wantISO, got)
		}
		if !strings.Contains(got.RegistryURL, tc.wantURLSubstr) {
			t.Fatalf("country %s RegistryURL=%q missing %q", tc.wantISO, got.RegistryURL, tc.wantURLSubstr)
		}
	}
}

func TestAllCountryKybSpecs_PlaceholdersAndRegistryURLs(t *testing.T) {
	// 1. Every detailed country placeholder must pass its own regex validator
	for iso, spec := range detailedCountrySpecs {
		example := strings.TrimSpace(strings.TrimPrefix(spec.TaxPlaceholder, "e.g. "))
		got := validateBuyerTaxAndRegNumbers(models.Lead{
			OrganizationName: "Global Trade Corp",
			TaxID:            example,
		}, iso)
		if got.FormatStatus != "VALID_FORMAT" {
			t.Fatalf("detailed country %s placeholder %q failed own validator: status=%s note=%s", iso, example, got.FormatStatus, got.FormatNote)
		}
		if got.RegistryURL == "" || got.RegistryName == "" || got.RegPlaceholder == "" {
			t.Fatalf("detailed country %s missing registry/placeholder fields: %+v", iso, got)
		}
	}

	// 2. Every EU country must validate EU VAT and point to VIES VAT validator
	if len(euCountryVatNames) != 27 {
		t.Fatalf("expected 27 EU countries, got %d", len(euCountryVatNames))
	}
	for iso := range euCountryVatNames {
		prefix := iso
		if iso == "GR" {
			prefix = "EL"
		}
		got := validateBuyerTaxAndRegNumbers(models.Lead{
			OrganizationName: "Euro Buyer GmbH",
			TaxID:            prefix + "123456789",
		}, iso)
		if got.FormatStatus != "VALID_FORMAT" || !strings.Contains(got.RegistryURL, "vies/#/vat-validation") {
			t.Fatalf("EU country %s failed: %+v", iso, got)
		}
	}
	if badEU := validateBuyerTaxAndRegNumbers(models.Lead{TaxID: "US123456789"}, "DE"); badEU.FormatStatus != "INVALID_FORMAT" {
		t.Fatalf("expected US prefix to fail German EU VAT check, got %+v", badEU)
	}
	if dotBE := validateBuyerTaxAndRegNumbers(models.Lead{TaxID: "BE 0123.456.789"}, "BE"); dotBE.FormatStatus != "VALID_FORMAT" {
		t.Fatalf("expected dotted Belgian VAT to pass, got %+v", dotBE)
	}
	if dotCL := validateBuyerTaxAndRegNumbers(models.Lead{TaxID: "76.123.456-K"}, "CL"); dotCL.FormatStatus != "VALID_FORMAT" {
		t.Fatalf("expected dotted Chilean RUT to pass, got %+v", dotCL)
	}

	// 3. Every remaining ISO-3166 country in globalCountryTaxLabels must record IDs and build a valid OpenCorporates search link
	for iso := range globalCountryTaxLabels {
		got := validateBuyerTaxAndRegNumbers(models.Lead{
			OrganizationName: "World Importer Co",
			TaxID:            "TAX1234567",
		}, iso)
		if got.FormatStatus != "RECORDED" || got.TaxLabel == "" || got.TaxPlaceholder == "" || !strings.Contains(got.RegistryURL, "opencorporates.com/companies?q=") {
			t.Fatalf("global country %s failed: %+v", iso, got)
		}
	}

	// 4. Verify tricky names from TRADE_COUNTRIES normalize cleanly
	aliases := map[string]string{
		"DR Congo":                 "CD",
		"Saint Vincent":            "VC",
		"Sao Tome and Principe":    "ST",
		"Vatican City":             "VA",
		"United States of America": "US",
		"Other":                    "OTHER",
	}
	for raw, want := range aliases {
		if got := normalizeCountryISO2(raw); got != want {
			t.Fatalf("normalizeCountryISO2(%q) = %q, want %q", raw, got, want)
		}
	}
}
