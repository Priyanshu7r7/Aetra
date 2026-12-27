package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"exim-backend/internal/config"
	"exim-backend/internal/database"
	"exim-backend/internal/doccatalog"
	"exim-backend/internal/models"
	"exim-backend/internal/repository"

	"gorm.io/datatypes"
)

// TestDestinationRouteEdit_SyncsReadinessAndAll21Documents verifies that editing a Deal's
// destination_country and destination_port propagates immediately to:
// 1. Child Shipment records (port_of_discharge) and single-deal Lead (buyer_country)
// 2. Document Readiness reports for every canonical document
// 3. Re-generation / generation of all 21 canonical documents without stale values leaking.
func TestDestinationRouteEdit_SyncsReadinessAndAll21Documents(t *testing.T) {
	cfg := config.Load()
	db := database.Connect(cfg)

	docRepo := repository.NewGeneratedDocRepository(db)
	firmRepo := repository.NewFirmRepository(db)
	leadRepo := repository.NewLeadRepository(db)
	shipmentRepo := repository.NewShipmentRepository(db)

	leadSvc := NewLeadService(leadRepo, firmRepo, nil, nil, nil, nil, shipmentRepo, nil, nil)
	docService := NewGeneratedDocService(docRepo, leadRepo, firmRepo, leadSvc)

	userID := uint(5) // test1@gmail.com
	firmID := uint(1)

	var firm models.FirmProfile
	if err := db.First(&firm, firmID).Error; err != nil {
		t.Fatalf("Failed to load test firm: %v", err)
	}

	// Create isolated Lead + Deal + Child Shipment initially destined for US / Houston
	lead := models.Lead{
		FirmID:           firmID,
		UserID:           userID,
		OrganizationName: "Route Sync Test Importers Ltd",
		ContactName:      "Jane Importer",
		Email:            "jane@routesynctest.example",
		MobileNo:         "+1-555-0199",
		BuyerAddress:     "100 Trade Plaza",
		BuyerCountry:     "US",
		TaxID:            "US-EIN-998877",
	}
	if err := db.Create(&lead).Error; err != nil {
		t.Fatalf("Failed to create test lead: %v", err)
	}
	defer db.Unscoped().Delete(&lead)

	deal := models.LeadProduct{
		LeadID:             lead.ID,
		ProductName:        "Stainless Steel Industrial Valves",
		Category:           "Machinery",
		HsCode:             "8481.80.30",
		OriginCountry:      "IN",
		DestinationCountry: "US",
		LoadingPort:        "Mundra Port",
		DestinationPort:    "Houston",
		Incoterm:           "CIF",
		PaymentMethod:      "Letter of Credit",
		TargetPrice:        120.0,
		TargetCurrency:     "USD",
		EstimatedQty:       500,
		EstimatedQtyUnit:   "MT",
		GrossWeight:        510000,
		NetWeight:          500000,
		WeightUnit:         "KG",
		TotalPackages:      1000,
		PackageType:        "Wooden Crates",
		PackagingType:      "Wooden Crates",
		BlAwbNumber:        "BL-SYNC-TEST-001",
		VesselName:         "MSC TEST ROUTE",
		VoyageNumber:       "V01",
		ContainerNumber:    "MSCU-9999001",
		SealNo:             "SL-9999",
		ContainerType:      "40' High Cube Dry Standard",
		Specifications:     "ASTM A351 CF8M Industrial Flanged Ball Valves — Hydrostatic Tested.",
		BankName:           "Standard Chartered Bank",
		BankSwift:          "SCBLINBBXXX",
		IsHazardous:        true,
		UnNumber:           "UN3077",
		ImdgClass:          "Class 9",
		PackingGroup:       "III",
		DgEmergencyContact: "+1-800-424-9300",
	}
	if err := db.Create(&deal).Error; err != nil {
		t.Fatalf("Failed to create test deal: %v", err)
	}
	defer func() {
		db.Unscoped().Where("product_id = ?", deal.ID).Delete(&models.GeneratedDocument{})
		db.Unscoped().Where("product_id = ?", deal.ID).Delete(&models.DealCosts{})
		db.Unscoped().Where("product_id = ?", deal.ID).Delete(&models.DealActivity{})
		db.Unscoped().Where("product_id = ?", deal.ID).Delete(&models.ShipmentLineItem{})
		db.Unscoped().Where("product_id = ?", deal.ID).Delete(&models.Shipment{})
		db.Unscoped().Delete(&deal)
	}()

	shipment := models.Shipment{
		FirmID:           firmID,
		ProductID:        &deal.ID,
		ShipmentSeq:      1,
		ShipmentCode:     "A",
		ShipmentQty:      500,
		BlNumber:         "BL-SYNC-TEST-001",
		VesselName:       "MSC TEST ROUTE",
		VoyageNumber:     "V01",
		PortOfLoading:    "Mundra Port",
		PortOfDischarge:  "Houston",
		GrossWeight:      510000,
		NetWeight:        500000,
		WeightUnit:       "KG",
		TotalPackages:    1000,
		PackageType:      "Wooden Crates",
		ContainerType:    "40' High Cube Dry Standard",
		ContainersData:   datatypes.JSON([]byte(`[{"container_no":"MSCU-9999001","seal_no":"SL-9999","type":"40' High Cube Dry Standard","tare_weight":3800}]`)),
		NotifyPartyName:  "Jane Importer",
		NotifyPartyAddress: "100 Trade Plaza",
		IsHazardous:      true,
		UnNumber:         "UN3077",
		ImdgClass:        "Class 9",
		PackingGroup:     "III",
		DgEmergencyContact: "+1-800-424-9300",
	}
	if err := db.Create(&shipment).Error; err != nil {
		t.Fatalf("Failed to create test shipment: %v", err)
	}

	// Step 1: Generate initial CommercialInvoice & ShippingInstructions while destined for US / Houston
	shipExtra := map[string]string{
		"shipment_id":      fmt.Sprintf("%d", shipment.ID),
		"bl_number":        "BL-SYNC-TEST-001",
		"bl_date":          "2026-12-01",
		"vessel_name":      "MSC TEST ROUTE",
		"actual_ship_date": "2026-12-01",
		"freight_terms":    "Freight Prepaid",
		"forwarder_name":   "Global Freight Ltd",
		"tenor":            "At Sight",
		"bank_name":        "State Bank of India",
		"bank_address":     "Mumbai",
		"lc_number":        "LC-TEST-999",
	}
	if _, err := docService.GenerateDocument(userID, deal.ID, "CommercialInvoice", shipExtra); err != nil {
		t.Fatalf("Initial CommercialInvoice failed: %v", err)
	}
	if _, err := docService.GenerateDocument(userID, deal.ID, "ShippingInstructions", shipExtra); err != nil {
		t.Fatalf("Initial ShippingInstructions failed: %v", err)
	}

	// Step 2: Edit Deal Destination Country -> "AU" (Australia) and Port of Discharge -> "Port Botany, Sydney"
	updateInput := models.UpdateProductInput{
		ProductName:        deal.ProductName,
		Category:           deal.Category,
		HsCode:             deal.HsCode,
		OriginCountry:      "IN",
		DestinationCountry: "AU",
		LoadingPort:        "Mundra Port",
		DestinationPort:    "Port Botany, Sydney",
		Incoterm:           deal.Incoterm,
		PaymentMethod:      deal.PaymentMethod,
		TargetPrice:        deal.TargetPrice,
		TargetCurrency:     deal.TargetCurrency,
		EstimatedQty:       deal.EstimatedQty,
		EstimatedQtyUnit:   deal.EstimatedQtyUnit,
		GrossWeight:        deal.GrossWeight,
		NetWeight:          deal.NetWeight,
		WeightUnit:         deal.WeightUnit,
		TotalPackages:      deal.TotalPackages,
		PackageType:        deal.PackageType,
		PackagingType:      deal.PackagingType,
		ContainerType:      deal.ContainerType,
		BlAwbNumber:        deal.BlAwbNumber,
		VesselName:         deal.VesselName,
		VoyageNumber:       deal.VoyageNumber,
		ContainerNumber:    deal.ContainerNumber,
		SealNo:             deal.SealNo,
		Specifications:     deal.Specifications,
		BankName:           deal.BankName,
		BankSwift:          deal.BankSwift,
	}

	updatedDeal, err := leadSvc.UpdateLeadProduct(deal.ID, updateInput)
	if err != nil {
		t.Fatalf("UpdateLeadProduct failed: %v", err)
	}

	// Reload Shipment & Lead from DB to verify synchronization
	var refreshedShipment models.Shipment
	if err := db.Preload("Containers").Preload("LineItems").First(&refreshedShipment, shipment.ID).Error; err != nil {
		t.Fatalf("Reload shipment failed: %v", err)
	}
	if refreshedShipment.PortOfDischarge != "Port Botany, Sydney" {
		t.Fatalf("Expected shipment.PortOfDischarge to sync to 'Port Botany, Sydney', got %q", refreshedShipment.PortOfDischarge)
	}

	var refreshedLead models.Lead
	if err := db.First(&refreshedLead, lead.ID).Error; err != nil {
		t.Fatalf("Reload lead failed: %v", err)
	}
	if refreshedLead.BuyerCountry != "AU" {
		t.Fatalf("Expected lead.BuyerCountry to sync to 'AU', got %q", refreshedLead.BuyerCountry)
	}

	// Step 3: Verify Batch Document Readiness across ALL 24 canonical documents
	batchReports := GetBatchDocumentReadiness(*updatedDeal, refreshedLead, firm, &refreshedShipment)
	if len(batchReports) != len(doccatalog.GetAll()) || len(batchReports) != 24 {
		t.Fatalf("Expected 24 canonical readiness reports, got %d", len(batchReports))
	}

	for docType, report := range batchReports {
		for _, f := range report.FilledFields {
			if f.FieldKey == "port_of_destination" || f.FieldKey == "port_of_discharge" {
				if f.Value != "Port Botany, Sydney" {
					t.Errorf("[%s] Readiness %s expected 'Port Botany, Sydney', got %q", docType, f.FieldKey, f.Value)
				}
			}
			if f.FieldKey == "destination_country" {
				if !strings.Contains(strings.ToUpper(f.Value), "AUSTRALIA") && strings.ToUpper(f.Value) != "AU" {
					t.Errorf("[%s] Readiness destination_country expected Australia/AU, got %q", docType, f.Value)
				}
			}
		}
		for _, mf := range report.MissingCritical {
			if mf.FieldKey == "port_of_destination" || mf.FieldKey == "port_of_discharge" || mf.FieldKey == "destination_country" {
				t.Errorf("[%s] Unexpected missing critical field %s after deal edit", docType, mf.FieldKey)
			}
		}
		for _, mf := range report.MissingRecommended {
			if mf.FieldKey == "port_of_destination" || mf.FieldKey == "port_of_discharge" || mf.FieldKey == "destination_country" {
				t.Errorf("[%s] Unexpected missing recommended field %s after deal edit", docType, mf.FieldKey)
			}
		}
	}

	// Step 4: Regenerate / Generate ALL 21 Canonical Documents and assert updated destination & port
	// Simulate frontend echoing buyer_country as extraData as an extra stress test
	allDocs := doccatalog.GetAll()
	for _, desc := range allDocs {
		docType := desc.CanonicalType
		genExtra := map[string]string{
			"shipment_id":      fmt.Sprintf("%d", refreshedShipment.ID),
			"bl_number":        "BL-SYNC-TEST-001",
			"bl_date":          "2026-12-01",
			"vessel_name":      "MSC TEST ROUTE",
			"actual_ship_date": "2026-12-01",
			"freight_terms":    "Freight Prepaid",
			"forwarder_name":   "Global Freight Ltd",
			"tenor":            "At Sight",
			"bank_name":        "State Bank of India",
			"bank_address":     "Mumbai",
			"lc_number":        "LC-TEST-999",
		}

		genDoc, err := docService.GenerateDocument(userID, deal.ID, docType, genExtra)
		if err != nil {
			t.Fatalf("[%s] GenerateDocument failed: %v", docType, err)
		}

		var data map[string]interface{}
		if err := json.Unmarshal([]byte(genDoc.DocData), &data); err != nil {
			t.Fatalf("[%s] Unmarshal DocData failed: %v", docType, err)
		}

		serializedLower := strings.ToLower(genDoc.DocData)
		if strings.Contains(serializedLower, "houston") {
			t.Errorf("[%s] Stale port 'Houston' leaked into regenerated document! Payload: %s", docType, genDoc.DocData)
		}

		// Assert port presence for documents that include port of discharge/destination
		if docType != "BillOfExchange" && docType != "LcComplianceReport" && docType != "Quotation" && docType != "ProformaInvoice" && docType != "SalesContract" {
			podVal := fmt.Sprintf("%v", data["port_of_discharge"])
			if podVal == "" || podVal == "<nil>" {
				podVal = fmt.Sprintf("%v", data["port_of_destination"])
			}
			if podVal != "Port Botany, Sydney" {
				t.Errorf("[%s] Expected port 'Port Botany, Sydney', got %q", docType, podVal)
			}
		}

		// Assert destination country updated to AU / Australia
		destVal := strings.ToUpper(fmt.Sprintf("%v", data["destination_country"]))
		if destVal != "AU" && destVal != "AUSTRALIA" {
			t.Errorf("[%s] Expected destination_country 'AU' or 'Australia', got %q", docType, destVal)
		}
	}
}

