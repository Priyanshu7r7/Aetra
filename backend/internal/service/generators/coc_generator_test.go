package generators

import (
	"strings"
	"testing"

	"exim-backend/internal/models"
	"gorm.io/datatypes"
)

func TestCertificateOfConformityGenerator_GenerateData(t *testing.T) {
	gen := &CertificateOfConformityGenerator{}

	ctx := &GenerationContext{
		DocNumber: "COC-2026-TEST-01",
		TodayStr:  "27 November 2026",
		FirmProfile: models.FirmProfile{
			CompanyName:    "Acme Agro & Engineering Ltd",
			CompanyAddress: "Plot 10, Industrial Export Zone, Mumbai",
			IECCode:        "0312345678",
			FirmCountry:    "IN",
		},
		Lead: models.Lead{
			OrganizationName: "Al-Buraq Commercial Trading LLC",
			BuyerAddress:     "King Fahd Road, Riyadh, Saudi Arabia",
			BuyerCountry:     "SA",
		},
		Product: models.LeadProduct{
			ProductName:  "Premium Basmati Rice",
			HsCode:       "1006.30.20",
			EstimatedQty: 50,
		},
		ExtraData: map[string]string{
			"batch_lot_no":        "LOT-2026-RICE-99",
			"third_party_cert_no": "SAB-PCoC-2026-88129",
		},
	}

	docData, mustFill := gen.GenerateData(ctx)
	if len(mustFill) > 0 {
		t.Fatalf("Expected no missing critical fields, got: %v", mustFill)
	}

	// 1. Verify Basic Metadata
	if docData["doc_number"] != "COC-2026-TEST-01" {
		t.Errorf("Unexpected doc_number: %v", docData["doc_number"])
	}

	// 2. Verify O(k) Trie Standards Matching for Rice (HS 1006.30)
	standards, ok := docData["standards_list"].([]string)
	if !ok || len(standards) == 0 {
		t.Fatalf("Expected non-empty standards_list, got: %v", docData["standards_list"])
	}
	foundCodex := false
	for _, s := range standards {
		if strings.Contains(s, "Codex Alimentarius CXS 198-1995") || strings.Contains(s, "ISO 7301") {
			foundCodex = true
			break
		}
	}
	if !foundCodex {
		t.Errorf("Expected Rice standards from Trie, got: %v", standards)
	}

	// 3. Verify O(1) Regulatory Matrix Matching for Saudi Arabia (SA)
	if docData["reg_regime"] != "MANDATORY_THIRD_PARTY" {
		t.Errorf("Expected MANDATORY_THIRD_PARTY for SA, got: %v", docData["reg_regime"])
	}
	if docData["has_third_party_ref"] != true {
		t.Errorf("Expected has_third_party_ref to be true when third_party_cert_no is provided")
	}
	if docData["third_party_cert_no"] != "SAB-PCoC-2026-88129" {
		t.Errorf("Unexpected third_party_cert_no: %v", docData["third_party_cert_no"])
	}

	// 4. Verify Cryptographic SHA-256 Hash
	hashHex, ok := docData["verification_hash"].(string)
	if !ok || len(hashHex) != 64 {
		t.Errorf("Expected 64-char SHA-256 hex string, got: %v", hashHex)
	}
	qrURL, ok := docData["verification_qr_url"].(string)
	if !ok || !strings.Contains(qrURL, hashHex) {
		t.Errorf("Expected QR URL to contain hashHex, got: %v", qrURL)
	}
}

func TestCertificateOfConformityGenerator_OpenTradeCountry(t *testing.T) {
	gen := &CertificateOfConformityGenerator{}

	ctx := &GenerationContext{
		DocNumber: "COC-2026-TEST-02",
		TodayStr:  "27 November 2026",
		FirmProfile: models.FirmProfile{
			CompanyName: "Apex Precision Tools Inc",
			EinNumber:   "12-3456789",
			FirmCountry: "US",
		},
		Lead: models.Lead{
			OrganizationName: "Berlin Machine Werk GmbH",
			BuyerAddress:     "Industriestrasse 4, Berlin, Germany",
			BuyerCountry:     "DE",
		},
		Product: models.LeadProduct{
			ProductName: "Industrial CNC Milling Machine",
			HsCode:      "8459.61",
		},
		ExtraData: map[string]string{},
	}

	docData, _ := gen.GenerateData(ctx)

	// In Germany (DE / General Goods), standard SDoC is standard regime
	if docData["reg_regime"] != "STANDARD_SDOC" {
		t.Errorf("Expected STANDARD_SDOC for DE, got: %v", docData["reg_regime"])
	}
	if docData["has_third_party_ref"] != false {
		t.Errorf("Expected has_third_party_ref to be false for open trade without cert")
	}
}

