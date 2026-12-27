package service

import (
	"context"
	"fmt"
	"net"
	"sort"
	"strings"
	"time"

	"exim-backend/internal/models"

	"gorm.io/gorm"
)

var freeEmailDomains = map[string]bool{
	"gmail.com":      true,
	"yahoo.com":      true,
	"hotmail.com":    true,
	"outlook.com":    true,
	"live.com":       true,
	"aol.com":        true,
	"icloud.com":     true,
	"me.com":         true,
	"proton.me":      true,
	"protonmail.com": true,
	"yandex.com":     true,
	"yandex.ru":      true,
	"mail.ru":        true,
	"rediffmail.com": true,
	"gmx.com":        true,
	"qq.com":         true,
	"163.com":        true,
}

var highRiskTransitCountries = map[string]string{
	"AE": "United Arab Emirates — major re-export & transshipment hub",
	"TR": "Turkey — elevated regional transshipment corridor",
	"HK": "Hong Kong — elevated re-export hub",
	"KZ": "Kazakhstan — EAEU customs corridor",
	"AM": "Armenia — elevated re-export corridor",
	"KG": "Kyrgyzstan — elevated re-export corridor",
	"CY": "Cyprus — offshore registry / shipping corridor",
	"PA": "Panama — offshore registry / maritime flag corridor",
}

var sanctionedJurisdictions = map[string]string{
	"RU": "Russia — comprehensive sectoral & SDN restrictions",
	"BY": "Belarus — comprehensive sanctions",
	"IR": "Iran — comprehensive embargo",
	"KP": "North Korea — comprehensive embargo",
	"SY": "Syria — comprehensive embargo",
	"CU": "Cuba — US OFAC comprehensive restrictions",
	"VE": "Venezuela — sectoral & SDN restrictions",
	"MM": "Myanmar — targeted regime & military sanctions",
	"SD": "Sudan — targeted sanctions",
	"YE": "Yemen — UN / OFAC targeted sanctions",
	"LY": "Libya — UN / OFAC targeted sanctions",
}

type EmailCheckResult struct {
	Email   string   `json:"email"`
	Domain  string   `json:"domain"`
	Status  string   `json:"status"` // VERIFIED | FREE_WEBMAIL | INVALID_DOMAIN | MISSING
	MxHosts []string `json:"mx_hosts,omitempty"`
	Note    string   `json:"note"`
}

type IdentityCompleteness struct {
	TaxIDPresent    bool     `json:"tax_id_present"`
	AddressPresent  bool     `json:"address_present"`
	CountryPresent  bool     `json:"country_present"`
	PhonePresent    bool     `json:"phone_present"`
	MissingFields   []string `json:"missing_fields"`
	CompletenessPct int      `json:"completeness_pct"`
}

