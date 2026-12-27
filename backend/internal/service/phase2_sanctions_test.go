package service

import (
	"testing"
	"time"

	"exim-backend/internal/models"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestPhase2_ExtractIMOAndSWIFTTokens(t *testing.T) {
	imos := extractIMOTokens(
		"Vessel IMO: 9412345; also formerly IMO No. 8765432",
		`["IMO 9412345", "123456", "0055652 (imo-IMO (vessel identification))", "6474841 (other-Other identification number) (IMO)"]`,
	)
	if len(imos) != 4 || imos[0] != "9412345" || imos[1] != "8765432" || imos[2] != "0055652" || imos[3] != "6474841" {
		t.Fatalf("expected [9412345 8765432 0055652 6474841], got %v", imos)
	}

	swifts := extractSWIFTTokens(
		"SWIFT/BIC: MELIIRTHXXX; secondary BIC: BKTRUS33",
		`["Germany Reg – K1101R SWIFT/BIC – EIHBIRTH", "25685SWIFT/BIC - BIJORU66", "SWIFT/BIN KHJBSDKH / 5040942458"]`,
		`["DCBK KPPY (swiftbic-SWIFT BIC)", "SCERIRTHKSH (swiftbic-SWIFT BIC) (Kish Island branch)", "REFAIRTH (swiftbic-SWIFT BIC)"]`,
		"random word SWIFT: ABC12345 should fail country check; ARABIC REPUBLIC must not match; a.k.a. 'BIC SECURITY'.",
	)
	want := map[string]bool{
		"MELIIRTHXXX": true, "MELIIRTH": true,
		"BKTRUS33": true, "EIHBIRTH": true, "BIJORU66": true, "KHJBSDKH": true,
		"DCBKKPPY": true, "SCERIRTHKSH": true, "SCERIRTH": true, "REFAIRTH": true,
	}
	if len(swifts) != len(want) {
		t.Fatalf("expected %d swift tokens (%v), got %v", len(want), want, swifts)
	}
	for _, tok := range swifts {
		if !want[tok] {
			t.Fatalf("unexpected swift token %q in %v", tok, swifts)
		}
	}
}

func TestPhase2_ExactIMOSWIFTMatchAcrossAllSchemas(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared&_fk=1"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.WatchlistEntity{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	now := time.Now()
	rows := []models.WatchlistEntity{
		{
			Source:         SourceEU,
			ExternalID:     "eu-non-vessel-1",
			Schema:         "LegalEntity", // EU often omits Vessel schema even when IMO is in remarks
			PrimaryName:    "Original Sanctioned Tanker",
			NormalizedName: normalizeWatchlistText("Original Sanctioned Tanker"),
			AliasesJSON:    "[]",
			CountriesJSON:  `["ir"]`,
			ProgramsJSON:   `["EU-IR"]`,
			RegNumbersJSON: "[]",
			Remarks:        "Former operator; IMO Number: 9321456",
			SyncedAt:       now,
		},
		{
			Source:         SourceOFAC,
			ExternalID:     "ofac-bank-1",
			Schema:         "Company",
			PrimaryName:    "Bank Melli Iran",
			NormalizedName: normalizeWatchlistText("Bank Melli Iran"),
			AliasesJSON:    "[]",
			CountriesJSON:  `["ir"]`,
			ProgramsJSON:   `["NPWMD"]`,
			RegNumbersJSON: `["SWIFT: MELIIRTHXXX"]`,
			Remarks:        "Central commercial bank",
			SyncedAt:       now,
		},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatalf("seed watchlist: %v", err)
	}

	svc := NewWatchlistSyncService(db)
	count, err := svc.LoadFromDB()
	if err != nil {
		t.Fatalf("LoadFromDB: %v", err)
	}
	if count != 2 {
		t.Fatalf("expected 2 entries loaded, got %d", count)
	}

	// Renamed ship matched deterministically by IMO even though EU row Schema is LegalEntity.
	shipRes, err := svc.SearchWatchlistsWithExactIDs("MV Brand New Paint", "Vessel", "PA", "", "", "IMO 9321456", "")
	if err != nil {
		t.Fatalf("SearchWatchlistsWithExactIDs vessel: %v", err)
	}
	if len(shipRes) == 0 || !shipRes[0].Match || shipRes[0].Score != 1.0 || shipRes[0].ID != "eu_fsf_sanctions:eu-non-vessel-1" {
		t.Fatalf("expected deterministic IMO match on EU non-Vessel row, got %+v", shipRes)
	}

	// Renamed bank matched deterministically via hyphenated branch variant (base 8-char SWIFT index).
	bankRes, err := svc.SearchWatchlistsWithExactIDs("Innocent Clearing Co", "Company", "AE", "", "", "", "MELI-IRTH-001")
	if err != nil {
		t.Fatalf("SearchWatchlistsWithExactIDs bank: %v", err)
	}
	if len(bankRes) == 0 || !bankRes[0].Match || bankRes[0].Score != 1.0 || bankRes[0].ID != "us_ofac_sdn:ofac-bank-1" {
		t.Fatalf("expected deterministic SWIFT match via base 8-char BIC, got %+v", bankRes)
	}

	// ResolveDealVesselIMOAndName picks sanctioned shipment #2 over clean shipment #1.
	if err := db.AutoMigrate(&models.Shipment{}); err != nil {
		t.Fatalf("migrate shipment: %v", err)
	}
	prodID := uint(42)
	s1 := models.Shipment{FirmID: 10, ProductID: &prodID, VesselName: "MV Clean First", VesselImo: "1111111"}
	s2 := models.Shipment{FirmID: 11, ProductID: &prodID, VesselName: "MV Hidden Second", VesselImo: "9321456"}
	if err := db.Create(&[]models.Shipment{s1, s2}).Error; err != nil {
		t.Fatalf("seed shipments: %v", err)
	}
	osClient := NewOpenSanctionsClient()
	osClient.SetLocalWatchlists(svc)
	vName, vIMO := ResolveDealVesselIMOAndName(db, osClient, models.LeadProduct{ID: prodID, VesselName: "MV Clean First", DestinationCountry: "AE"})
	if vIMO != "9321456" || vName != "MV Hidden Second" {
		t.Fatalf("expected ResolveDealVesselIMOAndName to return (MV Hidden Second, 9321456), got (%q, %q)", vName, vIMO)
	}

	// Exact IMO & SWIFT matches must stay hard MATCH (never downgraded to POSSIBLE) even when
	// deal destination country (AE) differs from sanctioned vessel/bank country (IR).
	vesselRes, err := ScreenEntityLocalOnlyWithIDs(osClient, "MV Hidden Second", "VESSEL", "AE", "9321456", "")
	if err != nil {
		t.Fatalf("ScreenEntityLocalOnlyWithIDs vessel: %v", err)
	}
	if vesselRes.Result != "MATCH" || vesselRes.TriggeredAlias != "IMO 9321456" {
		t.Fatalf("expected hard MATCH with TriggeredAlias='IMO 9321456' on cross-country transit hub, got %+v", vesselRes)
	}
	bankCrossRes, err := ScreenEntityLocalOnlyWithIDs(osClient, "Innocent Clearing Co", "BANK", "AE", "", "MELI-IRTH-001")
	if err != nil {
		t.Fatalf("ScreenEntityLocalOnlyWithIDs bank: %v", err)
	}
	if bankCrossRes.Result != "MATCH" || bankCrossRes.TriggeredAlias != "SWIFT MELIIRTH001" {
		t.Fatalf("expected hard MATCH with TriggeredAlias='SWIFT MELIIRTH001' on cross-country transit hub, got %+v", bankCrossRes)
	}

	// IMO-only search (empty name) still catches the vessel.
	imoOnlyRes, err := svc.SearchWatchlistsWithExactIDs("", "Vessel", "", "", "", "9321456", "")
	if err != nil {
		t.Fatalf("IMO-only search: %v", err)
	}
	if len(imoOnlyRes) != 1 || !imoOnlyRes[0].Match {
		t.Fatalf("expected 1 match for IMO-only query, got %+v", imoOnlyRes)
	}
}

func TestPhase2_GetSourceHealthFlagsStaleSourceIndependently(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:p2health?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.WatchlistEntity{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	fresh := time.Now().Add(-2 * time.Hour)
	stale := time.Now().Add(-72 * time.Hour)
	rows := []models.WatchlistEntity{
		{Source: SourceOFAC, ExternalID: "o1", Schema: "Company", PrimaryName: "OFAC Test", NormalizedName: "ofac test", SyncedAt: fresh},
		{Source: SourceUK, ExternalID: "u1", Schema: "Company", PrimaryName: "UK Test", NormalizedName: "uk test", SyncedAt: fresh},
		{Source: SourceUN, ExternalID: "n1", Schema: "Company", PrimaryName: "UN Test", NormalizedName: "un test", SyncedAt: fresh},
		{Source: SourceEU, ExternalID: "e1", Schema: "Company", PrimaryName: "EU Test", NormalizedName: "eu test", SyncedAt: stale},
		{Source: SourceCA, ExternalID: "c1", Schema: "Company", PrimaryName: "CA Test", NormalizedName: "ca test", SyncedAt: fresh},
		{Source: SourceCH, ExternalID: "h1", Schema: "Company", PrimaryName: "CH Test", NormalizedName: "ch test", SyncedAt: fresh},
		{Source: SourceAU, ExternalID: "a1", Schema: "Company", PrimaryName: "AU Test", NormalizedName: "au test", SyncedAt: fresh},
		{Source: SourceCSL, ExternalID: "s1", Schema: "Company", PrimaryName: "CSL Test", NormalizedName: "csl test", SyncedAt: fresh},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatalf("seed rows: %v", err)
	}

	svc := NewWatchlistSyncService(db)
	if _, err := svc.LoadFromDB(); err != nil {
		t.Fatalf("LoadFromDB: %v", err)
	}

	health := svc.GetSourceHealth()
	if !health.IsStale {
		t.Fatalf("expected overall health.IsStale == true when EU is 72h old, got %+v", health)
	}
	if len(health.StaleSources) != 1 || health.StaleSources[0] != "EU FSF" {
		t.Fatalf("expected StaleSources == [EU FSF], got %v", health.StaleSources)
	}
	if health.TotalEntries != 8 {
		t.Fatalf("expected TotalEntries == 8, got %d", health.TotalEntries)
	}
	for _, st := range health.Sources {
		if st.Source == SourceEU && !st.IsStale {
			t.Fatalf("expected EU FSF IsStale == true")
		}
		if st.Source != SourceEU && st.IsStale {
			t.Fatalf("expected fresh source %s IsStale == false", st.Source)
		}
	}

	// Verify SyncAllIfStale computes ONLY [eu_fsf_sanctions] as stale (doesn't mask it behind OFAC/UK/UN).
	staleList := svc.staleSources(24 * time.Hour)
	if len(staleList) != 1 || staleList[0] != SourceEU {
		t.Fatalf("expected staleSources == [%s], got %v", SourceEU, staleList)
	}
}
