package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupPhase0ServiceDB(t *testing.T) *gorm.DB {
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
		&models.Plan{},
		&models.FirmSubscription{},
		&models.TokenTransaction{},
		&models.Notification{},
		&models.Lead{},
		&models.LeadProduct{},
		&models.Shipment{},
		&models.ProductDocument{},
		&models.GeneratedDocument{},
		&models.SanctionsScreeningLog{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	db.Create(&models.Plan{Code: "individual", Name: "Individual", MaxSeats: 1, MonthlyScreeningTokens: 100})
	db.Create(&models.Plan{Code: "team_5", Name: "Team 5", MaxSeats: 5, MonthlyScreeningTokens: 500})
	return db
}

func TestPhase0_SignUpCreatesFirmProfileAtomically(t *testing.T) {
	db := setupPhase0ServiceDB(t)
	authSvc := NewAuthService(repository.NewUserRepository(db), nil, "test-secret")

	user, token, err := authSvc.SignUp("Owner One", "owner1@example.com", "StrongPass!123", "firm")
	if err != nil || token == "" {
		t.Fatalf("signup failed: err=%v token_len=%d", err, len(token))
	}

	var fp models.FirmProfile
	if err := db.Where("user_id = ?", user.ID).First(&fp).Error; err != nil {
		t.Fatalf("expected firm_profiles row created atomically on signup: %v", err)
	}
	if fp.ScreeningTokensBalance != DefaultStarterScreeningTokens {
		t.Errorf("expected %d starter tokens, got %d", DefaultStarterScreeningTokens, fp.ScreeningTokensBalance)
	}
	if fp.DealVisibilityMode != "open" || fp.BankChangedUnacked {
		t.Errorf("unexpected defaults: mode=%q unacked=%v", fp.DealVisibilityMode, fp.BankChangedUnacked)
	}
	var sub models.FirmSubscription
	if err := db.Preload("Plan").Where("firm_id = ?", user.ID).First(&sub).Error; err != nil {
		t.Fatalf("expected firm_subscriptions row created atomically on signup: %v", err)
	}
	if sub.Status != "trial" || sub.Plan == nil || sub.Plan.Code != "team_5" {
		t.Errorf("unexpected signup subscription: status=%q plan=%+v", sub.Status, sub.Plan)
	}
}

func TestPhase0_FirmProfileNoTokenMintAndMaskedBankAlert(t *testing.T) {
	db := setupPhase0ServiceDB(t)
	firmSvc := NewFirmService(repository.NewFirmRepository(db), nil)

	// 1. Attempt token minting on first INSERT
	first := &models.FirmProfile{
		UserID:                 42,
		CompanyName:            "Apex Exports",
		BankName:               "HDFC Bank",
		BankAccountNo:          "112233445566",
		BankSWIFT:              "HDFCINBBXXX",
		ScreeningTokensBalance: 999999,
		DealVisibilityMode:     "team_private",
		HideCostsFromEmployees: true,
	}
	saved, err := firmSvc.SaveProfileWithAudit(first, 42, "10.0.0.5")
	if err != nil {
		t.Fatalf("first save: %v", err)
	}
	if saved.ScreeningTokensBalance != DefaultStarterScreeningTokens {
		t.Fatalf("token minting exploit! expected %d, got %d", DefaultStarterScreeningTokens, saved.ScreeningTokensBalance)
	}
	if saved.DealVisibilityMode != "open" || saved.HideCostsFromEmployees {
		t.Fatalf("policy fields writable on insert! mode=%q hide=%v", saved.DealVisibilityMode, saved.HideCostsFromEmployees)
	}
	if saved.BankChangedUnacked {
		t.Fatalf("initial bank setup must not raise bank_changed_unacked")
	}
	var notifCount int64
	db.Model(&models.Notification{}).Where("type = 'bank_details_changed'").Count(&notifCount)
	if notifCount != 0 {
		t.Fatalf("expected 0 bank change notifications on initial setup, got %d", notifCount)
	}

	// Set policy & lower balance to verify UPDATE cannot clobber them.
	db.Model(&models.FirmProfile{}).Where("user_id = ?", 42).Updates(map[string]interface{}{
		"screening_tokens_balance":  7,
		"deal_visibility_mode":      "team_private",
		"hide_costs_from_employees": true,
	})

	// 2. Update bank account + attempt to overwrite privileged fields
	updated := &models.FirmProfile{
		UserID:                 42,
		CompanyName:            "Apex Exports",
		BankName:               "ICICI Bank",
		BankAccountNo:          "998877665544",
		BankSWIFT:              "ICICINBBXXX",
		ScreeningTokensBalance: 500000,
		DealVisibilityMode:     "open",
		HideCostsFromEmployees: false,
	}
	saved2, err := firmSvc.SaveProfileWithAudit(updated, 42, "203.0.113.9")
	if err != nil {
		t.Fatalf("second save: %v", err)
	}
	if saved2.ScreeningTokensBalance != 7 {
		t.Fatalf("expected tokens preserved at 7, got %d", saved2.ScreeningTokensBalance)
	}
	if saved2.DealVisibilityMode != "team_private" || !saved2.HideCostsFromEmployees {
		t.Fatalf("expected policy preserved, got mode=%q hide=%v", saved2.DealVisibilityMode, saved2.HideCostsFromEmployees)
	}
	if !saved2.BankChangedUnacked {
		t.Fatalf("expected bank_changed_unacked=true after bank change")
	}
	var snap map[string]interface{}
	if err := json.Unmarshal(saved2.PrevBankSnapshotJSON, &snap); err != nil {
		t.Fatalf("unmarshal prev_bank_snapshot_json: %v", err)
	}
	if snap["bank_account_no"] != "112233445566" || snap["changed_by_ip"] != "203.0.113.9" {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}

	var notif models.Notification
	if err := db.Where("user_id = ? AND type = 'bank_details_changed'", 42).First(&notif).Error; err != nil {
		t.Fatalf("expected bank_details_changed notification: %v", err)
	}
	if strings.Contains(notif.Message, "112233445566") || strings.Contains(notif.Message, "998877665544") {
		t.Fatalf("notification leaked full bank account number: %q", notif.Message)
	}
	if !strings.Contains(notif.Message, "****5566") || !strings.Contains(notif.Message, "****5544") {
		t.Fatalf("expected masked last-4 in notification message, got %q", notif.Message)
	}

	// 3. Second unacked bank change (Bank B -> Bank C) MUST preserve ORIGINAL Bank A snapshot,
	//    and updating stuck_days_limit persists while omitted thresholds remain preserved.
	chained := &models.FirmProfile{
		UserID:         42,
		CompanyName:    "Apex Exports",
		BankName:       "Axis Bank",
		BankAccountNo:  "556677889900",
		BankSWIFT:      "AXISINBBXXX",
		StuckDaysLimit: 21,
	}
	saved3, err := firmSvc.SaveProfileWithAudit(chained, 42, "198.51.100.2")
	if err != nil {
		t.Fatalf("third save: %v", err)
	}
	if saved3.StuckDaysLimit != 21 || saved3.IdleDaysLimit != 5 {
		t.Fatalf("expected alert limits preserved/updated (21, 5), got (%d, %d)", saved3.StuckDaysLimit, saved3.IdleDaysLimit)
	}
	var snap3 map[string]interface{}
	_ = json.Unmarshal(saved3.PrevBankSnapshotJSON, &snap3)
	if snap3["bank_account_no"] != "112233445566" {
		t.Fatalf("expected ORIGINAL Bank A snapshot preserved across chained unacked edits, got %+v", snap3)
	}
	var countNotif int64
	db.Model(&models.Notification{}).Where("user_id = ? AND type = 'bank_details_changed'", 42).Count(&countNotif)
	if countNotif != 2 {
		t.Fatalf("expected 2 bank_details_changed notifications, got %d", countNotif)
	}
}

func TestPhase0_SanctionsTokensFailClosedWithoutFirmProfile(t *testing.T) {
	db := setupPhase0ServiceDB(t)
	lead := models.Lead{UserID: 99, FirmID: 99, OrganizationName: "NoProfile Buyer"}
	db.Create(&lead)

	p := GetLeadTokenPolicy(db, 99, lead.ID)
	if p.TokensBalance != 0 {
		t.Fatalf("expected fail-closed balance 0 when firm_profiles row missing, got %d", p.TokensBalance)
	}
	if _, err := EnsureManualScreenTokenAllowance(db, 99, lead.ID); !errors.Is(err, ErrInsufficientScreeningTokens) {
		t.Fatalf("expected ErrInsufficientScreeningTokens, got %v", err)
	}

	logRec := models.SanctionsScreeningLog{LeadID: &lead.ID, EntityType: "BUYER", Result: "CLEAR", EngineMode: EngineModeLive}
	db.Create(&logRec)
	_, _, err := FinalizeManualLeadScreenBilling(db, 99, LeadScreeningTokenPolicy{NextScanTokenCost: 1, TokensBalance: 1}, logRec.ID, "CLEAR")
	if !errors.Is(err, ErrInsufficientScreeningTokens) {
		t.Fatalf("expected finalize billing to fail closed when profile missing, got %v", err)
	}
}

func TestPhase0_FinalizeDocumentOnlyAllowsDraft(t *testing.T) {
	db := setupPhase0ServiceDB(t)
	leadRepo := repository.NewLeadRepository(db)
	docRepo := repository.NewGeneratedDocRepository(db)
	firmRepo := repository.NewFirmRepository(db)
	leadSvc := NewLeadService(leadRepo, firmRepo, nil, nil, nil, nil, nil, nil, nil)
	genSvc := NewGeneratedDocService(docRepo, leadRepo, firmRepo, leadSvc)

	for _, status := range []string{"finalized", "void", "superseded"} {
		d := models.GeneratedDocument{ProductID: 1, DocType: "CI", Status: status, DocData: `{"ok":true}`}
		db.Create(&d)
		if err := genSvc.FinalizeDocument(d.ID); err == nil || !strings.Contains(err.Error(), "only draft documents") {
			t.Errorf("expected error finalizing %q doc, got %v", status, err)
		}
	}

	draft := models.GeneratedDocument{ProductID: 1, DocType: "CI", Status: "draft", DocData: `{"ok":true}`}
	db.Create(&draft)
	if err := genSvc.FinalizeDocument(draft.ID); err != nil {
		t.Fatalf("expected draft finalization to succeed, got %v", err)
	}
	db.First(&draft, draft.ID)
	if draft.Status != "finalized" || draft.FinalizedAt == nil {
		t.Fatalf("expected finalized status and timestamp, got status=%q at=%v", draft.Status, draft.FinalizedAt)
	}
}

func TestPhase0_UploadHashAndSelfVerifyGuard(t *testing.T) {
	t.Cleanup(func() { _ = os.RemoveAll("uploads") })
	db := setupPhase0ServiceDB(t)
	leadRepo := repository.NewLeadRepository(db)
	firmRepo := repository.NewFirmRepository(db)
	healthSvc := NewDealHealthService(leadRepo)
	docSvc := NewDocumentService(leadRepo, nil, nil, healthSvc)

	lead := models.Lead{FirmID: 1, UserID: 10, OrganizationName: "Buyer"}
	db.Create(&lead)
	prod := models.LeadProduct{LeadID: lead.ID, ProductName: "Rice"}
	db.Create(&prod)
	_ = firmRepo

	payload := "commercial-invoice-pdf-bytes-v1"
	sum := sha256.Sum256([]byte(payload))
	expectedHash := hex.EncodeToString(sum[:])

	uploader := uint(11)
	doc, err := docSvc.UploadAndAddProductDocumentWithActor(prod.ID, 2, "ci.pdf", "commercial_invoice", "note", nil, nil, &uploader, strings.NewReader(payload))
	if err != nil {
		t.Fatalf("upload failed: %v", err)
	}
	if doc.FileSHA256 != expectedHash {
		t.Fatalf("expected sha256 %s, got %s", expectedHash, doc.FileSHA256)
	}
	if doc.UploadedByUserID == nil || *doc.UploadedByUserID != uploader {
		t.Fatalf("expected uploaded_by_user_id=%d, got %v", uploader, doc.UploadedByUserID)
	}

	if _, err := docSvc.VerifyProductDocumentByActor(doc.ID, uploader, "employee"); !errors.Is(err, ErrSelfVerificationForbidden) {
		t.Fatalf("expected ErrSelfVerificationForbidden for employee self-verify, got %v", err)
	}

	verified, err := docSvc.VerifyProductDocumentByActor(doc.ID, 12, "employee")
	if err != nil {
		t.Fatalf("expected different employee verify to succeed, got %v", err)
	}
	if !verified.IsVerified || verified.VerifiedByUserID == nil || *verified.VerifiedByUserID != 12 {
		t.Fatalf("expected verified_by_user_id=12, got %+v", verified)
	}

	ov, err := docSvc.OverrideProductDocumentByActor(doc.ID, 10, "approved per customs note")
	if err != nil {
		t.Fatalf("override failed: %v", err)
	}
	if ov.VerifiedByUserID == nil || *ov.VerifiedByUserID != 10 || !strings.HasPrefix(ov.Notes, "OVERRIDDEN: ") {
		t.Fatalf("unexpected override result: %+v", ov)
	}
}

func TestPhase0_ReserveManualScreenTokenConcurrency(t *testing.T) {
	db := setupPhase0ServiceDB(t)
	db.Create(&models.FirmProfile{UserID: 77, CompanyName: "Race Corp", ScreeningTokensBalance: 1})
	lead := models.Lead{FirmID: 77, UserID: 77, OrganizationName: "Buyer"}
	db.Create(&lead)

	const workers = 8
	var okCount int32
	var insufficientCount int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := ReserveManualScreenToken(db, 77, lead.ID)
			if err == nil {
				atomic.AddInt32(&okCount, 1)
			} else if errors.Is(err, ErrInsufficientScreeningTokens) {
				atomic.AddInt32(&insufficientCount, 1)
			} else {
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	close(start)
	wg.Wait()

	if okCount != 1 || insufficientCount != workers-1 {
		t.Fatalf("expected exactly 1 reservation and %d denials, got ok=%d denied=%d", workers-1, okCount, insufficientCount)
	}

	var fp models.FirmProfile
	db.Where("user_id = ?", 77).First(&fp)
	if fp.ScreeningTokensBalance != 0 {
		t.Fatalf("expected balance=0 after 1 reservation, got %d", fp.ScreeningTokensBalance)
	}

	// ERROR result must refund token back to 1
	errLog := models.SanctionsScreeningLog{LeadID: &lead.ID, EntityType: "BUYER", Result: "ERROR", EngineMode: EngineModeAPIError}
	db.Create(&errLog)
	used, tier, err := SettleReservedManualScreenToken(db, 77, 1, errLog.ID, "ERROR")
	if err != nil || used != 0 || tier != BillingTierFailedNoCharge {
		t.Fatalf("expected refund on ERROR, got used=%d tier=%s err=%v", used, tier, err)
	}
	db.Where("user_id = ?", 77).First(&fp)
	if fp.ScreeningTokensBalance != 1 {
		t.Fatalf("expected balance refunded to 1, got %d", fp.ScreeningTokensBalance)
	}

	// Reserve again and settle CLEAR -> TOKEN_CHARGED with balance 0
	if _, err := ReserveManualScreenToken(db, 77, lead.ID); err != nil {
		t.Fatalf("second reserve failed: %v", err)
	}
	okLog := models.SanctionsScreeningLog{LeadID: &lead.ID, EntityType: "BUYER", Result: "CLEAR", EngineMode: EngineModeLive}
	db.Create(&okLog)
	used, tier, err = SettleReservedManualScreenToken(db, 77, 1, okLog.ID, "CLEAR")
	if err != nil || used != 1 || tier != BillingTierTokenCharged {
		t.Fatalf("expected TOKEN_CHARGED on CLEAR, got used=%d tier=%s err=%v", used, tier, err)
	}
	db.Where("user_id = ?", 77).First(&fp)
	if fp.ScreeningTokensBalance != 0 {
		t.Fatalf("expected final balance=0, got %d", fp.ScreeningTokensBalance)
	}
}
