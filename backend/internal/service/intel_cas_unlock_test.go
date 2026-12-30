package service

import (
	"errors"
	"sync"
	"testing"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/service/ledger"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupIntelCASTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(
		&models.User{},
		&models.FirmProfile{},
		&models.TokenTransaction{},
		&models.Lead{},
		&models.LeadProduct{},
		&models.DealActivity{},
		&models.IntelPayloadBlob{},
		&models.DealIntelUnlock{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

func TestIntelCAS_DedupFreeReopenRaceAndBilling(t *testing.T) {
	db := setupIntelCASTestDB(t)

	ownerA := models.User{Name: "Firm A", Email: "a@intel.test", Role: "firm_owner"}
	ownerB := models.User{Name: "Firm B", Email: "b@intel.test", Role: "firm_owner"}
	db.Create(&ownerA)
	db.Create(&ownerB)

	fpA := models.FirmProfile{UserID: ownerA.ID, CompanyName: "Firm A", ScreeningTokensBalance: 5}
	fpB := models.FirmProfile{UserID: ownerB.ID, CompanyName: "Firm B", ScreeningTokensBalance: 2}
	db.Create(&fpA)
	db.Create(&fpB)

	leadA := models.Lead{FirmID: ownerA.ID, UserID: ownerA.ID, ContactName: "Buyer A"}
	leadB := models.Lead{FirmID: ownerB.ID, UserID: ownerB.ID, ContactName: "Buyer B"}
	db.Create(&leadA)
	db.Create(&leadB)

	dealA := models.LeadProduct{LeadID: leadA.ID, FirmID: ownerA.ID, ProductName: "Rice A", HsCode: "100630", OriginCountry: "IN", DestinationCountry: "AE", Incoterm: "CIF", TransportMode: "sea"}
	dealB := models.LeadProduct{LeadID: leadB.ID, FirmID: ownerB.ID, ProductName: "Rice B", HsCode: "100630", OriginCountry: "IN", DestinationCountry: "AE", Incoterm: "CIF", TransportMode: "sea"}
	db.Create(&dealA)
	db.Create(&dealB)

	// 1. Canonical deduplication: identical views with different deal IDs, timestamps, or checklist flags share ONE SHA-256 hash.
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	vA := &ProductIntelligenceView{
		ProductID: dealA.ID, ProductName: "Rice A", HsCode: "100630", OriginCountry: "IN", DestinationCountry: "AE",
		ProhibitedStatus: "Allowed", LastUpdated: now,
		ChecklistSuggestions: []ProductIntelligenceDocSuggestion{{SlotKey: "phyto", Label: "Phytosanitary", AlreadyAdded: true}},
	}
	vB := &ProductIntelligenceView{
		ProductID: dealB.ID, ProductName: "Rice B", HsCode: "100630", OriginCountry: "IN", DestinationCountry: "AE",
		ProhibitedStatus: "Allowed", LastUpdated: now.Add(5 * time.Minute),
		ChecklistSuggestions: []ProductIntelligenceDocSuggestion{{SlotKey: "phyto", Label: "Phytosanitary", AlreadyAdded: false}},
	}
	hashA, rawA, err := CanonicalPayloadHash(vA)
	if err != nil {
		t.Fatalf("hashA: %v", err)
	}
	hashB, rawB, err := CanonicalPayloadHash(vB)
	if err != nil {
		t.Fatalf("hashB: %v", err)
	}
	if hashA != hashB {
		t.Fatalf("expected identical SHA-256 across different deals, got %s vs %s", hashA, hashB)
	}

	if err := StoreIntelBlobOnce(db, hashA, rawA); err != nil {
		t.Fatalf("StoreIntelBlobOnce A: %v", err)
	}
	if err := StoreIntelBlobOnce(db, hashB, rawB); err != nil {
		t.Fatalf("StoreIntelBlobOnce B (conflict ignore): %v", err)
	}
	var blobCount int64
	db.Model(&models.IntelPayloadBlob{}).Count(&blobCount)
	if blobCount != 1 {
		t.Fatalf("expected 1 deduplicated blob row, got %d", blobCount)
	}

	// 2. Un-unlocked deal fails closed with ErrIntelNotUnlocked (blocks PDF/snapshot/P&L bypass).
	svc := NewProductIntelligenceService(db, nil, nil, nil, nil)
	inA := ProductIntelligenceInput{ProductID: dealA.ID, ProductName: "Rice A", HsCode: "100630", OriginCountry: "IN", DestinationCountry: "AE", Incoterm: "CIF", TransportMode: "sea"}
	if _, err := svc.ReadLatestUnlockedIntelView(ownerA.ID, inA); !errors.Is(err, ErrIntelNotUnlocked) {
		t.Fatalf("expected ErrIntelNotUnlocked, got %v", err)
	}

	// 3. Free access check returns unlocked=false with live token balance=5.
	acc, err := svc.GetProductIntelAccess(ownerA.ID, inA)
	if err != nil || acc.Unlocked || acc.TokensBalance != 5 || acc.TokenCost != 1 {
		t.Fatalf("unexpected pre-unlock status: %+v err=%v", acc, err)
	}

	// 4. Atomic Reserve + Refund updates FirmProfile and appends TokenTransaction audit rows.
	bal, err := ReserveIntelToken(db, ownerA.ID, ownerA.ID, dealA.ID, TokenReasonIntelUnlock)
	if err != nil || bal != 4 {
		t.Fatalf("expected balance 4 after reserve, got %d err=%v", bal, err)
	}
	if err := RefundIntelToken(db, ownerA.ID, ownerA.ID, dealA.ID, "test refund"); err != nil {
		t.Fatalf("refund failed: %v", err)
	}
	if got := GetFirmIntelTokenBalance(db, ownerA.ID); got != 5 {
		t.Fatalf("expected balance restored to 5, got %d", got)
	}
	var txCount int64
	db.Model(&models.TokenTransaction{}).Where("firm_id = ?", ownerA.ID).Count(&txCount)
	if txCount != 2 {
		t.Fatalf("expected 2 token_transactions rows (-1 and +1), got %d", txCount)
	}

	// 5. Simulate Firm A unlocking dealA, then verify stale-lane detection on CIF -> FOB.
	laneCIF := BuildIntelLaneSignature(inA)
	db.Create(&models.DealIntelUnlock{
		FirmID: ownerA.ID, ProductID: dealA.ID, LaneSignature: laneCIF,
		PayloadHash: hashA, UnlockedByUserID: ownerA.ID, TokensCharged: 1, Version: 1, UnlockedAt: now,
	})
	accUnlocked, err := svc.GetProductIntelAccess(ownerA.ID, inA)
	if err != nil || !accUnlocked.Unlocked || accUnlocked.IsStaleLane || accUnlocked.TokensCharged != 0 || accUnlocked.Intelligence == nil {
		t.Fatalf("expected free CAS reopen, got %+v err=%v", accUnlocked, err)
	}
	if accUnlocked.Intelligence.ProductID != dealA.ID || accUnlocked.Intelligence.ProductName != "Rice A" {
		t.Fatalf("expected hydrated deal metadata, got %+v", accUnlocked.Intelligence)
	}

	// Cross-tenant isolation: Firm B cannot see Firm A's unlock.
	inB := ProductIntelligenceInput{ProductID: dealA.ID, ProductName: "Rice A", HsCode: "100630", OriginCountry: "IN", DestinationCountry: "AE", Incoterm: "CIF", TransportMode: "sea"}
	accCross, err := svc.GetProductIntelAccess(ownerB.ID, inB)
	if err != nil || accCross.Unlocked || accCross.Intelligence != nil {
		t.Fatalf("cross-tenant unlock leak! got %+v err=%v", accCross, err)
	}

	// Route/Incoterm change flags is_stale_lane=true while keeping previous snapshot viewable free.
	inFOB := inA
	inFOB.Incoterm = "FOB"
	accStale, err := svc.GetProductIntelAccess(ownerA.ID, inFOB)
	if err != nil || accStale.Unlocked || !accStale.IsStaleLane || accStale.Intelligence == nil {
		t.Fatalf("expected stale lane with previous snapshot, got %+v err=%v", accStale, err)
	}

	// 6. Concurrent unlock race on already-unlocked deal returns 0 charges for all 5 goroutines.
	actor := ledger.ActorContext{UserID: ownerA.ID, FirmID: ownerA.ID, Name: "Firm A", Role: "firm_owner", SourceEngine: ledger.SourceUserUI}
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, rErr := svc.UnlockOrRefreshIntelligence(inA, ownerA.ID, actor, false)
			if rErr != nil || !res.Unlocked || res.TokensCharged != 0 {
				t.Errorf("expected free unlocked result, got %+v err=%v", res, rErr)
			}
		}()
	}
	wg.Wait()
	dealUnlockMu.Lock()
	remainingLocks := len(dealUnlockLocks)
	dealUnlockMu.Unlock()
	if remainingLocks != 0 {
		t.Fatalf("expected ref-counted lock map to drain to 0, got %d", remainingLocks)
	}
	if got := GetFirmIntelTokenBalance(db, ownerA.ID); got != 5 {
		t.Fatalf("expected 0 tokens charged on concurrent already-unlocked reads, got balance=%d", got)
	}

	// 7. Zero-balance firm fails closed with ErrInsufficientIntelTokens.
	db.Model(&models.FirmProfile{}).Where("id = ?", fpB.ID).Update("screening_tokens_balance", 0)
	if _, err := ReserveIntelToken(db, ownerB.ID, ownerB.ID, dealB.ID, TokenReasonIntelUnlock); !errors.Is(err, ErrInsufficientIntelTokens) {
		t.Fatalf("expected ErrInsufficientIntelTokens, got %v", err)
	}
}
