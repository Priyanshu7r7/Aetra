package compliance

import "testing"

func TestBuildSchema_ExcludesRedundantCompanyAndDealFields(t *testing.T) {
	sb := NewSchemaBuilder()

	redundantKeys := []string{
		"commercial_value",
		"iec_number",
		"ein_tax_id",
		"eori_number",
		"voen_tax_id",
		"dubai_customs_code",
		"cr_code",
		"vergi_no",
		"national_tax_id",
	}

	routes := []struct {
		hs     string
		origin string
		dest   string
	}{
		{"010420", "IN", "AE"},
		{"100630", "IN", "SA"},
		{"020130", "US", "AE"},
		{"847150", "US", "DE"},
		{"720851", "DE", "GB"},
		{"090111", "AZ", "DE"},
		{"720851", "AZ", "TR"},
		{"151219", "AE", "EG"},
		{"850760", "CN", "US"},
		{"610910", "TR", "GB"},
		{"100630", "AU", "JP"},
	}

	for _, rt := range routes {
		schema := sb.BuildSchema(rt.hs, rt.origin, rt.dest)
		props, ok := schema["properties"].(map[string]interface{})
		if !ok {
			t.Fatalf("expected properties map for %+v", rt)
		}
		for _, badKey := range redundantKeys {
			if _, exists := props[badKey]; exists {
				t.Errorf("route %+v unexpectedly emitted redundant key %q", rt, badKey)
			}
		}
	}
}

func TestBuildSchema_RetainsGenuineProductAndPermitFields(t *testing.T) {
	sb := NewSchemaBuilder()

	// India -> UAE Live Goats (HS 010420): live animals must NOT require Halal slaughter certificates
	schema := sb.BuildSchema("010420", "IN", "AE")
	props := schema["properties"].(map[string]interface{})

	expectedLivestock := []string{
		"animal_breed",
		"age_months",
		"apeda_reg_no",
		"moccae_import_permit_no",
		"cepa_coo_reference",
	}
	for _, k := range expectedLivestock {
		if _, exists := props[k]; !exists {
			t.Errorf("expected genuine product/permit key %q for IN->AE 010420", k)
		}
	}
	for _, unexpected := range []string{"fssai_license_no", "halal_cert_number", "halal_cert_body", "microchip_or_tag_id"} {
		if _, exists := props[unexpected]; exists {
			t.Errorf("live goats (010420) must NOT emit %q", unexpected)
		}
	}
	if len(props) != len(expectedLivestock) {
		t.Errorf("expected %d properties for IN->AE 010420, got %d: %v", len(expectedLivestock), len(props), props)
	}

	// Food commodities (100630 White Rice, IN -> AE) MUST emit fssai_license_no with exporter scope & firm_default_eligible=true
	riceSchema := sb.BuildSchema("100630", "IN", "AE")["properties"].(map[string]interface{})
	fssaiDef, hasFSSAI := riceSchema["fssai_license_no"].(map[string]interface{})
	if !hasFSSAI || fssaiDef["scope"] != "exporter" || fssaiDef["firm_default_eligible"] != true {
		t.Errorf("expected Rice HS 100630 IN->AE to emit exporter firm-default-eligible fssai_license_no, got %v", fssaiDef)
	}

	// All live animals (horses 0101, cows 0102, goats 0104, chickens 0105) + raw seafood (03) must NOT emit Halal fields
	for _, nonHalalHs := range []string{"010121", "010229", "010420", "010511", "030617"} {
		for _, dest := range []string{"AE", "SA", "MY", "ID", "BN"} {
			p := sb.BuildSchema(nonHalalHs, "IN", dest)["properties"].(map[string]interface{})
			if _, hasNum := p["halal_cert_number"]; hasNum {
				t.Errorf("HS %s -> %s must NOT emit halal_cert_number", nonHalalHs, dest)
			}
			if _, hasBody := p["halal_cert_body"]; hasBody {
				t.Errorf("HS %s -> %s must NOT emit halal_cert_body", nonHalalHs, dest)
			}
		}
	}

	// Slaughtered meat (020422 / 020130) & processed edible foods (151219 / 190531) to GCC/ASEAN MUST emit Halal fields
	for _, halalHs := range []string{"020422", "020130", "151219", "190531"} {
		for _, dest := range []string{"AE", "SA", "MY", "ID", "BN"} {
			p := sb.BuildSchema(halalHs, "IN", dest)["properties"].(map[string]interface{})
			if _, hasNum := p["halal_cert_number"]; !hasNum {
				t.Errorf("HS %s -> %s expected halal_cert_number", halalHs, dest)
			}
			if _, hasBody := p["halal_cert_body"]; !hasBody {
				t.Errorf("HS %s -> %s expected halal_cert_body", halalHs, dest)
			}
		}
	}

	// US -> EU Food (FDA Registration + TRACES NT)
	usEuFood := sb.BuildSchema("100630", "US", "DE")["properties"].(map[string]interface{})
	for _, k := range []string{"crop_year", "moisture_pct", "grade_spec", "fda_registration_no", "traces_nt_operator_id"} {
		if _, exists := usEuFood[k]; !exists {
			t.Errorf("expected %q for US->DE 100630", k)
		}
	}

	// AZ -> EG Food (AQTA + NAFEZA ACID)
	azEgFood := sb.BuildSchema("020130", "AZ", "EG")["properties"].(map[string]interface{})
	for _, k := range []string{"meat_cut_spec", "storage_temperature_c", "aqta_license_no", "nafeza_acid_number"} {
		if _, exists := azEgFood[k]; !exists {
			t.Errorf("expected %q for AZ->EG 020130", k)
		}
	}
}

