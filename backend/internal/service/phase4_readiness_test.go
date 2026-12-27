package service

import (
	"testing"

	"exim-backend/internal/doccatalog"
	"exim-backend/internal/models"
)

func TestPhase4_ReadinessZeroFallbackAndScopeIsolation(t *testing.T) {
	// Firm profile
	firm := models.FirmProfile{
		ID:             1,
		CompanyName:    "Acme Global Exports Ltd",
		CompanyAddress: "123 Port Road, Mundra, Gujarat, India",
		BankName:       "State Bank of India",
		BankBranch:     "Commercial Branch, Mumbai",
		BankAccountNo:  "9876543210123",
		BankSWIFT:      "SBININBB123",
		IECCode:        "0301020304",
		ADCode:         "1234567",
		GSTIN:          "24AAACA1234A1Z5",
		FirmCountry:    "IN",
	}

	// Buyer lead
	lead := models.Lead{
		ID:               10,
		FirmID:           1,
		OrganizationName: "Dubai Food Importers LLC",
		ContactName:      "Ahmed Al-Mansoor",
		BuyerAddress:     "Al Quoz Industrial Area 3, Dubai, UAE",
		BuyerCountry:     "United Arab Emirates",
	}

	// Product / Master Contract (Deal level has legacy fields populated from RFQ/Quotation phase)
	product := models.LeadProduct{
		ID:                 44,
		LeadID:             10,
		ProductName:        "Indian 1121 Basmati Rice",
		EstimatedQty:       250000, // Master contract: 250,000 KG
		EstimatedQtyUnit:   "KG",
		TargetPrice:        0.48,   // $0.48 / KG ($120,000 contract)
		TargetCurrency:     "USD",
		Incoterm:           "CIF",
		PaymentMethod:      "Letter of Credit (LC) at Sight",
		HsCode:             "1006.30.20",
		OriginCountry:      "India",
		DestinationCountry: "United Arab Emirates",
		LoadingPort:        "Mundra Port (INMUN)",
		DestinationPort:    "Jebel Ali Port (AEJEA)",
		PackageType:        "50kg PP Bags",
		Specifications:     "Purity: 95%, Average Grain Length: 8.35mm, Moisture: 12.5% max",
		// Legacy fields on product table that should NEVER leak into an empty partial shipment:
		BlAwbNumber:     "LEGACY-PRODUCT-BL-999",
		VesselName:      "LEGACY-VESSEL-OCEAN",
		VoyageNumber:    "LEGACY-VOY-001",
		ContainerNumber: "LEGACY-CONT-1111",
		SealNo:          "LEGACY-SEAL-888",
		GrossWeight:     260000,
		NetWeight:       250000,
		TotalPackages:   5000,
	}

	prodID := uint(44)

	t.Run("SubTest 1: Empty Shipment Must Fail-Closed With Zero Fallback to Product Legacy Fields", func(t *testing.T) {
		// Shipment 3: An empty shipment with no BL, no containers, zero weights, zero quantity
		emptyShipment := &models.Shipment{
			ID:             25,
			ProductID:      &prodID,
			ShipmentSeq:    3,
			ShipmentCode:   "C",
			ShipmentQty:    0,
			GrossWeight:    0,
			NetWeight:      0,
			TotalPackages:  0,
			BlNumber:       "",
			VesselName:     "",
			ContainersData: []byte("[]"),
		}

		report := GetDocumentReadiness("CommercialInvoice", product, lead, firm, emptyShipment)

		// 1. BL/AWB number must be in MissingCritical
		blMissing := false
		for _, f := range report.MissingCritical {
			if f.FieldKey == "bl_awb_number" {
				blMissing = true
				break
			}
		}
		if !blMissing {
			t.Errorf("FAIL: Expected 'bl_awb_number' to be in MissingCritical for empty shipment! Report: %+v", report)
		}

		// 2. Quantity must be in MissingCritical (since shipment has 0 qty, 0 net weight, 0 line items)
		qtyMissing := false
		for _, f := range report.MissingCritical {
			if f.FieldKey == "quantity" {
				qtyMissing = true
				break
			}
		}
		if !qtyMissing {
			t.Errorf("FAIL: Expected 'quantity' to be in MissingCritical for empty shipment! Zero fallback violated.")
		}

		// 3. None of the filled fields must contain the legacy product BL
		for _, f := range report.FilledFields {
			if f.FieldKey == "bl_awb_number" && f.Value == "LEGACY-PRODUCT-BL-999" {
				t.Fatalf("CRITICAL SECURITY INVARIANT VIOLATED: Legacy product BL leaked into empty shipment!")
			}
		}

		t.Logf("✅ Zero-Fallback Invariant Verified: Empty shipment readiness score is %d%% (bl_awb_number and quantity correctly flagged missing)", report.ReadinessScore)
	})

	t.Run("SubTest 2: Configured Partial Shipment 1 Must Read Shipment Values Exclusively", func(t *testing.T) {
		// Shipment 1: 50,000 KG / 1,000 PP bags / 2 Containers / Active BL
		shipment1 := &models.Shipment{
			ID:               23,
			ProductID:        &prodID,
			ShipmentSeq:      1,
			ShipmentCode:     "A",
			ShipmentQty:      50000,
			GrossWeight:      51200,
			NetWeight:        50000,
			WeightUnit:       "KG",
			TotalPackages:    1000,
			PackageType:      "50kg PP Bags",
			BlNumber:         "MEDU99887766",
			VesselName:       "MSC GÜLSÜN",
			VoyageNumber:     "2601W",
			PortOfLoading:    "Mundra Port (INMUN)",
			PortOfDischarge:  "Jebel Ali Port (AEJEA)",
			ContainerType:    "40' High Cube",
			ContainersData:   []byte(`[{"container_no":"MSCU-1111","seal_no":"SL-01","tare_weight":3800},{"container_no":"MSCU-2222","seal_no":"SL-02","tare_weight":3800}]`),
			Containers: []models.ShipmentContainer{
				{ContainerNo: "MSCU-1111", EquipmentType: "40' High Cube"},
				{ContainerNo: "MSCU-2222", EquipmentType: "40' High Cube"},
			},
		}

		ciReport := GetDocumentReadiness("CommercialInvoice", product, lead, firm, shipment1)
		if ciReport.ReadinessScore < 90 {
			t.Errorf("Expected high readiness score for Shipment 1 CommercialInvoice, got %d%% (Missing: %+v)", ciReport.ReadinessScore, ciReport.MissingCritical)
		}

		// Verify quantity field value
		for _, f := range ciReport.FilledFields {
			if f.FieldKey == "quantity" {
				if f.Value != "50000" {
					t.Errorf("Expected consignment quantity 50000, got %s", f.Value)
				}
			}
			if f.FieldKey == "bl_awb_number" {
				if f.Value != "MEDU99887766" {
					t.Errorf("Expected consignment BL MEDU99887766, got %s", f.Value)
				}
			}
		}

		// Verify SOLAS VGM Declaration readiness
		vgmReport := GetDocumentReadiness("SolasVgmDeclaration", product, lead, firm, shipment1)
		if vgmReport.ReadinessScore < 90 {
			t.Errorf("Expected high readiness score for Shipment 1 SolasVgmDeclaration, got %d%% (Missing: %+v)", vgmReport.ReadinessScore, vgmReport.MissingCritical)
		}

		// Verify Weight Certificate readiness
		wcReport := GetDocumentReadiness("WeightCertificate", product, lead, firm, shipment1)
		if wcReport.ReadinessScore < 90 {
			t.Errorf("Expected high readiness score for Shipment 1 WeightCertificate, got %d%% (Missing: %+v)", wcReport.ReadinessScore, wcReport.MissingCritical)
		}

		t.Logf("✅ Configured Consignment Verified: CI=%d%%, VGM=%d%%, WC=%d%% with accurate consignment metrics",
			ciReport.ReadinessScore, vgmReport.ReadinessScore, wcReport.ReadinessScore)
	})

	t.Run("SubTest 3: Order-Scoped Document Evaluates Master Contract Quantities Even When Empty Shipment Passed", func(t *testing.T) {
		// Even if the caller passes an empty partial shipment (Shipment 3 with 0 qty),
		// SalesContract is ORDER-scoped and must strictly evaluate against the master deal contract (250,000 KG)
		emptyShipment := &models.Shipment{
			ID:          25,
			ProductID:   &prodID,
			ShipmentQty: 0,
			GrossWeight: 0,
		}

		scReport := GetDocumentReadiness("SalesContract", product, lead, firm, emptyShipment)
		if scReport.ReadinessScore < 95 {
			t.Errorf("Expected 100%% readiness for SalesContract, got %d%% (Missing: %+v)", scReport.ReadinessScore, scReport.MissingCritical)
		}

		foundQty := false
		for _, f := range scReport.FilledFields {
			if f.FieldKey == "quantity" {
				foundQty = true
				if f.Value != "250000" {
					t.Errorf("Expected master contract quantity 250000 for SalesContract, got %s", f.Value)
				}
			}
		}
		if !foundQty {
			t.Errorf("Expected quantity field to be filled for SalesContract")
		}

		// Also check ProformaInvoice
		piReport := GetDocumentReadiness("ProformaInvoice", product, lead, firm, emptyShipment)
		if piReport.ReadinessScore < 95 {
			t.Errorf("Expected high readiness for ProformaInvoice, got %d%%", piReport.ReadinessScore)
		}

		t.Logf("✅ Order Scope Immunity Verified: SalesContract (%d%%) and PI (%d%%) strictly evaluate master contract volume (250,000 KG) despite empty partial shipment",
			scReport.ReadinessScore, piReport.ReadinessScore)
	})

	t.Run("SubTest 4: Batch Readiness Evaluates All 20 Catalog Documents in One Call", func(t *testing.T) {
		shipment1 := &models.Shipment{
			ID:               23,
			ProductID:        &prodID,
			ShipmentSeq:      1,
			ShipmentCode:     "A",
			ShipmentQty:      50000,
			GrossWeight:      51200,
			NetWeight:        50000,
			BlNumber:         "MEDU99887766",
			VesselName:       "MSC GÜLSÜN",
			ContainersData:   []byte(`[{"container_no":"MSCU-1111"}]`),
		}

		batchReports := GetBatchDocumentReadiness(product, lead, firm, shipment1)

		allDescriptors := doccatalog.GetAll()
		if len(batchReports) != len(allDescriptors) {
			t.Fatalf("Expected batch readiness to return %d reports, got %d", len(allDescriptors), len(batchReports))
		}

		for _, desc := range allDescriptors {
			report, ok := batchReports[desc.CanonicalType]
			if !ok {
				t.Errorf("Missing batch report for canonical document %s", desc.CanonicalType)
				continue
			}
			if report.DocType != desc.CanonicalType {
				t.Errorf("DocType mismatch: expected %s, got %s", desc.CanonicalType, report.DocType)
			}
			if report.ReadinessScore < 0 || report.ReadinessScore > 100 {
				t.Errorf("Invalid readiness score %d for %s", report.ReadinessScore, desc.CanonicalType)
			}
		}

		t.Logf("✅ Batch Readiness Verified: Evaluated all %d canonical documents in a single in-memory pass!", len(batchReports))
	})
}
