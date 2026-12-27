package service

import (
	"bytes"
	"strings"
	"testing"

	"exim-backend/internal/compliance"
	"exim-backend/internal/models"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestPhaseA_NarrativeCacheKeySeparatesShipmentTraits(t *testing.T) {
	wTrue := true
	wFalse := false

	kWood := buildNarrativeCacheKey("IN", "AE", "100630", ProductIntelligenceInput{
		TransportMode:    "SEA",
		Incoterm:         "CIF",
		HasWoodPackaging: &wTrue,
	})
	kNoWood := buildNarrativeCacheKey("IN", "AE", "100630", ProductIntelligenceInput{
		TransportMode:    "SEA",
		Incoterm:         "CIF",
		HasWoodPackaging: &wFalse,
	})
	kSample := buildNarrativeCacheKey("IN", "AE", "100630", ProductIntelligenceInput{
		TransportMode:    "AIR",
		Incoterm:         "EXW",
		HasWoodPackaging: &wFalse,
		IsSample:         true,
	})
	kHaz := buildNarrativeCacheKey("IN", "AE", "100630", ProductIntelligenceInput{
		TransportMode:    "SEA",
		Incoterm:         "CIF",
		HasWoodPackaging: &wTrue,
		IsHazardous:      true,
	})

	if kWood == kNoWood || kNoWood == kSample || kWood == kHaz {
		t.Fatalf("expected distinct narrative cache keys, got wood=%q noWood=%q sample=%q haz=%q", kWood, kNoWood, kSample, kHaz)
	}

	sampleNarr := buildDeterministicNarrative("India", "UAE", "Rice", "100630", nil, nil, nil, "Verify Required", ProductIntelligenceInput{IsSample: true})
	if !strings.Contains(strings.Join(sampleNarr.WorkflowSteps, " "), "Sample") {
		t.Fatalf("expected sample-specific checklist guidance, got %v", sampleNarr.WorkflowSteps)
	}
	woodNarr := buildDeterministicNarrative("India", "UAE", "Rice", "100630", nil, nil, nil, "Verify Required", ProductIntelligenceInput{HasWoodPackaging: &wTrue})
	if !strings.Contains(strings.Join(woodNarr.WorkflowSteps, " "), "ISPM-15") {
		t.Fatalf("expected ISPM-15 guidance when wood packaging is true, got %v", woodNarr.WorkflowSteps)
	}
	noWoodNarr := buildDeterministicNarrative("India", "UAE", "Rice", "100630", nil, nil, nil, "Verify Required", ProductIntelligenceInput{HasWoodPackaging: &wFalse})
	if strings.Contains(strings.Join(noWoodNarr.WorkflowSteps, " "), "ISPM-15") {
		t.Fatalf("expected NO ISPM-15 guidance when wood packaging is false, got %v", noWoodNarr.WorkflowSteps)
	}
}

func TestPhaseB_ConfidenceBadgeAndPDFReport(t *testing.T) {
	lvl, lbl, _ := computeConfidenceBadge(TariffSourceUKLive, DutyKindAdValorem, 1, 10, 2026, "Official Live · UK HMRC")
	if lvl != "official_verified" || lbl != "Official Government Data" {
		t.Fatalf("unexpected UK ad-valorem confidence: %s %s", lvl, lbl)
	}
	lvl, lbl, _ = computeConfidenceBadge(TariffSourceUKLive, DutyKindAdValorem, 5, 6, 2026, "Official Live · UK HMRC")
	if lvl != "verify_required" || !strings.Contains(lbl, "Sub-Code") {
		t.Fatalf("expected sub-code confirmation for multi-line HS6, got %s %s", lvl, lbl)
	}
	lvl, _, _ = computeConfidenceBadge(TariffSourceWITSLive, DutyKindAdValorem, 1, 6, 2024, "WITS Live · 2024")
	if lvl != "global_estimate" {
		t.Fatalf("expected global_estimate for WITS, got %s", lvl)
	}
	lvl, _, _ = computeConfidenceBadge(TariffSourceSimplyDuty, DutyKindAdValorem, 1, 6, 2026, "SimplyDuty API")
	if lvl != "verify_required" {
		t.Fatalf("expected verify_required for SimplyDuty commercial estimate, got %s", lvl)
	}

	mfn := 5.0
	vat := 5.0
	view := &ProductIntelligenceView{
		ProductID:            44,
		ProductName:          "Long Grain Rice",
		HsCode:               "100630",
		OriginCountry:        "IN",
		DestinationCountry:   "AE",
		OriginName:           "India",
		DestinationName:      "United Arab Emirates",
		ImportDutyPercent:    &mfn,
		VATPercent:           &vat,
		VATName:              "VAT",
		VATNote:              "Basic staples may differ.",
		VATYear:              2026,
		DutyKind:             DutyKindAdValorem,
		SourceLabel:          "WITS Live · 2024",
		ConfidenceLevel:      "global_estimate",
		ConfidenceLabel:      "Global Database Estimate",
		ConfidenceReason:     "Confirm final rate with broker.",
		ProhibitedStatus:     "Restricted",
		RequiredCertificates: []string{"Phytosanitary Certificate", "Certificate of Origin"},
		WorkflowSteps:        []string{"Step 1: Confirm HS code."},
		RemedyAdvisories:     []compliance.TradeRemedyAdvisory{{Kind: "export_restriction_watch", Label: "India Rice Export Controls", Reason: "Check DGFT notice."}},
		Sources:              ProductIntelligenceSources{Tariffs: TariffSourceWITSLive, Taxes: "standard_reference"},
	}
	snap := &models.TariffSnapshot{ID: 7, SnapshotSHA256: "abcdef1234567890abcdef1234567890"}
	pdfBytes, err := RenderComplianceReportPDF(view, snap)
	if err != nil {
		t.Fatalf("RenderComplianceReportPDF failed: %v", err)
	}
	if !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) || len(pdfBytes) < 800 {
		t.Fatalf("expected valid PDF bytes, got len=%d prefix=%q", len(pdfBytes), string(pdfBytes[:minInt(8, len(pdfBytes))]))
	}
}

