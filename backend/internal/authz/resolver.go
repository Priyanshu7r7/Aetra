package authz

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
)

const (
	defaultCacheTTL  = 30 * time.Second
	maxHierarchyDepth = 16
)

type cachedEntry struct {
	scope     AccessScope
	expiresAt time.Time
}

type firmPolicy struct {
	mode      string
	hideCosts bool
}

type userNode struct {
	ID          uint
	CreatedByID *uint
}

// Resolver computes and briefly caches per-(firm, user, role) AccessScopes.
// Cache entries are bounded by TTL and invalidated immediately on team or policy mutations.
type Resolver struct {
	db        *gorm.DB
	ttl       time.Duration
	nowFn     func() time.Time
	mu        sync.RWMutex
	cache     map[string]cachedEntry
	firmKeys  map[uint][]string
	firmGen   map[uint]uint64
	globalGen uint64
}

// NewResolver returns a Resolver with a safe 30s TTL cache.
func NewResolver(db *gorm.DB) *Resolver {
	return &Resolver{
		db:       db,
		ttl:      defaultCacheTTL,
		nowFn:    time.Now,
		cache:    make(map[string]cachedEntry),
		firmKeys: make(map[uint][]string),
		firmGen:  make(map[uint]uint64),
	}
}

// InvalidateFirm evicts all cached scopes belonging to firmID immediately
// and bumps firmGen so in-flight DB reads cannot re-populate stale entries.
func (r *Resolver) InvalidateFirm(firmID uint) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.firmGen[firmID]++
	for _, k := range r.firmKeys[firmID] {
		delete(r.cache, k)
	}
	delete(r.firmKeys, firmID)
}

// InvalidateAll clears the entire resolver cache and bumps globalGen.
func (r *Resolver) InvalidateAll() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.globalGen++
	r.cache = make(map[string]cachedEntry)
	r.firmKeys = make(map[uint][]string)
}

// Resolve computes the caller's AccessScope. Fails closed by returning an error on DB issues
// or missing identity; never silently widens access.
func (r *Resolver) Resolve(firmID, userID uint, role string) (AccessScope, error) {
	normRole := strings.ToLower(strings.TrimSpace(role))
	if normRole == "super_admin" {
		if userID == 0 {
			return NewRestrictedScope(0, 0, normRole, VisibilityTeamPrivate, true, nil), fmt.Errorf("authz: missing user_id")
		}
		if r == nil || r.db == nil {
			return NewRestrictedScope(firmID, userID, normRole, VisibilityTeamPrivate, true, nil), fmt.Errorf("authz: resolver db unavailable")
		}
		active, err := r.isActiveFirmMember(firmID, userID, normRole)
		if err != nil {
			return NewRestrictedScope(firmID, userID, normRole, VisibilityTeamPrivate, true, nil), err
		}
		if !active {
			return NewRestrictedScope(firmID, userID, normRole, VisibilityTeamPrivate, true, nil), nil
		}
		return AccessScope{
			FirmID:       firmID,
			UserID:       userID,
			Role:         normRole,
			Mode:         VisibilityOpen,
			Unrestricted: true,
			IsSuperAdmin: true,
		}, nil
	}
	if normRole == "buyer" {
		return NewRestrictedScope(firmID, userID, normRole, VisibilityTeamPrivate, true, nil), nil
	}
	if firmID == 0 || userID == 0 {
		return NewRestrictedScope(0, userID, normRole, VisibilityTeamPrivate, true, nil), fmt.Errorf("authz: missing firm_id or user_id")
	}
	if r == nil || r.db == nil {
		return NewRestrictedScope(firmID, userID, normRole, VisibilityTeamPrivate, true, nil), fmt.Errorf("authz: resolver db unavailable")
	}

	key := fmt.Sprintf("%d:%d:%s", firmID, userID, normRole)
	now := r.nowFn()
	r.mu.RLock()
	if entry, ok := r.cache[key]; ok && now.Before(entry.expiresAt) {
		r.mu.RUnlock()
		return entry.scope, nil
	}
	startFirmGen := r.firmGen[firmID]
	startGlobalGen := r.globalGen
	r.mu.RUnlock()

	active, err := r.isActiveFirmMember(firmID, userID, normRole)
	if err != nil {
		return NewRestrictedScope(firmID, userID, normRole, VisibilityTeamPrivate, true, nil), err
	}
	if !active {
		return NewRestrictedScope(firmID, userID, normRole, VisibilityTeamPrivate, true, nil), nil
	}

	policy, err := r.loadFirmPolicy(firmID)
	if err != nil {
		return NewRestrictedScope(firmID, userID, normRole, VisibilityTeamPrivate, true, nil), err
	}

	var scope AccessScope
	switch {
	case normRole == "firm_owner" || normRole == "individual" || policy.mode == VisibilityOpen:
		scope = AccessScope{
			FirmID:       firmID,
			UserID:       userID,
			Role:         normRole,
			Mode:         policy.mode,
			HideCosts:    policy.hideCosts,
			Unrestricted: true,
		}
	case normRole == "manager":
		allowed, err := r.collectSubtreeIDs(firmID, userID)
		if err != nil {
			return NewRestrictedScope(firmID, userID, normRole, policy.mode, policy.hideCosts, nil), err
		}
		scope = NewRestrictedScope(firmID, userID, normRole, policy.mode, policy.hideCosts, allowed)
	default:
		// employee and any unrecognized non-owner role fail closed to self only.
		scope = NewRestrictedScope(firmID, userID, normRole, policy.mode, policy.hideCosts, []uint{userID})
	}

	r.mu.Lock()
	// Skip caching if the firm or global cache was invalidated while DB reads were in flight.
	if r.firmGen[firmID] == startFirmGen && r.globalGen == startGlobalGen {
		if _, existed := r.cache[key]; !existed {
			r.firmKeys[firmID] = append(r.firmKeys[firmID], key)
		}
		r.cache[key] = cachedEntry{scope: scope, expiresAt: now.Add(r.ttl)}
	}
	r.mu.Unlock()
	return scope, nil
}

