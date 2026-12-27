package billing

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"exim-backend/internal/authz"
	"exim-backend/internal/models"

	"github.com/glebarez/sqlite"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

func setupBillingTestDB(t *testing.T) *gorm.DB {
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
		&models.Notification{},
		&models.Plan{},
		&models.FirmSubscription{},
		&models.TokenTransaction{},
		&models.AdminAuditEvent{},
		&models.UpgradeRequest{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	db.Create(&models.Plan{Code: "individual", Name: "Individual", PriceMonthly: 29, MaxSeats: 1, MonthlyScreeningTokens: 100, FeaturesJSON: datatypes.JSON([]byte(`{}`))})
	db.Create(&models.Plan{Code: "team_5", Name: "Team 5", PriceMonthly: 99, MaxSeats: 5, MonthlyScreeningTokens: 500, FeaturesJSON: datatypes.JSON([]byte(`{"team_private":true,"cost_privacy":true}`))})
	db.Create(&models.Plan{Code: "team_10", Name: "Team 10", PriceMonthly: 199, MaxSeats: 10, MonthlyScreeningTokens: 1500, FeaturesJSON: datatypes.JSON([]byte(`{"team_private":true,"cost_privacy":true,"maker_checker":true}`))})
	db.Create(&models.Plan{Code: "enterprise", Name: "Enterprise", PriceMonthly: 499, MaxSeats: 50, IsUnlimitedSeats: true, MonthlyScreeningTokens: 5000, FeaturesJSON: datatypes.JSON([]byte(`{"team_private":true,"maker_checker":true,"ofac50_traversal":true}`))})
	return db
}

func TestBilling_SeatLockConcurrentRace(t *testing.T) {
	db := setupBillingTestDB(t)
	var team5 models.Plan
	db.Where("code = 'team_5'").First(&team5)

	owner := models.User{Name: "Owner", Email: "owner@t.com", PasswordHash: "x", Role: "firm_owner"}
	db.Create(&owner)
	firmID := owner.ID
	for i := 0; i < 3; i++ {
		db.Create(&models.User{Name: fmt.Sprintf("M%d", i), Email: fmt.Sprintf("m%d@t.com", i), PasswordHash: "x", Role: "manager", FirmID: &firmID, CreatedByID: &owner.ID})
	}
	// Deactivated user and buyer MUST NOT count toward seats.
	db.Create(&models.User{Name: "Buyer", Email: "buyer@t.com", PasswordHash: "x", Role: "buyer", FirmID: &firmID})
	dead := models.User{Name: "Old", Email: "old@t.com", PasswordHash: "x", Role: "employee", FirmID: &firmID}
	db.Create(&dead)
	db.Delete(&dead)

	db.Create(&models.FirmSubscription{FirmID: firmID, PlanID: team5.ID, Status: StatusActive, BillingCycle: "monthly"})

	// Currently 4/5 active seats -> 8 concurrent adds MUST allow EXACTLY 1.
	const workers = 8
	var okCnt, limitCnt int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			err := WithSeatLock(db, firmID, func(tx *gorm.DB) error {
				return tx.Create(&models.User{
					Name:         fmt.Sprintf("Race%d", idx),
					Email:        fmt.Sprintf("race%d@t.com", idx),
					PasswordHash: "x",
					Role:         "employee",
					FirmID:       &firmID,
					CreatedByID:  &owner.ID,
				}).Error
			})
			if err == nil {
				atomic.AddInt32(&okCnt, 1)
			} else if errors.Is(err, ErrSeatLimitReached) {
				atomic.AddInt32(&limitCnt, 1)
			} else {
				t.Errorf("unexpected error: %v", err)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	if okCnt != 1 || limitCnt != workers-1 {
		t.Fatalf("expected 1 seat added and %d blocked, got ok=%d blocked=%d", workers-1, okCnt, limitCnt)
	}
	active, err := CountActiveSeats(db, firmID)
	if err != nil || active != 5 {
		t.Fatalf("expected exactly 5 active seats, got %d (err=%v)", active, err)
	}
}

func TestBilling_IdempotentMonthlyGrantAndNegativeGuard(t *testing.T) {
	db := setupBillingTestDB(t)
	res := NewResolver(db)
	svc := NewSubscriptionService(db, res, nil)

	owner := models.User{Name: "O", Email: "tok@t.com", PasswordHash: "x", Role: "firm_owner"}
	db.Create(&owner)
	db.Create(&models.FirmProfile{UserID: owner.ID, ScreeningTokensBalance: 100})

	tx1, err := svc.AdjustFirmTokens(1, owner.ID, 500, "monthly_grant", "2026-12", "Dec grant", "127.0.0.1")
	if err != nil || tx1.BalanceAfter != 600 {
		t.Fatalf("first grant failed: %+v err=%v", tx1, err)
	}
	if _, err := svc.AdjustFirmTokens(1, owner.ID, 500, "monthly_grant", "2026-12", "Duplicate", "127.0.0.1"); !errors.Is(err, ErrDuplicateTokenGrant) {
		t.Fatalf("expected ErrDuplicateTokenGrant, got %v", err)
	}
	if _, err := svc.AdjustFirmTokens(1, owner.ID, -9999, "manual_adjustment", "", "Over-deduct", "127.0.0.1"); !errors.Is(err, ErrNegativeBalance) {
		t.Fatalf("expected ErrNegativeBalance, got %v", err)
	}
	var fp models.FirmProfile
	db.Where("user_id = ?", owner.ID).First(&fp)
	if fp.ScreeningTokensBalance != 600 {
		t.Fatalf("expected balance untouched at 600, got %d", fp.ScreeningTokensBalance)
	}
}

func TestBilling_PromoteIndividualNonDestructiveDowngradeAndUpgradeFunnel(t *testing.T) {
	db := setupBillingTestDB(t)
	bRes := NewResolver(db)
	aRes := authz.NewResolver(db)
	svc := NewSubscriptionService(db, bRes, aRes)

	solo := models.User{Name: "Solo", Email: "solo@t.com", PasswordHash: "x", Role: "individual"}
	db.Create(&solo)
	db.Create(&models.FirmProfile{UserID: solo.ID, DealVisibilityMode: "team_private", ScreeningTokensBalance: 100})
	var indPlan models.Plan
	db.Where("code = 'individual'").First(&indPlan)
	db.Create(&models.FirmSubscription{FirmID: solo.ID, PlanID: indPlan.ID, Status: StatusActive, BillingCycle: "monthly"})

	// Employee cannot spam super_admin upgrade_requests (routed to firm_owner bell instead)
	emp := models.User{Name: "Emp", Email: "emp@t.com", PasswordHash: "x", Role: "employee", FirmID: &solo.ID, CreatedByID: &solo.ID}
	db.Create(&emp)
	empRes, err := svc.RequestUpgrade(solo.ID, emp.ID, emp.Name, "employee", "team_10", "need approval inbox")
	if err != nil || empRes.RoutedTo != "firm_owner" {
		t.Fatalf("expected employee upgrade routed to firm_owner, got %+v err=%v", empRes, err)
	}
	var reqCount int64
	db.Model(&models.UpgradeRequest{}).Count(&reqCount)
	if reqCount != 0 {
		t.Fatalf("employee must not create super_admin upgrade_requests row")
	}

	// Owner request is deduplicated
	r1, err := svc.RequestUpgrade(solo.ID, solo.ID, solo.Name, "individual", "team_10", "upgrade me")
	if err != nil || r1.Deduped || r1.RoutedTo != "super_admin" {
		t.Fatalf("first owner upgrade request failed: %+v err=%v", r1, err)
	}
	r2, err := svc.RequestUpgrade(solo.ID, solo.ID, solo.Name, "individual", "team_10", "click again")
	if err != nil || !r2.Deduped {
		t.Fatalf("expected deduplicated second owner request, got %+v err=%v", r2, err)
	}

	// Approving auto-assigns team_10 AND promotes individual -> firm_owner
	if _, err := svc.ResolveUpgradeRequest(999, r1.Request.ID, "APPROVED", "Paid invoice #1", "10.0.0.1"); err != nil {
		t.Fatalf("resolve approve failed: %v", err)
	}
	db.First(&solo, solo.ID)
	if solo.Role != "firm_owner" {
		t.Fatalf("expected individual promoted to firm_owner, got %q", solo.Role)
	}
	ent, _ := bRes.Resolve(solo.ID)
	if ent.PlanCode != "team_10" || !ent.HasFeature(FeatureMakerChecker) {
		t.Fatalf("expected team_10 with maker_checker, got %+v", ent)
	}

	// Add 5 more members -> 7 active seats total, then downgrade to team_5 (non-destructive!)
	for i := 0; i < 5; i++ {
		db.Create(&models.User{Name: fmt.Sprintf("E%d", i), Email: fmt.Sprintf("e%d@t.com", i), PasswordHash: "x", Role: "employee", FirmID: &solo.ID})
	}
	periodEnd := time.Now().UTC().Add(30 * 24 * time.Hour)
	downgraded, err := svc.AssignFirmSubscription(999, solo.ID, AssignSubscriptionInput{
		PlanCode:         "team_5",
		Status:           StatusActive,
		BillingCycle:     "monthly",
		CurrentPeriodEnd: &periodEnd,
		Reason:           "Downgraded by request",
	}, "10.0.0.1")
	if err != nil {
		t.Fatalf("downgrade failed: %v", err)
	}
	if !downgraded.OverSeatLimit || downgraded.ActiveSeats != 7 || downgraded.MaxSeats != 5 {
		t.Fatalf("expected over_seat_limit=true (7/5), got %+v", downgraded)
	}
	var fp models.FirmProfile
	db.Where("user_id = ?", solo.ID).First(&fp)
	if fp.DealVisibilityMode != "team_private" {
		t.Fatalf("downgrade MUST NOT flip team_private off! got %q", fp.DealVisibilityMode)
	}
	var auditCount int64
	db.Model(&models.AdminAuditEvent{}).Where("target_firm_id = ?", solo.ID).Count(&auditCount)
	if auditCount < 2 {
		t.Fatalf("expected immutable admin audit events logged, got %d", auditCount)
	}

	// Preserve existing feature_overrides_json when AssignFirmSubscription passes FeatureOverrides == nil
	if _, err := svc.AssignFirmSubscription(999, solo.ID, AssignSubscriptionInput{
		PlanCode:         "team_5",
		Status:           StatusActive,
		BillingCycle:     "monthly",
		FeatureOverrides: map[string]bool{FeatureOFAC50Traversal: true},
		Reason:           "Pilot OFAC 50%",
	}, "10.0.0.1"); err != nil {
		t.Fatalf("set override failed: %v", err)
	}
	entAfterNil, err := svc.AssignFirmSubscription(999, solo.ID, AssignSubscriptionInput{
		PlanCode:     "team_5",
		Status:       StatusActive,
		BillingCycle: "yearly",
		Reason:       "Switch to yearly without touching overrides",
	}, "10.0.0.1")
	if err != nil {
		t.Fatalf("nil-override update failed: %v", err)
	}
	if !entAfterNil.HasFeature(FeatureOFAC50Traversal) {
		t.Fatalf("AssignFirmSubscription with nil FeatureOverrides wiped existing override!")
	}

	// Verify Force Unlimited -> ResetCustomUnlimited back to Plan Default (nil -> capped)
	forceUnlim := true
	entUnlim, err := svc.AssignFirmSubscription(999, solo.ID, AssignSubscriptionInput{
		PlanCode:               "team_5",
		Status:                 StatusActive,
		BillingCycle:           "monthly",
		CustomIsUnlimitedSeats: &forceUnlim,
		Reason:                 "Temporary unlimited seats",
	}, "10.0.0.1")
	if err != nil || !entUnlim.IsUnlimitedSeats {
		t.Fatalf("expected forced unlimited seats, got %+v err=%v", entUnlim, err)
	}
	entReset, err := svc.AssignFirmSubscription(999, solo.ID, AssignSubscriptionInput{
		PlanCode:             "team_5",
		Status:               StatusActive,
		BillingCycle:         "monthly",
		ResetCustomUnlimited: true,
		Reason:               "Reset back to plan default",
	}, "10.0.0.1")
	if err != nil || entReset.IsUnlimitedSeats {
		t.Fatalf("expected unlimited override reset back to plan default (false), got %+v err=%v", entReset, err)
	}

	// Reserved reason 'opening_balance' must be rejected for manual admin adjustments
	db.Create(&models.FirmProfile{UserID: solo.ID, ScreeningTokensBalance: 100})
	if _, err := svc.AdjustFirmTokens(999, solo.ID, 50, "opening_balance", "", "spoof", "10.0.0.1"); err == nil {
		t.Fatalf("expected error when spoofing reserved reason opening_balance")
	}

	// Concurrent ResolveUpgradeRequest race: only 1 of 6 admins can approve the same OPEN request
	rRace, err := svc.RequestUpgrade(solo.ID, solo.ID, solo.Name, "firm_owner", "enterprise", "race test")
	if err != nil || rRace.Request == nil {
		t.Fatalf("seed race request failed: %v", err)
	}
	var resolvedOK, resolvedErr int32
	var wg sync.WaitGroup
	gate := make(chan struct{})
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(id uint) {
			defer wg.Done()
			<-gate
			if _, rErr := svc.ResolveUpgradeRequest(id, rRace.Request.ID, "APPROVED", "approve", "10.0.0.1"); rErr == nil {
				atomic.AddInt32(&resolvedOK, 1)
			} else {
				atomic.AddInt32(&resolvedErr, 1)
			}
		}(uint(100 + i))
	}
	close(gate)
	wg.Wait()
	if resolvedOK != 1 || resolvedErr != 5 {
		t.Fatalf("expected exactly 1 approve and 5 conflicts, got ok=%d err=%d", resolvedOK, resolvedErr)
	}
}
