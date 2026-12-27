package cargo

import (
	"math"
	"testing"

	"exim-backend/internal/models"
)

func TestNormalizeToKg(t *testing.T) {
	tests := []struct {
		val      float64
		unit     string
		expected float64
	}{
		{10, "MT", 10000},
		{50000, "KG", 50000},
		{1, "TON", 1000},
		{1000, "G", 1},
		{2204.62, "LBS", 1000},
	}

	for _, tc := range tests {
		actual := NormalizeToKg(tc.val, tc.unit)
		if math.Abs(actual-tc.expected) > 0.01 {
			t.Errorf("NormalizeToKg(%f, %s) = %f; want %f", tc.val, tc.unit, actual, tc.expected)
		}
	}
}

func TestResolveConsignmentMetrics_MultiLineItems(t *testing.T) {
	product := &models.LeadProduct{
		TargetPrice:           10.0,
		TargetCurrency:        "USD",
		PackageType:           "Bags",
		PaymentDepositPercent: 30.0,
	}

	shipment := &models.Shipment{
		ID:          24,
		ShipmentSeq: 2,
		WeightUnit:  "KG",
		LineItems: []models.ShipmentLineItem{
			{
				Description: "Basmati Rice",
				Quantity:    500,
				NetWeight:   25000,
				GrossWeight: 25100,
				TotalPkgs:   500,
				PackageType: "50KG Bags",
				Unit:        "KG",
			},
			{
				Description: "Jasmine Rice",
				Quantity:    500,
				NetWeight:   25000,
				GrossWeight: 25100,
				TotalPkgs:   500,
				PackageType: "50KG Bags",
				Unit:        "KG",
			},
		},
		Containers: []models.ShipmentContainer{
			{
				ContainerNo:   "MSCU1111111",
				EquipmentType: "40HC",
			},
			{
				ContainerNo:   "MSCU2222222",
				EquipmentType: "40HC",
			},
		},
	}

	metrics := ResolveConsignmentMetrics(product, shipment)

	// Check Line Item Sums
	if metrics.TotalNetKg != 50000 {
		t.Errorf("TotalNetKg = %f; want 50000", metrics.TotalNetKg)
	}
	if metrics.TotalGrossKg != 50200 {
		t.Errorf("TotalGrossKg = %f; want 50200", metrics.TotalGrossKg)
	}
	if metrics.TotalPackages != 1000 {
		t.Errorf("TotalPackages = %d; want 1000", metrics.TotalPackages)
	}
	if metrics.TotalValue != 10000 {
		t.Errorf("TotalValue = %f; want 10000", metrics.TotalValue)
	}

	// Check Split TT Proportions
	if metrics.DepositAmount != 3000 {
		t.Errorf("DepositAmount = %f; want 3000", metrics.DepositAmount)
	}
	if metrics.BalanceAmount != 7000 {
		t.Errorf("BalanceAmount = %f; want 7000", metrics.BalanceAmount)
	}

	// Check Containers
	if len(metrics.Containers) != 2 {
		t.Fatalf("Containers len = %d; want 2", len(metrics.Containers))
	}
	if metrics.Containers[0].ContainerNo != "MSCU1111111" {
		t.Errorf("Container 0 = %s; want MSCU1111111", metrics.Containers[0].ContainerNo)
	}
	if metrics.Containers[0].CargoGrossKg != 25100 {
		t.Errorf("Container 0 CargoGrossKg = %f; want 25100", metrics.Containers[0].CargoGrossKg)
	}
	if metrics.Containers[0].TareWeightKg != 3900 {
		t.Errorf("Container 0 TareWeightKg = %f; want 3900", metrics.Containers[0].TareWeightKg)
	}
	if metrics.Containers[0].VgmKg != 29000 {
		t.Errorf("Container 0 VgmKg = %f; want 29000", metrics.Containers[0].VgmKg)
	}
}

func TestResolveConsignmentMetrics_NilProductSafe(t *testing.T) {
	shipment := &models.Shipment{
		ID:          24,
		ShipmentSeq: 2,
		ShipmentQty: 10000,
		NetWeight:   10000,
		GrossWeight: 10200,
		WeightUnit:  "KG",
	}

	// Should not panic even if product is nil
	metrics := ResolveConsignmentMetrics(nil, shipment)
	if metrics.TotalNetKg != 10000 {
		t.Errorf("TotalNetKg = %f; want 10000", metrics.TotalNetKg)
	}
	if metrics.TotalGrossKg != 10200 {
		t.Errorf("TotalGrossKg = %f; want 10200", metrics.TotalGrossKg)
	}
}

func TestResolveConsignmentMetrics_NilShipmentLegacy(t *testing.T) {
	product := &models.LeadProduct{
		EstimatedQty:     250000,
		EstimatedQtyUnit: "KG",
		TargetPrice:      0.48,
		NetWeight:        250000,
		GrossWeight:      251000,
	}

	metrics := ResolveConsignmentMetrics(product, nil)
	if metrics.TotalNetKg != 250000 {
		t.Errorf("TotalNetKg = %f; want 250000", metrics.TotalNetKg)
	}
	if metrics.TotalValue != 120000 {
		t.Errorf("TotalValue = %f; want 120000", metrics.TotalValue)
	}
}

func TestResolveConsignmentMetrics_DynamicUnitFormatting(t *testing.T) {
	product := &models.LeadProduct{
		TargetPrice:    100.0,
		TargetCurrency: "USD",
	}

	// Case 1: When shipment is in MT, output MUST be in MT
	shipmentMT := &models.Shipment{
		ID:          1,
		ShipmentQty: 10,
		NetWeight:   10,
		GrossWeight: 10.2,
		WeightUnit:  "MT",
	}
	metricsMT := ResolveConsignmentMetrics(product, shipmentMT)
	if metricsMT.DeclaredUnit != "MT" {
		t.Fatalf("Expected DeclaredUnit MT, got %s", metricsMT.DeclaredUnit)
	}
	if metricsMT.NetWeightStr != "10.000 MT" {
		t.Fatalf("Expected NetWeightStr '10.000 MT', got '%s'", metricsMT.NetWeightStr)
	}
	if metricsMT.GrossWeightStr != "10.200 MT" {
		t.Fatalf("Expected GrossWeightStr '10.200 MT', got '%s'", metricsMT.GrossWeightStr)
	}

	// Case 2: When shipment is in KG, output MUST be in KG
	shipmentKG := &models.Shipment{
		ID:          2,
		ShipmentQty: 10000,
		NetWeight:   10000,
		GrossWeight: 10200,
		WeightUnit:  "KG",
	}
	metricsKG := ResolveConsignmentMetrics(product, shipmentKG)
	if metricsKG.DeclaredUnit != "KG" {
		t.Fatalf("Expected DeclaredUnit KG, got %s", metricsKG.DeclaredUnit)
	}
	if metricsKG.NetWeightStr != "10000.00 KG" {
		t.Fatalf("Expected NetWeightStr '10000.00 KG', got '%s'", metricsKG.NetWeightStr)
	}
	if metricsKG.GrossWeightStr != "10200.00 KG" {
		t.Fatalf("Expected GrossWeightStr '10200.00 KG', got '%s'", metricsKG.GrossWeightStr)
	}
}
