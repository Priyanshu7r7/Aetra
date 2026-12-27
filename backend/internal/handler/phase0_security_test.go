package handler

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupPhase0HandlerDB(t *testing.T) *gorm.DB {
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
		&models.Notification{},
		&models.Lead{},
		&models.LeadProduct{},
		&models.Shipment{},
		&models.ShipmentLineItem{},
		&models.ShipmentContainer{},
		&models.ProductDocument{},
		&models.ProductStageHistory{},
		&models.DealCosts{},
		&models.DealActivity{},
		&models.DealCommitment{},
		&models.LcComplianceRecord{},
		&models.GeneratedDocument{},
		&models.SanctionsScreeningLog{},
		&models.SanctionsOverride{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

func phase0Ctx(method, target string, body []byte, userID, firmID uint, role string) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, target, bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", userID)
	c.Set("firm_id", firmID)
	c.Set("role", role)
	return c, w
}

func TestPhase0_FirmProfileSaveBlocksTokenMinting(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupPhase0HandlerDB(t)
	firmSvc := service.NewFirmService(repository.NewFirmRepository(db), nil)
	h := NewFirmHandler(firmSvc)

	payload, _ := json.Marshal(map[string]interface{}{
		"company_name":             "Cheat Corp",
		"screening_tokens_balance": 999999,
		"deal_visibility_mode":     "team_private",
		"bank_account_no":          "1234567890",
	})
	c, w := phase0Ctx("PUT", "/api/firm/profile", payload, 5, 5, "firm_owner")
	h.SaveProfile(c)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", w.Code, w.Body.String())
	}

	var fp models.FirmProfile
	if err := db.Where("user_id = ?", 5).First(&fp).Error; err != nil {
		t.Fatalf("find profile: %v", err)
	}
	if fp.ScreeningTokensBalance != service.DefaultStarterScreeningTokens {
		t.Fatalf("token minting succeeded! got %d", fp.ScreeningTokensBalance)
	}
	if fp.DealVisibilityMode != "open" {
		t.Fatalf("policy override succeeded! got %q", fp.DealVisibilityMode)
	}
}

func TestPhase0_CreateOverrideRoleAndEnumEnforcement(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupPhase0HandlerDB(t)
	h := NewSanctionsHandler(db, nil, nil, nil, nil)

	lead := models.Lead{FirmID: 10, UserID: 10, OrganizationName: "Match Corp", Status: "flagged", SanctionsStatus: "MATCH"}
	db.Create(&lead)
	logRec := models.SanctionsScreeningLog{LeadID: &lead.ID, EntityType: "BUYER", Result: "MATCH", EngineMode: service.EngineModeLive}
	db.Create(&logRec)

	validBody, _ := json.Marshal(map[string]interface{}{
		"screening_log_id":   logRec.ID,
		"decision":           "false_positive",
		"reason":             "Verified incorporation documents and official corporate registry filing prove non-match.",
		"reference_document": "DOC-REF-100",
	})

	for _, blocked := range []string{"employee", "buyer", "super_admin"} {
		c, w := phase0Ctx("POST", "/api/compliance/override", validBody, 20, 10, blocked)
		h.CreateOverride(c)
		if w.Code != http.StatusForbidden {
			t.Errorf("expected 403 for role=%s, got %d (%s)", blocked, w.Code, w.Body.String())
		}
	}

	badEnum, _ := json.Marshal(map[string]interface{}{
		"screening_log_id":   logRec.ID,
		"decision":           "IGNORE_ME",
		"reason":             "Verified incorporation documents and official corporate registry filing prove non-match.",
		"reference_document": "DOC-REF-100",
	})
	cBad, wBad := phase0Ctx("POST", "/api/compliance/override", badEnum, 11, 10, "manager")
	h.CreateOverride(cBad)
	if wBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid decision enum, got %d (%s)", wBad.Code, wBad.Body.String())
	}

	cOK, wOK := phase0Ctx("POST", "/api/compliance/override", validBody, 11, 10, "manager")
	h.CreateOverride(cOK)
	if wOK.Code != http.StatusCreated {
		t.Fatalf("expected 201 for manager valid override, got %d (%s)", wOK.Code, wOK.Body.String())
	}
	var created models.SanctionsOverride
	db.First(&created)
	if created.Decision != "FALSE_POSITIVE" {
		t.Errorf("expected normalized uppercase FALSE_POSITIVE, got %q", created.Decision)
	}
}

