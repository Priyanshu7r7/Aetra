package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"exim-backend/internal/config"
	"exim-backend/internal/database"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
)

func TestReadinessHandler_BatchAndSingleEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := config.Load()
	db := database.Connect(cfg)

	readinessHandler := NewReadinessHandler(db)

	r := gin.New()
	// Simulate auth context with user_id = 5 (test1@gmail.com)
	r.Use(func(c *gin.Context) {
		c.Set("user_id", uint(5))
		c.Set("firm_id", uint(5))
		c.Next()
	})

	r.GET("/api/leads/products/:id/readiness", readinessHandler.GetBatchReadiness)
	r.GET("/api/leads/products/:id/readiness/:docType", readinessHandler.GetDocumentReadiness)

	t.Run("Batch Readiness Endpoint with Shipment 1", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "/api/leads/products/44/readiness?shipmentId=23", nil)
		resp := httptest.NewRecorder()
		r.ServeHTTP(resp, req)

		if resp.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d: %s", resp.Code, resp.Body.String())
		}

		var reports map[string]service.DocumentReadinessReport
		if err := json.Unmarshal(resp.Body.Bytes(), &reports); err != nil {
			t.Fatalf("Failed to parse batch JSON response: %v", err)
		}

		if len(reports) < 15 {
			t.Errorf("Expected at least 15 document reports in batch response, got %d", len(reports))
		}

		ciReport, ok := reports["CommercialInvoice"]
		if !ok {
			t.Fatalf("Batch response missing CommercialInvoice report!")
		}
		if ciReport.ReadinessScore < 80 {
			t.Errorf("Expected CommercialInvoice readiness >= 80%% for Shipment 1, got %d%%", ciReport.ReadinessScore)
		}

		t.Logf("✅ Batch Endpoint Verified: Returned %d document readiness reports in a single roundtrip! CI score: %d%%", len(reports), ciReport.ReadinessScore)
	})

	t.Run("Single Document Endpoint (Backwards Compatibility)", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "/api/leads/products/44/readiness/CommercialInvoice?shipmentId=23", nil)
		resp := httptest.NewRecorder()
		r.ServeHTTP(resp, req)

		if resp.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d: %s", resp.Code, resp.Body.String())
		}

		var report service.DocumentReadinessReport
		if err := json.Unmarshal(resp.Body.Bytes(), &report); err != nil {
			t.Fatalf("Failed to parse single document JSON: %v", err)
		}

		if report.DocType != "CommercialInvoice" {
			t.Errorf("Expected DocType CommercialInvoice, got %s", report.DocType)
		}
		if report.ReadinessScore < 80 {
			t.Errorf("Expected score >= 80%%, got %d%%", report.ReadinessScore)
		}

		t.Logf("✅ Single Endpoint Verified: CommercialInvoice score %d%%", report.ReadinessScore)
	})
}
