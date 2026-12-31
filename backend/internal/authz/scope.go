package authz

import (
	"sort"
	"strings"
)

const (
	VisibilityOpen        = "open"
	VisibilityTeamPrivate = "team_private"
)

// AccessScope captures the authenticated caller's effective data visibility within a firm.
// Construct via Resolver.Resolve so fail-closed invariants always hold.
type AccessScope struct {
	FirmID         uint
	UserID         uint
	Role           string
	Mode           string // VisibilityOpen | VisibilityTeamPrivate
	HideCosts      bool
	Unrestricted   bool     // true for super_admin, firm_owner, individual, or firm open mode
	IsSuperAdmin   bool     // true only for platform super_admin
	AllowedUserIDs []uint   // sorted ascending when !Unrestricted; empty means deny all (fail-closed)
	allowedSet     map[uint]struct{}
}

// NewRestrictedScope builds a restricted scope with deduplicated, sorted user IDs and an O(1) lookup set.
func NewRestrictedScope(firmID, userID uint, role, mode string, hideCosts bool, allowed []uint) AccessScope {
	set := make(map[uint]struct{}, len(allowed))
	ids := make([]uint, 0, len(allowed))
	for _, id := range allowed {
		if id == 0 {
			continue
		}
		if _, exists := set[id]; exists {
			continue
		}
		set[id] = struct{}{}
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return AccessScope{
		FirmID:         firmID,
		UserID:         userID,
		Role:           strings.ToLower(strings.TrimSpace(role)),
		Mode:           normalizeMode(mode),
		HideCosts:      hideCosts,
		Unrestricted:   false,
		AllowedUserIDs: ids,
		allowedSet:     set,
	}
}

// SystemScope returns an unrestricted scope intended strictly for background workers/crons.
func SystemScope(firmID uint) AccessScope {
	return AccessScope{
		FirmID:       firmID,
		Role:         "system",
		Mode:         VisibilityOpen,
		Unrestricted: true,
		IsSuperAdmin: firmID == 0,
	}
}

// IsDenied returns true when a non-unrestricted scope has zero permitted user IDs.
func (s AccessScope) IsDenied() bool {
	if s.IsSuperAdmin {
		return false
	}
	if s.FirmID == 0 {
		return true
	}
	if s.Unrestricted {
		return false
	}
	return len(s.AllowedUserIDs) == 0
}

// CanAccessUser checks in O(1) whether data owned by ownerUserID is visible to this caller.
func (s AccessScope) CanAccessUser(ownerUserID uint) bool {
	if s.IsDenied() {
		return false
	}
	if s.Unrestricted || s.IsSuperAdmin {
		return true
	}
	_, ok := s.allowedSet[ownerUserID]
	return ok
}

// CanViewCosts enforces firm-level margin protection for junior employees.
func (s AccessScope) CanViewCosts() bool {
	if s.IsDenied() {
		return false
	}
	if s.Role == "employee" && s.HideCosts {
		return false
	}
	return true
}

// IsOwnerLike returns true for top-level tenant owners or platform super_admin.
func (s AccessScope) IsOwnerLike() bool {
	return s.IsSuperAdmin || s.Role == "firm_owner" || s.Role == "individual"
}

// CanManageTeam returns true for roles allowed to create/manage sub-users and reassign inside scope.
func (s AccessScope) CanManageTeam() bool {
	return s.IsSuperAdmin || s.Role == "firm_owner" || s.Role == "manager"
}

func normalizeMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case VisibilityOpen:
		return VisibilityOpen
	case "", VisibilityTeamPrivate:
		return VisibilityTeamPrivate
	default:
		// Fail closed on unexpected non-empty values rather than widening visibility.
		return VisibilityTeamPrivate
	}
}
