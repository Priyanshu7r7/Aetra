package handler

import (
	"encoding/json"
	"net/http"

	"exim-backend/internal/cache"
	"exim-backend/internal/dto"
	"exim-backend/internal/governance"
	"exim-backend/internal/models"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
)

// saveFirmProfileInput restricts writable fields on PUT /api/firm/profile.
// Privileged fields (screening_tokens_balance, deal_visibility_mode,
// hide_costs_from_employees, prev_bank_snapshot_json, bank_changed_unacked,
// user_id) cannot be supplied by clients.
type saveFirmProfileInput struct {
	CompanyName                string            `json:"company_name"`
	CompanyAddress             string            `json:"company_address"`
	Email                      string            `json:"email"`
	Phone                      string            `json:"phone"`
	IECCode                    string            `json:"iec_code"`
	GSTIN                      string            `json:"gstin"`
	ADCode                     string            `json:"ad_code"`
	BankName                   string            `json:"bank_name"`
	BankBranch                 string            `json:"bank_branch"`
	BankAccountNo              string            `json:"bank_account_no"`
	BankSWIFT                  string            `json:"bank_swift"`
	BankIBAN                   string            `json:"bank_iban"`
	DefaultLoadingPort         string            `json:"default_loading_port"`
	DefaultPaymentTerm         string            `json:"default_payment_term"`
	DefaultIncoterm            string            `json:"default_incoterm"`
	DefaultCurrency            string            `json:"default_currency"`
	RodtepRate                 string            `json:"rodtep_rate"`
	FirmCountry                string            `json:"firm_country"`
	VatNumber                  string            `json:"vat_number"`
	EoriNumber                 string            `json:"eori_number"`
	EinNumber                  string            `json:"ein_number"`
	AbnNumber                  string            `json:"abn_number"`
	TrnNumber                  string            `json:"trn_number"`
	TaxId1                     string            `json:"tax_id_1"`
	TaxId2                     string            `json:"tax_id_2"`
	TaxId3                     string            `json:"tax_id_3"`
	GenericTaxId               string            `json:"generic_tax_id"`
	GenericTradeLicense        string            `json:"generic_trade_license"`
	SectorLicenses             map[string]string `json:"sector_licenses"`
	CompanyLogoPath            string            `json:"company_logo_path"`
	CompanyStampPath           string            `json:"company_stamp_path"`
	SignaturePath              string            `json:"signature_path"`
	StuckDaysLimit             int               `json:"stuck_days_limit"`
	IdleDaysLimit              int               `json:"idle_days_limit"`
	ExportDeclarationDaysLimit int               `json:"export_declaration_days_limit"`
	MarginDropAlertThreshold   float64           `json:"margin_drop_alert_threshold"`
}

func extractAuthenticatedUserID(c *gin.Context) (uint, bool) {
	raw, exists := c.Get("user_id")
	if !exists {
		return 0, false
	}
	id, ok := raw.(uint)
	return id, ok && id != 0
}

type FirmHandler struct {
	firmService *service.FirmService
	govEngine   *governance.Engine
}

func NewFirmHandler(s *service.FirmService) *FirmHandler {
	return &FirmHandler{firmService: s}
}

func (h *FirmHandler) SetGovernanceEngine(e *governance.Engine) {
	h.govEngine = e
}

// GetProfile returns the authenticated user's firm profile (resolved to parent firm for managers/employees).
func (h *FirmHandler) GetProfile(c *gin.Context) {
	firmID := getTargetFirmID(c)
	if firmID == 0 {
		c.JSON(http.StatusOK, gin.H{})
		return
	}

	profile, err := h.firmService.GetProfile(firmID)
	if err != nil {
		// No profile yet — return empty object so the frontend knows to show the setup form
		c.JSON(http.StatusOK, gin.H{})
		return
	}

	c.JSON(http.StatusOK, dto.ToFirmProfileDTO(profile))
}