func TestPhaseC_SelectExactHSCodeAndSubLineValidation(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.LeadProduct{}, &models.TariffSnapshot{}, &models.DealActivity{}, &models.TradeIntelligenceCache{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	prod := models.LeadProduct{ProductName: "Cotton T-Shirt", HsCode: "610910", OriginCountry: "IN", DestinationCountry: "GB", EstimatedQty: 1000, TargetPrice: 10, TargetCurrency: "USD"}
	if err := db.Create(&prod).Error; err != nil {
		t.Fatalf("create product: %v", err)
	}

	fta := NewFtaService(db, nil)
	fta.waterfall = &TariffWaterfall{
		witsLookup: func(reporter, partner, hsCode string) (WITSTariffResult, error) {
			return WITSTariffResult{Rate: 12.0, Year: 2024, Source: TariffSourceWITSLive}, nil
		},
	}
	pi := NewProductIntelligenceService(db, nil, nil, fta, nil)

	// Reject mismatched HS6 heading
	if _, err := pi.SelectExactHSCode(SelectExactHSInput{Product: prod, Origin: "IN", Dest: "GB", HSCode: "1006302110"}); err == nil {
		t.Fatal("expected error when selected code does not match existing HS6 heading")
	}
	// Reject 6-digit code
	if _, err := pi.SelectExactHSCode(SelectExactHSInput{Product: prod, Origin: "IN", Dest: "GB", HSCode: "610910"}); err == nil {
		t.Fatal("expected error for non 8-10 digit code")
	}

	res, err := pi.SelectExactHSCode(SelectExactHSInput{Product: prod, FirmID: 1, Origin: "IN", Dest: "GB", HSCode: "6109.10.00.10"})
	if err != nil {
		t.Fatalf("SelectExactHSCode failed: %v", err)
	}
	if res.HSCode != "6109100010" {
		t.Fatalf("expected locked digits 6109100010, got %q", res.HSCode)
	}
	var refreshed models.LeadProduct
	if err := db.First(&refreshed, prod.ID).Error; err != nil || refreshed.HsCode != "6109100010" {
		t.Fatalf("expected DB hs_code updated to 6109100010, got %q err=%v", refreshed.HsCode, err)
	}
	if res.Snapshot.SnapshotSHA256 == "" {
		t.Fatal("expected SHA-256 hash on lock snapshot")
	}
}

func TestPhaseDAndE_StandardVATAndRemedyWatch(t *testing.T) {
	ae, ok := compliance.LookupStandardVAT("AE")
	if !ok || ae.StandardRate == nil || *ae.StandardRate != 5 {
		t.Fatalf("expected AE 5%% headline VAT, got %+v ok=%v", ae, ok)
	}
	de, ok := compliance.LookupStandardVAT("DE")
	if !ok || de.StandardRate == nil || *de.StandardRate != 19 {
		t.Fatalf("expected DE 19%% headline VAT, got %+v ok=%v", de, ok)
	}
	uk, ok := compliance.LookupStandardVAT("UK")
	if !ok || uk.StandardRate == nil || *uk.StandardRate != 20 {
		t.Fatalf("expected UK alias -> GB 20%% VAT, got %+v ok=%v", uk, ok)
	}
	us, ok := compliance.LookupStandardVAT("US")
	if !ok || us.StandardRate != nil {
		t.Fatalf("expected US nil standard rate (no federal VAT), got %+v ok=%v", us, ok)
	}

	watches := compliance.EvaluateTradeRemedyWatches("IN", "100630")
	if len(watches) == 0 || !strings.Contains(watches[0].Label, "Rice") {
		t.Fatalf("expected India rice export control watch, got %+v", watches)
	}
	steel := compliance.EvaluateTradeRemedyWatches("CN", "720839")
	if len(steel) == 0 || steel[0].Kind != "anti_dumping_watch" {
		t.Fatalf("expected steel anti-dumping watch, got %+v", steel)
	}
	rem := buildRemedyAdvisories("IN", "100630", []string{"See heading 9903.88.03 (Section 301)."})
	if len(rem) < 2 || rem[0].Kind != "official_footnote" {
		t.Fatalf("expected official footnote + watch advisory, got %+v", rem)
	}
}

func TestExtractDeterministicFacts_SeparatesAgenciesFromLegalStatutes(t *testing.T) {
	matrix := &compliance.ComplianceMatrix{
		Checklist: []compliance.DocumentRequirement{
			{Name: "Commercial Invoice", IsMandatory: true, Statute: "UN CISG Art. 23 / ICC Model Contract"},
			{Name: "Balance Wire", IsMandatory: true, Statute: "SWIFT MT103 Credit Transfer"},
			{Name: "Import Permit", IsMandatory: true, Statute: "UAE MOCCAE / Dubai Customs Regulation"},
		},
	}
	certs, agencies, legalRefs, _ := extractDeterministicFacts(nil, matrix, "IN", "AE", "India", "United Arab Emirates")
	if len(certs) != 3 {
		t.Fatalf("expected 3 certs, got %v", certs)
	}
	for _, ag := range agencies {
		if strings.Contains(ag, "CISG") || strings.Contains(ag, "SWIFT") || strings.Contains(ag, "Act 1962") {
			t.Fatalf("legal statute leaked into clearing_agencies: %q (agencies=%v)", ag, agencies)
		}
	}
	if len(legalRefs) < 3 {
		t.Fatalf("expected legal statutes moved to legal_references, got %v", legalRefs)
	}
}
