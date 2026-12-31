package service

import (
	"errors"
	"fmt"
	"strings"

	"exim-backend/internal/models"

	"gorm.io/gorm"
)

const orgHierarchyAdvisoryLockNamespace int64 = 730053

var (
	ErrOrgUserNotFound      = errors.New("user not found in this firm")
	ErrOrgManagerNotFound   = errors.New("manager not found in this firm")
	ErrOrgInvalidTargetRole = errors.New("only managers or employees can be assigned a reporting manager")
	ErrOrgInvalidMgrRole    = errors.New("reporting manager must be a firm owner or manager")
	ErrOrgSelfLoop          = errors.New("a user cannot report to themselves")
	ErrOrgCycleDetected     = errors.New("cannot assign manager: this would create a circular reporting loop")
)

// OrgNode is a compact graph vertex loaded in one O(V) query for cycle-safe hierarchy validation.
type OrgNode struct {
	ID        uint
	FirmID    *uint
	Name      string
	Role      string
	ManagerID *uint
}

// ManagerChangeResult summarizes an updated reporting line for API responses and audit logs.
type ManagerChangeResult struct {
	UserID            uint   `json:"user_id"`
	UserName          string `json:"user_name"`
	PreviousManagerID *uint  `json:"previous_manager_id,omitempty"`
	ManagerID         *uint  `json:"manager_id,omitempty"`
	ManagerName       string `json:"manager_name,omitempty"`
}

// OrgHierarchyService manages explicit, cycle-free, race-safe reporting lines (users.manager_id).
type OrgHierarchyService struct {
	db *gorm.DB
}

func NewOrgHierarchyService(db *gorm.DB) *OrgHierarchyService {
	return &OrgHierarchyService{db: db}
}

// LoadFirmOrgMap fetches all active firm members (including the firm owner) in ONE indexed query.
func LoadFirmOrgMap(tx *gorm.DB, firmID uint) (map[uint]OrgNode, error) {
	var rows []struct {
		ID        uint   `gorm:"column:id"`
		FirmID    *uint  `gorm:"column:firm_id"`
		Name      string `gorm:"column:name"`
		Role      string `gorm:"column:role"`
		ManagerID *uint  `gorm:"column:manager_id"`
	}
	if err := tx.Table("users").
		Select("id, firm_id, name, role, manager_id").
		Where("(id = ? OR firm_id = ?) AND deleted_at IS NULL", firmID, firmID).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	orgMap := make(map[uint]OrgNode, len(rows))
	for _, r := range rows {
		orgMap[r.ID] = OrgNode{
			ID:        r.ID,
			FirmID:    r.FirmID,
			Name:      r.Name,
			Role:      strings.ToLower(strings.TrimSpace(r.Role)),
			ManagerID: r.ManagerID,
		}
	}
	return orgMap, nil
}

