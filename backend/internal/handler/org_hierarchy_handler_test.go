package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"exim-backend/internal/authz"
	"exim-backend/internal/middleware"
	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
)

func TestOrgHierarchyHandler_UpdateUserManager(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupAccessControlTestDB(t)
	resolver := authz.NewResolver(db)
	h := NewOrgHierarchyHandler(db, resolver)

	owner1 := models.User{Name: "Owner 1", Email: "oh1@t.com", Role: "firm_owner", PasswordHash: "x"}
	owner2 := models.User{Name: "Owner 2", Email: "oh2@t.com", Role: "firm_owner", PasswordHash: "x"}
	_ = db.Create(&owner1).Error
	_ = db.Create(&owner2).Error
	f1, f2 := owner1.ID, owner2.ID
	_ = db.Create(&models.FirmProfile{UserID: f1, DealVisibilityMode: authz.VisibilityTeamPrivate}).Error
	_ = db.Create(&models.FirmProfile{UserID: f2, DealVisibilityMode: authz.VisibilityTeamPrivate}).Error

	mgrA := models.User{Name: "Mgr A", Email: "oha@t.com", Role: "manager", FirmID: &f1, CreatedByID: &f1, ManagerID: &f1, PasswordHash: "x"}
	mgrB := models.User{Name: "Mgr B", Email: "ohb@t.com", Role: "manager", FirmID: &f1, CreatedByID: &f1, ManagerID: &f1, PasswordHash: "x"}
	emp1 := models.User{Name: "Emp 1", Email: "ohe1@t.com", Role: "employee", FirmID: &f1, CreatedByID: &f1, ManagerID: &mgrA.ID, PasswordHash: "x"}
	empF2 := models.User{Name: "Emp F2", Email: "ohe2@t.com", Role: "employee", FirmID: &f2, CreatedByID: &f2, ManagerID: &f2, PasswordHash: "x"}
	_ = db.Create(&mgrA).Error
	_ = db.Create(&mgrB).Error
	_ = db.Create(&emp1).Error
	_ = db.Create(&empF2).Error

	makeRouter := func(uid, firm uint, role string) *gin.Engine {
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("user_id", uid)
			if firm > 0 {
				c.Set("firm_id", firm)
			}
			c.Set("role", role)
			c.Next()
		}, middleware.AccessScopeMiddleware(resolver))
		r.PUT("/api/users/:id/manager", middleware.RequireRole("firm_owner", "super_admin"), h.UpdateUserManager)
		return r
	}

	doPut := func(r *gin.Engine, targetID uint, mgrID *uint) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]any{"manager_id": mgrID})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/users/%d/manager", targetID), bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		return w
	}

	rOwner := makeRouter(owner1.ID, 0, "firm_owner")
	rMgrA := makeRouter(mgrA.ID, f1, "manager")

	// Prime cache: mgrA sees emp1, mgrB does not.
	sA, _ := resolver.Resolve(f1, mgrA.ID, "manager")
	sB, _ := resolver.Resolve(f1, mgrB.ID, "manager")
	if !sA.CanAccessUser(emp1.ID) || sB.CanAccessUser(emp1.ID) {
		t.Fatalf("unexpected initial scopes: sA=%+v sB=%+v", sA, sB)
	}

	// Manager cannot change reporting lines (403)
	if code := doPut(rMgrA, emp1.ID, &mgrB.ID).Code; code != http.StatusForbidden {
		t.Fatalf("manager update expected 403, got %d", code)
	}
	// Cross-tenant target rejected (404)
	if code := doPut(rOwner, empF2.ID, &mgrA.ID).Code; code != http.StatusNotFound {
		t.Fatalf("cross-tenant target expected 404, got %d", code)
	}
	// Self-loop rejected (400)
	if code := doPut(rOwner, mgrA.ID, &mgrA.ID).Code; code != http.StatusBadRequest {
		t.Fatalf("self-loop expected 400, got %d", code)
	}
	// Cross-tenant manager rejected (400)
	if code := doPut(rOwner, emp1.ID, &owner2.ID).Code; code != http.StatusBadRequest {
		t.Fatalf("cross-tenant manager expected 400, got %d", code)
	}
	// Owner reassigns emp1 from mgrA -> mgrB (200) and invalidates cache immediately
	wOK := doPut(rOwner, emp1.ID, &mgrB.ID)
	if wOK.Code != http.StatusOK {
		t.Fatalf("expected 200 reassigning emp1->mgrB, got %d: %s", wOK.Code, wOK.Body.String())
	}
	sAAfter, _ := resolver.Resolve(f1, mgrA.ID, "manager")
	sBAfter, _ := resolver.Resolve(f1, mgrB.ID, "manager")
	if sAAfter.CanAccessUser(emp1.ID) || !sBAfter.CanAccessUser(emp1.ID) {
		t.Fatalf("expected immediate cache invalidation after manager swap: sA=%+v sB=%+v", sAAfter, sBAfter)
	}
}

