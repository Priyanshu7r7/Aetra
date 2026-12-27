package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupHandlerSSOTTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open sqlite in-memory db: %v", err)
	}
	if err := db.AutoMigrate(
		&models.FirmProfile{},
		&models.Lead{},
		&models.LeadProduct{},
		&models.Shipment{},
		&models.ShipmentLineItem{},
		&models.DealActivity{},
		&models.ProductStageHistory{},
		&models.DealCosts{},
		&models.LcComplianceRecord{},
		&models.ProductDocument{},
		&models.GeneratedDocument{},
	); err != nil {
		t.Fatalf("failed to automigrate models: %v", err)
	}
	_ = db.Exec("DROP INDEX IF EXISTS idx_shipments_firm_bl").Error
	return db
}

func TestDocumentAndWorkspaceSSOTEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupHandlerSSOTTestDB(t)

	// Seed deterministic multi-shipment deal
	firm := models.FirmProfile{UserID: 7, CompanyName: "Aetra Exports", FirmCountry: "IN"}
	if err := db.Create(&firm).Error; err != nil {
		t.Fatalf("seed firm: %v", err)
	}
	lead := models.Lead{FirmID: 7, UserID: 7, OrganizationName: "Global Importers Pty", ContactName: "Alice", BuyerCountry: "AU"}
	if err := db.Create(&lead).Error; err != nil {
		t.Fatalf("seed lead: %v", err)
	}
	product := models.LeadProduct{
		LeadID:             lead.ID,
		ProductName:        "Industrial Solvent",
		HsCode:             "290511",
		OriginCountry:      "IN",
		DestinationCountry: "AU",
		PaymentMethod:      "Letter of Credit",
		Incoterm:           "CIF",
		TransportMode:      "Sea",
		PipelineStage:      6,
	}
	if err := db.Create(&product).Error; err != nil {
		t.Fatalf("seed product: %v", err)
	}
	s1 := models.Shipment{FirmID: 7, ProductID: &product.ID, ShipmentSeq: 1, ShipmentCode: "A", BlNumber: "BL-SSOT-1", TransportMode: "Sea"}
	s2 := models.Shipment{FirmID: 7, ProductID: &product.ID, ShipmentSeq: 2, ShipmentCode: "B", BlNumber: "BL-SSOT-2", TransportMode: "Sea"}
	if err := db.Create(&s1).Error; err != nil {
		t.Fatalf("seed s1: %v", err)
	}
	if err := db.Create(&s2).Error; err != nil {
		t.Fatalf("seed s2: %v", err)
	}

	now := time.Now()
	// Seed alias upload on S1, master upload LC, and one unassigned legacy generated PackingList
	if err := db.Create(&models.ProductDocument{
		ProductID:  product.ID,
		ShipmentID: &s1.ID,
		Stage:      3,
		DocSlot:    "certificate_of_analysis", // alias -> "coa"
		FileName:   "s1_coa.pdf",
		FilePath:   "https://cdn.example/s1_coa.pdf",
		IsVerified: true,
		CreatedAt:  now,
	}).Error; err != nil {
		t.Fatalf("seed s1 upload: %v", err)
	}
	if err := db.Create(&models.ProductDocument{
		ProductID:  product.ID,
		ShipmentID: nil,
		Stage:      2,
		DocSlot:    "lc",
		FileName:   "master_lc.pdf",
		FilePath:   "https://cdn.example/master_lc.pdf",
		IsVerified: true,
		CreatedAt:  now,
	}).Error; err != nil {
		t.Fatalf("seed lc upload: %v", err)
	}
	legacyPL := models.GeneratedDocument{
		ProductID:  product.ID,
		ShipmentID: nil, // pre-split legacy doc
		DocType:    "PackingList",
		DocNumber:  "PL-0001",
		Version:    1,
		Status:     "final",
	}
	if err := db.Create(&legacyPL).Error; err != nil {
		t.Fatalf("seed legacy PL: %v", err)
	}

	leadRepo := repository.NewLeadRepository(db)
	firmRepo := repository.NewFirmRepository(db)
	leadSvc := service.NewLeadService(leadRepo, firmRepo, nil, nil, nil, nil, nil, nil, nil)
	docHandler := NewDocumentHandler(leadSvc)
	catalogHandler := NewCatalogHandler()

	r := gin.New()
	r.GET("/api/documents/catalog", catalogHandler.GetCatalog)
	r.GET("/api/leads/products/:id/workspace-documents", docHandler.GetWorkspaceDocuments)
	r.GET("/api/leads/products/:id/documents/vault", docHandler.GetVaultDocuments)
	r.POST("/api/leads/products/:id/documents", docHandler.UploadProductDocument)
	r.POST("/api/leads/products/:id/documents/:docId/assign-shipment", docHandler.AssignDocumentShipment)

	t.Run("Catalog endpoint separates generated (21) vs unified (?include_uploads=true)", func(t *testing.T) {
		reqDefault, _ := http.NewRequest(http.MethodGet, "/api/documents/catalog", nil)
		respDefault := httptest.NewRecorder()
		r.ServeHTTP(respDefault, reqDefault)
		if respDefault.Code != http.StatusOK {
			t.Fatalf("catalog default expected 200, got %d", respDefault.Code)
		}
		var bodyDefault struct {
			Total int `json:"total"`
		}
		if err := json.Unmarshal(respDefault.Body.Bytes(), &bodyDefault); err != nil {
			t.Fatalf("parse catalog default: %v", err)
		}
		if bodyDefault.Total != 24 {
			t.Errorf("expected 24 generated catalog entries, got %d", bodyDefault.Total)
		}

		reqUnified, _ := http.NewRequest(http.MethodGet, "/api/documents/catalog?include_uploads=true", nil)
		respUnified := httptest.NewRecorder()
		r.ServeHTTP(respUnified, reqUnified)
		var bodyUnified struct {
			Total int `json:"total"`
		}
		if err := json.Unmarshal(respUnified.Body.Bytes(), &bodyUnified); err != nil {
			t.Fatalf("parse catalog unified: %v", err)
		}
		if bodyUnified.Total <= 50 {
			t.Errorf("expected unified catalog > 50 entries, got %d", bodyUnified.Total)
		}
	})

	t.Run("Upload rejects missing shipment_id on multi-shipment shipment-scoped slot", func(t *testing.T) {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		_ = w.WriteField("stage", "4")
		_ = w.WriteField("doc_slot", "shipping_bill")
		fw, _ := w.CreateFormFile("document", "sb.pdf")
		_, _ = fw.Write([]byte("%PDF-1.4 test"))
		w.Close()

		req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("/api/leads/products/%d/documents", product.ID), &buf)
		req.Header.Set("Content-Type", w.FormDataContentType())
		resp := httptest.NewRecorder()
		r.ServeHTTP(resp, req)
		if resp.Code != http.StatusBadRequest {
			t.Fatalf("expected HTTP 400 when omitting shipment_id for multi-shipment upload, got %d: %s", resp.Code, resp.Body.String())
		}
	})

	t.Run("Localhost upload succeeds when r2Service is nil and syncs immediately into workspace-documents", func(t *testing.T) {
		t.Chdir(t.TempDir())
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		_ = w.WriteField("stage", "6")
		_ = w.WriteField("doc_slot", "sds") // alias -> msds (valid for HS 290511 solvent)
		_ = w.WriteField("shipment_id", fmt.Sprintf("%d", s1.ID))
		fw, _ := w.CreateFormFile("document", "msds_s1.pdf")
		_, _ = fw.Write([]byte("%PDF-1.4 local msds test"))
		w.Close()

		req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("/api/leads/products/%d/documents", product.ID), &buf)
		req.Header.Set("Content-Type", w.FormDataContentType())
		resp := httptest.NewRecorder()
		r.ServeHTTP(resp, req)
		if resp.Code != http.StatusOK {
			t.Fatalf("expected HTTP 200 on local fallback upload, got %d: %s", resp.Code, resp.Body.String())
		}
		var uploaded models.ProductDocument
		if err := json.Unmarshal(resp.Body.Bytes(), &uploaded); err != nil {
			t.Fatalf("parse uploaded doc: %v", err)
		}
		if uploaded.DocSlot != "msds" {
			t.Errorf("expected canonical doc_slot=msds, got %q", uploaded.DocSlot)
		}
		if !strings.HasPrefix(uploaded.FilePath, "/uploads/") {
			t.Errorf("expected local /uploads/ path when r2Service is nil, got %q", uploaded.FilePath)
		}
		t.Cleanup(func() {
			_ = os.Remove("." + uploaded.FilePath)
		})

		wsReq, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("/api/leads/products/%d/workspace-documents", product.ID), nil)
		wsResp := httptest.NewRecorder()
		r.ServeHTTP(wsResp, wsReq)
		var state service.WorkspaceDocumentState
		_ = json.Unmarshal(wsResp.Body.Bytes(), &state)

		var s1Msds, s2Msds string
		for _, pg := range state.ShipmentVaults[0].Phases {
			for _, c := range pg.Docs {
				if c.Key == "msds" {
					s1Msds = c.Status
				}
			}
		}
		for _, pg := range state.ShipmentVaults[1].Phases {
			for _, c := range pg.Docs {
				if c.Key == "msds" {
					s2Msds = c.Status
				}
			}
		}
		if s1Msds != "uploaded" || s2Msds != "missing" {
			t.Errorf("expected S1 msds=uploaded and S2=missing, got S1=%q S2=%q", s1Msds, s2Msds)
		}
	})

	t.Run("Vault endpoint isolates shipment documents and normalizes slot aliases", func(t *testing.T) {
		reqS1, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("/api/leads/products/%d/documents/vault?shipment_id=%d", product.ID, s1.ID), nil)
		respS1 := httptest.NewRecorder()
		r.ServeHTTP(respS1, reqS1)
		if respS1.Code != http.StatusOK {
			t.Fatalf("vault S1 expected 200, got %d", respS1.Code)
		}
		var vaultS1 map[string]models.ProductDocument
		if err := json.Unmarshal(respS1.Body.Bytes(), &vaultS1); err != nil {
			t.Fatalf("parse vault S1: %v", err)
		}
		if _, ok := vaultS1["coa"]; !ok {
			t.Errorf("expected S1 vault to contain canonical slot 'coa'")
		}
		if _, ok := vaultS1["lc"]; !ok {
			t.Errorf("expected S1 vault to contain order-scoped slot 'lc'")
		}

		reqS2, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("/api/leads/products/%d/documents/vault?shipment_id=%d", product.ID, s2.ID), nil)
		respS2 := httptest.NewRecorder()
		r.ServeHTTP(respS2, reqS2)
		var vaultS2 map[string]models.ProductDocument
		_ = json.Unmarshal(respS2.Body.Bytes(), &vaultS2)
		if _, ok := vaultS2["coa"]; ok {
			t.Errorf("S2 vault leaked S1 'coa' document")
		}
		if _, ok := vaultS2["lc"]; !ok {
			t.Errorf("expected S2 vault to inherit order-scoped slot 'lc'")
		}
	})

	t.Run("Workspace-documents SSOT projection + legacy assign-shipment workflow", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("/api/leads/products/%d/workspace-documents", product.ID), nil)
		resp := httptest.NewRecorder()
		r.ServeHTTP(resp, req)
		if resp.Code != http.StatusOK {
			t.Fatalf("workspace-documents expected 200, got %d: %s", resp.Code, resp.Body.String())
		}

		var state service.WorkspaceDocumentState
		if err := json.Unmarshal(resp.Body.Bytes(), &state); err != nil {
			t.Fatalf("parse workspace state: %v", err)
		}
		if state.UnassignedCount != 1 {
			t.Errorf("expected unassigned_count=1 for legacy PackingList, got %d", state.UnassignedCount)
		}
		if len(state.MasterPhases) != 2 || len(state.ShipmentVaults) != 2 {
			t.Fatalf("expected 2 master phases and 2 shipment vaults, got %d master / %d vaults", len(state.MasterPhases), len(state.ShipmentVaults))
		}
		// Verify chronological phases 3..7 on shipment vaults
		for i, pg := range state.ShipmentVaults[0].Phases {
			if pg.Phase != i+3 {
				t.Errorf("expected phase %d at index %d, got %d", i+3, i, pg.Phase)
			}
		}

		// Assign legacy PackingList -> Shipment #2
		payload, _ := json.Marshal(map[string]interface{}{
			"shipment_id": s2.ID,
			"source_type": "generated",
		})
		assignReq, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("/api/leads/products/%d/documents/%d/assign-shipment", product.ID, legacyPL.ID), bytes.NewReader(payload))
		assignReq.Header.Set("Content-Type", "application/json")
		assignResp := httptest.NewRecorder()
		r.ServeHTTP(assignResp, assignReq)
		if assignResp.Code != http.StatusOK {
			t.Fatalf("assign-shipment expected 200, got %d: %s", assignResp.Code, assignResp.Body.String())
		}

		// Re-query workspace-documents and verify unassigned_count=0 & Shipment #2 has PackingList=final
		reqAfter, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("/api/leads/products/%d/workspace-documents", product.ID), nil)
		respAfter := httptest.NewRecorder()
		r.ServeHTTP(respAfter, reqAfter)
		var after service.WorkspaceDocumentState
		_ = json.Unmarshal(respAfter.Body.Bytes(), &after)
		if after.UnassignedCount != 0 {
			t.Errorf("expected unassigned_count=0 after assignment, got %d", after.UnassignedCount)
		}

		var s1PLStatus, s2PLStatus string
		for _, c := range after.ShipmentVaults[0].Phases[0].Docs {
			if c.Key == "packing_list" {
				s1PLStatus = c.Status
			}
		}
		for _, c := range after.ShipmentVaults[1].Phases[0].Docs {
			if c.Key == "packing_list" {
				s2PLStatus = c.Status
			}
		}
		if s1PLStatus != "missing" || s2PLStatus != "final" {
			t.Errorf("expected S1 packing_list=missing and S2 packing_list=final, got S1=%q S2=%q", s1PLStatus, s2PLStatus)
		}
	})
}
