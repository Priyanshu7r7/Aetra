package service

import (
	"encoding/json"
	"fmt"
	"testing"

	"exim-backend/internal/config"
	"exim-backend/internal/database"
	"exim-backend/internal/repository"
)

func TestPhase3_ConsignmentDocumentVerification(t *testing.T) {
	cfg := config.Load()
	db := database.Connect(cfg)

	docRepo := repository.NewGeneratedDocRepository(db)
	firmRepo := repository.NewFirmRepository(db)
	leadRepo := repository.NewLeadRepository(db)
	shipmentRepo := repository.NewShipmentRepository(db)

	leadSvc := NewLeadService(leadRepo, firmRepo, nil, nil, nil, nil, shipmentRepo, nil, nil)
	docService := NewGeneratedDocService(docRepo, leadRepo, firmRepo, leadSvc)

	userID := uint(5) // test1@gmail.com
	productID := uint(44)
	shipment1ID := uint(23)
	shipment2ID := uint(24)

	docsToTest := []string{
		"CommercialInvoice",
		"BillOfExchange",
		"BankCoverLetter",
		"WeightCertificate",
		"SolasVgmDeclaration",
		"SLI",
		"BeneficiaryCertificate",
		"WoodPackagingDeclaration",
		"ShippingBillDataSheet",
	}

	t.Log("================================================================================")
	t.Log("PHASE 3 VERIFICATION: TESTING SHIPMENT 1 (ID: 23, 50,000 KG, $24,000.00)")
	t.Log("================================================================================")
	for _, dt := range docsToTest {
		extraData := map[string]string{
			"shipment_id": fmt.Sprintf("%d", shipment1ID),
			"tenor": "At Sight",
			"lc_number": "LC-2026-DXB-901",
			"bl_number": "MEDU99887766",
			"bl_date": "2026-11-28",
			"vessel_name": "MSC GÜLSÜN",
			"actual_ship_date": "2026-11-28",
		}
		doc, err := docService.GenerateDocument(userID, productID, dt, extraData)
		if err != nil {
			t.Fatalf("[%s] Shipment 1 Generation failed: %v", dt, err)
		}

		var data map[string]interface{}
		_ = json.Unmarshal([]byte(doc.DocData), &data)

		qtyStr := fmt.Sprintf("%v", data["quantity"])
		totalValStr := fmt.Sprintf("%v", data["total_value"])
		if totalValStr == "" || totalValStr == "<nil>" {
			totalValStr = fmt.Sprintf("%v", data["total_amount"])
		}
		if totalValStr == "" || totalValStr == "<nil>" {
			totalValStr = fmt.Sprintf("%v", data["amount_figures"])
		}

		netWeightStr := fmt.Sprintf("%v", data["net_weight"])
		packagesStr := fmt.Sprintf("%v", data["total_packages"])

		t.Logf("✅ [%-25s] DocNo: %-15s | Qty: %-12s | Value: %-15s | NetWt: %-10s | Pkgs: %s",
			dt, doc.DocNumber, qtyStr, totalValStr, netWeightStr, packagesStr)

		if dt == "CommercialInvoice" {
			val := fmt.Sprintf("%v", data["total_value"])
			if val != "24000.00" {
				t.Fatalf("Shipment 1 CommercialInvoice value mismatch: expected 24000.00, got %s", val)
			}
		} else if dt == "BillOfExchange" {
			val := fmt.Sprintf("%v", data["amount"])
			if val != "24000.00" {
				t.Fatalf("Shipment 1 BillOfExchange draft mismatch: expected 24000.00, got %s", val)
			}
		}
	}

	t.Log("\n================================================================================")
	t.Log("PHASE 3 VERIFICATION: TESTING SHIPMENT 2 (ID: 24, 10,000 KG, $4,800.00)")
	t.Log("================================================================================")
	for _, dt := range docsToTest {
		extraData := map[string]string{
			"shipment_id": fmt.Sprintf("%d", shipment2ID),
			"tenor": "At Sight",
			"lc_number": "LC-2026-DXB-901",
			"bl_number": "MEDU99887766",
			"bl_date": "2026-11-28",
			"vessel_name": "MSC GÜLSÜN",
			"actual_ship_date": "2026-11-28",
		}
		doc, err := docService.GenerateDocument(userID, productID, dt, extraData)
		if err != nil {
			t.Fatalf("[%s] Shipment 2 Generation failed: %v", dt, err)
		}

		var data map[string]interface{}
		_ = json.Unmarshal([]byte(doc.DocData), &data)

		qtyStr := fmt.Sprintf("%v", data["quantity"])
		totalValStr := fmt.Sprintf("%v", data["total_value"])
		if totalValStr == "" || totalValStr == "<nil>" {
			totalValStr = fmt.Sprintf("%v", data["total_amount"])
		}
		if totalValStr == "" || totalValStr == "<nil>" {
			totalValStr = fmt.Sprintf("%v", data["amount_figures"])
		}

		netWeightStr := fmt.Sprintf("%v", data["net_weight"])
		packagesStr := fmt.Sprintf("%v", data["total_packages"])

		t.Logf("✅ [%-25s] DocNo: %-15s | Qty: %-12s | Value: %-15s | NetWt: %-10s | Pkgs: %s",
			dt, doc.DocNumber, qtyStr, totalValStr, netWeightStr, packagesStr)

		if dt == "CommercialInvoice" {
			val := fmt.Sprintf("%v", data["total_value"])
			if val != "4800.00" {
				t.Fatalf("Shipment 2 CommercialInvoice value mismatch: expected 4800.00, got %s", val)
			}
		} else if dt == "BillOfExchange" {
			val := fmt.Sprintf("%v", data["amount"])
			if val != "4800.00" {
				t.Fatalf("Shipment 2 BillOfExchange draft mismatch: expected 4800.00, got %s", val)
			}
		}
	}

	t.Log("\n================================================================================")
	t.Log("PHASE 3 VERIFICATION: ORDER-SCOPED (NO SHIPMENT: 250,000 KG, $120,000.00)")
	t.Log("================================================================================")
	for _, dt := range []string{"ProformaInvoice", "SalesContract"} {
		doc, err := docService.GenerateDocument(userID, productID, dt, map[string]string{})
		if err != nil {
			t.Fatalf("[%s] Order-scoped Generation failed: %v", dt, err)
		}
		var data map[string]interface{}
		_ = json.Unmarshal([]byte(doc.DocData), &data)
		qtyStr := fmt.Sprintf("%v", data["quantity"])
		totalValStr := fmt.Sprintf("%v", data["total_value"])
		if totalValStr == "" || totalValStr == "<nil>" {
			totalValStr = fmt.Sprintf("%v", data["total_amount"])
		}
		t.Logf("✅ [%-25s] DocNo: %-15s | Qty: %-12s | Value: %-15s (Master Contract)",
			dt, doc.DocNumber, qtyStr, totalValStr)
	}

	t.Log("\n================================================================================")
	t.Log("PHASE 3 VERIFICATION: FAIL-CLOSED GUARD (NO SHIPMENT ON MULTI-SHIPMENT CONSIGNMENT)")
	t.Log("================================================================================")
	_, err := docService.GenerateDocument(userID, productID, "CommercialInvoice", map[string]string{})
	if err == nil {
		t.Fatalf("Expected fail-closed error when generating CommercialInvoice without shipment_id on multi-shipment deal, but got nil")
	}
	t.Logf("🛡️ [Fail-Closed Guard Verified] Correctly rejected: %v", err)
}
