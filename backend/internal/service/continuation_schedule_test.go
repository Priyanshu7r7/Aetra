package service

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"

	"github.com/glebarez/sqlite"
	"github.com/go-pdf/fpdf"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"gorm.io/gorm"
)

func buildDummyPDFBytes(t *testing.T, pages int, label string) []byte {
	t.Helper()
	pdf := fpdf.New("P", "mm", "A4", "")
	for i := 1; i <= pages; i++ {
		pdf.AddPage()
		pdf.SetFont("Arial", "B", 14)
		pdf.Cell(40, 10, label)
	}
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		t.Fatalf("failed building dummy pdf: %v", err)
	}
	return buf.Bytes()
}

func TestResolveShipmentContinuationBundle_SSOT200GoatsAndOptIn(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.FirmProfile{}, &models.Lead{}, &models.LeadProduct{}, &models.Shipment{}, &models.ProductDocument{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	_ = db.Exec("DROP INDEX IF EXISTS idx_shipments_firm_bl").Error

	lead := models.Lead{FirmID: 1, ContactName: "Tariq", OrganizationName: "Gulf Farms", BuyerCountry: "AE"}
	db.Create(&lead)
	prod := models.LeadProduct{LeadID: lead.ID, ProductName: "Live Goats", HsCode: "010420", EstimatedQty: 200, EstimatedQtyUnit: "Units"}
	db.Create(&prod)
	ship := models.Shipment{FirmID: 1, ProductID: &prod.ID, ShipmentSeq: 1, ShipmentCode: "A", BlNumber: "BL-SSOT-1", ShipmentQty: 200}
	db.Create(&ship)

	// Upload a 200-row CSV manifest ONCE (SSOT)
	var csvBuf strings.Builder
	csvBuf.WriteString("Sr,Ear Tag ID,Microchip,Pen,Age\n")
	for i := 1; i <= 200; i++ {
		csvBuf.WriteString(fmt.Sprintf("%d,IN-MH-%04d,900143000001,Pen 1,12m\n", i, i))
	}

	docSvc := NewDocumentService(repository.NewLeadRepository(db), nil, nil, NewDealHealthService(repository.NewLeadRepository(db)))
	doc, err := docSvc.UploadAndAddProductDocument(prod.ID, 3, "tags_200.csv", "id_manifest", "SSOT tags", nil, &ship.ID, strings.NewReader(csvBuf.String()))
	if err != nil {
		t.Fatalf("upload manifest: %v", err)
	}

	// Reload shipment updated by SSOT sync
	var updatedShip models.Shipment
	db.Where("id = ?", ship.ID).First(&updatedShip)

	// 1. PackingList defaults to IncludeAnnex=true -> 5 pages of 40 rows each (Pages 2..6)
	plData := map[string]interface{}{"hs_code": "010420", "traceability_ref": updatedShip.TraceabilityRef}
	plBundle := ResolveShipmentContinuationBundle(db, &prod, &updatedShip, "PackingList", plData)
	if !plBundle.IncludeAnnex || plBundle.TotalItems != 200 || len(plBundle.Pages) != 5 {
		t.Fatalf("expected PackingList SSOT 200 items across 5 pages, got %+v", plBundle)
	}
	if plBundle.ManifestDocID != doc.ID || !plBundle.Pages[4].IsLastPage || plBundle.Pages[4].DisplayPage != 6 {
		t.Errorf("unexpected last page metadata: %+v", plBundle.Pages[4])
	}
	ApplyContinuationBundleToDocData(plData, &prod, &updatedShip, plBundle)
	if clause, _ := plData["traceability_clause"].(string); !strings.Contains(clause, "Page 2–6") {
		t.Errorf("expected traceability_clause to cite Page 2–6, got %q", clause)
	}

	// 2. CommercialInvoice defaults to IncludeAnnex=false (1-page clean LC invoice)
	ciDefault := ResolveShipmentContinuationBundle(db, &prod, &updatedShip, "CommercialInvoice", map[string]interface{}{})
	if ciDefault.IncludeAnnex || len(ciDefault.Pages) != 0 {
		t.Errorf("expected CommercialInvoice default IncludeAnnex=false, got %+v", ciDefault)
	}

	// 3. CommercialInvoice with opt-in flag returns exact same SSOT 5 pages
	ciOptIn := ResolveShipmentContinuationBundle(db, &prod, &updatedShip, "CommercialInvoice", map[string]interface{}{"include_traceability_annex": "true"})
	if !ciOptIn.IncludeAnnex || len(ciOptIn.Pages) != 5 {
		t.Errorf("expected CommercialInvoice opt-in 5 continuation pages, got %+v", ciOptIn)
	}
}

func TestMergeAnnexPDFIfPresent_CombinesSignedVetPages(t *testing.T) {
	mainPDF := buildDummyPDFBytes(t, 1, "Packing List Page 1")
	annexPDF := buildDummyPDFBytes(t, 2, "MOCCAE Vet Annex Schedule")

	tmpDir := t.TempDir()
	annexPath := filepath.Join(tmpDir, "dummy_200_goats_ear_tags.pdf")
	if err := os.WriteFile(annexPath, annexPDF, 0644); err != nil {
		t.Fatalf("write temp pdf: %v", err)
	}

	merged, ok := MergeAnnexPDFIfPresent(mainPDF, annexPath)
	if !ok {
		t.Fatalf("expected MergeAnnexPDFIfPresent to succeed")
	}

	cnt, err := api.PageCount(context.Background(), bytes.NewReader(merged), nil)
	if err != nil {
		t.Fatalf("pdfcpu PageCount failed: %v", err)
	}
	if cnt != 3 {
		t.Errorf("expected merged PDF to have 3 pages (1 + 2), got %d", cnt)
	}

	// Ensure clean meta bytes exist check doesn't panic on empty path
	unchanged, didMerge := MergeAnnexPDFIfPresent(mainPDF, "")
	if didMerge || !bytes.Equal(unchanged, mainPDF) {
		t.Errorf("empty annex path must return mainPDF unchanged")
	}
}

func TestResolveShipmentContinuationBundle_LotCargoDoesNotAutoExpandRanges(t *testing.T) {
	rice := &models.LeadProduct{ProductName: "US Long Grain White Rice", HsCode: "100630"}
	ship := &models.Shipment{
		ShipmentQty:      250000,
		TraceabilityMode: "RANGE",
		TraceabilityRef:  "LOT-2026-01 to LOT-2026-03",
	}
	bundle := ResolveShipmentContinuationBundle(nil, rice, ship, "PackingList", map[string]interface{}{"hs_code": "100630"})
	if len(bundle.Pages) != 0 {
		t.Errorf("expected LOT tier Rice range without CSV upload not to auto-expand continuation pages, got %d pages", len(bundle.Pages))
	}
}
