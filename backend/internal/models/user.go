package models

import (
	"time"

	"gorm.io/gorm"
)

// User represents an individual or firm using the platform.
type User struct {
	ID        uint           `gorm:"primaryKey" json:"id"`
	Type      string         `gorm:"not null" json:"type"`  // "individual" or "firm"
	Name      string         `gorm:"not null" json:"name"`
	Email     string         `gorm:"unique;not null" json:"email"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
	Leads     []Lead         `json:"leads,omitempty"`
}
