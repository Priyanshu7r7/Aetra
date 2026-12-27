package service

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/service/ledger"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupLedgerTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open sqlite db: %v", err)
	}
	// Keep single pooled connection for SQLite :memory: concurrency determinism.
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)

	if err := db.AutoMigrate(
		&models.User{},
		&models.FirmProfile{},
		&models.Lead{},
		&models.LeadProduct{},
		&models.DealCosts{},
		&models.DealActivity{},
		&models.DealNoteEntry{},
		&models.DealCommitment{},
		&models.DealAuditPack{},
		&models.ProductDocument{},
		&models.GeneratedDocument{},
		&models.Shipment{},
		&models.ShipmentContainer{},
		&models.ShipmentLineItem{},
		&models.ProductStageHistory{},
		&models.LcComplianceRecord{},
		&models.SanctionsScreeningLog{},
		&models.SanctionsOverride{},
	); err != nil {
		t.Fatalf("automigrate failed: %v", err)
	}
	return db
}

func seedLedgerFixture(t *testing.T, db *gorm.DB) (user models.User, lead models.Lead, product models.LeadProduct, otherFirmLead models.Lead, otherProduct models.LeadProduct) {
	t.Helper()
	firm := models.FirmProfile{UserID: 1, CompanyName: "Munnu Exports", FirmCountry: "IN"}
	db.Create(&firm)

	user = models.User{Name: "Aarav Mehta", Email: "aarav@munnu.test", Role: "firm_owner", PasswordHash: "x", FirmID: &firm.ID}
	db.Create(&user)

	lead = models.Lead{FirmID: firm.ID, UserID: user.ID, OrganizationName: "Alpha Grain LLC", ContactName: "Robert Chen"}
	db.Create(&lead)

	product = models.LeadProduct{
		LeadID:             lead.ID,
		DealNumber:         1,
		ProductName:        "White Rice",
		HsCode:             "100630",
		OriginCountry:      "IN",
		DestinationCountry: "AE",
		PipelineStage:      2,
		Incoterm:           "CIF",
		PaymentMethod:      "Letter of Credit",
	}
	db.Create(&product)

	firm2 := models.FirmProfile{UserID: 99, CompanyName: "Competitor Exports", FirmCountry: "US"}
	db.Create(&firm2)
	otherFirmLead = models.Lead{FirmID: firm2.ID, UserID: 99, OrganizationName: "Other Buyer", ContactName: "John Doe"}
	db.Create(&otherFirmLead)
	otherProduct = models.LeadProduct{LeadID: otherFirmLead.ID, DealNumber: 1, ProductName: "Wheat"}
	db.Create(&otherProduct)

	return user, lead, product, otherFirmLead, otherProduct
}

