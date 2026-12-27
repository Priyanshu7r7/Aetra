package service

import (
	"strings"
	"testing"

	"exim-backend/internal/compliance"
	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"exim-backend/internal/service/generators"

	"gorm.io/datatypes"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupDispatchTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.FirmProfile{}); err != nil {
		t.Fatalf("failed to automigrate FirmProfile: %v", err)
	}
	return db
}

func TestDispatchConsistency_ReadinessAndPermitsAndSyncGuard(t *testing.T) {
	db := setupDispatchTestDB(t)
	firmRepo := repository.NewFirmRepository(db)
	sb := compliance.SharedSchemaBuilder()

	firm := &models.FirmProfile{
		UserID:         42,
		FirmCountry:    "IN",
		IECCode:        "AABCX1234F",
		CompanyName:    "Mumbai Merchant Exports",
		SectorLicenses: datatypes.JSON([]byte(`{"fssai_license_no":"10023022000111"}`)),
	}
	if err := db.Create(firm).Error; err != nil {
		t.Fatalf("create firm: %v", err)
	}

	// 1. Third-country drop-ship (Firm=IN, Origin=US, Dispatch=US, Port=USLAX)
	// Readiness: RoDTEP ineligible; ShippingBillDataSheet drops Indian statutory fields in favor of exporter_tax_id
	dropProd := models.LeadProduct{
		ProductName:        "California Almonds",
		HsCode:             "080212",
		OriginCountry:      "US",
		DispatchCountry:    "US",
		DestinationCountry: "AE",
		LoadingPort:        "USLAX",
	}
	if _, _, rodtepOK := resolveReadinessJurisdiction(dropProd, *firm, nil); rodtepOK {
		t.Errorf("expected RoDTEP ineligible for US->AE drop-ship by IN firm")
	}
	crit, _ := getDocRequirements("RodtepClaimSheet", dropProd, *firm, nil)
	if len(crit) != 1 || crit[0] != "firm_country_in" {
		t.Errorf("expected RodtepClaimSheet blocked by firm_country_in gate, got %v", crit)
	}

	// Firm sync guard: US supplier FDA number on US->AE drop-ship MUST NOT pollute Indian FirmProfile.SectorLicenses
	usCat := datatypes.JSON([]byte(`{"fda_registration_no":"FDA-US-999888"}`))
	if err := SyncEligibleLicensesWithDispatch(firmRepo, nil, sb, 42, "firm_owner", "080212", "US", "US", "AE", usCat, []string{"fda_registration_no"}); err != nil {
		t.Fatalf("sync failed: %v", err)
	}
	reloadedFirm, _ := firmRepo.FindByUserID(42)
	if strings.Contains(string(reloadedFirm.SectorLicenses), "FDA-US-999888") {
		t.Errorf("foreign US FDA registration leaked into Indian FirmProfile: %s", string(reloadedFirm.SectorLicenses))
	}

	// Firm default prefill guard: Indian FSSAI must NOT leak onto Origin=US, Dispatch=US
	uiUS := sb.BuildSchemaWithDispatch("080212", "US", "US", "AE")
	usDefaults := ResolveSchemaFirmDefaults(reloadedFirm, uiUS)
	if len(usDefaults) != 0 {
		t.Errorf("expected zero IN defaults on US/US deal, got %v", usDefaults)
	}

	// 2. Mumbai Warehouse Re-Export (Firm=IN, Origin=US, Dispatch=IN, Port=INNSA)
	// RoDTEP remains ineligible because goods are US-origin!
	reexpProd := models.LeadProduct{
		ProductName:        "California Almonds (Repacked Mumbai)",
		HsCode:             "080212",
		OriginCountry:      "US",
		DispatchCountry:    "IN",
		DestinationCountry: "AE",
		LoadingPort:        "INNSA",
		CategoryData:       usCat,
	}
	if _, _, rodtepOK := resolveReadinessJurisdiction(reexpProd, *reloadedFirm, nil); rodtepOK {
		t.Errorf("expected RoDTEP ineligible when Origin=US even if Dispatch=IN")
	}

	// Prefill & ResolveDocumentPermits: dispatch_fssai_license_no MUST auto-fill from IN FirmProfile["fssai_license_no"]
	// AND ResolveDocumentPermits must emit BOTH US FDA (from deal) AND IN FSSAI (from FirmProfile fallback)!
	uiReexp := sb.BuildSchemaWithDispatch("080212", "US", "IN", "AE")
	reexpDefaults := ResolveSchemaFirmDefaults(reloadedFirm, uiReexp)
	if reexpDefaults["dispatch_fssai_license_no"] != "10023022000111" {
		t.Errorf("expected dispatch_fssai_license_no auto-filled to 10023022000111, got %v", reexpDefaults)
	}
	permits := ResolveDocumentPermits(&reexpProd, reloadedFirm, sb)
	if !strings.Contains(permits.SellerPermits, "FDA-US-999888") || !strings.Contains(permits.SellerPermits, "10023022000111") {
		t.Errorf("expected both US FDA and IN Re-Exporter FSSAI in SellerPermits, got %q", permits.SellerPermits)
	}

	// Explicit firm update via dispatch_fssai_license_no maps back to storage key "fssai_license_no" on FirmProfile
	reexpUpdatedCat := datatypes.JSON([]byte(`{"fda_registration_no":"FDA-US-999888","dispatch_fssai_license_no":"10023022000999"}`))
	if err := SyncEligibleLicensesWithDispatch(firmRepo, nil, sb, 42, "firm_owner", "080212", "US", "IN", "AE", reexpUpdatedCat, []string{"dispatch_fssai_license_no"}); err != nil {
		t.Fatalf("reexp sync failed: %v", err)
	}
	reloadedFirm2, _ := firmRepo.FindByUserID(42)
	if !strings.Contains(string(reloadedFirm2.SectorLicenses), "10023022000999") {
		t.Errorf("expected fssai_license_no updated from dispatch_fssai_license_no, got %s", string(reloadedFirm2.SectorLicenses))
	}

	// 3. Direct India Origin + Dispatch Export (Firm=IN, Origin=IN, Dispatch=IN) -> RoDTEP ELIGIBLE
	directIN := models.LeadProduct{
		ProductName:        "Indian Basmati Rice",
		HsCode:             "100630",
		OriginCountry:      "IN",
		DispatchCountry:    "IN",
		DestinationCountry: "AE",
		LoadingPort:        "INNSA",
	}
	if _, _, rodtepOK := resolveReadinessJurisdiction(directIN, *reloadedFirm2, nil); !rodtepOK {
		t.Errorf("expected RoDTEP eligible when BOTH Dispatch=IN and Origin=IN")
	}

	// 4. ShippingBillDataSheetGenerator & RodtepClaimSheetGenerator must follow Dispatch + Origin parity
	sbGen := &generators.ShippingBillDataSheetGenerator{}
	docDataUS, _ := sbGen.GenerateData(&generators.GenerationContext{
		FirmProfile: *reloadedFirm2,
		Product:     dropProd,
		DocData:     map[string]interface{}{"port_of_loading": "USLAX"},
		ExtraData:   map[string]string{},
		TodayStr:    "15 December 2026",
	})
	if docDataUS["doc_title"] != "EEI / AES FILING WORKSHEET" {
		t.Errorf("expected EEI / AES FILING WORKSHEET on US drop-ship by IN firm, got %v", docDataUS["doc_title"])
	}
	if !strings.Contains(strings.ToLower(strings.TrimSpace(docDataUS["rodtep_applicable"].(string))), "not applicable") {
		t.Errorf("expected RoDTEP not applicable on US drop-ship, got %v", docDataUS["rodtep_applicable"])
	}

	docDataReexp, _ := sbGen.GenerateData(&generators.GenerationContext{
		FirmProfile: *reloadedFirm2,
		Product:     reexpProd,
		DocData:     map[string]interface{}{"port_of_loading": "INNSA"},
		ExtraData:   map[string]string{},
		TodayStr:    "15 December 2026",
	})
	if !strings.Contains(docDataReexp["rodtep_applicable"].(string), "Not Eligible") {
		t.Errorf("expected RoDTEP Not Eligible on US-origin re-export via India, got %v", docDataReexp["rodtep_applicable"])
	}

	rodGen := &generators.RodtepClaimSheetGenerator{}
	if errs := rodGen.Validate(&generators.GenerationContext{FirmProfile: *reloadedFirm2, Product: dropProd}); len(errs) == 0 {
		t.Errorf("expected RodtepClaimSheetGenerator.Validate to block US->AE drop-ship")
	}
	if errs := rodGen.Validate(&generators.GenerationContext{FirmProfile: *reloadedFirm2, Product: reexpProd}); len(errs) == 0 {
		t.Errorf("expected RodtepClaimSheetGenerator.Validate to block US-origin re-export via IN")
	}
	if errs := rodGen.Validate(&generators.GenerationContext{FirmProfile: *reloadedFirm2, Product: directIN}); len(errs) != 0 {
		t.Errorf("expected RodtepClaimSheetGenerator.Validate to allow IN origin + IN dispatch, got %v", errs)
	}
}
