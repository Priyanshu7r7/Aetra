package store

import "time"

// TokenStore defines the interface for managing refresh tokens.
type TokenStore interface {
	// SaveRefreshToken stores a refresh token for a given user until it expires.
	SaveRefreshToken(userID uint, token string, expiresIn time.Duration) error
	
	// ValidateRefreshToken checks if a given token is valid for a given user.
	// Returns true if valid, false if invalid or expired.
	ValidateRefreshToken(userID uint, token string) (bool, error)
	
	// RevokeRefreshToken deletes a specific refresh token.
	RevokeRefreshToken(userID uint, token string) error
	
	// RevokeAllUserTokens deletes all refresh tokens for a given user (Global Sign-Out).
	RevokeAllUserTokens(userID uint) error
}
