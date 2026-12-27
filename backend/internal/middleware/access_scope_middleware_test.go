package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"exim-backend/internal/authz"
	"exim-backend/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestAccessScopeMiddleware_SetsScopeAndFailsClosed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.User{}, &models.FirmProfile{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	f1 := uint(1)
	_ = db.Create(&models.User{ID: 1, Name: "Owner", Email: "o@t.com", Role: "firm_owner", PasswordHash: "x"}).Error
	_ = db.Create(&models.User{ID: 10, Name: "Emp", Email: "e@t.com", Role: "employee", FirmID: &f1, PasswordHash: "x"}).Error
	_ = db.Create(&models.FirmProfile{UserID: 1, DealVisibilityMode: authz.VisibilityTeamPrivate, HideCostsFromEmployees: true}).Error

	resolver := authz.NewResolver(db)

	r := gin.New()
	r.GET("/ok", func(c *gin.Context) {
		c.Set("user_id", uint(10))
		c.Set("firm_id", uint(1))
		c.Set("role", "employee")
		c.Next()
	}, AccessScopeMiddleware(resolver), func(c *gin.Context) {
		scope, ok := GetAccessScope(c)
		if !ok || scope.Unrestricted || scope.CanViewCosts() || !scope.CanAccessUser(10) || scope.CanAccessUser(20) {
			c.JSON(http.StatusInternalServerError, gin.H{"bad": true})
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	wOK := httptest.NewRecorder()
	r.ServeHTTP(wOK, httptest.NewRequest("GET", "/ok", nil))
	if wOK.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", wOK.Code, wOK.Body.String())
	}

	// Missing identity fails closed (403)
	rFail := gin.New()
	rFail.GET("/fail", AccessScopeMiddleware(resolver), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"should_not": "reach"})
	})
	wFail := httptest.NewRecorder()
	rFail.ServeHTTP(wFail, httptest.NewRequest("GET", "/fail", nil))
	if wFail.Code != http.StatusForbidden {
		t.Fatalf("expected 403 fail-closed, got %d", wFail.Code)
	}

	// Nil resolver fails closed (500)
	rNil := gin.New()
	rNil.GET("/nil", AccessScopeMiddleware(nil), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"should_not": "reach"})
	})
	wNil := httptest.NewRecorder()
	rNil.ServeHTTP(wNil, httptest.NewRequest("GET", "/nil", nil))
	if wNil.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 for nil resolver, got %d", wNil.Code)
	}

	// Employee or manager missing firm_id MUST fail closed (403) instead of falling back to user_id.
	for _, role := range []string{"employee", "manager"} {
		rNoFirm := gin.New()
		rNoFirm.GET("/nofirm", func(c *gin.Context) {
			c.Set("user_id", uint(10))
			c.Set("role", role)
			c.Next()
		}, AccessScopeMiddleware(resolver), func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"should_not": "reach"})
		})
		wNoFirm := httptest.NewRecorder()
		rNoFirm.ServeHTTP(wNoFirm, httptest.NewRequest("GET", "/nofirm", nil))
		if wNoFirm.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for %s without firm_id, got %d", role, wNoFirm.Code)
		}
	}

	// firm_owner without firm_id resolves to their own user_id cleanly.
	rOwner := gin.New()
	rOwner.GET("/owner", func(c *gin.Context) {
		c.Set("user_id", uint(1))
		c.Set("role", "firm_owner")
		c.Next()
	}, AccessScopeMiddleware(resolver), func(c *gin.Context) {
		scope, ok := GetAccessScope(c)
		if !ok || scope.FirmID != 1 || !scope.Unrestricted {
			c.JSON(http.StatusInternalServerError, gin.H{"bad": true})
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})
	wOwner := httptest.NewRecorder()
	rOwner.ServeHTTP(wOwner, httptest.NewRequest("GET", "/owner", nil))
	if wOwner.Code != http.StatusOK {
		t.Fatalf("expected 200 for firm_owner without firm_id, got %d", wOwner.Code)
	}
}
