package generators

import (
	"bytes"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"exim-backend/internal/models"
)

func TestNonAsbestosGenerator_FactoryResolution(t *testing.T) {
	for _, alias := range []string{"NonAsbestosDeclaration", "non_asbestos_declaration", "AsbestosFreeDeclaration", "nad"} {
		gen := GetGenerator(alias)
		if gen == nil {
			t.Fatalf("Expected non-nil generator for alias %q", alias)
		}
		if _, ok := gen.(*NonAsbestosGenerator); !ok {
			t.Errorf("Expected *NonAsbestosGenerator for %q, got %T", alias, gen)
		}
	}
}

func TestNonAsbestosGenerator_GenerateData_AustraliaABF(t *testing.T) {
	gen := &NonAsbestosGenerator{}

	ctx := &GenerationContext{
		DocNumber: "NAD-2026-TEST-01",
		TodayStr:  "01 December 2026",
		FirmProfile: models.FirmProfile{
			CompanyName:    "Acme Engineering Products Ltd",
			CompanyAddress: "402 Nariman Point, Mumbai, India",
			IECCode:        "0312049581",
			FirmCountry:    "IN",
		},
		Lead: models.Lead{
			OrganizationName: "Pacific Mining Machinery Pty Ltd",
			BuyerAddress:     "88 George Street, Sydney NSW 2000, Australia",
			BuyerCountry:     "AU",
		},
		Product: models.LeadProduct{
			ProductName:  "Industrial Cast Iron Butterfly Valves",
			HsCode:       "8481.80.30",
			GrossWeight:  12500,
			NetWeight:    12000,
		},
		Shipment: &models.Shipment{
			BlNumber:       "MEDU99887766",
			VesselName:     "MSC GÜLSÜN",
			VoyageNumber:   "042E",
			PortOfLoading:  "Nhava Sheva (INNSA)",
			PortOfDischarge: "Sydney (AUMSY)",
			PackageType:    "Wooden Crates",
			TotalPackages:  24,
			GrossWeight:    12500,
			NetWeight:      12000,
			WeightUnit:     "KGS",
			Containers: []models.ShipmentContainer{
				{
					ContainerNo:   "MSCU-1111222",
					EquipmentType: "40' High Cube Dry Standard",
				},
			},
		},
		ExtraData: map[string]string{
			"invoice_number": "INV-2026-0891",
		},
	}

	docData, mustFill := gen.GenerateData(ctx)
	if len(mustFill) > 0 {
		t.Fatalf("Expected no missing critical fields, got: %v", mustFill)
	}

	// 1. Verify Basic Metadata
	if docData["doc_number"] != "NAD-2026-TEST-01" {
		t.Errorf("Unexpected doc_number: %v", docData["doc_number"])
	}
	if docData["doc_title"] != "STATUTORY DECLARATION OF NIL ASBESTOS CONTENT" {
		t.Errorf("Unexpected doc_title: %v", docData["doc_title"])
	}

	// 2. Verify Australia & ABF Context Resolution
	if docData["destination_country"] != "Australia" {
		t.Errorf("Expected destination_country 'Australia', got: %v", docData["destination_country"])
	}
	auth, _ := docData["customs_authority"].(string)
	if !strings.Contains(auth, "Australian Border Force") {
		t.Errorf("Expected customs_authority to contain 'Australian Border Force', got: %v", auth)
	}

	// 3. Verify All 6 Prohibited Mineral Silicates
	minerals, ok := docData["prohibited_minerals"].([]AsbestosProhibitedMineral)
	if !ok || len(minerals) != 6 {
		t.Fatalf("Expected exactly 6 prohibited mineral silicates, got: %v", len(minerals))
	}
	foundChrysotile := false
	for _, m := range minerals {
		if strings.Contains(m.Name, "Chrysotile") && m.CasNumber == "CAS 12001-29-5" {
			foundChrysotile = true
			break
		}
	}
	if !foundChrysotile {
		t.Errorf("Expected Chrysotile CAS 12001-29-5 in prohibited minerals list")
	}

	// 4. Verify Container Isolation
	containers, ok := docData["containers"].([]AsbestosContainerItem)
	if !ok || len(containers) != 1 {
		t.Fatalf("Expected exactly 1 container from shipment, got: %v", len(containers))
	}
	// 5. Verify Verification Hash & QR Link
	hashHex, ok := docData["verification_hash"].(string)
	if !ok || len(hashHex) != 64 {
		t.Fatalf("Expected 64-char SHA256 hex string for verification_hash, got: %v", hashHex)
	}
	qrURL, ok := docData["verification_qr_url"].(string)
	if !ok || !strings.Contains(qrURL, "/verify/nad/") {
		t.Errorf("Expected verification_qr_url containing '/verify/nad/', got: %v", qrURL)
	}
}

