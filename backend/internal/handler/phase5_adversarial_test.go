package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"exim-backend/internal/authz"
	"exim-backend/internal/billing"
	"exim-backend/internal/governance"
	"exim-backend/internal/middleware"
	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

func setupPhase5SQLite(t *testing.T) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(
		&models.User{},
		&models.FirmProfile{},
		&models.Plan{},
		&models.FirmSubscription{},
		&models.TokenTransaction{},
		&models.AdminAuditEvent{},
		&models.Lead{},
		&models.LeadProduct{},
		&models.ProductDocument{},
		&models.GeneratedDocument{},
		&models.ApprovalRequest{},
		&models.ApprovalEvent{},
		&models.Notification{},
		&models.SanctionsScreeningLog{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

// Scenario 2: Missing firm_profiles row must NEVER grant free OpenSanctions scans.
func TestPhase5_MissingProfileBlocksFreeOpenSanctionsScan(t *testing.T) {
	db := setupPhase5SQLite(t)
	owner := models.User{Name: "NoProfile", Email: "np@p5.com", PasswordHash: "x", Role: "firm_owner"}
	db.Create(&owner)

	lead := models.Lead{FirmID: owner.ID, UserID: owner.ID, OrganizationName: "Buyer", ContactName: "X", MobileNo: "1", CurrentPlatform: "Direct"}
	db.Create(&lead)

	pol, err := service.ReserveManualScreenToken(db, owner.ID, lead.ID)
	if err != service.ErrInsufficientScreeningTokens {
		t.Fatalf("expected ErrInsufficientScreeningTokens for missing firm_profiles row, got err=%v policy=%+v", err, pol)
	}
	if pol.TokensBalance != 0 {
		t.Fatalf("expected balance=0 when firm_profiles missing (never fake 100), got %d", pol.TokensBalance)
	}
	if _, err := service.EnsureManualScreenTokenAllowance(db, owner.ID, lead.ID); err != service.ErrInsufficientScreeningTokens {
		t.Fatalf("EnsureManualScreenTokenAllowance must fail closed on missing profile, got %v", err)
	}
	logRec := models.SanctionsScreeningLog{LeadID: &lead.ID, EntityType: "BUYER", Result: "CLEAR"}
	db.Create(&logRec)
	if _, _, err := service.FinalizeManualLeadScreenBilling(db, owner.ID, pol, logRec.ID, "CLEAR"); err != service.ErrInsufficientScreeningTokens {
		t.Fatalf("FinalizeManualLeadScreenBilling must fail closed on missing profile, got %v", err)
	}
}

// Scenario 7: Downgrade team_10 -> team_5 (6 active seats) keeps team_private ON,
// blocks adding seat #7, flags over_seat_limit=true, and still resolves pending approvals.
func TestPhase5_DowngradeBlocksNewSeatKeepsTeamPrivateAndResolvesPending(t *testing.T) {
	db := setupPhase5SQLite(t)
	owner := models.User{Name: "Owner", Email: "o@p5.com", PasswordHash: "x", Role: "firm_owner"}
	db.Create(&owner)
	fid := owner.ID
	db.Create(&models.FirmProfile{
		UserID:                 fid,
		ScreeningTokensBalance: 100,
		DealVisibilityMode:     authz.VisibilityTeamPrivate,
		GovernanceMode:         "strict_four_eyes",
		ApprovalSLAHours:       24,
	})
	mgrA := models.User{Name: "MgrA", Email: "ma@p5.com", PasswordHash: "x", Role: "manager", FirmID: &fid, CreatedByID: &fid, ManagerID: &fid}
	mgrB := models.User{Name: "MgrB", Email: "mb@p5.com", PasswordHash: "x", Role: "manager", FirmID: &fid, CreatedByID: &fid, ManagerID: &fid}
	db.Create(&mgrA)
	db.Create(&mgrB)
	empA1 := models.User{Name: "EmpA1", Email: "a1@p5.com", PasswordHash: "x", Role: "employee", FirmID: &fid, CreatedByID: &mgrA.ID, ManagerID: &mgrA.ID}
	empA2 := models.User{Name: "EmpA2", Email: "a2@p5.com", PasswordHash: "x", Role: "employee", FirmID: &fid, CreatedByID: &mgrA.ID, ManagerID: &mgrA.ID}
	empB1 := models.User{Name: "EmpB1", Email: "b1@p5.com", PasswordHash: "x", Role: "employee", FirmID: &fid, CreatedByID: &mgrB.ID, ManagerID: &mgrB.ID}
	db.Create(&empA1)
	db.Create(&empA2)
	db.Create(&empB1)

	plan10 := models.Plan{Code: "team_10", Name: "Team 10", MaxSeats: 10, FeaturesJSON: datatypes.JSON([]byte(`{"team_private":true,"maker_checker":true}`))}
	plan5 := models.Plan{Code: "team_5", Name: "Team 5", MaxSeats: 5, FeaturesJSON: datatypes.JSON([]byte(`{"team_private":true}`))}
	db.Create(&plan10)
	db.Create(&plan5)

	authzRes := authz.NewResolver(db)
	billRes := billing.NewResolver(db)
	subSvc := billing.NewSubscriptionService(db, billRes, authzRes)
	admin := models.User{Name: "SA", Email: "sa@p5.com", PasswordHash: "x", Role: "super_admin"}
	db.Create(&admin)

	if _, err := subSvc.AssignFirmSubscription(admin.ID, fid, billing.AssignSubscriptionInput{PlanCode: "team_10", Status: "active"}, "127.0.0.1"); err != nil {
		t.Fatalf("assign team_10: %v", err)
	}

	// Create a pending approval BEFORE downgrade.
	lead := models.Lead{FirmID: fid, UserID: empA1.ID, OrganizationName: "BuyerA", ContactName: "Bob", MobileNo: "9", CurrentPlatform: "Direct"}
	db.Create(&lead)
	deal := models.LeadProduct{LeadID: lead.ID, OwnerUserID: &empA1.ID, ProductName: "Wheat", PipelineStage: 1}
	db.Create(&deal)
	doc := models.GeneratedDocument{ProductID: deal.ID, DocType: "CommercialInvoice", Status: "draft", DocData: `{"total":500}`, CreatedByUserID: &empA1.ID}
	db.Create(&doc)

	govEng := governance.NewEngine(db)
	govEng.SetApplyApprovedCallback(governance.ApplyApprovedDomainEffect)
	govH := NewGovernanceHandler(db, govEng, billRes)

	docHash, _ := governance.CanonicalJSONSHA256(doc.DocData)
	req, err := govEng.Submit(governance.SubmitInput{
		FirmID: fid, EntityType: models.ApprovalEntityGeneratedDoc, EntityID: doc.ID, Action: "finalize",
		LeadID: &lead.ID, ProductID: &deal.ID, MakerUserID: empA1.ID, MakerRole: "employee", PayloadSHA256: docHash, SLAHours: 24,
	})
	if err != nil {
		t.Fatalf("submit pending approval: %v", err)
	}

	// Downgrade team_10 -> team_5 with 6 active seats.
	ent, err := subSvc.AssignFirmSubscription(admin.ID, fid, billing.AssignSubscriptionInput{PlanCode: "team_5", Status: "active"}, "127.0.0.1")
	if err != nil {
		t.Fatalf("downgrade team_5: %v", err)
	}
	if !ent.HasFeature(billing.FeatureTeamPrivate) {
		t.Fatalf("downgrade dropped team_private — would leak sibling deals!")
	}
	if !ent.OverSeatLimit {
		t.Fatalf("expected over_seat_limit=true after downgrade to team_5 with 6 active seats, got %+v", ent.DTO(true))
	}
	if ent.CanAddSeat(6) {
		t.Fatalf("expected CanAddSeat(6)=false on team_5")
	}
	if err := billing.WithSeatLock(db, fid, func(tx *gorm.DB) error { return nil }); err == nil {
		t.Fatalf("expected ErrSeatLimitReached adding 7th seat after downgrade to team_5")
	}

	// Sibling Manager B still cannot see Team A's pending approval (404).
	rMgrB := gin.New()
	rMgrB.Use(func(c *gin.Context) {
		c.Set("user_id", mgrB.ID)
		c.Set("role", "manager")
		c.Set("firm_id", fid)
		c.Next()
	}, middleware.AccessScopeMiddleware(authzRes))
	rMgrB.GET("/api/approvals/:id", govH.GetApprovalDetail)
	wLeak := httptest.NewRecorder()
	rMgrB.ServeHTTP(wLeak, httptest.NewRequest("GET", fmt.Sprintf("/api/approvals/%d", req.ID), nil))
	if wLeak.Code != http.StatusNotFound {
		t.Fatalf("DATA LEAK after downgrade: mgrB saw Team A approval: %d %s", wLeak.Code, wLeak.Body.String())
	}

	// Manager A can STILL resolve the pre-existing pending approval after downgrade.
	rMgrA := gin.New()
	rMgrA.Use(func(c *gin.Context) {
		c.Set("user_id", mgrA.ID)
		c.Set("role", "manager")
		c.Set("firm_id", fid)
		c.Next()
	}, middleware.AccessScopeMiddleware(authzRes))
	rMgrA.POST("/api/approvals/:id/decide", govH.DecideApproval)
	body, _ := json.Marshal(map[string]any{"decision": "APPROVE", "reason": "resolving pre-downgrade item"})
	wDec := httptest.NewRecorder()
	rMgrA.ServeHTTP(wDec, httptest.NewRequest("POST", fmt.Sprintf("/api/approvals/%d/decide", req.ID), bytes.NewReader(body)))
	if wDec.Code != http.StatusOK {
		t.Fatalf("expected pending approval resolvable after downgrade, got %d (%s)", wDec.Code, wDec.Body.String())
	}
}

// Scenario 12: File-swap TOCTOU on product_documents.file_sha256 must commit VOIDED_STALE and block APPROVE.
func TestPhase5_ProductDocFileSwapTOCTOU(t *testing.T) {
	db := setupPhase5SQLite(t)
	owner := models.User{Name: "Owner", Email: "o2@p5.com", PasswordHash: "x", Role: "firm_owner"}
	db.Create(&owner)
	fid := owner.ID
	emp := models.User{Name: "Emp", Email: "e2@p5.com", PasswordHash: "x", Role: "employee", FirmID: &fid, CreatedByID: &fid}
	db.Create(&emp)

	lead := models.Lead{FirmID: fid, UserID: emp.ID, OrganizationName: "B", ContactName: "C", MobileNo: "2", CurrentPlatform: "Direct"}
	db.Create(&lead)
	deal := models.LeadProduct{LeadID: lead.ID, OwnerUserID: &emp.ID, ProductName: "Oil", PipelineStage: 1}
	db.Create(&deal)
	pd := models.ProductDocument{ProductID: deal.ID, DocSlot: "bill_of_lading", FileName: "clean.pdf", FilePath: "/uploads/clean.pdf", FileSHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", UploadedByUserID: &emp.ID}
	db.Create(&pd)

	eng := governance.NewEngine(db)
	eng.SetApplyApprovedCallback(governance.ApplyApprovedDomainEffect)
	req, err := eng.Submit(governance.SubmitInput{
		FirmID: fid, EntityType: models.ApprovalEntityProductDoc, EntityID: pd.ID, Action: "verify",
		MakerUserID: emp.ID, MakerRole: "employee", PayloadSHA256: pd.FileSHA256, SLAHours: 24,
	})
	if err != nil {
		t.Fatalf("submit product_doc approval: %v", err)
	}

	// Attacker swaps underlying file bytes (new SHA-256) before Checker clicks Approve.
	db.Model(&models.ProductDocument{}).Where("id = ?", pd.ID).Update("file_sha256", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")
	liveHash, err := governance.ComputeLivePayloadHash(db, req)
	if err != nil {
		t.Fatalf("compute live hash: %v", err)
	}
	_, err = eng.Decide(governance.DecideInput{
		RequestID:       req.ID,
		Decision:        governance.DecisionApprove,
		LivePayloadHash: liveHash,
		Actor: governance.ActorMeta{
			UserID: owner.ID, Role: "firm_owner", FirmID: fid,
			Caps: governance.ResolveCapabilities("firm_owner", "general", nil),
		},
	})
	if err != governance.ErrStalePayload {
		t.Fatalf("expected ErrStalePayload on file-swap TOCTOU, got %v", err)
	}
	var refreshedReq models.ApprovalRequest
	db.First(&refreshedReq, req.ID)
	if refreshedReq.Status != models.ApprovalStatusVoidedStale {
		t.Fatalf("expected VOIDED_STALE after file-swap TOCTOU, got %s", refreshedReq.Status)
	}
	var refreshedDoc models.ProductDocument
	db.First(&refreshedDoc, pd.ID)
	if refreshedDoc.IsVerified {
		t.Fatalf("swapped file must NOT be marked verified!")
	}
}

// Scenario 13: UpdateDocumentDataScoped while PENDING voids the approval and records last_edited_by_user_id.
func TestPhase5_UpdateDocumentDataVoidsPendingAndRecordsEditor(t *testing.T) {
	db := setupPhase5SQLite(t)
	owner := models.User{Name: "Owner", Email: "o3@p5.com", PasswordHash: "x", Role: "firm_owner"}
	db.Create(&owner)
	fid := owner.ID
	emp := models.User{Name: "Emp", Email: "e3@p5.com", PasswordHash: "x", Role: "employee", FirmID: &fid, CreatedByID: &fid}
	db.Create(&emp)
	db.Create(&models.FirmProfile{UserID: fid, ScreeningTokensBalance: 100, DealVisibilityMode: authz.VisibilityOpen})

	lead := models.Lead{FirmID: fid, UserID: emp.ID, OrganizationName: "B", ContactName: "C", MobileNo: "3", CurrentPlatform: "Direct"}
	db.Create(&lead)
	deal := models.LeadProduct{LeadID: lead.ID, OwnerUserID: &emp.ID, ProductName: "Sugar", PipelineStage: 1}
	db.Create(&deal)
	doc := models.GeneratedDocument{ProductID: deal.ID, DocType: "CommercialInvoice", Status: "draft", DocData: `{"seal_number":"SL-123"}`, CreatedByUserID: &emp.ID, ApprovalStatus: "pending"}
	db.Create(&doc)

	eng := governance.NewEngine(db)
	req, err := eng.Submit(governance.SubmitInput{
		FirmID: fid, EntityType: models.ApprovalEntityGeneratedDoc, EntityID: doc.ID, Action: "finalize",
		MakerUserID: emp.ID, MakerRole: "employee", PayloadSHA256: "deadbeef", SLAHours: 24,
	})
	if err != nil {
		t.Fatalf("submit approval: %v", err)
	}

	leadRepo := repository.NewLeadRepository(db)
	docRepo := repository.NewGeneratedDocRepository(db)
	firmRepo := repository.NewFirmRepository(db)
	leadSvc := service.NewLeadService(leadRepo, firmRepo, nil, nil, nil, nil, nil, nil, nil)
	genSvc := service.NewGeneratedDocService(docRepo, leadRepo, firmRepo, leadSvc)

	updated, err := genSvc.UpdateDocumentDataScoped(doc.ID, owner.ID, fid, "firm_owner", map[string]interface{}{
		"seal_number": "SL-124",
	})
	if err != nil {
		t.Fatalf("UpdateDocumentDataScoped failed: %v", err)
	}
	if updated.ApprovalStatus != "voided_stale" {
		t.Fatalf("expected approval_status=voided_stale, got %s", updated.ApprovalStatus)
	}
	if updated.LastEditedByUserID == nil || *updated.LastEditedByUserID != owner.ID {
		t.Fatalf("expected last_edited_by_user_id=%d, got %+v", owner.ID, updated.LastEditedByUserID)
	}
	var refreshedReq models.ApprovalRequest
	db.First(&refreshedReq, req.ID)
	if refreshedReq.Status != models.ApprovalStatusVoidedStale {
		t.Fatalf("expected approval request VOIDED_STALE after inline edit, got %s", refreshedReq.Status)
	}
}
