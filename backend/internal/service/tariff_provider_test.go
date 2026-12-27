package service

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"exim-backend/internal/models"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestClassifyAndParseDuty(t *testing.T) {
	cases := []struct {
		raw      string
		wantKind string
		wantNil  bool
		wantVal  float64
	}{
		{"Free", DutyKindFree, false, 0},
		{"0.00 %", DutyKindFree, false, 0},
		{"11.2%", DutyKindAdValorem, false, 11.2},
		{"16.5 %", DutyKindAdValorem, false, 16.5},
		{"1.4¢/kg", DutyKindSpecific, true, 0},
		{"£121.00 / 1,000 kg", DutyKindSpecific, true, 0},
		{"5% + 2¢/kg", DutyKindCompound, true, 0},
		{"12.00 % + 10.00 GBP / 100 kg", DutyKindCompound, true, 0},
		{"", DutyKindUnknown, true, 0},
	}

	for _, tc := range cases {
		rate, kind := classifyAndParseDuty(tc.raw)
		if kind != tc.wantKind {
			t.Errorf("classifyAndParseDuty(%q): kind=%s want=%s", tc.raw, kind, tc.wantKind)
		}
		if tc.wantNil && rate != nil {
			t.Errorf("classifyAndParseDuty(%q): expected nil rate, got %v", tc.raw, *rate)
		}
		if !tc.wantNil {
			if rate == nil || *rate != tc.wantVal {
				t.Errorf("classifyAndParseDuty(%q): rate=%v want=%v", tc.raw, rate, tc.wantVal)
			}
		}
	}
}

