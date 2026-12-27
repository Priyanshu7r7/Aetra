package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"exim-backend/internal/models"

	"gorm.io/datatypes"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestAdvisoryEPingService_CachesAndNeverBlocks(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/hsVersions/getLatestHSVersion":
			_ = json.NewEncoder(w).Encode("HS7")
			return
		case "/hsProducts/getForTreeSelect":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"items": []map[string]interface{}{
					{"id": 45038, "code": "1006"},
					{"id": 45041, "code": "100630"},
				},
			})
			return
		}
		hits.Add(1)
		_ = json.NewEncoder(w).Encode(EPingSearchResult{
			Items: []EPingNotificationItem{
				{
					ID:               "101",
					Area:             "SPS",
					DocumentSymbol:   "G/SPS/N/AUS/599",
					NotifyingMember:  "Australia",
					TitlePlain:       "Updated MRL limits for imported rice grains",
					DescriptionPlain: "Draft quarantine testing update for rice.",
					HsCodeText:       "1006",
					DistributionDate: "2026-11-12",
				},
			},
			TotalCount: 1,
		})
	}))
	defer srv.Close()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.WtoEpingCache{}, &models.ComplianceUpdate{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	client := NewEPingClient()
	client.baseURL = srv.URL
	advSvc := NewAdvisoryEPingServiceWithClient(db, client)

	first := advSvc.GetAdvisories("AU", "100630")
	if len(first) != 1 || first[0].DocumentSymbol != "G/SPS/N/AUS/599" {
		t.Fatalf("expected 1 WTO advisory G/SPS/N/AUS/599, got %+v", first)
	}

	// Second call must hit 24h memory/DB cache without calling WTO server again
	second := advSvc.GetAdvisories("AU", "100630")
	if len(second) != 1 || hits.Load() != 1 {
		t.Fatalf("expected cached response with hits=1, got hits=%d", hits.Load())
	}

	// Fresh service reading same DB must hit wto_eping_caches without HTTP call
	advSvcColdMem := NewAdvisoryEPingServiceWithClient(db, client)
	third := advSvcColdMem.GetAdvisories("AU", "100630")
	if len(third) != 1 || hits.Load() != 1 {
		t.Fatalf("expected DB cache hit with hits=1, got hits=%d", hits.Load())
	}
}

