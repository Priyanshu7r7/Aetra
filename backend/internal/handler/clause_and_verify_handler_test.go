package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupClauseVerifyTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.ClauseLibrary{}, &models.ComplianceCertificate{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

func TestClauseLibraryHandler_SanitizesXSSBlocksBuyerAndIsolatesFirms(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupClauseVerifyTestDB(t)
	h := NewClauseLibraryHandler(service.NewClauseLibraryService(repository.NewClauseLibraryRepository(db)))

	// 1. Buyer blocked (403)
	wBuyer := httptest.NewRecorder()
	cBuyer, _ := gin.CreateTestContext(wBuyer)
	cBuyer.Request, _ = http.NewRequest("GET", "/api/clause-library", nil)
	cBuyer.Set("role", "buyer")
	cBuyer.Set("firm_id", uint(1))
	h.GetClauses(cBuyer)
	if wBuyer.Code != http.StatusForbidden {
		t.Fatalf("expected buyer 403, got %d", wBuyer.Code)
	}

	// 2. Firm 1 creates clause with XSS payload -> sanitized cleanly
	payload := map[string]string{
		"clause_title": "Payment Terms",
		"category":     "Payment",
		"content_html": `<script>alert(1)</script><p onclick="evil()"><strong>Net 30</strong> days.</p><img src=x onerror=alert(2)>`,
	}
	raw, _ := json.Marshal(payload)
	wCreate := httptest.NewRecorder()
	cCreate, _ := gin.CreateTestContext(wCreate)
	cCreate.Request, _ = http.NewRequest("POST", "/api/clause-library", bytes.NewReader(raw))
	cCreate.Request.Header.Set("Content-Type", "application/json")
	cCreate.Set("role", "firm_owner")
	cCreate.Set("firm_id", uint(1))
	cCreate.Set("user_id", uint(10))
	h.CreateClause(cCreate)
	if wCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d (%s)", wCreate.Code, wCreate.Body.String())
	}
	var created models.ClauseLibrary
	_ = json.Unmarshal(wCreate.Body.Bytes(), &created)
	if strings.Contains(created.ContentHTML, "script") || strings.Contains(created.ContentHTML, "onclick") || strings.Contains(created.ContentHTML, "onerror") || !strings.Contains(created.ContentHTML, "<strong>Net 30</strong>") {
		t.Fatalf("unexpected sanitized HTML: %q", created.ContentHTML)
	}

	// 3. Oversized content rejected (400)
	bigPayload, _ := json.Marshal(map[string]string{
		"clause_title": "Huge",
		"content_html": "<p>" + strings.Repeat("a", maxClauseHTMLBytes+10) + "</p>",
	})
	wBig := httptest.NewRecorder()
	cBig, _ := gin.CreateTestContext(wBig)
	cBig.Request, _ = http.NewRequest("POST", "/api/clause-library", bytes.NewReader(bigPayload))
	cBig.Request.Header.Set("Content-Type", "application/json")
	cBig.Set("role", "firm_owner")
	cBig.Set("firm_id", uint(1))
	h.CreateClause(cBig)
	if wBig.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for >20KB clause, got %d", wBig.Code)
	}

	// 4. Cross-firm DELETE & UPDATE return 404 (not fake 200)
	wDelOther := httptest.NewRecorder()
	cDelOther, _ := gin.CreateTestContext(wDelOther)
	cDelOther.Request, _ = http.NewRequest("DELETE", "/api/clause-library/"+strconv.Itoa(int(created.ID)), nil)
	cDelOther.Params = gin.Params{{Key: "id", Value: strconv.Itoa(int(created.ID))}}
	cDelOther.Set("role", "firm_owner")
	cDelOther.Set("firm_id", uint(2))
	h.DeleteClause(cDelOther)
	if wDelOther.Code != http.StatusNotFound {
		t.Fatalf("expected cross-firm DELETE 404, got %d", wDelOther.Code)
	}

	updBody, _ := json.Marshal(map[string]string{"clause_title": "Hijacked", "content_html": "<p>Nope</p>"})
	wUpdOther := httptest.NewRecorder()
	cUpdOther, _ := gin.CreateTestContext(wUpdOther)
	cUpdOther.Request, _ = http.NewRequest("PUT", "/api/clause-library/"+strconv.Itoa(int(created.ID)), bytes.NewReader(updBody))
	cUpdOther.Request.Header.Set("Content-Type", "application/json")
	cUpdOther.Params = gin.Params{{Key: "id", Value: strconv.Itoa(int(created.ID))}}
	cUpdOther.Set("role", "firm_owner")
	cUpdOther.Set("firm_id", uint(2))
	h.UpdateClause(cUpdOther)
	if wUpdOther.Code != http.StatusNotFound {
		t.Fatalf("expected cross-firm PUT 404, got %d", wUpdOther.Code)
	}

	// 4b. Firm 1 updates its own clause -> returns reloaded CreatedBy & CreatedAt
	updOwnBody, _ := json.Marshal(map[string]string{
		"clause_title": "Updated Payment Terms",
		"category":     "Payment",
		"content_html": "<p><strong>Net 45</strong> days.</p>",
	})
	wUpdOwn := httptest.NewRecorder()
	cUpdOwn, _ := gin.CreateTestContext(wUpdOwn)
	cUpdOwn.Request, _ = http.NewRequest("PUT", "/api/clause-library/"+strconv.Itoa(int(created.ID)), bytes.NewReader(updOwnBody))
	cUpdOwn.Request.Header.Set("Content-Type", "application/json")
	cUpdOwn.Params = gin.Params{{Key: "id", Value: strconv.Itoa(int(created.ID))}}
	cUpdOwn.Set("role", "firm_owner")
	cUpdOwn.Set("firm_id", uint(1))
	h.UpdateClause(cUpdOwn)
	if wUpdOwn.Code != http.StatusOK {
		t.Fatalf("expected own PUT 200, got %d (%s)", wUpdOwn.Code, wUpdOwn.Body.String())
	}
	var updated models.ClauseLibrary
	_ = json.Unmarshal(wUpdOwn.Body.Bytes(), &updated)
	if updated.CreatedBy != 10 || updated.CreatedAt.IsZero() {
		t.Fatalf("expected reloaded metadata (created_by=10, non-zero created_at), got created_by=%d created_at=%v", updated.CreatedBy, updated.CreatedAt)
	}
	if (models.ClauseLibrary{}).TableName() != "clause_library" {
		t.Fatalf("expected singular TableName clause_library, got %q", (models.ClauseLibrary{}).TableName())
	}

	// 5. Firm 1 deletes its own clause cleanly (200)
	wDelOwn := httptest.NewRecorder()
	cDelOwn, _ := gin.CreateTestContext(wDelOwn)
	cDelOwn.Request, _ = http.NewRequest("DELETE", "/api/clause-library/"+strconv.Itoa(int(created.ID)), nil)
	cDelOwn.Params = gin.Params{{Key: "id", Value: strconv.Itoa(int(created.ID))}}
	cDelOwn.Set("role", "firm_owner")
	cDelOwn.Set("firm_id", uint(1))
	h.DeleteClause(cDelOwn)
	if wDelOwn.Code != http.StatusOK {
		t.Fatalf("expected own DELETE 200, got %d", wDelOwn.Code)
	}
}

