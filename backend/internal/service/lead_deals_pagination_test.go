package service

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupPaginationTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open sqlite db: %v", err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)

	if err := db.AutoMigrate(
		&models.FirmProfile{},
		&models.FirmDealCounter{},
		&models.Lead{},
		&models.PlatformHistory{},
		&models.LeadProduct{},
		&models.ProductDocument{},
		&models.DealActivity{},
		&models.DealCosts{},
	); err != nil {
		t.Fatalf("failed to automigrate: %v", err)
	}
	return db
}

func TestLeadPaginationAndSummary(t *testing.T) {
	db := setupPaginationTestDB(t)
	repo := repository.NewLeadRepository(db)
	svc := NewLeadService(repo, nil, nil, nil, nil, nil, nil, nil, nil)

	lead1 := models.Lead{
		PublicID:         "LD-1001",
		FirmID:           1,
		OrganizationName: "Alpha Grain Exporters Llc",
		ContactName:      "Robert Chen",
		BuyerCountry:     "United States",
		Status:           "qualified",
		Email:            "r.chen@alphagrain.com",
	}
	lead2 := models.Lead{
		PublicID:         "LD-2001",
		FirmID:           2,
		OrganizationName: "Beta Other Firm Ltd",
		ContactName:      "Jane Doe",
		BuyerCountry:     "United Kingdom",
		Status:           "new",
		Email:            "jane@beta.co.uk",
	}
	if err := db.Create(&lead1).Error; err != nil {
		t.Fatalf("create lead1: %v", err)
	}
	if err := db.Create(&lead2).Error; err != nil {
		t.Fatalf("create lead2: %v", err)
	}
	if err := db.Create(&models.PlatformHistory{LeadID: lead1.ID, Platform: "Direct"}).Error; err != nil {
		t.Fatalf("create platform entry: %v", err)
	}

	now := time.Now().UTC()
	var expectedPipeline float64

	// Create 25 active deals: 20 running + 5 closed.
	for i := 1; i <= 25; i++ {
		stage := (i % 6) + 1
		var paidAt *time.Time
		exportFiled := false

		if i <= 3 {
			// Stage 8 is always closed.
			stage = 8
		} else if i <= 5 {
			// Stage 7 is closed ONLY when payment received AND export declaration filed.
			stage = 7
			paidAt = &now
			exportFiled = true
		} else if i == 6 {
			// Stage 7 without export declaration must stay running.
			stage = 7
			paidAt = &now
			exportFiled = false
		}

		productName := fmt.Sprintf("Export Shipment #%d", i)
		port := "Houston (USHOU)"
		if i == 12 {
			productName = "Super Basmati Sella Rice"
			port = "Jebel Ali Port"
		}

		qty := float64(10 + i)
		price := 100.0
		expectedPipeline += qty * price

		p := models.LeadProduct{
			LeadID:                 lead1.ID,
			DealNumber:             i,
			ProductName:            productName,
			PurchaseOrderRef:       fmt.Sprintf("PO-2026-%02d", i),
			Category:              "Agri Products",
			PipelineStage:         stage,
			PaymentMethod:         "Letter of Credit",
			DestinationPort:       port,
			DestinationCountry:    "UAE",
			Incoterm:              "CIF",
			EstimatedQty:          qty,
			TargetPrice:           price,
			PaymentReceivedAt:     paidAt,
			ExportDeclarationFiled: exportFiled,
		}
		if err := db.Create(&p).Error; err != nil {
			t.Fatalf("create deal %d: %v", i, err)
		}
		// Attach a child document to confirm FindByIDSummary does NOT preload Products.
		if i == 1 {
			_ = db.Create(&models.ProductDocument{ProductID: p.ID, Stage: 1, FileName: "Contract.pdf", FilePath: "/tmp/c.pdf"}).Error
		}
	}

	// Add 1 soft-deleted deal that must be ignored in counts and search.
	deletedDeal := models.LeadProduct{
		LeadID:        lead1.ID,
		DealNumber:    99,
		ProductName:   "Deleted Basmati Lot",
		PipelineStage: 2,
		EstimatedQty:  500,
		TargetPrice:   999,
	}
	if err := db.Create(&deletedDeal).Error; err != nil {
		t.Fatalf("create deleted deal: %v", err)
	}
	if err := db.Delete(&deletedDeal).Error; err != nil {
		t.Fatalf("soft-delete deal: %v", err)
	}

	// 1. Summary endpoint omits Products preload while preserving PlatformHistory.
	summary, err := svc.GetLeadSummaryByID(1, lead1.ID)
	if err != nil {
		t.Fatalf("GetLeadSummaryByID failed: %v", err)
	}
	if len(summary.Products) != 0 {
		t.Fatalf("expected 0 preloaded products on summary view, got %d", len(summary.Products))
	}
	if len(summary.PlatformHistory) != 1 {
		t.Fatalf("expected 1 platform history record, got %d", len(summary.PlatformHistory))
	}

	// 2. Minimal list is scoped to Firm 1.
	minimal, err := svc.GetAllLeadsMinimal(1)
	if err != nil {
		t.Fatalf("GetAllLeadsMinimal failed: %v", err)
	}
	if len(minimal) != 1 || minimal[0].ID != lead1.ID || minimal[0].OrganizationName != lead1.OrganizationName {
		t.Fatalf("unexpected minimal list: %+v", minimal)
	}

	// 3. Page 1 of 25 deals (limit 8) in descending ID order.
	page1, err := svc.ListLeadDealsPage(1, lead1.ID, "all", "", 1, 8)
	if err != nil {
		t.Fatalf("ListLeadDealsPage page 1 failed: %v", err)
	}
	if page1.AllCount != 25 || page1.RunningCount != 20 || page1.ClosedCount != 5 {
		t.Fatalf("unexpected counts: all=%d running=%d closed=%d", page1.AllCount, page1.RunningCount, page1.ClosedCount)
	}
	if page1.FilteredTotal != 25 || page1.TotalPages != 4 || len(page1.Items) != 8 {
		t.Fatalf("unexpected pagination meta: filtered=%d pages=%d items=%d", page1.FilteredTotal, page1.TotalPages, len(page1.Items))
	}
	if page1.TotalPipelineValue != expectedPipeline {
		t.Fatalf("expected pipeline value %.2f, got %.2f", expectedPipeline, page1.TotalPipelineValue)
	}
	if page1.Items[0].DealNumber != 25 || page1.Items[7].DealNumber != 18 {
		t.Fatalf("expected descending order #25..#18, got #%d..#%d", page1.Items[0].DealNumber, page1.Items[7].DealNumber)
	}

	// 4. Page clamping when requesting beyond total pages.
	pageClamp, err := svc.ListLeadDealsPage(1, lead1.ID, "all", "", 99, 8)
	if err != nil {
		t.Fatalf("ListLeadDealsPage clamp failed: %v", err)
	}
	if pageClamp.Page != 4 || len(pageClamp.Items) != 1 || pageClamp.Items[0].DealNumber != 1 {
		t.Fatalf("expected clamped page 4 with deal #1, got page=%d len=%d", pageClamp.Page, len(pageClamp.Items))
	}

	// 5. Status filters.
	runningPage, err := svc.ListLeadDealsPage(1, lead1.ID, "running", "", 1, 8)
	if err != nil {
		t.Fatalf("ListLeadDealsPage running failed: %v", err)
	}
	if runningPage.FilteredTotal != 20 || runningPage.TotalPages != 3 {
		t.Fatalf("expected 20 running (3 pages), got %d (%d pages)", runningPage.FilteredTotal, runningPage.TotalPages)
	}
	closedPage, err := svc.ListLeadDealsPage(1, lead1.ID, "closed", "", 1, 8)
	if err != nil {
		t.Fatalf("ListLeadDealsPage closed failed: %v", err)
	}
	if closedPage.FilteredTotal != 5 || closedPage.TotalPages != 1 || len(closedPage.Items) != 5 {
		t.Fatalf("expected 5 closed (1 page), got %d (%d pages)", closedPage.FilteredTotal, closedPage.TotalPages)
	}

	// 6. Search by product name, port, "#dealNumber", "DEAL-012", and PO ref (ignoring soft-deleted deal).
	for _, query := range []string{"basmati", "JEBEL ALI", "#12", "DEAL-012", "deal-12", "PO-2026-12"} {
		res, err := svc.ListLeadDealsPage(1, lead1.ID, "all", query, 1, 8)
		if err != nil {
			t.Fatalf("search %q failed: %v", query, err)
		}
		if res.FilteredTotal != 1 || len(res.Items) != 1 || res.Items[0].DealNumber != 12 {
			t.Fatalf("search %q expected deal #12 only, got %+v", query, res.Items)
		}
	}

	// 7. Cross-tenant isolation check & archived count check.
	if page1.ArchivedCount != 1 {
		t.Fatalf("expected archived_count=1, got %d", page1.ArchivedCount)
	}
	if _, err := svc.ListLeadDealsPage(1, lead2.ID, "all", "", 1, 8); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected cross-tenant error for lead2, got %v", err)
	}
}

