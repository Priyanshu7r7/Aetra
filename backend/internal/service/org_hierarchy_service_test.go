package service

import (
	"errors"
	"testing"

	"exim-backend/internal/authz"
	"exim-backend/internal/models"
	"exim-backend/internal/repository"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestOrgHierarchy_TeamPrivateDefaultCycleSafetyAndReassign(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.User{}, &models.FirmProfile{}, &models.Plan{}, &models.FirmSubscription{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	// 1. Brand-new firm without FirmProfile row MUST default to team_private (never open).
	owner := models.User{Name: "Owner", Email: "o@org.test", Role: "firm_owner"}
	db.Create(&owner)
	resolver := authz.NewResolver(db)
	mgr1 := models.User{Name: "Mgr1", Email: "m1@org.test", Role: "manager", FirmID: &owner.ID, CreatedByID: &owner.ID, ManagerID: &owner.ID}
	mgr2 := models.User{Name: "Mgr2", Email: "m2@org.test", Role: "manager", FirmID: &owner.ID, CreatedByID: &owner.ID, ManagerID: &owner.ID}
	db.Create(&mgr1)
	db.Create(&mgr2)

	// Employee created by Owner (created_by_id = owner) BUT assigned to mgr1 (manager_id = mgr1).
	emp := models.User{Name: "Ravi", Email: "ravi@org.test", Role: "employee", FirmID: &owner.ID, CreatedByID: &owner.ID, ManagerID: &mgr1.ID}
	db.Create(&emp)

	// Unrelated second firm owner/manager for cross-tenant test.
	otherOwner := models.User{Name: "Other", Email: "x@org.test", Role: "firm_owner"}
	db.Create(&otherOwner)
	otherMgr := models.User{Name: "OtherMgr", Email: "xm@org.test", Role: "manager", FirmID: &otherOwner.ID, ManagerID: &otherOwner.ID}
	db.Create(&otherMgr)

	s1, err := resolver.Resolve(owner.ID, mgr1.ID, "manager")
	if err != nil {
		t.Fatalf("resolve mgr1: %v", err)
	}
	if s1.Mode != authz.VisibilityTeamPrivate || s1.Unrestricted {
		t.Fatalf("expected new firm without profile to default to team_private, got mode=%s unrestricted=%v", s1.Mode, s1.Unrestricted)
	}
	if !s1.CanAccessUser(emp.ID) || s1.CanAccessUser(mgr2.ID) {
		t.Fatalf("expected mgr1 to see Ravi (via manager_id) and NOT mgr2, allowed=%v", s1.AllowedUserIDs)
	}

	s2, _ := resolver.Resolve(owner.ID, mgr2.ID, "manager")
	if s2.CanAccessUser(emp.ID) {
		t.Fatalf("mgr2 must NOT see Ravi")
	}

	svc := NewOrgHierarchyService(db)

	// 2. Self-loop rejected.
	if _, err := svc.SetUserManager(owner.ID, mgr1.ID, &mgr1.ID); !errors.Is(err, ErrOrgSelfLoop) {
		t.Fatalf("expected ErrOrgSelfLoop, got %v", err)
	}

	// 3. Employee cannot be assigned as a manager.
	if _, err := svc.SetUserManager(owner.ID, mgr2.ID, &emp.ID); !errors.Is(err, ErrOrgInvalidMgrRole) {
		t.Fatalf("expected ErrOrgInvalidMgrRole, got %v", err)
	}

	// 4. Cross-tenant manager rejected.
	if _, err := svc.SetUserManager(owner.ID, emp.ID, &otherMgr.ID); !errors.Is(err, ErrOrgManagerNotFound) {
		t.Fatalf("expected ErrOrgManagerNotFound for cross-firm manager, got %v", err)
	}

	// 5. Reassign mgr2 under mgr1, then try cycle mgr1 -> mgr2 -> mgr1.
	if _, err := svc.SetUserManager(owner.ID, mgr2.ID, &mgr1.ID); err != nil {
		t.Fatalf("move mgr2 under mgr1: %v", err)
	}
	if _, err := svc.SetUserManager(owner.ID, mgr1.ID, &mgr2.ID); !errors.Is(err, ErrOrgCycleDetected) {
		t.Fatalf("expected ErrOrgCycleDetected, got %v", err)
	}

	// 6. Reassign Ravi from mgr1 -> mgr2 and invalidate cache: mgr2 gains access, mgr1 loses it immediately.
	if _, err := svc.SetUserManager(owner.ID, emp.ID, &mgr2.ID); err != nil {
		t.Fatalf("move ravi to mgr2: %v", err)
	}
	if _, err := svc.SetUserManager(owner.ID, mgr2.ID, &owner.ID); err != nil {
		t.Fatalf("move mgr2 back under owner: %v", err)
	}
	resolver.InvalidateFirm(owner.ID)

	s1After, _ := resolver.Resolve(owner.ID, mgr1.ID, "manager")
	s2After, _ := resolver.Resolve(owner.ID, mgr2.ID, "manager")
	if s1After.CanAccessUser(emp.ID) {
		t.Fatalf("mgr1 must immediately lose access to Ravi after reassignment")
	}
	if !s2After.CanAccessUser(emp.ID) {
		t.Fatalf("mgr2 must immediately gain access to Ravi after reassignment")
	}

	// 7. Setting manager_id = nil hides Ravi from BOTH managers (Owner-only).
	if _, err := svc.SetUserManager(owner.ID, emp.ID, nil); err != nil {
		t.Fatalf("unassign manager: %v", err)
	}
	resolver.InvalidateFirm(owner.ID)
	s2Nil, _ := resolver.Resolve(owner.ID, mgr2.ID, "manager")
	if s2Nil.CanAccessUser(emp.ID) {
		t.Fatalf("mgr2 must NOT see Ravi after manager_id cleared to nil")
	}

	// 8. 3-node cycle check: mgr1 -> mgr2 -> mgr3 -> mgr1 MUST fail with ErrOrgCycleDetected.
	mgr3 := models.User{Name: "Mgr3", Email: "m3@org.test", Role: "manager", FirmID: &owner.ID, CreatedByID: &owner.ID, ManagerID: &owner.ID}
	db.Create(&mgr3)
	if _, err := svc.SetUserManager(owner.ID, mgr2.ID, &mgr1.ID); err != nil {
		t.Fatalf("move mgr2 under mgr1: %v", err)
	}
	if _, err := svc.SetUserManager(owner.ID, mgr3.ID, &mgr2.ID); err != nil {
		t.Fatalf("move mgr3 under mgr2: %v", err)
	}
	if _, err := svc.SetUserManager(owner.ID, mgr1.ID, &mgr3.ID); !errors.Is(err, ErrOrgCycleDetected) {
		t.Fatalf("expected ErrOrgCycleDetected for 3-node cycle, got %v", err)
	}

	// 9. Atomic CreateSubUserWithManager + GetTeam excludes buyers.
	plan := models.Plan{Code: "team_20", Name: "Team 20", MaxSeats: 20, IsActive: true}
	db.Create(&plan)
	db.Create(&models.FirmSubscription{FirmID: owner.ID, PlanID: plan.ID, Status: "active"})
	buyer := models.User{Name: "Buyer", Email: "b@org.test", Role: "buyer", FirmID: &owner.ID, ManagerID: &mgr1.ID}
	db.Create(&buyer)
	authSvc := NewAuthService(repository.NewUserRepository(db), nil, "test-secret")
	createdEmp, err := authSvc.CreateSubUserWithManager(&owner, "OwnerCreatedEmp", "oce@org.test", "secret123", &mgr1.ID)
	if err != nil {
		t.Fatalf("CreateSubUserWithManager: %v", err)
	}
	if createdEmp.Role != "employee" || createdEmp.ManagerID == nil || *createdEmp.ManagerID != mgr1.ID {
		t.Fatalf("expected atomic role=employee manager_id=%d, got role=%s manager_id=%+v", mgr1.ID, createdEmp.Role, createdEmp.ManagerID)
	}
	teamMgr1, err := authSvc.GetTeam(mgr1.ID)
	if err != nil {
		t.Fatalf("GetTeam mgr1: %v", err)
	}
	for _, m := range teamMgr1 {
		if m.Role == "buyer" {
			t.Fatalf("GetTeam must exclude buyers, got %+v", m)
		}
	}
	teamOwner, err := authSvc.GetTeam(owner.ID)
	if err != nil {
		t.Fatalf("GetTeam owner: %v", err)
	}
	for _, m := range teamOwner {
		if m.Role == "buyer" {
			t.Fatalf("GetTeam(owner) must exclude buyers, got %+v", m)
		}
	}
}
