package middleware

import (
	"log"
	"time"

	"github.com/gin-gonic/gin"
)

// Logger returns a gin middleware that logs structured request info.
func Logger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		method := c.Request.Method

		// Process the request
		c.Next()

		// After the request
		duration := time.Since(start)
		status := c.Writer.Status()

		log.Printf("[%s] %s %d | %v | %s",
			method,
			path,
			status,
			duration,
			c.ClientIP(),
		)
	}
}