func TestUKTradeTariffProvider_ParsesSpecificAndPrefAndControls(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/headings/1006":
			_, _ = w.Write([]byte(`{
				"data": {"id":"1","type":"heading","attributes":{"goods_nomenclature_item_id":"1006000000"}},
				"included": [
					{"id":"10","type":"commodity","attributes":{"goods_nomenclature_item_id":"1006302110","declarable":true,"validity_end_date":null}},
					{"id":"11","type":"commodity","attributes":{"goods_nomenclature_item_id":"1006302190","declarable":true,"validity_end_date":null}}
				]
			}`))
		case "/commodities/1006302110":
			_, _ = w.Write([]byte(`{
				"data": {"id":"10","type":"commodity","attributes":{"goods_nomenclature_item_id":"1006302110","declarable":true}},
				"included": [
					{"id":"103","type":"measure_type","attributes":{"description":"Third country duty","measure_type_series_id":"C","semantic_roles":["mfn_no_authorized_use"]}},
					{"id":"142","type":"measure_type","attributes":{"description":"Tariff preference","measure_type_series_id":"C","semantic_roles":["cds_proofs_of_origin"]}},
					{"id":"750","type":"measure_type","attributes":{"description":"Import control of organic products","measure_type_series_id":"B","semantic_roles":["prohibitive"]}},
					{"id":"de-mfn","type":"duty_expression","attributes":{"base":"121.00 GBP / 1000 kg","verbose_duty":"£121.00 / 1,000 kg"}},
					{"id":"de-pref","type":"duty_expression","attributes":{"base":"0.00 %","verbose_duty":"0.00%"}},
					{"id":"g-dcts","type":"geographical_area","attributes":{"id":"2080","geographical_area_id":"2080","description":"DCTS Countries"},"relationships":{"children_geographical_areas":{"data":[{"id":"IN","type":"geographical_area"},{"id":"CN","type":"geographical_area"}]}}},
					{"id":"m1","type":"measure","attributes":{"import":true,"vat":false,"excise":false},"relationships":{"measure_type":{"data":{"id":"103","type":"measure_type"}},"duty_expression":{"data":{"id":"de-mfn","type":"duty_expression"}}}},
					{"id":"m2","type":"measure","attributes":{"import":true,"vat":false,"excise":false},"relationships":{"measure_type":{"data":{"id":"142","type":"measure_type"}},"duty_expression":{"data":{"id":"de-pref","type":"duty_expression"}},"geographical_area":{"data":{"id":"g-dcts","type":"geographical_area"}},"excluded_countries":{"data":[{"id":"CN","type":"geographical_area"}]}}},
					{"id":"m3","type":"measure","attributes":{"import":true,"vat":false,"excise":false},"relationships":{"measure_type":{"data":{"id":"750","type":"measure_type"}}}}
				]
			}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	p := newUKTradeTariffProvider(srv.URL, srv.Client())

	q, ok := p.Lookup("IN", "100630")
	if !ok {
		t.Fatal("expected UK lookup to succeed")
	}
	if q.NationalCode != "1006.30.21.10" {
		t.Fatalf("unexpected national code: %s", q.NationalCode)
	}
	if q.MFNRate != nil || q.DutyKind != DutyKindSpecific || q.RawMFNText != "£121.00 / 1,000 kg" {
		t.Fatalf("expected specific duty preserved without numeric coercion, got %+v", q)
	}
	if q.FTARate == nil || *q.FTARate != 0 || q.ProgramMatched != "DCTS Countries" {
		t.Fatalf("expected IN to match DCTS Countries preference, got %+v", q)
	}
	joinedNotes := strings.Join(q.Footnotes, " | ")
	if !strings.Contains(joinedNotes, "Multiple UK 10-digit") || !strings.Contains(joinedNotes, "Import control of organic products") {
		t.Fatalf("expected multi-line and control footnotes, got %q", joinedNotes)
	}

	// Excluded country CN MUST NOT receive the DCTS preferential rate
	qCN, ok := p.Lookup("CN", "100630")
	if !ok {
		t.Fatal("expected CN lookup to succeed for MFN")
	}
	if qCN.FTARate != nil || qCN.FTARateSource != TariffSourceUnavail {
		t.Fatalf("expected excluded country CN not to match DCTS preference, got %+v", qCN)
	}
}

func TestUSITCTariffProvider_BilateralUnilateralCol2AndFootnotes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{
				"htsno": "1006.30.10",
				"general": "11.2%",
				"special": "Free (A+,AU,BH,CL,CO,D,E, IL,JO,KR,MA,OM,P,PA, PE,S,SG)",
				"other": "35%",
				"footnotes": [{"value": "See heading 9903.88.03 (Section 301)."}]
			},
			{
				"htsno": "1006.30.90",
				"general": "1.4¢/kg",
				"special": "Free (AU,KR)",
				"other": "5.5¢/kg",
				"footnotes": []
			}
		]`))
	}))
	defer srv.Close()

	p := newUSITCTariffProvider(srv.URL, srv.Client())

	// 1. Bilateral FTA partner AU -> gets ad valorem MFN 11.2% + Free FTA + multi-line + Ch 99 footnote
	qAU, ok := p.Lookup("AU", "100630")
	if !ok {
		t.Fatal("expected US AU lookup to succeed")
	}
	if qAU.MFNRate == nil || *qAU.MFNRate != 11.2 || qAU.DutyKind != DutyKindAdValorem {
		t.Fatalf("unexpected AU MFN: %+v", qAU)
	}
	if qAU.FTARate == nil || *qAU.FTARate != 0 || qAU.ProgramMatched != "US-Australia FTA" {
		t.Fatalf("unexpected AU FTA: %+v", qAU)
	}
	if !canComputeAuthoritativeDutySaved(qAU) {
		t.Fatal("expected authoritative ad valorem US AU quote to allow DutySaved math")
	}
	notes := strings.Join(qAU.Footnotes, " | ")
	if !strings.Contains(notes, "Chapter 99") || !strings.Contains(notes, "Multiple US HTS sub-lines") {
		t.Fatalf("expected Chapter 99 and multi-line notes, got %q", notes)
	}

	// 2. Origin IN (no bilateral US FTA, only A+/unilateral hint) -> MUST NOT fake 0% FTA
	qIN, ok := p.Lookup("IN", "100630")
	if !ok {
		t.Fatal("expected US IN lookup to succeed")
	}
	if qIN.FTARate != nil || qIN.FTARateSource != TariffSourceUnavail {
		t.Fatalf("expected IN not to auto-claim unilateral special rate, got %+v", qIN)
	}
	if !strings.Contains(strings.Join(qIN.Footnotes, " | "), "GSP/AGOA/CBI") {
		t.Fatalf("expected unilateral program verification note for IN, got %v", qIN.Footnotes)
	}

	// 3. Non-NTR Column 2 origin RU -> uses "35%" other rate
	qRU, ok := p.Lookup("RU", "100630")
	if !ok {
		t.Fatal("expected US RU lookup to succeed")
	}
	if qRU.MFNRate == nil || *qRU.MFNRate != 35.0 || qRU.RawMFNText != "35%" {
		t.Fatalf("expected RU Column 2 rate 35%%, got %+v", qRU)
	}

	// 4. Specific subline 1006.30.90 -> MFNRate nil, DutyKind specific, raw text preserved
	qSpec, ok := p.Lookup("IN", "10063090")
	if !ok {
		t.Fatal("expected US 10063090 lookup to succeed")
	}
	if qSpec.MFNRate != nil || qSpec.DutyKind != DutyKindSpecific || qSpec.RawMFNText != "1.4¢/kg" {
		t.Fatalf("expected specific 1.4¢/kg preserved, got %+v", qSpec)
	}
}