func TestBuildSchema_All195CountriesAndGlobalBlocs(t *testing.T) {
	sb := NewSchemaBuilder()
	allCountries := AllCountryProfiles()
	if len(allCountries) < 190 {
		t.Fatalf("expected 190+ country profiles, got %d", len(allCountries))
	}

	// Every single sovereign country in country_master must resolve non-empty origin & destination permits across sectors
	for iso, prof := range allCountries {
		props := sb.BuildSchema("100630", iso, iso)["properties"].(map[string]interface{})
		hasOriginAuth := false
		hasDestAuth := false
		for _, raw := range props {
			m := raw.(map[string]interface{})
			if m["scope"] == "exporter" {
				hasOriginAuth = true
			}
			if m["scope"] == "importer" || m["semantic_slot"] == "dest_food_permit" || m["semantic_slot"] == "dest_customs_portal" {
				hasDestAuth = true
			}
		}
		if !hasOriginAuth || !hasDestAuth {
			t.Errorf("country %s (%s, bloc=%s) missing global food origin/dest permit fields: %v", iso, prof.Name, prof.Bloc, props)
		}

		// Verify every single country has localized exporter authority coverage across ALL 97 HS chapters (01-97)
		cat := sb.GetSectorLicenseCatalog(iso)
		if len(cat) < 16 {
			t.Errorf("country %s (%s) expected at least 16 all-HS sector license entries, got %d", iso, prof.Name, len(cat))
		}
		for _, item := range cat {
			if len(item.Label) == 0 {
				t.Errorf("country %s (%s) emitted blank label for key %s", iso, prof.Name, item.Key)
			}
		}

		for _, sectorHs := range []string{"010420", "250100", "281511", "300490", "392010", "410411", "440711", "480255", "520811", "690721", "710812", "720851", "847150", "901890", "930190", "940360"} {
			sp := sb.BuildSchema(sectorHs, iso, iso)["properties"].(map[string]interface{})
			hasExporter := false
			hasNonCommodity := false
			for _, raw := range sp {
				m := raw.(map[string]interface{})
				if m["scope"] == "exporter" {
					hasExporter = true
				}
				if m["scope"] != "commodity" {
					hasNonCommodity = true
				}
			}
			if !hasExporter || !hasNonCommodity {
				t.Errorf("country %s (%s) HS %s missing exporter or non-commodity field: %v", iso, prof.Name, sectorHs, sp)
			}
		}

		// Full country name lookup must match ISO2 identically
		if got := sb.NormalizeCountry(prof.Name); got != iso {
			t.Errorf("country name normalization mismatch for %q: expected %s, got %s", prof.Name, iso, got)
		}
	}

	// Verify previously-missed EU27 member Sweden (SE) gets TRACES, EUDR, and CBAM cleanly
	seCoffee := sb.BuildSchema("090111", "BR", "SE")["properties"].(map[string]interface{})
	for _, k := range []string{"br_mapa_sif_no", "traces_nt_operator_id", "eudr_reference_no"} {
		if _, ok := seCoffee[k]; !ok {
			t.Errorf("expected BR->SE coffee 090111 to emit %q", k)
		}
	}
	seSteel := sb.BuildSchema("720851", "TR", "SE")["properties"].(map[string]interface{})
	if _, ok := seSteel["cbam_account_id"]; !ok {
		t.Errorf("expected TR->SE steel 720851 to emit cbam_account_id")
	}

	// Verify Kenya EAC PVoC + USMCA FTA
	keMach := sb.BuildSchema("847150", "CN", "KE")["properties"].(map[string]interface{})
	if _, ok := keMach["pvoc_coc_ref"]; !ok {
		t.Errorf("expected CN->KE machinery to emit pvoc_coc_ref")
	}
	usCa := sb.BuildSchema("100630", "US", "CA")["properties"].(map[string]interface{})
	if _, ok := usCa["preferential_coo_ref"]; !ok {
		t.Errorf("expected US->CA to emit USMCA preferential_coo_ref")
	}

	// Verify CEMAC (Cameroon CTN/BESC), IN-EFTA (Switzerland), and CN-ASEAN (Vietnam Form E)
	cmMach := sb.BuildSchema("847150", "DE", "CM")["properties"].(map[string]interface{})
	if _, ok := cmMach["ecowas_ctn_coc_ref"]; !ok {
		t.Errorf("expected DE->CM machinery to emit CEMAC CTN/BESC ref")
	}
	inCh := sb.BuildSchema("100630", "IN", "CH")["properties"].(map[string]interface{})
	if _, ok := inCh["preferential_coo_ref"]; !ok {
		t.Errorf("expected IN->CH to emit IN-EFTA preferential_coo_ref")
	}
	cnVn := sb.BuildSchema("847150", "CN", "VN")["properties"].(map[string]interface{})
	if _, ok := cnVn["preferential_coo_ref"]; !ok {
		t.Errorf("expected CN->VN to emit CN-ASEAN preferential_coo_ref")
	}

	// Verify NG NAFDAC/SONCAP, CN CCC, GB UKCA, SA SFDA, and RCEP ANZ->ASEAN
	ngMach := sb.BuildSchema("847150", "US", "NG")["properties"].(map[string]interface{})
	if _, ok := ngMach["ng_soncap_cert_no"]; !ok {
		t.Errorf("expected US->NG machinery to emit ng_soncap_cert_no")
	}
	ngFood := sb.BuildSchema("100630", "IN", "NG")["properties"].(map[string]interface{})
	if _, ok := ngFood["ng_nafdac_permit_no"]; !ok {
		t.Errorf("expected IN->NG food to emit ng_nafdac_permit_no")
	}
	usCn := sb.BuildSchema("847150", "US", "CN")["properties"].(map[string]interface{})
	if _, ok := usCn["cn_ccc_cert_no"]; !ok {
		t.Errorf("expected US->CN machinery to emit cn_ccc_cert_no")
	}
	usGb := sb.BuildSchema("847150", "US", "GB")["properties"].(map[string]interface{})
	if _, ok := usGb["gb_ukca_mark_ref"]; !ok {
		t.Errorf("expected US->GB machinery to emit gb_ukca_mark_ref")
	}
	inSa := sb.BuildSchema("100630", "IN", "SA")["properties"].(map[string]interface{})
	if _, ok := inSa["sa_sfda_reg_no"]; !ok {
		t.Errorf("expected IN->SA food to emit sa_sfda_reg_no")
	}
	auId := sb.BuildSchema("100630", "AU", "ID")["properties"].(map[string]interface{})
	if _, ok := auId["id_bpom_reg_no"]; !ok || auId["preferential_coo_ref"] == nil {
		t.Errorf("expected AU->ID food to emit id_bpom_reg_no and RCEP/AANZFTA preferential_coo_ref: %v", auId)
	}
	usBrMach := sb.BuildSchema("847150", "US", "BR")["properties"].(map[string]interface{})
	if _, ok := usBrMach["dest_type_approval_ref"]; !ok {
		t.Errorf("expected US->BR machinery to emit global dest_type_approval_ref fallback")
	}
}
