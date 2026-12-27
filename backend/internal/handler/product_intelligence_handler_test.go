package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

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