func TestPhase0_FinalizeRoleAndStatusGuard(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupPhase0HandlerDB(t)
	leadRepo := repository.NewLeadRepository(db)
	docRepo := repository.NewGeneratedDocRepository(db)
	firmRepo := repository.NewFirmRepository(db)
	leadSvc := service.NewLeadService(leadRepo, firmRepo, nil, nil, nil, nil, nil, nil, nil)
	genSvc := service.NewGeneratedDocService(docRepo, leadRepo, firmRepo, leadSvc)
	h := NewGeneratedDocHandler(genSvc, nil)

	draft := models.GeneratedDocument{ProductID: 1, DocType: "CI", Status: "draft", DocData: `{"x":1}`}
	voidDoc := models.GeneratedDocument{ProductID: 1, DocType: "CI", Status: "void", DocData: `{"x":1}`}
	db.Create(&draft)
	db.Create(&voidDoc)

	// Employee cannot finalize
	cEmp, wEmp := phase0Ctx("PATCH", fmt.Sprintf("/api/leads/products/generated/%d/finalize", draft.ID), nil, 20, 10, "employee")
	cEmp.Params = gin.Params{{Key: "docId", Value: fmt.Sprintf("%d", draft.ID)}}
	h.Finalize(cEmp)
	if wEmp.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for employee finalize, got %d", wEmp.Code)
	}

	// Manager cannot finalize void doc
	cVoid, wVoid := phase0Ctx("PATCH", fmt.Sprintf("/api/leads/products/generated/%d/finalize", voidDoc.ID), nil, 11, 10, "manager")
	cVoid.Params = gin.Params{{Key: "docId", Value: fmt.Sprintf("%d", voidDoc.ID)}}
	h.Finalize(cVoid)
	if wVoid.Code != http.StatusConflict {
		t.Fatalf("expected 409 for void finalize, got %d (%s)", wVoid.Code, wVoid.Body.String())
	}

	// Manager finalizes draft doc
	cOK, wOK := phase0Ctx("PATCH", fmt.Sprintf("/api/leads/products/generated/%d/finalize", draft.ID), nil, 11, 10, "manager")
	cOK.Params = gin.Params{{Key: "docId", Value: fmt.Sprintf("%d", draft.ID)}}
	h.Finalize(cOK)
	if wOK.Code != http.StatusOK {
		t.Fatalf("expected 200 for draft finalize, got %d (%s)", wOK.Code, wOK.Body.String())
	}
}

