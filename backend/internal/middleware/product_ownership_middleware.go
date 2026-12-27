package middleware

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func resolveContextFirmID(c *gin.Context) uint {
	if firmID, exists := c.Get("firm_id"); exists {
		if val, ok := firmID.(uint); ok && val > 0 {
			return val
		}
	}
	if userID, exists := c.Get("user_id"); exists {
		if val, ok := userID.(uint); ok {
			return val
		}
	}
	return 0
}

func rewriteRouteParam(c *gin.Context, key, value string) {
	for i := range c.Params {
		if c.Params[i].Key == key {
			c.Params[i].Value = value
			return
		}
	}
}

// RequireEntityOwnership enforces strict firm-level tenant ownership and supports resolving
// either opaque public_id slugs (lead_... / deal_...) or legacy numeric IDs on /leads/:id and
// /leads/products/:id routes. Must run after AuthMiddleware.
func RequireEntityOwnership(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if db == nil {
			c.Next()
			return
		}

		fullPath := c.FullPath()
		// When AccessScopeMiddleware ran ahead of us, delegate all route guards to AccessScope
		// (covering firm isolation + team_private ownership + all 35+ child/bypass routes).
		if scope, hasScope := GetAccessScope(c); hasScope {
			if !enforceScopedRouteGuards(c, db, scope, fullPath) {
				return
			}
			c.Next()
			return
		}

		role := strings.ToLower(c.GetString("role"))
		isSuperAdmin := role == "super_admin"
		firmID := resolveContextFirmID(c)

		// 1. Protect /api/leads/products/:id/* (skipping static /api/leads/products/generated/:docId/*)
		if strings.HasPrefix(fullPath, "/api/leads/products/:id") {
			ref := strings.TrimSpace(c.Param("id"))
			if ref == "" {
				c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid deal identifier"})
				return
			}

			includeDeleted := strings.HasSuffix(fullPath, "/restore") || strings.HasSuffix(fullPath, "/permanent")
			q := db.Table("lead_products lp").
				Select("lp.id").
				Joins("JOIN leads l ON l.id = lp.lead_id")
			if !includeDeleted {
				q = q.Where("lp.deleted_at IS NULL AND l.deleted_at IS NULL")
			}
			if !isSuperAdmin {
				q = q.Where("l.firm_id = ?", firmID)
			}
			if numID, err := strconv.ParseUint(ref, 10, 64); err == nil && numID > 0 {
				q = q.Where("lp.id = ?", numID)
			} else if strings.HasPrefix(ref, "deal_") {
				q = q.Where("lp.public_id = ?", ref)
			} else {
				c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid deal identifier"})
				return
			}

			var productID uint
			if err := q.Take(&productID).Error; err != nil || productID == 0 {
				c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "deal not found"})
				return
			}
			rewriteRouteParam(c, "id", strconv.FormatUint(uint64(productID), 10))
			c.Set("resolved_product_id", productID)
			c.Next()
			return
		}

		// 2. Protect & resolve /api/leads/:id/* (skipping static /leads/deleted, /leads/deals/..., etc.)
		if strings.HasPrefix(fullPath, "/api/leads/:id") {
			ref := strings.TrimSpace(c.Param("id"))
			if ref == "" {
				c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid lead identifier"})
				return
			}

			includeDeleted := strings.HasSuffix(fullPath, "/restore") || strings.HasSuffix(fullPath, "/permanent")
			q := db.Table("leads").Select("id")
			if !includeDeleted {
				q = q.Where("deleted_at IS NULL")
			}
			if !isSuperAdmin {
				q = q.Where("firm_id = ?", firmID)
			}
			if numID, err := strconv.ParseUint(ref, 10, 64); err == nil && numID > 0 {
				q = q.Where("id = ?", numID)
			} else if strings.HasPrefix(ref, "lead_") {
				q = q.Where("public_id = ?", ref)
			} else {
				c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid lead identifier"})
				return
			}

			var leadID uint
			if err := q.Take(&leadID).Error; err != nil || leadID == 0 {
				c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "lead not found"})
				return
			}
			rewriteRouteParam(c, "id", strconv.FormatUint(uint64(leadID), 10))
			c.Set("resolved_lead_id", leadID)
		}

		c.Next()
	}
}
