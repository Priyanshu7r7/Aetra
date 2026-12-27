package cache

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

var defaultClient *redis.Client

// GetClient returns the initialized Redis client or nil when Redis is disabled.
func GetClient() *redis.Client {
	return defaultClient
}

// InitRedis creates and verifies a Redis connection, handling AWS ElastiCache specifics.
func InitRedis(redisURL string) (*redis.Client, error) {
	if strings.HasPrefix(redisURL, "redis://") && strings.Contains(redisURL, "amazonaws.com") {
		return nil, fmt.Errorf("FATAL SETUP ERROR: You are connecting to AWS ElastiCache using 'redis://'. If TLS Encryption in Transit is enabled, you MUST change your URL to start with 'rediss://' (with a double s) or the connection will hang indefinitely")
	}

	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, err
	}

	// Fail fast if connection hangs
	opts.DialTimeout = 5 * time.Second

	client := redis.NewClient(opts)

	// Test connection
	if err := client.Ping(context.Background()).Err(); err != nil {
		return nil, err
	}

	defaultClient = client
	return client, nil
}
