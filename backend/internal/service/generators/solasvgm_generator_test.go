package generators

import (
	"encoding/json"
	"testing"

	"exim-backend/internal/models"
	"gorm.io/datatypes"
)

func TestSolasVgmGenerator_MultiContainerAndCargoItems(t *testing.T) {
	gen := &SolasVgmGenerator{}

	// Setup 2 containers in ContainersData JSONB
	containers := []map[string]interface{}{
		{
			"container_number": "MSCU1234567",
			"seal_number":      "SL-9001",
			"type":             "40' High Cube (40HC)",
			"gross_weight":     26500.0,
			"net_weight":       25000.0,
			"tare_weight":      3900.0,
		},
		{
			"container_number": "MSCU7654321",
			"seal_number":      "SL-9002",
			"type":             "20' Standard (20GP)",
			"gross_weight":     19800.0,
			"net_weight":       18500.0,
			"tare_weight":      2200.0,
		},
	}
	containersJSON, _ := json.Marshal(containers)

	// Setup 2 cargo line items
	lineItems := []map[string]interface{}{
		{
			"container_no": "MSCU1234567",
			"description":  "Indian 1121 Steam Basmati Rice - Sortex Cleaned",
			"hs_code":      "1006.30.20",
			"pkgs":         500,
			"pkg_type":     "PP Woven Bags (50kg)",
			"quantity":     25.0,
			"unit":         "MT",
			"net_weight":   25000.0,
			"gross_weight": 26500.0,
			"cbm":          38.5,
		},
		{
			"container_no": "MSCU7654321",
			"description":  "Indian Pusa Basmati Rice",
			"hs_code":      "1006.30.90",
			"pkgs":         370,
			"pkg_type":     "PP Woven Bags (50kg)",
			"quantity":     18.5,
			"unit":         "MT",
			"net_weight":   18500.0,
			"gross_weight": 19800.0,
			"cbm":          28.2,
		},
	}
	lineItemsJSON, _ := json.Marshal(lineItems)

	shipment := &models.Shipment{
		BlNumber:        "MSC-HOU-298577",
		VesselName:      "MSC GÜLSÜN",
		VoyageNumber:    "V.112W",
		CarrierScac:     "MSCU",
		PortOfLoading:   "Houston, USA",
		PortOfDischarge: "Jebel Ali, UAE",
		TransportMode:   "Ocean",
		VGMMethod:       "Method 2 — Calculation",
		ContainersData:  datatypes.JSON(containersJSON),
		GrossWeight:     46300.0,
		NetWeight:       43500.0,
		WeightUnit:      "KG",
	}

	product := models.LeadProduct{
		ProductName:   "Indian Basmati Rice",
		HsCode:        "1006.30",
		LineItemsData: datatypes.JSON(lineItemsJSON),
	}

	firm := models.FirmProfile{
		CompanyName:    "Entangle Exports Ltd",
		CompanyAddress: "Houston Maritime Center, Texas, USA",
		IECCode:        "AABCX1234F",
		Email:          "ops@entangle.com",
		Phone:          "+1-555-0199",
	}

	ctx := &GenerationContext{
		Product:     product,
		FirmProfile: firm,
		Shipment:    shipment,
		DocNumber:   "VGM-IN-MUNN-2026-0001-A",
		TodayStr:    "24 November 2026",
		DocData:     make(map[string]interface{}),
		ExtraData: map[string]string{
			"partial_shipment_label": "Shipment 1 of 2",
		},
	}

	// 1. Validation
	valErrs := gen.Validate(ctx)
	if len(valErrs) > 0 {
		t.Fatalf("Expected no validation errors, got: %v", valErrs)
	}

	// 2. Data Generation
	data, mustFill := gen.GenerateData(ctx)
	if len(mustFill) > 0 {
		t.Errorf("Unexpected userMustFill fields: %v", mustFill)
	}

	// 3. Verify Container Schedule
	containerEntries, ok := data["containers"].([]VgmContainerEntry)
	if !ok || len(containerEntries) != 2 {
		t.Fatalf("Expected 2 container entries, got %d", len(containerEntries))
	}

	// Check Container 1
	c1 := containerEntries[0]
	if c1.ContainerNo != "MSCU1234567" {
		t.Errorf("Expected container 1 number MSCU1234567, got %s", c1.ContainerNo)
	}
	if c1.TareWeightKg != 3900.0 {
		t.Errorf("Expected tare 3900, got %f", c1.TareWeightKg)
	}
	// VGM = 26500 + 3900 = 30400
	if c1.VgmKg != 30400.0 {
		t.Errorf("Expected VGM 30400, got %f", c1.VgmKg)
	}
	if c1.IsOverweight {
		t.Errorf("Expected container 1 to be compliant, but got overweight")
	}
	if c1.Status != "COMPLIANT" {
		t.Errorf("Expected status COMPLIANT, got %s", c1.Status)
	}

	// Check Container 2
	c2 := containerEntries[1]
	if c2.ContainerNo != "MSCU7654321" {
		t.Errorf("Expected container 2 number MSCU7654321, got %s", c2.ContainerNo)
	}
	if c2.TareWeightKg != 2200.0 {
		t.Errorf("Expected tare 2200, got %f", c2.TareWeightKg)
	}
	// VGM = 19800 + 2200 = 22000
	if c2.VgmKg != 22000.0 {
		t.Errorf("Expected VGM 22000, got %f", c2.VgmKg)
	}
	if c2.Status != "COMPLIANT" {
		t.Errorf("Expected status COMPLIANT, got %s", c2.Status)
	}

	// Check Totals
	// Total VGM = 30400 + 22000 = 52400.00
	if data["total_vgm_kg"] != "52400.00" {
		t.Errorf("Expected total VGM 52400.00, got %v", data["total_vgm_kg"])
	}

	// 4. Verify Cargo Line Items
	cargoItems, ok := data["cargo_line_items"].([]VgmCargoLineItem)
	if !ok || len(cargoItems) != 2 {
		t.Fatalf("Expected 2 cargo line items, got %d", len(cargoItems))
	}

	item1 := cargoItems[0]
	if item1.ContainerNo != "MSCU1234567" {
		t.Errorf("Expected item 1 to be allocated to MSCU1234567, got %s", item1.ContainerNo)
	}
	if item1.NetWeightKg != 25000.0 || item1.GrossWeightKg != 26500.0 {
		t.Errorf("Expected item 1 weights 25000/26500, got %f/%f", item1.NetWeightKg, item1.GrossWeightKg)
	}

	item2 := cargoItems[1]
	if item2.ContainerNo != "MSCU7654321" {
		t.Errorf("Expected item 2 to be allocated to MSCU7654321, got %s", item2.ContainerNo)
	}
	if item2.NetWeightKg != 18500.0 || item2.GrossWeightKg != 19800.0 {
		t.Errorf("Expected item 2 weights 18500/19800, got %f/%f", item2.NetWeightKg, item2.GrossWeightKg)
	}

	// Check total packages count
	if data["total_packages_count"] != 870 {
		t.Errorf("Expected total packages 870, got %v", data["total_packages_count"])
	}

	// 5. Verify Metadata
	if data["partial_shipment_label"] != "Shipment 1 of 2" {
		t.Errorf("Expected partial shipment label 'Shipment 1 of 2', got %v", data["partial_shipment_label"])
	}
}