func TestPhase0_UploadShipmentScopeAndDocVerifyOverride(t *testing.T) {
	t.Cleanup(func() { _ = os.RemoveAll("uploads") })
	gin.SetMode(gin.TestMode)
	db := setupPhase0HandlerDB(t)
	leadRepo := repository.NewLeadRepository(db)
	firmRepo := repository.NewFirmRepository(db)
	leadSvc := service.NewLeadService(leadRepo, firmRepo, nil, nil, nil, nil, nil, nil, nil)
	leadH := NewLeadHandler(leadSvc)
	docH := NewDocumentHandler(leadSvc)

	lead := models.Lead{FirmID: 10, UserID: 10, OrganizationName: "Buyer"}
	db.Create(&lead)
	prodA := models.LeadProduct{LeadID: lead.ID, ProductName: "Deal A"}
	prodB := models.LeadProduct{LeadID: lead.ID, ProductName: "Deal B"}
	db.Create(&prodA)
	db.Create(&prodB)
	shipA := models.Shipment{FirmID: 10, ProductID: &prodA.ID, ShipmentSeq: 1}
	shipB := models.Shipment{FirmID: 11, ProductID: &prodB.ID, ShipmentSeq: 1}
	if err := db.Create(&shipA).Error; err != nil {
		t.Fatalf("create shipA: %v", err)
	}
	if err := db.Create(&shipB).Error; err != nil {
		t.Fatalf("create shipB: %v", err)
	}

	buildUploadReq := func(targetProdID, shipID uint, content string) (*http.Request, error) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		_ = mw.WriteField("stage", "3")
		_ = mw.WriteField("doc_slot", "bill_of_lading")
		_ = mw.WriteField("shipment_id", fmt.Sprintf("%d", shipID))
		fw, err := mw.CreateFormFile("document", "bl.pdf")
		if err != nil {
			return nil, err
		}
		_, _ = fw.Write([]byte(content))
		_ = mw.Close()
		req := httptest.NewRequest("POST", fmt.Sprintf("/api/leads/products/%d/documents", targetProdID), &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		return req, nil
	}

	// Cross-deal shipment_id MUST return 404
	reqCross, _ := buildUploadReq(prodA.ID, shipB.ID, "cross-deal")
	wCross := httptest.NewRecorder()
	cCross, _ := gin.CreateTestContext(wCross)
	cCross.Request = reqCross
	cCross.Params = gin.Params{{Key: "id", Value: fmt.Sprintf("%d", prodA.ID)}}
	cCross.Set("user_id", uint(25))
	cCross.Set("firm_id", uint(10))
	cCross.Set("role", "employee")
	leadH.UploadProductDocument(cCross)
	if wCross.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on cross-deal shipment_id upload, got %d (%s)", wCross.Code, wCross.Body.String())
	}

	// Malformed shipment_id ("abc") MUST return 400 (never silently drop to nil!)
	var badBuf bytes.Buffer
	badMW := multipart.NewWriter(&badBuf)
	_ = badMW.WriteField("stage", "3")
	_ = badMW.WriteField("doc_slot", "bill_of_lading")
	_ = badMW.WriteField("shipment_id", "abc")
	fwBad, _ := badMW.CreateFormFile("document", "bl.pdf")
	_, _ = fwBad.Write([]byte("bad"))
	_ = badMW.Close()
	reqBad := httptest.NewRequest("POST", fmt.Sprintf("/api/leads/products/%d/documents", prodA.ID), &badBuf)
	reqBad.Header.Set("Content-Type", badMW.FormDataContentType())
	wBad := httptest.NewRecorder()
	cBad, _ := gin.CreateTestContext(wBad)
	cBad.Request = reqBad
	cBad.Params = gin.Params{{Key: "id", Value: fmt.Sprintf("%d", prodA.ID)}}
	cBad.Set("user_id", uint(25))
	cBad.Set("firm_id", uint(10))
	cBad.Set("role", "employee")
	leadH.UploadProductDocument(cBad)
	if wBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on malformed shipment_id upload, got %d (%s)", wBad.Code, wBad.Body.String())
	}

	// Matching shipment_id succeeds with sha256 + uploaded_by_user_id
	content := "authentic-bl-content"
	sum := sha256.Sum256([]byte(content))
	expectedHash := hex.EncodeToString(sum[:])
	reqOK, _ := buildUploadReq(prodA.ID, shipA.ID, content)
	wOK := httptest.NewRecorder()
	cOK, _ := gin.CreateTestContext(wOK)
	cOK.Request = reqOK
	cOK.Params = gin.Params{{Key: "id", Value: fmt.Sprintf("%d", prodA.ID)}}
	cOK.Set("user_id", uint(25))
	cOK.Set("firm_id", uint(10))
	cOK.Set("role", "employee")
	leadH.UploadProductDocument(cOK)
	if wOK.Code != http.StatusOK {
		t.Fatalf("expected 200 on valid upload, got %d (%s)", wOK.Code, wOK.Body.String())
	}
	var doc models.ProductDocument
	if err := db.First(&doc).Error; err != nil {
		t.Fatalf("find uploaded doc: %v", err)
	}
	if doc.FileSHA256 != expectedHash || doc.UploadedByUserID == nil || *doc.UploadedByUserID != 25 {
		t.Fatalf("unexpected doc metadata: hash=%s uploader=%v", doc.FileSHA256, doc.UploadedByUserID)
	}

	// Employee cannot self-verify own upload
	cSelf, wSelf := phase0Ctx("POST", fmt.Sprintf("/api/leads/documents/%d/verify", doc.ID), nil, 25, 10, "employee")
	cSelf.Params = gin.Params{{Key: "id", Value: fmt.Sprintf("%d", doc.ID)}}
	leadH.VerifyDocument(cSelf)
	if wSelf.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on employee self-verify, got %d", wSelf.Code)
	}

	// Employee cannot override document
	ovBody, _ := json.Marshal(map[string]string{"justification": "trust me"})
	cOvEmp, wOvEmp := phase0Ctx("POST", fmt.Sprintf("/api/leads/documents/%d/override", doc.ID), ovBody, 25, 10, "employee")
	cOvEmp.Params = gin.Params{{Key: "id", Value: fmt.Sprintf("%d", doc.ID)}}
	docH.OverrideDocument(cOvEmp)
	if wOvEmp.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on employee override, got %d", wOvEmp.Code)
	}

	// Manager can override and records verified_by_user_id
	cOvMgr, wOvMgr := phase0Ctx("POST", fmt.Sprintf("/api/leads/documents/%d/override", doc.ID), ovBody, 11, 10, "manager")
	cOvMgr.Params = gin.Params{{Key: "id", Value: fmt.Sprintf("%d", doc.ID)}}
	docH.OverrideDocument(cOvMgr)
	if wOvMgr.Code != http.StatusOK {
		t.Fatalf("expected 200 on manager override, got %d (%s)", wOvMgr.Code, wOvMgr.Body.String())
	}
	db.First(&doc, doc.ID)
	if doc.VerifiedByUserID == nil || *doc.VerifiedByUserID != 11 {
		t.Fatalf("expected verified_by_user_id=11, got %v", doc.VerifiedByUserID)
	}

	// Employee cannot delete an already-verified document (prevents swap-and-reverify),
	// even if an unverified decoy document shares the exact same stage!
	decoy := models.ProductDocument{
		ProductID:  prodA.ID,
		Stage:      doc.Stage,
		DocSlot:    "other",
		FileName:   "decoy.pdf",
		FilePath:   "",
		IsVerified: false,
	}
	if err := db.Create(&decoy).Error; err != nil {
		t.Fatalf("create decoy doc: %v", err)
	}
	cDelEmp, wDelEmp := phase0Ctx("DELETE", fmt.Sprintf("/api/leads/products/%d/documents/%d", prodA.ID, doc.Stage), nil, 25, 10, "employee")
	cDelEmp.Params = gin.Params{
		{Key: "id", Value: fmt.Sprintf("%d", prodA.ID)},
		{Key: "stage", Value: fmt.Sprintf("%d", doc.Stage)},
	}
	leadH.DeleteProductDocument(cDelEmp)
	if wDelEmp.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when employee deletes stage containing verified document + decoy, got %d (%s)", wDelEmp.Code, wDelEmp.Body.String())
	}
	var stillThere int64
	db.Model(&models.ProductDocument{}).Where("id = ?", doc.ID).Count(&stillThere)
	if stillThere != 1 {
		t.Fatalf("verified document was deleted alongside decoy!")
	}

	// Manager CAN delete the verified document
	cDelMgr, wDelMgr := phase0Ctx("DELETE", fmt.Sprintf("/api/leads/products/%d/documents/%d", prodA.ID, doc.Stage), nil, 11, 10, "manager")
	cDelMgr.Params = gin.Params{
		{Key: "id", Value: fmt.Sprintf("%d", prodA.ID)},
		{Key: "stage", Value: fmt.Sprintf("%d", doc.Stage)},
	}
	leadH.DeleteProductDocument(cDelMgr)
	if wDelMgr.Code != http.StatusOK {
		t.Fatalf("expected 200 when manager deletes verified document, got %d (%s)", wDelMgr.Code, wDelMgr.Body.String())
	}
}

