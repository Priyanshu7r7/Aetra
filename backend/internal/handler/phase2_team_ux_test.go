package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"exim-backend/internal/authz"
	"exim-backend/internal/middleware"
	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupPhase2DB(t *testing.T) (*gorm.DB, *authz.Resolver) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	if err := db.AutoMigrate(
		&models.User{},
		&models.FirmProfile{},
		&models.Lead{},
		&models.LeadProduct{},
		&models.PlatformHistory{},
		&models.SCO{},
		&models.Notification{},
		&models.ProductDocument{},
		&models.DealActivity{},
		&models.ProductStageHistory{},
		&models.DealCosts{},
		&models.DealCommitment{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db, authz.NewResolver(db)
}

func TestPhase2_CreateLeadAssignToAndOwnerNames(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, resolver := setupPhase2DB(t)
	leadRepo := repository.NewLeadRepository(db)
	firmRepo := repository.NewFirmRepository(db)
	leadSvc := service.NewLeadService(leadRepo, firmRepo, nil, nil, nil, nil, nil, nil, nil)
	h := NewLeadHandler(leadSvc)

	owner := models.User{Name: "Firm Owner", Email: "owner@p2.com", PasswordHash: "x", Role: "firm_owner"}
	db.Create(&owner)
	firmID := owner.ID
	db.Create(&models.FirmProfile{UserID: firmID, DealVisibilityMode: authz.VisibilityTeamPrivate, ScreeningTokensBalance: 100})

	mgrA := models.User{Name: "Manager A", Email: "ma@p2.com", PasswordHash: "x", Role: "manager", FirmID: &firmID, CreatedByID: &owner.ID, ManagerID: &owner.ID}
	mgrB := models.User{Name: "Manager B", Email: "mb@p2.com", PasswordHash: "x", Role: "manager", FirmID: &firmID, CreatedByID: &owner.ID, ManagerID: &owner.ID}
	db.Create(&mgrA)
	db.Create(&mgrB)
	empA := models.User{Name: "Emp Alpha", Email: "ea@p2.com", PasswordHash: "x", Role: "employee", FirmID: &firmID, CreatedByID: &mgrA.ID, ManagerID: &mgrA.ID}
	empB := models.User{Name: "Emp Beta", Email: "eb@p2.com", PasswordHash: "x", Role: "employee", FirmID: &firmID, CreatedByID: &mgrB.ID, ManagerID: &mgrB.ID}
	db.Create(&empA)
	db.Create(&empB)

	otherOwner := models.User{Name: "Other Owner", Email: "other@p2.com", PasswordHash: "x", Role: "firm_owner"}
	db.Create(&otherOwner)

	makeRouter := func(uid uint, role string, fid uint) *gin.Engine {
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("user_id", uid)
			c.Set("role", role)
			c.Set("firm_id", fid)
			c.Next()
		}, middleware.AccessScopeMiddleware(resolver))
		r.POST("/api/leads", h.Create)
		r.GET("/api/leads", h.GetAll)
		r.GET("/api/leads/:id", h.GetByID)
		r.GET("/api/analytics/dashboard", h.GetAnalytics)
		return r
	}

	// 1. Manager A assigns a new lead directly to Emp Alpha (in team) -> 201 + owner_name + notification
	bodyOK, _ := json.Marshal(map[string]any{
		"organization_name": "Assigned Buyer LLC",
		"contact_name":      "Alice",
		"mobile_no":         "+15550001111",
		"current_platform":  "Direct",
		"owner_user_id":     empA.ID,
	})
	wOK := httptest.NewRecorder()
	makeRouter(mgrA.ID, "manager", firmID).ServeHTTP(wOK, httptest.NewRequest("POST", "/api/leads", bytes.NewReader(bodyOK)))
	if wOK.Code != http.StatusCreated {
		t.Fatalf("expected 201 assigning to team member, got %d (%s)", wOK.Code, wOK.Body.String())
	}
	var created models.Lead
	_ = json.Unmarshal(wOK.Body.Bytes(), &created)
	if created.UserID != empA.ID || created.OwnerName != "Emp Alpha" {
		t.Fatalf("expected user_id=%d owner_name='Emp Alpha', got user_id=%d owner_name=%q", empA.ID, created.UserID, created.OwnerName)
	}
	var notifCnt int64
	db.Model(&models.Notification{}).Where("user_id = ? AND type = 'lead_assigned'", empA.ID).Count(&notifCnt)
	if notifCnt != 1 {
		t.Fatalf("expected 1 lead_assigned notification for Emp Alpha, got %d", notifCnt)
	}

	// 2. Manager A cannot assign to Emp Beta (sibling team) or Other Owner (other firm) -> 403
	for _, badTarget := range []uint{empB.ID, otherOwner.ID} {
		b, _ := json.Marshal(map[string]any{
			"organization_name": "Bad Target LLC",
			"contact_name":      "Bob",
			"mobile_no":         "+15550002222",
			"current_platform":  "Direct",
			"owner_user_id":     badTarget,
		})
		w := httptest.NewRecorder()
		makeRouter(mgrA.ID, "manager", firmID).ServeHTTP(w, httptest.NewRequest("POST", "/api/leads", bytes.NewReader(b)))
		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403 assigning to %d, got %d (%s)", badTarget, w.Code, w.Body.String())
		}
	}

	// 3. Employee cannot assign a new lead to someone else -> 403
	empBody, _ := json.Marshal(map[string]any{
		"organization_name": "Emp Spoof LLC",
		"contact_name":      "Eve",
		"mobile_no":         "+15550003333",
		"current_platform":  "Direct",
		"owner_user_id":     mgrA.ID,
	})
	wEmp := httptest.NewRecorder()
	makeRouter(empA.ID, "employee", firmID).ServeHTTP(wEmp, httptest.NewRequest("POST", "/api/leads", bytes.NewReader(empBody)))
	if wEmp.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when employee tries to assign new lead, got %d (%s)", wEmp.Code, wEmp.Body.String())
	}

	// 4. GET /api/leads?view=contacts populates owner_name cleanly
	wList := httptest.NewRecorder()
	makeRouter(owner.ID, "firm_owner", firmID).ServeHTTP(wList, httptest.NewRequest("GET", "/api/leads?view=contacts", nil))
	if wList.Code != http.StatusOK {
		t.Fatalf("expected 200 on contacts list, got %d (%s)", wList.Code, wList.Body.String())
	}
	var list []models.Lead
	_ = json.Unmarshal(wList.Body.Bytes(), &list)
	if len(list) != 1 || list[0].OwnerName != "Emp Alpha" {
		t.Fatalf("expected 1 lead with owner_name='Emp Alpha', got %+v", list)
	}

	// 5. GET /api/leads/:id?view=summary populates owner_name cleanly
	wSum := httptest.NewRecorder()
	makeRouter(owner.ID, "firm_owner", firmID).ServeHTTP(wSum, httptest.NewRequest("GET", "/api/leads/"+strconv.FormatUint(uint64(created.ID), 10)+"?view=summary", nil))
	if wSum.Code != http.StatusOK {
		t.Fatalf("expected 200 on summary view, got %d (%s)", wSum.Code, wSum.Body.String())
	}
	var sumLead models.Lead
	_ = json.Unmarshal(wSum.Body.Bytes(), &sumLead)
	if sumLead.OwnerName != "Emp Alpha" {
		t.Fatalf("expected summary owner_name='Emp Alpha', got %q", sumLead.OwnerName)
	}

	// 6. super_admin cannot assign a Firm A lead to a Firm B user -> 403
	sa := models.User{Name: "Super Admin", Email: "sa@p2.com", PasswordHash: "x", Role: "super_admin"}
	db.Create(&sa)
	saBody, _ := json.Marshal(map[string]any{
		"organization_name": "Cross Firm SA LLC",
		"contact_name":      "Mallory",
		"mobile_no":         "+15550004444",
		"current_platform":  "Direct",
		"owner_user_id":     otherOwner.ID,
	})
	wSA := httptest.NewRecorder()
	makeRouter(sa.ID, "super_admin", firmID).ServeHTTP(wSA, httptest.NewRequest("POST", "/api/leads", bytes.NewReader(saBody)))
	if wSA.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when super_admin tries cross-firm owner_user_id, got %d (%s)", wSA.Code, wSA.Body.String())
	}

	// 7. GET /api/analytics/dashboard populates owner_user_id + owner_name for:
	//    (a) deal inheriting lead.UserID (OwnerUserID == nil)
	//    (b) deal overriding OwnerUserID (Emp Beta)
	//    (c) urgent deal_commitment alert
	oldTime := time.Now().Add(-30 * 24 * time.Hour)
	inheritedDeal := models.LeadProduct{
		LeadID:        created.ID,
		ProductName:   "Basmati Rice",
		PipelineStage: 2,
		CreatedAt:     oldTime,
	}
	db.Create(&inheritedDeal)
	db.Create(&models.ProductStageHistory{ProductID: inheritedDeal.ID, StageID: 2, CreatedAt: oldTime})
	followUpDue := time.Now().Add(-3 * time.Hour)
	db.Create(&models.DealActivity{
		ProductID:    inheritedDeal.ID,
		FollowUpDate: &followUpDue,
		NextAction:   "Send revised quote",
		CreatedAt:    oldTime,
	})

	overrideDeal := models.LeadProduct{
		LeadID:        created.ID,
		OwnerUserID:   &empB.ID,
		ProductName:   "Saffron Bulk",
		PipelineStage: 3,
		CreatedAt:     oldTime,
	}
	db.Create(&overrideDeal)
	db.Create(&models.ProductStageHistory{ProductID: overrideDeal.ID, StageID: 3, CreatedAt: oldTime})
	db.Create(&models.DealCommitment{
		ProductID: overrideDeal.ID,
		Title:     "Call customs broker",
		DueAt:     time.Now().Add(-2 * time.Hour),
		Status:    models.CommitmentOpen,
	})

	wDash := httptest.NewRecorder()
	makeRouter(owner.ID, "firm_owner", firmID).ServeHTTP(wDash, httptest.NewRequest("GET", "/api/analytics/dashboard", nil))
	if wDash.Code != http.StatusOK {
		t.Fatalf("expected 200 on analytics dashboard, got %d (%s)", wDash.Code, wDash.Body.String())
	}
	var dash struct {
		PendingActions []struct {
			ProductID   uint   `json:"product_id"`
			ActionType  string `json:"action_type"`
			Message     string `json:"message"`
			OwnerUserID uint   `json:"owner_user_id"`
			OwnerName   string `json:"owner_name"`
		} `json:"pending_actions"`
	}
	if err := json.Unmarshal(wDash.Body.Bytes(), &dash); err != nil {
		t.Fatalf("unmarshal analytics: %v", err)
	}
	var sawInherited, sawOverride, sawCommitment, sawFollowUp bool
	for _, a := range dash.PendingActions {
		if a.ProductID == inheritedDeal.ID && a.ActionType == "stage_stuck" {
			sawInherited = true
			if a.OwnerUserID != empA.ID || a.OwnerName != "Emp Alpha" {
				t.Fatalf("inherited deal expected Emp Alpha (%d), got %q (%d)", empA.ID, a.OwnerName, a.OwnerUserID)
			}
		}
		if a.ProductID == inheritedDeal.ID && a.ActionType == "follow_up_due" {
			sawFollowUp = true
			if a.Message != "Follow-up due: Send revised quote" {
				t.Fatalf("expected non-empty follow_up_due message, got %q", a.Message)
			}
			if a.OwnerUserID != empA.ID || a.OwnerName != "Emp Alpha" {
				t.Fatalf("follow_up_due expected Emp Alpha (%d), got %q (%d)", empA.ID, a.OwnerName, a.OwnerUserID)
			}
		}
		if a.ProductID == overrideDeal.ID && a.ActionType == "stage_stuck" {
			sawOverride = true
			if a.OwnerUserID != empB.ID || a.OwnerName != "Emp Beta" {
				t.Fatalf("override deal expected Emp Beta (%d), got %q (%d)", empB.ID, a.OwnerName, a.OwnerUserID)
			}
		}
		if a.ProductID == overrideDeal.ID && a.ActionType == "commitment_overdue" {
			sawCommitment = true
			if a.OwnerUserID != empB.ID || a.OwnerName != "Emp Beta" {
				t.Fatalf("commitment alert expected Emp Beta (%d), got %q (%d)", empB.ID, a.OwnerName, a.OwnerUserID)
			}
		}
	}
	if !sawInherited || !sawOverride || !sawCommitment || !sawFollowUp {
		t.Fatalf("missing expected pending actions (inherited=%v override=%v commitment=%v followUp=%v): %+v",
			sawInherited, sawOverride, sawCommitment, sawFollowUp, dash.PendingActions)
	}

	// 8. Cross-team duplicate under team_private returns 409 WITHOUT leaking existing_lead_id
	privateLeadBody, _ := json.Marshal(map[string]any{
		"organization_name": "Private Alpha Buyer",
		"contact_name":      "Zoe",
		"mobile_no":         "+15559990000",
		"current_platform":  "Direct",
		"owner_user_id":     empA.ID,
	})
	wPriv := httptest.NewRecorder()
	makeRouter(mgrA.ID, "manager", firmID).ServeHTTP(wPriv, httptest.NewRequest("POST", "/api/leads", bytes.NewReader(privateLeadBody)))
	if wPriv.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating private lead, got %d (%s)", wPriv.Code, wPriv.Body.String())
	}

	dupBody, _ := json.Marshal(map[string]any{
		"organization_name": "Duplicate Attempt LLC",
		"contact_name":      "Zoe",
		"mobile_no":         "+15559990000",
		"current_platform":  "Direct",
	})
	wDup := httptest.NewRecorder()
	makeRouter(mgrB.ID, "manager", firmID).ServeHTTP(wDup, httptest.NewRequest("POST", "/api/leads", bytes.NewReader(dupBody)))
	if wDup.Code != http.StatusConflict {
		t.Fatalf("expected 409 on cross-team duplicate, got %d (%s)", wDup.Code, wDup.Body.String())
	}
	var dupResp map[string]any
	_ = json.Unmarshal(wDup.Body.Bytes(), &dupResp)
	if _, leaked := dupResp["existing_lead_id"]; leaked {
		t.Fatalf("SECURITY LEAK: cross-team duplicate leaked existing_lead_id: %+v", dupResp)
	}

	// 9. Shared lead duplicate (visible via Emp Beta's overrideDeal) returns 409 WITH existing_lead_id
	sharedDupBody, _ := json.Marshal(map[string]any{
		"organization_name": "Shared Dup LLC",
		"contact_name":      "Alice",
		"mobile_no":         "+15550001111",
		"current_platform":  "Direct",
	})
	wSharedDup := httptest.NewRecorder()
	makeRouter(mgrB.ID, "manager", firmID).ServeHTTP(wSharedDup, httptest.NewRequest("POST", "/api/leads", bytes.NewReader(sharedDupBody)))
	if wSharedDup.Code != http.StatusConflict {
		t.Fatalf("expected 409 on shared duplicate, got %d (%s)", wSharedDup.Code, wSharedDup.Body.String())
	}
	var sharedDupResp map[string]any
	_ = json.Unmarshal(wSharedDup.Body.Bytes(), &sharedDupResp)
	if sharedDupResp["existing_lead_id"] == nil {
		t.Fatalf("expected existing_lead_id for visible shared lead, got %+v", sharedDupResp)
	}

	// 10. POST /api/leads cannot spoof status, sanctions_status, or nested products[].owner_user_id
	spoofBody, _ := json.Marshal(map[string]any{
		"organization_name": "Spoof Child Owner LLC",
		"contact_name":      "Mallory",
		"mobile_no":         "+15558887777",
		"current_platform":  "Direct",
		"status":            "verified",
		"sanctions_status":  "CLEAR",
		"owner_user_id":     empA.ID,
		"products": []map[string]any{
			{
				"product_name":   "Spoofed Deal",
				"owner_user_id":  empB.ID,
				"pipeline_stage": 8,
			},
		},
	})
	wSpoof := httptest.NewRecorder()
	makeRouter(mgrA.ID, "manager", firmID).ServeHTTP(wSpoof, httptest.NewRequest("POST", "/api/leads", bytes.NewReader(spoofBody)))
	if wSpoof.Code != http.StatusCreated {
		t.Fatalf("expected 201 on sanitized spoof payload, got %d (%s)", wSpoof.Code, wSpoof.Body.String())
	}
	var spoofed models.Lead
	if err := json.Unmarshal(wSpoof.Body.Bytes(), &spoofed); err != nil {
		t.Fatalf("unmarshal spoofed lead: %v", err)
	}
	if spoofed.Status != "potential" || spoofed.SanctionsStatus != "UNSCREENED" {
		t.Fatalf("SECURITY LEAK: spoofed status=%q sanctions=%q persisted", spoofed.Status, spoofed.SanctionsStatus)
	}
	if len(spoofed.Products) != 1 || spoofed.Products[0].OwnerUserID == nil || *spoofed.Products[0].OwnerUserID != empA.ID || spoofed.Products[0].PipelineStage != 1 {
		t.Fatalf("SECURITY LEAK: nested product not sanitized: %+v", spoofed.Products)
	}
}
