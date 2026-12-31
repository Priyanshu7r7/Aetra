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
	"exim-backend/internal/service"
	"exim-backend/internal/service/ledger"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupAccessControlTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(
		&models.User{},
		&models.FirmProfile{},
		&models.Lead{},
		&models.LeadProduct{},
		&models.DealCosts{},
		&models.DealActivity{},
		&models.Notification{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

func TestAccessControl_PolicyAndReassignment(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupAccessControlTestDB(t)
	resolver := authz.NewResolver(db)
	h := NewAccessControlHandler(db, resolver)

	owner := models.User{Name: "Owner", Email: "o@t.com", Role: "firm_owner", PasswordHash: "x"}
	_ = db.Create(&owner).Error
	f1 := owner.ID
	mgrA := models.User{Name: "Mgr A", Email: "ma@t.com", Role: "manager", FirmID: &f1, CreatedByID: &f1, ManagerID: &f1, PasswordHash: "x"}
	mgrB := models.User{Name: "Mgr B", Email: "mb@t.com", Role: "manager", FirmID: &f1, CreatedByID: &f1, ManagerID: &f1, PasswordHash: "x"}
	_ = db.Create(&mgrA).Error
	_ = db.Create(&mgrB).Error
	empA1 := models.User{Name: "Emp A1", Email: "ea1@t.com", Role: "employee", FirmID: &f1, CreatedByID: &mgrA.ID, ManagerID: &mgrA.ID, PasswordHash: "x"}
	empB1 := models.User{Name: "Emp B1", Email: "eb1@t.com", Role: "employee", FirmID: &f1, CreatedByID: &mgrB.ID, ManagerID: &mgrB.ID, PasswordHash: "x"}
	buyer := models.User{Name: "Buyer", Email: "buyer@t.com", Role: "buyer", FirmID: &f1, PasswordHash: "x"}
	_ = db.Create(&empA1).Error
	_ = db.Create(&empB1).Error
	_ = db.Create(&buyer).Error

	lead := models.Lead{FirmID: f1, UserID: mgrA.ID, ContactName: "Buyer Co", MobileNo: "1", CurrentPlatform: "Email"}
	_ = db.Create(&lead).Error
	deal := models.LeadProduct{LeadID: lead.ID, DealNumber: 1, OwnerUserID: &mgrA.ID, ProductName: "Rice"}
	_ = db.Create(&deal).Error

	// Seed an initial hash-chained event before reassignment to prove VerifyChain stays valid!
	ledgerSvc := service.NewDealLedgerService(db)
	if _, err := ledgerSvc.AppendEvent(service.AppendLedgerEventInput{
		ProductID:    deal.ID,
		StageID:      1,
		EventClass:   models.EventClassMilestone,
		Platform:     "System",
		ActivityType: "Stage",
		Summary:      "Deal created.",
		Actor:        ledger.ActorContext{UserID: mgrA.ID, Name: mgrA.Name, Role: "manager"},
	}); err != nil {
		t.Fatalf("seed ledger event: %v", err)
	}

	makeRouter := func(uid uint, role string) *gin.Engine {
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("user_id", uid)
			if role != "firm_owner" {
				c.Set("firm_id", f1)
			}
			c.Set("role", role)
			c.Next()
		}, middleware.AccessScopeMiddleware(resolver), middleware.RequireEntityOwnership(db))
		r.GET("/api/firm/access-policy", h.GetAccessPolicy)
		r.PUT("/api/firm/access-policy", h.UpdateAccessPolicy)
		r.GET("/api/leads/products/:id/assignable-owners", h.GetAssignableOwners)
		r.PUT("/api/leads/products/:id/owner", h.ReassignDealOwner)
		return r
	}

	doJSON := func(r *gin.Engine, method, path string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		return w
	}

	rOwner := makeRouter(owner.ID, "firm_owner")
	rMgrA := makeRouter(mgrA.ID, "manager")
	rEmpA := makeRouter(empA1.ID, "employee")

	// 1. Missing FirmProfile defaults securely to team_private; flipping open -> team_private MUST invalidate immediately!
	sBefore, _ := resolver.Resolve(f1, mgrA.ID, "manager")
	if sBefore.Unrestricted {
		t.Fatalf("expected initial secure-by-default team_private mode")
	}
	if w := doJSON(rOwner, "PUT", "/api/firm/access-policy", map[string]any{
		"deal_visibility_mode":      "open",
		"hide_costs_from_employees": true,
	}); w.Code != http.StatusOK {
		t.Fatalf("owner policy open update expected 200, got %d: %s", w.Code, w.Body.String())
	}
	sOpen, _ := resolver.Resolve(f1, mgrA.ID, "manager")
	if !sOpen.Unrestricted {
		t.Fatalf("expected immediate open mode after policy save, got %+v", sOpen)
	}
	if w := doJSON(rOwner, "PUT", "/api/firm/access-policy", map[string]any{
		"deal_visibility_mode":      "team_private",
		"hide_costs_from_employees": true,
	}); w.Code != http.StatusOK {
		t.Fatalf("owner policy update expected 200, got %d: %s", w.Code, w.Body.String())
	}
	sAfter, _ := resolver.Resolve(f1, mgrA.ID, "manager")
	if sAfter.Unrestricted || !sAfter.HideCosts {
		t.Fatalf("expected immediate team_private + hideCosts after policy save, got %+v", sAfter)
	}

	// 2. Invalid mode rejected (400); manager/employee rejected (403)
	if w := doJSON(rOwner, "PUT", "/api/firm/access-policy", map[string]any{"deal_visibility_mode": "bogus"}); w.Code != http.StatusBadRequest {
		t.Fatalf("invalid mode expected 400, got %d", w.Code)
	}
	if w := doJSON(rMgrA, "PUT", "/api/firm/access-policy", map[string]any{"deal_visibility_mode": "open"}); w.Code != http.StatusForbidden {
		t.Fatalf("manager policy update expected 403, got %d", w.Code)
	}
	if w := doJSON(rEmpA, "PUT", "/api/firm/access-policy", map[string]any{"deal_visibility_mode": "open"}); w.Code != http.StatusForbidden {
		t.Fatalf("employee policy update expected 403, got %d", w.Code)
	}

	// 3. Assignable owners for mgrA include ONLY {mgrA, empA1} (NOT empB1, mgrB, or buyer)
	wList := doJSON(rMgrA, "GET", fmt.Sprintf("/api/leads/products/%d/assignable-owners", deal.ID), nil)
	if wList.Code != http.StatusOK {
		t.Fatalf("assignable owners expected 200, got %d: %s", wList.Code, wList.Body.String())
	}
	var listRes struct {
		Owners []assignableOwnerDTO `json:"owners"`
	}
	_ = json.Unmarshal(wList.Body.Bytes(), &listRes)
	if len(listRes.Owners) != 2 {
		t.Fatalf("expected 2 assignable owners for mgrA, got %+v", listRes.Owners)
	}

	// 4. Reassign guards: mgrA->empB1 (403), owner->buyer (403), empA->empA1 (403), mgrA->empA1 (200 + audit + notif)
	if w := doJSON(rMgrA, "PUT", fmt.Sprintf("/api/leads/products/%d/owner", deal.ID), map[string]any{"owner_user_id": empB1.ID}); w.Code != http.StatusForbidden {
		t.Fatalf("mgrA->empB1 expected 403, got %d", w.Code)
	}
	if w := doJSON(rOwner, "PUT", fmt.Sprintf("/api/leads/products/%d/owner", deal.ID), map[string]any{"owner_user_id": buyer.ID}); w.Code != http.StatusForbidden {
		t.Fatalf("owner->buyer expected 403, got %d", w.Code)
	}
	if w := doJSON(rEmpA, "PUT", fmt.Sprintf("/api/leads/products/%d/owner", deal.ID), map[string]any{"owner_user_id": empA1.ID}); w.Code != http.StatusForbidden && w.Code != http.StatusNotFound {
		t.Fatalf("empA reassign expected 403/404, got %d", w.Code)
	}
	if w := doJSON(rMgrA, "PUT", fmt.Sprintf("/api/leads/products/%d/owner", deal.ID), map[string]any{"owner_user_id": empA1.ID, "reason": "Handoff"}); w.Code != http.StatusOK {
		t.Fatalf("mgrA->empA1 expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var updatedDeal models.LeadProduct
	_ = db.First(&updatedDeal, deal.ID).Error
	if updatedDeal.OwnerUserID == nil || *updatedDeal.OwnerUserID != empA1.ID {
		t.Fatalf("expected deal owner updated to %d, got %+v", empA1.ID, updatedDeal.OwnerUserID)
	}
	var events []models.DealActivity
	if err := db.Where("product_id = ?", deal.ID).Order("seq_no ASC").Find(&events).Error; err != nil {
		t.Fatalf("load ledger events: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 chained ledger events, got %d", len(events))
	}
	if report := ledger.VerifyChain(events); !report.Valid {
		t.Fatalf("hash chain broken after reassignment: %+v", report)
	}
	act := events[1]
	if act.ActivityType != "Ownership" || act.Visibility != models.VisibilityTeamInternal || act.EventClass != models.EventClassSystemDiff {
		t.Fatalf("unexpected ownership activity metadata: %+v", act)
	}
	var notifCount int64
	db.Model(&models.Notification{}).Where("user_id = ? AND type = 'deal_reassigned'", empA1.ID).Count(&notifCount)
	if notifCount != 1 {
		t.Fatalf("expected 1 notification, got %d", notifCount)
	}

	// 5. Reassigning to the same owner is a no-op (no duplicate ledger entry or notification)
	wNoop := doJSON(rMgrA, "PUT", fmt.Sprintf("/api/leads/products/%d/owner", deal.ID), map[string]any{"owner_user_id": empA1.ID})
	if wNoop.Code != http.StatusOK {
		t.Fatalf("same-owner reassign expected 200, got %d", wNoop.Code)
	}
	var actCount int64
	db.Model(&models.DealActivity{}).Where("product_id = ? AND activity_type = 'Ownership'", deal.ID).Count(&actCount)
	if actCount != 1 {
		t.Fatalf("same-owner reassign must not duplicate ledger entry, got %d", actCount)
	}
}
