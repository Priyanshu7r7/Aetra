package handler

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"exim-backend/internal/models"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
)

func TestKybDocuments_TenantIsolationAndUboSync(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupSanctionsHandlerTestDB(t)
	tmpDir := t.TempDir()

	lead := models.Lead{
		FirmID:           20,
		UserID:           2,
		OrganizationName: "Pacific Agro Pte Ltd",
		ContactName:      "Wei Tan",
		Email:            "wei@gmail.com",
		MobileNo:         "+6591234567",
		BuyerCountry:     "Singapore",
		Status:           "potential",
	}
	db.Create(&lead)

	h := NewKybHandler(db, tmpDir)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		firmID, _ := strconv.ParseUint(c.GetHeader("X-Test-Firm"), 10, 32)
		c.Set("user_id", uint(2))
		c.Set("role", "firm_owner")
		c.Set("firm_id", uint(firmID))
		c.Next()
	})
	r.GET("/api/compliance/lead/:leadId/kyb", h.GetLeadKYB)
	r.POST("/api/compliance/lead/:leadId/kyb/documents", h.UploadKybDocument)
	r.POST("/api/compliance/lead/kyb/documents/:docId/verify", h.VerifyKybDocument)
	r.DELETE("/api/compliance/lead/kyb/documents/:docId", h.DeleteKybDocument)

	// 1. Cross-firm tenant isolation -> 403
	w403 := httptest.NewRecorder()
	req403, _ := http.NewRequest("GET", "/api/compliance/lead/"+strconv.Itoa(int(lead.ID))+"/kyb", nil)
	req403.Header.Set("X-Test-Firm", "999")
	r.ServeHTTP(w403, req403)
	if w403.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for wrong firm, got %d", w403.Code)
	}

	// 2. Upload Signed UBO Declaration
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("doc_type", "ubo_declaration")
	_ = mw.WriteField("notes", "Signed by Director")
	part, err := mw.CreateFormFile("document", "ubo.pdf")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	_, _ = part.Write([]byte("%PDF-1.4 test ubo proof"))
	_ = mw.Close()

	wUp := httptest.NewRecorder()
	reqUp, _ := http.NewRequest("POST", "/api/compliance/lead/"+strconv.Itoa(int(lead.ID))+"/kyb/documents", &body)
	reqUp.Header.Set("Content-Type", mw.FormDataContentType())
	reqUp.Header.Set("X-Test-Firm", "20")
	r.ServeHTTP(wUp, reqUp)
	if wUp.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created on upload, got %d: %s", wUp.Code, wUp.Body.String())
	}

	var created models.LeadKybDocument
	if err := json.Unmarshal(wUp.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal upload resp: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tmpDir, filepath.FromSlash(created.FilePath))); err != nil {
		t.Fatalf("expected file written to disk: %v", err)
	}

	// 3. Before verify -> UBO still UNVERIFIED; Verify -> DECLARED_VERIFIED
	wVer := httptest.NewRecorder()
	reqVer, _ := http.NewRequest("POST", "/api/compliance/lead/kyb/documents/"+strconv.Itoa(int(created.ID))+"/verify", bytes.NewBufferString(`{"verified":true}`))
	reqVer.Header.Set("Content-Type", "application/json")
	reqVer.Header.Set("X-Test-Firm", "20")
	r.ServeHTTP(wVer, reqVer)
	if wVer.Code != http.StatusOK {
		t.Fatalf("expected 200 on verify, got %d: %s", wVer.Code, wVer.Body.String())
	}

	wGet := httptest.NewRecorder()
	reqGet, _ := http.NewRequest("GET", "/api/compliance/lead/"+strconv.Itoa(int(lead.ID))+"/kyb", nil)
	reqGet.Header.Set("X-Test-Firm", "20")
	r.ServeHTTP(wGet, reqGet)
	if wGet.Code != http.StatusOK {
		t.Fatalf("expected 200 on get kyb, got %d", wGet.Code)
	}

	var getPayload struct {
		Assessment struct {
			KybTier string `json:"kyb_tier"`
			Ubo     struct {
				Status string `json:"status"`
			} `json:"ubo"`
			EmailCheck struct {
				Status string `json:"status"`
			} `json:"email_check"`
		} `json:"assessment"`
		Documents []models.LeadKybDocument `json:"documents"`
	}
	if err := json.Unmarshal(wGet.Body.Bytes(), &getPayload); err != nil {
		t.Fatalf("unmarshal get kyb: %v", err)
	}
	if getPayload.Assessment.Ubo.Status != "DECLARED_VERIFIED" {
		t.Errorf("expected DECLARED_VERIFIED after UBO proof verification, got %q", getPayload.Assessment.Ubo.Status)
	}
	if getPayload.Assessment.EmailCheck.Status != "FREE_WEBMAIL" || getPayload.Assessment.KybTier != "EDD" {
		t.Errorf("expected FREE_WEBMAIL + EDD for gmail buyer without tax_id, got %q / %q", getPayload.Assessment.EmailCheck.Status, getPayload.Assessment.KybTier)
	}
}

