package models

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// LcComplianceRecord represents the digital verification checklist for an LC presentation.
type LcComplianceRecord struct {
	ID                       uint           `gorm:"primaryKey" json:"id"`
	ProductID                uint           `gorm:"not null;uniqueIndex" json:"product_id"`
	Status                   string         `gorm:"type:varchar(50);default:'pending'" json:"status"` // pending, completed
	OverallDecision          string         `gorm:"type:varchar(50)" json:"overall_decision"`         // COMPLIANT, DISCREPANT
	BankAction               string         `gorm:"type:varchar(100)" json:"bank_action"`             // holding_documents, returning_documents, requested_waiver, acting_per_instructions
	DiscrepanciesNotes       string         `gorm:"type:text" json:"discrepancies_notes"`             // Text notes for final conclusion list
	
	// MT700 Presentation Details
	LcNumber                 string         `gorm:"type:varchar(100)" json:"lc_number"`
	IssuingBank              string         `gorm:"type:varchar(255)" json:"issuing_bank"`
	LcExpiryDate             string         `gorm:"type:varchar(100)" json:"lc_expiry_date"`
	LcExpiryPlace            string         `gorm:"type:varchar(255)" json:"lc_expiry_place"`
	PresentationDate         string         `gorm:"type:varchar(100)" json:"presentation_date"`
	LatestShipmentDate       string         `gorm:"type:varchar(100)" json:"latest_shipment_date"`
	PartialShipmentPermitted string         `gorm:"type:varchar(50)" json:"partial_shipment_permitted"`
	TranshipmentPermitted    string         `gorm:"type:varchar(50)" json:"transhipment_permitted"`

	// Examination Sections
	CommercialInvoiceData    datatypes.JSON `json:"commercial_invoice_data"`
	CiNotes                  string         `gorm:"type:text" json:"ci_notes"`
	TransportDocData         datatypes.JSON `json:"transport_doc_data"`
	TdNotes                  string         `gorm:"type:text" json:"td_notes"`
	InsuranceData            datatypes.JSON `json:"insurance_data"`
	InsNotes                 string         `gorm:"type:text" json:"ins_notes"`
	OriginData               datatypes.JSON `json:"origin_data"`
	CoNotes                  string         `gorm:"type:text" json:"co_notes"`
	PackingListData          datatypes.JSON `json:"packing_list_data"`
	PlNotes                  string         `gorm:"type:text" json:"pl_notes"`
	DraftData                datatypes.JSON `json:"draft_data"`
	DraftNotes               string         `gorm:"type:text" json:"draft_notes"`

	CreatedAt                time.Time      `json:"created_at"`
	UpdatedAt                time.Time      `json:"updated_at"`
	DeletedAt                gorm.DeletedAt `gorm:"index" json:"-"`
}

// UpdateLcComplianceInput represents the payload expected from the frontend UI.
type UpdateLcComplianceInput struct {
	Status                   string         `json:"status"`
	OverallDecision          string         `json:"overall_decision"`
	BankAction               string         `json:"bank_action"`
	DiscrepanciesNotes       string         `json:"discrepancies_notes"`
	
	LcNumber                 string         `json:"lc_number"`
	IssuingBank              string         `json:"issuing_bank"`
	LcExpiryDate             string         `json:"lc_expiry_date"`
	LcExpiryPlace            string         `json:"lc_expiry_place"`
	PresentationDate         string         `json:"presentation_date"`
	LatestShipmentDate       string         `json:"latest_shipment_date"`
	PartialShipmentPermitted string         `json:"partial_shipment_permitted"`
	TranshipmentPermitted    string         `json:"transhipment_permitted"`

	CommercialInvoiceData    datatypes.JSON `json:"commercial_invoice_data"`
	CiNotes                  string         `json:"ci_notes"`
	TransportDocData         datatypes.JSON `json:"transport_doc_data"`
	TdNotes                  string         `json:"td_notes"`
	InsuranceData            datatypes.JSON `json:"insurance_data"`
	InsNotes                 string         `json:"ins_notes"`
	OriginData               datatypes.JSON `json:"origin_data"`
	CoNotes                  string         `json:"co_notes"`
	PackingListData          datatypes.JSON `json:"packing_list_data"`
	PlNotes                  string         `json:"pl_notes"`
	DraftData                datatypes.JSON `json:"draft_data"`
	DraftNotes               string         `json:"draft_notes"`
}