func TestPhase0_CreateOverrideBlocksOrphanErrorAndMultibyteBypass(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupPhase0HandlerDB(t)
	h := NewSanctionsHandler(db, nil, nil, nil, nil)

	orphan := models.SanctionsScreeningLog{EntityType: "BUYER", Result: "MATCH", EngineMode: service.EngineModeLive}
	db.Create(&orphan)
	lead := models.Lead{FirmID: 10, UserID: 10, OrganizationName: "Err Corp"}
	db.Create(&lead)
	errLog := models.SanctionsScreeningLog{LeadID: &lead.ID, EntityType: "BUYER", Result: "ERROR", EngineMode: service.EngineModeAPIError}
	db.Create(&errLog)
	possLog := models.SanctionsScreeningLog{LeadID: &lead.ID, EntityType: "BUYER", Result: "POSSIBLE", EngineMode: service.EngineModeLive}
	db.Create(&possLog)

	// Orphan log -> 404
	b1, _ := json.Marshal(map[string]interface{}{
		"screening_log_id":   orphan.ID,
		"decision":           "FALSE_POSITIVE",
		"reason":             strings.Repeat("a", 60),
		"reference_document": "REF-1",
	})
	c1, w1 := phase0Ctx("POST", "/api/compliance/override", b1, 10, 10, "firm_owner")
	h.CreateOverride(c1)
	if w1.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for orphan log override, got %d (%s)", w1.Code, w1.Body.String())
	}

	// ERROR result -> 400
	b2, _ := json.Marshal(map[string]interface{}{
		"screening_log_id": errLog.ID,
		"decision":         "FALSE_POSITIVE",
		"reason":           strings.Repeat("b", 60),
	})
	c2, w2 := phase0Ctx("POST", "/api/compliance/override", b2, 10, 10, "firm_owner")
	h.CreateOverride(c2)
	if w2.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for ERROR log override, got %d (%s)", w2.Code, w2.Body.String())
	}

	// 15 multi-byte runes (30 bytes >= 20, but 15 runes < 20) -> 400
	b3, _ := json.Marshal(map[string]interface{}{
		"screening_log_id": possLog.ID,
		"decision":         "FALSE_POSITIVE",
		"reason":           strings.Repeat("é", 15),
	})
	c3, w3 := phase0Ctx("POST", "/api/compliance/override", b3, 10, 10, "firm_owner")
	h.CreateOverride(c3)
	if w3.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for <20 rune reason, got %d (%s)", w3.Code, w3.Body.String())
	}
}

