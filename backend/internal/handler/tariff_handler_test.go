package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"exim-backend/internal/models"
	"exim-backend/internal/tariff"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestTariffHandler_ValidationAndUnitMismatch(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.CustomsTariffSchedule{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	capVal := 4.0
	_ = db.Create(&models.CustomsTariffSchedule{
		CountryCode:  "IN",
		SchemeType:   "RODTEP",
		EntryNumber:  1,
		HsCode:       "10063020",
		Description:  "Basmati rice",
		RateType:     "PERCENT",
		RateValue:    2.0,
		CapPerUnit:   &capVal,
		Uqc:          "KGS",
		Notification: "Notification No. 32 Dated 30.09.2024",
		IsActive:     true,
	}).Error

	h := NewTariffHandler(tariff.NewTariffScheduleService(db))

	// 1. Buyer blocked (403)
	wBuyer := httptest.NewRecorder()
	cBuyer, _ := gin.CreateTestContext(wBuyer)
	cBuyer.Request, _ = http.NewRequest("GET", "/api/tariff/lookup?hs_code=10063020", nil)
	cBuyer.Set("role", "buyer")
	h.LookupTariffBenefit(cBuyer)
	if wBuyer.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for buyer, got %d", wBuyer.Code)
	}

	// 2. Bad HS code & invalid fx_rate rejected (400)
	for _, url := range []string{
		"/api/tariff/lookup?hs_code=12",
		"/api/tariff/lookup?hs_code=10063020&fx_rate=0",
		"/api/tariff/lookup?hs_code=10063020&qty=-5",
		"/api/tariff/lookup?hs_code=10063020&fob_local=NaN",
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request, _ = http.NewRequest("GET", url, nil)
		c.Set("role", "firm_owner")
		h.LookupTariffBenefit(c)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for %s, got %d (%s)", url, w.Code, w.Body.String())
		}
	}

	// 3. Valid lookup returns Notification & cap math
	wOK := httptest.NewRecorder()
	cOK, _ := gin.CreateTestContext(wOK)
	cOK.Request, _ = http.NewRequest("GET", "/api/tariff/lookup?hs_code=1006.30.20&qty=1000&qty_unit=KGS&fob_local=1000000&fx_rate=84", nil)
	cOK.Set("role", "firm_owner")
	h.LookupTariffBenefit(cOK)
	if wOK.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", wOK.Code, wOK.Body.String())
	}
	if body := wOK.Body.String(); !containsAll(body, `"cap_applied":true`, `"benefit_local":4000`, `"Notification No. 32 Dated 30.09.2024"`) {
		t.Fatalf("unexpected tariff response: %s", body)
	}

	// 4. Incompatible unit flags unit_mismatch
	wMis := httptest.NewRecorder()
	cMis, _ := gin.CreateTestContext(wMis)
	cMis.Request, _ = http.NewRequest("GET", "/api/tariff/lookup?hs_code=10063020&qty=200&qty_unit=UNT&fob_local=1000000&fx_rate=84", nil)
	cMis.Set("role", "firm_owner")
	h.LookupTariffBenefit(cMis)
	if wMis.Code != http.StatusOK || !containsAll(wMis.Body.String(), `"unit_mismatch":true`) {
		t.Fatalf("expected unit_mismatch=true, got %d %s", wMis.Code, wMis.Body.String())
	}
}

func containsAll(haystack string, needles ...string) bool {
	for _, n := range needles {
		found := false
		for i := 0; i+len(n) <= len(haystack); i++ {
			if haystack[i:i+len(n)] == n {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
