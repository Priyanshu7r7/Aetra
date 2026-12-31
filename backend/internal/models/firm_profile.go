package models

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// FirmProfile stores the firm-owner's company details.
// Every auto-generated trade document pulls its data from here.
type FirmProfile struct {
	ID                         uint           `gorm:"primaryKey" json:"id"`
	UserID                     uint           `gorm:"uniqueIndex;not null" json:"user_id"` // Links to the firm_owner's User.ID
	CompanyName                string         `json:"company_name"`
	CompanyAddress             string         `json:"company_address"`
	Email                      string         `json:"email"`
	Phone                      string         `json:"phone"`
	IECCode                    string         `json:"iec_code"`
	GSTIN                      string         `json:"gstin"`
	ADCode                     string         `json:"ad_code"`
	BankName                   string         `json:"bank_name"`
	BankBranch                 string         `json:"bank_branch"`
	BankAccountNo              string         `json:"bank_account_no"`
	BankSWIFT                  string         `json:"bank_swift"`
	BankIBAN                   string         `json:"bank_iban"`
	DefaultLoadingPort         string         `json:"default_loading_port"`
	DefaultPaymentTerm         string         `json:"default_payment_term"` // TT, LC, DP, DA
	DefaultIncoterm            string         `json:"default_incoterm"`     // FOB, CIF, CNF, EXW
	DefaultCurrency            string         `gorm:"default:USD" json:"default_currency"`
	RodtepRate                 string         `json:"rodtep_rate"`
	FirmCountry                string         `gorm:"default:IN" json:"firm_country"`
	VatNumber                  string         `json:"vat_number"`
	EoriNumber                 string         `json:"eori_number"`
	EinNumber                  string         `json:"ein_number"`
	AbnNumber                  string         `json:"abn_number"`
	TrnNumber                  string         `json:"trn_number"`
	TaxId1                     string         `json:"tax_id_1"`
	TaxId2                     string         `json:"tax_id_2"`
	TaxId3                     string         `json:"tax_id_3"`
	GenericTaxId               string         `json:"generic_tax_id"`
	GenericTradeLicense        string         `json:"generic_trade_license"`
	SectorLicenses             datatypes.JSON `gorm:"type:jsonb;default:'{}'" json:"sector_licenses"`
	CompanyLogoPath            string         `json:"company_logo_path"`
	CompanyStampPath           string         `json:"company_stamp_path"`
	SignaturePath              string         `json:"signature_path"`
	StuckDaysLimit             int            `gorm:"default:14" json:"stuck_days_limit"`
	IdleDaysLimit              int            `gorm:"default:5" json:"idle_days_limit"`
	ExportDeclarationDaysLimit int            `gorm:"default:30" json:"export_declaration_days_limit"`
	MarginDropAlertThreshold   float64        `gorm:"default:2.0" json:"margin_drop_alert_threshold"`
	ScreeningTokensBalance     int            `gorm:"not null;default:100" json:"screening_tokens_balance"`
	DealVisibilityMode         string         `gorm:"type:varchar(20);not null;default:'team_private'" json:"deal_visibility_mode"`
	HideCostsFromEmployees     bool           `gorm:"not null;default:false" json:"hide_costs_from_employees"`
	PrevBankSnapshotJSON       datatypes.JSON `gorm:"column:prev_bank_snapshot_json;type:jsonb;not null;default:'{}'" json:"-"`
	BankChangedUnacked         bool           `gorm:"column:bank_changed_unacked;not null;default:false" json:"bank_changed_unacked"`
	GovernanceMode             string         `gorm:"column:governance_mode;type:varchar(24);not null;default:'standard'" json:"governance_mode"`
	ApprovalSLAHours           int            `gorm:"column:approval_sla_hours;not null;default:24" json:"approval_sla_hours"`
	RequireBankChangeApproval  bool           `gorm:"column:require_bank_change_approval;not null;default:false" json:"require_bank_change_approval"`
	PendingBankSnapshotJSON    datatypes.JSON `gorm:"column:pending_bank_snapshot_json;type:jsonb;not null;default:'{}'" json:"-"`
	CreatedAt                  time.Time      `json:"created_at"`
	UpdatedAt                  time.Time      `json:"updated_at"`
	DeletedAt                  gorm.DeletedAt `gorm:"index" json:"-"`
}
