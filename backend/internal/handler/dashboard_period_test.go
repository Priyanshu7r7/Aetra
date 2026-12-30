package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"exim-backend/internal/authz"
	"exim-backend/internal/middleware"
	"exim-backend/internal/models"

	"github.com/gin-gonic/gin"
)

func TestParseDashboardPeriod_AllowlistAndUTC(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)

	pAll, err := parseDashboardPeriod("", "", now)
	if err != nil || pAll.Key != "all" || pAll.IsFiltered {
		t.Fatalf("expected default all period, got %+v err=%v", pAll, err)
	}

	pDec, err := parseDashboardPeriod("month", "2026-12", now)
	if err != nil || !pDec.IsFiltered || pDec.Label != "December 2026" {
		t.Fatalf("expected December 2026 period, got %+v err=%v", pDec, err)
	}
	if !pDec.contains(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) || pDec.contains(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("UTC month boundary check failed for %+v", pDec)
	}

	pQ, err := parseDashboardPeriod("this_quarter", "", now)
	if err != nil || pQ.Label != "Q4 2026" {
		t.Fatalf("expected Q4 2026, got %+v err=%v", pQ, err)
	}

	for _, bad := range [][2]string{
		{"bogus", ""},
		{"month", ""},
		{"month", "2026-13"},
		{"month", "not-a-date"},
	} {
		if _, err := parseDashboardPeriod(bad[0], bad[1], now); err == nil {
			t.Fatalf("expected error for period=%q month=%q", bad[0], bad[1])
		}
	}
}

func TestDashboardPeriodFilter_KeepsLiveRiskAndMatchesDealsDrawer(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	apr := time.Date(2026, 4, 15, 10, 0, 0, 0, time.UTC)
	dec := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	oldOpen := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	rateApr := 83.0
	rateDec := 92.5

	leads := []models.Lead{
		{
			ID:               1,
			PublicID:         "lead_1",
			OrganizationName: "Alpha Foods",
			ContactName:      "Robert Chen",
			UserID:           10,
			Products: []models.LeadProduct{
				{
					ID:                101,
					PublicID:          "deal_apr",
					DealNumber:        1,
					ProductName:       "Apples",
					PipelineStage:     8,
					PaymentReceivedAt: &apr,
					TargetPrice:       40,
					EstimatedQty:      1000,
					TargetCurrency:    "USD",
					ClosingFxCurrency: "INR",
					ClosingFxRate:     &rateApr,
					ClosingFxLockedAt: &apr,
					Costs: models.DealCosts{
						ID:                1,
						Currency:          "USD",
						CostOfGoods:       30800,
						ActualCostOfGoods: 25346,
					},
				},
				{
					ID:                102,
					PublicID:          "deal_dec",
					DealNumber:        9,
					ProductName:       "US Long Grain White Rice",
					PipelineStage:     8,
					PaymentReceivedAt: &dec,
					TargetPrice:       120,
					EstimatedQty:      1000,
					TargetCurrency:    "USD",
					ClosingFxCurrency: "INR",
					ClosingFxRate:     &rateDec,
					ClosingFxLockedAt: &dec,
					Costs: models.DealCosts{
						ID:                2,
						Currency:          "USD",
						CostOfGoods:       52500,
						ActualCostOfGoods: 94300,
					},
				},
				// Old open deal from October with confirmed sanctions hit — MUST stay visible even when filtering to Dec 2026!
				{
					ID:                      103,
					PublicID:                "deal_risk",
					DealNumber:              5,
					ProductName:             "Sanctioned Rice",
					PipelineStage:           2,
					OverallComplianceStatus: "MATCH",
					TargetPrice:             100,
					EstimatedQty:            100,
					TargetCurrency:          "USD",
					CreatedAt:               oldOpen,
				},
			},
		},
	}

	periodDec, err := parseDashboardPeriod("month", "2026-12", now)
	if err != nil {
		t.Fatalf("parseDashboardPeriod failed: %v", err)
	}

	resp := buildDashboardAnalyticsPayloadWithOptions(
		leads, map[uint]string{10: "Alice"}, nil, 14, 5, false, now, nil, "INR", 95.0, periodDec,
	)

	// 1. Live compliance alert from October MUST remain visible!
	compAlerts := resp["compliance_alerts"].([]map[string]interface{})
	if len(compAlerts) != 1 || compAlerts[0]["deal_number"].(int) != 5 {
		t.Fatalf("expected live October sanctions alert to remain visible, got %#v", compAlerts)
	}

	// 2. Realized P&L & Portfolio P&L KPI must match ONLY December deal (DEAL-009: profit $25,700).
	fi := resp["financial_intel"].(map[string]interface{})
	realized := fi["realized"].(map[string]interface{})
	if realized["count"].(int) != 1 || realized["profit"].(float64) != 25700 {
		t.Fatalf("expected realized count=1 profit=25700 for Dec 2026, got %#v", realized)
	}
	pl := resp["portfolio_pl"].(map[string]interface{})
	if pl["gross_profit"].(float64) != 25700 || pl["gross_profit_local"].(float64) != 25700*92.5 || pl["is_period_filtered"] != true {
		t.Fatalf("expected portfolio_pl KPI to switch to Dec 2026 realized profit=25700 (local=%v), got %#v", 25700*92.5, pl)
	}

	// 3. /analytics/deals helper must match dashboard totals in BOTH USD and locked INR (92.5, not live 95.0!).
	dealsResp := buildAnalyticsDealsPayload(leads, nil, "closed", periodDec, "", "newest", 1, 25, "INR", 95.0)
	if dealsResp["total"].(int) != 1 {
		t.Fatalf("expected 1 deal in Dec 2026 drawer, got %#v", dealsResp)
	}
	summary := dealsResp["summary"].(map[string]interface{})
	if summary["profit_usd"].(float64) != 25700 || summary["profit_local"].(float64) != 25700*92.5 {
		t.Fatalf("expected locked summary profit_usd=25700 profit_local=%v, got %#v", 25700*92.5, summary)
	}

	// 4. Search & pagination across All Time (2 closed deals).
	allPeriod, _ := parseDashboardPeriod("all", "", now)
	page1 := buildAnalyticsDealsPayload(leads, nil, "closed", allPeriod, "", "profit_desc", 1, 1, "INR", 95.0)
	if page1["total"].(int) != 2 || page1["total_pages"].(int) != 2 {
		t.Fatalf("expected total=2 total_pages=2, got %#v", page1)
	}
	p1Items := page1["items"].([]analyticsDealItem)
	if len(p1Items) != 1 || p1Items[0].DealNumber != 9 || !p1Items[0].FXRateLocked {
		t.Fatalf("expected highest profit deal DEAL-009 (locked) on page 1, got %#v", p1Items)
	}

	searchRes := buildAnalyticsDealsPayload(leads, nil, "closed", allPeriod, "DEAL-001", "newest", 1, 25, "INR", 95.0)
	if searchRes["total"].(int) != 1 || searchRes["items"].([]analyticsDealItem)[0].ProductName != "Apples" {
		t.Fatalf("expected search DEAL-001 to return Apples, got %#v", searchRes)
	}
}

