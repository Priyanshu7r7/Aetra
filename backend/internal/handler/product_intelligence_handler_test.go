package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"exim-backend/internal/authz"
	"exim-backend/internal/models"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestProductIntelligenceHandler_BlocksCrossFirmAccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.Lead{}, &models.LeadProduct{}, &models.FirmProfile{}, &models.TradeIntelligenceCache{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	lead := models.Lead{FirmID: 100, UserID: 100, OrganizationName: "Victim Corp", ContactName: "Alice"}
	if err := db.Create(&lead).Error; err != nil {
		t.Fatalf("seed lead: %v", err)
	}
	prod := models.LeadProduct{LeadID: lead.ID, ProductName: "Rice", HsCode: "100630", OriginCountry: "IN", DestinationCountry: "AE"}
	if err := db.Create(&prod).Error; err != nil {
		t.Fatalf("seed product: %v", err)
	}

	svc := service.NewProductIntelligenceService(db, nil, nil, service.NewFtaService(db, nil), service.NewAdvisoryEPingServiceWithClient(db, nil))
	h := NewProductIntelligenceHandler(db, svc)

	r := gin.New()
	r.GET("/api/products/:id/intelligence", func(c *gin.Context) {
		c.Set("role", "firm_owner")
		c.Set("firm_id", uint(999)) // Attacker firm
		h.GetProductIntelligence(c)
	})
	r.GET("/api/products/:id/intelligence/snapshots", func(c *gin.Context) {
		c.Set("role", "firm_owner")
		c.Set("firm_id", uint(999))
		h.ListSnapshots(c)
	})
	r.POST("/api/products/:id/intelligence/snapshots", func(c *gin.Context) {
		c.Set("role", "firm_owner")
		c.Set("firm_id", uint(999))
		h.SaveSnapshot(c)
	})
	r.POST("/api/products/:id/intelligence/apply-to-pnl", func(c *gin.Context) {
		c.Set("role", "firm_owner")
		c.Set("firm_id", uint(999))
		h.ApplyToPnL(c)
	})
	r.GET("/api/products/:id/intelligence/origin-declaration", func(c *gin.Context) {
		c.Set("role", "firm_owner")
		c.Set("firm_id", uint(999))
		h.GetOriginDeclaration(c)
	})
	r.PUT("/api/products/:id/intelligence/origin-declaration", func(c *gin.Context) {
		c.Set("role", "firm_owner")
		c.Set("firm_id", uint(999))
		h.UpsertOriginDeclaration(c)
	})

	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/products/1/intelligence"},
		{http.MethodGet, "/api/products/1/intelligence/snapshots"},
		{http.MethodPost, "/api/products/1/intelligence/snapshots"},
		{http.MethodPost, "/api/products/1/intelligence/apply-to-pnl"},
		{http.MethodGet, "/api/products/1/intelligence/origin-declaration"},
		{http.MethodPut, "/api/products/1/intelligence/origin-declaration"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403 Forbidden for cross-firm %s %s, got %d (%s)", tc.method, tc.path, w.Code, w.Body.String())
		}
	}
}