func TestNonAsbestosGenerator_Validate(t *testing.T) {
	gen := &NonAsbestosGenerator{}

	// Missing firm name & buyer name
	ctx := &GenerationContext{
		FirmProfile: models.FirmProfile{},
		Lead:        models.Lead{},
	}

	errs := gen.Validate(ctx)
	if len(errs) != 2 {
		t.Fatalf("Expected 2 validation errors for empty firm and buyer, got %d: %v", len(errs), errs)
	}
}

func TestNonAsbestosGenerator_TemplateRender(t *testing.T) {
	tmplPath := filepath.Join("..", "..", "templates", "non_asbestos_declaration.html")
	if _, err := os.Stat(tmplPath); os.IsNotExist(err) {
		t.Skipf("Template file not found at %s (skipping template test)", tmplPath)
	}

	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		t.Fatalf("Failed to parse non_asbestos_declaration.html: %v", err)
	}

	gen := &NonAsbestosGenerator{}
	ctx := &GenerationContext{
		DocNumber: "NAD-2026-TEST-RENDER",
		TodayStr:  "01 December 2026",
		FirmProfile: models.FirmProfile{
			CompanyName:    "Acme Engineering Products Ltd",
			CompanyAddress: "402 Nariman Point, Mumbai, India",
			IECCode:        "0312049581",
		},
		Lead: models.Lead{
			OrganizationName: "Pacific Mining Machinery Pty Ltd",
			BuyerAddress:     "88 George Street, Sydney NSW 2000, Australia",
			BuyerCountry:     "AU",
		},
		Product: models.LeadProduct{
			ProductName: "Industrial Cast Iron Butterfly Valves",
			HsCode:      "8481.80.30",
		},
		Shipment: &models.Shipment{
			BlNumber:       "MEDU99887766",
			VesselName:     "MSC GÜLSÜN",
			VoyageNumber:   "042E",
			PortOfLoading:  "Nhava Sheva (INNSA)",
			PortOfDischarge: "Sydney (AUMSY)",
			PackageType:    "Wooden Crates",
			TotalPackages:  24,
			GrossWeight:    12500,
			NetWeight:      12000,
			WeightUnit:     "KGS",
			Containers: []models.ShipmentContainer{
				{
					ContainerNo:   "MSCU-RENDER-01",
					EquipmentType: "40' High Cube Dry Standard",
				},
			},
		},
	}

	docData, _ := gen.GenerateData(ctx)

	type TemplateWrapper struct {
		DocNumber string
		Status    string
		D         map[string]interface{}
	}

	wrapper := TemplateWrapper{
		DocNumber: "NAD-2026-TEST-RENDER",
		Status:    "FINAL",
		D:         docData,
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, wrapper); err != nil {
		t.Fatalf("Failed to execute non_asbestos_declaration.html template: %v", err)
	}

	htmlOut := buf.String()
	for _, requiredFragment := range []string{
		"STATUTORY DECLARATION OF NIL ASBESTOS CONTENT",
		"ABF REG 4C COMPLIANT",
		"Chrysotile",
		"Amosite",
		"Crocidolite",
		"MSCU-RENDER-01",
		"ZERO (0.00%) ASBESTOS",
		"Revoxim Trade OS",
	} {
		if !strings.Contains(htmlOut, requiredFragment) {
			t.Errorf("Rendered HTML missing expected fragment: %q", requiredFragment)
		}
	}
}