func TestGetAnalyticsDeals_RBACAndValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	lh := &LeadHandler{}

	// 1. Restricted employee (hideCosts) -> 403 Forbidden.
	rEmp := gin.New()
	rEmp.GET("/api/analytics/deals", func(c *gin.Context) {
		c.Set("user_id", uint(99))
		c.Set("firm_id", uint(10))
		c.Set("role", "employee")
		c.Set("access_scope", authz.AccessScope{
			FirmID:        10,
			UserID:        99,
			Role:          "employee",
			HideCosts: true,
		})
		c.Next()
	}, lh.GetAnalyticsDeals)
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/analytics/deals?scope=closed", nil)
	rEmp.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cost-restricted employee on /analytics/deals, got %d (%s)", w.Code, w.Body.String())
	}

	// 2. Owner passing invalid query params -> 400 Bad Request.
	rOwner := gin.New()
	rOwner.GET("/api/analytics/deals", func(c *gin.Context) {
		c.Set("user_id", uint(10))
		c.Set("firm_id", uint(10))
		c.Set("role", "firm_owner")
		c.Set("access_scope", authz.AccessScope{
			FirmID:       10,
			UserID:       10,
			Role:         "firm_owner",
			Unrestricted: true,
		})
		c.Next()
	}, lh.GetAnalyticsDeals)
	for _, qs := range []string{
		"?period=invalid",
		"?period=month&month=2026-99",
		"?scope=archived",
		"?sort=random",
		"?owner_id=abc",
	} {
		w := httptest.NewRecorder()
		req, _ := http.NewRequest("GET", "/api/analytics/deals"+qs, nil)
		rOwner.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for %s, got %d (%s)", qs, w.Code, w.Body.String())
		}
	}

	// 3. Buyer role blocked by RequireRole middleware -> 403 Forbidden.
	rBuyer := gin.New()
	rBuyer.GET("/api/analytics/deals", func(c *gin.Context) {
		c.Set("role", "buyer")
		c.Next()
	}, middleware.RequireRole("firm_owner", "individual", "manager", "employee"), lh.GetAnalyticsDeals)
	w = httptest.NewRecorder()
	req, _ = http.NewRequest("GET", "/api/analytics/deals", nil)
	rBuyer.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for buyer role via RequireRole, got %d", w.Code)
	}
}