func TestDocWorkspaceService_CustomSlotsAndDismissAdvisory(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.Lead{}, &models.FirmProfile{}, &models.LeadProduct{}, &models.Shipment{}, &models.GeneratedDocument{}, &models.ProductDocument{}, &models.WtoEpingCache{}, &models.ComplianceUpdate{}, &models.ProductArchetype{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	lead := models.Lead{FirmID: 1, UserID: 1, OrganizationName: "Sydney Buyer", BuyerCountry: "AU"}
	db.Create(&lead)
	prod := models.LeadProduct{
		LeadID:             lead.ID,
		ProductName:        "Basmati Rice",
		HsCode:             "100630",
		OriginCountry:      "IN",
		DestinationCountry: "AU",
		Incoterm:           "CIF",
		PaymentMethod:      "Letter of Credit",
		TransportMode:      "Sea",
		EstimatedQty:       100,
		TargetPrice:        1200,
	}
	db.Create(&prod)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(EPingSearchResult{
			Items: []EPingNotificationItem{
				{ID: "9", Area: "SPS", DocumentSymbol: "G/SPS/N/AUS/701", TitlePlain: "Rice Fumigation Update", NotifyingMember: "Australia"},
			},
		})
	}))
	defer srv.Close()

	client := NewEPingClient()
	client.baseURL = srv.URL
	ws := NewDocWorkspaceServiceWithEPing(db, client)

	// Attach buyer-requested Halal cert on demand
	state, err := ws.AddCustomDocumentSlot(prod.ID, "halal_cert", true)
	if err != nil {
		t.Fatalf("AddCustomDocumentSlot error: %v", err)
	}
	foundHalal := false
	for _, pg := range state.MasterPhases {
		for _, c := range pg.Docs {
			if c.Key == "halal_cert" {
				foundHalal = true
				if c.Required {
					t.Errorf("buyer-added custom slot halal_cert must stay Optional (non-blocking)")
				}
			}
		}
	}
	if !foundHalal {
		t.Errorf("expected buyer-added halal_cert to appear in workspace state")
	}

	// Simulate prior uploaded tt_receipt + stale halal_cert / health_cert (e.g. from when deal was UAE Meat before switching to AU Rice LC)
	db.Create(&models.ProductDocument{
		ProductID:  prod.ID,
		DocSlot:    "tt_receipt",
		FileName:   "old-wire-mt103.pdf",
		FilePath:   "uploads/old-wire-mt103.pdf",
		Stage:      2,
		IsVerified: true,
	})
	db.Create(&models.ProductDocument{
		ProductID:  prod.ID,
		DocSlot:    "health_cert",
		FileName:   "old-health.pdf",
		FilePath:   "uploads/old-health.pdf",
		Stage:      3,
		IsVerified: false,
	})
	db.Create(&models.ProductDocument{
		ProductID:  prod.ID,
		DocSlot:    "halal_cert",
		FileName:   "old-halal.pdf",
		FilePath:   "uploads/old-halal.pdf",
		Stage:      3,
		IsVerified: false,
	})
	// Clear custom_doc_slots and ensure stale halal_cert / health_cert / tt_receipt are ALL absent for AU Rice LC!
	db.Model(&prod).Update("custom_doc_slots", "[]")
	stateClean, err := ws.GetWorkspaceDocumentState(prod.ID)
	if err != nil {
		t.Fatalf("GetWorkspaceDocumentState error: %v", err)
	}
	for _, pg := range stateClean.MasterPhases {
		for _, c := range pg.Docs {
			if c.Key == "tt_receipt" || c.Key == "tt_balance_receipt" || c.Key == "halal_cert" || c.Key == "health_cert" {
				t.Errorf("AU Rice LC deal must NEVER surface stale slot %s", c.Key)
			}
		}
	}

	// Dismiss WTO advisory cleanly
	stateAfterDismiss, err := ws.DismissAdvisory(prod.ID, "G/SPS/N/AUS/701", true)
	if err != nil {
		t.Fatalf("DismissAdvisory error: %v", err)
	}
	if len(stateAfterDismiss.DismissedAdvisoryIDs) != 1 || stateAfterDismiss.DismissedAdvisoryIDs[0] != "G/SPS/N/AUS/701" {
		t.Errorf("expected dismissed advisory ID persisted, got %+v", stateAfterDismiss.DismissedAdvisoryIDs)
	}
}

func TestAdvisoryEPingService_DoesNotPoisonDBCacheOnLiveError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream timeout", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.WtoEpingCache{}, &models.ComplianceUpdate{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	client := NewEPingClient()
	client.baseURL = srv.URL
	advSvc := NewAdvisoryEPingServiceWithClient(db, client)

	items := advSvc.GetAdvisories("DE", "848180")
	if len(items) != 0 {
		t.Fatalf("expected 0 items when WTO fails with 503, got %+v", items)
	}

	var count int64
	if err := db.Model(&models.WtoEpingCache{}).Count(&count).Error; err != nil {
		t.Fatalf("count wto_eping_caches: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected wto_eping_caches NOT to be written on HTTP failure, got %d rows", count)
	}
}

