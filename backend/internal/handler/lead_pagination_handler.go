package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// GetLeadDeals handles GET /api/leads/:id/deals?status=all|running|closed&q=...&page=1&limit=8
func (h *LeadHandler) GetLeadDeals(c *gin.Context) {
	firmID := getTargetFirmID(c)
	scope := requestAccessScope(c, firmID)
	leadID, err := h.service.ResolveLeadID(firmID, c.Param("id"))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "lead not found"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "8"))
	status := c.DefaultQuery("status", "all")
	search := c.Query("q")

	result, err := h.service.ListLeadDealsPageScoped(scope, leadID, status, search, page, limit)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "lead not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if !scope.CanViewCosts() && result != nil {
		for i := range result.Items {
			redactDealCosts(&result.Items[i])
		}
	}

	c.JSON(http.StatusOK, result)
}

// ResolveDeal handles GET /api/leads/deals/:dealRef/resolve to map either a deal public_id ("deal_...")
// or legacy numeric deal ID ("51") to its canonical lead & deal identifiers cleanly scoped by firm_id.
func (h *LeadHandler) ResolveDeal(c *gin.Context) {
	firmID := getTargetFirmID(c)
	scope := requestAccessScope(c, firmID)

	res, err := h.service.ResolveDealRefScoped(scope, c.Param("dealRef"))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "deal not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, res)
}
