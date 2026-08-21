package handler

import (
	"net/http"
	"strconv"

	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
)

type AuditHandler struct {
	auditService service.AuditService
}

func NewAuditHandler(auditService service.AuditService) *AuditHandler {
	return &AuditHandler{auditService: auditService}
}

func (h *AuditHandler) GetLogs(c *gin.Context) {
	// Parse pagination
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))

	// Parse filters
	var firmIDPtr, userIDPtr *uint
	
	if firmIDStr := c.Query("firm_id"); firmIDStr != "" {
		if id, err := strconv.ParseUint(firmIDStr, 10, 32); err == nil {
			val := uint(id)
			firmIDPtr = &val
		}
	}
	
	if userIDStr := c.Query("user_id"); userIDStr != "" {
		if id, err := strconv.ParseUint(userIDStr, 10, 32); err == nil {
			val := uint(id)
			userIDPtr = &val
		}
	}
	
	action := c.Query("action")

	logs, total, err := h.auditService.GetLogs(firmIDPtr, userIDPtr, action, page, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch audit logs"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":  logs,
		"total": total,
		"page":  page,
		"limit": limit,
	})
}
