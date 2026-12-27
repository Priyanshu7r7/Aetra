package service

import (
	"encoding/json"
	"strings"
	"testing"

	"exim-backend/internal/compliance"
	"exim-backend/internal/models"

	"gorm.io/datatypes"
)

func TestModelNormalizers_EndToEnd(t *testing.T) {
	sb := compliance.SharedSchemaBuilder()

	// 1. CategoryData: string exporter code -> UPPER, string commodity spec -> Sentence, select/number/bool UNTOUCHED
	rawCat := datatypes.JSON([]byte(`{
		"apeda_reg_no": " apeda-mh-100230abc ",
		"animal_breed": "jamnapari (capra hircus)",
		"age_months": 12,
		"unknown_legacy_flag": "chilled_Mixed",
		"packaging_description": "  8 x ventilated pens\n  non-slip bedding "
	}`))
	normCat := NormalizeCategoryDataJSON(rawCat, "010420", "IN", "IN", "AE", sb)
	var m map[string]interface{}
	if err := json.Unmarshal(normCat, &m); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if m["apeda_reg_no"] != "APEDA-MH-100230ABC" {
		t.Errorf("expected uppercase apeda_reg_no, got %v", m["apeda_reg_no"])
	}
	if m["animal_breed"] != "Jamnapari (capra hircus)" {
		t.Errorf("expected sentence-cased animal_breed, got %v", m["animal_breed"])
	}
	if m["unknown_legacy_flag"] != "chilled_Mixed" {
		t.Errorf("expected unknown key untouched, got %v", m["unknown_legacy_flag"])
	}

	rawGrain := datatypes.JSON([]byte(`{
		"fssai_license_no": " 100230abc111 ",
		"grade_spec": "grade a long grain 5% broken"
	}`))
	normGrain := NormalizeCategoryDataJSON(rawGrain, "100630", "IN", "IN", "AE", sb)
	var g map[string]interface{}
	if err := json.Unmarshal(normGrain, &g); err != nil {
		t.Fatalf("unmarshal grain failed: %v", err)
	}
	if g["fssai_license_no"] != "100230ABC111" {
		t.Errorf("expected uppercase fssai_license_no, got %v", g["fssai_license_no"])
	}
	if g["grade_spec"] != "Grade a long grain 5% broken" {
		t.Errorf("expected sentence-cased grade_spec, got %v", g["grade_spec"])
	}
	if m["packaging_description"] != "8 x ventilated pens\nNon-slip bedding" {
		t.Errorf("expected newline-preserved packaging_description, got %q", m["packaging_description"])
	}

	// 2. Lead normalization preserves status/platform enums while cleaning entity suffixes & email
	lead := &models.Lead{
		OrganizationName:   "alpha grain exporters llc",
		ContactName:        "john doe",
		Email:              "  John.Doe@Example.COM ",
		BuyerAddress:       "  123 trade street\n  dubai uae ",
		TaxID:              " trn-9988ab ",
		RegistrationNumber: " cr-1234x ",
		Status:             "potential",
		CurrentPlatform:    "WhatsApp",
	}
	NormalizeLeadForSave(lead)
	if lead.OrganizationName != "Alpha Grain Exporters LLC" || lead.ContactName != "John Doe" || lead.Email != "john.doe@example.com" {
		t.Errorf("unexpected lead normalization: %+v", lead)
	}
	if lead.Status != "potential" || lead.CurrentPlatform != "WhatsApp" {
		t.Errorf("enum fields unexpectedly altered: status=%q platform=%q", lead.Status, lead.CurrentPlatform)
	}

	// 3. Shipment update map normalizes headers and nested JSON containers cleanly
	upd := map[string]interface{}{
		"bl_number":         " mscu 1234567 ",
		"vessel_name":       "mv al mawashi",
		"bank_name":         "emirates islamic bank pjsc",
		"port_of_loading":   "delhi",
		"port_of_discharge": "houston (ushou)",
		"shipping_marks":    "consignee: gulf farms\n  cargo: 200 goats",
		"containers_data": []map[string]interface{}{
			{"container_no": " mscu 9988 ", "seal_no": " sl 01 "},
		},
	}
	NormalizeShipmentUpdateMap(upd)
	if upd["bl_number"] != "MSCU1234567" {
		t.Errorf("expected MSCU1234567, got %v", upd["bl_number"])
	}
	if upd["bank_name"] != "Emirates Islamic Bank PJSC" {
		t.Errorf("expected bank_name normalized, got %v", upd["bank_name"])
	}
	if upd["port_of_loading"] != "Delhi" || upd["port_of_discharge"] != "Houston (USHOU)" {
		t.Errorf("unexpected port normalization: pol=%v pod=%v", upd["port_of_loading"], upd["port_of_discharge"])
	}
	if upd["shipping_marks"] != "CONSIGNEE: GULF FARMS\nCARGO: 200 GOATS" {
		t.Errorf("unexpected multiline shipping_marks: %q", upd["shipping_marks"])
	}
	contRaw, _ := upd["containers_data"].(datatypes.JSON)
	if !strings.Contains(string(contRaw), "MSCU9988") || !strings.Contains(string(contRaw), "SL 01") {
		t.Errorf("unexpected containers_data JSON: %s", string(contRaw))
	}

	// 4. CreateDealShipment struct normalizer + line-item shipping marks
	shp := &models.Shipment{
		BlNumber:        "  bl 90012 ",
		VesselName:      "alpha vessel llc",
		BankName:        "abu dhabi commercial bank pjsc",
		PortOfLoading:   "port of houston (ushou)",
		PortOfDischarge: "australia",
		ContainersData:  datatypes.JSON([]byte(`[{"container_no":" abcd 111 ","seal_no":" seal 9 "}]`)),
		LineItems: []models.ShipmentLineItem{
			{Description: "white rice 50 kg", HsCode: " 100630 ", ContainerNo: " abcd 111 ", ShippingMarks: " po# 555 "},
		},
	}
	NormalizeShipmentForSave(shp)
	if shp.BlNumber != "BL90012" || shp.BankName != "Abu Dhabi Commercial Bank PJSC" || shp.PortOfLoading != "Port of Houston (USHOU)" {
		t.Errorf("unexpected NormalizeShipmentForSave result: %+v", shp)
	}
	if shp.LineItems[0].Description != "White Rice 50 kg" || shp.LineItems[0].ShippingMarks != "PO# 555" {
		t.Errorf("unexpected line item normalization: %+v", shp.LineItems[0])
	}
}
