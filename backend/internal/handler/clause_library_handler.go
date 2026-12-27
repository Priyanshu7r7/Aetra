package handler

import (
	"errors"
	"html"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"exim-backend/internal/models"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
	xnethtml "golang.org/x/net/html"
	"gorm.io/gorm"
)

const (
	maxClauseTitleRunes = 255
	maxClauseCategory   = 100
	maxClauseHTMLBytes  = 20000
)

var allowedClauseTags = map[string]bool{
	"p": true, "br": true, "b": true, "strong": true, "i": true, "em": true,
	"u": true, "s": true, "ul": true, "ol": true, "li": true, "span": true,
	"div": true, "blockquote": true, "h1": true, "h2": true, "h3": true, "h4": true,
}

var dropSubtreeClauseTags = map[string]bool{
	"script": true, "style": true, "iframe": true, "object": true, "embed": true,
	"svg": true, "math": true, "noscript": true, "template": true, "form": true,
}

// sanitizeClauseHTML strips all dangerous elements, event handlers, and attributes
// using a real HTML tokenizer (allowlist-only tags, zero attributes kept).
func sanitizeClauseHTML(raw string) string {
	tokenizer := xnethtml.NewTokenizer(strings.NewReader(raw))
	var out strings.Builder
	dropDepth := 0

	for {
		tt := tokenizer.Next()
		switch tt {
		case xnethtml.ErrorToken:
			return strings.TrimSpace(out.String())
		case xnethtml.StartTagToken:
			tn, _ := tokenizer.TagName()
			tag := strings.ToLower(string(tn))
			if dropSubtreeClauseTags[tag] {
				dropDepth++
				continue
			}
			if dropDepth > 0 {
				continue
			}
			if allowedClauseTags[tag] {
				out.WriteByte('<')
				out.WriteString(tag)
				out.WriteByte('>')
			}
		case xnethtml.EndTagToken:
			tn, _ := tokenizer.TagName()
			tag := strings.ToLower(string(tn))
			if dropSubtreeClauseTags[tag] {
				if dropDepth > 0 {
					dropDepth--
				}
				continue
			}
			if dropDepth > 0 {
				continue
			}
			if allowedClauseTags[tag] && tag != "br" {
				out.WriteString("</")
				out.WriteString(tag)
				out.WriteByte('>')
			}
		case xnethtml.SelfClosingTagToken:
			if dropDepth > 0 {
				continue
			}
			tn, _ := tokenizer.TagName()
			tag := strings.ToLower(string(tn))
			if tag == "br" {
				out.WriteString("<br>")
			}
		case xnethtml.TextToken:
			if dropDepth > 0 {
				continue
			}
			out.WriteString(html.EscapeString(string(tokenizer.Text())))
		}
	}
}

type ClauseLibraryHandler struct {
	service *service.ClauseLibraryService
}

func NewClauseLibraryHandler(s *service.ClauseLibraryService) *ClauseLibraryHandler {
	return &ClauseLibraryHandler{service: s}
}

func requireNonBuyerFirm(c *gin.Context) (uint, uint, bool) {
	role := c.GetString("role")
	if role == "buyer" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		return 0, 0, false
	}
	firmID := getTargetFirmID(c)
	var userID uint
	if v, ok := c.Get("user_id"); ok {
		if id, ok := v.(uint); ok {
			userID = id
		}
	}
	return firmID, userID, true
}

// GetClauses handles GET /api/clause-library
func (h *ClauseLibraryHandler) GetClauses(c *gin.Context) {
	firmID, _, ok := requireNonBuyerFirm(c)
	if !ok {
		return
	}
	if firmID == 0 {
		c.JSON(http.StatusOK, []models.ClauseLibrary{})
		return
	}

	clauses, err := h.service.GetClausesByFirm(firmID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load clause library"})
		return
	}
	c.JSON(http.StatusOK, clauses)
}

