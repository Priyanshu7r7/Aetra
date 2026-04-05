package models

import "time"

// ProductStageHistory tracks when a product reaches a specific milestone in the trade pipeline.
type ProductStageHistory struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	ProductID uint      `gorm:"not null;index" json:"product_id"`
	StageID   int       `gorm:"not null;default:1" json:"stage_id"` // 1-8
	CreatedAt time.Time `json:"created_at"`
}
