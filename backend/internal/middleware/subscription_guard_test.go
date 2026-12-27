package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"exim-backend/internal/billing"
	"exim-backend/internal/models"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

func TestSubscriptionGuard_ReadOnlyGraceMode(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	if err := db.AutoMigrate(&models.User{}, &models.FirmProfile{}, &models.Plan{}, &models.FirmSubscription{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	plan := models.Plan{Code: "team_5", Name: "Team 5", MaxSeats: 5, FeaturesJSON: datatypes.JSON([]byte(`{}`))}
	db.Create(&plan)
	owner := models.User{Name: "O", Email: "o@g.com", PasswordHash: "x", Role: "firm_owner"}
	db.Create(&owner)
	db.Create(&models.FirmSubscription{FirmID: owner.ID, PlanID: plan.ID, Status: billing.StatusSuspended, BillingCycle: "monthly"})

	res := billing.NewResolver(db)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", owner.ID)
		c.Set("firm_id", owner.ID)
		c.Set("role", "firm_owner")
		c.Next()
	}, SubscriptionGuard(res))

	r.GET("/api/leads/products/generated/:docId/pdf", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.POST("/api/leads", func(c *gin.Context) { c.Status(http.StatusCreated) })
	r.POST("/api/billing/upgrade-request", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.POST("/api/auth/logout", func(c *gin.Context) { c.Status(http.StatusOK) })

	// GET (PDF download) stays 200 in suspended grace mode
	wGet := httptest.NewRecorder()
	r.ServeHTTP(wGet, httptest.NewRequest(http.MethodGet, "/api/leads/products/generated/1/pdf", nil))
	if wGet.Code != http.StatusOK {
		t.Fatalf("expected 200 on GET PDF in suspended mode, got %d", wGet.Code)
	}

	// Mutation returns 402
	wPost := httptest.NewRecorder()
	r.ServeHTTP(wPost, httptest.NewRequest(http.MethodPost, "/api/leads", nil))
	if wPost.Code != http.StatusPaymentRequired {
		t.Fatalf("expected 402 on mutation in suspended mode, got %d (%s)", wPost.Code, wPost.Body.String())
	}

	// Escape-hatch upgrade request & logout stay 200
	wUp := httptest.NewRecorder()
	r.ServeHTTP(wUp, httptest.NewRequest(http.MethodPost, "/api/billing/upgrade-request", nil))
	if wUp.Code != http.StatusOK {
		t.Fatalf("expected 200 on upgrade-request in suspended mode, got %d", wUp.Code)
	}
	wOut := httptest.NewRecorder()
	r.ServeHTTP(wOut, httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil))
	if wOut.Code != http.StatusOK {
		t.Fatalf("expected 200 on logout in suspended mode, got %d", wOut.Code)
	}
}
