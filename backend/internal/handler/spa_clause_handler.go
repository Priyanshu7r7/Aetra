package handler

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"exim-backend/internal/models"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
)

const maxSpaClauseHTMLBytes = 50000

var spaClauseKeyPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,100}$`)

type SpaClauseHandler struct {
	service *service.SpaClauseService
}

func NewSpaClauseHandler(s *service.SpaClauseService) *SpaClauseHandler {
	return &SpaClauseHandler{service: s}
}

// verifySpaProductScope blocks buyers and ensures :productId belongs to the authorized :id lead
// (and the caller's firm for non-super_admin), closing cross-tenant IDOR on nested productId params.
func (h *SpaClauseHandler) verifySpaProductScope(c *gin.Context, leadID, productID uint) bool {
	role := c.GetString("role")
	if role == "buyer" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		return false
	}
	db := h.service.DB()
	if db == nil {
		return true
	}
	q := db.Table("lead_products lp").
		Select("lp.id").
		Joins("JOIN leads l ON l.id = lp.lead_id").
		Where("lp.id = ? AND lp.lead_id = ? AND lp.deleted_at IS NULL AND l.deleted_at IS NULL", productID, leadID)
	if role != "super_admin" {
		q = q.Where("l.firm_id = ?", getTargetFirmID(c))
	}
	var resolved uint
	if err := q.Take(&resolved).Error; err != nil || resolved == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "deal not found"})
		return false
	}
	return true
}

// GetOverrides handles GET /api/leads/:id/products/:productId/spa-clauses
func (h *SpaClauseHandler) GetOverrides(c *gin.Context) {
	leadID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}
	productID, err := strconv.ParseUint(c.Param("productId"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}
	if !h.verifySpaProductScope(c, uint(leadID), uint(productID)) {
		return
	}

	overrides, err := h.service.GetOverridesByProduct(uint(productID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load SPA clauses"})
		return
	}

	response := make(map[string]models.SpaClauseOverride, len(overrides))
	for _, override := range overrides {
		response[override.ClauseKey] = override
	}

	c.JSON(http.StatusOK, response)
}

// UpsertOverride handles PUT /api/leads/:id/products/:productId/spa-clauses/:clauseKey
func (h *SpaClauseHandler) UpsertOverride(c *gin.Context) {
	leadID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}
	productID, err := strconv.ParseUint(c.Param("productId"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}
	clauseKey := strings.TrimSpace(c.Param("clauseKey"))
	if !spaClauseKeyPattern.MatchString(clauseKey) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid clause key"})
		return
	}
	if !h.verifySpaProductScope(c, uint(leadID), uint(productID)) {
		return
	}

	var input struct {
		ClauseTitle string `json:"clause_title"`
		ContentHTML string `json:"content_html" binding:"required"`
		IsDefault   bool   `json:"is_default"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "content_html is required"})
		return
	}

	title := strings.TrimSpace(input.ClauseTitle)
	if utf8.RuneCountInString(title) > maxClauseTitleRunes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "clause_title must be at most 255 characters"})
		return
	}
	if len(input.ContentHTML) > maxSpaClauseHTMLBytes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "content_html exceeds maximum length (50 KB)"})
		return
	}
	cleanHTML := sanitizeClauseHTML(input.ContentHTML)
	if cleanHTML == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "content_html cannot be empty after sanitization"})
		return
	}

	override := &models.SpaClauseOverride{
		LeadID:      uint(leadID),
		ProductID:   uint(productID),
		ClauseKey:   clauseKey,
		ClauseTitle: title,
		ContentHTML: cleanHTML,
		IsDefault:   input.IsDefault,
	}

	if err := h.service.UpsertOverride(override); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save SPA clause"})
		return
	}

	c.JSON(http.StatusOK, override)
}

// DeleteOverride handles DELETE /api/leads/:id/products/:productId/spa-clauses/:clauseKey
func (h *SpaClauseHandler) DeleteOverride(c *gin.Context) {
	leadID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}
	productID, err := strconv.ParseUint(c.Param("productId"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}
	clauseKey := strings.TrimSpace(c.Param("clauseKey"))
	if !spaClauseKeyPattern.MatchString(clauseKey) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid clause key"})
		return
	}
	if !h.verifySpaProductScope(c, uint(leadID), uint(productID)) {
		return
	}

	if err := h.service.DeleteOverride(uint(productID), clauseKey); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete SPA clause"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "override deleted successfully"})
}
