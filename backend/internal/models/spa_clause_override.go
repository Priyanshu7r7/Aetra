package models

import (
	"time"
)

type SpaClauseOverride struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	LeadID      uint      `gorm:"not null" json:"lead_id"`
	ProductID   uint      `gorm:"not null" json:"product_id"`
	ClauseKey   string    `gorm:"type:varchar(100);not null" json:"clause_key"`
	ClauseTitle string    `gorm:"type:varchar(255);not null" json:"clause_title"`
	ContentHTML string    `gorm:"type:text;not null" json:"content_html"`
	IsDefault   bool      `gorm:"default:false" json:"is_default"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