func TestTariffWaterfall_EU27FallsBackToWITSWithHonestNote(t *testing.T) {
	wf := &TariffWaterfall{
		witsLookup: func(reporter, partner, hsCode string) (WITSTariffResult, error) {
			if partner == "000" {
				return WITSTariffResult{Rate: 6.5, Year: 2024, Source: TariffSourceWITSLive}, nil
			}
			return WITSTariffResult{Rate: 0, Year: 0, Source: TariffSourceUnavail}, nil
		},
	}

	q := wf.Resolve("IN", "DE", "610910")
	if q.Source != TariffSourceWITSLive || q.MFNRate == nil || *q.MFNRate != 6.5 {
		t.Fatalf("expected EU27 WITS fallback rate 6.5, got %+v", q)
	}
	if !strings.Contains(strings.Join(q.Footnotes, " "), "EU TARIC has no free public live REST API") {
		t.Fatalf("expected honest EU TARIC note, got %v", q.Footnotes)
	}
	if canComputeAuthoritativeDutySaved(q) {
		t.Fatal("expected DutySaved blocked when bilateral FTA rate is unavailable")
	}
}

func TestWITSClient_USFallbackCode842Matches(t *testing.T) {
	code, err := ToWITSCode("US")
	if err != nil || code != "842" {
		t.Fatalf("expected US -> 842, got %q err=%v", code, err)
	}
	if _, ok := knownMFNRates[code]; !ok {
		t.Fatalf("expected knownMFNRates to contain key %q for US fallback", code)
	}
}

func TestParseWITSTariff_RealSDMXAndNoFakeZero(t *testing.T) {
	validXML := []byte(`<?xml version="1.0"?><StructureSpecificData><DataSet><Series>
		<Obs TIME_PERIOD="2021" OBS_VALUE="5.0" TOTALNOOFLINES="4" NBR_NA_LINES="0" />
		<Obs TIME_PERIOD="2023" OBS_VALUE="12.5" TOTALNOOFLINES="4" NBR_NA_LINES="0" />
	</Series></DataSet></StructureSpecificData>`)
	r, err := parseWITSTariff(validXML)
	if err != nil {
		t.Fatalf("expected valid parse, got err=%v", err)
	}
	if r.Rate != 12.5 || r.Year != 2023 {
		t.Fatalf("expected rate=12.5 year=2023, got rate=%v year=%v", r.Rate, r.Year)
	}

	allNAXML := []byte(`<?xml version="1.0"?><StructureSpecificData><DataSet><Series>
		<Obs TIME_PERIOD="2023" OBS_VALUE="0" TOTALNOOFLINES="20" NBR_NA_LINES="20" />
	</Series></DataSet></StructureSpecificData>`)
	if _, err := parseWITSTariff(allNAXML); err == nil {
		t.Fatal("expected error for 100% non-ad-valorem WITS placeholder row (must not return fake 0%)")
	}

	emptyXML := []byte(`<?xml version="1.0"?><StructureSpecificData><DataSet></DataSet></StructureSpecificData>`)
	if _, err := parseWITSTariff(emptyXML); err == nil {
		t.Fatal("expected error for empty WITS XML series")
	}
}

