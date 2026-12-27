package service

import (
	"strings"
	"testing"

	"exim-backend/internal/compliance"
	"exim-backend/internal/models"

	"gorm.io/datatypes"
)

func TestResolveDocumentPermits_MergesDealAndFirmFallbackDeterministically(t *testing.T) {
	sb := compliance.SharedSchemaBuilder()
	firm := &models.FirmProfile{
		FirmCountry:    "IN",
		SectorLicenses: datatypes.JSON([]byte(`{"fssai_license_no":"10023022000111"}`)),
	}
	prod := &models.LeadProduct{
		ProductName:        "Basmati Rice",
		HsCode:             "100630",
		OriginCountry:      "IN",
		DestinationCountry: "AE",
		CategoryData: datatypes.JSON([]byte(`{
			"cepa_coo_reference": "CEPA-2026-889",
			"uae_food_import_ref": "DM-FIRS-551"
		}`)),
	}

	res := ResolveDocumentPermits(prod, firm, sb)
	if !strings.Contains(res.SellerPermits, "10023022000111") {
		t.Errorf("expected seller FSSAI fallback from FirmProfile, got %q", res.SellerPermits)
	}
	if !strings.Contains(res.ImporterPermits, "DM-FIRS-551") {
		t.Errorf("expected importer permit DM-FIRS-551, got %q", res.ImporterPermits)
	}
	if res.PreferentialCOORef != "CEPA-2026-889" {
		t.Errorf("expected preferential COO ref CEPA-2026-889, got %q", res.PreferentialCOORef)
	}
	if !strings.Contains(res.CombinedClause, "CEPA-2026-889") {
		t.Errorf("expected combined clause to contain CEPA ref, got %q", res.CombinedClause)
	}

	// Empty product.OriginCountry falls back safely to FirmProfile.FirmCountry
	prodNoOrigin := &models.LeadProduct{
		ProductName:        "Basmati Rice",
		HsCode:             "100630",
		DestinationCountry: "AE",
	}
	resFallback := ResolveDocumentPermits(prodNoOrigin, firm, sb)
	if !strings.Contains(resFallback.SellerPermits, "10023022000111") {
		t.Errorf("expected empty product origin to fall back to firm country and resolve FSSAI, got %q", resFallback.SellerPermits)
	}
}