func TestDealLedger_ChainIntegrityCursorRetractionAndBackdating(t *testing.T) {
	db := setupLedgerTestDB(t)
	user, lead, product, _, _ := seedLedgerFixture(t, db)
	svc := NewDealLedgerService(db)
	actor := ledger.ResolveActorFromDB(db, user.ID, lead.FirmID, user.Role, ledger.SourceUserUI, "127.0.0.1")

	// 1. Deterministic diff append (SYSTEM_DIFF)
	before := product
	after := product
	after.HsCode = "100640"
	after.Incoterm = "FOB"
	diffs, diffJSON := ledger.ComputeProductDiffs(&before, &after)
	if len(diffs) != 2 || diffs[0].Field != "hs_code" || diffs[1].Field != "incoterm" {
		t.Fatalf("unexpected deterministic diffs: %+v", diffs)
	}

	ev1, err := svc.AppendEvent(AppendLedgerEventInput{
		ProductID:  product.ID,
		StageID:    2,
		EventClass: models.EventClassSystemDiff,
		Platform:   "System Audit",
		Summary:    ledger.FormatDiffSummary(actor.Name, diffs),
		DiffJSON:   diffJSON,
		Actor:      actor,
	})
	if err != nil {
		t.Fatalf("append diff failed: %v", err)
	}
	if ev1.SeqNo != 1 || ev1.PrevHash != ledger.GenesisHash || ev1.ActorName != "Aarav Mehta" {
		t.Fatalf("unexpected genesis event: %+v", ev1)
	}

	// 2. Comms append with backdated occurred_at (>48h ago) + follow-up commitment creation
	oldTime := time.Now().UTC().Add(-48 * time.Hour)
	dueDate := time.Now().UTC().Add(48 * time.Hour)
	ev2, err := svc.AppendOwnedComms(lead.FirmID, user.ID, user.Role, AppendLedgerEventInput{
		ProductID:    product.ID,
		Platform:     "WhatsApp",
		Direction:    "INBOUND",
		Outcome:      "CONFIRMED",
		Summary:      "Buyer confirmed LC draft wording",
		NextAction:   "Collect final MT700 copy from advising bank",
		FollowUpDate: &dueDate,
		OccurredAt:   &oldTime,
		Actor:        actor,
	})
	if err != nil {
		t.Fatalf("append comms failed: %v", err)
	}
	if !ev2.IsBackdated {
		t.Errorf("expected IsBackdated=true when occurred_at lags recorded_at by >24h")
	}

	// 3. Immutable system event cannot be amended or retracted
	if _, err := svc.RetractCommsEntry(ev1.ID, lead.FirmID, user.Role, "try delete", actor); err != ledger.ErrImmutableEntry {
		t.Errorf("expected ErrImmutableEntry on SYSTEM_DIFF retract, got %v", err)
	}
	if _, err := svc.AmendCommsEntry(ev1.ID, lead.FirmID, user.Role, "tamper", "", "", actor); err != ledger.ErrImmutableEntry {
		t.Errorf("expected ErrImmutableEntry on SYSTEM_DIFF amend, got %v", err)
	}

	// 4. Retracting TRADE_COMMS preserves seq #2 and appends immutable RETRACTION #3 keeping chain 100% valid
	retraction, err := svc.RetractCommsEntry(ev2.ID, lead.FirmID, user.Role, "Duplicate WhatsApp log", actor)
	if err != nil {
		t.Fatalf("retract comms failed: %v", err)
	}
	if retraction.SeqNo != 3 || retraction.EventClass != models.EventClassRetraction {
		t.Fatalf("expected seq #3 RETRACTION, got %+v", retraction)
	}

	report, err := svc.VerifyDealChain(product.ID, lead.FirmID, user.Role)
	if err != nil {
		t.Fatalf("verify chain error: %v", err)
	}
	if !report.Valid || report.TotalEvents != 3 || report.HeadSeq != 3 {
		t.Fatalf("expected unbroken 3-event chain, got %+v", report)
	}

	// 5. Keyset pagination reads newest-first in O(log N + K)
	page1, err := svc.ListLedgerCursor(product.ID, lead.FirmID, user.Role, 0, 2)
	if err != nil {
		t.Fatalf("cursor page 1 failed: %v", err)
	}
	if len(page1.Events) != 2 || !page1.HasMore || page1.NextCursor != 2 || len(page1.Commitments) != 1 {
		t.Fatalf("unexpected cursor page 1: events=%d hasMore=%v next=%d commitments=%d",
			len(page1.Events), page1.HasMore, page1.NextCursor, len(page1.Commitments))
	}
	page2, err := svc.ListLedgerCursor(product.ID, lead.FirmID, user.Role, page1.NextCursor, 2)
	if err != nil || len(page2.Events) != 1 || page2.Events[0].SeqNo != 1 || page2.HasMore {
		t.Fatalf("unexpected cursor page 2: %+v err=%v", page2, err)
	}
}

