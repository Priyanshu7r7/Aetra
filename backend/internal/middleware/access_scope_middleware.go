package middleware

import (
	"net/http"
	"strings"

	"exim-backend/internal/authz"

	"github.com/gin-gonic/gin"
)

const accessScopeContextKey = "access_scope"

func resolveScopedFirmID(c *gin.Context, role string) uint {
	if raw, exists := c.Get("firm_id"); exists {
		if val, ok := raw.(uint); ok && val > 0 {
			return val
		}
	}
	// Only top-level owners own firm_id == user_id; managers and employees without
	// firm_id MUST fail closed instead of falling back to their own user_id.
	normRole := strings.ToLower(strings.TrimSpace(role))
	if normRole == "firm_owner" || normRole == "individual" {
		if raw, exists := c.Get("user_id"); exists {
			if val, ok := raw.(uint); ok {
				return val
			}
		}
	}
	return 0
}

// AccessScopeMiddleware resolves the authenticated user's AccessScope once per request
// and stores it in Gin context. Fails closed (never widens access) on any error.
func AccessScopeMiddleware(resolver *authz.Resolver) gin.HandlerFunc {
	return func(c *gin.Context) {
		if resolver == nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "access control unavailable"})
			return
		}
		role := c.GetString("role")
		firmID := resolveScopedFirmID(c, role)
		var userID uint
		if raw, exists := c.Get("user_id"); exists {
			if uid, ok := raw.(uint); ok {
				userID = uid
			}
		}

		scope, err := resolver.Resolve(firmID, userID, role)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "unable to resolve access scope"})
			return
		}
		c.Set(accessScopeContextKey, scope)
		c.Next()
	}
}

// GetAccessScope retrieves the resolved AccessScope from Gin context.
// Returns a fail-closed denied scope if missing.
func GetAccessScope(c *gin.Context) (authz.AccessScope, bool) {
	if c == nil {
		return authz.NewRestrictedScope(0, 0, "", authz.VisibilityTeamPrivate, true, nil), false
	}
	raw, exists := c.Get(accessScopeContextKey)
	if !exists {
		return authz.NewRestrictedScope(0, 0, "", authz.VisibilityTeamPrivate, true, nil), false
	}
	scope, ok := raw.(authz.AccessScope)
	if !ok {
		return authz.NewRestrictedScope(0, 0, "", authz.VisibilityTeamPrivate, true, nil), false
	}
	return scope, true
}
