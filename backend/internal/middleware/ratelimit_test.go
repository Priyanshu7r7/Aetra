package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestForceRefreshRateLimit_AllowsNormalReadsAndThrottlesForce(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ResetForceRefreshCooldownForTest()

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", uint(42))
		c.Next()
	})
	r.GET("/api/products/:id/intelligence", ForceRefreshRateLimit(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	// Normal reads never throttled
	for i := 0; i < 3; i++ {
		w := httptest.NewRecorder()
		req, _ := http.NewRequest(http.MethodGet, "/api/products/44/intelligence", nil)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("normal read #%d expected 200, got %d", i+1, w.Code)
		}
	}

	// First force refresh succeeds
	w1 := httptest.NewRecorder()
	req1, _ := http.NewRequest(http.MethodGet, "/api/products/44/intelligence?force=true", nil)
	r.ServeHTTP(w1, req1)
	if w1.Code != http.StatusOK {
		t.Fatalf("first force=true expected 200, got %d", w1.Code)
	}

	// Immediate second force refresh on same product is throttled with 429 + retry_after_seconds
	w2 := httptest.NewRecorder()
	req2, _ := http.NewRequest(http.MethodGet, "/api/products/44/intelligence?force=true", nil)
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusTooManyRequests {
		t.Fatalf("second force=true expected 429, got %d", w2.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(w2.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode 429 body: %v", err)
	}
	if retry, ok := body["retry_after_seconds"].(float64); !ok || retry < 1 {
		t.Fatalf("expected retry_after_seconds >= 1, got %v", body["retry_after_seconds"])
	}

	// Different product ID has its own independent cooldown
	w3 := httptest.NewRecorder()
	req3, _ := http.NewRequest(http.MethodGet, "/api/products/99/intelligence?force=true", nil)
	r.ServeHTTP(w3, req3)
	if w3.Code != http.StatusOK {
		t.Fatalf("force=true on different product expected 200, got %d", w3.Code)
	}
}
