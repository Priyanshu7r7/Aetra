package handler

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"exim-backend/internal/authz"
	"exim-backend/internal/middleware"
	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"exim-backend/internal/service"
	"exim-backend/internal/utils"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

type stubFX struct {
	rates map[string]float64 // units per 1 USD
}

func (s stubFX) TryConvert(fromCur, toCur string, amount float64) (float64, float64, string, bool) {
	from := fromCur
	if from == "" {
		from = "USD"
	}
	to := toCur
	if to == "" {
		to = "USD"
	}
	if from == to {
		return amount, 1, "1 " + from + " = 1.0000 " + to, true
	}
	rf, okF := s.rates[from]
	rt, okT := s.rates[to]
	if !okF || !okT || rf <= 0 || rt <= 0 {
		return 0, 0, "", false
	}
	rate := rt / rf
	return amount * rate, rate, "1 " + from + " = " + strconv.FormatFloat(rate, 'f', 4, 64) + " " + to, true
}

func setupDashboardTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(
		&models.User{},
		&models.FirmProfile{},
		&models.Lead{},
		&models.LeadProduct{},
		&models.DealCosts{},
		&models.DealActivity{},
		&models.ProductStageHistory{},
		&models.ProductDocument{},
		&models.Shipment{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

func TestCurrency_TryConvert_StrictNoSilentFallback(t *testing.T) {
	cs := utils.NewCurrencyService()

	if live, _ := cs.GetSyncStatus(); live {
		t.Fatal("expected isLive=false immediately on fresh CurrencyService before sync")
	}
	if _, _, _, ok := cs.TryConvert("XYZ_UNKNOWN", "USD", 100); ok {
		t.Fatal("expected TryConvert to return ok=false for unknown currency")
	}
	conv, rate, label, ok := cs.TryConvert("USD", "USD", 250)
	if !ok || conv != 250 || rate != 1 || label == "" {
		t.Fatalf("unexpected USD->USD conversion: conv=%v rate=%v label=%q ok=%v", conv, rate, label, ok)
	}
	conv, rate, _, ok = cs.TryConvert("EUR", "USD", 100)
	if !ok || conv <= 100 || rate <= 1 {
		t.Fatalf("expected EUR->USD > 100, got conv=%v rate=%v ok=%v", conv, rate, ok)
	}
}

func TestCompliance_IDOR_Enum_Idempotency_And_FailClosed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupDashboardTestDB(t)

	// Seed two firms and one employee in Firm A
	leadA := models.Lead{FirmID: 10, UserID: 10, ContactName: "Buyer A", PublicID: "lead_a"}
	leadB := models.Lead{FirmID: 20, UserID: 20, ContactName: "Buyer B", PublicID: "lead_b"}
	if err := db.Create(&leadA).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&leadB).Error; err != nil {
		t.Fatal(err)
	}
	prodA := models.LeadProduct{
		LeadID:                  leadA.ID,
		PublicID:                "deal_a",
		ProductName:             "Basmati Rice",
		PipelineStage:           7,
		TargetPrice:             100,
		EstimatedQty:            10,
		TargetCurrency:          "USD",
		ExportDeclarationStatus: "PENDING",
	}
	prodB := models.LeadProduct{
		LeadID:                  leadB.ID,
		PublicID:                "deal_b",
		ProductName:             "Spices",
		PipelineStage:           8,
		TargetPrice:             200,
		EstimatedQty:            10,
		TargetCurrency:          "USD",
		ExportDeclarationStatus: "PENDING",
	}
	db.Create(&prodA)
	db.Create(&prodB)
	oldPaid := time.Now().AddDate(0, 0, -45)
	db.Model(&prodB).Update("payment_received_at", oldPaid)

	firmRepo := repository.NewFirmRepository(db)
	h := NewGlobalComplianceHandler(db, firmRepo)
	db.Create(&models.FirmProfile{UserID: 10, FirmCountry: "IN", IECCode: "BAD", ExportDeclarationDaysLimit: 30})
	db.Create(&models.FirmProfile{UserID: 20, FirmCountry: "IN", IECCode: "ABCDE1234F", ExportDeclarationDaysLimit: 30})

	makeRouter := func(scope *authz.AccessScope, role string, firmID uint) *gin.Engine {
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("user_id", firmID)
			c.Set("firm_id", firmID)
			c.Set("role", role)
			if scope != nil {
				c.Set("access_scope", *scope)
			}
			c.Next()
		})
		roles := middleware.RequireRole("firm_owner", "individual", "manager", "employee")
		r.POST("/compliance/products/:id/mark-payment", roles, h.MarkPaymentReceived)
		r.PUT("/compliance/products/:id/export-declaration-status", roles, h.UpdateExportDeclarationStatus)
		r.GET("/compliance/export-declarations", roles, h.GetExportDeclarations)
		return r
	}

	// 1. buyer and super_admin blocked with 403
	for _, blocked := range []string{"buyer", "super_admin"} {
		scope := authz.SystemScope(10)
		r := makeRouter(&scope, blocked, 10)
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/compliance/export-declarations", nil)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for role %s, got %d", blocked, w.Code)
		}
	}

	// 2. Missing AccessScope fails closed on GetExportDeclarations (empty array, never Firm B data)
	{
		r := makeRouter(nil, "firm_owner", 20)
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/compliance/export-declarations", nil)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 empty fail-closed response, got %d", w.Code)
		}
		var body struct {
			Pending []map[string]interface{} `json:"pending_declarations"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if len(body.Pending) != 0 {
			t.Fatalf("expected 0 pending declarations when scope missing, got %d", len(body.Pending))
		}
	}

	// 3. Cross-firm IDOR blocked (Firm A cannot touch Firm B's deal)
	{
		scopeA := authz.SystemScope(10)
		r := makeRouter(&scopeA, "firm_owner", 10)
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, "/compliance/products/"+strconv.Itoa(int(prodB.ID))+"/export-declaration-status", bytes.NewBufferString(`{"status":"CLEARED"}`))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Fatalf("expected 404 on cross-firm IDOR, got %d body=%s", w.Code, w.Body.String())
		}
	}

	// 4. Invalid status enum returns 400
	{
		scopeA := authz.SystemScope(10)
		r := makeRouter(&scopeA, "firm_owner", 10)
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, "/compliance/products/"+strconv.Itoa(int(prodA.ID))+"/export-declaration-status", bytes.NewBufferString(`{"status":"HACKED"}`))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid status enum, got %d", w.Code)
		}
	}

	// 5. CLEARED stamps export_declaration_filed=true; SUBMITTED_TO_BANK clears it
	{
		scopeA := authz.SystemScope(10)
		r := makeRouter(&scopeA, "firm_owner", 10)
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, "/compliance/products/"+strconv.Itoa(int(prodA.ID))+"/export-declaration-status", bytes.NewBufferString(`{"status":"CLEARED"}`))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 on CLEARED, got %d", w.Code)
		}
		var check models.LeadProduct
		db.First(&check, prodA.ID)
		if !check.ExportDeclarationFiled || check.ExportDeclarationFiledAt == nil {
			t.Fatal("expected export_declaration_filed=true and timestamp on CLEARED")
		}

		w2 := httptest.NewRecorder()
		req2 := httptest.NewRequest(http.MethodPut, "/compliance/products/"+strconv.Itoa(int(prodA.ID))+"/export-declaration-status", bytes.NewBufferString(`{"status":"SUBMITTED_TO_BANK"}`))
		req2.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w2, req2)
		var check2 models.LeadProduct
		db.First(&check2, prodA.ID)
		if check2.ExportDeclarationFiled || check2.ExportDeclarationFiledAt != nil {
			t.Fatalf("expected export_declaration_filed=false when moved back to SUBMITTED_TO_BANK, got filed=%v at=%v", check2.ExportDeclarationFiled, check2.ExportDeclarationFiledAt)
		}
	}

	// 6. MarkPaymentReceived is idempotent (preserves original timestamp & single activity)
	{
		scopeA := authz.SystemScope(10)
		r := makeRouter(&scopeA, "firm_owner", 10)

		w1 := httptest.NewRecorder()
		req1 := httptest.NewRequest(http.MethodPost, "/compliance/products/"+strconv.Itoa(int(prodA.ID))+"/mark-payment", nil)
		r.ServeHTTP(w1, req1)
		if w1.Code != http.StatusOK {
			t.Fatalf("first mark-payment failed: %d", w1.Code)
		}
		var firstResp map[string]interface{}
		_ = json.Unmarshal(w1.Body.Bytes(), &firstResp)
		ts1 := firstResp["payment_received_at"].(string)

		time.Sleep(15 * time.Millisecond)

		w2 := httptest.NewRecorder()
		req2 := httptest.NewRequest(http.MethodPost, "/compliance/products/"+strconv.Itoa(int(prodA.ID))+"/mark-payment", nil)
		r.ServeHTTP(w2, req2)
		var secondResp map[string]interface{}
		_ = json.Unmarshal(w2.Body.Bytes(), &secondResp)
		if secondResp["payment_received_at"].(string) != ts1 {
			t.Fatalf("expected idempotent timestamp %s, got %s", ts1, secondResp["payment_received_at"])
		}
		if secondResp["already_paid"] != true {
			t.Fatal("expected already_paid=true on second call")
		}
		var actCount int64
		db.Model(&models.DealActivity{}).Where("product_id = ?", prodA.ID).Count(&actCount)
		if actCount != 1 {
			t.Fatalf("expected exactly 1 system activity log, got %d", actCount)
		}
	}
}

func TestGlobalShipments_FailClosed_WhenScopeMissing(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupDashboardTestDB(t)

	lead := models.Lead{FirmID: 10, UserID: 10, ContactName: "Buyer S", PublicID: "lead_s"}
	db.Create(&lead)
	prod := models.LeadProduct{LeadID: lead.ID, PublicID: "deal_s", ProductName: "Cotton", LoadingPort: "Nhava Sheva", DestinationPort: "Jebel Ali"}
	db.Create(&prod)
	sh := models.Shipment{FirmID: 10, ProductID: &prod.ID, PublicID: "shp_1", BlNumber: "BL123", CurrentMilestone: "OCEAN_TRANSIT"}
	db.Create(&sh)

	shipRepo := repository.NewShipmentRepository(db)
	shipSvc := service.NewShipmentService(shipRepo, nil, true, nil)
	h := NewShipmentHandler(shipSvc)
	h.SetDB(db)

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("firm_id", uint(10))
		c.Set("role", "firm_owner")
		c.Next()
	})
	r.GET("/shipments/global", h.GetGlobalShipments)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/shipments/global", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 empty fail-closed response, got %d", w.Code)
	}
	if bytes.TrimSpace(w.Body.Bytes())[0] != '[' || string(bytes.TrimSpace(w.Body.Bytes())) != "[]" {
		t.Fatalf("expected [], got %s", w.Body.String())
	}
}

func TestDashboardAnalytics_SeparateCurrency_WeightedMargin_And_Aging(t *testing.T) {
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	fx := stubFX{rates: map[string]float64{
		"USD": 1.0,
		"EUR": 0.5,  // 1 EUR = 2 USD
		"INR": 100., // 100 INR = 1 USD
	}}

	paidAt := now.AddDate(0, -1, 0)
	leads := []models.Lead{
		{
			ID:          1,
			UserID:      10,
			ContactName: "Euro Buyer",
			Status:      "verified",
			Products: []models.LeadProduct{
				// Active Deal 1: EUR revenue (100 EUR = $200), INR cost (10,000 INR = $100), stuck >10d & idle >5d, compliance POSSIBLE
				{
					ID:                      101,
					PublicID:                "deal_101",
					ProductName:             "Tea",
					PipelineStage:           3,
					TargetPrice:             10,
					EstimatedQty:            10,
					TargetCurrency:          "EUR",
					DestinationCountry:      "United Arab Emirates",
					OverallComplianceStatus: "POSSIBLE",
					CreatedAt:               now.AddDate(0, 0, -20),
					StageHistory:            []models.ProductStageHistory{{CreatedAt: now.AddDate(0, 0, -12)}},
					Costs:                   models.DealCosts{ID: 1, Currency: "INR", CostOfGoods: 10000},
				},
				// Active Deal 2: unknown currency XYZ -> unconverted_deals_count = 1
				{
					ID:                 102,
					PublicID:           "deal_102",
					ProductName:        "Saffron",
					PipelineStage:      1,
					TargetPrice:        50,
					EstimatedQty:       2,
					TargetCurrency:     "XYZ",
					DestinationCountry: "DE",
					CreatedAt:          now.AddDate(0, 0, -2),
					StageHistory:       []models.ProductStageHistory{{CreatedAt: now.AddDate(0, 0, -2)}},
				},
				// Closed Deal 3: USD revenue ($800), USD cost ($600) -> closed_costed_deals = 1
				{
					ID:                103,
					PublicID:          "deal_103",
					ProductName:       "Rice",
					PipelineStage:     8,
					PaymentReceivedAt: &paidAt,
					TargetPrice:       80,
					EstimatedQty:      10,
					TargetCurrency:    "USD",
					CreatedAt:         now.AddDate(0, -2, 0),
					Costs:             models.DealCosts{ID: 2, Currency: "USD", CostOfGoods: 600, ActualCostOfGoods: 600},
				},
			},
		},
	}

	resp := buildDashboardAnalyticsPayload(leads, map[uint]string{10: "Alice"}, fx, 10, 5, false, now, nil)
	pl := resp["portfolio_pl"].(map[string]interface{})

	// Total costed revenue = $200 + $800 = $1000; costs = $100 + $600 = $700; profit = $300; weighted margin = 30.0%
	// (Unweighted mean would have been (50% + 25%) / 2 = 37.5% — proves weighted formula!)
	if pl["total_revenue"].(float64) != 1000 {
		t.Fatalf("expected total_revenue=1000, got %v", pl["total_revenue"])
	}
	if pl["total_costs"].(float64) != 700 {
		t.Fatalf("expected total_costs=700, got %v", pl["total_costs"])
	}
	if pl["gross_profit"].(float64) != 300 {
		t.Fatalf("expected gross_profit=300, got %v", pl["gross_profit"])
	}
	if math.Abs(pl["average_margin_percentage"].(float64)-30.0) > 0.01 {
		t.Fatalf("expected weighted margin 30.0, got %v", pl["average_margin_percentage"])
	}
	if pl["active_deals_with_costs"].(int) != 1 || pl["closed_costed_deals"].(int) != 1 {
		t.Fatalf("expected active=1 closed=1 costed deals, got active=%v closed=%v", pl["active_deals_with_costs"], pl["closed_costed_deals"])
	}
	if resp["unconverted_deals_count"].(int) != 1 {
		t.Fatalf("expected unconverted_deals_count=1, got %v", resp["unconverted_deals_count"])
	}
	// Deal 101 triggers both stage_stuck AND no_activity -> 2 alerts, 1 unique deal at risk!
	if resp["unique_deals_at_risk"].(int) != 1 || resp["total_alerts"].(int) != 2 {
		t.Fatalf("expected 1 unique deal / 2 alerts, got %v / %v", resp["unique_deals_at_risk"], resp["total_alerts"])
	}
	// Deal aging with stuckDaysLimit=10 -> <5d (deal 102), >10d (deal 101)
	aging := resp["deal_aging"].(map[string]interface{})
	if aging["fresh"].(int) != 1 || aging["stale"].(int) != 1 || aging["aging_label"].(string) != "5-10d" {
		t.Fatalf("unexpected deal_aging: %#v", aging)
	}
	// Top markets normalizes "United Arab Emirates" -> "AE" and flags compliance risk
	markets := resp["top_markets"].([]marketAccumulator)
	if len(markets) != 2 || markets[0].Country != "AE" || !markets[0].HasComplianceRisk || markets[0].ValueUSD != 200 {
		t.Fatalf("unexpected top_markets: %#v", markets)
	}
	// Employee redaction: must hide financial_intel realized/projected/costs
	empResp := buildDashboardAnalyticsPayload(leads, map[uint]string{10: "Alice"}, fx, 10, 5, true, now, nil)
	empPL := empResp["portfolio_pl"].(map[string]interface{})
	if empPL["costs_restricted"] != true || empPL["gross_profit"] != nil {
		t.Fatalf("expected restricted costs for employee, got %#v", empPL)
	}
	if empResp["employee_summary"] == nil {
		t.Fatal("expected employee_summary when hideCosts=true")
	}
	if empIntel := empResp["financial_intel"].(map[string]interface{}); empIntel["realized"] != nil || empIntel["cost_breakdown"] != nil || empIntel["standout_deals"] != nil || empIntel["payment_risk"] == nil {
		t.Fatalf("expected redacted financial_intel for employee (only payment_risk allowed), got %#v", empIntel)
	}

	// Verify locked closing-day FX keeps Closed Deals frozen while Open Deals follow live rate.
	lockedRate := 84.0
	lockedAt := now.AddDate(0, -1, 0)
	leads[0].Products[2].ClosingFxCurrency = "INR"
	leads[0].Products[2].ClosingFxRate = &lockedRate
	leads[0].Products[2].ClosingFxLockedAt = &lockedAt
	r1 := buildDashboardAnalyticsPayloadWithLocalCurrency(leads, map[uint]string{10: "Alice"}, fx, 10, 5, false, now, nil, "INR", 85.0)
	r2 := buildDashboardAnalyticsPayloadWithLocalCurrency(leads, map[uint]string{10: "Alice"}, fx, 10, 5, false, now, nil, "INR", 90.0)
	real1 := r1["financial_intel"].(map[string]interface{})["realized"].(map[string]interface{})
	real2 := r2["financial_intel"].(map[string]interface{})["realized"].(map[string]interface{})
	proj1 := r1["financial_intel"].(map[string]interface{})["projected"].(map[string]interface{})
	proj2 := r2["financial_intel"].(map[string]interface{})["projected"].(map[string]interface{})
	if real1["profit_local"].(float64) != 200*84.0 || real2["profit_local"].(float64) != 200*84.0 || real1["locked_fx_count"].(int) != 1 {
		t.Fatalf("expected frozen closed profit_local=16800 across live FX drift, got r1=%#v r2=%#v", real1, real2)
	}
	if proj1["revenue_local"].(float64) == proj2["revenue_local"].(float64) {
		t.Fatalf("expected open deals revenue_local to follow live FX rate, got %v vs %v", proj1["revenue_local"], proj2["revenue_local"])
	}
}

func TestCSV_FormulaInjection_Escaping(t *testing.T) {
	cases := map[string]string{
		"=CMD|' /C calc'!A0": "'=CMD|' /C calc'!A0",
		"+1+1":               "'+1+1",
		"-1+1":               "'-1+1",
		"@SUM(A1:A2)":        "'@SUM(A1:A2)",
		"\tfoo":              "'\tfoo",
		"\rbar":              "'\rbar",
		"-500.00":            "-500.00",
		"123.45":             "123.45",
		"Basmati Rice":       "Basmati Rice",
		"":                   "",
	}
	for in, want := range cases {
		if got := sanitizeCSVCell(in); got != want {
			t.Fatalf("sanitizeCSVCell(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGlobalShipments_Enriched_And_DeclarationsOwnerFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupDashboardTestDB(t)

	owner := models.User{Name: "Priya", Email: "priya@test.local", Role: "manager", FirmID: uintPtr(10)}
	db.Create(&owner)
	db.Create(&models.FirmProfile{UserID: 10, FirmCountry: "IN", ExportDeclarationDaysLimit: 30})
	lead := models.Lead{FirmID: 10, UserID: owner.ID, ContactName: "Buyer X", PublicID: "lead_x"}
	db.Create(&lead)
	paidOld := time.Now().AddDate(0, 0, -45)
	prod := models.LeadProduct{
		LeadID:                  lead.ID,
		OwnerUserID:             &owner.ID,
		PublicID:                "deal_x",
		ProductName:             "Mango Pulp",
		LoadingPort:             "INNSA",
		DestinationPort:         "AEJEA",
		PipelineStage:           8,
		TargetPrice:             50,
		EstimatedQty:            100,
		TargetCurrency:          "USD",
		PaymentReceivedAt:       &paidOld,
		ExportDeclarationStatus: "PENDING",
	}
	db.Create(&prod)
	sh := models.Shipment{FirmID: 10, ProductID: &prod.ID, PublicID: "shp_enr", BlNumber: "BL999", CurrentMilestone: "OCEAN_TRANSIT"}
	db.Create(&sh)

	// 1. Global shipments enriched when scope is present
	shipSvc := service.NewShipmentService(repository.NewShipmentRepository(db), nil, true, nil)
	shHandler := NewShipmentHandler(shipSvc)
	shHandler.SetDB(db)
	scope := authz.SystemScope(10)

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("firm_id", uint(10))
		c.Set("user_id", uint(10))
		c.Set("role", "firm_owner")
		c.Set("access_scope", scope)
		c.Next()
	})
	r.GET("/shipments/global", shHandler.GetGlobalShipments)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/shipments/global", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var shipRows []map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &shipRows); err != nil || len(shipRows) != 1 {
		t.Fatalf("expected 1 enriched shipment, got %d body=%s err=%v", len(shipRows), w.Body.String(), err)
	}
	if shipRows[0]["product_name"] != "Mango Pulp" || shipRows[0]["port_of_loading"] != "INNSA" || shipRows[0]["port_of_discharge"] != "AEJEA" || shipRows[0]["lead_public_id"] != "lead_x" {
		t.Fatalf("unexpected enriched shipment payload: %#v", shipRows[0])
	}

	// 2. GetExportDeclarations returns owner_user_id and owner_name
	gcHandler := NewGlobalComplianceHandler(db, repository.NewFirmRepository(db))
	r.GET("/compliance/export-declarations", gcHandler.GetExportDeclarations)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, httptest.NewRequest(http.MethodGet, "/compliance/export-declarations", nil))
	var declResp struct {
		Pending []struct {
			OwnerUserID   uint     `json:"owner_user_id"`
			OwnerName     string   `json:"owner_name"`
			TotalValueUSD *float64 `json:"total_value_usd"`
		} `json:"pending_declarations"`
	}
	if err := json.Unmarshal(w2.Body.Bytes(), &declResp); err != nil || len(declResp.Pending) != 1 {
		t.Fatalf("expected 1 declaration, got body=%s err=%v", w2.Body.String(), err)
	}
	if declResp.Pending[0].OwnerUserID != owner.ID || declResp.Pending[0].OwnerName != "Priya" {
		t.Fatalf("expected owner Priya (%d), got %+v", owner.ID, declResp.Pending[0])
	}
	if declResp.Pending[0].TotalValueUSD == nil || *declResp.Pending[0].TotalValueUSD != 5000 {
		t.Fatalf("expected total_value_usd=5000, got %v", declResp.Pending[0].TotalValueUSD)
	}
}

func TestExportCSV_NAMargin_And_FormulaEscaping_EndToEnd(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupDashboardTestDB(t)

	db.Create(&models.FirmProfile{UserID: 10, CompanyName: "TestCo"})
	lead := models.Lead{FirmID: 10, UserID: 10, ContactName: "=CMD|' /C calc'!A0", PublicID: "lead_csv"}
	db.Create(&lead)
	prod := models.LeadProduct{
		LeadID:         lead.ID,
		PublicID:       "deal_csv",
		DealNumber:     1,
		ProductName:    "+HYPERLINK(\"http://evil\")",
		PipelineStage:  2,
		TargetPrice:    100,
		EstimatedQty:   5,
		TargetCurrency: "USD",
	}
	db.Create(&prod)

	leadRepo := repository.NewLeadRepository(db)
	leadSvc := service.NewLeadService(leadRepo, nil, nil, nil, nil, nil, nil, nil, nil)
	lh := NewLeadHandler(leadSvc)
	scope := authz.SystemScope(10)

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("firm_id", uint(10))
		c.Set("user_id", uint(10))
		c.Set("role", "firm_owner")
		c.Set("access_scope", scope)
		c.Next()
	})
	r.GET("/analytics/export", lh.ExportCSV)
	r.GET("/analytics/dashboard", lh.GetAnalytics)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/analytics/export", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("export CSV failed: %d body=%s", w.Code, w.Body.String())
	}
	rows, err := csv.NewReader(bytes.NewReader(w.Body.Bytes())).ReadAll()
	if err != nil || len(rows) != 2 {
		t.Fatalf("expected header + 1 row, got len=%d err=%v", len(rows), err)
	}
	// Product Name = col 1, Buyer Name = col 4, Margin Percent = col 31
	if rows[1][1] != "'+HYPERLINK(\"http://evil\")" {
		t.Fatalf("expected escaped Product Name, got %q", rows[1][1])
	}
	if rows[1][4] != "'=CMD|' /C calc'!A0" {
		t.Fatalf("expected escaped Buyer Name, got %q", rows[1][4])
	}
	if rows[1][30] != "N/A" || rows[1][31] != "N/A" {
		t.Fatalf("expected Gross Profit and Margin Percent N/A when totalCosts == 0, got profit=%q margin=%q", rows[1][30], rows[1][31])
	}

	// Restricted employee cannot query another user's owner_id
	empScope := authz.NewRestrictedScope(10, 99, "employee", authz.VisibilityTeamPrivate, true, []uint{99})
	rEmp := gin.New()
	rEmp.Use(func(c *gin.Context) {
		c.Set("firm_id", uint(10))
		c.Set("user_id", uint(99))
		c.Set("role", "employee")
		c.Set("access_scope", empScope)
		c.Next()
	})
	rEmp.GET("/analytics/dashboard", lh.GetAnalytics)
	wEmp := httptest.NewRecorder()
	rEmp.ServeHTTP(wEmp, httptest.NewRequest(http.MethodGet, "/analytics/dashboard?owner_id=10", nil))
	if wEmp.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when employee filters by unauthorized owner_id, got %d", wEmp.Code)
	}
}

func TestEmployeeSummary_CountsUnverifiedDocs(t *testing.T) {
	now := time.Now()
	leads := []models.Lead{
		{
			ID:     1,
			UserID: 10,
			Products: []models.LeadProduct{
				{
					ID:            1,
					PipelineStage: 2,
					CreatedAt:     now,
					Documents:     []models.ProductDocument{{ID: 1, IsVerified: false}},
				},
				{
					ID:            2,
					PipelineStage: 2,
					CreatedAt:     now,
					Documents:     []models.ProductDocument{{ID: 2, IsVerified: true}},
				},
			},
		},
	}
	resp := buildDashboardAnalyticsPayload(leads, map[uint]string{10: "Alice"}, nil, 14, 5, true, now, nil)
	es := resp["employee_summary"].(map[string]interface{})
	if es["deals_pending_docs"].(int) != 1 {
		t.Fatalf("expected 1 deal pending/unverified docs, got %v", es["deals_pending_docs"])
	}
}

func uintPtr(v uint) *uint { return &v }

func TestFinancialIntel_10x_Metrics_And_Overrun(t *testing.T) {
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	fx := stubFX{rates: map[string]float64{"USD": 1.0, "INR": 100.0}}
	paidAt := now.AddDate(0, -1, 0)

	leads := []models.Lead{
		{
			ID:     1,
			UserID: 10,
			Products: []models.LeadProduct{
				// Deal 1: Active, LC secured, rev $1000, costs 50,000 INR ($500) + freight $100 = $600 -> profit $400 (40%), actual overrun ($700 actual)
				{
					ID:                      1,
					PublicID:                "deal_1",
					ProductName:             "Basmati",
					PipelineStage:           3,
					PaymentMethod:           "LC",
					TargetPrice:             100,
					EstimatedQty:            10,
					TargetCurrency:          "USD",
					OverallComplianceStatus: "POSSIBLE",
					CreatedAt:               now.AddDate(0, 0, -5),
					Costs: models.DealCosts{
						ID:                1,
						Currency:          "INR",
						CostOfGoods:       50000, // $500
						FreightCost:       10000, // $100
						ActualCostOfGoods: 60000, // $600
						ActualFreightCost: 10000, // $100 -> $700 actual vs $600 quoted (+$100)
					},
				},
				// Deal 2: Active, DA unverified credit exposure, rev $500, costs $600 -> loss -$100 (-20%)
				{
					ID:             2,
					PublicID:       "deal_2",
					ProductName:    "Saffron",
					PipelineStage:  2,
					PaymentMethod:  "DA",
					TargetPrice:    50,
					EstimatedQty:   10,
					TargetCurrency: "USD",
					CreatedAt:      now.AddDate(0, 0, -3),
					Costs: models.DealCosts{
						ID:          2,
						Currency:    "USD",
						CostOfGoods: 550,
						CustomsFees: 50,
					},
				},
				// Deal 3: Active, TT unverified, rev $300, empty DealCosts row (ID>0, sumCosts==0) -> MUST count as missing_costs, NOT 100% Best Deal!
				{
					ID:             3,
					PublicID:       "deal_3",
					ProductName:    "Pepper",
					PipelineStage:  1,
					PaymentMethod:  "TT",
					TargetPrice:    30,
					EstimatedQty:   10,
					TargetCurrency: "USD",
					CreatedAt:      now,
					Costs:          models.DealCosts{ID: 99, Currency: "USD"},
				},
				// Deal 4: Closed/paid, rev $400, costs $300 -> realized profit $100 (25%)
				{
					ID:                4,
					PublicID:          "deal_4",
					ProductName:       "Tea",
					PipelineStage:     8,
					PaymentReceivedAt: &paidAt,
					TargetPrice:       40,
					EstimatedQty:      10,
					TargetCurrency:    "USD",
					CreatedAt:         now.AddDate(0, -1, 0),
					Costs: models.DealCosts{
						ID:                3,
						Currency:          "USD",
						CostOfGoods:       250,
						BankCharges:       50,
						ActualCostOfGoods: 250,
						ActualBankCharges: 50,
					},
				},
				// Deal 5: Closed/paid with ONLY Initial Budget (no Actual Invoiced) -> excluded from realized profit!
				{
					ID:                5,
					PublicID:          "deal_5",
					ProductName:       "Apples",
					PipelineStage:     8,
					PaymentReceivedAt: &paidAt,
					TargetPrice:       20,
					EstimatedQty:      10,
					TargetCurrency:    "USD",
					CreatedAt:         now.AddDate(0, -1, 0),
					Costs: models.DealCosts{
						ID:          4,
						Currency:    "USD",
						CostOfGoods: 180,
					},
				},
			},
		},
	}

	resp := buildDashboardAnalyticsPayload(leads, map[uint]string{10: "Alice"}, fx, 14, 5, false, now, nil)
	fi := resp["financial_intel"].(map[string]interface{})

	realized := fi["realized"].(map[string]interface{})
	if realized["profit"].(float64) != 100 || realized["count"].(int) != 1 || realized["goods_cost"].(float64) != 250 || realized["other_cost"].(float64) != 50 || realized["uncosted_count"].(int) != 1 || realized["uncosted_sales_usd"].(float64) != 200 {
		t.Fatalf("expected realized profit 100 (1 costed, 1 uncosted=$200, goods=250, other=50), got %#v", realized)
	}
	// Deal 1 uses ActualCostOfGoods=$600 + ActualFreightCost=$100 = $700 effective cost (profit $300)!
	// Deal 2 uses $550 + $50 = $600 (loss -$100) -> projected net profit = $200!
	projected := fi["projected"].(map[string]interface{})
	if projected["profit"].(float64) != 200 || projected["count"].(int) != 2 || projected["uncosted_count"].(int) != 1 || projected["uncosted_sales_usd"].(float64) != 300 {
		t.Fatalf("expected projected profit 200 (2 deals, uncosted=1/$300), got %#v", projected)
	}
	cb := fi["cost_breakdown"].(map[string]interface{})
	if cb["goods"].(float64) != 1400 || cb["logistics"].(float64) != 100 || cb["duties_other"].(float64) != 100 {
		t.Fatalf("unexpected cost_breakdown: %#v", cb)
	}
	av := fi["actual_variance"].(map[string]interface{})
	if av["overrun_deals_count"].(int) != 1 || av["variance_usd"].(float64) != 100 {
		t.Fatalf("unexpected actual_variance: %#v", av)
	}
	pr := fi["payment_risk"].(map[string]interface{})
	if pr["secured_usd"].(float64) != 1000 || pr["credit_exposure_usd"].(float64) != 800 {
		t.Fatalf("unexpected payment_risk: %#v", pr)
	}
	if !isPaymentSecured(models.LeadProduct{PaymentMethod: "Letter of Credit"}) {
		t.Fatalf("expected 'Letter of Credit' to be classified as secured")
	}
	if isPaymentSecured(models.LeadProduct{PaymentMethod: "Open Account"}) {
		t.Fatalf("expected 'Open Account' to remain credit exposure")
	}
	mh := fi["margin_health"].(map[string]interface{})
	if mh["healthy_count"].(int) != 2 || mh["loss_count"].(int) != 1 || mh["compliance_blocked_profit"].(float64) != 300 {
		t.Fatalf("unexpected margin_health: %#v", mh)
	}
	mc := fi["missing_costs"].(map[string]interface{})
	if mc["count"].(int) != 1 || mc["value_usd"].(float64) != 300 {
		t.Fatalf("unexpected missing_costs: %#v", mc)
	}
	sd := fi["standout_deals"].(map[string]interface{})
	best := sd["best_deal"].(*dealMarginSnapshot)
	worst := sd["worst_deal"].(*dealMarginSnapshot)
	if best.ProductID != 1 || worst.ProductID != 2 {
		t.Fatalf("expected best=1 worst=2, got best=%+v worst=%+v", best, worst)
	}
}
