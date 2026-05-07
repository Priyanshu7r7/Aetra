package handler

import (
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
	firmID := c.GetUint("firm_id")
	query := c.Query("q")

	results, err := h.searchService.GlobalSearch(firmID, query)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to perform global search"})
		return
	}

	c.JSON(http.StatusOK, results)
}
