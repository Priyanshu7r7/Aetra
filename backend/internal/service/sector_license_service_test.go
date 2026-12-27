package service

import (
	"encoding/json"
	"testing"

	"exim-backend/internal/compliance"
	"exim-backend/internal/models"
	"exim-backend/internal/repository"

	"github.com/glebarez/sqlite"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

func TestSectorLicenseService_AutoLearnOverrideAndRBAC(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.FirmProfile{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	firmRepo := repository.NewFirmRepository(db)
	sb := compliance.SharedSchemaBuilder()

	firm := &models.FirmProfile{
		UserID:         7,
		CompanyName:    "Global Agro Exports",
		FirmCountry:    "IN",
		SectorLicenses: datatypes.JSON([]byte(`{}`)),
	}
	if err := firmRepo.Upsert(firm); err != nil {
		t.Fatalf("seed firm profile: %v", err)
	}

	// 0. Explicit opt-out (`[]string{}`) must NOT auto-learn even when FirmProfile is blank
	optOutCat := datatypes.JSON([]byte(`{"fssai_license_no": "99999999999999"}`))
	if err := SyncEligibleLicensesToFirm(firmRepo, nil, sb, 7, "firm_owner", "100630", "IN", "AE", optOutCat, []string{}); err != nil {
		t.Fatalf("sync opt-out: %v", err)
	}
	reloadedOptOut, _ := firmRepo.FindByUserID(7)
	if len(ResolveSchemaFirmDefaults(reloadedOptOut, sb.BuildSchema("100630", "IN", "AE"))) != 0 {
		t.Fatalf("expected empty opt-out slice to skip auto-learn")
	}

	// 1. First food deal (White Rice HS 100630, IN->AE): FSSAI auto-learns into FirmProfile; MOCCAE/CEPA must NOT leak into FirmProfile!
	deal1Cat := datatypes.JSON([]byte(`{
		"fssai_license_no": "10023022000111",
		"moccae_import_permit_no": "MOCCAE-99",
		"cepa_coo_reference": "CEPA-2026-01",
		"crop_year": "2026"
	}`))
	if err := SyncEligibleLicensesToFirm(firmRepo, nil, sb, 7, "firm_owner", "100630", "IN", "AE", deal1Cat, nil); err != nil {
		t.Fatalf("sync deal1: %v", err)
	}

	reloaded, _ := firmRepo.FindByUserID(7)
	uiRice := sb.BuildSchema("100630", "IN", "AE")
	defaults := ResolveSchemaFirmDefaults(reloaded, uiRice)
	if defaults["fssai_license_no"] != "10023022000111" {
		t.Fatalf("expected auto-learned FSSAI '10023022000111', got %+v", defaults)
	}
	if _, leaked := defaults["cepa_coo_reference"]; leaked {
		t.Errorf("deal_cert cepa_coo_reference must never be stored/resolved as firm default")
	}

	// 2. Merchant exporter override on Deal #2 (Mill B's FSSAI without explicit sync): must NOT overwrite existing firm default!
	deal2Cat := datatypes.JSON([]byte(`{"fssai_license_no": "22222222222222"}`))
	if err := SyncEligibleLicensesToFirm(firmRepo, nil, sb, 7, "firm_owner", "100630", "IN", "AE", deal2Cat, nil); err != nil {
		t.Fatalf("sync deal2: %v", err)
	}
	reloaded2, _ := firmRepo.FindByUserID(7)
	defaults2 := ResolveSchemaFirmDefaults(reloaded2, uiRice)
	if defaults2["fssai_license_no"] != "10023022000111" {
		t.Errorf("merchant override without explicit flag overwrote firm default: got %s", defaults2["fssai_license_no"])
	}

	// 3. RBAC check: junior operator cannot overwrite firm default even with explicit flag
	if err := SyncEligibleLicensesToFirm(firmRepo, nil, sb, 7, "viewer", "100630", "IN", "AE", deal2Cat, []string{"fssai_license_no"}); err != nil {
		t.Fatalf("sync viewer: %v", err)
	}
	reloaded3, _ := firmRepo.FindByUserID(7)
	defaults3 := ResolveSchemaFirmDefaults(reloaded3, uiRice)
	if defaults3["fssai_license_no"] != "10023022000111" {
		t.Errorf("unauthorized role modified firm default: got %s", defaults3["fssai_license_no"])
	}

	// 4. Firm owner explicit update overwrites FirmProfile default cleanly
	if err := SyncEligibleLicensesToFirm(firmRepo, nil, sb, 7, "firm_owner", "100630", "IN", "AE", deal2Cat, []string{"fssai_license_no"}); err != nil {
		t.Fatalf("explicit sync: %v", err)
	}
	reloaded4, _ := firmRepo.FindByUserID(7)
	var stored map[string]string
	_ = json.Unmarshal(reloaded4.SectorLicenses, &stored)
	if stored["fssai_license_no"] != "22222222222222" {
		t.Errorf("expected explicit overwrite to '22222222222222', got %+v", stored)
	}
}
