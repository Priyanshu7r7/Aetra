package service

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/service/ledger"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ProductIntelAccessResponse wraps either an unlocked CAS snapshot or a free status-only paywall response.
type ProductIntelAccessResponse struct {
	Unlocked          bool                     `json:"unlocked"`
	IsStaleLane       bool                     `json:"is_stale_lane"`
	FromCAS           bool                     `json:"from_cas"`
	TokenCost         int                      `json:"token_cost"`
	TokensCharged     int                      `json:"tokens_charged"`
	TokensBalance     int                      `json:"tokens_balance"`
	LaneSignature     string                   `json:"lane_signature"`
	LastUnlockedLane  string                   `json:"last_unlocked_lane,omitempty"`
	UnlockedAt        *time.Time               `json:"unlocked_at,omitempty"`
	UnlockedByUserID  uint                     `json:"unlocked_by_user_id,omitempty"`
	UnlockVersion     int                      `json:"unlock_version,omitempty"`
	Intelligence      *ProductIntelligenceView `json:"intelligence,omitempty"`
}

type dealUnlockLockEntry struct {
	mu   sync.Mutex
	refs int
}

var (
	dealUnlockMu    sync.Mutex
	dealUnlockLocks = make(map[string]*dealUnlockLockEntry)
)

// lockDealUnlockKey uses ref-counted per-deal mutexes so the map stays O(active concurrent unlocks)
// with zero unbounded memory growth over millions of deals.
func lockDealUnlockKey(firmID, productID uint) func() {
	key := fmt.Sprintf("%d:%d", firmID, productID)
	dealUnlockMu.Lock()
	entry, ok := dealUnlockLocks[key]
	if !ok {
		entry = &dealUnlockLockEntry{}
		dealUnlockLocks[key] = entry
	}
	entry.refs++
	dealUnlockMu.Unlock()

	entry.mu.Lock()
	return func() {
		entry.mu.Unlock()
		dealUnlockMu.Lock()
		entry.refs--
		if entry.refs == 0 {
			delete(dealUnlockLocks, key)
		}
		dealUnlockMu.Unlock()
	}
}

// GetProductIntelAccess performs a free O(log N) unlock check without running external APIs or charging tokens.
// Returns the stored CAS snapshot if unlocked for the current lane, or status-only metadata (+ previous snapshot
// if route/HS changed so the team never loses access to what they already paid for).
func (s *ProductIntelligenceService) GetProductIntelAccess(firmID uint, in ProductIntelligenceInput) (*ProductIntelAccessResponse, error) {
	laneSig := BuildIntelLaneSignature(in)
	balance := GetFirmIntelTokenBalance(s.db, firmID)

	meta, exact, err := GetIntelUnlockMeta(s.db, firmID, in.ProductID, laneSig)
	if err != nil {
		return nil, err
	}
	if meta == nil {
		return &ProductIntelAccessResponse{
			Unlocked:      false,
			IsStaleLane:   false,
			TokenCost:     IntelUnlockTokenCost,
			TokensCharged: 0,
			TokensBalance: balance,
			LaneSignature: laneSig,
		}, nil
	}

	view, readErr := ReadIntelViewByHash(s.db, meta.PayloadHash, in.ProductID, in.ProductName, meta.UnlockedAt)
	if readErr != nil {
		return nil, readErr
	}
	unlockedAt := meta.UnlockedAt
	return &ProductIntelAccessResponse{
		Unlocked:         exact,
		IsStaleLane:      !exact,
		FromCAS:          true,
		TokenCost:        IntelUnlockTokenCost,
		TokensCharged:    0,
		TokensBalance:    balance,
		LaneSignature:    laneSig,
		LastUnlockedLane: meta.LaneSignature,
		UnlockedAt:       &unlockedAt,
		UnlockedByUserID: meta.UnlockedByUserID,
		UnlockVersion:    meta.Version,
		Intelligence:     view,
	}, nil
}

// ReadLatestUnlockedIntelView returns the stored snapshot for gated sibling endpoints (PDF/Snapshot/P&L),
// returning ErrIntelNotUnlocked if the firm has never unlocked Intelligence for this deal.
func (s *ProductIntelligenceService) ReadLatestUnlockedIntelView(firmID uint, in ProductIntelligenceInput) (*ProductIntelligenceView, error) {
	laneSig := BuildIntelLaneSignature(in)
	meta, _, err := GetIntelUnlockMeta(s.db, firmID, in.ProductID, laneSig)
	if err != nil {
		return nil, err
	}
	if meta == nil {
		return nil, ErrIntelNotUnlocked
	}
	return ReadIntelViewByHash(s.db, meta.PayloadHash, in.ProductID, in.ProductName, meta.UnlockedAt)
}

