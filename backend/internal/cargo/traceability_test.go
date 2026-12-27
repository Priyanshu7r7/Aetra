package cargo

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"exim-backend/internal/models"

	"github.com/xuri/excelize/v2"
)

func TestParseAndMergeRanges_MergesAdjacentAndOverlapping(t *testing.T) {
	meta, err := ParseAndMergeRanges("IN-MH-0001 to IN-MH-0120, IN-MH-0100 to IN-MH-0200")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if meta.Count != 200 {
		t.Errorf("expected count 200, got %d", meta.Count)
	}
	if meta.NormalizedRef != "IN-MH-0001 to IN-MH-0200" {
		t.Errorf("expected merged normalized ref 'IN-MH-0001 to IN-MH-0200', got %q", meta.NormalizedRef)
	}
	if !meta.OverlapMerged {
		t.Errorf("expected OverlapMerged=true")
	}

	// Non-contiguous adjacent segments should merge too
	adj, err := ParseAndMergeRanges("TAG-001 to TAG-050; TAG-051 to TAG-100")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if adj.Count != 100 || adj.NormalizedRef != "TAG-001 to TAG-100" {
		t.Errorf("expected adjacent merge to 100 tags 'TAG-001 to TAG-100', got count=%d ref=%q", adj.Count, adj.NormalizedRef)
	}
}

func TestParseAndMergeRanges_HyphenAndShorthandAndErrors(t *testing.T) {
	short, err := ParseAndMergeRanges("IN-MH-0001 to 0200")
	if err != nil || short.Count != 200 || short.NormalizedRef != "IN-MH-0001 to IN-MH-0200" {
		t.Fatalf("shorthand range failed: meta=%+v err=%v", short, err)
	}

	hy, err := ParseAndMergeRanges("9001430001-9001430010")
	if err != nil || hy.Count != 10 {
		t.Fatalf("numeric hyphen range failed: meta=%+v err=%v", hy, err)
	}

	if _, err := ParseAndMergeRanges("IN-0200 to IN-0100"); err == nil {
		t.Errorf("expected reversed range to fail")
	}
	if _, err := ParseAndMergeRanges("IN-0001 to US-0100"); err == nil {
		t.Errorf("expected mismatched prefix range to fail")
	}
}

func TestParseIdentifierManifest_DeduplicatesCSVInLinearTime(t *testing.T) {
	csvBody := strings.Join([]string{
		"Sr No,Ear Tag ID,Breed,Age",
		"1,IN-MH-0001,Jamnapari,12",
		"2,IN-MH-0002,Jamnapari,12",
		"3,IN-MH-0002,Jamnapari,12", // duplicate
		"4,IN-MH-0003,Jamnapari,11",
	}, "\n")

	meta, err := ParseIdentifierManifest(strings.NewReader(csvBody), 3)
	if err != nil {
		t.Fatalf("unexpected manifest error: %v", err)
	}
	if meta.Count != 3 {
		t.Errorf("expected 3 unique IDs, got %d", meta.Count)
	}
	if meta.DuplicateCount != 1 {
		t.Errorf("expected 1 duplicate flagged, got %d", meta.DuplicateCount)
	}
	if meta.FirstID != "IN-MH-0001" || meta.LastID != "IN-MH-0003" {
		t.Errorf("unexpected bounds: %s .. %s", meta.FirstID, meta.LastID)
	}
	if meta.ParityStatus != "MATCHED" {
		t.Errorf("expected ParityStatus MATCHED, got %s", meta.ParityStatus)
	}
}

