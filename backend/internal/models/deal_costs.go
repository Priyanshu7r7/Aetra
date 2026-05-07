package models

import (
	"time"

	"gorm.io/gorm"
)

// DealCosts tracks all P&L costs associated with a specific deal (product).
type DealCosts struct {
	ID                    uint           `gorm:"primaryKey" json:"id"`
	ProductID             uint           `gorm:"uniqueIndex;not null" json:"product_id"`
	CostOfGoods           float64        `gorm:"type:numeric;default:0" json:"cost_of_goods"`
	FreightCost           float64        `gorm:"type:numeric;default:0" json:"freight_cost"`
	InsuranceCost         float64        `gorm:"type:numeric;default:0" json:"insurance_cost"`
	InspectionFees        float64        `gorm:"type:numeric;default:0" json:"inspection_fees"`
	CustomsFees           float64        `gorm:"type:numeric;default:0" json:"customs_fees"`
	BankCharges           float64        `gorm:"type:numeric;default:0" json:"bank_charges"`
	OtherCosts            float64        `gorm:"type:numeric;default:0" json:"other_costs"`
	OtherCostsDescription string         `json:"other_costs_description"`
	Currency              string         `gorm:"default:'USD'" json:"currency"`
	CreatedAt             time.Time      `json:"created_at"`
	UpdatedAt             time.Time      `json:"updated_at"`
	DeletedAt             gorm.DeletedAt `gorm:"index" json:"-"`
}
