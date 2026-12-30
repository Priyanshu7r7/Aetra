package service

import (
	"testing"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"

	"gorm.io/datatypes"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupScannerTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.Lead{}, &models.LeadProduct{}, &models.Notification{}, &models.ComplianceUpdate{}, &models.DealActivity{}, &models.ProductStageHistory{}, &models.ProductDocument{}, &models.DealCommitment{}, &models.OFACDelistingEvent{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

func TestScannerAndOFAC_ClosedDealsSoftDeletedLeadsAndNoFakeJapanAlert(t *testing.T) {
	db := setupScannerTestDB(t)
	leadRepo := repository.NewLeadRepository(db)
	leadSvc := NewLeadService(leadRepo, nil, nil, nil, nil, nil, nil, nil, nil)
	notifRepo := repository.NewNotificationRepository(db)
	notifSvc := NewNotificationService(notifRepo)
	scanner := NewScannerService(leadSvc, notifSvc)

	oldTime := time.Now().Add(-10 * 24 * time.Hour)
	paidAt := time.Now().Add(-2 * 24 * time.Hour)

	activeLead := models.Lead{FirmID: 1, UserID: 10, OrganizationName: "Active Buyer"}
	if err := db.Create(&activeLead).Error; err != nil {
		t.Fatalf("create activeLead: %v", err)
	}
	deletedLead := models.Lead{FirmID: 1, UserID: 11, OrganizationName: "Deleted Buyer"}
	if err := db.Create(&deletedLead).Error; err != nil {
		t.Fatalf("create deletedLead: %v", err)
	}
	if err := db.Delete(&deletedLead).Error; err != nil {
		t.Fatalf("soft-delete deletedLead: %v", err)
	}

	// 1. Active IN -> JP deal MUST NOT fire the old fake hardcoded MAFF zero-day alert
	activeJP := models.LeadProduct{
		LeadID: activeLead.ID, DealNumber: 1, ProductName: "Indian Rice JP",
		OriginCountry: "IN", DestinationCountry: "JP", PipelineStage: 2, CreatedAt: oldTime,
	}
	// 2. Stage 7 deal that is BOTH paid and export-filed = CLOSED -> must be skipped by scanner & OFAC
	closedStage7 := models.LeadProduct{
		LeadID: activeLead.ID, DealNumber: 2, ProductName: "Closed Stage 7",
		OriginCountry: "IN", DestinationCountry: "Syria", PipelineStage: 7,
		PaymentReceivedAt: &paidAt, ExportDeclarationFiled: true, CreatedAt: oldTime,
	}
	// 3. Stage 8 deal = CLOSED -> must be skipped by OFAC country alert too
	closedStage8 := models.LeadProduct{
		LeadID: activeLead.ID, DealNumber: 3, ProductName: "Closed Stage 8",
		OriginCountry: "IN", DestinationCountry: "Syria", PipelineStage: 8, CreatedAt: oldTime,
	}
	// 4. Active deal belonging to soft-deleted lead -> must be skipped by scanner (unique firm-wide DealNumber=4)
	orphanDeal := models.LeadProduct{
		LeadID: deletedLead.ID, DealNumber: 4, ProductName: "Orphan Deal",
		OriginCountry: "IN", DestinationCountry: "AE", PipelineStage: 2, CreatedAt: oldTime,
	}
	for _, p := range []*models.LeadProduct{&activeJP, &closedStage7, &closedStage8, &orphanDeal} {
		if err := db.Create(p).Error; err != nil {
			t.Fatalf("create deal %s: %v", p.ProductName, err)
		}
	}

	// Expiring doc on activeJP within 5 days -> should create doc_expiry alert
	expAt := time.Now().Add(5 * 24 * time.Hour)
	if err := db.Create(&models.ProductDocument{ProductID: activeJP.ID, DocSlot: "phyto_cert", FileName: "phyto.pdf", ExpiresAt: &expAt}).Error; err != nil {
		t.Fatalf("create expiring doc: %v", err)
	}

	// Overdue commitment on closedStage7 -> must be skipped by RunCommitmentReminderSweep
	if err := db.Create(&models.DealCommitment{
		ProductID: closedStage7.ID, FirmID: 1, Title: "Old follow-up",
		Status: models.CommitmentOpen, DueAt: time.Now().Add(-2 * time.Hour),
	}).Error; err != nil {
		t.Fatalf("create commitment: %v", err)
	}

	scanner.RunScanWithOptions(false)
	scanner.RunCommitmentReminderSweep()

	CheckActiveDealsAgainstSanction(db, models.OFACDelistingEvent{
		Source:           "FEDERAL_REGISTER",
		SourceDocumentID: "fr-2026-test",
		EntityName:       "Syria Trading Corp",
		ActionType:       "DESIGNATED",
		ReasonText:       "Blocked entity in Syria.",
	})

	var allNotifs []models.Notification
	db.Find(&allNotifs)
	for _, n := range allNotifs {
		if n.Type == "wto_zero_day" {
			t.Fatalf("unexpected fake hardcoded wto_zero_day alert: %+v", n)
		}
		if n.DealProductID != nil && *n.DealProductID == orphanDeal.ID {
			t.Fatalf("soft-deleted lead generated alert: %+v", n)
		}
		if n.DealProductID != nil && (*n.DealProductID == closedStage7.ID || *n.DealProductID == closedStage8.ID) {
			t.Fatalf("closed deal generated alert: %+v", n)
		}
	}
	// Confirm activeJP actually ran and generated deal_idle, phase_stuck, and doc_expiry
	typesSeen := map[string]bool{}
	for _, n := range allNotifs {
		if n.DealProductID != nil && *n.DealProductID == activeJP.ID {
			typesSeen[n.Type] = true
		}
	}
	if !typesSeen["deal_idle"] || !typesSeen["phase_stuck"] || !typesSeen["doc_expiry"] {
		t.Fatalf("expected activeJP alerts (deal_idle, phase_stuck, doc_expiry), got %+v", typesSeen)
	}

	// Recent DealActivity + ProductStageHistory rows MUST suppress deal_idle & phase_stuck
	// (tests MAX(created_at) parsing across SQLite TEXT timestamps as well as Postgres).
	freshDeal := models.LeadProduct{
		LeadID: activeLead.ID, DealNumber: 5, ProductName: "Fresh Active Deal",
		OriginCountry: "IN", DestinationCountry: "AE", PipelineStage: 2, CreatedAt: oldTime,
	}
	if err := db.Create(&freshDeal).Error; err != nil {
		t.Fatalf("create freshDeal: %v", err)
	}
	_ = db.Create(&models.DealActivity{ProductID: freshDeal.ID, ActivityType: "NOTE", Summary: "Called buyer", CreatedAt: time.Now().Add(-2 * time.Hour)}).Error
	_ = db.Create(&models.ProductStageHistory{ProductID: freshDeal.ID, StageID: 2, CreatedAt: time.Now().Add(-24 * time.Hour)}).Error
	scanner.RunScanWithOptions(false)
	var freshNotifs []models.Notification
	db.Where("deal_product_id = ?", freshDeal.ID).Find(&freshNotifs)
	if len(freshNotifs) != 0 {
		t.Fatalf("expected recent activity/stage to suppress deal_idle & phase_stuck, got %+v", freshNotifs)
	}

	// CreateNotificationWithStatus returns true on first insert and false on duplicate within window
	dupID := freshDeal.ID
	n := &models.Notification{UserID: 10, FirmID: 1, Type: "phase_stuck", Title: "Stuck", DealProductID: &dupID}
	created1, err1 := notifSvc.CreateNotificationWithStatus(n, 7*24*time.Hour)
	created2, err2 := notifSvc.CreateNotificationWithStatus(n, 7*24*time.Hour)
	if err1 != nil || err2 != nil || !created1 || created2 {
		t.Fatalf("expected created1=true created2=false (no email spam), got (%v,%v) (%v,%v)", created1, err1, created2, err2)
	}

	// SearchDelistingEvent must work portably on SQLite & Postgres (no ILIKE syntax error)
	_ = db.Create(&models.OFACDelistingEvent{
		Source: "FEDERAL_REGISTER", SourceDocumentID: "fr-delist-1",
		EntityName: "ACME Maritime Ltd", ActionType: "DELISTED",
		ReasonText: "Removed from SDN list.", PublishedAt: time.Now(),
	}).Error
	if got := SearchDelistingEvent(db, "acme maritime"); got == nil {
		t.Fatal("expected SearchDelistingEvent to match case-insensitively without ILIKE error")
	}

	// Two DIFFERENT expiring documents on the same deal must NOT suppress each other
	d1, e1 := notifSvc.CreateNotificationWithStatus(&models.Notification{
		UserID: 10, FirmID: 1, Type: "doc_expiry", Title: "Document expiring soon: phyto_cert", DealProductID: &dupID,
	}, 3*24*time.Hour)
	d2, e2 := notifSvc.CreateNotificationWithStatus(&models.Notification{
		UserID: 10, FirmID: 1, Type: "doc_expiry", Title: "Document expiring soon: health_cert", DealProductID: &dupID,
	}, 3*24*time.Hour)
	if e1 != nil || e2 != nil || !d1 || !d2 {
		t.Fatalf("expected both expiring docs to create alerts, got (%v,%v) (%v,%v)", d1, e1, d2, e2)
	}

	// Two DIFFERENT teammates on the same deal must both receive overdue reminders
	u1, eu1 := notifSvc.CreateNotificationWithStatus(&models.Notification{
		UserID: 21, FirmID: 1, Type: "overdue_commitment", Title: "OVERDUE A", DealProductID: &dupID,
	}, 4*time.Hour)
	u2, eu2 := notifSvc.CreateNotificationWithStatus(&models.Notification{
		UserID: 22, FirmID: 1, Type: "overdue_commitment", Title: "OVERDUE B", DealProductID: &dupID,
	}, 4*time.Hour)
	if eu1 != nil || eu2 != nil || !u1 || !u2 {
		t.Fatalf("expected both teammates to receive overdue reminders, got (%v,%v) (%v,%v)", u1, eu1, u2, eu2)
	}

	// Email header sanitization prevents CRLF injection
	if got := sanitizeEmailHeader("Rice\r\nBcc: evil@x.com"); got != "Rice  Bcc: evil@x.com" {
		t.Fatalf("expected CRLF stripped from email header, got %q", got)
	}
}

func TestScannerService_PopulatesLeadIDAndFiltersWTOByHSCode(t *testing.T) {
	db := setupScannerTestDB(t)
	leadRepo := repository.NewLeadRepository(db)
	leadSvc := NewLeadService(leadRepo, nil, nil, nil, nil, nil, nil, nil, nil)
	notifRepo := repository.NewNotificationRepository(db)
	notifSvc := NewNotificationService(notifRepo)
	scanner := NewScannerService(leadSvc, notifSvc)

	lead := models.Lead{FirmID: 1, UserID: 7, OrganizationName: "Sydney Grain Co", BuyerCountry: "AU"}
	if err := db.Create(&lead).Error; err != nil {
		t.Fatalf("create lead: %v", err)
	}

	deal := models.LeadProduct{
		LeadID:             lead.ID,
		ProductName:        "Refined Sunflower Oil",
		HsCode:             "151219",
		OriginCountry:      "IN",
		DestinationCountry: "AU",
		PipelineStage:      1,
		CreatedAt:          time.Now().Add(-9 * 24 * time.Hour),
	}
	if err := db.Create(&deal).Error; err != nil {
		t.Fatalf("create deal: %v", err)
	}

	// Store an unrelated AU WTO notice (HS 6303 Window Coverings) — must NOT match Sunflower Oil (HS 151219)
	if err := db.Create(&models.ComplianceUpdate{
		DestinationCountry: "AU",
		Source:             "WTO_EPING",
		HSCodePrefix:       "6303",
		ProposedRuleJSON: datatypes.JSON([]byte(`{
			"document_symbol":"G/TBT/N/AUS/119",
			"title":"Review of the safety standard for corded internal window coverings",
			"area":"TBT",
			"hs_code":"6303"
		}`)),
	}).Error; err != nil {
		t.Fatalf("create unrelated wto update: %v", err)
	}

	scanner.checkPhaseStuck(&deal, &lead)
	scanner.checkWTOAlerts(&deal, &lead)

	list, err := notifRepo.ListForUser(lead.UserID, 20)
	if err != nil {
		t.Fatalf("list notifications: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected strictly 1 notification (phase_stuck) and 0 mismatched WTO alerts, got %d: %+v", len(list), list)
	}
	if list[0].Type != "phase_stuck" {
		t.Fatalf("expected phase_stuck notification, got %q", list[0].Type)
	}
	if list[0].LeadID == nil || *list[0].LeadID != lead.ID {
		t.Fatalf("expected LeadID=%d populated on scanner notification, got %v", lead.ID, list[0].LeadID)
	}
}

func TestNotificationRepo_HydratesMissingLeadIDOnExistingRows(t *testing.T) {
	db := setupScannerTestDB(t)
	notifRepo := repository.NewNotificationRepository(db)

	lead := models.Lead{FirmID: 1, UserID: 9, OrganizationName: "Buyer Org"}
	db.Create(&lead)
	deal := models.LeadProduct{LeadID: lead.ID, ProductName: "Valves"}
	db.Create(&deal)

	// Legacy notification created before LeadID was set
	db.Create(&models.Notification{
		UserID:        lead.UserID,
		FirmID:        lead.FirmID,
		Type:          "phase_stuck",
		Title:         "Deal not advancing: Valves",
		Message:       "Legacy alert",
		DealProductID: &deal.ID,
		Severity:      "warning",
	})

	items, err := notifRepo.ListForUser(lead.UserID, 10)
	if err != nil {
		t.Fatalf("ListForUser error: %v", err)
	}
	if len(items) != 1 || items[0].LeadID == nil || *items[0].LeadID != lead.ID {
		t.Fatalf("expected ListForUser to batch-hydrate LeadID=%d, got %+v", lead.ID, items)
	}
}

func TestNotificationRepo_FirmIsolationAndDeletedDealFiltering(t *testing.T) {
	db := setupScannerTestDB(t)
	notifRepo := repository.NewNotificationRepository(db)

	leadFirm5 := models.Lead{FirmID: 5, UserID: 5, OrganizationName: "Real Firm Buyer"}
	leadFirm1 := models.Lead{FirmID: 1, UserID: 5, OrganizationName: "Other Firm Seed Buyer"}
	db.Create(&leadFirm5)
	db.Create(&leadFirm1)

	activeDealFirm5 := models.LeadProduct{LeadID: leadFirm5.ID, ProductName: "Jamnapari Goats"}
	deletedDealFirm5 := models.LeadProduct{LeadID: leadFirm5.ID, ProductName: "Deleted Rice"}
	otherFirmDeal := models.LeadProduct{LeadID: leadFirm1.ID, ProductName: "Precision Steel Valves V2"}
	db.Create(&activeDealFirm5)
	db.Create(&deletedDealFirm5)
	db.Create(&otherFirmDeal)
	db.Delete(&deletedDealFirm5)

	db.Create(&models.Notification{
		UserID: 5, FirmID: 5, Type: "phase_stuck", Title: "Own Active Deal",
		DealProductID: &activeDealFirm5.ID, Severity: "warning",
	})
	db.Create(&models.Notification{
		UserID: 5, FirmID: 5, Type: "phase_stuck", Title: "Soft Deleted Deal",
		DealProductID: &deletedDealFirm5.ID, Severity: "warning",
	})
	db.Create(&models.Notification{
		UserID: 5, FirmID: 1, Type: "phase_stuck", Title: "Cross Firm Deal",
		DealProductID: &otherFirmDeal.ID, Severity: "warning",
	})

	items, err := notifRepo.ListForUserScoped(5, 5, 20)
	if err != nil {
		t.Fatalf("ListForUserScoped error: %v", err)
	}
	if len(items) != 1 || items[0].Title != "Own Active Deal" || items[0].LeadID == nil || *items[0].LeadID != leadFirm5.ID {
		t.Fatalf("expected strictly Own Active Deal with LeadID=%d, got %+v", leadFirm5.ID, items)
	}

	unread, err := notifRepo.UnreadCountScoped(5, 5)
	if err != nil {
		t.Fatalf("UnreadCountScoped error: %v", err)
	}
	if unread != 1 {
		t.Fatalf("expected UnreadCountScoped=1, got %d", unread)
	}
}
