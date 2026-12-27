package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"exim-backend/internal/models"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestPhase4_ParseUSTradeCSLJSON_SkipsSDNAndKeepsNonSDN(t *testing.T) {
	payload := `{
		"results": [
			{
				"id": "sdn-1",
				"source": "Specially Designated Nationals (SDN) - Treasury Department",
				"type": "Entity",
				"name": "Duplicate SDN Corp",
				"addresses": [{"country": "IR"}]
			},
			{
				"id": "el-1",
				"source": "Entity List (EL) - Bureau of Industry and Security",
				"name": "TechStar Components",
				"alt_names": ["TechStar Ltd"],
				"addresses": [{"country": "CN"}, {"country": "invalid city"}],
				"ids": [
					{"type": "Unified Social Credit Code (USCC)", "number": "91440300MA5F12345X"},
					{"type": "Website", "number": "https://example.com"}
				],
				"remarks": "Export ban dual-use electronics"
			},
			{
				"id": "cmic-1",
				"source": "Non-SDN Chinese Military-Industrial Complex Companies List (CMIC) - Treasury Department",
				"type": "Entity",
				"name": "CMIC Kept Corp",
				"addresses": [{"country": "China"}],
				"ids": [
					{"type": "SWIFT/BIC", "number": "CKLBCNBJ"},
					{"type": "LEI", "number": "5493001KJTIIGC8Y1R12"}
				]
			}
		]
	}`

	rows, err := parseUSTradeCSLJSON([]byte(payload), time.Now())
	if err != nil {
		t.Fatalf("parseUSTradeCSLJSON: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows (SDN skipped, Non-SDN CMIC kept), got %d: %+v", len(rows), rows)
	}
	if rows[0].PrimaryName != "TechStar Components" || rows[0].CountriesJSON != `["cn"]` {
		t.Fatalf("unexpected Entity List row: %+v", rows[0])
	}
	if strings.Contains(rows[0].RegNumbersJSON, "example.com") {
		t.Fatalf("expected Website noise filtered out of reg_numbers_json: %s", rows[0].RegNumbersJSON)
	}
	if rows[1].PrimaryName != "CMIC Kept Corp" || rows[1].CountriesJSON != `["cn"]` {
		t.Fatalf("unexpected CMIC row: %+v", rows[1])
	}
	if !strings.Contains(rows[1].RegNumbersJSON, "SWIFT CKLBCNBJ") || !strings.Contains(rows[1].RegNumbersJSON, "LEI 5493001KJTIIGC8Y1R12") {
		t.Fatalf("expected structured SWIFT & LEI preserved: %s", rows[1].RegNumbersJSON)
	}
}

