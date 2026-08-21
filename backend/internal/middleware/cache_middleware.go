package middleware

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

type responseBodyWriter struct {
	gin.ResponseWriter
	body *bytes.Buffer
}

func (r responseBodyWriter) Write(b []byte) (int, error) {
	r.body.Write(b)
	return r.ResponseWriter.Write(b)
}

// APICache is an enterprise middleware for caching Gin responses in Redis.
func APICache(client *redis.Client, ttl time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Bypass caching entirely in development mode
		if os.Getenv("APP_ENV") == "development" {
			c.Next()
			return
		}
		
		// If Redis is not connected, gracefully bypass
		if client == nil {
			c.Next()
			return
		}

		// Ensure we only cache GET requests
		if c.Request.Method != http.MethodGet {
			c.Next()
			return
		}

		// Extract firm ID to ensure data isolation between tenants
		firmID := c.GetUint("firm_id")
		if firmID == 0 {
			c.Next()
			return
		}

		// Generate a unique cache key based on the exact path, query string, and firm ID
		cacheKey := fmt.Sprintf("api_cache:firm_%d:%s", firmID, c.Request.RequestURI)

		ctx := context.Background()

		// 1. Try to read from Redis
		val, err := client.Get(ctx, cacheKey).Result()
		if err == nil && val != "" {
			// Cache HIT
			c.Header("X-Cache", "HIT")
			c.Data(http.StatusOK, "application/json; charset=utf-8", []byte(val))
			c.Abort()
			return
		}

		// Cache MISS - We need to capture the response
		c.Header("X-Cache", "MISS")
		w := &responseBodyWriter{body: bytes.NewBufferString(""), ResponseWriter: c.Writer}
		c.Writer = w

		// Continue processing the request
		c.Next()

		// After request completes, check if it was successful (200 OK)
		if c.Writer.Status() == http.StatusOK {
			// Save the captured response body to Redis asynchronously to not block the current request
			go func(key, body string) {
				client.Set(context.Background(), key, body, ttl)
			}(cacheKey, w.body.String())
		}
	}
}
