package models

// LeadMinimalItem is a lightweight projection of a buyer contact used for dropdowns (e.g. Duplicate Deal).
type LeadMinimalItem struct {
	ID               uint   `json:"id"`
	PublicID         string `json:"public_id"`
	OrganizationName string `json:"organization_name"`
	ContactName      string `json:"contact_name"`
	BuyerCountry     string `json:"buyer_country"`
	Status           string `json:"status"`
}

// LeadDealsPageResult holds a paginated slice of deals for a single buyer along with SQL-computed KPI totals.
type LeadDealsPageResult struct {
	Items              []LeadProduct `json:"items"`
	Page               int           `json:"page"`
	Limit              int           `json:"limit"`
	FilteredTotal      int64         `json:"filtered_total"`
	TotalPages         int           `json:"total_pages"`
	AllCount           int64         `json:"all_count"`
	RunningCount       int64         `json:"running_count"`
	ClosedCount        int64         `json:"closed_count"`
	ArchivedCount      int64         `json:"archived_count"`
	TotalPipelineValue float64       `json:"total_pipeline_value"`
}

// ResolvedDealRef maps either public_id slugs (lead_.../deal_...) or legacy numeric IDs to canonical IDs.
type ResolvedDealRef struct {
	LeadID       uint   `json:"lead_id"`
	LeadPublicID string `json:"lead_public_id"`
	DealID       uint   `json:"deal_id"`
	DealPublicID string `json:"deal_public_id"`
	DealNumber   int    `json:"deal_number"`
}
