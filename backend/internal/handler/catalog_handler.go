package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"exim-backend/internal/doccatalog"
)

// CatalogHandler handles requests for unified document catalog SSOT
type CatalogHandler struct{}

// NewCatalogHandler creates a new CatalogHandler instance
func NewCatalogHandler() *CatalogHandler {
	return &CatalogHandler{}
}

// GetCatalog returns registered documents in the unified catalog.
// By default returns generated documents (for 21-document catalog compatibility);
// pass ?include_uploads=true to include canonical upload slot descriptors as well.
// GET /api/documents/catalog
func (h *CatalogHandler) GetCatalog(c *gin.Context) {
	scopeFilter := c.Query("scope")
	includeUploads := c.Query("include_uploads") == "true"

	var docs []*doccatalog.DocumentDescriptor
	if includeUploads {
		all := doccatalog.GetAllUnified()
		if scopeFilter != "" {
			for _, d := range all {
				if d.Scope == doccatalog.DocumentScope(scopeFilter) {
					docs = append(docs, d)
				}
			}
		} else {
			docs = all
		}
	} else if scopeFilter != "" {
		docs = doccatalog.GetByScope(doccatalog.DocumentScope(scopeFilter))
	} else {
		docs = doccatalog.GetAll()
	}

	c.JSON(http.StatusOK, gin.H{
		"documents": docs,
		"total":     len(docs),
	})
}