func TestAdvisoryEPingService_ResolvesWTOIDsAndRejectsTobaccoMismatch(t *testing.T) {
	var seenHsQueries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/hsVersions/getLatestHSVersion":
			_ = json.NewEncoder(w).Encode("HS7")
		case "/hsProducts/getForTreeSelect":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"items": []map[string]interface{}{
					{
						"id":   45018,
						"code": "10",
						"children": []map[string]interface{}{
							{"id": 45038, "code": "1006"},
							{"id": 45041, "code": "100630"},
						},
					},
					{
						"id":   50543,
						"code": "8431",
						"children": []map[string]interface{}{
							{"id": 50548, "code": "843131"},
							{"id": 50553, "code": "843149"},
						},
					},
				},
			})
		default:
			seenHsQueries = r.URL.Query()["hsCodes"]
			hsReq := strings.Join(seenHsQueries, ",")
			if hsReq == "50553" {
				_ = json.NewEncoder(w).Encode(EPingSearchResult{
					Items: []EPingNotificationItem{
						{
							ID:             "sibling-escalator",
							Area:           "TBT",
							DocumentSymbol: "G/TBT/N/ARE/245",
							TitlePlain:     "UAE Control Scheme for Escalators",
							HsCodeText:     "843131, 842840",
						},
					},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(EPingSearchResult{
				Items: []EPingNotificationItem{
					{
						ID:             "rogue-tobacco",
						Area:           "TBT",
						DocumentSymbol: "G/TBT/N/AUS/156",
						TitlePlain:     "Public Health (Tobacco and Other Products) Bill 2023",
						HsCodeText:     "24",
					},
					{
						ID:             "valid-rice",
						Area:           "SPS",
						DocumentSymbol: "G/SPS/N/AUS/92",
						TitlePlain:     "Proposal P180 Cereals and Rice MRL",
						HsCodeText:     "10",
					},
				},
			})
		}
	}))
	defer srv.Close()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.WtoEpingCache{}, &models.ComplianceUpdate{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	client := NewEPingClient()
	client.baseURL = srv.URL
	advSvc := NewAdvisoryEPingServiceWithClient(db, client)

	items := advSvc.GetAdvisories("AU", "100630")
	if len(seenHsQueries) != 1 || seenHsQueries[0] != "45041" {
		t.Fatalf("expected strictly WTO ID [45041] for 100630, got hsCodes=%v", seenHsQueries)
	}
	if len(items) != 1 || items[0].DocumentSymbol != "G/SPS/N/AUS/92" {
		t.Fatalf("expected strictly valid Cereals/Rice advisory G/SPS/N/AUS/92 and ZERO Tobacco leak, got %+v", items)
	}

	// Sibling 6-digit notice (843131 Escalators) must NEVER leak onto Excavator Parts (843149)
	excavatorItems := advSvc.GetAdvisories("AE", "843149")
	if len(seenHsQueries) != 1 || seenHsQueries[0] != "50553" {
		t.Fatalf("expected strictly WTO ID [50553] for 843149, got hsCodes=%v", seenHsQueries)
	}
	if len(excavatorItems) != 0 {
		t.Fatalf("expected sibling 843131 escalator notice rejected on 843149 deal, got %+v", excavatorItems)
	}
}

