package generators

import (
	"strings"
	"testing"

	"exim-backend/internal/models"
)

func TestBeneficiaryCertificateGenerator_Validation(t *testing.T) {
	gen := &BeneficiaryCertificateGenerator{}

	// Test 1: Empty context should fail validation
	ctxEmpty := &GenerationContext{}
	errs := gen.Validate(ctxEmpty)
	if len(errs) == 0 {
		t.Errorf("expected validation errors for empty context, got 0")
	}

	// Test 2: Context with Firm and Buyer should pass validation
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

func TestBeneficiaryCertificateGenerator_GenerateClauses(t *testing.T) {
	gen := &BeneficiaryCertificateGenerator{}

	ctx := &GenerationContext{
		DocData: make(map[string]interface{}),
		ExtraData: map[string]string{
			"include_advice_clause": "true",
		},
		FirmProfile: models.FirmProfile{
			CompanyName:    "Apex Global Exports Ltd",
			CompanyAddress: "Export Bhavan, Plot 42, Nhava Sheva, India",
			Phone:          "+91 22 2724 1000",
			Email:          "compliance@apexexports.com",
			TaxId1:         "03AABCA1234F1Z5",
		},
		Lead: models.Lead{
			OrganizationName: "Gulf Foodstuff Trading LLC",
			ContactName:      "Ahmed Al-Maktoum",
			BuyerAddress:     "PO Box 4521, Deira, Dubai, UAE",
			BuyerCountry:     "United Arab Emirates",
		},
		Product: models.LeadProduct{
			ProductName:   "Premium Indian Basmati Rice 1121",
			OriginCountry: "India",
			LcComplianceRecord: &models.LcComplianceRecord{
				LcNumber:    "LC-2026-DXB-9988",
				IssuingBank: "Emirates NBD PJSC, Dubai",
			},
		},
		Shipment: &models.Shipment{
			BlNumber:        "MSCU-DXB-987654",
			VesselName:      "MSC Gülsün",
			VoyageNumber:    "V.112W",
			PortOfLoading:   "Nhava Sheva (JNPT), India",
			PortOfDischarge: "Jebel Ali, UAE",
		},
	}

	docData, _ := gen.GenerateData(ctx)

	// Assert Core Identity
	if docData["beneficiary_name"] != "Apex Global Exports Ltd" {
		t.Errorf("expected beneficiary_name 'Apex Global Exports Ltd', got '%v'", docData["beneficiary_name"])
	}
	if docData["applicant_name"] != "Gulf Foodstuff Trading LLC" {
		t.Errorf("expected applicant_name 'Gulf Foodstuff Trading LLC', got '%v'", docData["applicant_name"])
	}
	if docData["lc_number"] != "LC-2026-DXB-9988" {
		t.Errorf("expected lc_number 'LC-2026-DXB-9988', got '%v'", docData["lc_number"])
	}
	if docData["issuing_bank"] != "Emirates NBD PJSC, Dubai" {
		t.Errorf("expected issuing_bank 'Emirates NBD PJSC, Dubai', got '%v'", docData["issuing_bank"])
	}
	if docData["bl_number"] != "MSCU-DXB-987654" {
		t.Errorf("expected bl_number 'MSCU-DXB-987654', got '%v'", docData["bl_number"])
	}

	// Assert Statement Clauses exist
	clauses, ok := docData["statement_clauses"].([]BeneficiaryStatementClause)
	if !ok {
		t.Fatalf("statement_clauses is not []BeneficiaryStatementClause, got %T", docData["statement_clauses"])
	}

	if len(clauses) == 0 {
		t.Fatalf("expected at least 1 statement clause, got 0")
	}

	// Verify categories present
	categoriesFound := make(map[string]bool)
	for _, c := range clauses {
		categoriesFound[c.Category] = true
	}

	if !categoriesFound["COURIER"] {
		t.Errorf("expected COURIER clause to be generated")
	}
	if !categoriesFound["VESSEL"] {
		t.Errorf("expected VESSEL seaworthiness/age clause to be generated")
	}
	if !categoriesFound["QUALITY"] {
		t.Errorf("expected QUALITY conformity clause to be generated")
	}
	if !categoriesFound["SHIPMENT_ADVICE"] {
		t.Errorf("expected SHIPMENT_ADVICE clause to be generated")
	}
}

func TestBeneficiaryCertificateGenerator_CustomVerbatimClause(t *testing.T) {
	gen := &BeneficiaryCertificateGenerator{}

	ctx := &GenerationContext{
		DocData: make(map[string]interface{}),
		FirmProfile: models.FirmProfile{
			CompanyName: "Apex Global Exports Ltd",
		},
		Lead: models.Lead{
			OrganizationName: "Gulf Foodstuff Trading LLC",
		},
		ExtraData: map[string]string{
			"custom_clause_text": "We hereby certify that goods shipped do not contain any Israeli origin parts or materials per Boycott Regulations.",
		},
	}

	docData, _ := gen.GenerateData(ctx)

	clauses, ok := docData["statement_clauses"].([]BeneficiaryStatementClause)
	if !ok {
		t.Fatalf("statement_clauses is not []BeneficiaryStatementClause, got %T", docData["statement_clauses"])
	}

	foundCustom := false
	for _, c := range clauses {
		if c.Category == "CUSTOM" {
			foundCustom = true
			if c.ContentText != "We hereby certify that goods shipped do not contain any Israeli origin parts or materials per Boycott Regulations." {
				t.Errorf("unexpected custom clause text: %s", c.ContentText)
			}
		}
	}

	if !foundCustom {
		t.Errorf("expected CUSTOM clause when custom_clause_text is supplied")
	}
}

func TestBeneficiaryCertificateGenerator_RealWorldCompliance(t *testing.T) {
	gen := &BeneficiaryCertificateGenerator{}

	ctx := &GenerationContext{
		DocData: make(map[string]interface{}),
		FirmProfile: models.FirmProfile{
			CompanyName: "Apex Global Exports Ltd",
		},
		Lead: models.Lead{
			OrganizationName: "Gulf Foodstuff Trading LLC",
		},
		Product: models.LeadProduct{
			PublicID:    "deal_28c052a9d7df6a35c7bfe29f",
			DealNumber:  1,
			ProductName: "Basmati Rice Grade A",
			HsCode:      "1006.30.20",
			EstimatedQty: 500,
			EstimatedQtyUnit: "MT",
		},
		Shipment: &models.Shipment{
			VesselName:   "MSC Gülsün",
			VoyageNumber: "V.112W",
			GrossWeight:  502.5,
			NetWeight:    500.0,
			WeightUnit:   "MT",
			TotalPackages: 10000,
			PackageType:  "Bags",
		},
		ExtraData: map[string]string{
			"vessel_age": "under 25 years", // Test stripping of 'under ' to avoid double comparative
		},
	}

	docData, _ := gen.GenerateData(ctx)

	// Check invoice number is NOT raw deal public ID
	invNo, ok := docData["invoice_number"].(string)
	if !ok || invNo == "" {
		t.Fatalf("expected non-empty invoice_number")
	}
	if invNo == "INV-deal_28c052a9d7df6a35c7bfe29f-1" {
		t.Errorf("invoice_number should not use raw deal UUID, got: %s", invNo)
	}

	// Check vessel clause grammar
	clauses := docData["statement_clauses"].([]BeneficiaryStatementClause)
	var vesselClause string
	for _, c := range clauses {
		if c.Category == "VESSEL" {
			vesselClause = c.ContentText
			break
		}
	}

	if vesselClause == "" {
		t.Fatalf("expected VESSEL clause")
	}
	if strings.Contains(vesselClause, "not exceeding under") {
		t.Errorf("found double comparative bug in vessel clause: %s", vesselClause)
	}
	if !strings.Contains(vesselClause, "not exceeding 25 years of age") {
		t.Errorf("expected 'not exceeding 25 years of age', got: %s", vesselClause)
	}

	// Check Consignment Particulars
	if docData["hs_code"] != "1006.30.20" {
		t.Errorf("expected hs_code '1006.30.20', got '%v'", docData["hs_code"])
	}
	if docData["declared_quantity"] != "500.00 MT" {
		t.Errorf("expected declared_quantity '500.00 MT', got '%v'", docData["declared_quantity"])
	}
	if docData["gross_weight"] != "502.50 MT" {
		t.Errorf("expected gross_weight '502.50 MT', got '%v'", docData["gross_weight"])
	}

	// Check Courier Schedule
	schedule, ok := docData["courier_document_schedule"].([]map[string]string)
	if !ok || len(schedule) == 0 {
		t.Errorf("expected non-empty courier_document_schedule")
	}
}
