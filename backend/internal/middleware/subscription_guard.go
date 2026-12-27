package middleware

import (
	"net/http"
	"strings"

	"exim-backend/internal/billing"

	"github.com/gin-gonic/gin"
)

func isSubscriptionGraceAllowedPath(fullPath string) bool {
	if fullPath == "/api/auth/logout" ||
		fullPath == "/api/auth/password" ||
		fullPath == "/api/billing/upgrade-request" ||
		fullPath == "/api/billing/entitlements" {
		return true
	}
	return strings.HasPrefix(fullPath, "/api/notifications")
}

// SubscriptionGuard enforces read-only grace mode for suspended/expired firms.
// Safe reads (GET/HEAD/OPTIONS — dashboards, PDFs, certificates, audit packs) stay open;
// non-whitelisted mutations return 402 Payment Required.
func SubscriptionGuard(resolver *billing.Resolver) gin.HandlerFunc {
	return func(c *gin.Context) {
		if resolver == nil {
			c.Next()
			return
		}
		role := strings.ToLower(strings.TrimSpace(c.GetString("role")))
		if role == "super_admin" || role == "buyer" {
			c.Next()
			return
		}
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			c.Next()
			return
		}
		if isSubscriptionGraceAllowedPath(c.FullPath()) {
			c.Next()
			return
		}

		firmID := resolveScopedFirmID(c, role)
		if firmID == 0 {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "unable to resolve firm subscription"})
			return
		}

		ent, err := resolver.Resolve(firmID)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "subscription verification unavailable"})
			return
		}
		if !ent.CanWrite() {
			c.AbortWithStatusJSON(http.StatusPaymentRequired, gin.H{
				"error":         "Your subscription is inactive or expired. Your account is in read-only mode — downloads remain available.",
				"code":          "SUBSCRIPTION_READ_ONLY",
				"status":        ent.Status,
				"required_plan": ent.PlanCode,
			})
			return
		}
		c.Next()
	}
}
