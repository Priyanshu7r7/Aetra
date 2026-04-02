package models

import (
	"time"
)

// ProductDocument represents an official trade document for a product at a specific pipeline stage.
type ProductDocument struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	ProductID uint      `gorm:"not null" json:"product_id"`
	Stage     int       `gorm:"not null" json:"stage"`
	FileName  string    `gorm:"not null" json:"file_name"`
	FilePath  string    `gorm:"not null" json:"file_path"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
