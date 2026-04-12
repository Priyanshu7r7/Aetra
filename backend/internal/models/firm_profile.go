package models

import (
	"time"

	"gorm.io/gorm"
)

// FirmProfile stores the firm-owner's company details.
// Every auto-generated trade document pulls its data from here.
type FirmProfile struct {
	ID                 uint           `gorm:"primaryKey" json:"id"`
	UserID             uint           `gorm:"uniqueIndex;not null" json:"user_id"` // Links to the firm_owner's User.ID
	CompanyName        string         `json:"company_name"`
	CompanyAddress     string         `json:"company_address"`
	IECCode            string         `json:"iec_code"`
	GSTIN              string         `json:"gstin"`
	ADCode             string         `json:"ad_code"`
	BankName           string         `json:"bank_name"`
	BankBranch         string         `json:"bank_branch"`
	BankAccountNo      string         `json:"bank_account_no"`
	BankSWIFT          string         `json:"bank_swift"`
	BankIBAN           string         `json:"bank_iban"`
	DefaultLoadingPort string         `json:"default_loading_port"`
	DefaultPaymentTerm string         `json:"default_payment_term"` // TT, LC, DP, DA
	DefaultIncoterm    string         `json:"default_incoterm"`     // FOB, CIF, CNF, EXW
	RodtepRate         string         `json:"rodtep_rate"`
	CompanyStampPath   string         `json:"company_stamp_path"`
	SignaturePath      string         `json:"signature_path"`
	CreatedAt          time.Time      `json:"created_at"`
	UpdatedAt          time.Time      `json:"updated_at"`
	DeletedAt          gorm.DeletedAt `gorm:"index" json:"-"`
}
