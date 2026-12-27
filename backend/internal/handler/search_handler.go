package handler

import (
	"exim-backend/internal/authz"
	"exim-backend/internal/middleware"
	"exim-backend/internal/service"
	"net/http"

	"github.com/gin-gonic/gin"
)

type SearchHandler struct {
	searchService *service.SearchService
}

func NewSearchHandler(searchService *service.SearchService) *SearchHandler {
	return &SearchHandler{searchService: searchService}
}

func (h *SearchHandler) Search(c *gin.Context) {
	scope, ok := middleware.GetAccessScope(c)
	if !ok {
		scope = authz.SystemScope(getTargetFirmID(c))
	}
	query := c.Query("q")

	results, err := h.searchService.GlobalSearchScoped(scope, query)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to perform global search"})
		return
	}

	c.JSON(http.StatusOK, results)
}
