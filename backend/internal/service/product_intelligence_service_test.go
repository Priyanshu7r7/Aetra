package service

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"exim-backend/internal/models"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestProductIntelligenceService_SeparatesOriginAndNeverFakesZeroTaxes(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.TradeIntelligenceCache{}, &models.WtoEpingCache{}, &models.ComplianceUpdate{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	// Deterministic Gemini JSON mock (no external network)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"candidates": [{
				"content": {
					"parts": [{
						"text": "{\"fta_name\":\"India-UAE CEPA\",\"certificate\":\"CEPA COO\",\"issuing_authority\":\"DGFT\",\"ntm_alerts\":[{\"code\":\"B310\",\"type\":\"Phytosanitary\",\"description\":\"Official phytosanitary certificate required.\",\"severity\":\"high\"}],\"prohibited_status\":\"Restricted\",\"workflow_steps\":[\"Step 1: Verify HS 100630\",\"Step 2: Obtain COO\"],\"identified_components\":[\"Agricultural grain\"],\"summary\":\"Plain-English summary.\"}"
					}]
				}
			}]
		}`))
	}))
	defer srv.Close()

	gemini := &GeminiService{
		keys:       []string{"test-key"},
		baseURL:    srv.URL,
		httpClient: srv.Client(),
	}
	ftaSvc := NewFtaService(db, gemini)
	advSvc := NewAdvisoryEPingServiceWithClient(db, nil)
	svc := NewProductIntelligenceService(db, gemini, nil, ftaSvc, advSvc)

	inAE, err := svc.GetUnifiedIntelligence(ProductIntelligenceInput{
		ProductID:          44,
		ProductName:        "US Long Grain White Rice",
		HsCode:             "100630",
		OriginCountry:      "IN",
		DestinationCountry: "AE",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if inAE.OriginCountry != "IN" || inAE.DestinationCountry != "AE" {
		t.Fatalf("expected route IN->AE, got %s->%s", inAE.OriginCountry, inAE.DestinationCountry)
	}
	if inAE.CacheKey != "lane_intel:v1:IN:AE:100630" {
		t.Fatalf("expected origin-scoped cache key, got %q", inAE.CacheKey)
	}
	if inAE.AntiDumpingDuty != nil || inAE.ExportTaxes != nil {
		t.Fatalf("expected unchecked anti-dumping/export taxes to be nil (not fake 0%%), got add=%v exp=%v", inAE.AntiDumpingDuty, inAE.ExportTaxes)
	}
	if inAE.VATPercent == nil || *inAE.VATPercent != 5 || inAE.Sources.Taxes != "standard_reference" {
		t.Fatalf("expected AE headline 5%% standard VAT advisory, got vat=%v source=%q", inAE.VATPercent, inAE.Sources.Taxes)
	}
	if inAE.Sources.Compliance != "rule_engine_verified" {
		t.Fatalf("unexpected sources: %+v", inAE.Sources)
	}
	for _, agency := range inAE.ClearingAgencies {
		if strings.Contains(strings.ToUpper(agency), "USDA") {
			t.Fatalf("IN->AE must never contain USDA agency, got %v", inAE.ClearingAgencies)
		}
	}

	// Query same product name with US origin -> MUST get a completely different cache key & route
	usAE, err := svc.GetUnifiedIntelligence(ProductIntelligenceInput{
		ProductID:          45,
		ProductName:        "US Long Grain White Rice",
		HsCode:             "100630",
		OriginCountry:      "US",
		DestinationCountry: "AE",
	})
	if err != nil {
		t.Fatalf("unexpected error for US->AE: %v", err)
	}
	if usAE.CacheKey == inAE.CacheKey || usAE.OriginCountry != "US" {
		t.Fatalf("expected separate cache key for US->AE vs IN->AE, got %q vs %q", usAE.CacheKey, inAE.CacheKey)
	}
}