func TestProductIntelligenceHandler_TeamPrivateAndPaywallEnforcement(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(
		&models.User{},
		&models.Lead{},
		&models.LeadProduct{},
		&models.FirmProfile{},
		&models.TokenTransaction{},
		&models.TradeIntelligenceCache{},
		&models.IntelPayloadBlob{},
		&models.DealIntelUnlock{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	owner := models.User{Name: "Owner", Email: "o@pi.test", Role: "firm_owner"}
	db.Create(&owner)
	empA := models.User{Name: "Alice", Email: "a@pi.test", Role: "employee", FirmID: &owner.ID}
	empB := models.User{Name: "Bob", Email: "b@pi.test", Role: "employee", FirmID: &owner.ID}
	db.Create(&empA)
	db.Create(&empB)
	fp := models.FirmProfile{UserID: owner.ID, CompanyName: "Test Firm"}
	db.Create(&fp)
	db.Model(&fp).Update("screening_tokens_balance", 0)

	lead := models.Lead{FirmID: owner.ID, UserID: empA.ID, OrganizationName: "Buyer A", ContactName: "Buyer A"}
	db.Create(&lead)
	prod := models.LeadProduct{LeadID: lead.ID, FirmID: owner.ID, OwnerUserID: &empA.ID, ProductName: "Rice", HsCode: "100630", OriginCountry: "IN", DestinationCountry: "AE"}
	db.Create(&prod)

	svc := service.NewProductIntelligenceService(db, nil, nil, service.NewFtaService(db, nil), service.NewAdvisoryEPingServiceWithClient(db, nil))
	h := NewProductIntelligenceHandler(db, svc)

	makeRouter := func(scope authz.AccessScope) *gin.Engine {
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("access_scope", scope)
			c.Set("user_id", scope.UserID)
			c.Set("firm_id", scope.FirmID)
			c.Set("role", scope.Role)
			c.Next()
		})
		r.GET("/api/products/:id/intelligence", h.GetProductIntelligence)
		r.POST("/api/products/:id/intelligence/unlock", h.UnlockProductIntelligence)
		r.GET("/api/products/:id/intelligence/report.pdf", h.DownloadReportPDF)
		r.POST("/api/products/:id/intelligence/select-hs", h.SelectExactHS)
		r.POST("/api/products/:id/intelligence/snapshots", h.SaveSnapshot)
		r.POST("/api/products/:id/intelligence/apply-to-pnl", h.ApplyToPnL)
		return r
	}

	// 1. Cross-employee in team_private MUST be blocked with 403 on all endpoints.
	rBob := makeRouter(authz.AccessScope{FirmID: owner.ID, UserID: empB.ID, Role: "employee", Mode: authz.VisibilityTeamPrivate, AllowedUserIDs: []uint{empB.ID}})
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/products/1/intelligence"},
		{http.MethodPost, "/api/products/1/intelligence/unlock"},
		{http.MethodGet, "/api/products/1/intelligence/report.pdf"},
	} {
		w := httptest.NewRecorder()
		rBob.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for team_private cross-employee %s %s, got %d", tc.method, tc.path, w.Code)
		}
	}

	// 2. Owner on un-unlocked deal gets 200 status-only on GET and 402 on unlock + all sibling bypass routes.
	rOwner := makeRouter(authz.AccessScope{FirmID: owner.ID, UserID: owner.ID, Role: "firm_owner", Mode: authz.VisibilityTeamPrivate, Unrestricted: true})
	wStatus := httptest.NewRecorder()
	rOwner.ServeHTTP(wStatus, httptest.NewRequest(http.MethodGet, "/api/products/1/intelligence", nil))
	if wStatus.Code != http.StatusOK {
		t.Fatalf("expected 200 status check, got %d: %s", wStatus.Code, wStatus.Body.String())
	}
	var access service.ProductIntelAccessResponse
	if err := json.Unmarshal(wStatus.Body.Bytes(), &access); err != nil {
		t.Fatalf("decode access: %v", err)
	}
	if access.Unlocked || access.TokensBalance != 0 || access.TokenCost != 1 || access.Intelligence != nil {
		t.Fatalf("expected locked status-only response, got %+v", access)
	}

	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/api/products/1/intelligence/unlock"},
		{http.MethodGet, "/api/products/1/intelligence/report.pdf"},
		{http.MethodPost, "/api/products/1/intelligence/select-hs"},
		{http.MethodPost, "/api/products/1/intelligence/snapshots"},
		{http.MethodPost, "/api/products/1/intelligence/apply-to-pnl"},
	} {
		w := httptest.NewRecorder()
		rOwner.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != http.StatusPaymentRequired {
			t.Fatalf("expected 402 Payment Required for %s %s, got %d (%s)", tc.method, tc.path, w.Code, w.Body.String())
		}
	}
}