func TestPhase4_ExactCorpIDMatchingCrossCountryHardMatch(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:p4corpid?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.WatchlistEntity{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	now := time.Now()
	row := models.WatchlistEntity{
		Source:         SourceEU,
		ExternalID:     "eu-corp-1",
		Schema:         "Company",
		PrimaryName:    "ABC Defense Plant",
		NormalizedName: normalizeWatchlistText("ABC Defense Plant"),
		AliasesJSON:    "[]",
		CountriesJSON:  `["ru"]`,
		ProgramsJSON:   `["UKR"]`,
		RegNumbersJSON: `["LEI 5493001KJTIIGC8Y1R12"]`,
		Remarks:        "Russia INN - 3801002781; OGRN: 1023800000124",
		SyncedAt:       now,
	}
	if err := db.Create(&row).Error; err != nil {
		t.Fatalf("seed row: %v", err)
	}

	svc := NewWatchlistSyncService(db)
	if _, err := svc.LoadFromDB(); err != nil {
		t.Fatalf("LoadFromDB: %v", err)
	}
	osClient := NewOpenSanctionsClient()
	osClient.SetLocalWatchlists(svc)

	for _, tc := range []struct {
		name string
		tax  string
		reg  string
		want string
	}{
		{"INN", "3801002781", "", "ID 3801002781"},
		{"OGRN", "", "1023800000124", "ID 1023800000124"},
		{"LEI", "", "5493001KJTIIGC8Y1R12", "ID 5493001KJTIIGC8Y1R12"},
	} {
		res, err := ScreenEntityWithIdentifiersLocalOnly(osClient, "Sunrise Trading LLC", "BUYER", "AE", tc.tax, tc.reg)
		if err != nil {
			t.Fatalf("%s screen err: %v", tc.name, err)
		}
		if res.Result != "MATCH" || res.TriggeredAlias != tc.want {
			t.Fatalf("%s: expected hard MATCH with TriggeredAlias=%q on renamed buyer in AE, got %+v", tc.name, tc.want, res)
		}
	}
}

func TestPhase4_OFAC50AggregatesSplitOwnership(t *testing.T) {
	entities := map[string]OSEntityResponse{}
	makeEnt := func(id, name string, topics []string, links [][2]string) OSEntityResponse {
		var e OSEntityResponse
		e.ID = id
		e.Schema = "Company"
		e.Properties.Name = []string{name}
		e.Properties.Topics = topics
		for _, lk := range links {
			var ol OSOwnershipLink
			ol.Schema = "Ownership"
			ol.Properties.Owner = []string{lk[0]}
			ol.Properties.Percentage = []string{lk[1]}
			e.Properties.Ownership = append(e.Properties.Ownership, ol)
		}
		return e
	}

	entities["buyer-55"] = makeEnt("buyer-55", "Split Co", nil, [][2]string{{"owner-a", "30%"}, {"owner-b", "25%"}})
	entities["buyer-40"] = makeEnt("buyer-40", "Safe Co", nil, [][2]string{{"owner-a", "20%"}, {"owner-b", "20%"}})
	entities["owner-a"] = makeEnt("owner-a", "Sanctioned A", []string{"sanction"}, nil)
	entities["owner-b"] = makeEnt("owner-b", "Sanctioned B", []string{"sanction"}, nil)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/entities/")
		ent, ok := entities[id]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(ent)
	}))
	defer srv.Close()

	client := &OpenSanctionsClient{
		BaseURL:    srv.URL,
		APIKey:     "test",
		HTTPClient: srv.Client(),
	}

	// 30% + 25% = 55% => MUST be OFAC50_MATCH!
	found, ownerName, pct, _ := TraverseOwnership(client, "buyer-55", "Split Co", 1, map[string]bool{}, 1, nil)
	if !found || pct != 55.0 || !strings.Contains(ownerName, "Sanctioned A") || !strings.Contains(ownerName, "Sanctioned B") {
		t.Fatalf("expected aggregated 55%% OFAC50 match, got found=%v owner=%q pct=%v", found, ownerName, pct)
	}

	// 20% + 20% = 40% => MUST stay clear!
	found, _, pct, _ = TraverseOwnership(client, "buyer-40", "Safe Co", 1, map[string]bool{}, 2, nil)
	if found {
		t.Fatalf("expected 40%% combined ownership to stay clear, got found=true pct=%v", pct)
	}
}

func TestPhase4_EUReverseINNOGRNAndUSCCAndExpiredOSFilter(t *testing.T) {
	cids := extractCorpIDTokens(
		`["0541021512 (other-Other identification number) (INN/TIN)","1020502633601 (other-Other identification number) (on 2002-12-27)(BIN/OGRN)","USCC 91440300MA5F12345X"]`,
	)
	got := map[string]bool{}
	for _, id := range cids {
		got[id] = true
	}
	for _, want := range []string{"0541021512", "1020502633601", "91440300MA5F12345X"} {
		if !got[want] {
			t.Fatalf("expected corporate ID %s extracted, got %v", want, cids)
		}
	}

	var props OSMatchQueryProps
	populateCorpIDQueryProps(&props, "3801002781", "5493001KJTIIGC8Y1R12")
	if len(props.InnCode) != 1 || props.InnCode[0] != "3801002781" || len(props.LeiCode) != 1 || props.LeiCode[0] != "5493001KJTIIGC8Y1R12" {
		t.Fatalf("expected INN and LEI populated in OSMatchQueryProps, got %+v", props)
	}
	var numericProps OSMatchQueryProps
	populateCorpIDQueryProps(&numericProps, "1234US01", "")
	if len(numericProps.SwiftBic) != 0 {
		t.Fatalf("expected numeric-prefix Tax ID '1234US01' NOT classified as SwiftBic, got %+v", numericProps.SwiftBic)
	}

	now := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	filtered := filterExpiredOSMatches([]OSMatchResult{
		{ID: "exp-date", Properties: OSResultProperties{EndDate: []string{"2020-01-01"}}},
		{ID: "exp-year", Properties: OSResultProperties{EndDate: []string{"2025"}}},
		{ID: "exp-status", Properties: OSResultProperties{Status: []string{"Expired"}}},
		{ID: "active-year", Properties: OSResultProperties{EndDate: []string{"2026"}}},
		{ID: "active", Properties: OSResultProperties{Status: []string{"Active"}, EndDate: []string{"2030-01-01"}}},
	}, now)
	if len(filtered) != 2 || filtered[0].ID != "active-year" || filtered[1].ID != "active" {
		t.Fatalf("expected [active-year active] retained, got %+v", filtered)
	}
}
