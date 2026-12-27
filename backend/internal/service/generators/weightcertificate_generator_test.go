package generators

import (
	"testing"

	"exim-backend/internal/models"
)

func TestWeightCertificateGenerator_Validation(t *testing.T) {
	gen := &WeightCertificateGenerator{}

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

func TestWeightCertificateGenerator_WeightCalculations(t *testing.T) {
	gen := &WeightCertificateGenerator{}

	ctx := &GenerationContext{
		DocData: make(map[string]interface{}),
		FirmProfile: models.FirmProfile{
			CompanyName:    "Apex Global Exports Ltd",
			CompanyAddress: "100 Port Road, Mumbai, India",
			Phone:          "+91 22 5555 0199",
			Email:          "export@apex.com",
			GSTIN:          "27AAACA1234A1Z5",
		},
		Lead: models.Lead{
			OrganizationName: "Dubai Grain Importers LLC",
			BuyerAddress:     "Jebel Ali Free Zone, Dubai, UAE",
		},
		Product: models.LeadProduct{
			ProductName:   "Indian Non-Basmati White Rice",
			HsCode:        "10063090",
			PackageType:   "50kg Polypropylene Bags",
			EstimatedQty:  50000,
			PaymentMethod: "Letter of Credit",
			LoadingPort:   "Nhava Sheva, India",
			DestinationPort: "Jebel Ali, UAE",
		},
		Shipment: &models.Shipment{
			BlNumber:        "MSC-HOU-998877",
			VesselName:      "MSC GÜLSÜN",
			VoyageNumber:    "V.112W",
			PortOfLoading:   "Nhava Sheva, India",
			PortOfDischarge: "Jebel Ali, UAE",
			NetWeight:       50000.0,
			GrossWeight:     50100.0,
			TotalPackages:   1000,
			Cbm:             60.0,
		},
	}

	docData, _ := gen.GenerateData(ctx)

	// Check net weight
	netKg, ok := docData["net_weight_kg"].(float64)
	if !ok || netKg != 50000.0 {
		t.Errorf("expected net_weight_kg 50000.0, got %v", docData["net_weight_kg"])
	}

	// Check gross weight
	grossKg, ok := docData["gross_weight_kg"].(float64)
	if !ok || grossKg != 50100.0 {
		t.Errorf("expected gross_weight_kg 50100.0, got %v", docData["gross_weight_kg"])
	}

	// Check tare weight (50100 - 50000 = 100)
	tareKg, ok := docData["tare_weight_kg"].(float64)
	if !ok || tareKg != 100.0 {
		t.Errorf("expected tare_weight_kg 100.0, got %v", docData["tare_weight_kg"])
	}

	// Check imperial conversion (50000 kg * 2.20462 = 110231 lbs)
	netLbs, ok := docData["net_weight_lbs"].(float64)
	if !ok || netLbs < 110200 || netLbs > 110250 {
		t.Errorf("unexpected net_weight_lbs value: %v", docData["net_weight_lbs"])
	}

	// Check CBM & CFT (60 CBM * 35.3147 = 2118.88 CFT)
	cft, ok := docData["cft"].(float64)
	if !ok || cft < 2118 || cft > 2120 {
		t.Errorf("unexpected cft value: %v", docData["cft"])
	}

	// Check containers
	containers, ok := docData["containers"].([]WeightContainerScheduleItem)
	if !ok || len(containers) == 0 {
		t.Errorf("expected at least 1 container, got %v", docData["containers"])
	}
}
