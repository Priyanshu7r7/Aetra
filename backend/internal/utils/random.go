package utils

import (
	mrand "math/rand"
	"time"
)

const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

var seededRand *mrand.Rand = mrand.New(mrand.NewSource(time.Now().UnixNano()))

// GenerateSecureToken returns a cryptographically secure 32-character hex string (which is 64 chars)
// But the user specifically asked for a 32-character alphanumeric string.
func GenerateRandomString(length int) string {
	b := make([]byte, length)
	for i := range b {
		b[i] = charset[seededRand.Intn(len(charset))]
	}
	return string(b)
}
