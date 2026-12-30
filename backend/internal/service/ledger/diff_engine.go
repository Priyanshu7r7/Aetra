package ledger

import (
	"encoding/json"
	"fmt"
	"strings"

	"exim-backend/internal/models"
)

type fieldExtractor func(p *models.LeadProduct) string

type fieldDescriptor struct {
	Field   string
	Label   string
	Extract fieldExtractor
}

func fmtFloat(v float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", v), "0"), ".")
}

// orderedProductFields guarantees deterministic O(F) diff ordering with zero map-iteration randomness.
var orderedProductFields = []fieldDescriptor{
	{Field: "product_name", Label: "Product Name", Extract: func(p *models.LeadProduct) string { return p.ProductName }},
	{Field: "hs_code", Label: "HS Code", Extract: func(p *models.LeadProduct) string { return p.HsCode }},
	{Field: "origin_country", Label: "Origin Country", Extract: func(p *models.LeadProduct) string { return p.OriginCountry }},
	{Field: "destination_country", Label: "Destination Country", Extract: func(p *models.LeadProduct) string { return p.DestinationCountry }},
	{Field: "incoterm", Label: "Incoterm", Extract: func(p *models.LeadProduct) string { return p.Incoterm }},
	{Field: "loading_port", Label: "Loading Port", Extract: func(p *models.LeadProduct) string { return p.LoadingPort }},
	{Field: "destination_port", Label: "Destination Port", Extract: func(p *models.LeadProduct) string { return p.DestinationPort }},
	{Field: "target_price", Label: "Unit Price", Extract: func(p *models.LeadProduct) string { return fmtFloat(p.TargetPrice) }},
	{Field: "target_currency", Label: "Currency", Extract: func(p *models.LeadProduct) string { return p.TargetCurrency }},
	{Field: "estimated_qty", Label: "Quantity", Extract: func(p *models.LeadProduct) string { return fmtFloat(p.EstimatedQty) }},
	{Field: "estimated_qty_unit", Label: "Qty Unit", Extract: func(p *models.LeadProduct) string { return p.EstimatedQtyUnit }},
	{Field: "payment_method", Label: "Payment Method", Extract: func(p *models.LeadProduct) string { return p.PaymentMethod }},
	{Field: "payment_deposit_percent", Label: "Advance Deposit %", Extract: func(p *models.LeadProduct) string { return fmtFloat(p.PaymentDepositPercent) }},
	{Field: "payment_tenor", Label: "Payment Tenor", Extract: func(p *models.LeadProduct) string { return p.PaymentTenor }},
	{Field: "bank_name", Label: "Beneficiary Bank", Extract: func(p *models.LeadProduct) string { return p.BankName }},
	{Field: "bank_swift", Label: "Bank SWIFT", Extract: func(p *models.LeadProduct) string { return p.BankSwift }},
	{Field: "gross_weight", Label: "Gross Weight", Extract: func(p *models.LeadProduct) string { return fmtFloat(p.GrossWeight) }},
	{Field: "net_weight", Label: "Net Weight", Extract: func(p *models.LeadProduct) string { return fmtFloat(p.NetWeight) }},
	{Field: "weight_unit", Label: "Weight Unit", Extract: func(p *models.LeadProduct) string { return p.WeightUnit }},
	{Field: "total_packages", Label: "Packages", Extract: func(p *models.LeadProduct) string { return fmt.Sprintf("%d", p.TotalPackages) }},
	{Field: "package_type", Label: "Package Type", Extract: func(p *models.LeadProduct) string { return p.PackageType }},
	{Field: "cbm", Label: "CBM", Extract: func(p *models.LeadProduct) string { return fmtFloat(p.Cbm) }},
	{Field: "vessel_name", Label: "Vessel", Extract: func(p *models.LeadProduct) string { return p.VesselName }},
	{Field: "container_number", Label: "Container No", Extract: func(p *models.LeadProduct) string { return p.ContainerNumber }},
	{Field: "seal_no", Label: "Seal No", Extract: func(p *models.LeadProduct) string { return p.SealNo }},
	{Field: "bl_awb_number", Label: "B/L / AWB", Extract: func(p *models.LeadProduct) string { return p.BlAwbNumber }},
	{Field: "shipping_marks", Label: "Shipping Marks", Extract: func(p *models.LeadProduct) string { return p.ShippingMarks }},
	{Field: "is_hazardous", Label: "Hazardous Cargo", Extract: func(p *models.LeadProduct) string { return fmt.Sprintf("%t", p.IsHazardous) }},
}

// ComputeProductDiffs compares before and after snapshots in O(F) deterministic order.
// Returns the slice of changed fields and a canonical JSON array string for SHA-256 hashing.
func ComputeProductDiffs(before, after *models.LeadProduct) ([]models.FieldDiff, string) {
	if before == nil || after == nil {
		return nil, ""
	}
	diffs := make([]models.FieldDiff, 0, 4)
	for _, fd := range orderedProductFields {
		oldVal := strings.TrimSpace(fd.Extract(before))
		newVal := strings.TrimSpace(fd.Extract(after))
		if oldVal != newVal {
			diffs = append(diffs, models.FieldDiff{
				Field: fd.Field,
				Label: fd.Label,
				Old:   oldVal,
				New:   newVal,
			})
		}
	}
	if len(diffs) == 0 {
		return nil, ""
	}
	raw, err := json.Marshal(diffs)
	if err != nil {
		return diffs, ""
	}
	return diffs, string(raw)
}

// FormatDiffSummary returns a concise single-line human summary from diffs.
func FormatDiffSummary(actorName string, diffs []models.FieldDiff) string {
	if len(diffs) == 0 {
		return ""
	}
	if len(diffs) == 1 {
		d := diffs[0]
		oldDisplay := d.Old
		if oldDisplay == "" {
			oldDisplay = "(empty)"
		}
		newDisplay := d.New
		if newDisplay == "" {
			newDisplay = "(empty)"
		}
		return fmt.Sprintf("%s updated %s from %s to %s", actorName, d.Label, oldDisplay, newDisplay)
	}
	labels := make([]string, 0, len(diffs))
	for _, d := range diffs {
		labels = append(labels, d.Label)
	}
	return fmt.Sprintf("%s updated %d regulated deal fields (%s)", actorName, len(diffs), strings.Join(labels, ", "))
}
