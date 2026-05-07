package models

import "time"

// DealPhaseConfirmation stores the manual checklist ticks for a deal phase.
type DealPhaseConfirmation struct {
	ID                uint      `json:"id" gorm:"primaryKey"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
	ProductID         uint      `json:"product_id" gorm:"index;not null"`
	PhaseNumber       int       `json:"phase_number" gorm:"index;not null"`
	ConfirmationKey   string    `json:"confirmation_key" gorm:"index;not null"`
	ConfirmedAt       time.Time `json:"confirmed_at"`
	ConfirmedByUserID uint      `json:"confirmed_by_user_id"`
}