type UboAssessment struct {
	Status        string     `json:"status"` // MATCH_FOUND | DECLARED_VERIFIED | UNVERIFIED
	OwnerName     string     `json:"owner_name,omitempty"`
	OwnershipPct  float64    `json:"ownership_pct,omitempty"`
	VerifiedDocID *uint      `json:"verified_doc_id,omitempty"`
	VerifiedAt    *time.Time `json:"verified_at,omitempty"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	Note          string     `json:"note"`
}

type TaxIdValidation struct {
	TaxID              string `json:"tax_id"`
	RegistrationNumber string `json:"registration_number"`
	TaxLabel           string `json:"tax_label"`
	RegLabel           string `json:"reg_label"`
	TaxPlaceholder     string `json:"tax_placeholder,omitempty"`
	RegPlaceholder     string `json:"reg_placeholder,omitempty"`
	FormatStatus       string `json:"format_status"` // VALID_FORMAT | INVALID_FORMAT | MISSING | RECORDED
	FormatNote         string `json:"format_note"`
	RegistryName       string `json:"registry_name,omitempty"`
	RegistryURL        string `json:"registry_url,omitempty"`
}

type ContactKybAssessment struct {
	LeadID            uint                 `json:"lead_id"`
	KybTier           string               `json:"kyb_tier"` // STANDARD | EDD
	TierReasons       []string             `json:"tier_reasons"`
	ProofsRequired    bool                 `json:"proofs_required"`
	ProofsReason      string               `json:"proofs_reason,omitempty"`
	HasCreditExposure bool                 `json:"has_credit_exposure"`
	CreditTermsFound  []string             `json:"credit_terms_found,omitempty"`
	CountryCode       string               `json:"country_code"`
	CountryRisk       string               `json:"country_risk"` // LOW | HIGH_RISK_TRANSIT | SANCTIONED
	CountryNote       string               `json:"country_note,omitempty"`
	MaxDealValue      float64              `json:"max_deal_value"`
	EmailCheck        EmailCheckResult     `json:"email_check"`
	Completeness      IdentityCompleteness `json:"completeness"`
	TaxValidation     TaxIdValidation      `json:"tax_validation"`
	Ubo               UboAssessment        `json:"ubo"`
	CheckedAt         time.Time            `json:"checked_at"`
}

// MXLookupFunc abstracts DNS MX resolution for testability.
type MXLookupFunc func(ctx context.Context, domain string) ([]string, error)

// KybIdentityService performs deterministic Know-Your-Buyer checks (Email/DNS MX, profile completeness, corridor risk, UBO proof status).
type KybIdentityService struct {
	lookupMX MXLookupFunc
}

func NewKybIdentityService() *KybIdentityService {
	return &KybIdentityService{
		lookupMX: defaultLookupMX,
	}
}

func NewKybIdentityServiceWithLookup(fn MXLookupFunc) *KybIdentityService {
	return &KybIdentityService{lookupMX: fn}
}

func defaultLookupMX(ctx context.Context, domain string) ([]string, error) {
	mxs, err := net.DefaultResolver.LookupMX(ctx, domain)
	if err == nil && len(mxs) > 0 {
		hosts := make([]string, 0, len(mxs))
		for _, mx := range mxs {
			host := strings.TrimSuffix(strings.TrimSpace(mx.Host), ".")
			if host != "" {
				hosts = append(hosts, host)
			}
		}
		if len(hosts) > 0 {
			return hosts, nil
		}
	}
	// RFC 5321 implicit MX fallback via A/AAAA
	addrs, hostErr := net.DefaultResolver.LookupHost(ctx, domain)
	if hostErr == nil && len(addrs) > 0 {
		return []string{domain}, nil
	}
	if err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("no MX or A record for %s", domain)
}

func (s *KybIdentityService) CheckEmailDomain(email string) EmailCheckResult {
	trimmed := strings.TrimSpace(email)
	if trimmed == "" || !strings.Contains(trimmed, "@") {
		return EmailCheckResult{
			Email:  trimmed,
			Status: "MISSING",
			Note:   "No buyer email address on file",
		}
	}
	parts := strings.SplitN(trimmed, "@", 2)
	domain := strings.ToLower(strings.TrimSpace(parts[1]))
	if domain == "" || !strings.Contains(domain, ".") {
		return EmailCheckResult{
			Email:  trimmed,
			Domain: domain,
			Status: "INVALID_DOMAIN",
			Note:   "Malformed email domain",
		}
	}
	if freeEmailDomains[domain] {
		return EmailCheckResult{
			Email:  trimmed,
			Domain: domain,
			Status: "FREE_WEBMAIL",
			Note:   fmt.Sprintf("Free webmail (@%s) — request official corporate email & Trade License", domain),
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	hosts, err := s.lookupMX(ctx, domain)
	if err != nil || len(hosts) == 0 {
		return EmailCheckResult{
			Email:  trimmed,
			Domain: domain,
			Status: "INVALID_DOMAIN",
			Note:   fmt.Sprintf("Domain @%s has no live MX mail server (possible fake/typo domain)", domain),
		}
	}

	sort.Strings(hosts)
	preview := hosts
	if len(preview) > 2 {
		preview = preview[:2]
	}
	return EmailCheckResult{
		Email:   trimmed,
		Domain:  domain,
		Status:  "VERIFIED",
		MxHosts: preview,
		Note:    fmt.Sprintf("Corporate domain @%s has live MX records (%s)", domain, preview[0]),
	}
}

func evaluateCompleteness(lead models.Lead) IdentityCompleteness {
	taxOK := strings.TrimSpace(lead.TaxID) != ""
	addrOK := strings.TrimSpace(lead.BuyerAddress) != ""
	ctryOK := strings.TrimSpace(lead.BuyerCountry) != ""
	phoneOK := strings.TrimSpace(lead.MobileNo) != "" || strings.TrimSpace(lead.PhoneNo) != ""

	missing := []string{}
	present := 0
	if taxOK {
		present++
	} else {
		missing = append(missing, "Tax ID / VAT / Registration")
	}
	if addrOK {
		present++
	} else {
		missing = append(missing, "Registered Business Address")
	}
	if ctryOK {
		present++
	} else {
		missing = append(missing, "Buyer Country")
	}
	if phoneOK {
		present++
	} else {
		missing = append(missing, "Contact Phone")
	}

	return IdentityCompleteness{
		TaxIDPresent:    taxOK,
		AddressPresent:  addrOK,
		CountryPresent:  ctryOK,
		PhonePresent:    phoneOK,
		MissingFields:   missing,
		CompletenessPct: (present * 100) / 4,
	}
}

func resolveUboAssessment(docs []models.LeadKybDocument, logs []models.SanctionsScreeningLog) UboAssessment {
	// 1. Check OFAC 50% ownership hits on any latest screening log
	for _, lg := range logs {
		if lg.OFAC50Status != nil && *lg.OFAC50Status == "OFAC50_MATCH" {
			owner := ""
			if lg.OFAC50OwnerName != nil {
				owner = *lg.OFAC50OwnerName
			}
			var pct float64
			if lg.OFAC50OwnershipPct != nil {
				pct = *lg.OFAC50OwnershipPct
			}
			return UboAssessment{
				Status:       "MATCH_FOUND",
				OwnerName:    owner,
				OwnershipPct: pct,
				Note:         fmt.Sprintf("Sanctioned parent/UBO link detected (%s, %.0f%%)", owner, pct),
			}
		}
	}

	// 2. Check uploaded & verified unexpired Signed UBO Declaration proof
	now := time.Now()
	for _, doc := range docs {
		if doc.DocType != "ubo_declaration" || !doc.IsVerified {
			continue
		}
		if doc.ExpiresAt != nil && doc.ExpiresAt.Before(now) {
			continue
		}
		docID := doc.ID
		return UboAssessment{
			Status:        "DECLARED_VERIFIED",
			VerifiedDocID: &docID,
			VerifiedAt:    doc.VerifiedAt,
			ExpiresAt:     doc.ExpiresAt,
			Note:          "Signed UBO Declaration uploaded & verified on file",
		}
	}

	// 3. Honest fallback: private corporate shareholder equity is not checked in public watchlists
	return UboAssessment{
		Status: "UNVERIFIED",
		Note:   "Watchlist-screened; private UBO ownership docs only required for Credit Terms or flagged alerts",
	}
}

// EvaluateContactKYB computes the deterministic KYB assessment without mutating DB state.
func (s *KybIdentityService) EvaluateContactKYB(
	lead models.Lead,
	deals []models.LeadProduct,
	docs []models.LeadKybDocument,
	logs []models.SanctionsScreeningLog,
	runLiveMX bool,
) ContactKybAssessment {
	var emailCheck EmailCheckResult
	if runLiveMX || lead.EmailMxStatus == "" || lead.EmailMxStatus == "UNCHECKED" {
		emailCheck = s.CheckEmailDomain(lead.Email)
	} else {
		domain := ""
		if parts := strings.SplitN(strings.TrimSpace(lead.Email), "@", 2); len(parts) == 2 {
			domain = strings.ToLower(strings.TrimSpace(parts[1]))
		}
		emailCheck = EmailCheckResult{
			Email:  strings.TrimSpace(lead.Email),
			Domain: domain,
			Status: lead.EmailMxStatus,
			Note:   fmt.Sprintf("Cached domain check status (%s)", lead.EmailMxStatus),
		}
	}

	comp := evaluateCompleteness(lead)

	countryRaw := strings.TrimSpace(lead.BuyerCountry)
	var maxVal float64

	for _, d := range deals {
		val := d.TargetPrice * d.EstimatedQty
		if val > maxVal {
			maxVal = val
		}
		if countryRaw == "" && strings.TrimSpace(d.DestinationCountry) != "" {
			countryRaw = strings.TrimSpace(d.DestinationCountry)
		}
	}
	countryISO := normalizeCountryISO2(countryRaw)

	countryRisk := "LOW"
	countryNote := ""
	if msg, ok := sanctionedJurisdictions[countryISO]; ok {
		countryRisk = "SANCTIONED"
		countryNote = msg
	} else if msg, ok := highRiskTransitCountries[countryISO]; ok {
		countryRisk = "HIGH_RISK_TRANSIT"
		countryNote = msg
	}

	hasWatchlistAlert := false
	for _, lg := range logs {
		if lg.Result == "MATCH" || lg.Result == "POSSIBLE" {
			hasWatchlistAlert = true
			break
		}
	}

	reasons := []string{}
	proofReasons := []string{}
	if countryRisk == "SANCTIONED" {
		reasons = append(reasons, fmt.Sprintf("Sanctioned/restricted jurisdiction (%s)", countryISO))
		proofReasons = append(proofReasons, fmt.Sprintf("Restricted jurisdiction (%s)", countryISO))
	} else if countryRisk == "HIGH_RISK_TRANSIT" && (emailCheck.Status == "FREE_WEBMAIL" || emailCheck.Status == "INVALID_DOMAIN" || hasWatchlistAlert) {
		reasons = append(reasons, fmt.Sprintf("High-risk transshipment hub (%s) with unverified domain/hit", countryISO))
		proofReasons = append(proofReasons, "Transshipment corridor clarification for bank remittance")
	}

	if hasWatchlistAlert {
		reasons = append(reasons, "Possible/Confirmed Watchlist Hit requires identity verification")
		proofReasons = append(proofReasons, "Watchlist hit clarification")
	}

	if emailCheck.Status == "FREE_WEBMAIL" {
		reasons = append(reasons, "Buyer uses free webmail (@"+emailCheck.Domain+") instead of corporate domain")
	} else if emailCheck.Status == "INVALID_DOMAIN" {
		reasons = append(reasons, "Buyer email domain has no live DNS MX record")
		proofReasons = append(proofReasons, "Invalid email domain — confirm identity before releasing goods")
	}

	tier := "STANDARD"
	if len(reasons) > 0 {
		tier = "EDD"
	}

	proofsRequired := len(proofReasons) > 0
	proofsReason := strings.Join(proofReasons, " · ")

	ubo := resolveUboAssessment(docs, logs)
	taxVal := validateBuyerTaxAndRegNumbers(lead, countryISO)

	return ContactKybAssessment{
		LeadID:         lead.ID,
		KybTier:        tier,
		TierReasons:    reasons,
		ProofsRequired: proofsRequired,
		ProofsReason:   proofsReason,
		CountryCode:    countryISO,
		CountryRisk:    countryRisk,
		CountryNote:    countryNote,
		MaxDealValue:   maxVal,
		EmailCheck:     emailCheck,
		Completeness:   comp,
		TaxValidation:  taxVal,
		Ubo:            ubo,
		CheckedAt:      time.Now(),
	}
}

func validateBuyerTaxAndRegNumbers(lead models.Lead, countryISO string) TaxIdValidation {
	taxRaw := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(lead.TaxID), " ", ""))
	if _, isEU := euCountryVatNames[strings.ToUpper(strings.TrimSpace(countryISO))]; isEU || strings.EqualFold(strings.TrimSpace(countryISO), "CL") {
		taxRaw = strings.ReplaceAll(taxRaw, ".", "")
	}
	regRaw := strings.TrimSpace(lead.RegistrationNumber)
	spec := resolveCountryKybSpec(countryISO, lead.OrganizationName)

	out := TaxIdValidation{
		TaxID:              strings.TrimSpace(lead.TaxID),
		RegistrationNumber: regRaw,
		TaxLabel:           spec.TaxLabel,
		RegLabel:           spec.RegLabel,
		TaxPlaceholder:     spec.TaxPlaceholder,
		RegPlaceholder:     spec.RegPlaceholder,
		RegistryName:       spec.RegistryName,
		RegistryURL:        spec.RegistryURL,
	}

	if taxRaw == "" && regRaw == "" {
		out.FormatStatus = "MISSING"
		out.FormatNote = "Enter the Tax / VAT / TIN or Company Registration number shared by the buyer — auto-fills B/L & Invoices"
		return out
	}

	if taxRaw == "" && regRaw != "" {
		out.FormatStatus = "RECORDED"
		out.FormatNote = fmt.Sprintf("%s recorded (%s)", spec.RegLabel, regRaw)
		return out
	}

	if spec.Pattern != nil {
		if spec.Pattern.MatchString(taxRaw) {
			out.FormatStatus = "VALID_FORMAT"
			out.FormatNote = spec.ValidNote
		} else {
			out.FormatStatus = "INVALID_FORMAT"
			out.FormatNote = spec.InvalidNote
		}
		return out
	}

	if len(taxRaw) >= 5 {
		out.FormatStatus = "RECORDED"
		out.FormatNote = fmt.Sprintf("%s recorded (%s)", spec.TaxLabel, out.TaxID)
	} else {
		out.FormatStatus = "INVALID_FORMAT"
		out.FormatNote = "Tax ID looks too short (expected >= 5 characters)"
	}

	return out
}

// EvaluateAndPersist loads live lead context, runs live DNS/MX check, persists kyb_tier & email_mx_status on Lead, and returns the assessment.
func (s *KybIdentityService) EvaluateAndPersist(db *gorm.DB, leadID uint) (*ContactKybAssessment, error) {
	var lead models.Lead
	if err := db.First(&lead, leadID).Error; err != nil {
		return nil, err
	}

	var deals []models.LeadProduct
	db.Where("lead_id = ? AND deleted_at IS NULL", leadID).Find(&deals)

	var docs []models.LeadKybDocument
	db.Where("lead_id = ? AND deleted_at IS NULL", leadID).Order("created_at DESC").Find(&docs)

	var logs []models.SanctionsScreeningLog
	db.Where("lead_id = ? AND is_latest = true", leadID).Find(&logs)

	res := s.EvaluateContactKYB(lead, deals, docs, logs, true)
	now := time.Now()
	_ = db.Model(&models.Lead{}).Where("id = ?", leadID).Updates(map[string]interface{}{
		"kyb_tier":        res.KybTier,
		"email_mx_status": res.EmailCheck.Status,
		"kyb_checked_at":  now,
	}).Error

	return &res, nil
}
