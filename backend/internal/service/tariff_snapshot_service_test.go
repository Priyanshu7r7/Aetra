package service

import (
	"testing"
	"time"

	"exim-backend/internal/compliance"
	"exim-backend/internal/models"
	"exim-backend/internal/service/ledger"

	"gorm.io/datatypes"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupPhase3TestDB(t *testing.T) (*gorm.DB, models.LeadProduct) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(
		&models.Lead{},
		&models.LeadProduct{},
		&models.DealCosts{},
		&models.DealActivity{},
		&models.DealCommitment{},
		&models.TariffSnapshot{},
		&models.TradeIntelligenceCache{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	lead := models.Lead{FirmID: 7, ContactName: "Buyer Test", Status: "active"}
	if err := db.Create(&lead).Error; err != nil {
		t.Fatalf("create lead: %v", err)
	}
	product := models.LeadProduct{
		LeadID:             lead.ID,
		DealNumber:         1,
		ProductName:        "Cotton T-Shirts",
		OriginCountry:      "IN",
		DestinationCountry: "GB",
		HsCode:             "610910",
		EstimatedQty:       1000,
		TargetPrice:        20,
		TargetCurrency:     "USD",
		PipelineStage:      2,
	}
	if err := db.Create(&product).Error; err != nil {
		t.Fatalf("create product: %v", err)
	}
	return db, product
}

func TestBuildChecklistSuggestions_MapsRealCatalogSlotsAndMarksExisting(t *testing.T) {
	fta := &TradeIntelligenceResult{
		FTA: &FTADetail{Certificate: "CEPA Certificate of Origin"},
	}
	matrix := &compliance.ComplianceMatrix{
		Checklist: []compliance.DocumentRequirement{
			{DocType: "phytosanitary"},
		},
	}
	existing := datatypes.JSON([]byte(`["halal_cert"]`))
	ntbs := []string{
		"Official phytosanitary certificate required by plant quarantine authority",
		"Halal certification mandatory for destination retail",
		"ISPM-15 wood packaging heat-treatment required",
		"Prior import permit required before customs clearance",
	}

	suggestions := buildChecklistSuggestions("AE", "100630", existing, matrix, fta, ntbs)
	byKey := make(map[string]ProductIntelligenceDocSuggestion)
	for _, s := range suggestions {
		byKey[s.SlotKey] = s
	}

	if _, ok := byKey["certificate_of_origin"]; !ok || byKey["certificate_of_origin"].AlreadyAdded {
		t.Fatalf("expected certificate_of_origin suggested and not yet added, got %+v", byKey["certificate_of_origin"])
	}
	if !byKey["phytosanitary"].AlreadyAdded {
		t.Fatalf("expected phytosanitary marked already_added via compliance matrix")
	}
	if !byKey["halal_cert"].AlreadyAdded {
		t.Fatalf("expected halal_cert marked already_added via custom_doc_slots")
	}
	if _, ok := byKey["wood_packaging_declaration"]; !ok {
		t.Fatalf("expected wood_packaging_declaration suggested for ISPM-15")
	}
	if _, ok := byKey["uae_import_permit"]; !ok {
		t.Fatalf("expected uae_import_permit suggested for AE destination")
	}

	// Country-scoped permit must NEVER leak to non-UAE destinations (e.g. Germany)
	deSuggestions := buildChecklistSuggestions("DE", "100630", nil, nil, nil, []string{"Prior import permit required"})
	for _, s := range deSuggestions {
		if s.SlotKey == "uae_import_permit" {
			t.Fatalf("uae_import_permit must NOT be suggested for DE destination")
		}
	}

	// Live goats (HS 010420) mentioning MOCCAE & MoIAT Halal MUST NOT suggest plant phytosanitary or industrial CoC
	goatSuggestions := buildChecklistSuggestions("AE", "010420", nil, nil, nil, []string{
		"MOCCAE mandatory veterinary health certificate and advance import permit for live goats",
		"MOCCAE and MoIAT compliant Halal transport and handling certification",
	})
	for _, s := range goatSuggestions {
		if s.SlotKey == "phytosanitary" || s.SlotKey == "certificate_of_conformity" {
			t.Fatalf("live animal deal HS 010420 must NEVER suggest %q", s.SlotKey)
		}
	}
	goatMap := make(map[string]bool)
	for _, s := range goatSuggestions {
		goatMap[s.SlotKey] = true
	}
	if !goatMap["health_cert"] || !goatMap["halal_cert"] || !goatMap["uae_import_permit"] {
		t.Fatalf("expected health_cert, halal_cert, uae_import_permit for live goats, got %+v", goatSuggestions)
	}
}

func TestPhase3_SaveSnapshotAndApplyToPnLAndRejectSpecific(t *testing.T) {
	db, product := setupPhase3TestDB(t)
	ftaSvc := NewFtaService(db, nil)

	// Seed authoritative live UK quote in FtaService memory cache: 12% MFN, 9.6% DCTS FTA
	_, _, _, key := normalizeTradeIntelKey("IN", "GB", "610910")
	now := time.Now().UTC()
	exp := now.Add(24 * time.Hour)
	ftaSvc.writeFTAMemCache(key, &TradeIntelligenceResult{
		FTA: &FTADetail{
			Name:           "Developing Countries Trading Scheme (DCTS)",
			Certificate:    "Origin Declaration",
			MFNRate:        12.0,
			FTARate:        9.6,
			RateSource:     TariffSourceUKLive,
			FTARateSource:  TariffSourceUKLive,
			SourceLabel:    "Official Live · UK HMRC",
			NationalHSCode: "6109.10.00.10",
			RawMFNText:     "12.00%",
			RawFTAText:     "9.60%",
			DutyKind:       DutyKindAdValorem,
			FTADutyKind:    DutyKindAdValorem,
		},
		DataYear:  2026,
		FetchedAt: &now,
		ExpiresAt: &exp,
	}, now, time.Hour)

	piSvc := NewProductIntelligenceService(db, nil, nil, ftaSvc, nil)
	actor := ledger.ActorContext{UserID: 99, FirmID: 7, Name: "Alice Exporter", Role: "firm_owner", SourceEngine: "TARIFF_INTEL"}

	// 1. Save audit snapshot
	snap, err := piSvc.SaveTariffSnapshot(TariffSnapshotInput{
		Product: product, FirmID: 7, Origin: "IN", Dest: "GB", Note: "Quote locked for buyer", Actor: actor,
	})
	if err != nil {
		t.Fatalf("SaveTariffSnapshot failed: %v", err)
	}
	if len(snap.SnapshotSHA256) != 64 || snap.NationalHSCode != "6109.10.00.10" {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}

	// 2. Apply FTA 9.6% to $20,000 deal -> $1,920 CustomsFees + snapshot + SYSTEM_DIFF ledger entry
	res, err := piSvc.ApplyTariffToPnL(TariffSnapshotInput{
		Product: product, FirmID: 7, Origin: "IN", Dest: "GB", Actor: actor,
	}, "fta")
	if err != nil {
		t.Fatalf("ApplyTariffToPnL failed: %v", err)
	}
	if res.NewCustomsFees != 1920 || res.DealCosts.CustomsFees != 1920 {
		t.Fatalf("expected 1920 customs fees, got %+v", res)
	}

	// 3. Re-list snapshots -> should have 2 append-only rows (newest first)
	snaps, err := piSvc.ListTariffSnapshots(product.ID)
	if err != nil || len(snaps) != 2 {
		t.Fatalf("expected 2 append-only snapshots, got %d err=%v", len(snaps), err)
	}

	// 4. Ledger should have 2 immutable hash-chained events
	var acts []models.DealActivity
	db.Where("product_id = ?", product.ID).Order("seq_no ASC").Find(&acts)
	if len(acts) != 2 {
		t.Fatalf("expected 2 ledger events, got %d", len(acts))
	}
	if acts[0].EventClass != models.EventClassComplianceAudit || acts[1].EventClass != models.EventClassSystemDiff {
		t.Fatalf("unexpected ledger event classes: %s, %s", acts[0].EventClass, acts[1].EventClass)
	}

	// 5. Reject specific duty auto-calculation (zero false-positive P&L corruption)
	_, _, _, keyRice := normalizeTradeIntelKey("IN", "GB", "100630")
	ftaSvc.writeFTAMemCache(keyRice, &TradeIntelligenceResult{
		FTA: &FTADetail{
			RateSource:     TariffSourceUKLive,
			FTARateSource:  TariffSourceUnavail,
			RawMFNText:     "£121.00 / 1,000 kg",
			DutyKind:       DutyKindSpecific,
			NationalHSCode: "1006.30.21.10",
		},
		FetchedAt: &now,
		ExpiresAt: &exp,
	}, now, time.Hour)
	riceProduct := product
	riceProduct.HsCode = "100630"
	if _, err := piSvc.ApplyTariffToPnL(TariffSnapshotInput{
		Product: riceProduct, FirmID: 7, Origin: "IN", Dest: "GB", Actor: actor,
	}, "mfn"); err == nil {
		t.Fatal("expected ApplyTariffToPnL to reject specific duty")
	}
}
