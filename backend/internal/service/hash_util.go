package service

import (
	"crypto/sha256"
	"encoding/hex"
)

// ComputeSHA256 returns a lowercase hex-encoded SHA-256 digest (e.g. for generated PDFs).
func ComputeSHA256(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}
