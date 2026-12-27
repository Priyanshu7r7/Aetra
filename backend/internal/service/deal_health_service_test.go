package service

import (
	"encoding/json"
	"testing"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"exim-backend/internal/service/ledger"

	"gorm.io/datatypes"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupDealHealthTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open sqlite db: %v", err)
	}
	if err := db.AutoMigrate(
		&models.User{},
		&models.FirmProfile{},
		&models.Lead{},
		&models.LeadProduct{},
		&models.DealCosts{},
		&models.DealActivity{},
		&models.DealCommitment{},
		&models.ProductStageHistory{},
		&models.ProductDocument{},
		&models.GeneratedDocument{},
		&models.LcComplianceRecord{},
		&models.Shipment{},
		&models.ShipmentContainer{},
		&models.ShipmentLineItem{},
		&models.SanctionsScreeningLog{},
		&models.SanctionsOverride{},
	); err != nil {
		t.Fatalf("automigrate failed: %v", err)
	}
	return db
}

func seedBaseHealthyDeal(t *testing.T, db *gorm.DB, stage int, complianceStatus string, flags []RedFlag, cogs float64) models.LeadProduct {
	t.Helper()
	var firm models.FirmProfile
	if err := db.Where("user_id = ?", 1).First(&firm).Error; err != nil {
		firm = models.FirmProfile{UserID: 1, CompanyName: "Munnu Exports", FirmCountry: "IN"}
		db.Create(&firm)
	}

	lead := models.Lead{FirmID: firm.ID, UserID: 1, OrganizationName: "Alpha Grain Exporters LLC", ContactName: "Robert Chen"}
	db.Create(&lead)

	flagBytes, _ := json.Marshal(flags)
	now := time.Now()
	deal := models.LeadProduct{
		LeadID:                  lead.ID,
		ProductName:             "US Long Grain White Rice",
		HsCode:                  "100630",
		OriginCountry:           "IN",
		DestinationCountry:      "AE",
		PipelineStage:           stage,
		Incoterm:                "CIF",
		LoadingPort:             "Nhava Sheva",
		DestinationPort:         "Jebel Ali",
		TargetPrice:             480,
		EstimatedQty:            100,
		TargetCurrency:          "USD",
		PaymentMethod:           "Letter of Credit",
		PaymentVerifiedAt:       &now,
		Specifications:          "Long grain white rice 5% broken sortex clean",
		OverallComplianceStatus: complianceStatus,
		RedFlagCount:            len(flags),
		RedFlags:                datatypes.JSON(flagBytes),
	}
	db.Create(&deal)

	db.Create(&models.DealCosts{
		ProductID:   deal.ID,
		CostOfGoods: cogs,
		FreightCost: 1500,
		Currency:    "USD",
	})
	db.Create(&models.DealActivity{
		ProductID:    deal.ID,
		ActivityType: "Call",
		Summary:      "Confirmed shipment schedule with buyer",
	})
	// Stage 1 mandatory generated docs finalized
	for _, dt := range []string{"ProformaInvoice", "SalesContract"} {
		db.Create(&models.GeneratedDocument{
			ProductID: deal.ID,
			DocType:   dt,
			DocNumber: dt + "-001",
			Status:    "finalized",
			DocData:   `{}`,
		})
	}
	// Uploaded verified LC
	db.Create(&models.ProductDocument{
		ProductID:  deal.ID,
		DocSlot:    "letter_of_credit_mt700",
		FileName:   "mt700.pdf",
		FilePath:   "uploads/mt700.pdf",
		IsVerified: true,
	})
	return deal
}

