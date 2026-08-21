package middleware

import (
	"strings"
	"time"

	"exim-backend/internal/audit"
	"exim-backend/internal/models"

	"github.com/gin-gonic/gin"
)

// AuditMiddleware logs mutations to the enterprise audit log.
func AuditMiddleware(writer *audit.Writer) gin.HandlerFunc {
	return func(c *gin.Context) {
		method := c.Request.Method
		path := c.Request.URL.Path

		// Only log mutations (writes), skip GET and OPTIONS to prevent noise.
		if method == "GET" || method == "OPTIONS" {
			c.Next()
			return
		}

		// Proceed with request
		c.Next()

		// Extract user details set by AuthMiddleware
		userIDRaw, userExists := c.Get("user_id")
		roleRaw, roleExists := c.Get("role")
		
		if !userExists || !roleExists {
			return // Cannot audit without user context (e.g. public login route)
		}
		
		userID := userIDRaw.(uint)
		role := roleRaw.(string)
		
		var firmIDPtr *uint
		if firmIDRaw, firmExists := c.Get("firm_id"); firmExists {
			firmID := firmIDRaw.(uint)
			firmIDPtr = &firmID
		}

		// Derive basic resource type and action based on the path
		// e.g. POST /api/leads -> action: CREATE_LEADS, resource_type: leads
		resourceType := "unknown"
		action := "UNKNOWN_ACTION"
		parts := strings.Split(strings.Trim(path, "/"), "/")
		if len(parts) >= 2 {
			resourceType = parts[1] // api/<resource>
		}

		switch method {
		case "POST":
			action = "CREATE_" + strings.ToUpper(resourceType)
		case "PUT", "PATCH":
			action = "UPDATE_" + strings.ToUpper(resourceType)
		case "DELETE":
			action = "DELETE_" + strings.ToUpper(resourceType)
		}
		
		// If there is an ID in the path (e.g., /api/leads/123), capture it
		resourceID := ""
		if len(parts) >= 3 {
			resourceID = parts[2]
		}

		// Construct audit log
		auditLog := models.AuditLog{
			UserID:       userID,
			FirmID:       firmIDPtr,
			Role:         role,
			Action:       action,
			ResourceType: resourceType,
			ResourceID:   resourceID,
			Method:       method,
			Path:         path,
			StatusCode:   c.Writer.Status(),
			ClientIP:     c.ClientIP(),
			CreatedAt:    time.Now(),
		}

		// Push to async queue (O(1) operation)
		writer.QueueLog(auditLog)
	}
}
