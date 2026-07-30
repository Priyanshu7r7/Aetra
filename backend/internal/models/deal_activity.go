package models

import "time"

// DealActivity tracks daily communication updates per product.
// Each product in a deal has its own activity timeline (e.g., Sugar has separate updates from Rice).
type DealActivity struct {
	ID            uint       `gorm:"primaryKey" json:"id"`
	ProductID     uint       `gorm:"not null;index" json:"product_id"`                    // FK to LeadProduct
	StageID       uint       `gorm:"not null;default:1" json:"stage_id"`                  // Pipeline context (1-8)
	Platform      string     `gorm:"not null;default:'WhatsApp'" json:"platform"`         // User-typed: WhatsApp, LinkedIn, Email, etc.
	ActivityType  string     `gorm:"not null;default:'Interaction'" json:"activity_type"` // User-typed: Message, Call, Meeting, etc.
	Summary       string     `gorm:"type:text;not null" json:"summary"`
	Remarks       string     `gorm:"type:text" json:"remarks"`
	BuyerResponse string     `gorm:"type:text" json:"buyer_response"`
	NextAction    string     `gorm:"type:text" json:"next_action"`
	FollowUpDate  *time.Time `json:"follow_up_date"`
	OccurredAt    *time.Time `json:"occurred_at"`
	CreatedAt     time.Time  `json:"created_at"`
}