// CreateClause handles POST /api/clause-library
func (h *ClauseLibraryHandler) CreateClause(c *gin.Context) {
	firmID, userID, ok := requireNonBuyerFirm(c)
	if !ok {
		return
	}
	if firmID == 0 {
		c.JSON(http.StatusForbidden, gin.H{"error": "You must be associated with a firm to save clauses"})
		return
	}

	var input struct {
		ClauseTitle string `json:"clause_title" binding:"required"`
		ContentHTML string `json:"content_html" binding:"required"`
		Category    string `json:"category"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "clause_title and content_html are required"})
		return
	}

	title := strings.TrimSpace(input.ClauseTitle)
	cat := strings.TrimSpace(input.Category)
	if title == "" || utf8.RuneCountInString(title) > maxClauseTitleRunes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "clause_title must be between 1 and 255 characters"})
		return
	}
	if utf8.RuneCountInString(cat) > maxClauseCategory {
		c.JSON(http.StatusBadRequest, gin.H{"error": "category must be at most 100 characters"})
		return
	}
	if len(input.ContentHTML) > maxClauseHTMLBytes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "content_html exceeds maximum length (20 KB)"})
		return
	}
	cleanHTML := sanitizeClauseHTML(input.ContentHTML)
	if cleanHTML == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "content_html cannot be empty after sanitization"})
		return
	}

	clause := &models.ClauseLibrary{
		FirmID:      firmID,
		CreatedBy:   userID,
		ClauseTitle: title,
		ContentHTML: cleanHTML,
		Category:    cat,
	}
	if err := h.service.CreateClause(clause); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save clause"})
		return
	}
	c.JSON(http.StatusCreated, clause)
}

// UpdateClause handles PUT /api/clause-library/:id
func (h *ClauseLibraryHandler) UpdateClause(c *gin.Context) {
	firmID, _, ok := requireNonBuyerFirm(c)
	if !ok {
		return
	}
	if firmID == 0 {
		c.JSON(http.StatusForbidden, gin.H{"error": "You must be associated with a firm to update clauses"})
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid clause ID"})
		return
	}

	var input struct {
		ClauseTitle string `json:"clause_title" binding:"required"`
		ContentHTML string `json:"content_html" binding:"required"`
		Category    string `json:"category"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "clause_title and content_html are required"})
		return
	}

	title := strings.TrimSpace(input.ClauseTitle)
	cat := strings.TrimSpace(input.Category)
	if title == "" || utf8.RuneCountInString(title) > maxClauseTitleRunes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "clause_title must be between 1 and 255 characters"})
		return
	}
	if utf8.RuneCountInString(cat) > maxClauseCategory {
		c.JSON(http.StatusBadRequest, gin.H{"error": "category must be at most 100 characters"})
		return
	}
	if len(input.ContentHTML) > maxClauseHTMLBytes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "content_html exceeds maximum length (20 KB)"})
		return
	}
	cleanHTML := sanitizeClauseHTML(input.ContentHTML)
	if cleanHTML == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "content_html cannot be empty after sanitization"})
		return
	}

	clause := &models.ClauseLibrary{
		ID:          uint(id),
		FirmID:      firmID,
		ClauseTitle: title,
		ContentHTML: cleanHTML,
		Category:    cat,
	}
	if err := h.service.UpdateClause(clause); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Clause not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update clause"})
		return
	}
	c.JSON(http.StatusOK, clause)
}

// DeleteClause handles DELETE /api/clause-library/:id
func (h *ClauseLibraryHandler) DeleteClause(c *gin.Context) {
	firmID, _, ok := requireNonBuyerFirm(c)
	if !ok {
		return
	}
	if firmID == 0 {
		c.JSON(http.StatusForbidden, gin.H{"error": "You must be associated with a firm to delete clauses"})
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid clause ID"})
		return
	}

	if err := h.service.DeleteClause(uint(id), firmID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Clause not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete clause"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "clause deleted successfully"})
}
