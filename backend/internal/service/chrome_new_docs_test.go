package service

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestNewChromePDFTemplates_RenderValidPDFs(t *testing.T) {
	sample := map[string]interface{}{
		"doc_title":           "Test Doc",
		"doc_subtitle":        "Test Subtitle",
		"release_status":      "AUTHORIZED FOR COLLECTION",
		"seller_name":         "Aetra Global Exports Pvt Ltd",
		"seller_address":      "Pune, India",
		"seller_phone":        "+91-20-5555-0100",
		"seller_email":        "ops@aetra.test",
		"shipper_tax_id":      "IEC00112233",
		"handover_location":   "Gate 1, MIDC Pune",
		"collection_bay":      "Bay 01",
		"buyer_name":          "Dubai Grain Importers LLC",
		"buyer_address":       "Jebel Ali, Dubai",
		"destination_country": "AE",
		"origin_country":      "IN",
		"collecting_carrier":  "DHL Global Forwarding",
		"po_reference":        "PO-2026-01",
		"invoice_number":      "INV-2026-01",
		"pickup_window":       "08:00-17:00",
		"shipping_marks":      "AGRI 1-100",
		"product_name":        "US Long Grain White Rice",
		"hs_code":             "100630",
		"total_packages":      100,
		"package_type":        "PP Bags",
		"quantity":            "25,000 KG",
		"gross_weight":        "25,200 KG",
		"net_weight":          "25,000 KG",
		"cbm":                 "30.0",
		"currency":            "USD",
		"total_value":         "120,000.00",
		"notes":               "ICC Incoterms 2020 test clause.",
		"signatory_name":      "A. Kulkarni",
		"signatory_title":     "Export Manager",
		"date":                "04 December 2026",
		"verification_hash":   "ABC123DEF456",
		"statute":             "ICC Incoterms 2020",
		"incoterm":            "CIF",
		"incoterm_rule":       "CIF Jebel Ali — Incoterms 2020",
		"payment_method":      "Letter of Credit",
		"container_numbers":   "MSCU1122334 / Seal: SL9988",
		"docs_enclosed":       "Original B/L (3/3) • Commercial Invoice • Packing List • Marine Insurance Policy",
		"courier_tracking":    "Submitted to Negotiating Bank (UCP 600)",
		"insurance_status":    "SELLER-INSURED (CIF — 110% CARGO VALUE)",
		"insurance_policy_no": "MAR-POL-2026-8812",
		"transport_mode":      "Sea Freight",
		"carrier_name":        "MSC",
		"vessel_name":         "MSC AURORA",
		"voyage_number":       "V402W",
		"bl_awb_number":       "MSCU889911",
		"port_of_loading":     "Nhava Sheva",
		"port_of_destination": "Jebel Ali",
		"etd":                 "04 December 2026",
		"eta":                 "12 December 2026",
		"insurance_warning":   "Buyer must arrange marine cargo insurance.",
		"dispatch_method":     "Bank Courier",
		"rex_number":             "INREX99887766",
		"origin_criterion":       `"P"`,
		"origin_criterion_detail":"P — Wholly obtained agricultural product",
		"origin_scheme":          "European Union GSP Preferential Origin",
		"place_of_issue":         "Pune, India",
		"declared_value_display": "USD 120,000.00",
		"statement_text":         "The exporter Aetra Global Exports Pvt Ltd (Number of Registered Exporter: INREX99887766 (2)(3)(4)) declares preferential origin.",
		"validity_note":       "Valid 12 months.",
		"threshold_note":      "> EUR 6,000",
		"signature_rule_note": "Signature waived per EU Art. 92.",
		"shipper_name":        "Aetra Global Exports Pvt Ltd",
		"shipper_address":     "Pune, India",
		"consignee_name":      "Dubai Grain Importers LLC",
		"consignee_address":   "Jebel Ali, Dubai",
		"customs_authority":   "Australian Border Force (ABF)",
		"test_report_number":  "NATA-LAB-2026-881",
		"testing_laboratory":  "Sydney Materials Lab",
		"prohibited_minerals": []interface{}{
			map[string]interface{}{"name": "Chrysotile", "common": "White Asbestos", "cas_number": "CAS 12001-29-5", "status": "NOT DETECTED (<0.01%)"},
		},
		"containers": []interface{}{
			map[string]interface{}{"index": 1, "container_number": "MSCU3456789", "seal_number": "SL-5566", "container_type": "40' Standard FCL", "package_count": 500, "package_type": "PP Bags"},
		},
	}

	cases := []struct {
		name string
		fn   func(string, string, map[string]interface{}) ([]byte, error)
	}{
		{"WarehouseRelease", GenerateWarehouseReleasePDFWithChrome},
		{"ShippingAdvice", GenerateShippingAdvicePDFWithChrome},
		{"RexStatement", GenerateRexStatementPDFWithChrome},
		{"NonAsbestosDeclaration", GenerateNonAsbestosDeclarationPDFWithChrome},
	}

	for _, tc := range cases {
		pdf, err := tc.fn("TEST-001", "draft", sample)
		if err != nil {
			t.Fatalf("%s Chrome PDF failed: %v", tc.name, err)
		}
		if !bytes.HasPrefix(pdf, []byte("%PDF-")) || len(pdf) < 10000 {
			t.Fatalf("%s returned invalid/empty PDF (%d bytes)", tc.name, len(pdf))
		}
	}
}