// TestAllEditDealAndShipmentInputs_SyncReadinessAndAll21Documents exercises every input field in
// Edit Deal Configuration and Shipment Details across DB persistence, zero/clear handling, partial PATCH preservation,
// all 21 Document Readiness reports, and generation/regeneration of all 21 canonical documents.
func TestAllEditDealAndShipmentInputs_SyncReadinessAndAll21Documents(t *testing.T) {
	cfg := config.Load()
	db := database.Connect(cfg)

	docRepo := repository.NewGeneratedDocRepository(db)
	firmRepo := repository.NewFirmRepository(db)
	leadRepo := repository.NewLeadRepository(db)
	shipmentRepo := repository.NewShipmentRepository(db)

	leadSvc := NewLeadService(leadRepo, firmRepo, nil, nil, nil, nil, shipmentRepo, nil, nil)
	docService := NewGeneratedDocService(docRepo, leadRepo, firmRepo, leadSvc)

	userID := uint(5)
	firmID := uint(1)

	var firm models.FirmProfile
	if err := db.First(&firm, firmID).Error; err != nil {
		t.Fatalf("Failed to load test firm: %v", err)
	}

	lead := models.Lead{
		FirmID:           firmID,
		UserID:           userID,
		OrganizationName: "Full Audit Trading GmbH",
		ContactName:      "Klaus Buyer",
		Email:            "klaus@fullaudit.example",
		MobileNo:         "+49-40-5550100",
		BuyerAddress:     "HafenCity 42, Hamburg",
		BuyerCountry:     "US",
		TaxID:            "DE-VAT-123456789",
	}
	if err := db.Create(&lead).Error; err != nil {
		t.Fatalf("Failed to create test lead: %v", err)
	}
	defer db.Unscoped().Delete(&lead)

	deal := models.LeadProduct{
		LeadID:             lead.ID,
		ProductName:        "Old Jasmine Rice",
		Category:           "Agri Products",
		SubCategory:        "Grains",
		HsCode:             "1006.30.10",
		OriginCountry:      "IN",
		DestinationCountry: "US",
		LoadingPort:        "Mundra Port",
		DestinationPort:    "Houston",
		Incoterm:           "CIF",
		PaymentMethod:      "TT Advance",
		TargetPrice:        100.0,
		TargetCurrency:     "USD",
		EstimatedUnitCost:  60.0,
		UnitCostCurrency:   "USD",
		EstimatedQty:       100,
		EstimatedQtyUnit:   "KG",
		GrossWeight:        102,
		NetWeight:          100,
		WeightUnit:         "KG",
		TotalPackages:      20,
		PackageType:        "PP Bags",
		PackagingType:      "PP Bags",
		Specifications:     "Old specs",
	}
	if err := db.Create(&deal).Error; err != nil {
		t.Fatalf("Failed to create test deal: %v", err)
	}
	defer func() {
		db.Unscoped().Where("product_id = ?", deal.ID).Delete(&models.GeneratedDocument{})
		db.Unscoped().Where("product_id = ?", deal.ID).Delete(&models.DealCosts{})
		db.Unscoped().Where("product_id = ?", deal.ID).Delete(&models.DealActivity{})
		db.Unscoped().Where("product_id = ?", deal.ID).Delete(&models.ShipmentLineItem{})
		db.Unscoped().Where("product_id = ?", deal.ID).Delete(&models.Shipment{})
		db.Unscoped().Delete(&deal)
	}()

	shipment := models.Shipment{
		FirmID:          firmID,
		ProductID:       &deal.ID,
		ShipmentSeq:     1,
		ShipmentCode:    "A",
		ShipmentQty:     100,
		GrossWeight:     102,
		NetWeight:       100,
		WeightUnit:      "KG",
		TotalPackages:   20,
		PackageType:     "PP Bags",
		PortOfLoading:   "Mundra Port",
		PortOfDischarge: "Houston",
		LineItems: []models.ShipmentLineItem{
			{
				ProductID:   deal.ID,
				Description: "Old Jasmine Rice",
				HsCode:      "1006.30.10",
				Quantity:    100,
				Unit:        "KG",
				NetWeight:   100,
				GrossWeight: 102,
				TotalPkgs:   20,
				PackageType: "PP Bags",
			},
		},
	}
	if err := db.Create(&shipment).Error; err != nil {
		t.Fatalf("Failed to create test shipment: %v", err)
	}

	// 1. Edit ALL Deal fields including clearing sub_category -> "" and switching Packaging to Wooden Crates, Origin to TH, Dest to DE
	editInput := models.UpdateProductInput{
		ProductName:        "Precision Steel Valves V2",
		Category:           "Machinery",
		SubCategory:        "",
		HsCode:             "8481.80.90",
		OriginCountry:      "TH",
		DestinationCountry: "DE",
		LoadingPort:        "Laem Chabang",
		DestinationPort:    "Hamburg",
		Incoterm:           "FOB",
		PaymentMethod:      "Letter of Credit",
		TargetPrice:        250.0,
		TargetCurrency:     "EUR",
		EstimatedUnitCost:  140.0,
		UnitCostCurrency:   "EUR",
		EstimatedQty:       50,
		EstimatedQtyUnit:   "MT",
		GrossWeight:        52,
		NetWeight:          50,
		WeightUnit:         "MT",
		PackagingType:      "Wooden Crates",
		Specifications:     "ISO 9001 Stainless Steel Industrial Valves",
		CategoryData:       datatypes.JSON([]byte(`{"custom_tare_kg":40,"packaging_description":"ISPM-15 treated wooden crates"}`)),
		RawKeys: map[string]bool{
			"product_name": true, "category": true, "sub_category": true, "hs_code": true,
			"origin_country": true, "destination_country": true, "loading_port": true, "destination_port": true,
			"incoterm": true, "payment_method": true, "target_price": true, "target_currency": true,
			"estimated_unit_cost": true, "unit_cost_currency": true, "estimated_qty": true, "estimated_qty_unit": true,
			"gross_weight": true, "net_weight": true, "weight_unit": true, "packaging_type": true,
			"specifications": true, "category_data": true,
		},
	}

	updatedDeal, err := leadSvc.UpdateLeadProduct(deal.ID, editInput)
	if err != nil {
		t.Fatalf("UpdateLeadProduct (full edit) failed: %v", err)
	}
	if updatedDeal.SubCategory != "" {
		t.Fatalf("Expected cleared sub_category to persist as '', got %q", updatedDeal.SubCategory)
	}
	if updatedDeal.PackageType != "Wooden Crates" {
		t.Fatalf("Expected product.PackageType to sync with PackagingType 'Wooden Crates', got %q", updatedDeal.PackageType)
	}

	// Verify partial PATCH preserves existing fields without zeroing them
	telexTrue := true
	afterPatch, err := leadSvc.UpdateLeadProduct(deal.ID, models.UpdateProductInput{
		TelexReleaseAuthorized: &telexTrue,
		RawKeys:                map[string]bool{"telex_release_authorized": true},
	})
	if err != nil {
		t.Fatalf("Partial PATCH failed: %v", err)
	}
	if afterPatch.TargetPrice != 250.0 || afterPatch.DestinationPort != "Hamburg" || !afterPatch.TelexReleaseAuthorized {
		t.Fatalf("Partial PATCH corrupted existing deal fields: price=%v port=%q telex=%v", afterPatch.TargetPrice, afterPatch.DestinationPort, afterPatch.TelexReleaseAuthorized)
	}

	// 2. Update ALL Shipment Details inputs via UpdateDealShipment (including extra UI key custom_tare_kg & empty numeric cbm)
	shipUpdate := map[string]interface{}{
		"shipment_qty":         float64(50),
		"transport_mode":       "Sea",
		"purchase_order_ref":   "PO-AUDIT-2026",
		"vgm_method":           "Method 1 — Weighing",
		"vessel_name":          "MSC HAMBURG AUDIT",
		"voyage_number":        "V99E",
		"bl_awb_number":        "MSCU-AUDIT-7788",
		"gross_weight":         float64(52),
		"net_weight":           float64(50),
		"weight_unit":          "MT",
		"total_packages":       float64(40),
		"package_type":         "Wooden Crates",
		"custom_tare_kg":       float64(40), // UI-only key must be safely ignored, not trigger SQL error
		"shipping_marks":       "AUDIT MARK HAMBURG 1-40",
		"notify_party_name":    "Nordic Customs Brokers GmbH",
		"notify_party_address": "Elbchaussee 10, Hamburg",
		"also_notify_name":     "Elbe Forwarding Agent",
		"also_notify_address":  "Terminal 3, Hamburg",
		"bank_name":            "Deutsche Bank AG",
		"cbm":                  "", // Cleared numeric must be coerced to 0
		"dimensions_cm":        "120x100x100",
		"is_hazardous":         true,
		"un_number":            "UN3077",
		"imdg_class":           "Class 9: Miscellaneous DG",
		"packing_group":        "III",
		"dg_emergency_contact": "+49-40-9999999",
		"containers_data":      datatypes.JSON([]byte(`[{"container_no":"MSCU-AUDIT-01","seal_no":"SL-AUDIT-01","type":"40' High Cube (40HC)","tare_weight":3900}]`)),
		"line_items": []map[string]interface{}{
			{
				"container_no":   "MSCU-AUDIT-01",
				"shipping_marks": "AUDIT MARK HAMBURG 1-40",
				"description":    "Precision Steel Valves V2",
				"hs_code":        "8481.80.90",
				"pkg_type":       "Wooden Crates",
				"units_per_pkg":  1250,
				"pkgs":           40,
				"quantity":       50,
				"unit":           "MT",
				"gross_weight":   52,
				"net_weight":     50,
				"cbm":            32,
			},
		},
	}
	if err := leadSvc.UpdateDealShipment(firmID, deal.ID, shipment.ID, shipUpdate); err != nil {
		t.Fatalf("UpdateDealShipment failed: %v", err)
	}

	var refreshedShipment models.Shipment
	if err := db.Preload("Containers").Preload("LineItems").First(&refreshedShipment, shipment.ID).Error; err != nil {
		t.Fatalf("Reload shipment failed: %v", err)
	}
	var refreshedLead models.Lead
	if err := db.First(&refreshedLead, lead.ID).Error; err != nil {
		t.Fatalf("Reload lead failed: %v", err)
	}
	var refreshedDeal models.LeadProduct
	if err := db.Preload("Shipments").First(&refreshedDeal, deal.ID).Error; err != nil {
		t.Fatalf("Reload deal failed: %v", err)
	}

	// 3. Verify Batch Document Readiness across all 24 documents reflects every edited input
	reports := GetBatchDocumentReadiness(refreshedDeal, refreshedLead, firm, &refreshedShipment)
	if len(reports) != len(doccatalog.GetAll()) || len(reports) != 24 {
		t.Fatalf("Expected 24 readiness reports, got %d", len(reports))
	}
	expectedFilledChecks := map[string]string{
		"product_name":        "Precision Steel Valves V2",
		"hs_code":             "8481.80.90",
		"origin_country":      "Thailand",
		"destination_country": "Germany",
		"port_of_loading":     "Laem Chabang",
		"port_of_destination": "Hamburg",
		"port_of_discharge":   "Hamburg",
		"incoterm":            "FOB",
		"payment_method":      "Letter of Credit",
		"currency":            "EUR",
		"package_type":        "Wooden Crates",
		"packaging_type":      "Wooden Crates",
		"vessel_name":         "MSC HAMBURG AUDIT",
		"voyage_number":       "V99E",
		"bl_awb_number":       "MSCU-AUDIT-7788",
		"shipping_marks":      "AUDIT MARK HAMBURG 1-40",
		"container_number":    "MSCU-AUDIT-01",
		"seal_no":             "SL-AUDIT-01",
	}
	for docType, rep := range reports {
		for _, f := range rep.FilledFields {
			if want, ok := expectedFilledChecks[f.FieldKey]; ok {
				if f.Value != want {
					t.Errorf("[%s] Readiness field %s: expected %q, got %q", docType, f.FieldKey, want, f.Value)
				}
			}
		}
	}

	// 4. Generate all 21 documents and check specific key fields from Edit Deal & Shipment Details
	for _, desc := range doccatalog.GetAll() {
		docType := desc.CanonicalType
		genExtra := map[string]string{
			"shipment_id":      fmt.Sprintf("%d", refreshedShipment.ID),
			"bl_number":        "MSCU-AUDIT-7788",
			"bl_date":          "2026-12-01",
			"vessel_name":      "MSC HAMBURG AUDIT",
			"actual_ship_date": "2026-12-01",
			"freight_terms":    "Freight Collect",
			"forwarder_name":   "Hamburg Global Spedition",
			"tenor":            "At Sight",
			"bank_name":        "State Bank of India",
			"bank_address":     "Mumbai",
			"lc_number":        "LC-DE-2026-88",
		}
		doc, err := docService.GenerateDocument(userID, deal.ID, docType, genExtra)
		if docType == "RodtepClaimSheet" {
			// Deal Origin=TH / LoadingPort=Laem Chabang is strictly ineligible for India-only RoDTEP
			if err == nil {
				t.Fatalf("[RodtepClaimSheet] Expected validation block for TH-origin shipment, but succeeded")
			}
			continue
		}
		if err != nil {
			t.Fatalf("[%s] GenerateDocument failed: %v", docType, err)
		}

		var data map[string]interface{}
		if err := json.Unmarshal([]byte(doc.DocData), &data); err != nil {
			t.Fatalf("[%s] Unmarshal DocData failed: %v", docType, err)
		}

		// Verify old jasmine rice / Houston did not leak into any document
		lower := strings.ToLower(doc.DocData)
		if strings.Contains(lower, "old jasmine rice") || strings.Contains(lower, "houston") {
			t.Errorf("[%s] Stale deal/port leaked into generated doc: %s", docType, doc.DocData)
		}

		// Spot-check critical cross-document propagations
		switch docType {
		case "WoodPackagingDeclaration":
			if data["declaration_mode"] != "TREATED_WOOD" {
				t.Errorf("[WoodPackagingDeclaration] Expected TREATED_WOOD after Wooden Crates edit, got %v", data["declaration_mode"])
			}
		case "WeightCertificate":
			if data["shipping_marks"] != "AUDIT MARK HAMBURG 1-40" {
				t.Errorf("[WeightCertificate] Expected updated shipping_marks, got %v", data["shipping_marks"])
			}
		case "ShippingInstructions":
			if items, ok := data["line_items"].([]interface{}); ok && len(items) > 0 {
				item0 := items[0].(map[string]interface{})
				if item0["origin_country"] != "Thailand" {
					t.Errorf("[ShippingInstructions] Expected line item origin_country 'Thailand', got %v", item0["origin_country"])
				}
			}
		case "NonDgDeclaration":
			if !strings.Contains(fmt.Sprintf("%v", data["gross_weight"]), "52") || strings.Contains(fmt.Sprintf("%v", data["gross_weight"]), "52000.00 MT") {
				t.Errorf("[NonDgDeclaration] Gross weight unit mismatch: %v", data["gross_weight"])
			}
		case "BeneficiaryCertificate":
			if data["issuing_bank"] != "Deutsche Bank AG" {
				t.Errorf("[BeneficiaryCertificate] Expected shipment bank_name 'Deutsche Bank AG', got %v", data["issuing_bank"])
			}
		}
	}
}
