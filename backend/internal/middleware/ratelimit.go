package middleware

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

// rateLimiter defines a generic rate limiter that manages a thread-safe map of visitors
type rateLimiter struct {
	visitors map[string]*visitor
	mu       sync.RWMutex
	rate     rate.Limit
	burst    int
}

type visitor struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

func newRateLimiter(r rate.Limit, b int) *rateLimiter {
	rl := &rateLimiter{
		visitors: make(map[string]*visitor),
		rate:     r,
		burst:    b,
	}
	go rl.cleanupVisitors()
	return rl
}

func (rl *rateLimiter) getVisitor(key string) *rate.Limiter {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	v, exists := rl.visitors[key]
	if !exists {
		limiter := rate.NewLimiter(rl.rate, rl.burst)
		rl.visitors[key] = &visitor{
			limiter:  limiter,
			lastSeen: time.Now(),
		}
		return limiter
	}

	v.lastSeen = time.Now()
	return v.limiter
}

func (rl *rateLimiter) cleanupVisitors() {
	for {
		time.Sleep(time.Minute)

		rl.mu.Lock()
		for key, v := range rl.visitors {
			if time.Since(v.lastSeen) > 3*time.Minute {
				delete(rl.visitors, key)
			}
		}
		rl.mu.Unlock()
	}
}

// GlobalRateLimit restricts to 500 requests per minute per IP
var globalLimiter = newRateLimiter(rate.Every(time.Minute/500), 500)

func GlobalRateLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.ClientIP()
		limiter := globalLimiter.getVisitor(ip)
		if !limiter.Allow() {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "Too many requests. Please try again later."})
			return
		}
		c.Next()
	}
}

// AuthRateLimit restricts to 5 login attempts per minute per IP
var authLimiter = newRateLimiter(rate.Every(time.Minute/5), 5)

func AuthRateLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.ClientIP()
		limiter := authLimiter.getVisitor(ip)
		if !limiter.Allow() {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "Too many login attempts. Please try again later."})
			return
		}
		c.Next()
	}
}

// UserRateLimit restricts to 600 requests per minute per authenticated user
var userLimiter = newRateLimiter(rate.Every(time.Minute/600), 200)

func UserRateLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Try to get user_id from context (set by AuthMiddleware)
		userIDObj, exists := c.Get("user_id")
		if !exists {
			// Fallback to IP if not authenticated
			ip := c.ClientIP()
			limiter := userLimiter.getVisitor(ip)
			if !limiter.Allow() {
				c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "Too many requests. Please try again later."})
				return
			}
			c.Next()
			return
		}

		userID := fmt.Sprintf("%v", userIDObj)
		limiter := userLimiter.getVisitor(userID)
		if !limiter.Allow() {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "Too many requests for this user account. Please try again later."})
			return
		}
		c.Next()
	}
}

type cooldownStore struct {
	mu       sync.Mutex
	lastHit  map[string]time.Time
	cooldown time.Duration
}

func newCooldownStore(d time.Duration) *cooldownStore {
	cs := &cooldownStore{
		lastHit:  make(map[string]time.Time),
		cooldown: d,
	}
	go func() {
		for {
			time.Sleep(5 * time.Minute)
			cs.mu.Lock()
			for k, t := range cs.lastHit {
				if time.Since(t) > cs.cooldown*2 {
					delete(cs.lastHit, k)
				}
			}
			cs.mu.Unlock()
		}
	}()
	return cs
}

func (cs *cooldownStore) Allow(key string) (bool, int) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if prev, ok := cs.lastHit[key]; ok {
		elapsed := time.Since(prev)
		if elapsed < cs.cooldown {
			retry := int((cs.cooldown - elapsed).Seconds()) + 1
			if retry < 1 {
				retry = 1
			}
			return false, retry
		}
	}
	cs.lastHit[key] = time.Now()
	return true, 0
}

var forceRefreshCooldown = newCooldownStore(60 * time.Second)

// ForceRefreshRateLimit enforces a 60-second cooldown ONLY when ?force=true is requested,
// protecting free daily API credits (e.g., SimplyDuty, Gemini, WITS) while keeping normal
// cached reads completely unthrottled.
func ForceRefreshRateLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Query("force") != "true" {
			c.Next()
			return
		}
		userKey := c.ClientIP()
		if uid, ok := c.Get("user_id"); ok {
			userKey = fmt.Sprintf("u:%v", uid)
		}
		scope := c.FullPath()
		if pid := c.Param("id"); pid != "" {
			scope += ":" + pid
		}
		key := userKey + "|" + scope
		if ok, retryAfter := forceRefreshCooldown.Allow(key); !ok {
			c.Header("Retry-After", fmt.Sprintf("%d", retryAfter))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error":               fmt.Sprintf("Please wait %ds before forcing another live refresh.", retryAfter),
				"retry_after_seconds": retryAfter,
			})
			return
		}
		c.Next()
	}
}

// ResetForceRefreshCooldownForTest clears cooldown state between unit tests.
func ResetForceRefreshCooldownForTest() {
	forceRefreshCooldown.mu.Lock()
	forceRefreshCooldown.lastHit = make(map[string]time.Time)
	forceRefreshCooldown.mu.Unlock()
}
