package compliance

import (
	"encoding/json"
	"testing"

	"exim-backend/internal/models"

	"gorm.io/datatypes"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func slotSet(m *ComplianceMatrix) map[string]DocumentRequirement {
	out := make(map[string]DocumentRequirement, len(m.Checklist))
	for _, d := range m.Checklist {
		out[d.SlotKey] = d
	}
	return out
}

func TestCountryMaster_CoversAllSovereignCountriesAndSingleCustomsSlot(t *testing.T) {
	all := AllCountryProfiles()
	if len(all) < 195 {
		t.Fatalf("expected >= 195 country profiles, got %d", len(all))
	}

	engine := NewDeterministicEngine()
	customsSlots := map[string]bool{
		"shipping_bill":              true,
		"aes_itn":                    true,
		"cds_export_declaration":     true,
		"china_customs_declaration":  true,
		"mirsal_export_bill":         true,
		"nafeza_export_release":      true,
		"naccs_export_permit":        true,
		"unipass_export_certificate": true,
		"ics_edn":                    true,
		"cers_export_declaration":    true,
		"ead_mrn":                    true,
		"customs_export_bill":        true,
	}

	// Exhaustively test EVERY ONE of the 195+ registered ISO-3166 origins & destinations!
	halalMandating := map[string]bool{"SA": true, "AE": true, "QA": true, "KW": true, "OM": true, "BH": true, "MY": true, "ID": true, "BN": true}
	for iso := range all {
		// 1. Every origin must yield strictly 1 Phase-4 customs slot, and only IN gets India-specific docs
		origMatrix := engine.Evaluate(&EvaluationContext{
			OriginCountry:      iso,
			DestinationCountry: "SG",
			HsCode:             "848180",
			Incoterm:           "FOB",
			PaymentMethod:      "Letter of Credit",
			TransportMode:      "Sea",
			DealValueUSD:       50000,
		})
		count := 0
		for _, d := range origMatrix.Checklist {
			if d.Phase == 4 && customsSlots[d.SlotKey] {
				count++
			}
			if iso != "IN" && (d.SlotKey == "eway_bill" || d.SlotKey == "gst_tax_invoice" || d.SlotKey == "ebrc" || d.SlotKey == "rodtep_claim_sheet") {
				t.Errorf("non-Indian origin %s leaked IN-only slot %s", iso, d.SlotKey)
			}
		}
		if count != 1 {
			t.Errorf("origin %s produced %d Phase-4 customs export slots (want strictly 1)", iso, count)
		}

		// 2. Rice (100630) to ALL 195 countries: must NEVER require halal_cert, health_cert, or msds
		riceSlots := slotSet(engine.Evaluate(&EvaluationContext{
			OriginCountry:      "IN",
			DestinationCountry: iso,
			HsCode:             "100630",
			Incoterm:           "CIF",
			PaymentMethod:      "Letter of Credit",
			TransportMode:      "Sea",
			DealValueUSD:       50000,
		}))
		for _, forbidden := range []string{"halal_cert", "health_cert", "msds", "mill_test_cert"} {
			if _, ok := riceSlots[forbidden]; ok {
				t.Errorf("Rice (100630) -> %s falsely emitted %s", iso, forbidden)
			}
		}

		// 3. Beef Meat (020130) to ALL 195 countries: halal_cert ONLY for GCC + MY + ID + BN; NEVER for AU/US/EU/JP/GB/etc.
		beefSlots := slotSet(engine.Evaluate(&EvaluationContext{
			OriginCountry:      "US",
			DestinationCountry: iso,
			HsCode:             "020130",
			Incoterm:           "CIF",
			PaymentMethod:      "Letter of Credit",
			TransportMode:      "Sea",
			DealValueUSD:       50000,
		}))
		_, gotHalal := beefSlots["halal_cert"]
		if halalMandating[iso] && !gotHalal {
			t.Errorf("Beef (020130) -> %s missed mandatory halal_cert", iso)
		}
		if !halalMandating[iso] && gotHalal {
			t.Errorf("Beef (020130) -> %s falsely emitted halal_cert (only GCC/MY/ID/BN mandate halal)", iso)
		}
	}
}

func TestZeroFalsePositives_AustraliaRiceAndUSThresholds(t *testing.T) {
	engine := NewDeterministicEngine()

	// 1. India -> Australia, Rice (100630), CIF, LC: must require Biosecurity + Reg 4C, ZERO Halal/Health/CoA
	auRice := engine.Evaluate(&EvaluationContext{
		OriginCountry:      "IN",
		DestinationCountry: "AU",
		HsCode:             "100630",
		Incoterm:           "CIF",
		PaymentMethod:      "Letter of Credit",
		TransportMode:      "Sea",
		DealValueUSD:       120000,
	})
	slots := slotSet(auRice)
	for _, mustHave := range []string{"phytosanitary", "fumigation_cert", "daff_biosecurity_permit", "wood_packaging_declaration", "insurance_cert", "shipping_bill"} {
		doc, ok := slots[mustHave]
		if !ok || !doc.IsMandatory {
			t.Errorf("AU Rice missing mandatory %s (got %+v)", mustHave, doc)
		}
	}
	// Non-Asbestos is Optional on agricultural food (01-24) and Mandatory on industrial machinery (8481)
	if nad, ok := slots["non_asbestos_declaration"]; !ok || nad.IsMandatory {
		t.Errorf("AU Rice should keep non_asbestos_declaration non-blocking (optional), got %+v", nad)
	}
	auMachinery := slotSet(engine.Evaluate(&EvaluationContext{
		OriginCountry: "IN", DestinationCountry: "AU", HsCode: "848180", Incoterm: "CIF", PaymentMethod: "Letter of Credit", TransportMode: "Sea",
	}))
	if !auMachinery["non_asbestos_declaration"].IsMandatory {
		t.Errorf("AU Industrial Valves (848180) must mandate non_asbestos_declaration (ABF Reg 4C)")
	}
	for _, mustNotHave := range []string{"halal_cert", "health_cert", "coa", "msds", "dangerous_goods_declaration"} {
		if _, exists := slots[mustNotHave]; exists {
			t.Errorf("AU Rice should NOT contain irrelevant slot %s", mustNotHave)
		}
	}

	// 2. US Origin under $2,500 -> AES ITN waived; over $2,500 -> AES ITN required
	usSmall := engine.Evaluate(&EvaluationContext{
		OriginCountry:      "US",
		DestinationCountry: "GB",
		HsCode:             "847130",
		Incoterm:           "FOB",
		PaymentMethod:      "TT Advance",
		TransportMode:      "Air",
		DealValueUSD:       1800,
	})
	if _, hasAes := slotSet(usSmall)["aes_itn"]; hasAes {
		t.Errorf("US deal <= $2,500 should NOT mandate AES ITN")
	}

	// 3. Air freight to US -> ISF 10+2 (Ocean-only) must NOT appear
	usAirImport := engine.Evaluate(&EvaluationContext{
		OriginCountry:      "DE",
		DestinationCountry: "US",
		HsCode:             "847130",
		Incoterm:           "CIP",
		PaymentMethod:      "Open Account",
		TransportMode:      "Air",
		DealValueUSD:       25000,
	})
	airSlots := slotSet(usAirImport)
	if _, hasIsf := airSlots["isf_10_2"]; hasIsf {
		t.Errorf("Air shipment to US must NOT trigger Ocean-only ISF 10+2")
	}
	if _, hasSolas := airSlots["solas_vgm_declaration"]; hasSolas {
		t.Errorf("Air shipment must NOT trigger Ocean-only SOLAS VGM")
	}
	if bl, ok := airSlots["bill_of_lading"]; !ok || bl.Name == "" || bl.Statute == "COGSA / Hague-Visby / UNCITRAL MLETR" {
		t.Errorf("Air shipment must label Air Waybill instead of Ocean COGSA B/L, got %+v", bl)
	}
}

func TestIncoterms11_PaymentMethods_AndBlocRules(t *testing.T) {
	engine := NewDeterministicEngine()

	// EXW: WarehouseRelease mandatory, ZERO Bill of Lading or Shipping Instructions
	exw := engine.Evaluate(&EvaluationContext{
		OriginCountry:      "IN",
		DestinationCountry: "DE",
		HsCode:             "720839",
		Incoterm:           "EXW",
		PaymentMethod:      "Open Account",
		TransportMode:      "Sea",
		DealValueUSD:       40000,
	})
	exwSlots := slotSet(exw)
	if _, ok := exwSlots["warehouse_release"]; !ok || !exwSlots["warehouse_release"].IsMandatory {
		t.Errorf("EXW must require warehouse_release")
	}
	if _, hasBL := exwSlots["bill_of_lading"]; hasBL {
		t.Errorf("EXW must NOT require bill_of_lading")
	}
	if _, hasCbam := exwSlots["eu_cbam_report"]; !hasCbam {
		t.Errorf("DE steel (720839) must require eu_cbam_report")
	}

	// CFR -> Notice of Shipment mandatory
	cfr := engine.Evaluate(&EvaluationContext{
		OriginCountry:      "IN",
		DestinationCountry: "KE",
		HsCode:             "847989",
		Incoterm:           "CFR",
		PaymentMethod:      "Split TT",
		DepositPercent:     30,
		TransportMode:      "Sea",
		DealValueUSD:       85000,
	})
	cfrSlots := slotSet(cfr)
	if !cfrSlots["notice_of_shipment"].IsMandatory {
		t.Errorf("CFR must mandate notice_of_shipment")
	}
	if !cfrSlots["inspection_cert"].IsMandatory {
		t.Errorf("Kenya (EAC_PVOC) must mandate PVoC inspection_cert")
	}
	if !cfrSlots["tt_balance_receipt"].IsMandatory {
		t.Errorf("Split TT 30/70 must mandate tt_balance_receipt")
	}

	// DAP -> Proof of Delivery mandatory
	dap := engine.Evaluate(&EvaluationContext{
		OriginCountry:      "DE",
		DestinationCountry: "GB",
		HsCode:             "851762",
		Incoterm:           "DAP",
		PaymentMethod:      "DP",
		TransportMode:      "Road",
		DealValueUSD:       60000,
	})
	dapSlots := slotSet(dap)
	if !dapSlots["pod"].IsMandatory {
		t.Errorf("DAP must mandate Proof of Delivery (pod)")
	}
	if !dapSlots["bank_cover_letter"].IsMandatory || !dapSlots["bill_of_exchange"].IsMandatory {
		t.Errorf("DP must mandate bank_cover_letter & bill_of_exchange")
	}
}

func TestNtmDbResolver_OnlyApprovedRulesBlockStage(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.ProductArchetype{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	reqApproved, _ := json.Marshal([]string{"inspection_cert"})
	reqPending, _ := json.Marshal([]string{"halal_cert"})
	db.Create(&models.ProductArchetype{
		HsCodePrefix:       "8471",
		DestinationCountry: "BR",
		CategoryName:       "Approved INMETRO Inspection",
		RequiredDocuments:  datatypes.JSON(reqApproved),
		ReviewStatus:       "approved",
		SourceAuthority:    "UNCTAD TRAINS / INMETRO",
	})
	db.Create(&models.ProductArchetype{
		HsCodePrefix:       "847130",
		DestinationCountry: "BR",
		CategoryName:       "Unvetted Legacy Empty Authority",
		RequiredDocuments:  datatypes.JSON(reqPending),
		ReviewStatus:       "approved",
		SourceAuthority:    "",
	})
	db.Create(&models.ProductArchetype{
		HsCodePrefix:       "847130",
		DestinationCountry: "BR",
		CategoryName:       "Unvetted AI Suggestion",
		RequiredDocuments:  datatypes.JSON(reqPending),
		ReviewStatus:       "pending",
		SourceAuthority:    "SERPER_GEMINI",
	})

	engine := NewDeterministicEngineWithDB(db)
	matrix := engine.Evaluate(&EvaluationContext{
		OriginCountry:      "CN",
		DestinationCountry: "BR",
		HsCode:             "847130",
		Incoterm:           "FOB",
		PaymentMethod:      "Letter of Credit",
		TransportMode:      "Sea",
	})
	slots := slotSet(matrix)
	if !slots["inspection_cert"].IsMandatory {
		t.Errorf("expected approved NTM DB rule inspection_cert to be mandatory")
	}
	if _, hasPending := slots["halal_cert"]; hasPending {
		t.Errorf("unapproved pending AI/scraper rule halal_cert must NEVER enter Tier-1 checklist")
	}
}

func TestMatrixSweep_All11Incoterms6Payments10HsChapters(t *testing.T) {
	engine := NewDeterministicEngine()

	// 1. All 11 Incoterms 2020
	incoterms := []struct {
		code       string
		mode       string
		mustHave   string
		mustNotHav string
	}{
		{"EXW", "Road", "warehouse_release", "non_dg_declaration"},
		{"FCA", "Sea", "shipping_instructions", "insurance_cert"},
		{"FAS", "Sea", "shipping_instructions", "insurance_cert"},
		{"FOB", "Sea", "bill_of_lading", "insurance_cert"},
		{"CFR", "Sea", "notice_of_shipment", "insurance_cert"},
		{"CPT", "Air", "notice_of_shipment", "insurance_cert"},
		{"CIF", "Sea", "insurance_cert", ""},
		{"CIP", "Air", "insurance_cert", ""},
		{"DAP", "Road", "pod", "insurance_cert"},
		{"DPU", "Road", "pod", "insurance_cert"},
		{"DDP", "Sea", "pod", ""},
	}
	for _, tc := range incoterms {
		m := engine.Evaluate(&EvaluationContext{
			OriginCountry:      "IN",
			DestinationCountry: "DE",
			HsCode:             "848180",
			Incoterm:           tc.code,
			PaymentMethod:      "TT Advance",
			TransportMode:      tc.mode,
			DealValueUSD:       25000,
		})
		slots := slotSet(m)
		if _, ok := slots[tc.mustHave]; !ok {
			t.Errorf("Incoterm %s (%s) missing expected slot %s", tc.code, tc.mode, tc.mustHave)
		}
		if tc.mustNotHav != "" {
			if _, ok := slots[tc.mustNotHav]; ok {
				t.Errorf("Incoterm %s (%s) should NOT emit %s", tc.code, tc.mode, tc.mustNotHav)
			}
		}
	}

	// 2. All 6 Payment Modes
	payments := []struct {
		method   string
		depPct   float64
		expected string
	}{
		{"TT Advance", 100, "tt_receipt"},
		{"TT Advance", 30, "tt_balance_receipt"},
		{"Letter of Credit", 0, "lc"},
		{"DP", 0, "bank_cover_letter"},
		{"DA", 0, "bill_of_exchange"},
		{"Open Account", 0, "commercial_invoice"},
	}
	for _, pc := range payments {
		m := engine.Evaluate(&EvaluationContext{
			OriginCountry:      "US",
			DestinationCountry: "JP",
			HsCode:             "851712",
			Incoterm:           "FOB",
			PaymentMethod:      pc.method,
			DepositPercent:     pc.depPct,
			TransportMode:      "Air",
			DealValueUSD:       40000,
		})
		slots := slotSet(m)
		if _, ok := slots[pc.expected]; !ok {
			t.Errorf("Payment %s (%.0f%%) missing expected slot %s", pc.method, pc.depPct, pc.expected)
		}
	}

	// 3. All 10 Representative HS Chapters across diverse sectors (02, 10, 29, 30, 33, 72, 84, 850760, 8517, 9018)
	hsSamples := []struct {
		hs       string
		dest     string
		expected string
	}{
		{"020130", "AE", "halal_cert"},
		{"100630", "GB", "phytosanitary"},
		{"290511", "DE", "msds"},
		{"300490", "US", "coa"},
		{"330499", "EU", "certificate_of_conformity"},
		{"720839", "DE", "eu_cbam_report"},
		{"848180", "SG", "commercial_invoice"},
		{"850760", "US", "un383_test_summary"},
		{"851762", "KE", "inspection_cert"},
		{"901890", "GB", "certificate_of_conformity"},
	}
	for _, hc := range hsSamples {
		dest := hc.dest
		if dest == "EU" {
			dest = "FR"
		}
		m := engine.Evaluate(&EvaluationContext{
			OriginCountry:      "IN",
			DestinationCountry: dest,
			HsCode:             hc.hs,
			Incoterm:           "CIF",
			PaymentMethod:      "Letter of Credit",
			TransportMode:      "Sea",
			DealValueUSD:       85000,
		})
		slots := slotSet(m)
		for _, doc := range m.Checklist {
			if doc.Phase < 1 || doc.Phase > 7 {
				t.Errorf("HS %s emitted invalid phase %d on %s", hc.hs, doc.Phase, doc.SlotKey)
			}
		}
		if _, ok := slots[hc.expected]; !ok {
			t.Errorf("HS %s -> %s expected %s in checklist", hc.hs, dest, hc.expected)
		}
	}

	// 4. Precision False-Positive Guards (All Live Animals 0101/0102/0104/0105 & Seafood 03 != Halal Slaughter, Sunflower Oil 1512 != EUDR, Tobacco 2402 != Food Health)
	for _, liveHs := range []string{"010121", "010229", "010420", "010511", "030617"} {
		for _, dest := range []string{"AE", "SA", "MY"} {
			slots := slotSet(engine.Evaluate(&EvaluationContext{OriginCountry: "IN", DestinationCountry: dest, HsCode: liveHs, Incoterm: "CPT", PaymentMethod: "TT Advance", TransportMode: "Air"}))
			if _, hasHalal := slots["halal_cert"]; hasHalal {
				t.Errorf("Live animal/seafood (%s) -> %s must NOT emit Halal Slaughter Certificate", liveHs, dest)
			}
			if !slots["health_cert"].IsMandatory {
				t.Errorf("Live animal/seafood (%s) -> %s must emit mandatory Veterinary Health Certificate", liveHs, dest)
			}
		}
	}

	sunflowerEU := slotSet(engine.Evaluate(&EvaluationContext{OriginCountry: "AZ", DestinationCountry: "DE", HsCode: "151219", Incoterm: "FOB", PaymentMethod: "Letter of Credit", TransportMode: "Sea"}))
	if _, hasEudr := sunflowerEU["eudr_due_diligence"]; hasEudr {
		t.Errorf("Sunflower oil (151219) -> EU must NOT trigger palm-oil EUDR blocker")
	}

	tobaccoDE := slotSet(engine.Evaluate(&EvaluationContext{OriginCountry: "US", DestinationCountry: "DE", HsCode: "240220", Incoterm: "CIF", PaymentMethod: "Letter of Credit", TransportMode: "Sea"}))
	if _, hasHealth := tobaccoDE["health_cert"]; hasHealth {
		t.Errorf("Tobacco (240220) must NOT emit Food Safety Health Certificate")
	}
}
