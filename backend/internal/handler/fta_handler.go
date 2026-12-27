package handler

import (
	"exim-backend/internal/service"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// FtaHandler exposes the Trade Intelligence engine over HTTP.
type FtaHandler struct {
	ftaService *service.FtaService
}

func NewFtaHandler(ftaService *service.FtaService) *FtaHandler {
	return &FtaHandler{ftaService: ftaService}
}

// Lookup handles POST /api/trade-intelligence
// Accepts a JSON body with trade lane details and returns the 3-in-1
// Trade Intelligence result (FTA savings + NTM alerts + market intel).
//
// Example request body:
//
//	{
//	  "origin_iso":     "IND",
//	  "dest_iso":       "GBR",
//	  "hs_code":        "610910",
//	  "shipment_value": 30000.00,
//	  "currency":       "GBP"
//	}
func (h *FtaHandler) Lookup(c *gin.Context) {
	var req service.TradeIntelligenceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid request body: " + err.Error(),
		})
		return
	}

	// Validate required fields
	if req.OriginISO == "" || req.DestISO == "" || req.HSCode == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "origin_iso, dest_iso, and hs_code are required",
		})
		return
	}

	// Default currency to USD if not provided
	if req.Currency == "" {
		req.Currency = "USD"
	}
	if c.Query("force") == "true" {
		req.ForceRefresh = true
	}
	req.Ctx = c.Request.Context()

	result, err := h.ftaService.LookupTradeIntelligence(req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, result)
}

// GetCached handles GET /api/trade-intelligence
// Strictly read-only cache lookup (memory -> PostgreSQL) with zero Gemini or WITS calls.
func (h *FtaHandler) GetCached(c *gin.Context) {
	origin := c.Query("origin")
	dest := c.Query("dest")
	hs := c.Query("hs")
	if origin == "" || dest == "" || hs == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "origin, dest, and hs query params are required",
		})
		return
	}

	var shipmentValue float64
	if rawVal := c.Query("shipment_value"); rawVal != "" {
		if v, err := strconv.ParseFloat(rawVal, 64); err == nil {
			shipmentValue = v
		}
	} else if rawVal := c.Query("value"); rawVal != "" {
		if v, err := strconv.ParseFloat(rawVal, 64); err == nil {
			shipmentValue = v
		}
	}

	currency := c.Query("currency")
	if currency == "" {
		currency = "USD"
	}

	resp := h.ftaService.GetCachedTradeIntelligence(service.TradeIntelligenceRequest{
		OriginISO:     origin,
		DestISO:       dest,
		HSCode:        hs,
		ShipmentValue: shipmentValue,
		Currency:      currency,
	})
	c.JSON(http.StatusOK, resp)
}
