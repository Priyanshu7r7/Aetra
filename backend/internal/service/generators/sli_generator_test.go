package generators

import (
	"exim-backend/internal/cargo"
	"exim-backend/internal/models"
	"testing"
	"gorm.io/datatypes"
)

func TestSLIGenerator_UnitFormattingAndContainers(t *testing.T) {
	gen := &SLIGenerator{}

	t.Run("MT Consignment", func(t *testing.T) {
		prod := models.LeadProduct{
			ProductName:      "US Long Grain White Rice",
			HsCode:           "100530",
			PackagingType:    "PP Bags",
			EstimatedQty:     100,
			EstimatedQtyUnit: "MT",
			WeightUnit:       "MT",
		}
		contsJSON := `[{"container_no":"MSCU1234567","seal_no":"SL-01","gross_weight":"10.000 MT","net_weight":"10.000 MT"}]`
		shipment := &models.Shipment{
			ShipmentSeq:    2,
			ShipmentCode:   "B",
			ShipmentQty:    10,
			WeightUnit:     "MT",
			GrossWeight:    10,
			NetWeight:      10,
			ContainersData: datatypes.JSON([]byte(contsJSON)),
		}
		metrics := cargo.ResolveConsignmentMetrics(&prod, shipment)
		ctx := &GenerationContext{
			Product:   prod,
			Shipment:  shipment,
			Metrics:   metrics,
			ExtraData: map[string]string{},
			DocData:   map[string]interface{}{},
		}

		docData, _ := gen.GenerateData(ctx)

		if docData["weight_unit"] != "MT" {
			t.Errorf("expected weight_unit MT, got %v", docData["weight_unit"])
		}
		if docData["gross_weight"] != "10.000 MT" {
			t.Errorf("expected gross_weight '10.000 MT', got %v", docData["gross_weight"])
		}
		if docData["net_weight"] != "10.000 MT" {
			t.Errorf("expected net_weight '10.000 MT', got %v", docData["net_weight"])
		}
		conts, ok := docData["containers"].([]map[string]interface{})
		if !ok || len(conts) != 1 {
			t.Fatalf("expected 1 container parsed, got %v", docData["containers"])
		}
		if conts[0]["container_no"] != "MSCU1234567" {
			t.Errorf("expected container_no MSCU1234567, got %v", conts[0]["container_no"])
		}
	})

	t.Run("KG Consignment", func(t *testing.T) {
		prod := models.LeadProduct{
			ProductName:      "US Long Grain White Rice",
			HsCode:           "100530",
			PackagingType:    "PP Bags",
			EstimatedQty:     100000,
			EstimatedQtyUnit: "KG",
			WeightUnit:       "KG",
		}
		shipment := &models.Shipment{
			ShipmentSeq:  1,
			ShipmentCode: "A",
			ShipmentQty:  10000,
			WeightUnit:   "KG",
			GrossWeight:  10000,
			NetWeight:    10000,
		}
		metrics := cargo.ResolveConsignmentMetrics(&prod, shipment)
		ctx := &GenerationContext{
			Product:   prod,
			Shipment:  shipment,
			Metrics:   metrics,
			ExtraData: map[string]string{},
			DocData:   map[string]interface{}{},
		}

		docData, _ := gen.GenerateData(ctx)

		if docData["weight_unit"] != "KG" {
			t.Errorf("expected weight_unit KG, got %v", docData["weight_unit"])
		}
		if docData["gross_weight"] != "10000.00 KG" {
			t.Errorf("expected gross_weight '10000.00 KG', got %v", docData["gross_weight"])
		}
		if docData["net_weight"] != "10000.00 KG" {
			t.Errorf("expected net_weight '10000.00 KG', got %v", docData["net_weight"])
		}
	})
}