func TestCertificateOfConformityGenerator_DestinationOverride(t *testing.T) {
	gen := &CertificateOfConformityGenerator{}

	// Buyer is registered in USA (Houston), but deal product & port of discharge is UAE (Jebel Ali, UAE)
	ctx := &GenerationContext{
		DocNumber: "COC-2026-TEST-03",
		TodayStr:  "27 November 2026",
		FirmProfile: models.FirmProfile{
			CompanyName: "Apex Agro Exports Ltd",
			IECCode:     "0312345678",
			FirmCountry: "IN",
		},
		Lead: models.Lead{
			OrganizationName: "Alpha Grain Exporters LLC",
			BuyerAddress:     "1200 Smith Street, Houston, TX 77002, United States",
			BuyerCountry:     "US",
		},
		Product: models.LeadProduct{
			ProductName:        "US Long Grain White Rice",
			HsCode:             "1006.30",
			DestinationCountry: "AE",
			DestinationPort:    "Jebel Ali, UAE",
		},
		ExtraData: map[string]string{},
	}

	docData, _ := gen.GenerateData(ctx)

	// Destination country MUST be resolved as AE (UAE), NOT US
	if docData["destination_country"] != "AE" {
		t.Errorf("Expected destination_country to be AE, got: %v", docData["destination_country"])
	}
	if docData["destination_country_name"] != "United Arab Emirates" {
		t.Errorf("Expected destination_country_name to be United Arab Emirates, got: %v", docData["destination_country_name"])
	}
}

func TestCertificateOfConformityGenerator_ContainersData(t *testing.T) {
	gen := &CertificateOfConformityGenerator{}

	containersJSON := `[{"container_no":"MSCU3456789","seal_no":"SL-5566","tare_weight":3800,"type":"20' Dry"}]`

	ctx := &GenerationContext{
		DocNumber: "COC-2026-TEST-04",
		TodayStr:  "27 November 2026",
		FirmProfile: models.FirmProfile{
			CompanyName: "Apex Agro Exports Ltd",
			IECCode:     "0312345678",
			FirmCountry: "IN",
		},
		Lead: models.Lead{
			OrganizationName: "Alpha Grain Exporters LLC",
			BuyerAddress:     "Dubai, UAE",
			BuyerCountry:     "AE",
		},
		Product: models.LeadProduct{
			ProductName:        "US Long Grain White Rice",
			HsCode:             "1006.30",
			DestinationCountry: "AE",
			DestinationPort:    "Jebel Ali, UAE",
		},
		Shipment: &models.Shipment{
			BlNumber:        "MSC-HOU-998877",
			PortOfLoading:   "Houston, USA",
			PortOfDischarge: "Jebel Ali, UAE",
			ContainersData:  datatypes.JSON(containersJSON),
		},
		ExtraData: map[string]string{},
	}

	docData, _ := gen.GenerateData(ctx)

	// Container & Seal MUST be extracted from ContainersData JSONB
	if docData["container_no"] != "MSCU3456789" {
		t.Errorf("Expected container_no to be MSCU3456789, got: %v", docData["container_no"])
	}
	if docData["seal_no"] != "SL-5566" {
		t.Errorf("Expected seal_no to be SL-5566, got: %v", docData["seal_no"])
	}
	if docData["destination_country"] != "AE" {
		t.Errorf("Expected destination_country to be AE, got: %v", docData["destination_country"])
	}
	if !strings.Contains(docData["reg_program_name"].(string), "MoIAT") {
		t.Errorf("Expected reg_program_name to contain MoIAT, got: %v", docData["reg_program_name"])
	}
}