// UnlockOrRefreshIntelligence enforces Option 1 atomically:
// - Existing exact-lane unlock + !forceRefresh -> returns stored CAS snapshot for 0 tokens.
// - First unlock, changed route/HS, or explicit forceRefresh -> reserves 1 token, fetches live/cached report,
//   deduplicates into intel_payload_blobs via SHA-256, updates deal_intel_unlocks pointer, and logs real actor.
// - Auto-refunds 1 token if upstream generation fails.
func (s *ProductIntelligenceService) UnlockOrRefreshIntelligence(
	in ProductIntelligenceInput,
	firmID uint,
	actor ledger.ActorContext,
	forceRefresh bool,
) (*ProductIntelAccessResponse, error) {
	laneSig := BuildIntelLaneSignature(in)

	// Per-deal serialization prevents concurrent double-charging when two teammates click Unlock simultaneously.
	unlock := lockDealUnlockKey(firmID, in.ProductID)
	defer unlock()

	// Double-checked read inside the lock: if another teammate just finished unlocking this lane, serve free.
	if !forceRefresh {
		meta, exact, err := GetIntelUnlockMeta(s.db, firmID, in.ProductID, laneSig)
		if err != nil {
			return nil, err
		}
		if meta != nil && exact {
			view, readErr := ReadIntelViewByHash(s.db, meta.PayloadHash, in.ProductID, in.ProductName, meta.UnlockedAt)
			if readErr == nil {
				unlockedAt := meta.UnlockedAt
				return &ProductIntelAccessResponse{
					Unlocked:         true,
					IsStaleLane:      false,
					FromCAS:          true,
					TokenCost:        IntelUnlockTokenCost,
					TokensCharged:    0,
					TokensBalance:    GetFirmIntelTokenBalance(s.db, firmID),
					LaneSignature:    laneSig,
					LastUnlockedLane: meta.LaneSignature,
					UnlockedAt:       &unlockedAt,
					UnlockedByUserID: meta.UnlockedByUserID,
					UnlockVersion:    meta.Version,
					Intelligence:     view,
				}, nil
			}
		}
	}

	reason := TokenReasonIntelUnlock
	if forceRefresh {
		reason = TokenReasonIntelRefresh
	}
	balanceAfter, err := ReserveIntelToken(s.db, firmID, actor.UserID, in.ProductID, reason)
	if err != nil {
		return nil, err
	}

	in.ForceRefresh = forceRefresh
	view, genErr := s.GetUnifiedIntelligence(in)
	if genErr != nil {
		_ = RefundIntelToken(s.db, firmID, actor.UserID, in.ProductID, fmt.Sprintf("Auto-refund: Deal #%d intelligence error", in.ProductID))
		return nil, genErr
	}

	hash, raw, hashErr := CanonicalPayloadHash(view)
	if hashErr != nil {
		_ = RefundIntelToken(s.db, firmID, actor.UserID, in.ProductID, fmt.Sprintf("Auto-refund: Deal #%d hash error", in.ProductID))
		return nil, hashErr
	}

	now := time.Now().UTC()
	var saved models.DealIntelUnlock
	txErr := s.db.Transaction(func(tx *gorm.DB) error {
		if err := StoreIntelBlobOnce(tx, hash, raw); err != nil {
			return err
		}
		var existing models.DealIntelUnlock
		findErr := tx.Where("firm_id = ? AND product_id = ? AND lane_signature = ?", firmID, in.ProductID, laneSig).
			First(&existing).Error
		if findErr == nil {
			existing.PayloadHash = hash
			existing.UnlockedByUserID = actor.UserID
			existing.TokensCharged = IntelUnlockTokenCost
			existing.Version++
			existing.UnlockedAt = now
			if err := tx.Save(&existing).Error; err != nil {
				return err
			}
			saved = existing
		} else {
			rec := models.DealIntelUnlock{
				FirmID:           firmID,
				ProductID:        in.ProductID,
				LaneSignature:    laneSig,
				PayloadHash:      hash,
				UnlockedByUserID: actor.UserID,
				TokensCharged:    IntelUnlockTokenCost,
				Version:          1,
				UnlockedAt:       now,
			}
			if err := tx.Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "firm_id"}, {Name: "product_id"}, {Name: "lane_signature"}},
				DoUpdates: clause.Assignments(map[string]interface{}{
					"payload_hash":        hash,
					"unlocked_by_user_id": actor.UserID,
					"tokens_charged":      IntelUnlockTokenCost,
					"version":             gorm.Expr("deal_intel_unlocks.version + 1"),
					"unlocked_at":         now,
				}),
			}).Create(&rec).Error; err != nil {
				return err
			}
			saved = rec
		}

		// SavePoint guards Postgres from 25P02 aborted-tx state if optional ledger logging fails.
		actionWord := "unlocked"
		activityType := "Intelligence Unlock"
		if forceRefresh {
			actionWord = "refreshed"
			activityType = "Intelligence Refresh"
		}
		actorName := strings.TrimSpace(actor.Name)
		if actorName == "" {
			actorName = "Team Member"
		}
		_ = tx.SavePoint("sp_intel_unlock_ledger")
		if _, lErr := NewDealLedgerService(tx).AppendEventTx(tx, AppendLedgerEventInput{
			ProductID:    in.ProductID,
			EventClass:   models.EventClassComplianceAudit,
			Visibility:   models.VisibilityComplianceLocked,
			Platform:     "User Action",
			ActivityType: activityType,
			Direction:    "INTERNAL",
			Outcome:      "INFO",
			Summary:      fmt.Sprintf("%s %s Product Intelligence (%s → %s · 1 token)", actorName, actionWord, strings.ToUpper(in.OriginCountry), strings.ToUpper(in.DestinationCountry)),
			Actor:        actor,
		}); lErr != nil {
			_ = tx.RollbackTo("sp_intel_unlock_ledger")
		}
		return nil
	})
	if txErr != nil {
		_ = RefundIntelToken(s.db, firmID, actor.UserID, in.ProductID, fmt.Sprintf("Auto-refund: Deal #%d save error", in.ProductID))
		return nil, txErr
	}

	view.ProductID = in.ProductID
	view.ProductName = in.ProductName
	view.FromCache = false
	view.LastUpdated = now
	return &ProductIntelAccessResponse{
		Unlocked:         true,
		IsStaleLane:      false,
		FromCAS:          false,
		TokenCost:        IntelUnlockTokenCost,
		TokensCharged:    IntelUnlockTokenCost,
		TokensBalance:    balanceAfter,
		LaneSignature:    laneSig,
		LastUnlockedLane: laneSig,
		UnlockedAt:       &now,
		UnlockedByUserID: saved.UnlockedByUserID,
		UnlockVersion:    saved.Version,
		Intelligence:     view,
	}, nil
}
