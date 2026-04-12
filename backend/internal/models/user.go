package models

import (
	"time"

	"gorm.io/gorm"
)

// User represents a platform user with a specific role in the hierarchy.
// Roles: super_admin, firm_owner, manager, employee
type User struct {
	ID           uint           `gorm:"primaryKey" json:"id"`
	Role         string         `gorm:"not null" json:"role"`
	Name         string         `gorm:"not null" json:"name"`
	Email        string         `gorm:"unique;not null" json:"email"`
	PasswordHash string         `gorm:"not null" json:"-"`
	FirmID       *uint          `json:"firm_id,omitempty"`
	CreatedByID  *uint          `json:"created_by_id,omitempty"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`
	Leads        []Lead         `json:"leads,omitempty"`
}