func TestParseIdentifierManifestStream_XLSXAndPagination(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	_ = f.SetSheetRow("Sheet1", "A1", &[]interface{}{"Sr", "Ear Tag ID", "Microchip", "Pen", "Notes"})
	for i := 1; i <= 85; i++ {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		_ = f.SetSheetRow("Sheet1", cell, &[]interface{}{
			i,
			formatNumberToken("IN-MH-", 4, int64(i)),
			formatNumberToken("900143000", 4, int64(i)),
			"Pen 1",
			"12m",
		})
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatalf("write xlsx: %v", err)
	}

	res, err := ParseIdentifierManifestStream(&buf, "goats.xlsx", 85)
	if err != nil {
		t.Fatalf("parse xlsx failed: %v", err)
	}
	if res.Meta.Count != 85 || len(res.Rows) != 85 {
		t.Fatalf("expected 85 rows from XLSX, got count=%d rows=%d", res.Meta.Count, len(res.Rows))
	}
	if res.Rows[0].SecondaryID != "9001430000001" || res.Rows[0].Group != "Pen 1" {
		t.Errorf("unexpected extracted columns: %+v", res.Rows[0])
	}

	pages := BuildContinuationPages(res.Rows, 40)
	if len(pages) != 3 {
		t.Fatalf("expected 3 continuation pages (40+40+5), got %d", len(pages))
	}
	if pages[0].DisplayPage != 2 || pages[2].DisplayPage != 4 || pages[2].TotalDocPages != 4 || !pages[2].IsLastPage || pages[2].SubTotalCount != 5 {
		t.Errorf("unexpected pagination metadata: first=%+v last=%+v", pages[0], pages[2])
	}

	expanded, err := ExpandRangeToManifestRows("IN-MH-0001 to IN-MH-0200", 500)
	if err != nil || len(expanded) != 200 {
		t.Fatalf("expected 200 expanded rows, got len=%d err=%v", len(expanded), err)
	}
}

func TestResolveShipmentTraceability_SplitShipments(t *testing.T) {
	prod := &models.LeadProduct{HsCode: "010420", ProductName: "Live Goats"}
	shipA := &models.Shipment{
		ShipmentQty:      100,
		TraceabilityMode: TraceModeRange,
		TraceabilityRef:  "IN-MH-0001 to IN-MH-0100",
	}
	resA := ResolveShipmentTraceability(shipA, prod)
	if !strings.Contains(resA.InvoiceClause, "IN-MH-0001 to IN-MH-0100 (100 Head)") {
		t.Errorf("unexpected invoice clause for shipA: %q", resA.InvoiceClause)
	}

	shipB := &models.Shipment{
		ShipmentQty:      100,
		TraceabilityMode: TraceModeManifest,
		TraceabilityRef:  "IN-MH-0101 to IN-MH-0200",
		TraceabilityMeta: []byte(`{"count":100,"annex_attached":true,"manifest_doc_name":"Vet_Annex_B.pdf"}`),
	}
	resB := ResolveShipmentTraceability(shipB, prod)
	if !strings.Contains(resB.PackingClause, "As per Attached Schedule") {
		t.Errorf("unexpected packing clause for shipB: %q", resB.PackingClause)
	}
}

func TestTraceabilityConfigForHS_ThreeTierSeparation(t *testing.T) {
	rice := TraceabilityConfigForHS("100630")
	if rice.TrackingTier != TrackingTierLot {
		t.Errorf("expected rice HS 100630 to be LOT tier, got %s", rice.TrackingTier)
	}
	if strings.Contains(strings.ToLower(rice.AnnexHint), "slaughter") {
		t.Errorf("rice annex hint must not mention slaughter: %q", rice.AnnexHint)
	}

	meat := TraceabilityConfigForHS("020410")
	if meat.TrackingTier != TrackingTierLot || !strings.Contains(meat.Label, "Halal") {
		t.Errorf("expected meat HS 020410 Halal LOT tier, got %+v", meat)
	}

	furniture := TraceabilityConfigForHS("940360")
	if furniture.TrackingTier != TrackingTierNone {
		t.Errorf("expected general furniture HS 940360 to be NONE tier, got %s", furniture.TrackingTier)
	}

	shipRice := &models.Shipment{
		ShipmentQty:      250000,
		TraceabilityMode: TraceModeRange,
		TraceabilityRef:  "LOT-2026-01 to LOT-2026-03",
	}
	resRice := ResolveShipmentTraceability(shipRice, &models.LeadProduct{HsCode: "100630", ProductName: "White Rice"})
	if resRice.Meta.ParityStatus != "UNSPECIFIED" {
		t.Errorf("expected LOT cargo to skip weight-quantity parity mismatch warning, got %s", resRice.Meta.ParityStatus)
	}
	if strings.Contains(resRice.InvoiceClause, "Lots)") {
		t.Errorf("expected Page 1 LOT clause not to append '(3 Lots)' unit count badge, got %q", resRice.InvoiceClause)
	}
}

