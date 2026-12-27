package service

import (
	"testing"
	"time"

	"exim-backend/internal/compliance"
	"exim-backend/internal/models"
)

func uintPtr(v uint) *uint { return &v }

func TestWorkspaceDocProjector_MultiShipmentAndLegacyIsolation(t *testing.T) {
	now := time.Now()
	s1 := uint(101)
	s2 := uint(102)

	product := models.LeadProduct{
		ID:                 500,
		ProductName:        "Industrial Solvent",
		HsCode:             "290511",
		OriginCountry:      "IN",
		DestinationCountry: "AU",
		PaymentMethod:      "Letter of Credit",
		Incoterm:           "CIF",
		TransportMode:      "Sea",
		PipelineStage:      6,
	}

	svc := &DocWorkspaceService{engine: compliance.NewDeterministicEngine()}

	// 1. Index generated docs: two versions for Shipment 1 CI + one unassigned legacy PL
	genDocs := []models.GeneratedDocument{
		{ID: 1, ProductID: 500, DocType: "ProformaInvoice", Version: 1, Status: "final"},
		{ID: 2, ProductID: 500, DocType: "CommercialInvoice", ShipmentID: &s1, Version: 1, Status: "draft"},
		{ID: 3, ProductID: 500, DocType: "CommercialInvoice", ShipmentID: &s1, Version: 2, Status: "final"},
		{ID: 4, ProductID: 500, DocType: "PackingList", ShipmentID: nil, Version: 1, Status: "final"}, // Legacy pre-split doc
	}
	genIdx := buildGeneratedDocIndex(genDocs)

	// 2. Index uploaded docs under slot aliases
	vaultDocs := []models.ProductDocument{
		{ID: 10, ProductID: 500, DocSlot: "lc", ShipmentID: nil, IsVerified: true, CreatedAt: now},
		{ID: 11, ProductID: 500, DocSlot: "certificate_of_analysis", ShipmentID: &s1, IsVerified: true, CreatedAt: now}, // alias -> coa
		{ID: 12, ProductID: 500, DocSlot: "gst_export_invoice", ShipmentID: &s1, IsVerified: false, CreatedAt: now},     // alias -> gst_tax_invoice
		{ID: 13, ProductID: 500, DocSlot: "shipping_bill", ShipmentID: nil, IsVerified: true, CreatedAt: now},          // Legacy pre-split upload
	}
	uploadIdx := buildUploadDocIndex(vaultDocs)

	// 3. Master Phases (1..2)
	masterCards := svc.buildUnifiedCardMap(&product, nil, "IN", "IN")
	hydrateCardStatuses(masterCards, genIdx, uploadIdx, nil, false, false)
	masterPhases := bucketAndSortPhases(masterCards, 1, 2, &product)
	if len(masterPhases) != 2 || masterPhases[0].Phase != 1 || masterPhases[1].Phase != 2 {
		t.Fatalf("expected Master Phases [1,2], got %d phases", len(masterPhases))
	}
	if masterCards["proforma_invoice"].Status != "final" {
		t.Errorf("expected Master PI status=final, got %s", masterCards["proforma_invoice"].Status)
	}
	if masterCards["lc"].Status != "verified" {
		t.Errorf("expected Master LC status=verified, got %s", masterCards["lc"].Status)
	}
	if _, ok := masterCards["lc_compliance_report"]; !ok {
		t.Errorf("expected lc_compliance_report inside Master Phase 2")
	}
	if _, hasTT := masterCards["tt_receipt"]; hasTT {
		t.Errorf("Letter of Credit deal must NOT include tt_receipt in Master Phase 2")
	}

	// 4. Shipment 1 Phases (3..7): gets v2 CI, alias coa (verified), alias gst_tax_invoice (uploaded), plus legacy flags on PL & shipping_bill
	ship1Cards := svc.buildUnifiedCardMap(&product, &models.Shipment{ID: s1, TransportMode: "Sea"}, "IN", "IN")
	hydrateCardStatuses(ship1Cards, genIdx, uploadIdx, uintPtr(s1), true, false)

	if ship1Cards["commercial_invoice"].Status != "final" || ship1Cards["commercial_invoice"].GeneratedDoc.Version != 2 {
		t.Errorf("expected Shipment 1 CI v2 final, got %+v", ship1Cards["commercial_invoice"])
	}
	if ship1Cards["coa"].Status != "verified" {
		t.Errorf("expected alias certificate_of_analysis -> coa verified on Shipment 1, got %s", ship1Cards["coa"].Status)
	}
	if ship1Cards["gst_tax_invoice"].Status != "uploaded" {
		t.Errorf("expected alias gst_export_invoice -> gst_tax_invoice uploaded on Shipment 1, got %s", ship1Cards["gst_tax_invoice"].Status)
	}
	if ship1Cards["packing_list"].Status != "missing" || ship1Cards["packing_list"].LegacyGeneratedDoc == nil {
		t.Errorf("expected unassigned legacy PL flagged on multi-shipment without false positive generated status")
	}
	if ship1Cards["shipping_bill"].Status != "missing" || ship1Cards["shipping_bill"].LegacyVaultDoc == nil {
		t.Errorf("expected unassigned legacy shipping_bill flagged on multi-shipment without false positive upload status")
	}

	// 5. Shipment 2 Phases (3..7): MUST be strictly isolated (CI missing, coa missing, gst_tax_invoice missing!)
	ship2Cards := svc.buildUnifiedCardMap(&product, &models.Shipment{ID: s2, TransportMode: "Sea"}, "IN", "IN")
	hydrateCardStatuses(ship2Cards, genIdx, uploadIdx, uintPtr(s2), true, false)

	if ship2Cards["commercial_invoice"].Status != "missing" {
		t.Errorf("Shipment 2 leaked Shipment 1 CI: got %s", ship2Cards["commercial_invoice"].Status)
	}
	if ship2Cards["coa"].Status != "missing" {
		t.Errorf("Shipment 2 leaked Shipment 1 CoA: got %s", ship2Cards["coa"].Status)
	}
	if ship2Cards["gst_tax_invoice"].Status != "missing" {
		t.Errorf("Shipment 2 leaked Shipment 1 GST Invoice: got %s", ship2Cards["gst_tax_invoice"].Status)
	}

	// 6. Single-shipment deal (allowLegacyFallback = true): legacy unassigned PL and shipping_bill resolve cleanly
	singleCards := svc.buildUnifiedCardMap(&product, &models.Shipment{ID: s1, TransportMode: "Sea"}, "IN", "IN")
	hydrateCardStatuses(singleCards, genIdx, uploadIdx, uintPtr(s1), false, true)
	if singleCards["packing_list"].Status != "final" {
		t.Errorf("single-shipment legacy fallback failed for PL: got %s", singleCards["packing_list"].Status)
	}
	if singleCards["shipping_bill"].Status != "verified" {
		t.Errorf("single-shipment legacy fallback failed for shipping_bill: got %s", singleCards["shipping_bill"].Status)
	}
}