func TestDealLedger_SecurityIsolationOptimisticNotesAndExternalRedaction(t *testing.T) {
	db := setupLedgerTestDB(t)
	user, lead, product, otherLead, otherProduct := seedLedgerFixture(t, db)
	ledgerSvc := NewDealLedgerService(db)
	notesSvc := NewDealNotesService(db)
	actor := ledger.ResolveActorFromDB(db, user.ID, lead.FirmID, user.Role, ledger.SourceUserUI, "10.0.0.1")

	// Cross-firm and buyer-role isolation
	if _, err := notesSvc.ListNotes(product.ID, otherLead.FirmID, "firm_owner"); err != ledger.ErrDealNotOwned {
		t.Errorf("expected ErrDealNotOwned for cross-firm notes read, got %v", err)
	}
	if _, err := notesSvc.ListNotes(product.ID, lead.FirmID, "buyer"); err != ledger.ErrForbiddenBuyer {
		t.Errorf("expected ErrForbiddenBuyer for buyer notes read, got %v", err)
	}
	if _, err := ledgerSvc.VerifyDealChain(otherProduct.ID, lead.FirmID, "firm_owner"); err != ledger.ErrDealNotOwned {
		t.Errorf("expected ErrDealNotOwned on cross-firm chain check, got %v", err)
	}

	// Optimistic lock on multi-author notes
	secretNote := "SECRET_MARGIN_INFO: Supplier offered extra 12% kickback discount"
	note, err := notesSvc.CreateNote(product.ID, lead.FirmID, models.NoteCategoryCommercial, secretNote, models.VisibilityTeamInternal, true, actor)
	if err != nil {
		t.Fatalf("create note failed: %v", err)
	}
	updated, err := notesSvc.UpdateNote(note.ID, lead.FirmID, user.Role, models.NoteCategoryCommercial, secretNote+" v2", models.VisibilityTeamInternal, nil, 1)
	if err != nil || updated.Version != 2 {
		t.Fatalf("update v1->v2 failed: %v %+v", err, updated)
	}
	// Stale version=1 must fail with ErrVersionConflict (409)
	if _, err := notesSvc.UpdateNote(note.ID, lead.FirmID, user.Role, models.NoteCategoryCommercial, "stale overwrite", models.VisibilityTeamInternal, nil, 1); err != ledger.ErrVersionConflict {
		t.Errorf("expected ErrVersionConflict on stale edit, got %v", err)
	}

	// External Audit Pack HTML MUST NEVER contain TEAM_INTERNAL secret note or COMPLIANCE_AUDIT log
	_, _ = ledgerSvc.AppendEvent(AppendLedgerEventInput{
		ProductID:  product.ID,
		EventClass: models.EventClassComplianceAudit,
		Visibility: models.VisibilityComplianceLocked,
		Platform:   "System Audit",
		Summary:    "INTERNAL_SANCTIONS_MATCH_FLAG",
		Actor:      actor,
	})
	_, _ = ledgerSvc.AppendOwnedComms(lead.FirmID, user.ID, user.Role, AppendLedgerEventInput{
		ProductID: product.ID,
		Platform:  "Email",
		Summary:   "Sent signed Proforma Invoice PI-001 to buyer",
		Actor:     actor,
	})

	extHTML, _, extMeta, err := BuildAuditPackHTML(db, product.ID, lead.FirmID, "external", actor)
	if err != nil {
		t.Fatalf("external audit pack HTML error: %v", err)
	}
	if strings.Contains(extHTML, "SECRET_MARGIN_INFO") || strings.Contains(extHTML, "INTERNAL_SANCTIONS_MATCH_FLAG") {
		t.Fatalf("SECURITY LEAK: external audit pack contained redacted internal notes or compliance flags")
	}
	if !strings.Contains(extHTML, "Sent signed Proforma Invoice PI-001") || extMeta.RedactedCount != 2 {
		t.Fatalf("expected comms included and RedactedCount=2, got redacted=%d", extMeta.RedactedCount)
	}

	intHTML, _, _, err := BuildAuditPackHTML(db, product.ID, lead.FirmID, "internal", actor)
	if err != nil {
		t.Fatalf("internal audit pack HTML error: %v", err)
	}
	if !strings.Contains(intHTML, "SECRET_MARGIN_INFO") || !strings.Contains(intHTML, "INTERNAL_SANCTIONS_MATCH_FLAG") {
		t.Fatalf("expected internal audit pack to contain team notes and compliance audit events")
	}
	_ = fmt.Sprintf("verified packs ext=%s", extMeta.PackUUID)
}
