package store

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type redisStore struct {
	client *redis.Client
}

// NewRedisStore creates a TokenStore backed by Redis.
func NewRedisStore(client *redis.Client) TokenStore {
	return &redisStore{client: client}
}

func (r *redisStore) getRedisKey(userID uint, token string) string {
	return fmt.Sprintf("refresh_token:%d:%s", userID, token)
}

func (r *redisStore) SaveRefreshToken(userID uint, token string, expiresIn time.Duration) error {
	ctx := context.Background()
	key := r.getRedisKey(userID, token)
	
	// Save the token with an automatic expiration in Redis
	return r.client.Set(ctx, key, "valid", expiresIn).Err()
}

func (r *redisStore) ValidateRefreshToken(userID uint, token string) (bool, error) {
	ctx := context.Background()
	key := r.getRedisKey(userID, token)
	
	val, err := r.client.Get(ctx, key).Result()
	if err == redis.Nil {
		return false, nil // Token not found or expired
	} else if err != nil {
		return false, err
	}
	
	return val == "valid", nil
}

func (r *redisStore) RevokeRefreshToken(userID uint, token string) error {
	ctx := context.Background()
	key := r.getRedisKey(userID, token)
	return r.client.Del(ctx, key).Err()
}

func (r *redisStore) RevokeAllUserTokens(userID uint) error {
	ctx := context.Background()
	// In a real production setup with millions of keys, you would use Redis SETs to group
	// a user's tokens to avoid using the SCAN command. For simplicity here, we SCAN for the prefix.
	prefix := fmt.Sprintf("refresh_token:%d:*", userID)
	
	iter := r.client.Scan(ctx, 0, prefix, 0).Iterator()
	for iter.Next(ctx) {
		err := r.client.Del(ctx, iter.Val()).Err()
		if err != nil {
			return err
		}
	}
	return iter.Err()
}