func TestPhase0_AIVerifyBlocksZeroAISelfVerify(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupPhase0HandlerDB(t)
	leadRepo := repository.NewLeadRepository(db)
	firmRepo := repository.NewFirmRepository(db)
	leadSvc := service.NewLeadService(leadRepo, firmRepo, nil, nil, nil, nil, nil, nil, nil)
	leadH := NewLeadHandler(leadSvc)
	docH := NewDocumentHandler(leadSvc)

	lead := models.Lead{FirmID: 10, UserID: 10, OrganizationName: "Buyer"}
	db.Create(&lead)
	prod := models.LeadProduct{LeadID: lead.ID, ProductName: "Hazmat"}
	db.Create(&prod)
	uploader := uint(25)
	doc := models.ProductDocument{
		ProductID:        prod.ID,
		Stage:            3,
		DocSlot:          "vessel_certificate",
		FileName:         "vc.pdf",
		FilePath:         "",
		UploadedByUserID: &uploader,
	}
	db.Create(&doc)

	// Uploader employee blocked on both LeadHandler & DocumentHandler
	c1, w1 := phase0Ctx("POST", fmt.Sprintf("/api/leads/documents/%d/verify-ai", doc.ID), nil, 25, 10, "employee")
	c1.Params = gin.Params{{Key: "id", Value: fmt.Sprintf("%d", doc.ID)}}
	leadH.AIVerifyDocument(c1)
	if w1.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on employee verify-ai self-verify (leadH), got %d (%s)", w1.Code, w1.Body.String())
	}
	c2, w2 := phase0Ctx("POST", fmt.Sprintf("/api/leads/documents/%d/verify-ai", doc.ID), nil, 25, 10, "employee")
	c2.Params = gin.Params{{Key: "id", Value: fmt.Sprintf("%d", doc.ID)}}
	docH.AIVerifyDocument(c2)
	if w2.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on employee verify-ai self-verify (docH), got %d (%s)", w2.Code, w2.Body.String())
	}

	// Manager succeeds and records verified_by_user_id
	c3, w3 := phase0Ctx("POST", fmt.Sprintf("/api/leads/documents/%d/verify-ai", doc.ID), nil, 11, 10, "manager")
	c3.Params = gin.Params{{Key: "id", Value: fmt.Sprintf("%d", doc.ID)}}
	leadH.AIVerifyDocument(c3)
	if w3.Code != http.StatusOK {
		t.Fatalf("expected 200 on manager verify-ai, got %d (%s)", w3.Code, w3.Body.String())
	}
	db.First(&doc, doc.ID)
	if !doc.IsVerified || doc.VerifiedByUserID == nil || *doc.VerifiedByUserID != 11 {
		t.Fatalf("expected verified_by_user_id=11, got %+v", doc)
	}
}