func TestEnterpriseDealNumberingAndResolvers(t *testing.T) {
	db := setupPaginationTestDB(t)
	repo := repository.NewLeadRepository(db)
	svc := NewLeadService(repo, nil, nil, nil, nil, nil, nil, nil, nil)

	// 1. Bulk create lead with 3 initial products -> sequential #1, #2, #3 (never duplicate #1).
	lead := models.Lead{
		FirmID:           10,
		OrganizationName: "Alpha Grain Exporters",
		ContactName:      "Robert Chen",
		Email:            "robert@alphagrain.com",
		CurrentPlatform:  "Direct",
		Products: []models.LeadProduct{
			{ProductName: "White Rice"},
			{ProductName: "Sunflower Oil"},
			{ProductName: "Arabian Horses"},
		},
	}
	if err := svc.CreateLead(&lead); err != nil {
		t.Fatalf("CreateLead failed: %v", err)
	}
	if len(lead.Products) != 3 {
		t.Fatalf("expected 3 created products, got %d", len(lead.Products))
	}
	for idx, p := range lead.Products {
		if p.DealNumber != idx+1 {
			t.Fatalf("expected sequential deal_number %d, got %d", idx+1, p.DealNumber)
		}
		if !strings.HasPrefix(p.PublicID, "deal_") {
			t.Fatalf("expected deal_ public_id, got %q", p.PublicID)
		}
	}

	// 2. Soft-delete #2, add #4, then permanently delete #4 (highest!) -> next deal MUST be #5 (never reuse #4).
	p4 := &models.LeadProduct{LeadID: lead.ID, ProductName: "Live Goats Draft"}
	if err := repo.CreateProduct(p4); err != nil {
		t.Fatalf("CreateProduct p4 failed: %v", err)
	}
	if p4.DealNumber != 4 {
		t.Fatalf("expected p4 deal_number=4, got %d", p4.DealNumber)
	}
	if err := db.Delete(&lead.Products[1]).Error; err != nil {
		t.Fatalf("soft-delete #2 failed: %v", err)
	}
	if err := db.Unscoped().Delete(p4).Error; err != nil {
		t.Fatalf("permanent delete #4 failed: %v", err)
	}

	p5 := &models.LeadProduct{LeadID: lead.ID, ProductName: "Live Jamnapari Goats"}
	if err := repo.CreateProduct(p5); err != nil {
		t.Fatalf("CreateProduct p5 failed: %v", err)
	}
	if p5.DealNumber != 5 {
		t.Fatalf("expected append-only high-water mark deal_number=5 after permanent purge of #4, got %d", p5.DealNumber)
	}

	// 2b. Creating a deal under a SECOND buyer in the SAME firm MUST continue the firm-wide sequence (#6), never reset to #1!
	otherLead := models.Lead{
		FirmID:           10,
		OrganizationName: "Beta Spices Ltd",
		ContactName:      "Priya Nair",
		Email:            "priya@betaspices.com",
		CurrentPlatform:  "Direct",
	}
	if err := svc.CreateLead(&otherLead); err != nil {
		t.Fatalf("CreateLead otherLead failed: %v", err)
	}
	p6 := &models.LeadProduct{LeadID: otherLead.ID, FirmID: 999, ProductName: "Turmeric Fingers"}
	if err := repo.CreateProduct(p6); err != nil {
		t.Fatalf("CreateProduct p6 failed: %v", err)
	}
	if p6.DealNumber != 6 || p6.FirmID != 10 {
		t.Fatalf("expected p6 firm-wide deal_number=6 and firm_id=10 (spoof ignored), got deal_number=%d firm_id=%d", p6.DealNumber, p6.FirmID)
	}

	// 2c. Separate firm MUST stay strictly isolated and start at #1.
	firm2Lead := models.Lead{
		FirmID:           20,
		OrganizationName: "Gamma Coffee",
		ContactName:      "Luis Vega",
		Email:            "luis@gammacoffee.com",
		CurrentPlatform:  "Direct",
	}
	if err := svc.CreateLead(&firm2Lead); err != nil {
		t.Fatalf("CreateLead firm2Lead failed: %v", err)
	}
	firm2Deal := &models.LeadProduct{LeadID: firm2Lead.ID, ProductName: "Arabica Beans"}
	if err := repo.CreateProduct(firm2Deal); err != nil {
		t.Fatalf("CreateProduct firm2Deal failed: %v", err)
	}
	if firm2Deal.DealNumber != 1 || firm2Deal.FirmID != 20 {
		t.Fatalf("expected firm 2 first deal deal_number=1 firm_id=20, got deal_number=%d firm_id=%d", firm2Deal.DealNumber, firm2Deal.FirmID)
	}

	// 2d. High-water mark in firm_deal_counters reflects #6 for firm 10 and #1 for firm 20.
	var counter10, counter20 models.FirmDealCounter
	if err := db.First(&counter10, 10).Error; err != nil || counter10.LastDealNumber != 6 {
		t.Fatalf("expected firm 10 counter=6, got %d err=%v", counter10.LastDealNumber, err)
	}
	if err := db.First(&counter20, 20).Error; err != nil || counter20.LastDealNumber != 1 {
		t.Fatalf("expected firm 20 counter=1, got %d err=%v", counter20.LastDealNumber, err)
	}

	// 3. Unique index blocks manual duplicate (firm_id, deal_number) even across DIFFERENT buyers in the same firm.
	if err := db.Create(&models.LeadProduct{
		LeadID:      otherLead.ID,
		FirmID:      10,
		DealNumber:  5,
		ProductName: "Cross-Buyer Duplicate Collision",
	}).Error; err == nil {
		t.Fatalf("expected unique constraint error for duplicate (firm_id, deal_number)")
	}

	// 4. Dual-ref resolution supports BOTH public_id ("lead_..."/"deal_...") and legacy numeric IDs, scoped by firm.
	resolvedLeadID, err := svc.ResolveLeadID(10, lead.PublicID)
	if err != nil || resolvedLeadID != lead.ID {
		t.Fatalf("ResolveLeadID by public_id failed: id=%d err=%v", resolvedLeadID, err)
	}
	resolvedByNum, err := svc.ResolveLeadID(10, fmt.Sprintf("%d", lead.ID))
	if err != nil || resolvedByNum != lead.ID {
		t.Fatalf("ResolveLeadID by numeric id failed: id=%d err=%v", resolvedByNum, err)
	}

	refByPub, err := svc.ResolveDealRef(10, p5.PublicID)
	if err != nil || refByPub.DealID != p5.ID || refByPub.LeadPublicID != lead.PublicID || refByPub.DealNumber != 5 {
		t.Fatalf("ResolveDealRef by public_id failed: %+v err=%v", refByPub, err)
	}
	refByNum, err := svc.ResolveDealRef(10, fmt.Sprintf("%d", p5.ID))
	if err != nil || refByNum.DealPublicID != p5.PublicID {
		t.Fatalf("ResolveDealRef by numeric id failed: %+v err=%v", refByNum, err)
	}

	// Cross-tenant firm 99 must be rejected.
	if _, err := svc.ResolveLeadID(99, lead.PublicID); err == nil {
		t.Fatalf("expected cross-tenant lead resolution failure")
	}
	if _, err := svc.ResolveDealRef(99, p5.PublicID); err == nil {
		t.Fatalf("expected cross-tenant deal resolution failure")
	}
}