func TestArchiveNotification_FailsClosedWithoutFirmProfile(t *testing.T) {
	db := setupAccessControlTestDB(t)
	owner := models.User{Name: "Owner", Email: "archo@t.com", Role: "firm_owner", PasswordHash: "x"}
	_ = db.Create(&owner).Error
	f1 := owner.ID
	// Intentionally NO firm_profiles row: must fail closed as team_private!
	mgrA := models.User{Name: "Mgr A", Email: "archa@t.com", Role: "manager", FirmID: &f1, CreatedByID: &f1, ManagerID: &f1, PasswordHash: "x"}
	mgrB := models.User{Name: "Mgr B", Email: "archb@t.com", Role: "manager", FirmID: &f1, CreatedByID: &f1, ManagerID: &f1, PasswordHash: "x"}
	_ = db.Create(&mgrA).Error
	_ = db.Create(&mgrB).Error
	// Created by Owner, reports to Mgr A.
	emp := models.User{Name: "Emp", Email: "arche@t.com", Role: "employee", FirmID: &f1, CreatedByID: &f1, ManagerID: &mgrA.ID, PasswordHash: "x"}
	_ = db.Create(&emp).Error

	leadSvc := service.NewLeadService(repository.NewLeadRepository(db), repository.NewFirmRepository(db), nil, nil, nil, nil, nil, nil, nil)
	lh := NewLeadHandler(leadSvc)
	lh.notifyArchiveAction(f1, emp.ID, emp.Name, "employee", "Deal", "Test Deal", "Duplicate", nil, nil)

	var ownerNotif, mgrANotif, mgrBNotif int64
	db.Model(&models.Notification{}).Where("user_id = ? AND type = 'item_archived'", owner.ID).Count(&ownerNotif)
	db.Model(&models.Notification{}).Where("user_id = ? AND type = 'item_archived'", mgrA.ID).Count(&mgrANotif)
	db.Model(&models.Notification{}).Where("user_id = ? AND type = 'item_archived'", mgrB.ID).Count(&mgrBNotif)
	if ownerNotif != 1 || mgrANotif != 1 || mgrBNotif != 0 {
		t.Fatalf("expected fail-closed archive notification (owner=1 mgrA=1 mgrB=0), got owner=%d mgrA=%d mgrB=%d", ownerNotif, mgrANotif, mgrBNotif)
	}
}

func TestReassignAndDeactivate_IndirectSubordinateNoCycle(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupAccessControlTestDB(t)
	resolver := authz.NewResolver(db)
	h := NewOwnershipHandler(db, resolver, nil)

	owner := models.User{Name: "Owner", Email: "ind_o@t.com", Role: "firm_owner", PasswordHash: "x"}
	_ = db.Create(&owner).Error
	f1 := owner.ID
	_ = db.Create(&models.FirmProfile{UserID: f1, DealVisibilityMode: authz.VisibilityTeamPrivate}).Error

	// Tree: owner -> mgrOld -> emp1 -> emp2 (depth-2 indirect subordinate)
	mgrOld := models.User{Name: "Mgr Old", Email: "ind_m@t.com", Role: "manager", FirmID: &f1, ManagerID: &f1, PasswordHash: "x"}
	_ = db.Create(&mgrOld).Error
	emp1 := models.User{Name: "Emp 1", Email: "ind_e1@t.com", Role: "employee", FirmID: &f1, ManagerID: &mgrOld.ID, PasswordHash: "x"}
	_ = db.Create(&emp1).Error
	emp2 := models.User{Name: "Emp 2", Email: "ind_e2@t.com", Role: "employee", FirmID: &f1, ManagerID: &emp1.ID, PasswordHash: "x"}
	_ = db.Create(&emp2).Error

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", owner.ID)
		c.Set("role", "firm_owner")
		c.Next()
	}, middleware.AccessScopeMiddleware(resolver))
	r.POST("/api/users/:id/reassign-and-deactivate", h.ReassignAndDeactivate)

	body, _ := json.Marshal(map[string]any{"target_user_id": emp2.ID})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/users/%d/reassign-and-deactivate", mgrOld.ID), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 deactivating mgrOld -> emp2, got %d: %s", w.Code, w.Body.String())
	}

	var got1, got2 models.User
	_ = db.First(&got1, emp1.ID).Error
	_ = db.First(&got2, emp2.ID).Error
	if got2.ManagerID == nil || *got2.ManagerID != f1 {
		t.Fatalf("expected indirect subordinate emp2 promoted to owner (%d), got %+v", f1, got2.ManagerID)
	}
	if got1.ManagerID == nil || *got1.ManagerID != emp2.ID {
		t.Fatalf("expected direct report emp1 re-parented to emp2 (%d), got %+v", emp2.ID, got1.ManagerID)
	}
}