func TestGeneratedDocService_UpdateDocumentDataScoped(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open sqlite db: %v", err)
	}
	if err := db.AutoMigrate(&models.FirmProfile{}, &models.Lead{}, &models.LeadProduct{}, &models.GeneratedDocument{}); err != nil {
		t.Fatalf("automigrate failed: %v", err)
	}

	firm := models.FirmProfile{UserID: 7, CompanyName: "Munnu Exports"}
	if err := db.Create(&firm).Error; err != nil {
		t.Fatalf("create firm: %v", err)
	}
	lead := models.Lead{FirmID: firm.ID, UserID: 7, ContactName: "Robert Chen"}
	if err := db.Create(&lead).Error; err != nil {
		t.Fatalf("create lead: %v", err)
	}
	prod := models.LeadProduct{LeadID: lead.ID, ProductName: "White Rice"}
	if err := db.Create(&prod).Error; err != nil {
		t.Fatalf("create product: %v", err)
	}

	doc := models.GeneratedDocument{
		ProductID:    prod.ID,
		DocType:      "WarehouseRelease",
		DocNumber:    "WHR-IN-MUNN-2026-0001",
		Version:      1,
		Status:       "draft",
		DocData:      `{"doc_number":"WHR-IN-MUNN-2026-0001","po_reference":"—","driver_name":"To be recorded at gate"}`,
		SnapshotData: `{"doc_number":"WHR-IN-MUNN-2026-0001"}`,
	}
	if err := db.Create(&doc).Error; err != nil {
		t.Fatalf("create doc: %v", err)
	}

	docRepo := repository.NewGeneratedDocRepository(db)
	firmRepo := repository.NewFirmRepository(db)
	leadRepo := repository.NewLeadRepository(db)
	docSvc := NewGeneratedDocService(docRepo, leadRepo, firmRepo, nil)

	updated, err := docSvc.UpdateDocumentDataScoped(doc.ID, 7, firm.ID, "firm_owner", map[string]interface{}{
		"po_reference":   "PO-AU-2026-991",
		"driver_name":    "Rajesh Kumar",
		"vehicle_reg":    "MH-12-TR-8841",
		"doc_number":     "HACKED-999", // immutable key must be ignored
	})
	if err != nil {
		t.Fatalf("UpdateDocumentDataScoped failed: %v", err)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(updated.DocData), &parsed); err != nil {
		t.Fatalf("unmarshal updated doc_data: %v", err)
	}
	if parsed["po_reference"] != "PO-AU-2026-991" {
		t.Errorf("expected po_reference PO-AU-2026-991, got %v", parsed["po_reference"])
	}
	if parsed["driver_name"] != "Rajesh Kumar" {
		t.Errorf("expected driver_name Rajesh Kumar, got %v", parsed["driver_name"])
	}
	if parsed["vehicle_reg"] != "MH-12-TR-8841" {
		t.Errorf("expected vehicle_reg MH-12-TR-8841, got %v", parsed["vehicle_reg"])
	}
	if parsed["doc_number"] != "WHR-IN-MUNN-2026-0001" {
		t.Errorf("expected immutable doc_number preserved, got %v", parsed["doc_number"])
	}

	// Finalized docs must reject inline mutation
	if err := db.Model(&doc).Update("status", "finalized").Error; err != nil {
		t.Fatalf("mark finalized: %v", err)
	}
	_, err = docSvc.UpdateDocumentDataScoped(doc.ID, 7, firm.ID, "firm_owner", map[string]interface{}{"driver_name": "Another"})
	if err == nil || !strings.Contains(err.Error(), "only draft documents") {
		t.Fatalf("expected error editing finalized document, got %v", err)
	}
}
