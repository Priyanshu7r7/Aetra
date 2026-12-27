package models

import (
	"time"
)

type ClauseLibrary struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	FirmID      uint      `gorm:"not null" json:"firm_id"`
	ClauseTitle string    `gorm:"type:varchar(255);not null" json:"clause_title"`
	ContentHTML string    `gorm:"type:text;not null" json:"content_html"`
	Category    string    `gorm:"type:varchar(100)" json:"category"`
	CreatedBy   uint      `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
}

func (ClauseLibrary) TableName() string {
	return "clause_library"
}
