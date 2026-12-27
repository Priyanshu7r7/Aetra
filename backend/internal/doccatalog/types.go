package doccatalog

// DocumentScope defines whether a document is bound to the total Contract or an individual Consignment
type DocumentScope string

const (
	ScopeOrder    DocumentScope = "ORDER"
	ScopeShipment DocumentScope = "SHIPMENT"
)

// DocumentDescriptor defines the Single Source of Truth (SSOT) metadata for a document or upload slot
type DocumentDescriptor struct {
	CanonicalType      string        `json:"canonical_type"`
	SlotKey            string        `json:"slot_key"`
	SourceType         string        `json:"source_type,omitempty"` // "generated" | "upload"
	Aliases            []string      `json:"aliases"`
	Label              string        `json:"label"`
	Icon               string        `json:"icon"`
	Phase              int           `json:"phase"`
	SortOrder          int           `json:"sort_order,omitempty"`
	Desc               string        `json:"description"`
	Statute            string        `json:"statute"`
	Scope              DocumentScope `json:"scope"`
	NumberPrefix       string        `json:"number_prefix"`
	ComplianceGated    bool          `json:"compliance_gated"`
	IsMandatoryDefault bool          `json:"is_mandatory_default,omitempty"`
	BaselineVisible    bool          `json:"baseline_visible,omitempty"`    // Shown in Studio & Workspace even if optional
	JurisdictionFilter string        `json:"jurisdiction_filter,omitempty"` // e.g. "IN" for India only
	ChannelFilter      string        `json:"channel_filter,omitempty"`      // e.g. "ocean", "air", "lc", "non_haz", "haz_ocean", "haz_air"
	CriticalFields     []string      `json:"critical_fields"`
	RecommendedFields  []string      `json:"recommended_fields"`
}
