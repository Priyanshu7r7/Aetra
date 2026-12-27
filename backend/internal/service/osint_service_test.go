package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestOSINT_RejectsGenericTreasuryNoiseZeroGeminiCalls(t *testing.T) {
	serperSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(serperResponse{
			Organic: []SerperOrganicResult{
				{
					Title:   "Antitrust Case Filings",
					Link:    "https://www.justice.gov/atr/antitrust-case-filings-alpha",
					Snippet: "Public case index starting with letter Alpha.",
				},
				{
					Title:   "Treasury Hardens Sanctions With 130 New Russian Evasion and Military Designations",
					Link:    "https://home.treasury.gov/news/press-releases/jy1871",
					Snippet: "United States targets sanctions evasion networks globally.",
				},
				{
					Title:   "Pandora Papers reveal offshore money flows",
					Link:    "https://www.icij.org/investigations/pandora-papers/",
					Snippet: "Investigative journalism on offshore secrecy.",
				},
			},
		})
	}))
	defer serperSrv.Close()

	var geminiCalls int32
	geminiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&geminiCalls, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer geminiSrv.Close()

	serperSvc := NewSerperServiceWithConfig([]string{"serp-k"}, serperSrv.URL, serperSrv.Client())
	geminiSvc := NewGeminiServiceWithConfig([]string{"gem-k1"}, geminiSrv.URL, geminiSrv.Client())

	res, err := RunAdverseMediaSearch(serperSvc, geminiSvc, "Alpha Grain Exporters Llc", "United States")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Status != "CLEAR" || res.Risk != "LOW" {
		t.Fatalf("expected CLEAR/LOW when all results are generic Treasury/DOJ noise, got Status=%q Risk=%q", res.Status, res.Risk)
	}
	if len(res.Headlines) != 0 || len(res.SourceURLs) != 0 {
		t.Errorf("expected zero unverified headlines/URLs saved, got %+v", res)
	}
	if got := atomic.LoadInt32(&geminiCalls); got != 0 {
		t.Errorf("expected ZERO Gemini calls after deterministic filter rejected noise, got %d", got)
	}
}

func TestOSINT_RelevantHitAndGemini35LiteFallback(t *testing.T) {
	serperSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(serperResponse{
			Organic: []SerperOrganicResult{
				{
					Title:   "Alpha Grain Exporters fined for sanctions violation",
					Link:    "https://home.treasury.gov/news/press-releases/alpha-grain-case",
					Snippet: "OFAC penalizes Alpha Grain Exporters in United States for shipping embargoed grain.",
				},
				{
					Title:   "Treasury Disrupts Unrelated Network",
					Link:    "https://home.treasury.gov/news/press-releases/jy9999",
					Snippet: "General sanctions update.",
				},
			},
		})
	}))
	defer serperSrv.Close()

	var callsPrimary int32
	var callsLite int32
	geminiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, primaryGeminiModel) {
			atomic.AddInt32(&callsPrimary, 1)
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"code":429,"status":"RESOURCE_EXHAUSTED"}}`))
			return
		}
		if strings.Contains(r.URL.Path, fallbackGeminiModel) {
			atomic.AddInt32(&callsLite, 1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"risk\":\"HIGH\",\"relevant_indices\":[0],\"source\":\"treasury.gov\",\"summary\":\"Confirmed OFAC fine against Alpha Grain Exporters.\"}"}]}}]}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer geminiSrv.Close()

	serperSvc := NewSerperServiceWithConfig([]string{"serp-k"}, serperSrv.URL, serperSrv.Client())
	geminiSvc := NewGeminiServiceWithConfig([]string{"gem-k1"}, geminiSrv.URL, geminiSrv.Client())

	res1, err := RunAdverseMediaSearch(serperSvc, geminiSvc, "Alpha Grain Exporters Llc", "United States")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res1.Status != "ALERT" || res1.Risk != "HIGH" {
		t.Fatalf("expected ALERT/HIGH via 3.5-flash-lite failover, got Status=%q Risk=%q Error=%q", res1.Status, res1.Risk, res1.ErrorReason)
	}
	if len(res1.Headlines) != 1 || res1.SourceURLs[0] != "https://home.treasury.gov/news/press-releases/alpha-grain-case" {
		t.Fatalf("expected strictly 1 verified relevant headline/URL, got %+v", res1)
	}

	// Second call within 30s cooldown skips cooled gemini-3.6-flash immediately without retrying 429
	_, err = RunAdverseMediaSearch(serperSvc, geminiSvc, "Alpha Grain Exporters Llc", "United States")
	if err != nil {
		t.Fatalf("unexpected error on second call: %v", err)
	}
	if got := atomic.LoadInt32(&callsPrimary); got != 1 {
		t.Errorf("expected cooled primary model skipped on 2nd call (calls=%d)", got)
	}
	if got := atomic.LoadInt32(&callsLite); got != 2 {
		t.Errorf("expected 2 fallback calls, got %d", got)
	}
}

func TestOSINT_GeminiUnavailableHidesRawNoisyLinks(t *testing.T) {
	serperSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(serperResponse{
			Organic: []SerperOrganicResult{
				{
					Title:   "Alpha Grain Exporters lawsuit update",
					Link:    "https://example.com/alpha-grain-lawsuit",
					Snippet: "Court docket mentions Alpha Grain Exporters.",
				},
			},
		})
	}))
	defer serperSrv.Close()

	geminiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":{"code":503,"status":"UNAVAILABLE"}}`))
	}))
	defer geminiSrv.Close()

	serperSvc := NewSerperServiceWithConfig([]string{"serp-k"}, serperSrv.URL, serperSrv.Client())
	geminiSvc := NewGeminiServiceWithConfig([]string{"gem-k1"}, geminiSrv.URL, geminiSrv.Client())

	res, err := RunAdverseMediaSearch(serperSvc, geminiSvc, "Alpha Grain Exporters Llc", "United States")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Status != "UNAVAILABLE" || res.Risk != "UNKNOWN" {
		t.Fatalf("expected UNAVAILABLE/UNKNOWN, got Status=%q Risk=%q", res.Status, res.Risk)
	}
	if len(res.Headlines) != 0 || len(res.SourceURLs) != 0 {
		t.Fatalf("expected zero raw links leaked on UNAVAILABLE state, got %+v", res)
	}
}
