package compliance

import "strings"

// ComplianceAdvisory represents a live non-blocking official regulatory notice (e.g. WTO ePing SPS/TBT).
// Advisories inform the exporter with official citations and never hard-block stage advancement.
type ComplianceAdvisory struct {
	ID             string `json:"id"`
	DocumentSymbol string `json:"document_symbol"`
	Title          string `json:"title"`
	Summary        string `json:"summary,omitempty"`
	Area           string `json:"area"` // "SPS" | "TBT" | "REG"
	CountryISO     string `json:"country_iso"`
	CountryName    string `json:"country_name,omitempty"`
	HsCodeText     string `json:"hs_code_text,omitempty"`
	NoticeURL      string `json:"notice_url,omitempty"`
	PublishedDate  string `json:"published_date,omitempty"`
	Source         string `json:"source"` // "WTO_EPING"
}

// DocumentRequirement represents a single statutory or optional compliance requirement in the deterministic matrix.
type DocumentRequirement struct {
	SlotKey       string `json:"slot_key"`           // Canonical machine key (e.g. "phytosanitary")
	Name          string `json:"name"`               // Human-readable document title
	Phase         int    `json:"phase"`              // Chronological trade lifecycle phase (1 to 7)
	SourceType    string `json:"source_type"`        // "generated" vs "upload"
	DocType       string `json:"doc_type,omitempty"` // Canonical generator identifier if generated
	IsMandatory   bool   `json:"is_mandatory"`       // True ONLY for verified deterministic Tier-1 blockers
	Tier          string `json:"tier,omitempty"`     // "mandatory" | "optional" | "advisory"
	Statute       string `json:"statute"`            // Governing international or national legal citation
	Description   string `json:"description"`        // Simple plain-English summary of purpose
	RiskIfOmitted string `json:"risk_if_omitted"`    // Consequences of omitting document
	SourceOrigin  string `json:"source_origin,omitempty"`
}

// EvaluationContext contains all deterministic inputs of a trade transaction.
type EvaluationContext struct {
	DealID             uint
	HsCode             string
	CleanHs            string   // Digits only (e.g. "10063010")
	OriginCountry      string   // ISO-2 manufacturing origin / CoO country code (e.g. "IN", "US", "DE")
	DispatchCountry    string   // ISO-2 physical customs dispatch country (defaults to OriginCountry if empty)
	DestinationCountry string   // ISO-2 country code (e.g. "AU", "SA", "KE")
	PaymentMethod      string   // "Letter of Credit", "TT Advance", "DP", "DA", "Open Account", etc.
	DepositPercent     float64  // 0..100 for TT Advance splits
	Incoterm           string   // All 11 Incoterms 2020 (EXW..DDP)
	TransportMode      string   // "Sea", "Air", "Road", "Rail"
	IsHazardous        bool
	DealValueUSD       float64  // Normalized deal value for threshold rules (e.g. US AES > $2,500)
	Currency           string
	IsSample           bool
	HasWoodPackaging   *bool    // nil = unspecified, true = timber pallets/crates, false = plastic/exempt
	CustomSlots        []string // User/buyer-requested optional slots attached to this deal
}

// EffectiveDispatchCountry returns the physical customs exit country, defaulting to OriginCountry.
func (c *EvaluationContext) EffectiveDispatchCountry() string {
	if c == nil {
		return ""
	}
	if d := strings.TrimSpace(c.DispatchCountry); d != "" {
		return strings.ToUpper(d)
	}
	return strings.ToUpper(strings.TrimSpace(c.OriginCountry))
}

// VectorResolver defines the contract implemented by each independent vector evaluator.
type VectorResolver interface {
	Resolve(ctx *EvaluationContext) []DocumentRequirement
}

// ComplianceMatrix is the deterministic Single Source of Truth delivered to all API consumers.
type ComplianceMatrix struct {
	DealID             uint                  `json:"deal_id,omitempty"`
	HsCode             string                `json:"hs_code"`
	OriginCountry      string                `json:"origin_country"`
	DestinationCountry string                `json:"destination_country"`
	PaymentMethod      string                `json:"payment_method"`
	Incoterm           string                `json:"incoterm"`
	Checklist          []DocumentRequirement `json:"checklist"`
	Advisories         []ComplianceAdvisory  `json:"advisories,omitempty"`
}
