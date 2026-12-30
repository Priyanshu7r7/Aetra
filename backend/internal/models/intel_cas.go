package models

import "time"

// IntelPayloadBlob stores an immutable, SHA-256 content-addressed Product Intelligence JSON payload.
// Rows are insert-once (never updated in place) to avoid PostgreSQL TOAST bloat across thousands of deals.
type IntelPayloadBlob struct {
	PayloadHash string    `gorm:"primaryKey;type:char(64)" json:"payload_hash"`
	PayloadJSON string    `gorm:"type:jsonb;not null" json:"payload_json"`
	ByteSize    int       `gorm:"not null" json:"byte_size"`
	CreatedAt   time.Time `gorm:"not null" json:"created_at"`
}

func (IntelPayloadBlob) TableName() string {
	return "intel_payload_blobs"
}

// DealIntelUnlock is a compact pointer unlocking a deal's Product Intelligence snapshot for the whole firm.
// Contains zero JSONB payload data so unlock status checks never incur TOAST decompression overhead.
type DealIntelUnlock struct {
	ID               uint      `gorm:"primaryKey" json:"id"`
	FirmID           uint      `gorm:"not null;uniqueIndex:idx_deal_intel_unlocks_unique_lane;index:idx_deal_intel_unlocks_latest" json:"firm_id"`
	ProductID        uint      `gorm:"not null;uniqueIndex:idx_deal_intel_unlocks_unique_lane;index:idx_deal_intel_unlocks_latest" json:"product_id"`
	LaneSignature    string    `gorm:"type:varchar(160);not null;uniqueIndex:idx_deal_intel_unlocks_unique_lane" json:"lane_signature"`
	PayloadHash      string    `gorm:"type:char(64);not null" json:"payload_hash"`
	UnlockedByUserID uint      `gorm:"not null;default:0" json:"unlocked_by_user_id"`
	TokensCharged    int       `gorm:"not null;default:1" json:"tokens_charged"`
	Version          int       `gorm:"not null;default:1" json:"version"`
	UnlockedAt       time.Time `gorm:"not null;index:idx_deal_intel_unlocks_latest" json:"unlocked_at"`
}

func (DealIntelUnlock) TableName() string {
	return "deal_intel_unlocks"
}