func TestPhase0_DeleteGeneratedDocRoleAndDraftGuard(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupPhase0HandlerDB(t)
	leadRepo := repository.NewLeadRepository(db)
	docRepo := repository.NewGeneratedDocRepository(db)
	firmRepo := repository.NewFirmRepository(db)
	leadSvc := service.NewLeadService(leadRepo, firmRepo, nil, nil, nil, nil, nil, nil, nil)
	genSvc := service.NewGeneratedDocService(docRepo, leadRepo, firmRepo, leadSvc)
	h := NewGeneratedDocHandler(genSvc, nil)

	draft := models.GeneratedDocument{ProductID: 1, DocType: "CI", Status: "draft", DocData: `{"x":1}`}
	finalDoc := models.GeneratedDocument{ProductID: 1, DocType: "CI", Status: "finalized", DocData: `{"x":1}`}
	db.Create(&draft)
	db.Create(&finalDoc)

	cEmp, wEmp := phase0Ctx("DELETE", fmt.Sprintf("/api/leads/products/generated/%d", draft.ID), nil, 25, 10, "employee")
	cEmp.Params = gin.Params{{Key: "docId", Value: fmt.Sprintf("%d", draft.ID)}}
	h.Delete(cEmp)
	if wEmp.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for employee delete, got %d", wEmp.Code)
	}

	cFin, wFin := phase0Ctx("DELETE", fmt.Sprintf("/api/leads/products/generated/%d", finalDoc.ID), nil, 11, 10, "manager")
	cFin.Params = gin.Params{{Key: "docId", Value: fmt.Sprintf("%d", finalDoc.ID)}}
	h.Delete(cFin)
	if wFin.Code != http.StatusConflict {
		t.Fatalf("expected 409 for finalized delete, got %d (%s)", wFin.Code, wFin.Body.String())
	}

	cOK, wOK := phase0Ctx("DELETE", fmt.Sprintf("/api/leads/products/generated/%d", draft.ID), nil, 11, 10, "manager")
	cOK.Params = gin.Params{{Key: "docId", Value: fmt.Sprintf("%d", draft.ID)}}
	h.Delete(cOK)
	if wOK.Code != http.StatusOK {
		t.Fatalf("expected 200 for draft delete, got %d (%s)", wOK.Code, wOK.Body.String())
	}

	cGarbage, wGarbage := phase0Ctx("DELETE", "/api/leads/products/generated/12abc", nil, 11, 10, "manager")
	cGarbage.Params = gin.Params{{Key: "docId", Value: "12abc"}}
	h.Delete(cGarbage)
	if wGarbage.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for trailing-garbage docId, got %d (%s)", wGarbage.Code, wGarbage.Body.String())
	}
}
