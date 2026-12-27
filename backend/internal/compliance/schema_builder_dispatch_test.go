package compliance

import (
	"testing"
)

func TestBuildSchemaWithDispatch_CollisionFreeReexportAndFTAIsolation(t *testing.T) {
	sb := SharedSchemaBuilder()

	// Case 1: US Almonds re-exported through India (Mumbai) to UAE (Dubai)
	schemaUSINAE := sb.BuildSchemaWithDispatch("080212", "US", "IN", "AE")
	props, ok := schemaUSINAE["properties"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected properties map in schema")
	}

	if _, ok := props["fda_registration_no"]; !ok {
		t.Errorf("expected US origin FDA registration field")
	}
	dispatchFSSAI, hasDispatchFSSAI := props["dispatch_fssai_license_no"].(map[string]interface{})
	if !hasDispatchFSSAI {
		t.Fatalf("expected namespaced dispatch_fssai_license_no when Dispatch=IN and Origin=US")
	}
	if dispatchFSSAI["source_license_key"] != "fssai_license_no" {
		t.Errorf("expected source_license_key=fssai_license_no, got %v", dispatchFSSAI["source_license_key"])
	}
	// FTA India-UAE CEPA must NOT appear because manufacturing origin is US, not IN
	if _, hasCEPA := props["cepa_coo_reference"]; hasCEPA {
		t.Errorf("expected cepa_coo_reference to be omitted when manufacturing Origin=US even if Dispatch=IN")
	}

	// Case 2: Shared generic slot collision test (Origin=PK, Dispatch=AF -> both resolve to origin_food_authority_no)
	schemaPKAF := sb.BuildSchemaWithDispatch("100630", "PK", "AF", "AE")
	propsPKAF := schemaPKAF["properties"].(map[string]interface{})
	if _, ok := propsPKAF["origin_food_authority_no"]; !ok {
		t.Errorf("expected PK origin slot origin_food_authority_no")
	}
	if d, ok := propsPKAF["dispatch_origin_food_authority_no"].(map[string]interface{}); !ok {
		t.Errorf("expected non-colliding dispatch_origin_food_authority_no for Dispatch=AF")
	} else if d["source_license_key"] != "origin_food_authority_no" {
		t.Errorf("expected source_license_key=origin_food_authority_no, got %v", d["source_license_key"])
	}

	// Case 3: Dual-license MEAT sector (Origin=AE, Dispatch=IN) preserves both IN exporter fields
	schemaAEIN := sb.BuildSchemaWithDispatch("020230", "AE", "IN", "SA")
	propsAEIN := schemaAEIN["properties"].(map[string]interface{})
	if _, ok := propsAEIN["dispatch_fssai_license_no"]; !ok {
		t.Errorf("expected dispatch_fssai_license_no for MEAT Dispatch=IN")
	}
	if _, ok := propsAEIN["dispatch_apeda_reg_no"]; !ok {
		t.Errorf("expected dispatch_apeda_reg_no for MEAT Dispatch=IN")
	}
}

func TestJurisdictionResolver_DispatchAndOriginSeparation(t *testing.T) {
	eng := NewDeterministicEngine()

	hasSlot := func(m *ComplianceMatrix, key string) bool {
		for _, item := range m.Checklist {
			if item.SlotKey == key {
				return true
			}
		}
		return false
	}

	// 1. Indian Firm Mumbai Warehouse Re-Export (Origin=US, Dispatch=IN) -> Indian customs YES, RoDTEP NO
	reexport := eng.Evaluate(&EvaluationContext{
		HsCode:             "080212",
		OriginCountry:      "US",
		DispatchCountry:    "IN",
		DestinationCountry: "AE",
	})
	if !hasSlot(reexport, "shipping_bill") || !hasSlot(reexport, "shipping_bill_data_sheet") {
		t.Errorf("expected ICEGATE shipping bill docs when Dispatch=IN")
	}
	if hasSlot(reexport, "rodtep_claim_sheet") {
		t.Errorf("expected RoDTEP to be excluded for US-origin goods re-exported from IN")
	}
	if hasSlot(reexport, "aes_itn") {
		t.Errorf("expected US AES to be excluded when physical Dispatch=IN")
	}

	// 2. Direct Drop-Ship (Origin=US, Dispatch=US, Destination=AE, high value) -> US AES YES, Indian customs NO
	dropship := eng.Evaluate(&EvaluationContext{
		HsCode:             "080212",
		OriginCountry:      "US",
		DispatchCountry:    "US",
		DestinationCountry: "AE",
		DealValueUSD:       20000,
	})
	if !hasSlot(dropship, "aes_itn") || !hasSlot(dropship, "sli") {
		t.Errorf("expected US AES / SLI when Dispatch=US")
	}
	if hasSlot(dropship, "shipping_bill") || hasSlot(dropship, "rodtep_claim_sheet") {
		t.Errorf("expected no Indian customs/RoDTEP on US->AE drop-ship")
	}

	// 3. EU27 REX vs EAD split:
	// Origin=DE, Dispatch=IN -> REX YES (DE origin), EAD NO (IN dispatch), Shipping Bill YES
	deFromIn := eng.Evaluate(&EvaluationContext{
		HsCode:             "847130",
		OriginCountry:      "DE",
		DispatchCountry:    "IN",
		DestinationCountry: "AE",
	})
	if !hasSlot(deFromIn, "rex_statement") || hasSlot(deFromIn, "shipping_bill") || hasSlot(deFromIn, "ead_mrn") {
		if !hasSlot(deFromIn, "rex_statement") {
			t.Errorf("expected rex_statement when Origin=DE")
		}
		if !hasSlot(deFromIn, "shipping_bill") {
			t.Errorf("expected shipping_bill when Dispatch=IN")
		}
		if hasSlot(deFromIn, "ead_mrn") {
			t.Errorf("did not expect ead_mrn when Dispatch=IN")
		}
	}

	// Origin=IN, Dispatch=DE -> EAD YES (DE dispatch), REX NO (IN origin), RoDTEP NO
	inFromDe := eng.Evaluate(&EvaluationContext{
		HsCode:             "100630",
		OriginCountry:      "IN",
		DispatchCountry:    "DE",
		DestinationCountry: "AE",
	})
	if !hasSlot(inFromDe, "ead_mrn") {
		t.Errorf("expected ead_mrn when Dispatch=DE")
	}
	if hasSlot(inFromDe, "rex_statement") {
		t.Errorf("did not expect rex_statement when Origin=IN")
	}
	if hasSlot(inFromDe, "rodtep_claim_sheet") {
		t.Errorf("did not expect rodtep_claim_sheet when Dispatch=DE")
	}
}