func TestTraceabilityCatalog_All97Chapters4And6DigitOverridesAndSync(t *testing.T) {
	// 1. Verify backend and frontend catalog JSON stay 100% byte-synchronized
	frontendJSONPath := filepath.Join("..", "..", "..", "frontend", "src", "app", "core", "constants", "hs_traceability_catalog.json")
	if fb, err := os.ReadFile(frontendJSONPath); err == nil {
		if !bytes.Equal(bytes.TrimSpace(fb), bytes.TrimSpace(hsTraceabilityCatalogRaw)) {
			t.Fatalf("frontend hs_traceability_catalog.json drifted from backend/internal/cargo/hs_traceability_catalog.json")
		}
	}

	// 2. Verify every HS chapter 01..97 has explicit O(1) mapping
	for ch := 1; ch <= 97; ch++ {
		if !hsChapterHasEntry[ch] {
			t.Errorf("HS chapter %02d missing from hsChapterTable", ch)
		}
		code := fmt.Sprintf("%02d99.00", ch)
		p := TraceabilityConfigForHS(code)
		if p.TrackingTier == "" || p.Label == "" || p.SingularUnit == "" {
			t.Errorf("HS chapter %02d returned incomplete profile: %+v", ch, p)
		}
	}

	// 3. Verify 6-digit, 4-digit, and 2-digit global trade specificity
	if p := TraceabilityConfigForHS("8703.23.19"); p.TrackingTier != TrackingTierSerial || !strings.Contains(p.Label, "VIN") {
		t.Errorf("expected HS 8703 vehicles to use SERIAL VIN, got %+v", p)
	}
	if p := TraceabilityConfigForHS("870830"); p.TrackingTier != TrackingTierLot {
		t.Errorf("expected HS 8708 brake pads to override to LOT, got %+v", p)
	}
	if p := TraceabilityConfigForHS("9018.12"); p.TrackingTier != TrackingTierSerial || !strings.Contains(p.Label, "UDI") {
		t.Errorf("expected HS 9018.12 diagnostic scanner to use SERIAL UDI, got %+v", p)
	}
	if p := TraceabilityConfigForHS("9018.31"); p.TrackingTier != TrackingTierLot {
		t.Errorf("expected HS 9018.31 disposable syringes to override to LOT, got %+v", p)
	}
	if p := TraceabilityConfigForHS("4011.10"); p.TrackingTier != TrackingTierSerial {
		t.Errorf("expected HS 4011 tyres to override to SERIAL, got %+v", p)
	}
	if p := TraceabilityConfigForHS("8525.89"); p.TrackingTier != TrackingTierSerial {
		t.Errorf("expected HS 8525 CCTV to resolve SERIAL, got %+v", p)
	}
	if p := TraceabilityConfigForHS("710231"); p.TrackingTier != TrackingTierSerial {
		t.Errorf("expected HS 7102 diamonds to resolve SERIAL, got %+v", p)
	}

	// 4. Verify weight-unit guard prevents false mismatch on serialized steel coils sold in MT
	steelProd := &models.LeadProduct{HsCode: "720839", ProductName: "HR Steel Coils", EstimatedQtyUnit: "MT"}
	coilShip := &models.Shipment{ShipmentQty: 25, TraceabilityMode: TraceModeRange, TraceabilityRef: "HEAT-0101 to HEAT-0105"}
	res := ResolveShipmentTraceability(coilShip, steelProd)
	if res.Meta.ParityStatus != "UNSPECIFIED" {
		t.Errorf("expected MT weight deal not to emit MISMATCH parity for 5 coils vs 25 MT, got %s", res.Meta.ParityStatus)
	}
}

func BenchmarkParseAndMergeRanges(b *testing.B) {
	input := "IN-MH-0001 to IN-MH-0050, IN-MH-0051 to IN-MH-0120, IN-MH-0100 to IN-MH-0200"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := ParseAndMergeRanges(input); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParseIdentifierManifest(b *testing.B) {
	var sb strings.Builder
	sb.WriteString("Sr,Ear Tag ID\n")
	for i := 1; i <= 200; i++ {
		sb.WriteString("1,IN-MH-")
		sb.WriteString(strings.Repeat("0", 4-len("200")))
		sb.WriteByte(byte('0' + (i/100)%10))
		sb.WriteByte(byte('0' + (i/10)%10))
		sb.WriteByte(byte('0' + i%10))
		sb.WriteByte('\n')
	}
	payload := sb.String()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := ParseIdentifierManifest(strings.NewReader(payload), 200); err != nil {
			b.Fatal(err)
		}
	}
}
