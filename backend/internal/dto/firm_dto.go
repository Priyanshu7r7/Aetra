package dto

import (
	"encoding/json"
	"time"

	"exim-backend/internal/models"
)

// FirmProfileDTO is used when a Firm Owner is viewing their OWN profile.
// It includes sensitive bank and tax details needed for settings pages.
type FirmProfileDTO struct {
	ID                         uint      `json:"id"`
	CompanyName                string    `json:"company_name"`
	CompanyAddress             string    `json:"company_address"`
	Email                      string    `json:"email"`
	Phone                      string    `json:"phone"`
	IECCode                    string    `json:"iec_code"`
	GSTIN                      string    `json:"gstin"`
	ADCode                     string    `json:"ad_code"`
	BankName                   string    `json:"bank_name"`
	BankBranch                 string    `json:"bank_branch"`
	BankAccountNo              string    `json:"bank_account_no"`
	BankSWIFT                  string    `json:"bank_swift"`
	BankIBAN                   string    `json:"bank_iban"`
	DefaultLoadingPort         string    `json:"default_loading_port"`
	DefaultPaymentTerm         string    `json:"default_payment_term"`
	DefaultIncoterm            string    `json:"default_incoterm"`
	DefaultCurrency            string    `json:"default_currency"`
	RodtepRate                 string    `json:"rodtep_rate"`
	FirmCountry                string    `json:"firm_country"`
	VatNumber                  string    `json:"vat_number"`
	EoriNumber                 string    `json:"eori_number"`
	EinNumber                  string    `json:"ein_number"`
	AbnNumber                  string    `json:"abn_number"`
	TrnNumber                  string    `json:"trn_number"`
	TaxId1                     string    `json:"tax_id_1"`
	TaxId2                     string    `json:"tax_id_2"`
	TaxId3                     string    `json:"tax_id_3"`
	GenericTaxId               string            `json:"generic_tax_id"`
	GenericTradeLicense        string            `json:"generic_trade_license"`
	SectorLicenses             map[string]string `json:"sector_licenses"`
	CompanyLogoPath            string            `json:"company_logo_path"`
	CompanyStampPath           string    `json:"company_stamp_path"`
	SignaturePath              string    `json:"signature_path"`
	StuckDaysLimit             int       `json:"stuck_days_limit"`
	IdleDaysLimit              int       `json:"idle_days_limit"`
	ExportDeclarationDaysLimit int       `json:"export_declaration_days_limit"`
	MarginDropAlertThreshold   float64   `json:"margin_drop_alert_threshold"`
	BankChangedUnacked         bool      `json:"bank_changed_unacked"`
	GovernanceMode             string    `json:"governance_mode"`
	ApprovalSLAHours           int       `json:"approval_sla_hours"`
	RequireBankChangeApproval  bool      `json:"require_bank_change_approval"`
	HasPendingBankChange       bool      `json:"has_pending_bank_change"`
	CreatedAt                  time.Time `json:"created_at"`
	UpdatedAt                  time.Time `json:"updated_at"`
}

// ToFirmProfileDTO maps a database model to the secure FirmOwner DTO.
func ToFirmProfileDTO(f *models.FirmProfile) FirmProfileDTO {
	if f == nil {
		return FirmProfileDTO{}
	}
	sectorLicenses := map[string]string{}
	if len(f.SectorLicenses) > 0 {
		_ = json.Unmarshal(f.SectorLicenses, &sectorLicenses)
	}
	return FirmProfileDTO{
		ID:                         f.ID,
		CompanyName:                f.CompanyName,
		CompanyAddress:             f.CompanyAddress,
		Email:                      f.Email,
		Phone:                      f.Phone,
		IECCode:                    f.IECCode,
		GSTIN:                      f.GSTIN,
		ADCode:                     f.ADCode,
		BankName:                   f.BankName,
		BankBranch:                 f.BankBranch,
		BankAccountNo:              f.BankAccountNo,
		BankSWIFT:                  f.BankSWIFT,
		BankIBAN:                   f.BankIBAN,
		DefaultLoadingPort:         f.DefaultLoadingPort,
		DefaultPaymentTerm:         f.DefaultPaymentTerm,
		DefaultIncoterm:            f.DefaultIncoterm,
		DefaultCurrency:            f.DefaultCurrency,
		RodtepRate:                 f.RodtepRate,
		FirmCountry:                f.FirmCountry,
		VatNumber:                  f.VatNumber,
		EoriNumber:                 f.EoriNumber,
		EinNumber:                  f.EinNumber,
		AbnNumber:                  f.AbnNumber,
		TrnNumber:                  f.TrnNumber,
		TaxId1:                     f.TaxId1,
		TaxId2:                     f.TaxId2,
		TaxId3:                     f.TaxId3,
		GenericTaxId:               f.GenericTaxId,
		GenericTradeLicense:        f.GenericTradeLicense,
		SectorLicenses:             sectorLicenses,
		CompanyLogoPath:            f.CompanyLogoPath,
		CompanyStampPath:           f.CompanyStampPath,
		SignaturePath:              f.SignaturePath,
		StuckDaysLimit:             f.StuckDaysLimit,
		IdleDaysLimit:              f.IdleDaysLimit,
		ExportDeclarationDaysLimit: f.ExportDeclarationDaysLimit,
		MarginDropAlertThreshold:   f.MarginDropAlertThreshold,
		BankChangedUnacked:         f.BankChangedUnacked,
		GovernanceMode:             f.GovernanceMode,
		ApprovalSLAHours:           f.ApprovalSLAHours,
		RequireBankChangeApproval:  f.RequireBankChangeApproval,
		HasPendingBankChange:       len(f.PendingBankSnapshotJSON) > 0 && string(f.PendingBankSnapshotJSON) != "{}" && string(f.PendingBankSnapshotJSON) != "null",
		CreatedAt:                  f.CreatedAt,
		UpdatedAt:                  f.UpdatedAt,
	}
}

// PublicFirmProfileDTO is used when OTHERS view the firm (e.g., buyers or partners).
// Bank details, signatures, and sensitive thresholds are EXCLUDED.
type PublicFirmProfileDTO struct {
	ID                 uint   `json:"id"`
	CompanyName        string `json:"company_name"`
	CompanyAddress     string `json:"company_address"`
	FirmCountry        string `json:"firm_country"`
	DefaultLoadingPort string `json:"default_loading_port"`
	CompanyLogoPath    string `json:"company_logo_path"`
}

// ToPublicFirmProfileDTO maps a database model to a publicly safe DTO.
func ToPublicFirmProfileDTO(f *models.FirmProfile) PublicFirmProfileDTO {
	if f == nil {
		return PublicFirmProfileDTO{}
	}
	return PublicFirmProfileDTO{
		ID:                 f.ID,
		CompanyName:        f.CompanyName,
		CompanyAddress:     f.CompanyAddress,
		FirmCountry:        f.FirmCountry,
		DefaultLoadingPort: f.DefaultLoadingPort,
		CompanyLogoPath:    f.CompanyLogoPath,
	}
}
