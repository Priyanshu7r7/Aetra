package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"exim-backend/internal/models"

	jcs "github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

// ComplianceSnapshot represents the entire state of compliance at the moment of PDF generation.
type ComplianceSnapshot struct {
	DealID                  uint                           `json:"deal_id"`
	LeadID                  uint                           `json:"lead_id"`
	FirmName                string                         `json:"firm_name"`
	ProductName             string                         `json:"product_name"`
	TargetPrice             float64                        `json:"target_price"`
	TargetCurrency          string                         `json:"target_currency"`
	DestinationCountry      string                         `json:"destination_country"`
	ContactName             string                         `json:"contact_name"`
	OverallComplianceStatus string                         `json:"overall_compliance_status"`
	RedFlagCount            int                            `json:"red_flag_count"`
	ScreeningLogs           []models.SanctionsScreeningLog `json:"screening_logs"`
	Overrides               []models.SanctionsOverride     `json:"overrides"`
	RedFlags                []RedFlag                      `json:"red_flags"`
}

// BuildComplianceSnapshot assembles the data, canonicalizes it via RFC 8785 (JCS), and hashes it.
// Returns (canonical JSON bytes, SHA-256 hash string, error)
func BuildComplianceSnapshot(
	deal models.LeadProduct,
	lead models.Lead,
	firm models.FirmProfile,
	screeningLogs []models.SanctionsScreeningLog,
	overrides []models.SanctionsOverride,
	redFlags []RedFlag,
) ([]byte, string, error) {
	snapshot := ComplianceSnapshot{
		DealID:                  deal.ID,
		LeadID:                  lead.ID,
		FirmName:                firm.CompanyName,
		ProductName:             deal.ProductName,
		TargetPrice:             deal.TargetPrice,
		TargetCurrency:          deal.TargetCurrency,
		DestinationCountry:      deal.DestinationCountry,
		ContactName:             lead.ContactName,
		OverallComplianceStatus: deal.OverallComplianceStatus,
		RedFlagCount:            deal.RedFlagCount,
		ScreeningLogs:           screeningLogs,
		Overrides:               overrides,
		RedFlags:                redFlags,
	}

	// 1. Standard JSON marshal
	rawJSON, err := json.Marshal(snapshot)
	if err != nil {
		return nil, "", err
	}

	// 2. RFC 8785 JCS Canonicalization
	canonicalJSON, err := jcs.Transform(rawJSON)
	if err != nil {
		return nil, "", err
	}

	// 3. Compute SHA-256 Hash of the canonicalized bytes
	hash := sha256.Sum256(canonicalJSON)
	hashStr := hex.EncodeToString(hash[:])

	return canonicalJSON, hashStr, nil
}
