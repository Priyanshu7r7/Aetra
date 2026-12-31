package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"exim-backend/internal/authz"
	"exim-backend/internal/middleware"
	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"exim-backend/internal/service"
	"exim-backend/internal/service/ledger"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupPhase4DB(t *testing.T) *gorm.DB {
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
		&models.ProductDocument{},
		&models.GeneratedDocument{},
		&models.Shipment{},
		&models.DealActivity{},
		&models.DealNoteEntry{},
		&models.LeadNoteEntry{},
		&models.DealCommitment{},
		&models.LeadKybDocument{},
		&models.DealCosts{},
		&models.ProductStageHistory{},
		&models.PlatformHistory{},
		&models.SCO{},
		&models.Notification{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	_ = db.Exec("DROP INDEX IF EXISTS idx_shipments_firm_bl").Error
	if err := db.Exec("CREATE UNIQUE INDEX idx_shipments_firm_bl ON shipments (firm_id, bl_number)").Error; err != nil {
		t.Fatalf("recreate composite shipment index: %v", err)
	}
	return db
}

// TestPhase4_FullCrossTeamSecuritySuite exercises Phases 1-4 together end-to-end:
// Owner, Mgr A -> Emp A1 -> Emp A2, Mgr B -> Emp B1, Firm 2, Buyer, cyclic created_by_id,
// shared lead with 2 owners, dual-ID smuggling, public_id slugs, cost privacy, archive alert scoping,
// lead/deal reassignment with VerifyChain, and atomic reassign-and-deactivate offboarding.
func TestPhase4_FullCrossTeamSecuritySuite(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupPhase4DB(t)
	now := time.Now().UTC()

	// Org setup
	owner1 := models.User{Name: "Owner 1", Email: "o1@t.com", Role: "firm_owner", PasswordHash: "x"}
	owner2 := models.User{Name: "Owner 2", Email: "o2@t.com", Role: "firm_owner", PasswordHash: "x"}
	_ = db.Create(&owner1).Error
	_ = db.Create(&owner2).Error
	f1, f2 := owner1.ID, owner2.ID

	_ = db.Create(&models.FirmProfile{UserID: f1, CompanyName: "Firm 1", DealVisibilityMode: authz.VisibilityTeamPrivate, HideCostsFromEmployees: true}).Error
	_ = db.Create(&models.FirmProfile{UserID: f2, CompanyName: "Firm 2", DealVisibilityMode: authz.VisibilityOpen}).Error

	mgrA := models.User{Name: "Mgr A", Email: "ma@t.com", Role: "manager", FirmID: &f1, CreatedByID: &f1, ManagerID: &f1, PasswordHash: "x"}
	mgrB := models.User{Name: "Mgr B", Email: "mb@t.com", Role: "manager", FirmID: &f1, CreatedByID: &f1, ManagerID: &f1, PasswordHash: "x"}
	_ = db.Create(&mgrA).Error
	_ = db.Create(&mgrB).Error

	empA1 := models.User{Name: "Emp A1", Email: "ea1@t.com", Role: "employee", FirmID: &f1, CreatedByID: &mgrA.ID, ManagerID: &mgrA.ID, PasswordHash: "x"}
	empA2 := models.User{Name: "Emp A2", Email: "ea2@t.com", Role: "employee", FirmID: &f1, CreatedByID: &empA1.ID, ManagerID: &empA1.ID, PasswordHash: "x"}
	empB1 := models.User{Name: "Emp B1", Email: "eb1@t.com", Role: "employee", FirmID: &f1, CreatedByID: &mgrB.ID, ManagerID: &mgrB.ID, PasswordHash: "x"}
	buyer := models.User{Name: "Buyer", Email: "buyer@t.com", Role: "buyer", FirmID: &f1, PasswordHash: "x"}
	_ = db.Create(&empA1).Error
	_ = db.Create(&empA2).Error
	_ = db.Create(&empB1).Error
	_ = db.Create(&buyer).Error

	// Inject corrupted cycle: mgrA.manager_id = empA2.ID (BFS must remain safe & isolated)
	_ = db.Model(&models.User{}).Where("id = ?", mgrA.ID).Update("manager_id", empA2.ID).Error

	// Shared lead owned by Emp A1 with Deal A1 (Emp A1) and Deal B1 (Emp B1)
	sharedLead := models.Lead{FirmID: f1, UserID: empA1.ID, ContactName: "Shared Buyer", MobileNo: "1", CurrentPlatform: "Email"}
	leadA2 := models.Lead{FirmID: f1, UserID: empA2.ID, ContactName: "A2 Buyer", MobileNo: "2", CurrentPlatform: "Email"}
	leadF2 := models.Lead{FirmID: f2, UserID: owner2.ID, ContactName: "F2 Buyer", MobileNo: "3", CurrentPlatform: "Email"}
	for _, l := range []*models.Lead{&sharedLead, &leadA2, &leadF2} {
		_ = db.Create(l).Error
	}

	dealA1 := models.LeadProduct{LeadID: sharedLead.ID, DealNumber: 1, OwnerUserID: &empA1.ID, ProductName: "Deal A1", EstimatedUnitCost: 12, UnitCostCurrency: "USD", TargetPrice: 20, EstimatedQty: 100}
	dealB1 := models.LeadProduct{LeadID: sharedLead.ID, DealNumber: 2, OwnerUserID: &empB1.ID, ProductName: "Deal B1", EstimatedUnitCost: 30, UnitCostCurrency: "USD", TargetPrice: 50, EstimatedQty: 10}
	dealA2 := models.LeadProduct{LeadID: leadA2.ID, DealNumber: 1, OwnerUserID: &empA2.ID, ProductName: "Deal A2"}
	dealF2 := models.LeadProduct{LeadID: leadF2.ID, DealNumber: 1, OwnerUserID: &owner2.ID, ProductName: "Deal F2"}
	for _, d := range []*models.LeadProduct{&dealA1, &dealB1, &dealA2, &dealF2} {
		_ = db.Create(d).Error
	}
	_ = db.Create(&models.DealCosts{ProductID: dealA1.ID, CostOfGoods: 1200, Currency: "USD"}).Error
	docB1 := models.ProductDocument{ProductID: dealB1.ID, FileName: "b1.pdf", FilePath: "x", Stage: 5}
	genB1 := models.GeneratedDocument{ProductID: dealB1.ID, DocType: "SPA", DocNumber: "SPA-B1", DocData: "{}"}
	shipB1 := models.Shipment{FirmID: f1, ProductID: &dealB1.ID, BlNumber: "BL-B1", CreatedAt: now}
	for _, r := range []any{&docB1, &genB1, &shipB1} {
		_ = db.Create(r).Error
	}

	resolver := authz.NewResolver(db)
	leadRepo := repository.NewLeadRepository(db)
	leadSvc := service.NewLeadService(leadRepo, repository.NewFirmRepository(db), nil, nil, nil, nil, repository.NewShipmentRepository(db), nil, nil)
	leadHandler := NewLeadHandler(leadSvc)
	docHandler := NewDocumentHandler(leadSvc)
	accessHandler := NewAccessControlHandler(db, resolver)
	ownerHandler := NewOwnershipHandler(db, resolver, nil)

	makeEngine := func(uid, firm uint, role string) *gin.Engine {
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("user_id", uid)
			if firm > 0 {
				c.Set("firm_id", firm)
			}
			c.Set("role", role)
			c.Next()
		}, middleware.AccessScopeMiddleware(resolver), middleware.RequireEntityOwnership(db))
		r.GET("/api/leads", leadHandler.GetAll)
		r.POST("/api/leads", leadHandler.Create)
		r.GET("/api/leads/:id", leadHandler.GetByID)
		r.GET("/api/leads/:id/products/:productId/spa-clauses", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
		r.PATCH("/api/leads/:id/owner", ownerHandler.ReassignLeadOwner)
		r.POST("/api/leads/products/:id/duplicate", leadHandler.DuplicateProduct)
		r.POST("/api/leads/products/:id/copy-shipment-to/:targetId", leadHandler.CopyShipmentDetails)
		r.POST("/api/leads/products/:id/documents/:docId/assign-shipment", docHandler.AssignDocumentShipment)
		r.GET("/api/leads/products/:id/costs", leadHandler.GetDealCosts)
		r.GET("/api/analytics/dashboard", leadHandler.GetAnalytics)
		r.GET("/api/analytics/export", leadHandler.ExportCSV)
		r.GET("/api/users/assignable", ownerHandler.GetAssignableUsers)
		r.GET("/api/users/my-team-summary", ownerHandler.GetMyTeamSummary)
		r.POST("/api/users/:id/reassign-and-deactivate", ownerHandler.ReassignAndDeactivate)
		r.PUT("/api/leads/products/:id/owner", accessHandler.ReassignDealOwner)
		r.GET("/api/shipments/:id", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
		r.GET("/api/products/:id/intelligence", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
		return r
	}

	doReq := func(r *gin.Engine, method, path string, body any) *httptest.ResponseRecorder {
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

	rOwner1 := makeEngine(owner1.ID, 0, "firm_owner")
	rMgrA := makeEngine(mgrA.ID, f1, "manager")
	rEmpA1 := makeEngine(empA1.ID, f1, "employee")
	rEmpB1 := makeEngine(empB1.ID, f1, "employee")
	rOwner2 := makeEngine(owner2.ID, 0, "firm_owner")

	// 1. Shared lead & multi-level cyclic BFS isolation
	wEmpB1Leads := doReq(rEmpB1, "GET", "/api/leads", nil)
	var leadsB1 []models.Lead
	_ = json.Unmarshal(wEmpB1Leads.Body.Bytes(), &leadsB1)
	if wEmpB1Leads.Code != http.StatusOK || len(leadsB1) != 1 || leadsB1[0].ID != sharedLead.ID || len(leadsB1[0].Products) != 1 || leadsB1[0].Products[0].ID != dealB1.ID {
		t.Fatalf("Emp B1 must see sharedLead with ONLY dealB1, got code=%d leads=%+v", wEmpB1Leads.Code, leadsB1)
	}
	wMgrALeads := doReq(rMgrA, "GET", "/api/leads", nil)
	var leadsMgrA []models.Lead
	_ = json.Unmarshal(wMgrALeads.Body.Bytes(), &leadsMgrA)
	if len(leadsMgrA) != 2 {
		t.Fatalf("Mgr A (cyclic BFS) must see 2 leads (sharedLead + leadA2), got %d", len(leadsMgrA))
	}

	// 2. Dual-ID smuggling & public_id slug isolation
	if code := doReq(rEmpA1, "GET", fmt.Sprintf("/api/products/%s/intelligence", dealB1.PublicID), nil).Code; code != http.StatusNotFound {
		t.Fatalf("Emp A1 public_id dealB1 expected 404, got %d", code)
	}
	if code := doReq(rOwner2, "GET", fmt.Sprintf("/api/leads/%s", sharedLead.PublicID), nil).Code; code != http.StatusNotFound {
		t.Fatalf("Firm 2 public_id sharedLead expected 404, got %d", code)
	}
	if code := doReq(rEmpA1, "POST", fmt.Sprintf("/api/leads/products/%d/copy-shipment-to/%d", dealA1.ID, dealB1.ID), nil).Code; code != http.StatusNotFound {
		t.Fatalf("copy-shipment smuggling expected 404, got %d", code)
	}
	if code := doReq(rEmpA1, "POST", fmt.Sprintf("/api/leads/products/%d/duplicate", dealA1.ID), map[string]any{"lead_id": leadF2.ID}).Code; code != http.StatusNotFound {
		t.Fatalf("duplicate into firm2 lead expected 404, got %d", code)
	}
	if code := doReq(rEmpA1, "POST", fmt.Sprintf("/api/leads/products/%d/documents/%d/assign-shipment", dealA1.ID, docB1.ID), map[string]any{"shipment_id": shipB1.ID}).Code; code != http.StatusNotFound {
		t.Fatalf("assign-shipment smuggling expected 404, got %d", code)
	}
	if code := doReq(rEmpA1, "GET", fmt.Sprintf("/api/shipments/%s", shipB1.PublicID), nil).Code; code != http.StatusNotFound {
		t.Fatalf("Emp A1 shipment public_id expected 404, got %d", code)
	}
	// Mismatched lead_id + deal_id pair (even when caller owns BOTH!) MUST be rejected (404)
	if code := doReq(rMgrA, "GET", fmt.Sprintf("/api/leads/%d/products/%d/spa-clauses", leadA2.ID, dealA1.ID), nil).Code; code != http.StatusNotFound {
		t.Fatalf("mismatched leadA2 + dealA1 expected 404, got %d", code)
	}
	// POST /api/leads mass-assignment spoofing of user_id / firm_id MUST be ignored!
	wSpoof := doReq(rEmpA1, "POST", "/api/leads", map[string]any{
		"organization_name": "Spoof Co",
		"contact_name":      "Spoofed Buyer",
		"mobile_no":         "99999",
		"current_platform":  "Email",
		"user_id":           owner2.ID,
		"firm_id":           f2,
	})
	if wSpoof.Code != http.StatusCreated {
		t.Fatalf("POST /api/leads expected 201, got %d: %s", wSpoof.Code, wSpoof.Body.String())
	}
	var spoofCreated models.Lead
	_ = json.Unmarshal(wSpoof.Body.Bytes(), &spoofCreated)
	if spoofCreated.UserID != empA1.ID || spoofCreated.FirmID != f1 {
		t.Fatalf("mass-assignment spoof succeeded! got user_id=%d firm_id=%d, want user_id=%d firm_id=%d", spoofCreated.UserID, spoofCreated.FirmID, empA1.ID, f1)
	}

	// 3. Cost privacy enforcement (403 on costs + redacted in analytics & CSV)
	if code := doReq(rEmpA1, "GET", fmt.Sprintf("/api/leads/products/%d/costs", dealA1.ID), nil).Code; code != http.StatusForbidden {
		t.Fatalf("Emp A1 costs expected 403, got %d", code)
	}
	wAn := doReq(rEmpA1, "GET", "/api/analytics/dashboard", nil)
	if !bytes.Contains(wAn.Body.Bytes(), []byte(`"costs_restricted":true`)) {
		t.Fatalf("Emp A1 analytics must set costs_restricted:true, got %s", wAn.Body.String())
	}
	wCSV := doReq(rEmpA1, "GET", "/api/analytics/export", nil)
	if wCSV.Code != http.StatusOK || !bytes.Contains(wCSV.Body.Bytes(), []byte("Restricted")) {
		t.Fatalf("Emp A1 CSV must redact cost columns, got code=%d body=%s", wCSV.Code, wCSV.Body.String())
	}

	// 4. notifyArchiveAction in team_private notifies Owner + Mgr A, NEVER unrelated Mgr B!
	leadHandler.notifyArchiveAction(f1, empA1.ID, empA1.Name, "employee", "Deal", "Deal A1", "Duplicate", &sharedLead.ID, &dealA1.ID)
	var ownerNotif, mgrANotif, mgrBNotif int64
	db.Model(&models.Notification{}).Where("user_id = ? AND type = 'item_archived'", owner1.ID).Count(&ownerNotif)
	db.Model(&models.Notification{}).Where("user_id = ? AND type = 'item_archived'", mgrA.ID).Count(&mgrANotif)
	db.Model(&models.Notification{}).Where("user_id = ? AND type = 'item_archived'", mgrB.ID).Count(&mgrBNotif)
	if ownerNotif != 1 || mgrANotif != 1 || mgrBNotif != 0 {
		t.Fatalf("archive notification leak: owner=%d mgrA=%d mgrB=%d", ownerNotif, mgrANotif, mgrBNotif)
	}

	// 5. Assignable users & team summary
	wAss := doReq(rMgrA, "GET", "/api/users/assignable", nil)
	var assUsers []assignableOwnerDTO
	_ = json.Unmarshal(wAss.Body.Bytes(), &assUsers)
	if wAss.Code != http.StatusOK || len(assUsers) != 3 { // mgrA, empA1, empA2
		t.Fatalf("Mgr A assignable expected 3 users, got %d: %+v", len(assUsers), assUsers)
	}
	wSum := doReq(rOwner1, "GET", "/api/users/my-team-summary", nil)
	if wSum.Code != http.StatusOK || !bytes.Contains(wSum.Body.Bytes(), []byte(`"team_size"`)) {
		t.Fatalf("Owner team summary failed: %d %s", wSum.Code, wSum.Body.String())
	}

	// 6. Lead reassignment + Deal reassignment (with VerifyChain)
	if code := doReq(rMgrA, "PATCH", fmt.Sprintf("/api/leads/%d/owner", sharedLead.ID), map[string]any{"owner_user_id": empB1.ID}).Code; code != http.StatusForbidden {
		t.Fatalf("Mgr A reassign lead to Emp B1 expected 403, got %d", code)
	}
	if code := doReq(rMgrA, "PATCH", fmt.Sprintf("/api/leads/%d/owner", sharedLead.ID), map[string]any{"owner_user_id": empA2.ID}).Code; code != http.StatusOK {
		t.Fatalf("Mgr A reassign lead to Emp A2 expected 200, got %d", code)
	}
	if code := doReq(rMgrA, "PUT", fmt.Sprintf("/api/leads/products/%d/owner", dealA1.ID), map[string]any{"owner_user_id": empA2.ID, "reason": "Shift handoff"}).Code; code != http.StatusOK {
		t.Fatalf("Mgr A reassign dealA1 to Emp A2 expected 200, got %d", code)
	}
	var events []models.DealActivity
	_ = db.Where("product_id = ?", dealA1.ID).Order("seq_no ASC").Find(&events).Error
	if rep := ledger.VerifyChain(events); !rep.Valid || len(events) != 1 {
		t.Fatalf("VerifyChain failed after reassignment: %+v", rep)
	}

	// 7. Reassign-and-deactivate self-loop protection:
	// Reset mgrA's parent to owner1 (clean tree: owner1 -> mgrA -> empA1 -> empA2),
	// then deactivate empA1 transferring work to subordinate empA2.
	// empA2 MUST be promoted to mgrA (NOT empA2.manager_id = empA2.id!).
	_ = db.Model(&models.User{}).Where("id = ?", mgrA.ID).Update("manager_id", f1).Error
	resolver.InvalidateFirm(f1)
	if code := doReq(rMgrA, "POST", fmt.Sprintf("/api/users/%d/reassign-and-deactivate", empA1.ID), map[string]any{"target_user_id": empA2.ID}).Code; code != http.StatusOK {
		t.Fatalf("reassign-and-deactivate empA1->empA2 expected 200, got %d", code)
	}
	var promoted models.User
	_ = db.First(&promoted, empA2.ID).Error
	if promoted.ManagerID == nil || *promoted.ManagerID == empA2.ID || *promoted.ManagerID != mgrA.ID {
		t.Fatalf("expected empA2 re-parented to mgrA (%d) without self-loop, got %+v", mgrA.ID, promoted.ManagerID)
	}
	sMgrAAfter, _ := resolver.Resolve(f1, mgrA.ID, "manager")
	if !sMgrAAfter.CanAccessUser(empA2.ID) {
		t.Fatalf("mgrA lost access to empA2 after deactivating empA1")
	}

	// 8. Reassign-and-deactivate atomic offboarding (moves empA2's leads+deals to mgrA, soft-deletes empA2, revokes access immediately!)
	if code := doReq(rMgrA, "POST", fmt.Sprintf("/api/users/%d/reassign-and-deactivate", empA2.ID), map[string]any{"target_user_id": mgrA.ID}).Code; code != http.StatusOK {
		t.Fatalf("reassign-and-deactivate empA2 expected 200, got %d", code)
	}
	sAfterDeact, err := resolver.Resolve(f1, empA2.ID, "employee")
	if err != nil || !sAfterDeact.IsDenied() {
		t.Fatalf("deactivated empA2 must be denied immediately, got %+v err=%v", sAfterDeact, err)
	}
	var checkDeal models.LeadProduct
	_ = db.First(&checkDeal, dealA1.ID).Error
	if checkDeal.OwnerUserID == nil || *checkDeal.OwnerUserID != mgrA.ID {
		t.Fatalf("dealA1 must be transferred to mgrA after empA2 offboarding, got %+v", checkDeal.OwnerUserID)
	}
	// Buyer / self / sibling deactivation rejected
	if code := doReq(rMgrA, "POST", fmt.Sprintf("/api/users/%d/reassign-and-deactivate", mgrB.ID), map[string]any{"target_user_id": mgrA.ID}).Code; code != http.StatusForbidden && code != http.StatusNotFound {
		t.Fatalf("Mgr A must not deactivate Mgr B, got %d", code)
	}
	if code := doReq(rOwner1, "POST", fmt.Sprintf("/api/users/%d/reassign-and-deactivate", buyer.ID), map[string]any{"target_user_id": mgrA.ID}).Code; code != http.StatusForbidden {
		t.Fatalf("must not deactivate buyer via team endpoint, got %d", code)
	}
	// Suppress unused check on genB1
	_ = genB1
}