func TestVerifyHandler_ValidatesFormatNoCommercialLeakAndAccurateDisclosures(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupClauseVerifyTestDB(t)
	h := NewVerifyHandler(db)

	// 1. Invalid format rejected (400)
	wBad := httptest.NewRecorder()
	cBad, _ := gin.CreateTestContext(wBad)
	cBad.Request, _ = http.NewRequest("GET", "/api/public/verify/cert/not-a-cert", nil)
	cBad.Params = gin.Params{{Key: "certId", Value: "not-a-cert"}}
	h.VerifyCertificate(cBad)
	if wBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid cert ID, got %d", wBad.Code)
	}

	// 2. Unknown valid-format cert returns 404
	w404 := httptest.NewRecorder()
	c404, _ := gin.CreateTestContext(w404)
	c404.Request, _ = http.NewRequest("GET", "/api/public/verify/cert/cert_0123456789abcdef01234567", nil)
	c404.Params = gin.Params{{Key: "certId", Value: "cert_0123456789abcdef01234567"}}
	h.VerifyCertificate(c404)
	if w404.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on missing cert, got %d", w404.Code)
	}

	// 3. Real cert returns privacy-safe cryptographic proof ONLY (no buyer name, product name, or deal price!)
	certID := "cert_abcdef0123456789abcdef01"
	snap, _ := json.Marshal(map[string]any{
		"firm_name":    "Secret Exporter Pvt Ltd",
		"product_name": "Confidential Basmati",
		"contact_name": "Private Buyer Name",
		"target_price": 999999.0,
	})
	_ = db.Create(&models.ComplianceCertificate{
		PublicID:     certID,
		DealID:       1,
		LeadID:       1,
		Sha256Hash:   strings.Repeat("a", 64),
		SnapshotHash: strings.Repeat("b", 64),
		SnapshotData: datatypes.JSON(snap),
		TsaStatus:    "PENDING",
		GeneratedAt:  time.Now().UTC(),
		GeneratedBy:  1,
	}).Error

	wOK := httptest.NewRecorder()
	cOK, _ := gin.CreateTestContext(wOK)
	cOK.Request, _ = http.NewRequest("GET", "/api/public/verify/cert/"+certID, nil)
	cOK.Params = gin.Params{{Key: "certId", Value: certID}}
	h.VerifyCertificate(cOK)
	if wOK.Code != http.StatusOK {
		t.Fatalf("expected 200 on valid cert, got %d (%s)", wOK.Code, wOK.Body.String())
	}
	if wOK.Header().Get("Cache-Control") != "no-store" || wOK.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing security headers: %v", wOK.Header())
	}
	body := wOK.Body.String()
	for _, secret := range []string{"Secret Exporter", "Confidential Basmati", "Private Buyer Name", "999999", "does not natively parse UN resolutions", `"PENDING"`} {
		if strings.Contains(body, secret) {
			t.Fatalf("leaked or outdated field %q found in public verify response: %s", secret, body)
		}
	}
	if !strings.Contains(body, `"tsa_status":"HASH_ONLY"`) || !strings.Contains(body, "UN Security Council") {
		t.Fatalf("expected honest HASH_ONLY status and updated UN SC disclosure, got %s", body)
	}
}

