package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"exim-backend/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupOwnershipTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.Lead{}, &models.LeadProduct{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

func TestRequireEntityOwnership(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupOwnershipTestDB(t)

	lead1 := models.Lead{FirmID: 1, OrganizationName: "Firm 1 Alpha", ContactName: "Alice", CurrentPlatform: "Direct"}
	lead2 := models.Lead{FirmID: 2, OrganizationName: "Firm 2 Beta", ContactName: "Bob", CurrentPlatform: "Direct"}
	if err := db.Create(&lead1).Error; err != nil {
		t.Fatalf("create lead1: %v", err)
	}
	if err := db.Create(&lead2).Error; err != nil {
		t.Fatalf("create lead2: %v", err)
	}

	deal1 := models.LeadProduct{LeadID: lead1.ID, ProductName: "White Rice"}
	if err := db.Create(&deal1).Error; err != nil {
		t.Fatalf("create deal1: %v", err)
	}

	r := gin.New()
	authStub := func(firmID uint, role string) gin.HandlerFunc {
		return func(c *gin.Context) {
			c.Set("firm_id", firmID)
			c.Set("user_id", firmID)
			c.Set("role", role)
			c.Next()
		}
	}

	r.GET("/api/leads/products/:id/costs", authStub(1, "firm_owner"), RequireEntityOwnership(db), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"resolved_id": c.Param("id")})
	})
	r.GET("/api/leads/products/:id/cross-costs", authStub(2, "firm_owner"), RequireEntityOwnership(db), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"resolved_id": c.Param("id")})
	})
	r.GET("/api/leads/:id/notes", authStub(1, "firm_owner"), RequireEntityOwnership(db), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"resolved_lead": c.Param("id")})
	})
	r.GET("/api/leads/:id/cross-notes", authStub(2, "firm_owner"), RequireEntityOwnership(db), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"resolved_lead": c.Param("id")})
	})
	r.PUT("/api/leads/products/:id/restore", authStub(1, "firm_owner"), RequireEntityOwnership(db), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"resolved_id": c.Param("id")})
	})

	// 1. Firm 1 resolves opaque deal_ public_id into numeric id.
	req := httptest.NewRequest(http.MethodGet, "/api/leads/products/"+deal1.PublicID+"/costs", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for firm 1 public_id costs, got %d (%s)", w.Code, w.Body.String())
	}

	// 2. Firm 2 is blocked (404) from accessing Firm 1's numeric deal ID or public_id.
	for _, target := range []string{fmt.Sprintf("%d", deal1.ID), deal1.PublicID} {
		reqCross := httptest.NewRequest(http.MethodGet, "/api/leads/products/"+target+"/cross-costs", nil)
		wCross := httptest.NewRecorder()
		r.ServeHTTP(wCross, reqCross)
		if wCross.Code != http.StatusNotFound {
			t.Fatalf("expected 404 cross-tenant block for %s, got %d", target, wCross.Code)
		}
	}

	// 3. Lead resolution by public_id works for Firm 1 and rejects Firm 2.
	reqLead := httptest.NewRequest(http.MethodGet, "/api/leads/"+lead1.PublicID+"/notes", nil)
	wLead := httptest.NewRecorder()
	r.ServeHTTP(wLead, reqLead)
	if wLead.Code != http.StatusOK {
		t.Fatalf("expected 200 for firm 1 lead public_id, got %d", wLead.Code)
	}
	reqLeadCross := httptest.NewRequest(http.MethodGet, "/api/leads/"+lead1.PublicID+"/cross-notes", nil)
	wLeadCross := httptest.NewRecorder()
	r.ServeHTTP(wLeadCross, reqLeadCross)
	if wLeadCross.Code != http.StatusNotFound {
		t.Fatalf("expected 404 cross-tenant block on lead public_id, got %d", wLeadCross.Code)
	}

	// 4. Soft-deleted deal still resolves cleanly on /restore for owning firm.
	if err := db.Delete(&deal1).Error; err != nil {
		t.Fatalf("soft delete deal1: %v", err)
	}
	reqRestore := httptest.NewRequest(http.MethodPut, "/api/leads/products/"+deal1.PublicID+"/restore", nil)
	wRestore := httptest.NewRecorder()
	r.ServeHTTP(wRestore, reqRestore)
	if wRestore.Code != http.StatusOK {
		t.Fatalf("expected 200 on restore of soft-deleted deal for firm 1, got %d", wRestore.Code)
	}
}
