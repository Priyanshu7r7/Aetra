package billing

import (
	"errors"
	"sync"
	"time"

	"exim-backend/internal/models"

	"gorm.io/gorm"
)

const defaultCacheTTL = 30 * time.Second

type cacheEntry struct {
	ent       Entitlements
	expiresAt time.Time
}

// Resolver computes and caches per-firm Entitlements using generation counters
// so concurrent invalidations never get overwritten by stale in-flight DB reads.
type Resolver struct {
	db        *gorm.DB
	ttl       time.Duration
	mu        sync.RWMutex
	cache     map[uint]cacheEntry
	firmGen   map[uint]uint64
	globalGen uint64
}

func NewResolver(db *gorm.DB) *Resolver {
	return &Resolver{
		db:      db,
		ttl:     defaultCacheTTL,
		cache:   make(map[uint]cacheEntry),
		firmGen: make(map[uint]uint64),
	}
}

// InvalidateFirm immediately evicts a single firm's cached entitlements.
func (r *Resolver) InvalidateFirm(firmID uint) {
	if r == nil || firmID == 0 {
		return
	}
	r.mu.Lock()
	r.firmGen[firmID]++
	delete(r.cache, firmID)
	r.mu.Unlock()
}

// InvalidateAll immediately evicts all cached entitlements (e.g., after global plan edit).
func (r *Resolver) InvalidateAll() {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.globalGen++
	r.cache = make(map[uint]cacheEntry)
	r.mu.Unlock()
}

// CountActiveSeats counts active internal users belonging to firmID in O(log N) via partial index.
// Excludes deactivated users, buyers, and super_admin.
func CountActiveSeats(db *gorm.DB, firmID uint) (int, error) {
	if firmID == 0 {
		return 0, errors.New("firm_id is required")
	}
	var cnt int64
	err := db.Table("users").
		Where("deleted_at IS NULL AND LOWER(role) IN ('firm_owner', 'individual', 'manager', 'employee') AND (id = ? OR firm_id = ?)", firmID, firmID).
		Count(&cnt).Error
	if err != nil {
		return 0, err
	}
	return int(cnt), nil
}

// Resolve loads the firm's effective Entitlements (cached for TTL) and always fails closed.
func (r *Resolver) Resolve(firmID uint) (Entitlements, error) {
	if firmID == 0 {
		return failClosedEntitlements(0), errors.New("invalid firm_id")
	}

	now := time.Now().UTC()
	r.mu.RLock()
	if entry, ok := r.cache[firmID]; ok && now.Before(entry.expiresAt) {
		r.mu.RUnlock()
		return entry.ent, nil
	}
	startGlobalGen := r.globalGen
	startFirmGen := r.firmGen[firmID]
	r.mu.RUnlock()

	ent, err := loadEntitlements(r.db, firmID)
	if err != nil {
		return failClosedEntitlements(firmID), err
	}

	// Only write back to cache if no invalidation occurred while querying DB.
	r.mu.Lock()
	if r.globalGen == startGlobalGen && r.firmGen[firmID] == startFirmGen {
		r.cache[firmID] = cacheEntry{
			ent:       ent,
			expiresAt: time.Now().UTC().Add(r.ttl),
		}
	}
	r.mu.Unlock()

	return ent, nil
}

func loadEntitlements(db *gorm.DB, firmID uint) (Entitlements, error) {
	var sub models.FirmSubscription
	if err := db.Preload("Plan").Where("firm_id = ?", firmID).First(&sub).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return failClosedEntitlements(firmID), nil
		}
		return failClosedEntitlements(firmID), err
	}
	if sub.Plan == nil {
		return failClosedEntitlements(firmID), nil
	}

	maxSeats := sub.Plan.MaxSeats
	if sub.CustomMaxSeats != nil && *sub.CustomMaxSeats >= 1 {
		maxSeats = *sub.CustomMaxSeats
	}
	isUnlimited := sub.Plan.IsUnlimitedSeats
	if sub.CustomIsUnlimitedSeats != nil {
		isUnlimited = *sub.CustomIsUnlimitedSeats
	}
	monthlyTokens := sub.Plan.MonthlyScreeningTokens
	if sub.CustomMonthlyTokens != nil && *sub.CustomMonthlyTokens >= 0 {
		monthlyTokens = *sub.CustomMonthlyTokens
	}
	price := sub.Plan.PriceMonthly
	if sub.BillingCycle == "yearly" {
		price = sub.Plan.PriceYearly
	}
	if sub.CustomPrice != nil && *sub.CustomPrice >= 0 {
		price = *sub.CustomPrice
	}

	activeSeats, err := CountActiveSeats(db, firmID)
	if err != nil {
		return failClosedEntitlements(firmID), err
	}

	var tokenRow struct {
		Balance int `gorm:"column:screening_tokens_balance"`
	}
	_ = db.Table("firm_profiles").
		Select("screening_tokens_balance").
		Where("user_id = ? AND deleted_at IS NULL", firmID).
		Limit(1).
		Take(&tokenRow).Error

	return Entitlements{
		FirmID:           firmID,
		PlanID:           sub.Plan.ID,
		PlanCode:         sub.Plan.Code,
		PlanName:         sub.Plan.Name,
		Status:           sub.Status,
		BillingCycle:     sub.BillingCycle,
		MaxSeats:         maxSeats,
		IsUnlimitedSeats: isUnlimited,
		ActiveSeats:      activeSeats,
		OverSeatLimit:    !isUnlimited && activeSeats > maxSeats,
		MonthlyTokens:    monthlyTokens,
		TokensBalance:    tokenRow.Balance,
		EffectivePrice:   price,
		Currency:         sub.Plan.Currency,
		CurrentPeriodEnd: sub.CurrentPeriodEnd,
		TrialEndsAt:      sub.TrialEndsAt,
		features:         mergeFeatures(sub.Plan.FeaturesJSON, sub.FeatureOverridesJSON),
	}, nil
}
