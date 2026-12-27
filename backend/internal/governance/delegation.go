package governance

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"gorm.io/gorm"
)

const MaxDelegationDepth = 8

var (
	ErrDelegationCycle   = errors.New("delegation creates a cycle")
	ErrDelegationDepth   = errors.New("delegation chain exceeds maximum depth")
	ErrInvalidDelegate   = errors.New("delegate must be an active member of the same firm")
	ErrDelegateCannotChk = errors.New("delegate lacks approval capability")
)

type delegateNode struct {
	ID              uint       `gorm:"column:id"`
	Role            string     `gorm:"column:role"`
	Desk            string     `gorm:"column:desk"`
	PermissionsJSON []byte     `gorm:"column:permissions_json"`
	DelegateUserID  *uint      `gorm:"column:delegate_user_id"`
	OOOUntil        *time.Time `gorm:"column:ooo_until"`
}

func loadFirmUsersMap(db *gorm.DB, firmID uint) (map[uint]delegateNode, error) {
	var rows []delegateNode
	if err := db.Table("users").
		Select("id, role, desk, permissions_json, delegate_user_id, ooo_until").
		Where("deleted_at IS NULL AND (id = ? OR firm_id = ?) AND LOWER(role) IN ('firm_owner', 'individual', 'manager', 'employee')", firmID, firmID).
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	m := make(map[uint]delegateNode, len(rows))
	for _, r := range rows {
		m[r.ID] = r
	}
	return m, nil
}

// ValidateDelegationEdge checks iteratively (O(V+E), zero recursion) that setting
// userID -> delegateID does not create a cycle, exceed MaxDelegationDepth, or point
// to an invalid/cross-firm/incapable user.
func ValidateDelegationEdge(db *gorm.DB, firmID, userID, delegateID uint) error {
	if delegateID == 0 {
		return nil // Clearing delegate is always allowed.
	}
	if userID == delegateID {
		return fmt.Errorf("%w: cannot delegate to yourself", ErrDelegationCycle)
	}
	nodes, err := loadFirmUsersMap(db, firmID)
	if err != nil {
		return err
	}
	if _, ok := nodes[userID]; !ok {
		return ErrInvalidDelegate
	}
	target, ok := nodes[delegateID]
	if !ok {
		return ErrInvalidDelegate
	}
	targetCaps := ResolveCapabilities(target.Role, target.Desk, target.PermissionsJSON)
	if !HasCapability(targetCaps, CapApprovalsDecide) {
		return ErrDelegateCannotChk
	}

	// Iterative cycle & depth walk starting from the proposed edge userID -> delegateID.
	visited := map[uint]struct{}{
		userID: {},
	}
	cur := delegateID
	for depth := 1; depth <= MaxDelegationDepth; depth++ {
		if _, seen := visited[cur]; seen {
			return ErrDelegationCycle
		}
		visited[cur] = struct{}{}
		node, exists := nodes[cur]
		if !exists || node.DelegateUserID == nil || *node.DelegateUserID == 0 {
			return nil
		}
		if depth == MaxDelegationDepth {
			return ErrDelegationDepth
		}
		cur = *node.DelegateUserID
	}
	return ErrDelegationDepth
}

// SetOOODelegate atomically validates and updates a user's OOO backup delegate settings.
func SetOOODelegate(db *gorm.DB, firmID, userID uint, delegateID *uint, oooUntil *time.Time) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var did uint
		if delegateID != nil {
			did = *delegateID
		}
		if did > 0 {
			if err := ValidateDelegationEdge(tx, firmID, userID, did); err != nil {
				return err
			}
		}
		updates := map[string]interface{}{
			"delegate_user_id": delegateID,
			"ooo_until":        oooUntil,
			"updated_at":       time.Now().UTC(),
		}
		if did == 0 {
			updates["delegate_user_id"] = nil
		}
		res := tx.Table("users").
			Where("id = ? AND deleted_at IS NULL AND (id = ? OR firm_id = ?)", userID, firmID, firmID).
			Updates(updates)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrInvalidDelegate
		}
		return nil
	})
}

// ResolveEffectiveChecker follows active OOO delegation (ooo_until > now) iteratively while
// skipping makerID and any user inside touchedBy. Returns (checkerID, delegatedFromID).
// Falls back to firmID (Firm Owner) if no non-maker delegate is available.
func ResolveEffectiveChecker(db *gorm.DB, firmID, preferredCheckerID, makerID uint, touchedBy map[uint]struct{}, now time.Time) (uint, *uint) {
	nodes, err := loadFirmUsersMap(db, firmID)
	if err != nil {
		return 0, nil
	}

	isEligible := func(uid uint) bool {
		if uid == 0 || uid == makerID {
			return false
		}
		if _, touched := touchedBy[uid]; touched {
			return false
		}
		n, ok := nodes[uid]
		if !ok {
			return false
		}
		return HasCapability(ResolveCapabilities(n.Role, n.Desk, n.PermissionsJSON), CapApprovalsDecide)
	}

	cur := preferredCheckerID
	if cur == 0 {
		cur = firmID
	}

	var delegatedFrom *uint
	visited := make(map[uint]struct{}, MaxDelegationDepth)

	for step := 0; step < MaxDelegationDepth && cur > 0; step++ {
		if _, seen := visited[cur]; seen {
			break
		}
		visited[cur] = struct{}{}
		node, ok := nodes[cur]
		if !ok {
			break
		}
		isOOO := node.OOOUntil != nil && node.OOOUntil.After(now)
		if !isOOO {
			if isEligible(cur) {
				return cur, delegatedFrom
			}
			break
		}
		if node.DelegateUserID == nil || *node.DelegateUserID == 0 {
			break
		}
		if delegatedFrom == nil {
			orig := cur
			delegatedFrom = &orig
		}
		cur = *node.DelegateUserID
	}

	// Fallback: Firm Owner if eligible (never self-approve).
	if isEligible(firmID) {
		return firmID, delegatedFrom
	}
	// Secondary fallback: lowest-ID eligible active Checker for deterministic routing.
	ids := make([]uint, 0, len(nodes))
	for id := range nodes {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		if isEligible(id) {
			return id, delegatedFrom
		}
	}
	return 0, nil
}
