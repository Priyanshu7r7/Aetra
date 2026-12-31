package handler

import (
	"errors"
	"net/http"
	"strconv"

	"exim-backend/internal/authz"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// OrgHierarchyHandler exposes Owner-only reporting-line management endpoints.
type OrgHierarchyHandler struct {
	svc           *service.OrgHierarchyService
	authzResolver *authz.Resolver
}

func NewOrgHierarchyHandler(db *gorm.DB, resolver *authz.Resolver) *OrgHierarchyHandler {
	return &OrgHierarchyHandler{
		svc:           service.NewOrgHierarchyService(db),
		authzResolver: resolver,
	}
}

// UpdateUserManager handles PUT /api/users/:id/manager.
// Restricted to firm_owner / super_admin so managers cannot hijack other managers' reports.
func (h *OrgHierarchyHandler) UpdateUserManager(c *gin.Context) {
	rawID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || rawID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user id"})
		return
	}
	targetUserID := uint(rawID)

	var req struct {
		ManagerID *uint `json:"manager_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	firmID := getTargetFirmID(c)
	if c.GetString("role") == "super_admin" {
		if qFirm := c.Query("firm_id"); qFirm != "" {
			if parsed, pErr := strconv.ParseUint(qFirm, 10, 32); pErr == nil && parsed > 0 {
				firmID = uint(parsed)
			}
		}
	}

	res, err := h.svc.SetUserManager(firmID, targetUserID, req.ManagerID)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrOrgUserNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		case errors.Is(err, service.ErrOrgManagerNotFound),
			errors.Is(err, service.ErrOrgInvalidTargetRole),
			errors.Is(err, service.ErrOrgInvalidMgrRole),
			errors.Is(err, service.ErrOrgSelfLoop),
			errors.Is(err, service.ErrOrgCycleDetected):
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update reporting manager"})
		}
		return
	}

	// Evict all cached firm scopes immediately so access swaps take effect with zero 30s delay.
	if h.authzResolver != nil {
		h.authzResolver.InvalidateFirm(firmID)
	}
	c.JSON(http.StatusOK, res)
}
