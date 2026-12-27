package tariff

import (
	"fmt"
	"strings"
)

// CustomsValuationInput contains the commercial parameters required to determine statutory customs FOB.
type CustomsValuationInput struct {
	Incoterm      string
	InvoiceTotal  float64
	FreightCost   float64
	InsuranceCost float64
	Currency      string
	Destination   string
}

// CustomsValuationResult represents the statutory assessed customs valuation.
type CustomsValuationResult struct {
	Incoterm          string  `json:"incoterm"`
	InvoiceTotal      float64 `json:"invoice_total"`
	FreightDeducted   float64 `json:"freight_deducted"`
	InsuranceDeducted float64 `json:"insurance_deducted"`
	AssessedFOB       float64 `json:"assessed_fob"`
	HasDeductions     bool    `json:"has_deductions"`
	Currency          string  `json:"currency"`
	GuidanceNote      string  `json:"guidance_note"`
	InvoiceLabel      string  `json:"invoice_label"`
	FreightLabel      string  `json:"freight_label"`
	InsuranceLabel    string  `json:"insurance_label"`
	AssessedFOBLabel  string  `json:"assessed_fob_label"`
}

// ResolveCustomsValuation is a pure O(1) function that derives statutory customs FOB from contractual Incoterm and P&L expenses.
func ResolveCustomsValuation(input CustomsValuationInput) CustomsValuationResult {
	inco := strings.ToUpper(strings.TrimSpace(input.Incoterm))
	if inco == "" {
		inco = "FOB"
	}

	curr := input.Currency
	if curr == "" {
		curr = "USD"
	}

	result := CustomsValuationResult{
		Incoterm:     inco,
		InvoiceTotal: input.InvoiceTotal,
		AssessedFOB:  input.InvoiceTotal,
		Currency:     curr,
		InvoiceLabel: fmt.Sprintf("%.2f %s", input.InvoiceTotal, curr),
	}

	// 1. If contract is FOB, FCA, or FAS -> Invoice value IS the port-loaded value.
	if inco == "FOB" || inco == "FCA" || inco == "FAS" {
		result.AssessedFOBLabel = fmt.Sprintf("%.2f %s", result.AssessedFOB, curr)
		result.GuidanceNote = fmt.Sprintf("Standard %s valuation: invoice price reflects port-loaded cargo value.", inco)
		return result
	}

	// 2. If contract includes international transport (CIF, CFR, CIP, CPT, DDP, DAP, DPU)
	isFreightInclusive := (inco == "CIF" || inco == "CFR" || inco == "CIP" || inco == "CPT" || inco == "DDP" || inco == "DAP" || inco == "DPU")

	if isFreightInclusive {
		totalDeductions := 0.0

		// Freight deduction
		if input.FreightCost > 0 {
			result.FreightDeducted = input.FreightCost
			result.FreightLabel = fmt.Sprintf("%.2f %s", input.FreightCost, curr)
			totalDeductions += input.FreightCost
		}

		// Insurance deduction
		if input.InsuranceCost > 0 {
			result.InsuranceDeducted = input.InsuranceCost
			result.InsuranceLabel = fmt.Sprintf("%.2f %s", input.InsuranceCost, curr)
			totalDeductions += input.InsuranceCost
		}

		if totalDeductions > 0 {
			// Actual costs entered in P&L
			if input.InvoiceTotal > totalDeductions {
				result.AssessedFOB = input.InvoiceTotal - totalDeductions
			} else {
				// Safety boundary check
				result.AssessedFOB = input.InvoiceTotal
			}
			result.HasDeductions = true
			result.AssessedFOBLabel = fmt.Sprintf("%.2f %s", result.AssessedFOB, curr)
			result.GuidanceNote = fmt.Sprintf("Incoterm %s: Net statutory FOB derived after deducting ocean freight (%s) & insurance (%s).",
				inco, result.FreightLabel, result.InsuranceLabel)
		} else {
			// Exporter has NOT entered freight in P&L
			result.AssessedFOB = input.InvoiceTotal
			result.HasDeductions = false
			result.AssessedFOBLabel = fmt.Sprintf("%.2f %s (Provisional)", result.AssessedFOB, curr)
			destStr := ""
			if input.Destination != "" {
				destStr = " " + input.Destination
			}
			result.GuidanceNote = fmt.Sprintf("Terms: %s%s. Note for CHA: Deduct bill of lading ocean freight on ICEGATE to arrive at assessed FOB for RoDTEP credit.",
				inco, destStr)
		}
		return result
	}

	// 3. Fallback for other Incoterms (e.g. EXW)
	result.AssessedFOBLabel = fmt.Sprintf("%.2f %s", result.AssessedFOB, curr)
	result.GuidanceNote = fmt.Sprintf("Contract terms: %s. Port-loaded FOB declared for customs entry.", inco)
	return result
}