func TestFtaService_LiveNationalUses24hTTLAndBlocksSpecificDutySaved(t *testing.T) {
	ukSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"data": {"id":"1","type":"commodity","attributes":{"goods_nomenclature_item_id":"6109100010","declarable":true}},
			"included": [
				{"id":"103","type":"measure_type","attributes":{"description":"Third country duty","measure_type_series_id":"C"}},
				{"id":"de-mfn","type":"duty_expression","attributes":{"base":"12.00 %","verbose_duty":"12.00%"}},
				{"id":"m1","type":"measure","attributes":{"import":true,"vat":false,"excise":false},"relationships":{"measure_type":{"data":{"id":"103","type":"measure_type"}},"duty_expression":{"data":{"id":"de-mfn","type":"duty_expression"}}}}
			]
		}`))
	}))
	defer ukSrv.Close()

	gemSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"fta_name\":\"UK-India\",\"certificate\":\"COO\",\"issuing_authority\":\"EIC\",\"ntm_alerts\":[],\"market_intelligence\":{\"total_imports_usd\":1000000,\"origin_market_share_pct\":5,\"yoy_growth_pct\":2,\"opportunity_label\":\"Stable\"}}"}]}}]}`))
	}))
	defer gemSrv.Close()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.TradeIntelligenceCache{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	svc := NewFtaService(db, &GeminiService{keys: []string{"k"}, baseURL: gemSrv.URL, httpClient: gemSrv.Client()})
	svc.waterfall = &TariffWaterfall{uk: newUKTradeTariffProvider(ukSrv.URL, ukSrv.Client())}

	res, err := svc.LookupTradeIntelligence(TradeIntelligenceRequest{
		OriginISO:     "IN",
		DestISO:       "GB",
		HSCode:        "6109100010",
		ShipmentValue: 100000,
		Currency:      "USD",
	})
	if err != nil {
		t.Fatalf("lookup failed: %v", err)
	}
	if res.FTA.RateSource != TariffSourceUKLive || res.FTA.NationalHSCode != "6109.10.00.10" {
		t.Fatalf("expected live UK result, got %+v", res.FTA)
	}
	if res.ExpiresAt == nil || time.Until(*res.ExpiresAt) > 25*time.Hour {
		t.Fatalf("expected ~24h TTL for live national API hit, got %v", res.ExpiresAt)
	}
}

