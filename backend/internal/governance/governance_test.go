package governance

import (
	"errors"
	"strings"
	"testing"
	"time"

	"exim-backend/internal/models"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupGovTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	if err := db.AutoMigrate(
		&models.User{},
		&models.FirmProfile{},
		&models.GeneratedDocument{},
		&models.ProductDocument{},
		&models.Notification{},
		&models.ApprovalRequest{},
		&models.ApprovalEvent{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

func TestCapabilities_StaticSoDAndSuperAdminIsolation(t *testing.T) {
	if err := ValidateDeskAndOverrides(DeskAuditor, map[string]bool{CapDocsApprove: true}); !errors.Is(err, ErrSoDConflict) {
		t.Fatalf("expected SoD conflict granting docs:approve to auditor, got %v", err)
	}
	if err := ValidateDeskAndOverrides(DeskGeneral, map[string]bool{CapSanctionsOverride: true, CapBankApprove: true}); !errors.Is(err, ErrSoDConflict) {
		t.Fatalf("expected SoD conflict granting sanctions:override + bank:approve together, got %v", err)
	}
	if err := ValidateDeskAndOverrides("hr_payroll", nil); !errors.Is(err, ErrInvalidDesk) {
		t.Fatalf("expected ErrInvalidDesk for invalid preset, got %v", err)
	}
	saCaps := ResolveCapabilities("super_admin", DeskGeneral, nil)
	if len(saCaps) != 0 {
		t.Fatalf("super_admin must have zero customer-firm caps, got %+v", saCaps)
	}
	audCaps := ResolveCapabilities("employee", DeskAuditor, []byte(`{"docs:approve":true,"bank:edit":true}`))
	if HasCapability(audCaps, CapDocsApprove) || HasCapability(audCaps, CapBankEdit) {
		t.Fatalf("auditor overrides bypassed Static SoD: %+v", audCaps)
	}
}

func TestDelegation_CycleDetectionAndOOOResolution(t *testing.T) {
	db := setupGovTestDB(t)
	owner := models.User{Name: "Owner", Email: "o@g.com", PasswordHash: "x", Role: "firm_owner"}
	db.Create(&owner)
	fid := owner.ID
	mgrA := models.User{Name: "Mgr A", Email: "ma@g.com", PasswordHash: "x", Role: "manager", FirmID: &fid, Desk: DeskGeneral}
	mgrB := models.User{Name: "Mgr B", Email: "mb@g.com", PasswordHash: "x", Role: "manager", FirmID: &fid, Desk: DeskGeneral}
	emp := models.User{Name: "Emp", Email: "e@g.com", PasswordHash: "x", Role: "employee", FirmID: &fid, Desk: DeskSales}
	db.Create(&mgrA)
	db.Create(&mgrB)
	db.Create(&emp)

	// Self delegation -> rejected
	if err := SetOOODelegate(db, fid, mgrA.ID, &mgrA.ID, nil); !errors.Is(err, ErrDelegationCycle) {
		t.Fatalf("expected self-cycle error, got %v", err)
	}
	// Delegating to Sales employee without Checker cap -> rejected
	if err := SetOOODelegate(db, fid, mgrA.ID, &emp.ID, nil); !errors.Is(err, ErrDelegateCannotChk) {
		t.Fatalf("expected ErrDelegateCannotChk, got %v", err)
	}
	// Valid A -> B, then B -> A MUST fail as cycle
	until := time.Now().UTC().Add(48 * time.Hour)
	if err := SetOOODelegate(db, fid, mgrA.ID, &mgrB.ID, &until); err != nil {
		t.Fatalf("expected valid A->B delegation, got %v", err)
	}
	if err := SetOOODelegate(db, fid, mgrB.ID, &mgrA.ID, &until); !errors.Is(err, ErrDelegationCycle) {
		t.Fatalf("expected B->A cycle error, got %v", err)
	}

	// OOO resolution skips OOO mgrA and routes to mgrB
	checkerID, delegatedFrom := ResolveEffectiveChecker(db, fid, mgrA.ID, emp.ID, map[uint]struct{}{emp.ID: {}}, time.Now().UTC())
	if checkerID != mgrB.ID || delegatedFrom == nil || *delegatedFrom != mgrA.ID {
		t.Fatalf("expected checker=%d delegatedFrom=%d, got %d / %v", mgrB.ID, mgrA.ID, checkerID, delegatedFrom)
	}

	// If mgrB is in touched_by, resolver MUST skip mgrB and fall back to Firm Owner!
	checkerID2, _ := ResolveEffectiveChecker(db, fid, mgrA.ID, emp.ID, map[uint]struct{}{emp.ID: {}, mgrB.ID: {}}, time.Now().UTC())
	if checkerID2 != owner.ID {
		t.Fatalf("expected fallback to owner=%d when delegate is in touched_by, got %d", owner.ID, checkerID2)
	}
}

func TestEngine_FourEyes_TOCTOU_BreakGlass_Escalation(t *testing.T) {
	db := setupGovTestDB(t)
	owner := models.User{Name: "Owner", Email: "o@e.com", PasswordHash: "x", Role: "firm_owner"}
	db.Create(&owner)
	fid := owner.ID
	mgrA := models.User{Name: "Mgr A", Email: "ma@e.com", PasswordHash: "x", Role: "manager", FirmID: &fid}
	mgrB := models.User{Name: "Mgr B", Email: "mb@e.com", PasswordHash: "x", Role: "manager", FirmID: &fid}
	emp := models.User{Name: "Emp", Email: "e@e.com", PasswordHash: "x", Role: "employee", FirmID: &fid, Desk: DeskDocsLogistics}
	db.Create(&mgrA)
	db.Create(&mgrB)
	db.Create(&emp)

	engine := NewEngine(db)
	engine.SetApplyApprovedCallback(ApplyApprovedDomainEffect)

	doc := models.GeneratedDocument{ProductID: 1, DocType: "CommercialInvoice", Status: "draft", DocData: `{"total":10000}`}
	db.Create(&doc)
	hash1, _ := CanonicalJSONSHA256(doc.DocData)

	// 1. super_admin blocked from Submit
	_, err := engine.Submit(SubmitInput{FirmID: fid, EntityType: models.ApprovalEntityGeneratedDoc, EntityID: doc.ID, MakerUserID: emp.ID, MakerRole: "super_admin"})
	if !errors.Is(err, ErrSuperAdminIsolated) {
		t.Fatalf("expected super_admin blocked on Submit, got %v", err)
	}

	// 2. Submit with Idempotency-Key returns same request twice
	req1, err := engine.Submit(SubmitInput{
		FirmID:           fid,
		EntityType:       models.ApprovalEntityGeneratedDoc,
		EntityID:         doc.ID,
		Action:           "finalize",
		MakerUserID:      emp.ID,
		MakerRole:        "employee",
		TouchedByUserIDs: []uint{mgrA.ID}, // mgrA previously edited the draft!
		PayloadSHA256:    hash1,
		Summary:          "Finalize CI #1",
		IdempotencyKey:   "idem-ci-1",
	})
	if err != nil {
		t.Fatalf("submit failed: %v", err)
	}
	reqDup, err := engine.Submit(SubmitInput{
		FirmID:         fid,
		EntityType:     models.ApprovalEntityGeneratedDoc,
		EntityID:       doc.ID,
		Action:         "finalize",
		MakerUserID:    emp.ID,
		MakerRole:      "employee",
		IdempotencyKey: "idem-ci-1",
	})
	if err != nil || reqDup.ID != req1.ID {
		t.Fatalf("expected idempotent return of id=%d, got %v / %v", req1.ID, reqDup, err)
	}

	// 3. Self-approval blocked
	_, err = engine.Decide(DecideInput{
		RequestID: req1.ID,
		Decision:  DecisionApprove,
		Actor:     ActorMeta{UserID: emp.ID, Role: "employee", FirmID: fid, Caps: ResolveCapabilities("employee", DeskCompliance, nil)},
	})
	if !errors.Is(err, ErrSelfApproval) {
		t.Fatalf("expected ErrSelfApproval, got %v", err)
	}

	// 4. touched_by proxy conflict blocked (mgrA edited the draft earlier)
	_, err = engine.Decide(DecideInput{
		RequestID: req1.ID,
		Decision:  DecisionApprove,
		Actor:     ActorMeta{UserID: mgrA.ID, Role: "manager", FirmID: fid, Caps: ResolveCapabilities("manager", DeskGeneral, nil)},
	})
	if !errors.Is(err, ErrTouchedByConflict) {
		t.Fatalf("expected ErrTouchedByConflict for mgrA, got %v", err)
	}

	// 5. Return without reason blocked
	_, err = engine.Decide(DecideInput{
		RequestID: req1.ID,
		Decision:  DecisionReturn,
		Actor:     ActorMeta{UserID: mgrB.ID, Role: "manager", FirmID: fid, Caps: ResolveCapabilities("manager", DeskGeneral, nil)},
	})
	if !errors.Is(err, ErrReasonRequired) {
		t.Fatalf("expected ErrReasonRequired, got %v", err)
	}

	// 6. TOCTOU hash mismatch commits VOIDED_STALE and returns ErrStalePayload
	staleReq, err := engine.Decide(DecideInput{
		RequestID:       req1.ID,
		Decision:        DecisionApprove,
		LivePayloadHash: "deadbeef00000000000000000000000000000000000000000000000000000000",
		Actor:           ActorMeta{UserID: mgrB.ID, Role: "manager", FirmID: fid, Caps: ResolveCapabilities("manager", DeskGeneral, nil)},
	})
	if !errors.Is(err, ErrStalePayload) || staleReq == nil || staleReq.Status != models.ApprovalStatusVoidedStale {
		t.Fatalf("expected ErrStalePayload + VOIDED_STALE, got err=%v req=%+v", err, staleReq)
	}

	// 7. Re-submit and test BREAK_GLASS_OVERRIDE alerting all other active Checkers
	req2, err := engine.Submit(SubmitInput{
		FirmID:        fid,
		EntityType:    models.ApprovalEntityGeneratedDoc,
		EntityID:      doc.ID,
		Action:        "finalize",
		MakerUserID:   emp.ID,
		MakerRole:     "employee",
		PayloadSHA256: hash1,
		Summary:       "Re-submit CI #1",
	})
	if err != nil {
		t.Fatalf("resubmit failed: %v", err)
	}
	if _, err := engine.Decide(DecideInput{
		RequestID:     req2.ID,
		Decision:      DecisionBreakGlass,
		ConfirmPhrase: "wrong",
		Reason:        "vessel cut-off",
		Actor:         ActorMeta{UserID: owner.ID, Role: "firm_owner", FirmID: fid, Caps: ResolveCapabilities("firm_owner", DeskGeneral, nil)},
	}); !errors.Is(err, ErrBreakGlassConfirm) {
		t.Fatalf("expected ErrBreakGlassConfirm, got %v", err)
	}
	if _, err := engine.Decide(DecideInput{
		RequestID:     req2.ID,
		Decision:      DecisionBreakGlass,
		ConfirmPhrase: BreakGlassConfirmPhrase,
		Reason:        "Port cut-off emergency",
		Actor:         ActorMeta{UserID: owner.ID, Role: "firm_owner", FirmID: fid, Caps: ResolveCapabilities("firm_owner", DeskGeneral, nil)},
	}); err != nil {
		t.Fatalf("break glass failed: %v", err)
	}
	var bgAlerts int64
	db.Model(&models.Notification{}).Where("type = 'break_glass_override'").Count(&bgAlerts)
	if bgAlerts < 2 {
		t.Fatalf("expected break-glass alert to all other active checkers (mgrA + mgrB), got %d", bgAlerts)
	}
	var reloaded models.GeneratedDocument
	db.First(&reloaded, doc.ID)
	if reloaded.Status != "finalized" {
		t.Fatalf("expected doc finalized by break-glass, got %q", reloaded.Status)
	}

	// 8. EscalationWorker NEVER auto-approves
	doc2 := models.GeneratedDocument{ProductID: 1, DocType: "PackingList", Status: "draft", DocData: `{"qty":10}`}
	db.Create(&doc2)
	req3, _ := engine.Submit(SubmitInput{
		FirmID:      fid,
		EntityType:  models.ApprovalEntityGeneratedDoc,
		EntityID:    doc2.ID,
		Action:      "finalize",
		MakerUserID: emp.ID,
		MakerRole:   "employee",
		Summary:     "PL #1",
	})
	past := time.Now().UTC().Add(-1 * time.Minute)
	db.Model(&models.ApprovalRequest{}).Where("id = ?", req3.ID).Update("next_escalation_at", &past)
	worker := NewEscalationWorker(db, time.Minute)
	n, err := worker.RunOnce(time.Now().UTC(), 10)
	if err != nil || n != 1 {
		t.Fatalf("expected 1 escalation, got n=%d err=%v", n, err)
	}
	var afterEsc models.ApprovalRequest
	db.First(&afterEsc, req3.ID)
	if afterEsc.Status != models.ApprovalStatusPending || afterEsc.EscalationLevel != 1 {
		t.Fatalf("escalation must keep PENDING and bump level=1, got status=%s level=%d", afterEsc.Status, afterEsc.EscalationLevel)
	}

	// 9. Bank diff masking never exposes raw account numbers
	diffs := BuildFieldDiff(
		map[string]interface{}{"bank_account_no": "123456789012"},
		map[string]interface{}{"bank_account_no": "999988887777"},
	)
	if len(diffs) != 1 || strings.Contains(diffs[0].Old, "12345678") || !strings.Contains(diffs[0].New, "****7777") {
		t.Fatalf("bank diff failed to mask account numbers: %+v", diffs)
	}

	// 10. VoidPendingForEntityTx voids pending request on edit
	voided, err := VoidPendingForEntityTx(db, fid, models.ApprovalEntityGeneratedDoc, doc2.ID, emp.ID, "employee", "edited")
	if err != nil || voided != 1 {
		t.Fatalf("expected 1 voided request, got %d / %v", voided, err)
	}
	db.First(&afterEsc, req3.ID)
	if afterEsc.Status != models.ApprovalStatusVoidedStale {
		t.Fatalf("expected VOIDED_STALE after edit, got %s", afterEsc.Status)
	}
}
