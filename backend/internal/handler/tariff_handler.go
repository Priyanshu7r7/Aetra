package handler

import (
	"math"
	"net/http"
	"strconv"
	"strings"

	"exim-backend/internal/tariff"

	"github.com/gin-gonic/gin"
)

type TariffHandler struct {
	tariffSvc *tariff.TariffScheduleService
}

func NewTariffHandler(tariffSvc *tariff.TariffScheduleService) *TariffHandler {
	return &TariffHandler{tariffSvc: tariffSvc}
}

func parseNonNegativeFiniteQuery(c *gin.Context, key string, defaultVal float64) (float64, bool) {
	raw := strings.TrimSpace(c.Query(key))
	if raw == "" {
		return defaultVal, true
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": key + " must be a valid non-negative number"})
		return 0, false
	}
	return v, true
}

// LookupTariffBenefit returns the notified rate, cap, and calculated benefit for any HS Code.
func (h *TariffHandler) LookupTariffBenefit(c *gin.Context) {
	if c.GetString("role") == "buyer" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		return
	}

	hsnCode := strings.TrimSpace(c.Query("hs_code"))
	if hsnCode == "" {
		hsnCode = strings.TrimSpace(c.Query("hsn_code"))
	}
	normalizedHS := tariff.NormalizeHsn(hsnCode)
	if len(normalizedHS) < 4 || len(normalizedHS) > 10 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "hs_code must contain 4 to 10 digits"})
		return
	}

	country := strings.ToUpper(strings.TrimSpace(c.DefaultQuery("country", "IN")))
	scheme := strings.ToUpper(strings.TrimSpace(c.DefaultQuery("scheme", "RODTEP")))
	qtyUnit := strings.TrimSpace(c.DefaultQuery("qty_unit", "KGS"))
	firmOverride := strings.TrimSpace(c.Query("firm_override"))
	if len(country) > 4 || len(scheme) > 30 || len(qtyUnit) > 20 || len(firmOverride) > 20 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid query parameter length"})
		return
	}

	qty, ok := parseNonNegativeFiniteQuery(c, "qty", 1)
	if !ok {
		return
	}
	fobLocal, ok := parseNonNegativeFiniteQuery(c, "fob_local", 0)
	if !ok {
		return
	}
	fxRate, ok := parseNonNegativeFiniteQuery(c, "fx_rate", 1)
	if !ok {
		return
	}
	if fxRate == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "fx_rate must be greater than 0"})
		return
	}

	res := h.tariffSvc.CalculateBenefit(
		c.Request.Context(),
		country,
		scheme,
		normalizedHS,
		qty,
		qtyUnit,
		fobLocal,
		fxRate,
		firmOverride,
	)

	c.JSON(http.StatusOK, res)
}