func (r *Resolver) isActiveFirmMember(firmID, userID uint, normRole string) (bool, error) {
	q := r.db.Table("users").
		Select("id").
		Where("id = ? AND deleted_at IS NULL AND LOWER(role) = ?", userID, normRole)
	switch normRole {
	case "super_admin":
		// Platform admins are not scoped to a single firm_id.
	case "firm_owner", "individual":
		q = q.Where("id = ?", firmID)
	default:
		q = q.Where("firm_id = ?", firmID)
	}
	var id uint
	err := q.Limit(1).Take(&id).Error
	if err == gorm.ErrRecordNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return id > 0, nil
}

func (r *Resolver) loadFirmPolicy(firmID uint) (firmPolicy, error) {
	var row struct {
		DealVisibilityMode     string `gorm:"column:deal_visibility_mode"`
		HideCostsFromEmployees bool   `gorm:"column:hide_costs_from_employees"`
	}
	err := r.db.Table("firm_profiles").
		Select("deal_visibility_mode, hide_costs_from_employees").
		Where("user_id = ? AND deleted_at IS NULL", firmID).
		Limit(1).
		Take(&row).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			// New firm without saved profile yet defaults to open mode, matching migration default.
			return firmPolicy{mode: VisibilityOpen, hideCosts: false}, nil
		}
		return firmPolicy{}, err
	}
	return firmPolicy{
		mode:      normalizeMode(row.DealVisibilityMode),
		hideCosts: row.HideCostsFromEmployees,
	}, nil
}

// collectSubtreeIDs loads the firm's active users once and runs iterative cycle-safe BFS
// over created_by_id edges so arbitrary hierarchy depths resolve in O(V + E).
func (r *Resolver) collectSubtreeIDs(firmID, rootUserID uint) ([]uint, error) {
	var rows []userNode
	if err := r.db.Table("users").
		Select("id, created_by_id").
		Where("firm_id = ? AND deleted_at IS NULL AND LOWER(role) IN ('firm_owner', 'individual', 'manager', 'employee')", firmID).
		Find(&rows).Error; err != nil {
		return nil, err
	}

	children := make(map[uint][]uint, len(rows))
	rootFound := false
	for _, u := range rows {
		if u.ID == rootUserID {
			rootFound = true
		}
		if u.CreatedByID == nil || *u.CreatedByID == 0 || *u.CreatedByID == u.ID {
			continue
		}
		parent := *u.CreatedByID
		children[parent] = append(children[parent], u.ID)
	}
	// Fail closed if the manager is soft-deleted or no longer belongs to firmID.
	if !rootFound {
		return nil, nil
	}

	type queueItem struct {
		id    uint
		depth int
	}
	visited := map[uint]struct{}{rootUserID: {}}
	queue := []queueItem{{id: rootUserID, depth: 0}}
	result := []uint{rootUserID}

	for head := 0; head < len(queue); head++ {
		cur := queue[head]
		if cur.depth >= maxHierarchyDepth {
			continue
		}
		for _, childID := range children[cur.id] {
			if _, seen := visited[childID]; seen {
				continue
			}
			visited[childID] = struct{}{}
			result = append(result, childID)
			queue = append(queue, queueItem{id: childID, depth: cur.depth + 1})
		}
	}
	return result, nil
}