func TestSpaClauseHandler_BlocksBuyerCrossProductIDORAndSanitizesXSS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupClauseVerifyTestDB(t)
	if err := db.AutoMigrate(&models.Lead{}, &models.LeadProduct{}, &models.SpaClauseOverride{}); err != nil {
		t.Fatalf("automigrate spa: %v", err)
	}
	if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS uq_product_clause ON spa_clause_overrides (product_id, clause_key)`).Error; err != nil {
		t.Fatalf("create unique index: %v", err)
	}
	lead1 := models.Lead{FirmID: 1, UserID: 10, ContactName: "Buyer 1", Status: "active"}
	lead2 := models.Lead{FirmID: 2, UserID: 20, ContactName: "Buyer 2", Status: "active"}
	_ = db.Create(&lead1).Error
	_ = db.Create(&lead2).Error
	prod1 := models.LeadProduct{LeadID: lead1.ID, ProductName: "Rice"}
	prod2 := models.LeadProduct{LeadID: lead2.ID, ProductName: "Steel"}
	_ = db.Create(&prod1).Error
	_ = db.Create(&prod2).Error

	h := NewSpaClauseHandler(service.NewSpaClauseService(repository.NewSpaClauseRepository(db)))

	// 1. Buyer blocked (403)
	wBuyer := httptest.NewRecorder()
	cBuyer, _ := gin.CreateTestContext(wBuyer)
	cBuyer.Request, _ = http.NewRequest("GET", "/api/leads/1/products/1/spa-clauses", nil)
	cBuyer.Params = gin.Params{{Key: "id", Value: strconv.Itoa(int(lead1.ID))}, {Key: "productId", Value: strconv.Itoa(int(prod1.ID))}}
	cBuyer.Set("role", "buyer")
	cBuyer.Set("firm_id", uint(1))
	h.GetOverrides(cBuyer)
	if wBuyer.Code != http.StatusForbidden {
		t.Fatalf("expected buyer 403, got %d", wBuyer.Code)
	}

	// 2. Cross-tenant IDOR: Firm 1 passes its own lead1 ID with Firm 2's prod2 ID -> 404
	wIDOR := httptest.NewRecorder()
	cIDOR, _ := gin.CreateTestContext(wIDOR)
	cIDOR.Request, _ = http.NewRequest("PUT", "/api/leads/1/products/2/spa-clauses/custom_1", bytes.NewReader([]byte(`{"clause_title":"Hijack","content_html":"<p>x</p>"}`)))
	cIDOR.Request.Header.Set("Content-Type", "application/json")
	cIDOR.Params = gin.Params{{Key: "id", Value: strconv.Itoa(int(lead1.ID))}, {Key: "productId", Value: strconv.Itoa(int(prod2.ID))}, {Key: "clauseKey", Value: "custom_1"}}
	cIDOR.Set("role", "firm_owner")
	cIDOR.Set("firm_id", uint(1))
	h.UpsertOverride(cIDOR)
	if wIDOR.Code != http.StatusNotFound {
		t.Fatalf("expected IDOR 404, got %d (%s)", wIDOR.Code, wIDOR.Body.String())
	}

	// 3. Invalid clause_key rejected (400)
	wKey := httptest.NewRecorder()
	cKey, _ := gin.CreateTestContext(wKey)
	cKey.Request, _ = http.NewRequest("PUT", "/api/leads/1/products/1/spa-clauses/bad!key", bytes.NewReader([]byte(`{"content_html":"<p>x</p>"}`)))
	cKey.Request.Header.Set("Content-Type", "application/json")
	cKey.Params = gin.Params{{Key: "id", Value: strconv.Itoa(int(lead1.ID))}, {Key: "productId", Value: strconv.Itoa(int(prod1.ID))}, {Key: "clauseKey", Value: "bad!key"}}
	cKey.Set("role", "firm_owner")
	cKey.Set("firm_id", uint(1))
	h.UpsertOverride(cKey)
	if wKey.Code != http.StatusBadRequest {
		t.Fatalf("expected bad clauseKey 400, got %d", wKey.Code)
	}

	// 4. Valid write with XSS payload -> sanitized cleanly, TipTap blockquote preserved
	body := `{"clause_title":"Delivery","content_html":"<script>alert(1)</script><blockquote onclick='x()'><p>FOB <strong>Mumbai</strong></p></blockquote>","is_default":false}`
	wOK := httptest.NewRecorder()
	cOK, _ := gin.CreateTestContext(wOK)
	cOK.Request, _ = http.NewRequest("PUT", "/api/leads/1/products/1/spa-clauses/custom_1", bytes.NewReader([]byte(body)))
	cOK.Request.Header.Set("Content-Type", "application/json")
	cOK.Params = gin.Params{{Key: "id", Value: strconv.Itoa(int(lead1.ID))}, {Key: "productId", Value: strconv.Itoa(int(prod1.ID))}, {Key: "clauseKey", Value: "custom_1"}}
	cOK.Set("role", "firm_owner")
	cOK.Set("firm_id", uint(1))
	h.UpsertOverride(cOK)
	if wOK.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", wOK.Code, wOK.Body.String())
	}
	var saved models.SpaClauseOverride
	_ = json.Unmarshal(wOK.Body.Bytes(), &saved)
	if strings.Contains(saved.ContentHTML, "script") || strings.Contains(saved.ContentHTML, "onclick") || !strings.Contains(saved.ContentHTML, "<blockquote><p>FOB <strong>Mumbai</strong></p></blockquote>") {
		t.Fatalf("unexpected sanitized SPA HTML: %q", saved.ContentHTML)
	}
}