func TestDealHealthService_ComplianceCapsAndStageAwareness(t *testing.T) {
	db := setupDealHealthTestDB(t)
	svc := NewDealHealthService(repository.NewLeadRepository(db))

	// 1. Confirmed Sanctions MATCH must cap score <= 15% even with complete commercial/doc data
	matchDeal := seedBaseHealthyDeal(t, db, 1, "MATCH", nil, 30000)
	matchAnalysis := svc.AnalyzeDealHealth(matchDeal.ID)
	if matchAnalysis.Score > 15 {
		t.Errorf("expected MATCH deal capped <= 15, got %d", matchAnalysis.Score)
	}
	if matchAnalysis.RiskBand != "BLOCKED" || matchAnalysis.CapApplied == nil || !matchAnalysis.CapApplied.Capped {
		t.Errorf("expected BLOCKED with CapApplied, got band=%s cap=%+v", matchAnalysis.RiskBand, matchAnalysis.CapApplied)
	}

	// 2. Medium Vessel Flag must cap score <= 69% (ATTENTION) rather than showing 92% green
	vesselFlag := []RedFlag{{
		PatternCode: "RF_VESSEL",
		PatternName: "Ocean Vessel — Manual Flag Check Recommended",
		Severity:    "MEDIUM",
	}}
	vesselDeal := seedBaseHealthyDeal(t, db, 1, "CLEAR", vesselFlag, 30000)
	vesselAnalysis := svc.AnalyzeDealHealth(vesselDeal.ID)
	if vesselAnalysis.Score > 69 {
		t.Errorf("expected MEDIUM vessel flag deal capped <= 69, got %d", vesselAnalysis.Score)
	}
	if vesselAnalysis.RiskBand != "ATTENTION" || vesselAnalysis.CapApplied == nil {
		t.Errorf("expected ATTENTION cap for medium flag, got band=%s", vesselAnalysis.RiskBand)
	}

	// 3. Healthy Stage 1 deal (CLEAR, 0 flags, positive margin, docs ready, recent activity)
	healthyDeal := seedBaseHealthyDeal(t, db, 1, "CLEAR", nil, 30000)
	healthyAnalysis := svc.AnalyzeDealHealth(healthyDeal.ID)
	if healthyAnalysis.Score < 85 || healthyAnalysis.RiskBand != "HEALTHY" {
		t.Errorf("expected healthy Stage 1 deal >= 85 HEALTHY, got %d (%s)", healthyAnalysis.Score, healthyAnalysis.RiskBand)
	}
	if len(healthyAnalysis.Pillars) != 4 {
		t.Errorf("expected 4 health pillars, got %d", len(healthyAnalysis.Pillars))
	}

	// 4. Negative P&L margin triggers <= 69% cap
	lossDeal := seedBaseHealthyDeal(t, db, 1, "CLEAR", nil, 55000) // revenue is 48,000
	lossAnalysis := svc.AnalyzeDealHealth(lossDeal.ID)
	if lossAnalysis.Score > 69 || lossAnalysis.CapApplied == nil {
		t.Errorf("expected negative margin deal capped <= 69, got %d (cap=%+v)", lossAnalysis.Score, lossAnalysis.CapApplied)
	}

	// 5. Verify failing items sort ahead of met items and include rich UI fields
	for _, item := range vesselAnalysis.Breakdown {
		if item.Label == "" || item.Type == "" || item.Impact == "" {
			t.Errorf("expected populated UI metadata on criterion %+v", item)
		}
	}
	if len(vesselAnalysis.Breakdown) > 0 && vesselAnalysis.Breakdown[0].Met {
		t.Errorf("expected un-met vessel flag criterion sorted first in breakdown")
	}

	// 6. Verify tt_receipt, verified shipping_bill, and MEDIUM red-flag acknowledgement clear caps & penalties
	stage5Deal := seedBaseHealthyDeal(t, db, 5, "CLEAR", vesselFlag, 30000)
	db.Model(&models.LeadProduct{}).Where("id = ?", stage5Deal.ID).Updates(map[string]interface{}{
		"payment_method":           "TT Advance",
		"payment_verified_at":      nil,
		"export_declaration_filed": false,
		"bl_awb_number":            "MSC-HOU-998877",
		"vessel_name":              "MSC GULSUN",
	})
	// Replace mt700 with tt_receipt + shipping_bill verified
	db.Where("product_id = ?", stage5Deal.ID).Delete(&models.ProductDocument{})
	db.Create(&models.ProductDocument{
		ProductID:  stage5Deal.ID,
		DocSlot:    "tt_receipt",
		FileName:   "tt_adv.pdf",
		FilePath:   "uploads/tt_adv.pdf",
		IsVerified: true,
	})
	db.Create(&models.ProductDocument{
		ProductID:  stage5Deal.ID,
		DocSlot:    "shipping_bill",
		FileName:   "sb.pdf",
		FilePath:   "uploads/sb.pdf",
		IsVerified: true,
	})

	beforeAck := svc.AnalyzeDealHealth(stage5Deal.ID)
	if beforeAck.Score > 69 {
		t.Fatalf("expected RF004 cap <= 69 before acknowledge, got %d", beforeAck.Score)
	}
	for _, item := range beforeAck.Breakdown {
		if (item.Key == "payment_security" || item.Key == "customs_title_hygiene") && !item.Met {
			t.Errorf("expected %s to pass with verified tt_receipt + shipping_bill, got desc=%q", item.Key, item.Description)
		}
	}

	actor := ledger.ActorContext{UserID: 1, FirmID: 1, Name: "Exporter Officer", Role: "firm_owner", SourceEngine: ledger.SourceUserUI}
	flags, err := AcknowledgeRedFlag(db, stage5Deal.ID, 1, "RF_VESSEL", "Verified non-shadow flag on MarineTraffic", actor)
	if err != nil {
		t.Fatalf("AcknowledgeRedFlag failed: %v", err)
	}
	if len(flags) != 1 || !flags[0].Acknowledged {
		t.Fatalf("expected RF004 acknowledged=true, got %+v", flags)
	}
	afterAck := svc.AnalyzeDealHealth(stage5Deal.ID)
	if afterAck.CapApplied != nil || afterAck.Score <= 69 {
		t.Errorf("expected cap lifted and score > 69 after verifying RF004, got score=%d cap=%+v", afterAck.Score, afterAck.CapApplied)
	}

	// 7. Finalized pre-filing ShippingBillDataSheet must NOT substitute for uploaded shipping_bill customs clearance
	sheetOnlyDeal := seedBaseHealthyDeal(t, db, 4, "CLEAR", nil, 30000)
	db.Model(&models.LeadProduct{}).Where("id = ?", sheetOnlyDeal.ID).Update("export_declaration_filed", false)
	db.Create(&models.GeneratedDocument{
		ProductID: sheetOnlyDeal.ID,
		DocType:   "ShippingBillDataSheet",
		DocNumber: "SB-SHEET-001",
		Status:    "finalized",
		DocData:   `{}`,
	})
	sheetAnalysis := svc.AnalyzeDealHealth(sheetOnlyDeal.ID)
	for _, item := range sheetAnalysis.Breakdown {
		if item.Key == "customs_title_hygiene" && item.Met {
			t.Errorf("expected finalized ShippingBillDataSheet alone NOT to pass customs_title_hygiene")
		}
	}
}
