package service

import (
	"encoding/json"
	"strings"
	"testing"

	"exim-backend/internal/cargo"
	"exim-backend/internal/models"
	"exim-backend/internal/repository"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestShipmentTraceability_CanonicalIsolationAndManifestSync(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.FirmProfile{}, &models.Lead{}, &models.LeadProduct{}, &models.Shipment{}, &models.ProductDocument{}); err != nil {
		t.Fatalf("automigrate failed: %v", err)
	}
	_ = db.Exec("DROP INDEX IF EXISTS idx_shipments_firm_bl").Error

	firm := models.FirmProfile{UserID: 1, CompanyName: "Deccan Livestock Exports", FirmCountry: "IN", IECCode: "0312049581"}
	if err := db.Create(&firm).Error; err != nil {
		t.Fatalf("create firm: %v", err)
	}
	lead := models.Lead{FirmID: 1, ContactName: "Tariq", OrganizationName: "Gulf Farms LLC", BuyerCountry: "AE"}
	if err := db.Create(&lead).Error; err != nil {
		t.Fatalf("create lead: %v", err)
	}
	prod := models.LeadProduct{
		LeadID:           lead.ID,
		ProductName:      "Live Jamnapari Goats",
		HsCode:           "010420",
		EstimatedQty:     200,
		EstimatedQtyUnit: "Units",
	}
	if err := db.Create(&prod).Error; err != nil {
		t.Fatalf("create prod: %v", err)
	}

	shipA := models.Shipment{
		FirmID:           1,
		ProductID:        &prod.ID,
		ShipmentSeq:      1,
		ShipmentCode:     "A",
		BlNumber:         "BL-TEST-A",
		ShipmentQty:      100,
		TraceabilityMode: cargo.TraceModeRange,
		TraceabilityRef:  "IN-MH-0001 to IN-MH-0100",
	}
	normModeA, normRefA, normMetaA, err := normalizeShipmentTraceabilityForSave(&prod, shipA.ShipmentQty, shipA.TraceabilityMode, shipA.TraceabilityRef, nil)
	if err != nil {
		t.Fatalf("normalize A failed: %v", err)
	}
	shipA.TraceabilityMode, shipA.TraceabilityRef, shipA.TraceabilityMeta = normModeA, normRefA, normMetaA
	if err := db.Create(&shipA).Error; err != nil {
		t.Fatalf("create shipA: %v", err)
	}

	shipB := models.Shipment{
		FirmID:           1,
		ProductID:        &prod.ID,
		ShipmentSeq:      2,
		ShipmentCode:     "B",
		BlNumber:         "BL-TEST-B",
		ShipmentQty:      100,
		TraceabilityMode: cargo.TraceModeRange,
		TraceabilityRef:  "IN-MH-0101 to IN-MH-0150, IN-MH-0151 to IN-MH-0200",
	}
	normModeB, normRefB, normMetaB, err := normalizeShipmentTraceabilityForSave(&prod, shipB.ShipmentQty, shipB.TraceabilityMode, shipB.TraceabilityRef, nil)
	if err != nil {
		t.Fatalf("normalize B failed: %v", err)
	}
	shipB.TraceabilityMode, shipB.TraceabilityRef, shipB.TraceabilityMeta = normModeB, normRefB, normMetaB
	if err := db.Create(&shipB).Error; err != nil {
		t.Fatalf("create shipB: %v", err)
	}

	if shipB.TraceabilityRef != "IN-MH-0101 to IN-MH-0200" {
		t.Errorf("expected merged range for Shipment B, got %q", shipB.TraceabilityRef)
	}

	var metaB cargo.TraceabilityMeta
	if err := json.Unmarshal(shipB.TraceabilityMeta, &metaB); err != nil {
		t.Fatalf("failed unmarshal metaB: %v", err)
	}
	if metaB.Count != 100 || metaB.ParityStatus != "MATCHED" {
		t.Errorf("expected Shipment B count=100 MATCHED, got %+v", metaB)
	}

	dataA := BuildCanonicalTradeData(&firm, &lead, &prod, &shipA, "CommercialInvoice", "COMMERCIAL INVOICE", "CI-001-A", nil)
	dataB := BuildCanonicalTradeData(&firm, &lead, &prod, &shipB, "CommercialInvoice", "COMMERCIAL INVOICE", "CI-001-B", nil)

	clauseA, _ := dataA["traceability_clause"].(string)
	clauseB, _ := dataB["traceability_clause"].(string)
	if !strings.Contains(clauseA, "IN-MH-0001 to IN-MH-0100 (100 Head)") {
		t.Errorf("unexpected canonical clauseA: %q", clauseA)
	}
	if !strings.Contains(clauseB, "IN-MH-0101 to IN-MH-0200 (100 Head)") {
		t.Errorf("unexpected canonical clauseB: %q", clauseB)
	}

	// Verify uploading a CSV manifest for Shipment B updates its traceability metadata & ExtractedData
	docSvc := NewDocumentService(repository.NewLeadRepository(db), nil, nil, NewDealHealthService(repository.NewLeadRepository(db)))
	csvData := "Sr,Ear Tag ID,Breed\n1,IN-MH-0101,Jamnapari\n2,IN-MH-0102,Jamnapari\n"
	doc, err := docSvc.UploadAndAddProductDocument(prod.ID, 3, "ear_tags_b.csv", "id_manifest", "Vet annex CSV", nil, &shipB.ID, strings.NewReader(csvData))
	if err != nil {
		t.Fatalf("upload csv manifest failed: %v", err)
	}
	if !strings.Contains(string(doc.ExtractedData), "IN-MH-0101") {
		t.Errorf("expected CSV summary in ExtractedData, got %s", string(doc.ExtractedData))
	}

	var reloadedB models.Shipment
	if err := db.Where("id = ?", shipB.ID).First(&reloadedB).Error; err != nil {
		t.Fatalf("reload shipB: %v", err)
	}
	if !strings.Contains(string(reloadedB.TraceabilityMeta), "ear_tags_b.csv") {
		t.Errorf("expected shipment B traceability_meta to link ear_tags_b.csv, got %s", string(reloadedB.TraceabilityMeta))
	}
}
