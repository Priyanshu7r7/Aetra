package doccatalog

import (
	"testing"
)

func TestResolve_AliasesAndCanonical(t *testing.T) {
	tests := []struct {
		input         string
		expectedType  string
		expectedScope DocumentScope
	}{
		{"CommercialInvoice", "CommercialInvoice", ScopeShipment},
		{"ci", "CommercialInvoice", ScopeShipment},
		{"commercial_invoice", "CommercialInvoice", ScopeShipment},
		{"CertificateOfConformity", "CertificateOfConformity", ScopeShipment},
		{"coc", "CertificateOfConformity", ScopeShipment},
		{"CoC", "CertificateOfConformity", ScopeShipment},
		{"SDoC", "CertificateOfConformity", ScopeShipment},
		{"weight_certificate", "WeightCertificate", ScopeShipment},
		{"WeightMeasurementCertificate", "WeightCertificate", ScopeShipment},
		{"NonAsbestosDeclaration", "NonAsbestosDeclaration", ScopeShipment},
		{"non_asbestos_declaration", "NonAsbestosDeclaration", ScopeShipment},
		{"asbestos_free_declaration", "NonAsbestosDeclaration", ScopeShipment},
		{"nad", "NonAsbestosDeclaration", ScopeShipment},
		{"Quotation", "Quotation", ScopeOrder},
		{"quote", "Quotation", ScopeOrder},
		{"ProformaInvoice", "ProformaInvoice", ScopeOrder},
		{"pi", "ProformaInvoice", ScopeOrder},
		{"SalesContract", "SalesContract", ScopeOrder},
		{"spa", "SalesContract", ScopeOrder},
		{"SPA", "SalesContract", ScopeOrder},
	}

	for _, tc := range tests {
		desc := Resolve(tc.input)
		if desc == nil {
			t.Fatalf("Resolve(%s) returned nil", tc.input)
		}
		if desc.CanonicalType != tc.expectedType {
			t.Errorf("Resolve(%s).CanonicalType = %s; want %s", tc.input, desc.CanonicalType, tc.expectedType)
		}
		if desc.Scope != tc.expectedScope {
			t.Errorf("Resolve(%s).Scope = %s; want %s", tc.input, desc.Scope, tc.expectedScope)
		}
	}
}

func TestIsShipmentScoped(t *testing.T) {
	if !IsShipmentScoped("CommercialInvoice") {
		t.Errorf("CommercialInvoice should be shipment scoped")
	}
	if !IsShipmentScoped("coc") {
		t.Errorf("coc should be shipment scoped")
	}
	if !IsShipmentScoped("NonAsbestosDeclaration") {
		t.Errorf("NonAsbestosDeclaration should be shipment scoped")
	}
	if !IsShipmentScoped("non_asbestos_declaration") {
		t.Errorf("non_asbestos_declaration should be shipment scoped")
	}
	if IsShipmentScoped("Quotation") {
		t.Errorf("Quotation should NOT be shipment scoped")
	}
	if IsShipmentScoped("ProformaInvoice") {
		t.Errorf("ProformaInvoice should NOT be shipment scoped")
	}
	if IsShipmentScoped("SalesContract") {
		t.Errorf("SalesContract should NOT be shipment scoped")
	}
}

func TestResolveNumberPrefix(t *testing.T) {
	if prefix := ResolveNumberPrefix("CommercialInvoice", "IN"); prefix != "CI" {
		t.Errorf("Prefix = %s; want CI", prefix)
	}
	if prefix := ResolveNumberPrefix("ShippingBillDataSheet", "IN"); prefix != "SB" {
		t.Errorf("Prefix = %s; want SB", prefix)
	}
	if prefix := ResolveNumberPrefix("ShippingBillDataSheet", "US"); prefix != "EEI" {
		t.Errorf("Prefix = %s; want EEI", prefix)
	}
	if prefix := ResolveNumberPrefix("ShippingBillDataSheet", "GB"); prefix != "CDS" {
		t.Errorf("Prefix = %s; want CDS", prefix)
	}
}

func TestUnifiedCatalog_UniqueKeysAndO1Aliases(t *testing.T) {
	all := GetAllUnified()
	if len(all) <= 21 {
		t.Fatalf("expected generated + upload descriptors, got %d", len(all))
	}
	if len(GetAll()) != 24 {
		t.Fatalf("expected GetAll() to preserve 24 generated docs, got %d", len(GetAll()))
	}

	seenSlots := make(map[string]string)
	for _, d := range all {
		if d.Phase < 1 || d.Phase > 7 {
			t.Errorf("descriptor %s has invalid phase %d", d.SlotKey, d.Phase)
		}
		if d.Scope != ScopeOrder && d.Scope != ScopeShipment {
			t.Errorf("descriptor %s has invalid scope %q", d.SlotKey, d.Scope)
		}
		if prev, exists := seenSlots[d.SlotKey]; exists {
			t.Errorf("duplicate slot_key %s (%s and %s)", d.SlotKey, prev, d.CanonicalType)
		}
		seenSlots[d.SlotKey] = d.CanonicalType
	}

	slotAliases := map[string]string{
		"coa":                      "coa",
		"certificate_of_analysis":  "coa",
		"msds_sds":                 "msds",
		"veterinary_health_cert":   "health_cert",
		"halal_certificate":        "halal_cert",
		"gst_export_invoice":       "gst_tax_invoice",
		"bl":                       "bill_of_lading",
		"shipping_bill":            "shipping_bill",
		"shipping_bill_data_sheet": "shipping_bill_data_sheet",
		"coo":                      "certificate_of_origin",
	}
	for input, want := range slotAliases {
		if got := ResolveCanonicalSlot(input); got != want {
			t.Errorf("ResolveCanonicalSlot(%q) = %q; want %q", input, got, want)
		}
	}
}

func TestClassifyPaymentMethod_NoLetterSubstringCollision(t *testing.T) {
	cases := []struct {
		input string
		want  PaymentChannel
	}{
		{"Letter of Credit", PaymentChannel{IsLC: true}},
		{"LC at Sight", PaymentChannel{IsLC: true}},
		{"L/C", PaymentChannel{IsLC: true}},
		{"TT Advance", PaymentChannel{IsTT: true}},
		{"Split T/T 30/70", PaymentChannel{IsTT: true}},
		{"Wire Transfer", PaymentChannel{IsTT: true}},
		{"DP", PaymentChannel{IsDP: true}},
		{"Documents Against Payment", PaymentChannel{IsDP: true}},
		{"DA", PaymentChannel{IsDA: true}},
		{"Documents Against Acceptance", PaymentChannel{IsDA: true}},
	}
	for _, tc := range cases {
		got := ClassifyPaymentMethod(tc.input)
		if got != tc.want {
			t.Errorf("ClassifyPaymentMethod(%q) = %+v; want %+v", tc.input, got, tc.want)
		}
	}
}
