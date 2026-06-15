package models

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// LcComplianceRecord represents the digital verification checklist for an LC presentation.
type LcComplianceRecord struct {
	ID                    uint           `gorm:"primaryKey" json:"id"`
	ProductID             uint           `gorm:"not null;uniqueIndex" json:"product_id"`
	Status                string         `gorm:"type:varchar(50);default:'pending'" json:"status"` // pending, completed
	OverallDecision       string         `gorm:"type:varchar(50)" json:"overall_decision"`         // COMPLIANT, DISCREPANT
	BankAction            string         `gorm:"type:varchar(100)" json:"bank_action"`             // holding_documents, returning_documents, requested_waiver, acting_per_instructions
	DiscrepanciesNotes    string         `gorm:"type:text" json:"discrepancies_notes"`             // Text notes for final conclusion list
	CommercialInvoiceData datatypes.JSON `json:"commercial_invoice_data"`                          // JSON storing Art. 18 results
	TransportDocData      datatypes.JSON `json:"transport_doc_data"`                               // JSON storing Art. 20-24 results
	InsuranceData         datatypes.JSON `json:"insurance_data"`                                   // JSON storing Art. 28 results
	OriginData            datatypes.JSON `json:"origin_data"`                                      // JSON storing ISBP 821 Cert of Origin results
	CreatedAt             time.Time      `json:"created_at"`
	UpdatedAt             time.Time      `json:"updated_at"`
	DeletedAt             gorm.DeletedAt `gorm:"index" json:"-"`
}

// UpdateLcComplianceInput represents the payload expected from the frontend UI.
type UpdateLcComplianceInput struct {
	Status                string         `json:"status"`
	OverallDecision       string         `json:"overall_decision"`
	BankAction            string         `json:"bank_action"`
	DiscrepanciesNotes    string         `json:"discrepancies_notes"`
	CommercialInvoiceData datatypes.JSON `json:"commercial_invoice_data"`
	TransportDocData      datatypes.JSON `json:"transport_doc_data"`
	InsuranceData         datatypes.JSON `json:"insurance_data"`
	OriginData            datatypes.JSON `json:"origin_data"`
}
