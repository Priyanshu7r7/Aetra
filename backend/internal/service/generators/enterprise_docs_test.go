package generators

import (
	"strings"
	"testing"

	"exim-backend/internal/models"
)

func TestWarehouseShippingRexGenerators_RealWorldFields(t *testing.T) {
	ctx := &GenerationContext{
		DocNumber:   "WRN-2026-001",
		TodayStr:    "04 December 2026",
		QtyWithUnit: "25,000 KG",
		FirmProfile: models.FirmProfile{
			CompanyName:    "Aetra Global Exports Pvt Ltd",
			CompanyAddress: "Plot 44, MIDC Industrial Estate, Pune, India",
			GenericTaxId:   "INREX99887766",
		},
		Lead: models.Lead{
			OrganizationName: "Dubai Grain Importers LLC",
			BuyerAddress:     "Jebel Ali Free Zone, Dubai, UAE",
		},
		Product: models.LeadProduct{
			ID:                 44,
			ProductName:        "US Long Grain White Rice",
			HsCode:             "100630",
			OriginCountry:      "IN",
			DestinationCountry: "AE",
			Incoterm:           "CFR",
			PaymentMethod:      "Letter of Credit",
			TransportMode:      "Sea",
		},
		Shipment: &models.Shipment{
			VesselName:      "MSC AURORA",
			VoyageNumber:    "V402W",
			BlNumber:        "MSCU889911",
			PortOfLoading:   "Nhava Sheva",
			PortOfDischarge: "Jebel Ali",
			CarrierScac:     "MSCU",
		},
		DocData:   map[string]interface{}{"seller_name": "Aetra Global Exports Pvt Ltd"},
		ExtraData: map[string]string{"signatory_name": "A. Kulkarni"},
	}

	wrData, _ := (&WarehouseReleaseGenerator{}).GenerateData(ctx)
	if wrData["release_status"] != "AUTHORIZED FOR COLLECTION" {
		t.Errorf("expected release_status AUTHORIZED FOR COLLECTION, got %v", wrData["release_status"])
	}
	if !strings.Contains(wrData["notes"].(string), "EXW") {
		t.Errorf("expected EXW risk transfer note, got %v", wrData["notes"])
	}
	if wrData["verification_hash"] == "" {
		t.Errorf("expected non-empty verification_hash")
	}

	ctx.DocData = map[string]interface{}{"seller_name": "Aetra Global Exports Pvt Ltd"}
	saData, _ := (&ShippingAdviceGenerator{}).GenerateData(ctx)
	if !strings.Contains(saData["incoterm_rule"].(string), "CFR") {
		t.Errorf("expected CFR incoterm rule, got %v", saData["incoterm_rule"])
	}
	if !strings.Contains(strings.ToUpper(saData["insurance_warning"].(string)), "NOT PROCURED TRANSIT") {
		t.Errorf("expected explicit CFR/CPT insurance notice, got %v", saData["insurance_warning"])
	}

	// Verify CIF explicitly confirms Seller HAS arranged 110% marine insurance (never NOT PROCURED)
	cifCtx := *ctx
	cifCtx.Product.Incoterm = "CIF"
	cifCtx.DocData = map[string]interface{}{"seller_name": "Aetra Global Exports Pvt Ltd"}
	saCifData, _ := (&ShippingAdviceGenerator{}).GenerateData(&cifCtx)
	if !strings.Contains(strings.ToUpper(saCifData["insurance_warning"].(string)), "HAS ARRANGED AND PAID FOR TRANSIT CARGO INSURANCE") {
		t.Errorf("expected CIF insurance confirmation, got %v", saCifData["insurance_warning"])
	}
	if strings.Contains(strings.ToUpper(saCifData["insurance_warning"].(string)), "NOT PROCURED") {
		t.Errorf("CIF shipping advice must never say Seller has NOT procured transit insurance: %v", saCifData["insurance_warning"])
	}

	ctx.DocData = map[string]interface{}{"seller_name": "Aetra Global Exports Pvt Ltd", "currency": "USD", "total_value": "USD 4800.00"}
	rexData, missing := (&RexStatementGenerator{}).GenerateData(ctx)
	if len(missing) != 0 {
		t.Errorf("expected 0 missing REX fields when GenericTaxId contains REX, got %v", missing)
	}
	if !strings.Contains(rexData["statement_text"].(string), "INREX99887766") {
		t.Errorf("expected Annex 22-07 statement_text to embed REX number, got %v", rexData["statement_text"])
	}
	if rexData["declared_value_display"] != "USD 4800.00" {
		t.Errorf("expected non-duplicated declared_value_display USD 4800.00, got %v", rexData["declared_value_display"])
	}
}
