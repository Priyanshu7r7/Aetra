package service

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"exim-backend/internal/models"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestFtaService_CoalescesConcurrentRequestsAndCachesCleanBundle(t *testing.T) {
	var geminiHits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&geminiHits, 1)
		time.Sleep(120 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"candidates": [{
				"content": {
					"parts": [{
						"text": "{\"fta_name\":\"ASEAN-India FTA\",\"certificate\":\"Form AI\",\"issuing_authority\":\"EIC\",\"ntm_alerts\":[{\"code\":\"SPS-01\",\"type\":\"Phytosanitary\",\"description\":\"Official phytosanitary certificate required by MARD.\",\"severity\":\"high\"}],\"market_intelligence\":{\"total_imports_usd\":950000000,\"origin_market_share_pct\":12.5,\"yoy_growth_pct\":6.4,\"opportunity_label\":\"Steady Growth\"}}"
					}]
				}
			}]
		}`))
	}))
	defer srv.Close()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.TradeIntelligenceCache{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	gemini := &GeminiService{
		keys:       []string{"test-key"},
		baseURL:    srv.URL,
		httpClient: srv.Client(),
	}
	svc := NewFtaService(db, gemini)

	// Force fast WITS miss using unsupported codes so test runs deterministically offline
	var wg sync.WaitGroup
	wg.Add(2)
	var r1, r2 *TradeIntelligenceResult
	var e1, e2 error
	go func() {
		defer wg.Done()
		r1, e1 = svc.LookupTradeIntelligence(TradeIntelligenceRequest{OriginISO: "zz", DestISO: "yy", HSCode: "1006.30", ShipmentValue: 100000, Currency: "USD"})
	}()
	go func() {
		defer wg.Done()
		r2, e2 = svc.LookupTradeIntelligence(TradeIntelligenceRequest{OriginISO: "ZZ", DestISO: "YY", HSCode: "100630", ShipmentValue: 200000, Currency: "EUR"})
	}()
	wg.Wait()

	if e1 != nil || e2 != nil {
		t.Fatalf("unexpected errors: %v, %v", e1, e2)
	}
	if hits := atomic.LoadInt32(&geminiHits); hits != 1 {
		t.Fatalf("expected single-flight coalescing to issue 1 Gemini call, got %d", hits)
	}
	if r1 == nil || len(r1.NTMAlerts) != 1 || r1.FTA.Name != "ASEAN-India FTA" {
		t.Fatalf("unexpected result 1: %+v", r1)
	}
	if r2 == nil || r2.FTA.Currency != "EUR" || r1.FTA.Currency != "USD" {
		t.Fatalf("expected isolated cloned currency per caller, got r1=%s r2=%s", r1.FTA.Currency, r2.FTA.Currency)
	}
}

func TestFtaService_DoesNotPersistBrokenJSONToDBCache(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"candidates": [{
				"content": {
					"parts": [{
						"text": "{\"fta_name\":\"Truncated"
					}]
				}
			}]
		}`))
	}))
	defer srv.Close()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.TradeIntelligenceCache{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	gemini := &GeminiService{
		keys:       []string{"test-key"},
		baseURL:    srv.URL,
		httpClient: srv.Client(),
	}
	svc := NewFtaService(db, gemini)

	_, err = svc.LookupTradeIntelligence(TradeIntelligenceRequest{OriginISO: "ZZ", DestISO: "YY", HSCode: "100630"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var count int64
	db.Model(&models.TradeIntelligenceCache{}).Count(&count)
	if count != 0 {
		t.Fatalf("expected broken truncated Gemini response NOT persisted to 30-day DB cache, got %d rows", count)
	}
}

func TestFtaService_GetCachedReadOnlyAndForceRefresh(t *testing.T) {
	var geminiHits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&geminiHits, 1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"candidates": [{
				"content": {
					"parts": [{
						"text": "{\"fta_name\":\"India-UAE CEPA\",\"certificate\":\"CEPA COO\",\"issuing_authority\":\"DGFT\",\"ntm_alerts\":[{\"code\":\"ESMA-01\",\"type\":\"Standards\",\"description\":\"MoIAT registration required.\",\"severity\":\"high\"}],\"market_intelligence\":{\"total_imports_usd\":500000000,\"origin_market_share_pct\":18.0,\"yoy_growth_pct\":9.1,\"opportunity_label\":\"Strong Demand\"}}"
					}]
				}
			}]
		}`))
	}))
	defer srv.Close()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.TradeIntelligenceCache{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	gemini := &GeminiService{
		keys:       []string{"test-key"},
		baseURL:    srv.URL,
		httpClient: srv.Client(),
	}
	svc := NewFtaService(db, gemini)

	// 1. Read-only lookup on empty DB must return Found=false and make 0 Gemini calls
	miss := svc.GetCachedTradeIntelligence(TradeIntelligenceRequest{OriginISO: "ZZ", DestISO: "YY", HSCode: "100630"})
	if miss.Found || atomic.LoadInt32(&geminiHits) != 0 {
		t.Fatalf("expected cache miss with 0 Gemini calls, got found=%v hits=%d", miss.Found, geminiHits)
	}

	// 2. Populate cache
	_, err = svc.LookupTradeIntelligence(TradeIntelligenceRequest{OriginISO: "ZZ", DestISO: "YY", HSCode: "100630", ShipmentValue: 10000, Currency: "USD"})
	if err != nil {
		t.Fatalf("lookup failed: %v", err)
	}
	if atomic.LoadInt32(&geminiHits) != 1 {
		t.Fatalf("expected 1 Gemini hit, got %d", geminiHits)
	}

	// 3. Cold-memory service must hydrate from PostgreSQL with 0 extra Gemini calls
	coldSvc := NewFtaService(db, gemini)
	hit := coldSvc.GetCachedTradeIntelligence(TradeIntelligenceRequest{OriginISO: "zz", DestISO: "yy", HSCode: "1006.30", ShipmentValue: 50000, Currency: "AED"})
	if !hit.Found || hit.Data == nil || !hit.Data.FromCache || hit.Data.FTA.Currency != "AED" {
		t.Fatalf("expected DB cache hit hydrated with AED currency, got %+v", hit)
	}
	if hit.Data.FTA.RateSource != "unavailable" {
		t.Fatalf("expected unsupported ZZ->YY lane tagged as rate_source=unavailable, got %q", hit.Data.FTA.RateSource)
	}
	if atomic.LoadInt32(&geminiHits) != 1 {
		t.Fatalf("expected read-only cache hit to make 0 extra Gemini calls, got %d", geminiHits)
	}

	// 4. ForceRefresh bypasses memory & DB cache and updates stored row
	refreshed, err := coldSvc.LookupTradeIntelligence(TradeIntelligenceRequest{OriginISO: "ZZ", DestISO: "YY", HSCode: "100630", ForceRefresh: true})
	if err != nil {
		t.Fatalf("force refresh failed: %v", err)
	}
	if refreshed.FromCache {
		t.Fatalf("expected ForceRefresh result to have FromCache=false")
	}
	if atomic.LoadInt32(&geminiHits) != 2 {
		t.Fatalf("expected force refresh to trigger 2nd Gemini call, got %d", geminiHits)
	}
}