// SaveProfile creates or updates the firm profile using a strict DTO whitelist.
func (h *FirmHandler) SaveProfile(c *gin.Context) {
	userID, ok := extractAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	var req saveFirmProfileInput
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var sectorLicenses datatypes.JSON
	if req.SectorLicenses != nil {
		if b, err := json.Marshal(req.SectorLicenses); err == nil {
			sectorLicenses = datatypes.JSON(b)
		}
	}

	profile := models.FirmProfile{
		UserID:                     userID,
		CompanyName:                req.CompanyName,
		CompanyAddress:             req.CompanyAddress,
		Email:                      req.Email,
		Phone:                      req.Phone,
		IECCode:                    req.IECCode,
		GSTIN:                      req.GSTIN,
		ADCode:                     req.ADCode,
		BankName:                   req.BankName,
		BankBranch:                 req.BankBranch,
		BankAccountNo:              req.BankAccountNo,
		BankSWIFT:                  req.BankSWIFT,
		BankIBAN:                   req.BankIBAN,
		DefaultLoadingPort:         req.DefaultLoadingPort,
		DefaultPaymentTerm:         req.DefaultPaymentTerm,
		DefaultIncoterm:            req.DefaultIncoterm,
		DefaultCurrency:            req.DefaultCurrency,
		RodtepRate:                 req.RodtepRate,
		FirmCountry:                req.FirmCountry,
		VatNumber:                  req.VatNumber,
		EoriNumber:                 req.EoriNumber,
		EinNumber:                  req.EinNumber,
		AbnNumber:                  req.AbnNumber,
		TrnNumber:                  req.TrnNumber,
		TaxId1:                     req.TaxId1,
		TaxId2:                     req.TaxId2,
		TaxId3:                     req.TaxId3,
		GenericTaxId:               req.GenericTaxId,
		GenericTradeLicense:        req.GenericTradeLicense,
		SectorLicenses:             sectorLicenses,
		CompanyLogoPath:            req.CompanyLogoPath,
		CompanyStampPath:           req.CompanyStampPath,
		SignaturePath:              req.SignaturePath,
		StuckDaysLimit:             req.StuckDaysLimit,
		IdleDaysLimit:              req.IdleDaysLimit,
		ExportDeclarationDaysLimit: req.ExportDeclarationDaysLimit,
		MarginDropAlertThreshold:   req.MarginDropAlertThreshold,
	}

	saved, pendingApprovalID, err := h.firmService.SaveProfileWithGovernance(&profile, userID, c.GetString("role"), c.ClientIP(), c.Request.UserAgent(), h.govEngine)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save firm profile"})
		return
	}
	service.EvictFirmProfileCache(cache.GetClient(), userID)

	if pendingApprovalID != nil && *pendingApprovalID > 0 {
		c.JSON(http.StatusAccepted, gin.H{
			"pending_approval":    true,
			"approval_request_id": *pendingApprovalID,
			"message":             "Bank detail changes are held pending Four-Eyes approval. Live PDFs keep using your verified bank account.",
			"profile":             dto.ToFirmProfileDTO(saved),
		})
		return
	}
	c.JSON(http.StatusOK, dto.ToFirmProfileDTO(saved))
}

// UploadStamp handles company stamp image upload.
func (h *FirmHandler) UploadStamp(c *gin.Context) {
	h.handleFileUpload(c, "stamp")
}

// UploadSignature handles digital signature image upload.
func (h *FirmHandler) UploadSignature(c *gin.Context) {
	h.handleFileUpload(c, "signature")
}

// UploadLogo handles company logo image upload.
func (h *FirmHandler) UploadLogo(c *gin.Context) {
	h.handleFileUpload(c, "logo")
}

// handleFileUpload is a shared helper for stamp and signature uploads.
func (h *FirmHandler) handleFileUpload(c *gin.Context, fileType string) {
	userID, ok := extractAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file is required"})
		return
	}
	defer file.Close()

	path, err := h.firmService.SaveUploadedFile(userID, fileType, file, header.Filename)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"path": path})
}