func TestAdvisoryEPingService_NonBlockingBudgetAndStaleWhileRevalidate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "azureSearch") {
			time.Sleep(400 * time.Millisecond)
		}
		_ = json.NewEncoder(w).Encode(EPingSearchResult{})
	}))
	defer srv.Close()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.WtoEpingCache{}, &models.ComplianceUpdate{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	client := NewEPingClient()
	client.baseURL = srv.URL
	advSvc := NewAdvisoryEPingServiceWithClient(db, client)

	start := time.Now()
	items, pending := advSvc.GetAdvisoriesNonBlockingWithStatus("US", "151219", 60*time.Millisecond)
	elapsed := time.Since(start)
	if len(items) != 0 {
		t.Fatalf("expected empty fallback on slow cold WTO call, got %+v", items)
	}
	if !pending {
		t.Fatalf("expected pending=true when cold live WTO call exceeds budget")
	}
	if elapsed > 200*time.Millisecond {
		t.Fatalf("expected GetAdvisoriesNonBlocking to return within budget, took %v", elapsed)
	}
	// Once background fetch completes and populates cache, pending must clear.
	deadline := time.Now().Add(1500 * time.Millisecond)
	for {
		_, pendingAfter := advSvc.GetAdvisoriesNonBlockingWithStatus("US", "151219", 60*time.Millisecond)
		if !pendingAfter {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected pending=false once background WTO call finishes warming cache")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestAdvisoryEPingService_LocalUpdateMatchesMultiHSArray(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.WtoEpingCache{}, &models.ComplianceUpdate{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	if err := db.Create(&models.ComplianceUpdate{
		DestinationCountry: "JP",
		Source:             "WTO_EPING",
		HSCodePrefix:       "0205",
		ProposedRuleJSON: datatypes.JSON([]byte(`{
			"document_symbol":"G/SPS/N/JPN/695",
			"title":"Revision of MRLs under Food Sanitation Act",
			"description":"Revised agricultural chemical residue standards.",
			"area":"SPS",
			"hs_code":"0205, 0808"
		}`)),
	}).Error; err != nil {
		t.Fatalf("seed wto update: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "offline", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	client := NewEPingClient()
	client.baseURL = srv.URL
	advSvc := NewAdvisoryEPingServiceWithClient(db, client)

	items := advSvc.GetAdvisories("JP", "080810")
	if len(items) != 1 || items[0].DocumentSymbol != "G/SPS/N/JPN/695" {
		t.Fatalf("expected G/SPS/N/JPN/695 to match HS 080810 from multi-HS payload, got %+v", items)
	}
	if url := resolveWtoNoticeURL("https://docs.wto.org/imrd/directdoc.asp?DDFDocuments/T/G/SPS/NJPN459.doc", "G/SPS/N/JPN/459"); !strings.Contains(url, "https://eping.wto.org/en/Search/Index?documentSymbol=G%2FSPS%2FN%2FJPN%2F459") {
		t.Fatalf("expected legacy directdoc.asp URL rewritten to working ePing portal URL, got %q", url)
	}
}

func TestAdvisoryEPingService_DedupesCaseInsensitiveAndSortsNewestFirst(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.WtoEpingCache{}, &models.ComplianceUpdate{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	if err := db.Create(&models.ComplianceUpdate{
		DestinationCountry: "AE",
		Source:             "WTO_EPING",
		HSCodePrefix:       "0104",
		ProposedRuleJSON: datatypes.JSON([]byte(`{
			"document_symbol":" g/sps/n/are/35 ",
			"title":"Local Serbia quarantine notice",
			"area":"SPS",
			"distribution_date":"2014-07-14",
			"hs_code":"0104"
		}`)),
	}).Error; err != nil {
		t.Fatalf("seed local notice: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"items": [
				{"id":"1","documentSymbol":"G/SPS/N/ARE/35","titlePlain":"Dup Serbia","area":"SPS","distributionDate":"2014-07-14","hsCodes":[{"code":"0104"}]},
				{"id":"2","documentSymbol":"G/SPS/N/ARE/37","titlePlain":"Bosnia notice","area":"SPS","distributionDate":"2014-07-14","hsCodes":[{"code":"0104"}]},
				{"id":"3","documentSymbol":"G/SPS/N/ARE/69","titlePlain":"General decree","area":"SPS","distributionDate":"2015-11-10","hsCodes":[{"code":"0104"}]},
				{"id":"4","documentSymbol":"G/SPS/N/ARE/149","titlePlain":"South Africa ban","area":"SPS","distributionDate":"2018-06-05","hsCodes":[{"code":"0104"}]},
				{"id":"5","documentSymbol":"G/SPS/N/ARE/38","titlePlain":"Moldova notice","area":"SPS","distributionDate":"2014-07-14","hsCodes":[{"code":"0104"}]},
				{"id":"6","documentSymbol":"G/SPS/N/ARE/40","titlePlain":"Mexico notice","area":"SPS","distributionDate":"2014-07-14","hsCodes":[{"code":"0104"}]},
				{"id":"7","documentSymbol":"G/SPS/N/ARE/220","titlePlain":"Newest 2024 notice","area":"SPS","distributionDate":"2024-03-01","hsCodes":[{"code":"0104"}]},
				{"id":"8","documentSymbol":"G/SPS/N/ARE/99","titlePlain":"Undated notice","area":"SPS","distributionDate":"","hsCodes":[{"code":"0104"}]}
			]
		}`))
	}))
	defer srv.Close()

	client := NewEPingClient()
	client.baseURL = srv.URL
	advSvc := NewAdvisoryEPingServiceWithClient(db, client)

	items := advSvc.GetAdvisories("AE", "0104")
	if len(items) != 6 {
		t.Fatalf("expected 6 capped unique advisories, got %d: %+v", len(items), items)
	}
	wantOrder := []string{
		"G/SPS/N/ARE/220",
		"G/SPS/N/ARE/149",
		"G/SPS/N/ARE/69",
		"G/SPS/N/ARE/40",
		"G/SPS/N/ARE/38",
		"G/SPS/N/ARE/37",
	}
	for i, want := range wantOrder {
		if items[i].DocumentSymbol != want {
			t.Fatalf("index %d: expected %s, got %s (full: %+v)", i, want, items[i].DocumentSymbol, items)
		}
	}
}