func TestCACBSATariffProvider_MFNGeneralFTASpecificAndFlags(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept-Language") != "EN" {
			w.WriteHeader(http.StatusConflict)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"d": {
				"results": [
					{
						"TariffNumber": "6109.10.00.11",
						"GSTIndicator": true,
						"PermitRequiredIndicator": true,
						"QuotaIndicator": false,
						"InactiveIndicator": false,
						"to_customsDuties": {
							"results": [
								{"TariffTreatmentCode": "002", "FreeQualifierIndicator": "", "AdValoremRateRegValue": "18.00000", "SpecificRateRegValue": "0.00000", "UnitOfMeasureCode": "-"},
								{"TariffTreatmentCode": "003", "FreeQualifierIndicator": "", "AdValoremRateRegValue": "35.00000", "SpecificRateRegValue": "0.00000", "UnitOfMeasureCode": "-"},
								{"TariffTreatmentCode": "010", "FreeQualifierIndicator": "X", "AdValoremRateRegValue": "0.00000", "SpecificRateRegValue": "0.00000", "UnitOfMeasureCode": "-"},
								{"TariffTreatmentCode": "031", "FreeQualifierIndicator": "X", "AdValoremRateRegValue": "0.00000", "SpecificRateRegValue": "0.00000", "UnitOfMeasureCode": "-"}
							]
						}
					},
					{
						"TariffNumber": "6109.10.00.20",
						"GSTIndicator": true,
						"PermitRequiredIndicator": false,
						"QuotaIndicator": true,
						"InactiveIndicator": false,
						"to_customsDuties": {
							"results": [
								{"TariffTreatmentCode": "002", "FreeQualifierIndicator": "", "AdValoremRateRegValue": "5.00000", "SpecificRateRegValue": "2.50000", "UnitOfMeasureCode": "KGM"}
							]
						}
					}
				]
			}
		}`))
	}))
	defer srv.Close()

	p := newCACBSATariffProvider(srv.URL, srv.Client())

	// 1. US -> CA (CUSMA/USMCA code 010) -> 18% MFN -> Free FTA + GST + Permit + Multi-line
	qUS, ok := p.Lookup("US", "610910")
	if !ok {
		t.Fatal("expected US->CA lookup to succeed")
	}
	if qUS.Source != TariffSourceCALive || qUS.NationalCode != "6109.10.00.11" {
		t.Fatalf("unexpected CA source/code: %+v", qUS)
	}
	if qUS.MFNRate == nil || *qUS.MFNRate != 18.0 || qUS.FTARate == nil || *qUS.FTARate != 0.0 || qUS.ProgramMatched != "CUSMA / USMCA (United States)" {
		t.Fatalf("unexpected US->CA rates: %+v", qUS)
	}
	if !canComputeAuthoritativeDutySaved(qUS) {
		t.Fatal("expected authoritative US->CA ad valorem quote to allow DutySaved")
	}
	notes := strings.Join(qUS.Footnotes, " | ")
	if !strings.Contains(notes, "GST") || !strings.Contains(notes, "Permit Required") || !strings.Contains(notes, "Multiple Canadian") {
		t.Fatalf("expected GST, Permit, and multi-line footnotes, got %q", notes)
	}

	// 2. DE -> CA (CETA code 031) -> Free FTA
	qDE, ok := p.Lookup("DE", "610910")
	if !ok || qDE.FTARate == nil || *qDE.FTARate != 0.0 || qDE.ProgramMatched != "CETA (Canada-EU)" {
		t.Fatalf("expected DE->CA CETA Free preference, got %+v", qDE)
	}

	// 3. RU -> CA (General Tariff code 003) -> 35%
	qRU, ok := p.Lookup("RU", "610910")
	if !ok || qRU.MFNRate == nil || *qRU.MFNRate != 35.0 || qRU.FTARate != nil {
		t.Fatalf("expected RU->CA General Tariff 35%%, got %+v", qRU)
	}

	// 4. IN -> CA (no bilateral FTA) -> 18% MFN, no fake FTA
	qIN, ok := p.Lookup("IN", "610910")
	if !ok || qIN.MFNRate == nil || *qIN.MFNRate != 18.0 || qIN.FTARate != nil || qIN.FTARateSource != TariffSourceUnavail {
		t.Fatalf("expected IN->CA 18%% MFN without fake FTA, got %+v", qIN)
	}

	// 5. Compound duty sub-line (6109.10.00.20) -> MFNRate nil, DutyKind compound
	qComp, ok := p.Lookup("IN", "6109100020")
	if !ok || qComp.MFNRate != nil || qComp.DutyKind != DutyKindCompound || !strings.Contains(qComp.RawMFNText, "CAD 2.5 / KGM") {
		t.Fatalf("expected compound duty preserved without numeric coercion, got %+v", qComp)
	}
	if canComputeAuthoritativeDutySaved(qComp) {
		t.Fatal("expected compound duty to block DutySaved math")
	}
}

func TestWITSAuthenticityFixes_ZeroRateAndMixedNAAndCountryCodes(t *testing.T) {
	// 1. Genuine 0% ad-valorem row (e.g., UAE goats 010420: tot=2, na=0) MUST stay 0%
	freeXML := []byte(`<?xml version="1.0"?><StructureSpecificData><DataSet><Series>
		<Obs TIME_PERIOD="2023" OBS_VALUE="0" TOTALNOOFLINES="2" NBR_NA_LINES="0" />
	</Series></DataSet></StructureSpecificData>`)
	rFree, err := parseWITSTariff(freeXML)
	if err != nil {
		t.Fatalf("expected verified 0%% row to parse cleanly, got err=%v", err)
	}
	if rFree.Rate != 0 || rFree.Year != 2023 {
		t.Fatalf("expected rate=0 year=2023, got %+v", rFree)
	}

	// 2. Mixed non-ad-valorem row (e.g., Japan rice 100630: tot=2, na=1, val=0) MUST be rejected with sentinel error
	mixedXML := []byte(`<?xml version="1.0"?><StructureSpecificData><DataSet><Series>
		<Obs TIME_PERIOD="2023" OBS_VALUE="0" TOTALNOOFLINES="2" NBR_NA_LINES="1" />
	</Series></DataSet></StructureSpecificData>`)
	rMixed, err := parseWITSTariff(mixedXML)
	if !errors.Is(err, errWITSMixedNonAdValorem) || rMixed.Year != 2023 {
		t.Fatalf("expected errWITSMixedNonAdValorem with year=2023, got res=%+v err=%v", rMixed, err)
	}

	// 3. All non-ad-valorem row (e.g., Swiss cheese 040690: tot=10, na=10) MUST return errWITSAllNonAdValorem
	allNAXML := []byte(`<?xml version="1.0"?><StructureSpecificData><DataSet><Series>
		<Obs TIME_PERIOD="2023" OBS_VALUE="0" TOTALNOOFLINES="10" NBR_NA_LINES="10" />
	</Series></DataSet></StructureSpecificData>`)
	rAllNA, err := parseWITSTariff(allNAXML)
	if !errors.Is(err, errWITSAllNonAdValorem) || rAllNA.Year != 2023 {
		t.Fatalf("expected errWITSAllNonAdValorem with year=2023, got res=%+v err=%v", rAllNA, err)
	}

	// 4. Waterfall MUST NOT overwrite WITS mixed non-ad-valorem guard with WTO Timeseries 0.0%
	wtoCalled := false
	wtoSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wtoCalled = true
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"Dataset":[{"Year":2025,"Value":0.0}]}`))
	}))
	defer wtoSrv.Close()

	wf := &TariffWaterfall{
		wto: NewWTOAPIClient("", wtoSrv.URL, "test-key", wtoSrv.Client()),
		witsLookup: func(reporter, partner, hsCode string) (WITSTariffResult, error) {
			if partner == "000" {
				return WITSTariffResult{Year: 2023, Source: TariffSourceUnavail}, errWITSMixedNonAdValorem
			}
			return WITSTariffResult{Source: TariffSourceUnavail}, nil
		},
	}
	qJP := wf.Resolve("IN", "JP", "100630")
	if wtoCalled {
		t.Fatal("expected WTO Timeseries NOT to be called when WITS proves mixed non-ad-valorem sub-lines exist")
	}
	if qJP.Source != TariffSourceUnavail || qJP.MFNRate != nil || qJP.DutyKind != DutyKindCompound {
		t.Fatalf("expected unavailable/compound quote with nil MFNRate for mixed NA heading, got %+v", qJP)
	}
	if !strings.Contains(strings.Join(qJP.Footnotes, " "), "non-ad-valorem") {
		t.Fatalf("expected non-ad-valorem warning footnote, got %v", qJP.Footnotes)
	}

	// 5. Verified ISO-2 codes (previously missing 35 + BH/IE/MA/UA/JO/RU/KH/MM/PA/UY) resolve cleanly
	wantCodes := map[string]string{
		"AR": "032", "AT": "040", "BE": "056", "BH": "048", "BG": "100",
		"CH": "756", "CL": "152", "CO": "170", "CY": "196", "CZ": "203",
		"DK": "208", "EE": "233", "EG": "818", "ET": "231", "FI": "246",
		"GH": "288", "GR": "300", "HK": "344", "HR": "191", "HU": "348",
		"ID": "360", "IE": "372", "IL": "376", "JO": "400", "KE": "404",
		"KH": "116", "KW": "414", "LT": "440", "LU": "442", "LV": "428",
		"MA": "504", "MM": "104", "MT": "470", "MY": "458", "NG": "566",
		"NO": "578", "NP": "524", "NZ": "554", "OM": "512", "PA": "591",
		"PE": "604", "PH": "608", "PL": "616", "PT": "620", "QA": "634",
		"RO": "642", "RU": "643", "SE": "752", "SI": "705", "SK": "703",
		"TH": "764", "TW": "158", "TZ": "834", "UA": "804", "UY": "858",
	}
	for iso2, want := range wantCodes {
		got, err := ToWITSCode(iso2)
		if err != nil || got != want {
			t.Errorf("ToWITSCode(%q) = (%q, %v), want (%q, nil)", iso2, got, err, want)
		}
	}

	// 6. WITS SDMX & UN Comtrade numeric-code adapters stay exact
	if normalizeWITSSDMXCode("699") != "356" || normalizeWITSSDMXCode("842") != "840" || normalizeWITSSDMXCode("784") != "784" {
		t.Fatal("unexpected normalizeWITSSDMXCode mapping")
	}
	if toComtradeM49("250") != "251" || toComtradeM49("756") != "757" || toComtradeM49("578") != "579" || toComtradeM49("699") != "699" {
		t.Fatal("unexpected toComtradeM49 mapping")
	}
}

