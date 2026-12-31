package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"exim-backend/internal/authz"
	"exim-backend/internal/governance"
	"exim-backend/internal/middleware"
	"exim-backend/internal/models"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

func setupPhase3GovHandlerDB(t *testing.T) (*gorm.DB, *authz.Resolver) {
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
		&models.GeneratedDocument{},
		&models.ProductDocument{},
		&models.SanctionsScreeningLog{},
		&models.SanctionsOverride{},
		&models.Notification{},
		&models.ApprovalRequest{},
		&models.ApprovalEvent{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db, authz.NewResolver(db)
}

func TestPhase3_GovernanceSecurityGuards(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, resolver := setupPhase3GovHandlerDB(t)
	engine := governance.NewEngine(db)
	engine.SetApplyApprovedCallback(governance.ApplyApprovedDomainEffect)
	govH := NewGovernanceHandler(db, engine, nil)

	owner := models.User{Name: "Owner", Email: "o@p3.com", PasswordHash: "x", Role: "firm_owner"}
	db.Create(&owner)
	fid := owner.ID
	fp := models.FirmProfile{
		UserID:                  fid,
		DealVisibilityMode:      authz.VisibilityTeamPrivate,
		BankAccountNo:           "111122223333",
		PendingBankSnapshotJSON: datatypes.JSON([]byte(`{"bank_account_no":"999988887777"}`)),
		ScreeningTokensBalance:  100,
	}
	db.Create(&fp)

	mgrA := models.User{Name: "Mgr A", Email: "ma@p3.com", PasswordHash: "x", Role: "manager", FirmID: &fid, CreatedByID: &owner.ID, ManagerID: &owner.ID}
	mgrB := models.User{Name: "Mgr B", Email: "mb@p3.com", PasswordHash: "x", Role: "manager", FirmID: &fid, CreatedByID: &owner.ID, ManagerID: &owner.ID}
	db.Create(&mgrA)
	db.Create(&mgrB)
	empA := models.User{Name: "Emp A", Email: "ea@p3.com", PasswordHash: "x", Role: "employee", FirmID: &fid, CreatedByID: &mgrA.ID, ManagerID: &mgrA.ID}
	db.Create(&empA)

	makeRouter := func(uid uint, role string) *gin.Engine {
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("user_id", uid)
			c.Set("role", role)
			c.Set("firm_id", fid)
			c.Next()
		}, middleware.AccessScopeMiddleware(resolver))
		r.GET("/api/approvals", govH.ListApprovals)
		r.GET("/api/approvals/:id", govH.GetApprovalDetail)
		r.POST("/api/approvals", govH.SubmitApproval)
		r.POST("/api/approvals/:id/decide", govH.DecideApproval)
		r.GET("/api/users/ooo-candidates", govH.GetOOOCandidates)
		r.PUT("/api/users/:id/desk", govH.UpdateUserDesk)
		r.PUT("/api/firm/governance-policy", govH.UpdateGovernancePolicy)
		return r
	}

	// 1. Direct forgery of bank_change via POST /api/approvals is BLOCKED (400)
	forgeBody, _ := json.Marshal(map[string]any{
		"entity_type": "bank_change",
		"entity_id":   fp.ID,
		"proposed":    map[string]any{"bank_account_no": "EVIL123"},
	})
	wForge := httptest.NewRecorder()
	makeRouter(empA.ID, "employee").ServeHTTP(wForge, httptest.NewRequest("POST", "/api/approvals", bytes.NewReader(forgeBody)))
	if wForge.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 forging bank_change via /api/approvals, got %d (%s)", wForge.Code, wForge.Body.String())
	}

	// 2. Manager cannot escalate their OWN desk/permissions (403)
	selfDeskBody, _ := json.Marshal(map[string]any{"desk": "compliance"})
	wSelf := httptest.NewRecorder()
	makeRouter(mgrA.ID, "manager").ServeHTTP(wSelf, httptest.NewRequest("PUT", fmt.Sprintf("/api/users/%d/desk", mgrA.ID), bytes.NewReader(selfDeskBody)))
	if wSelf.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on manager self-desk edit, got %d (%s)", wSelf.Code, wSelf.Body.String())
	}

	// 3. Cross-team DecideApproval is blocked (404) under team_private
	lead := models.Lead{FirmID: fid, UserID: empA.ID, OrganizationName: "Buyer", ContactName: "Alice", MobileNo: "123", CurrentPlatform: "Direct"}
	db.Create(&lead)
	deal := models.LeadProduct{LeadID: lead.ID, OwnerUserID: &empA.ID, ProductName: "Rice", PipelineStage: 1}
	db.Create(&deal)
	doc := models.GeneratedDocument{ProductID: deal.ID, DocType: "PI", Status: "draft", DocData: `{"a":1}`}
	db.Create(&doc)
	docHash, _ := governance.CanonicalJSONSHA256(doc.DocData)

	reqA, err := engine.Submit(governance.SubmitInput{
		FirmID:           fid,
		EntityType:       models.ApprovalEntityGeneratedDoc,
		EntityID:         doc.ID,
		Action:           "finalize",
		LeadID:           &lead.ID,
		ProductID:        &deal.ID,
		MakerUserID:      empA.ID,
		MakerRole:        "employee",
		PreferredChecker: mgrA.ID,
		PayloadSHA256:    docHash,
		IdempotencyKey:   "shared-idem-key",
	})
	if err != nil {
		t.Fatalf("submit failed: %v", err)
	}
	decideBody, _ := json.Marshal(map[string]any{"decision": "APPROVE"})
	wCross := httptest.NewRecorder()
	makeRouter(mgrB.ID, "manager").ServeHTTP(wCross, httptest.NewRequest("POST", fmt.Sprintf("/api/approvals/%d/decide", reqA.ID), bytes.NewReader(decideBody)))
	if wCross.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on cross-team DecideApproval, got %d (%s)", wCross.Code, wCross.Body.String())
	}

	// 4. Cross-user Idempotency-Key collision returns ErrIdempotencyConflict
	doc2 := models.GeneratedDocument{ProductID: deal.ID, DocType: "SPA", Status: "draft", DocData: `{"b":2}`}
	db.Create(&doc2)
	if _, err := engine.Submit(governance.SubmitInput{
		FirmID:         fid,
		EntityType:     models.ApprovalEntityGeneratedDoc,
		EntityID:       doc2.ID,
		MakerUserID:    mgrB.ID,
		MakerRole:      "manager",
		IdempotencyKey: "shared-idem-key",
	}); err != governance.ErrIdempotencyConflict {
		t.Fatalf("expected ErrIdempotencyConflict on cross-user key reuse, got %v", err)
	}

	// 5. GET /api/approvals masks bank_account_no inside proposed_json, and Rejecting clears pending_bank_snapshot_json
	bankHash, _ := governance.CanonicalJSONSHA256([]byte(`{"bank_account_no":"999988887777"}`))
	bankReq, err := engine.Submit(governance.SubmitInput{
		FirmID:           fid,
		EntityType:       models.ApprovalEntityBankChange,
		EntityID:         fp.ID,
		Action:           "update_bank_details",
		MakerUserID:      owner.ID,
		MakerRole:        "firm_owner",
		PreferredChecker: mgrA.ID,
		ProposedJSON:     datatypes.JSON([]byte(`{"bank_account_no":"999988887777","bank_swift":"TESTINBBXXX"}`)),
		PayloadSHA256:    bankHash,
	})
	if err != nil {
		t.Fatalf("bank submit failed: %v", err)
	}
	wList := httptest.NewRecorder()
	makeRouter(mgrA.ID, "manager").ServeHTTP(wList, httptest.NewRequest("GET", "/api/approvals?entity_type=bank_change", nil))
	if wList.Code != http.StatusOK || bytes.Contains(wList.Body.Bytes(), []byte("999988887777")) || !bytes.Contains(wList.Body.Bytes(), []byte("****7777")) {
		t.Fatalf("SECURITY LEAK: bank_change list exposed raw account number: %d %s", wList.Code, wList.Body.String())
	}
	rejBody, _ := json.Marshal(map[string]any{"decision": "REJECT", "reason": "unrecognized account"})
	wRej := httptest.NewRecorder()
	makeRouter(mgrA.ID, "manager").ServeHTTP(wRej, httptest.NewRequest("POST", fmt.Sprintf("/api/approvals/%d/decide", bankReq.ID), bytes.NewReader(rejBody)))
	if wRej.Code != http.StatusOK {
		t.Fatalf("expected 200 rejecting bank_change, got %d (%s)", wRej.Code, wRej.Body.String())
	}
	var fpAfter models.FirmProfile
	db.Where("user_id = ?", fid).First(&fpAfter)
	if string(fpAfter.PendingBankSnapshotJSON) != "{}" {
		t.Fatalf("expected pending_bank_snapshot_json cleared after REJECT, got %s", string(fpAfter.PendingBankSnapshotJSON))
	}

	// 6. Solo-owner strict_four_eyes deadlock guard returns 409 when < 2 checkers exist
	soloOwner := models.User{Name: "Solo", Email: "solo@p3.com", PasswordHash: "x", Role: "firm_owner"}
	db.Create(&soloOwner)
	db.Create(&models.FirmProfile{UserID: soloOwner.ID, ScreeningTokensBalance: 100})
	rSolo := gin.New()
	rSolo.Use(func(c *gin.Context) {
		c.Set("user_id", soloOwner.ID)
		c.Set("role", "firm_owner")
		c.Set("firm_id", soloOwner.ID)
		c.Next()
	}, middleware.AccessScopeMiddleware(resolver))
	rSolo.PUT("/api/firm/governance-policy", govH.UpdateGovernancePolicy)
	polBody, _ := json.Marshal(map[string]any{"governance_mode": "strict_four_eyes"})
	wSolo := httptest.NewRecorder()
	rSolo.ServeHTTP(wSolo, httptest.NewRequest("PUT", "/api/firm/governance-policy", bytes.NewReader(polBody)))
	if wSolo.Code != http.StatusConflict {
		t.Fatalf("expected 409 blocking solo-owner strict_four_eyes, got %d (%s)", wSolo.Code, wSolo.Body.String())
	}

	// 7. Phase 4 regression: super_admin blocked on GET /api/approvals & /api/approvals/:id (403)
	wSAList := httptest.NewRecorder()
	makeRouter(owner.ID, "super_admin").ServeHTTP(wSAList, httptest.NewRequest("GET", "/api/approvals", nil))
	if wSAList.Code != http.StatusForbidden {
		t.Fatalf("expected 403 blocking super_admin GET /api/approvals, got %d", wSAList.Code)
	}
	wSADetail := httptest.NewRecorder()
	makeRouter(owner.ID, "super_admin").ServeHTTP(wSADetail, httptest.NewRequest("GET", fmt.Sprintf("/api/approvals/%d", bankReq.ID), nil))
	if wSADetail.Code != http.StatusForbidden {
		t.Fatalf("expected 403 blocking super_admin GET /api/approvals/:id, got %d", wSADetail.Code)
	}

	// 8. Phase 4 regression: GET /api/users/ooo-candidates exposes no email, excludes self, blocks super_admin
	wOOO := httptest.NewRecorder()
	makeRouter(mgrA.ID, "manager").ServeHTTP(wOOO, httptest.NewRequest("GET", "/api/users/ooo-candidates", nil))
	if wOOO.Code != http.StatusOK || bytes.Contains(wOOO.Body.Bytes(), []byte("@")) || !bytes.Contains(wOOO.Body.Bytes(), []byte(owner.Name)) {
		t.Fatalf("ooo-candidates invalid or leaked email: %d %s", wOOO.Code, wOOO.Body.String())
	}
	wSAOOO := httptest.NewRecorder()
	makeRouter(owner.ID, "super_admin").ServeHTTP(wSAOOO, httptest.NewRequest("GET", "/api/users/ooo-candidates", nil))
	if wSAOOO.Code != http.StatusForbidden {
		t.Fatalf("expected 403 blocking super_admin ooo-candidates, got %d", wSAOOO.Code)
	}

	// 9. Phase 4 regression: omitting permissions on PUT /api/users/:id/desk preserves Enterprise overrides
	if err := db.Table("users").Where("id = ?", empA.ID).Update("permissions_json", `{"audit:read":true}`).Error; err != nil {
		t.Fatalf("seed permissions_json: %v", err)
	}
	deskOnlyBody, _ := json.Marshal(map[string]any{"desk": "docs_logistics"})
	wDesk := httptest.NewRecorder()
	makeRouter(owner.ID, "firm_owner").ServeHTTP(wDesk, httptest.NewRequest("PUT", fmt.Sprintf("/api/users/%d/desk", empA.ID), bytes.NewReader(deskOnlyBody)))
	if wDesk.Code != http.StatusOK {
		t.Fatalf("expected 200 updating desk only, got %d (%s)", wDesk.Code, wDesk.Body.String())
	}
	var keptPerms string
	db.Table("users").Select("permissions_json").Where("id = ?", empA.ID).Scan(&keptPerms)
	if !bytes.Contains([]byte(keptPerms), []byte("audit:read")) {
		t.Fatalf("desk update wiped existing Enterprise permissions_json: %q", keptPerms)
	}
	clearPermsBody, _ := json.Marshal(map[string]any{"desk": "docs_logistics", "permissions": map[string]bool{}})
	wClear := httptest.NewRecorder()
	makeRouter(owner.ID, "firm_owner").ServeHTTP(wClear, httptest.NewRequest("PUT", fmt.Sprintf("/api/users/%d/desk", empA.ID), bytes.NewReader(clearPermsBody)))
	if wClear.Code != http.StatusOK {
		t.Fatalf("expected 200 clearing permissions explicitly, got %d (%s)", wClear.Code, wClear.Body.String())
	}
	db.Table("users").Select("permissions_json").Where("id = ?", empA.ID).Scan(&keptPerms)
	if keptPerms != "{}" {
		t.Fatalf("explicit empty permissions did not clear permissions_json: %q", keptPerms)
	}

	// 10. Phase 4 regression: SubmitApproval for generated_doc auto-resolves lead_id when omitted
	docNoLead := models.GeneratedDocument{ProductID: deal.ID, DocType: "PackingList", Status: "draft", DocData: `{"qty":5}`, CreatedByUserID: &empA.ID}
	db.Create(&docNoLead)
	subBody, _ := json.Marshal(map[string]any{"entity_type": "generated_doc", "entity_id": docNoLead.ID, "action": "finalize"})
	wSub := httptest.NewRecorder()
	makeRouter(empA.ID, "employee").ServeHTTP(wSub, httptest.NewRequest("POST", "/api/approvals", bytes.NewReader(subBody)))
	if wSub.Code != http.StatusCreated {
		t.Fatalf("expected 201 submitting generated_doc without lead_id, got %d (%s)", wSub.Code, wSub.Body.String())
	}
	var createdReq models.ApprovalRequest
	_ = json.Unmarshal(wSub.Body.Bytes(), &createdReq)
	if createdReq.LeadID == nil || *createdReq.LeadID != lead.ID {
		t.Fatalf("expected auto-resolved lead_id=%d, got %+v", lead.ID, createdReq.LeadID)
	}
}
