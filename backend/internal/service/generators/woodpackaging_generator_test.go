package generators

import (
	"testing"

	"exim-backend/internal/models"
)

func TestWoodPackagingGenerator_Validation(t *testing.T) {
	gen := &WoodPackagingGenerator{}

	// Empty context should fail validation
	ctxEmpty := &GenerationContext{}
	errs := gen.Validate(ctxEmpty)
	if len(errs) == 0 {
		t.Errorf("expected validation errors for empty context, got 0")
	}

	// Valid context should pass
	ctxValid := &GenerationContext{
		FirmProfile: models.FirmProfile{
			CompanyName: "Apex Global Exports Ltd",
		},
		Lead: models.Lead{
			OrganizationName: "Gulf Foodstuff Trading LLC",
		},
	}
	errsValid := gen.Validate(ctxValid)
	if len(errsValid) != 0 {
		t.Errorf("expected 0 validation errors for valid context, got %d: %v", len(errsValid), errsValid)
	}
}

func TestWoodPackagingGenerator_AutoModeNonWood(t *testing.T) {
	gen := &WoodPackagingGenerator{}

	ctx := &GenerationContext{
		DocData: make(map[string]interface{}),
		FirmProfile: models.FirmProfile{
			CompanyName: "Apex Global Exports Ltd",
		},
		Lead: models.Lead{
			OrganizationName: "Sydney Grain Importers Pty Ltd",
			BuyerCountry:     "Australia",
		},
		Product: models.LeadProduct{
			ProductName: "Indian Basmati Rice",
			PackageType: "PP Bags (Polypropylene) — 50kg",
		},
		Shipment: &models.Shipment{
			PackageType:     "PP Bags",
			PortOfDischarge: "Sydney, Australia",
		},
	}

	docData, _ := gen.GenerateData(ctx)

	// Mode should auto-detect as NON_WOOD
	if docData["declaration_mode"] != "NON_WOOD" {
		t.Errorf("expected declaration_mode 'NON_WOOD', got '%v'", docData["declaration_mode"])
	}
	if docData["is_non_wood"] != true {
		t.Errorf("expected is_non_wood to be true")
	}
	if docData["is_daff_destination"] != true {
		t.Errorf("expected is_daff_destination to be true for Sydney, Australia")
	}
}

func TestWoodPackagingGenerator_AutoModeTreatedWood(t *testing.T) {
	gen := &WoodPackagingGenerator{}

	ctx := &GenerationContext{
		DocData: make(map[string]interface{}),
		FirmProfile: models.FirmProfile{
			CompanyName: "Apex Global Exports Ltd",
			IECCode:     "03AABCA1234F1Z5",
		},
		Lead: models.Lead{
			OrganizationName: "Houston Heavy Equipment LLC",
			BuyerCountry:     "United States",
		},
		Product: models.LeadProduct{
			ProductName: "Industrial Sluice Valves",
			PackageType: "Wooden Crates",
		},
		Shipment: &models.Shipment{
			PackageType:     "Wooden Crates",
			PortOfDischarge: "Houston, USA",
		},
	}

	docData, _ := gen.GenerateData(ctx)

	// Mode should auto-detect as TREATED_WOOD
	if docData["declaration_mode"] != "TREATED_WOOD" {
		t.Errorf("expected declaration_mode 'TREATED_WOOD', got '%v'", docData["declaration_mode"])
	}
	if docData["is_treated_wood"] != true {
		t.Errorf("expected is_treated_wood to be true")
	}
	if docData["ispm15_mark"] == "" {
		t.Errorf("expected non-empty ispm15_mark for treated wood")
	}
}