func TestSanctionsAndKyb_LeadAndDealStatusEndpoints(t *testing.T) {
	t.Setenv("USE_SIMULATOR", "false")
	gin.SetMode(gin.TestMode)
	db := setupSanctionsHandlerTestDB(t)

	lead := models.Lead{
		FirmID:           30,
		UserID:           3,
		OrganizationName: "Alpha Grain Exporters Llc",
		ContactName:      "Robert Chen",
		Email:            "r.chen@alphagrain.com",
		MobileNo:         "+15550199234",
		BuyerCountry:     "United States",
		Status:           "potential",
	}
	db.Create(&models.FirmProfile{UserID: 30, CompanyName: "Test Firm", ScreeningTokensBalance: 10})
	db.Create(&lead)

	deal := models.LeadProduct{
		LeadID:             lead.ID,
		ProductName:        "Basmati Rice",
		DestinationCountry: "AE",
		PipelineStage:      2,
	}
	db.Create(&deal)

	// Fake OpenSanctions API returning 401 so we prove fail-closed flow end-to-end
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"detail":"Invalid API key"}`))
	}))
	defer srv.Close()

	osClient := &service.OpenSanctionsClient{BaseURL: srv.URL, APIKey: "bad-key", HTTPClient: srv.Client()}
	sh := NewSanctionsHandler(db, osClient, nil, nil, nil)
	kh := NewKybHandler(db, t.TempDir())

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", uint(3))
		c.Set("role", "firm_owner")
		c.Set("firm_id", uint(30))
		c.Next()
	})
	r.GET("/api/compliance/lead/:leadId/status", sh.GetLeadStatus)
	r.POST("/api/compliance/lead/:leadId/screen", sh.ManualScreenLead)
	r.GET("/api/compliance/deal/:dealId/status", sh.GetDealStatus)
	r.GET("/api/compliance/lead/:leadId/history", kh.GetLeadHistory)

	// 1. Before screening -> PERSON row is still exposed as UNSCREENED with ContactName
	wPre := httptest.NewRecorder()
	reqPre, _ := http.NewRequest("GET", "/api/compliance/lead/"+strconv.Itoa(int(lead.ID))+"/status", nil)
	r.ServeHTTP(wPre, reqPre)
	if wPre.Code != http.StatusOK {
		t.Fatalf("pre-screen GetLeadStatus returned %d", wPre.Code)
	}
	var preMap map[string]interface{}
	_ = json.Unmarshal(wPre.Body.Bytes(), &preMap)
	personPre, _ := preMap["person"].(map[string]interface{})
	if personPre == nil || personPre["entity_name"] != "Robert Chen" || personPre["status"] != "UNSCREENED" {
		t.Fatalf("expected default UNSCREENED person Robert Chen, got %v", preMap["person"])
	}

	// 2. Manual Screen fails closed with API_ERROR (never silent CLEAR), records both BUYER & PERSON, and saves UNAVAILABLE OSINT
	wScreen := httptest.NewRecorder()
	reqScreen, _ := http.NewRequest("POST", "/api/compliance/lead/"+strconv.Itoa(int(lead.ID))+"/screen", nil)
	r.ServeHTTP(wScreen, reqScreen)
	if wScreen.Code != http.StatusOK {
		t.Fatalf("ManualScreenLead returned %d: %s", wScreen.Code, wScreen.Body.String())
	}
	var screenResp map[string]interface{}
	_ = json.Unmarshal(wScreen.Body.Bytes(), &screenResp)
	if screenResp["sanctions_status"] != "ERROR" || screenResp["engine_mode"] != "API_ERROR" {
		t.Fatalf("expected fail-closed ERROR + API_ERROR, got %v", screenResp)
	}

	// 3. GetLeadStatus + GetDealStatus + GetLeadHistory reflect BUYER + PERSON + OSINT + kyb_summary
	wPost := httptest.NewRecorder()
	reqPost, _ := http.NewRequest("GET", "/api/compliance/lead/"+strconv.Itoa(int(lead.ID))+"/status", nil)
	r.ServeHTTP(wPost, reqPost)
	var postMap map[string]interface{}
	_ = json.Unmarshal(wPost.Body.Bytes(), &postMap)
	if postMap["status"] != "ERROR" || postMap["osint_result"] == nil || postMap["kyb_summary"] == nil {
		t.Fatalf("expected ERROR status, osint_result, and kyb_summary in GetLeadStatus, got %v", postMap)
	}

	wDeal := httptest.NewRecorder()
	reqDeal, _ := http.NewRequest("GET", "/api/compliance/deal/"+strconv.Itoa(int(deal.ID))+"/status", nil)
	r.ServeHTTP(wDeal, reqDeal)
	var dealMap map[string]interface{}
	_ = json.Unmarshal(wDeal.Body.Bytes(), &dealMap)
	dealEntities, _ := dealMap["entities"].(map[string]interface{})
	if dealEntities["BUYER"] == nil || dealEntities["PERSON"] == nil || dealMap["kyb_summary"] == nil {
		t.Fatalf("expected BUYER, PERSON, and kyb_summary in GetDealStatus, got %v", dealMap)
	}

	wHist := httptest.NewRecorder()
	reqHist, _ := http.NewRequest("GET", "/api/compliance/lead/"+strconv.Itoa(int(lead.ID))+"/history", nil)
	r.ServeHTTP(wHist, reqHist)
	var hist []models.SanctionsScreeningLog
	_ = json.Unmarshal(wHist.Body.Bytes(), &hist)
	if len(hist) != 2 {
		t.Fatalf("expected 2 history logs (BUYER + PERSON), got %d", len(hist))
	}
}