func TestAllElevenAuditHardeningChecks(t *testing.T) {
	// Bug #6 & #7: Same-year row with naLines>0 must NOT be overwritten by a later naLines=0 row,
	// and NaN/Inf/negative OBS_VALUE rows must be ignored.
	sameYearXML := []byte(`<?xml version="1.0"?><StructureSpecificData><DataSet><Series>
		<Obs TIME_PERIOD="2023" OBS_VALUE="0" TOTALNOOFLINES="2" NBR_NA_LINES="1" />
		<Obs TIME_PERIOD="2023" OBS_VALUE="5" TOTALNOOFLINES="2" NBR_NA_LINES="0" />
		<Obs TIME_PERIOD="2024" OBS_VALUE="NaN" TOTALNOOFLINES="1" NBR_NA_LINES="0" />
		<Obs TIME_PERIOD="2024" OBS_VALUE="-3.5" TOTALNOOFLINES="1" NBR_NA_LINES="0" />
	</Series></DataSet></StructureSpecificData>`)
	r, err := parseWITSTariff(sameYearXML)
	if !errors.Is(err, errWITSMixedNonAdValorem) || r.Year != 2023 {
		t.Fatalf("expected same-year naLines=1 preserved and invalid 2024 rows skipped, got res=%+v err=%v", r, err)
	}

	// Bug #3: Never invent fake DataYear when WITS returns Year=0.
	wfNoYr := &TariffWaterfall{
		witsLookup: func(reporter, partner, hsCode string) (WITSTariffResult, error) {
			if partner == "000" {
				return WITSTariffResult{Rate: 5.0, Year: 0, Source: TariffSourceWITSLive}, nil
			}
			return WITSTariffResult{Source: TariffSourceUnavail}, nil
		},
	}
	qNoYr := wfNoYr.Resolve("IN", "AE", "010420")
	if qNoYr.DataYear != 0 {
		t.Fatalf("expected DataYear=0 preserved without inventing year, got %d", qNoYr.DataYear)
	}

	// Bug #4: WTO Timeseries 0.0% fallback when WITS 404s MUST stay DutyKindUnknown (never DutyKindFree).
	wtoZeroSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"Dataset":[{"Year":2025,"Value":0.0}]}`))
	}))
	defer wtoZeroSrv.Close()
	wfWTOZero := &TariffWaterfall{
		wto: NewWTOAPIClient("", wtoZeroSrv.URL, "test-key", wtoZeroSrv.Client()),
		witsLookup: func(reporter, partner, hsCode string) (WITSTariffResult, error) {
			return WITSTariffResult{Source: TariffSourceUnavail}, nil
		},
	}
	qWTOZero := wfWTOZero.Resolve("IN", "JP", "100630")
	if qWTOZero.Source != TariffSourceWTOLive || qWTOZero.DutyKind != DutyKindUnknown {
		t.Fatalf("expected WTO 0.0%% fallback kept DutyKindUnknown, got %+v", qWTOZero)
	}
	if !strings.Contains(strings.Join(qWTOZero.Footnotes, " "), "0.0% average without non-ad-valorem") {
		t.Fatalf("expected WTO 0.0%% verification warning footnote, got %v", qWTOZero.Footnotes)
	}

	// Bug #5: Non-200 HTTP errors (429/500) must return unavailable (never fake 5% fallback).
	witsErrSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`rate limit exceeded`))
	}))
	defer witsErrSrv.Close()
	origTransport := witsHTTPClient.Transport
	witsHTTPClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		cloned := req.Clone(req.Context())
		cloned.URL.Scheme = "http"
		cloned.URL.Host = strings.TrimPrefix(witsErrSrv.URL, "http://")
		return http.DefaultTransport.RoundTrip(cloned)
	})
	defer func() { witsHTTPClient.Transport = origTransport }()
	res429, err429 := FetchTariffRate("784", "000", "010420")
	if err429 != nil || res429.Source != TariffSourceUnavail || res429.Rate != 0 {
		t.Fatalf("expected HTTP 429 to return unavailable (no fake 5%%), got res=%+v err=%v", res429, err429)
	}

	// Bug #11b: ISO-3 fallbacks for UKR/JOR/KHM/MMR/URY/ARG/ETH/GHA/TZA
	if resolveTariffISO2("UKR") != "UA" || resolveTariffISO2("JOR") != "JO" || resolveTariffISO2("KHM") != "KH" || resolveTariffISO2("MMR") != "MM" || resolveTariffISO2("URY") != "UY" || resolveTariffISO2("ARG") != "AR" || resolveTariffISO2("ETH") != "ET" || resolveTariffISO2("GHA") != "GH" || resolveTariffISO2("TZA") != "TZ" {
		t.Fatal("expected ISO-3 fallbacks for UKR/JOR/KHM/MMR/URY/ARG/ETH/GHA/TZA")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
