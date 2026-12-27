package tariff

import (
	"strings"
	"testing"
)

func TestFOB_NoDeductions(t *testing.T) {
	input := CustomsValuationInput{
		Incoterm:     "FOB",
		InvoiceTotal: 100000.0,
		Currency:     "USD",
	}

	result := ResolveCustomsValuation(input)

	if result.AssessedFOB != 100000.0 {
		t.Fatalf("expected AssessedFOB 100000, got %f", result.AssessedFOB)
	}
	if result.HasDeductions {
		t.Fatalf("expected HasDeductions false for FOB, got true")
	}
	if !strings.Contains(result.GuidanceNote, "FOB") {
		t.Fatalf("expected FOB in guidance note, got %s", result.GuidanceNote)
	}
}

func TestCIF_WithFreightAndInsurance(t *testing.T) {
	input := CustomsValuationInput{
		Incoterm:      "CIF",
		InvoiceTotal:  120000.0,
		FreightCost:   18000.0,
		InsuranceCost: 2000.0,
		Currency:      "USD",
		Destination:   "London",
	}

	result := ResolveCustomsValuation(input)

	if result.AssessedFOB != 100000.0 {
		t.Fatalf("expected AssessedFOB 100000 (120000 - 20000), got %f", result.AssessedFOB)
	}
	if !result.HasDeductions {
		t.Fatalf("expected HasDeductions true for CIF with freight, got false")
	}
	if result.FreightDeducted != 18000.0 {
		t.Fatalf("expected FreightDeducted 18000, got %f", result.FreightDeducted)
	}
	if result.InsuranceDeducted != 2000.0 {
		t.Fatalf("expected InsuranceDeducted 2000, got %f", result.InsuranceDeducted)
	}
}

func TestCIF_ZeroFreight_ProvisionalFallback(t *testing.T) {
	input := CustomsValuationInput{
		Incoterm:      "CIF",
		InvoiceTotal:  120000.0,
		FreightCost:   0.0,
		InsuranceCost: 0.0,
		Currency:      "USD",
		Destination:   "London",
	}

	result := ResolveCustomsValuation(input)

	if result.AssessedFOB != 120000.0 {
		t.Fatalf("expected AssessedFOB 120000 as provisional, got %f", result.AssessedFOB)
	}
	if result.HasDeductions {
		t.Fatalf("expected HasDeductions false when freight is 0, got true")
	}
	if !strings.Contains(result.GuidanceNote, "Deduct bill of lading ocean freight on ICEGATE") {
		t.Fatalf("expected CHA deduction note, got: %s", result.GuidanceNote)
	}
}

func TestCFR_OnlyFreight(t *testing.T) {
	input := CustomsValuationInput{
		Incoterm:      "CFR",
		InvoiceTotal:  110000.0,
		FreightCost:   10000.0,
		InsuranceCost: 0.0,
		Currency:      "USD",
	}

	result := ResolveCustomsValuation(input)

	if result.AssessedFOB != 100000.0 {
		t.Fatalf("expected AssessedFOB 100000 (110000 - 10000), got %f", result.AssessedFOB)
	}
	if !result.HasDeductions {
		t.Fatalf("expected HasDeductions true, got false")
	}
}

func TestBlankIncoterm_DefaultsToFOB(t *testing.T) {
	input := CustomsValuationInput{
		Incoterm:     "",
		InvoiceTotal: 50000.0,
	}

	result := ResolveCustomsValuation(input)

	if result.Incoterm != "FOB" {
		t.Fatalf("expected default Incoterm FOB, got %s", result.Incoterm)
	}
	if result.AssessedFOB != 50000.0 {
		t.Fatalf("expected AssessedFOB 50000, got %f", result.AssessedFOB)
	}
}