// ValidateManagerAssignment checks tenant membership, role rules, self-loops, and cycles in O(depth) RAM.
func ValidateManagerAssignment(orgMap map[uint]OrgNode, firmID, targetUserID uint, newManagerID *uint) (OrgNode, *OrgNode, error) {
	target, ok := orgMap[targetUserID]
	if !ok {
		return OrgNode{}, nil, ErrOrgUserNotFound
	}
	// Firm owners never sit under a sub-user; cross-tenant rows won't exist in orgMap.
	if target.ID == firmID || (target.Role != "employee" && target.Role != "manager") {
		return OrgNode{}, nil, ErrOrgInvalidTargetRole
	}
	if target.FirmID == nil || *target.FirmID != firmID {
		return OrgNode{}, nil, ErrOrgUserNotFound
	}

	if newManagerID == nil || *newManagerID == 0 {
		return target, nil, nil
	}
	mgrID := *newManagerID
	if mgrID == targetUserID {
		return OrgNode{}, nil, ErrOrgSelfLoop
	}
	mgr, ok := orgMap[mgrID]
	if !ok {
		return OrgNode{}, nil, ErrOrgManagerNotFound
	}
	isFirmOwner := mgr.ID == firmID && (mgr.Role == "firm_owner" || mgr.Role == "individual")
	isSameFirmMgr := mgr.Role == "manager" && mgr.FirmID != nil && *mgr.FirmID == firmID
	if !isFirmOwner && !isSameFirmMgr {
		return OrgNode{}, nil, ErrOrgInvalidMgrRole
	}

	// Ancestor walk with visited set: catches A->B->A, A->B->C->A, and terminates on pre-existing corrupt cycles.
	visited := map[uint]struct{}{targetUserID: {}}
	cur := mgrID
	for {
		if _, seen := visited[cur]; seen {
			return OrgNode{}, nil, ErrOrgCycleDetected
		}
		visited[cur] = struct{}{}
		node, exists := orgMap[cur]
		if !exists || node.ManagerID == nil || *node.ManagerID == 0 {
			break
		}
		cur = *node.ManagerID
	}
	return target, &mgr, nil
}

// AcquireFirmOrgLock serializes reporting-line mutations per firm on PostgreSQL using a
// namespaced two-key advisory transaction lock (zero cross-feature contention).
func AcquireFirmOrgLock(tx *gorm.DB, firmID uint) error {
	if tx == nil || tx.Dialector.Name() != "postgres" {
		return nil
	}
	if err := tx.Exec("SELECT pg_advisory_xact_lock(?, ?)", orgHierarchyAdvisoryLockNamespace, int64(firmID)).Error; err != nil {
		return fmt.Errorf("lock org hierarchy: %w", err)
	}
	return nil
}

// IsDescendantInOrgMap reports whether candidateID sits anywhere below ancestorID in orgMap.
// Uses a visited set so pre-existing corrupt cycles still terminate in O(depth).
func IsDescendantInOrgMap(orgMap map[uint]OrgNode, ancestorID, candidateID uint) bool {
	if ancestorID == 0 || candidateID == 0 || ancestorID == candidateID {
		return false
	}
	visited := make(map[uint]struct{}, 8)
	cur := candidateID
	for {
		if _, seen := visited[cur]; seen {
			return false
		}
		visited[cur] = struct{}{}
		node, ok := orgMap[cur]
		if !ok || node.ManagerID == nil || *node.ManagerID == 0 {
			return false
		}
		if *node.ManagerID == ancestorID {
			return true
		}
		cur = *node.ManagerID
	}
}

// SetUserManager atomically updates users.manager_id under a namespaced firm advisory lock so
// concurrent reassignments can never race to form a cycle.
func (s *OrgHierarchyService) SetUserManager(firmID, targetUserID uint, newManagerID *uint) (*ManagerChangeResult, error) {
	if s.db == nil || firmID == 0 {
		return nil, errors.New("invalid firm context")
	}
	var out *ManagerChangeResult
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := AcquireFirmOrgLock(tx, firmID); err != nil {
			return err
		}
		orgMap, err := LoadFirmOrgMap(tx, firmID)
		if err != nil {
			return err
		}
		target, mgr, err := ValidateManagerAssignment(orgMap, firmID, targetUserID, newManagerID)
		if err != nil {
			return err
		}
		var savedMgrID *uint
		mgrName := ""
		if mgr != nil {
			id := mgr.ID
			savedMgrID = &id
			mgrName = mgr.Name
		}
		if err := tx.Model(&models.User{}).
			Where("id = ? AND firm_id = ? AND deleted_at IS NULL", targetUserID, firmID).
			Update("manager_id", savedMgrID).Error; err != nil {
			return err
		}
		out = &ManagerChangeResult{
			UserID:            target.ID,
			UserName:          target.Name,
			PreviousManagerID: target.ManagerID,
			ManagerID:         savedMgrID,
			ManagerName:       mgrName,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
