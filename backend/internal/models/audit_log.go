package models

import (
	"time"
)

// AuditLog records mutating actions performed by users for compliance and security auditing.
type AuditLog struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	UserID       uint      `gorm:"index;not null" json:"user_id"`
	FirmID       *uint     `gorm:"index" json:"firm_id,omitempty"`
	Role         string    `gorm:"not null" json:"role"`
	Action       string    `gorm:"not null" json:"action"`
	ResourceType string    `gorm:"not null" json:"resource_type"`
	ResourceID   string    `json:"resource_id,omitempty"`
	Method       string    `gorm:"not null" json:"method"`
	Path         string    `gorm:"not null" json:"path"`
	StatusCode   int       `gorm:"not null" json:"status_code"`
	ClientIP     string    `gorm:"not null" json:"client_ip"`
	CreatedAt    time.Time `gorm:"index;not null" json:"created_at"`
}
