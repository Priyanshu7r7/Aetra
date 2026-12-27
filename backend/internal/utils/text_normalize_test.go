package utils

import "testing"

func TestTextNormalize_ParityAndGuardrails(t *testing.T) {
	cases := []struct {
		name string
		fn   func(string) string
		in   string
		want string
	}{
		{"product lowercase", NormalizeSmartTitle, "cotton yarn", "Cotton Yarn"},
		{"product units", NormalizeSmartTitle, "white rice 50 kg in 10 cm bags", "White Rice 50 kg in 10 cm Bags"},
		{"product attached digit unit", NormalizeSmartTitle, "rice 50kg bags 200ml", "Rice 50kg Bags 200ml"},
		{"product preserves acronyms", NormalizeSmartTitle, "ICUMSA 45 sugar", "ICUMSA 45 Sugar"},
		{"product preserves mixed brand", NormalizeSmartTitle, "iPhone 16 pro pH 7 mRNA kit", "iPhone 16 Pro pH 7 mRNA Kit"},
		{"product unicode", NormalizeSmartTitle, "münchen wheat & são paulo coffee", "München Wheat & São Paulo Coffee"},
		{"product paren punctuation", NormalizeSmartTitle, "(grade a) basmati", "(Grade A) Basmati"},
		{"entity legal suffix", NormalizeEntityTitle, "alpha grain exporters llc", "Alpha Grain Exporters LLC"},
		{"entity gmbh & pvt ltd", NormalizeEntityTitle, "krupp engineering gmbh pvt ltd.", "Krupp Engineering GmbH Pvt Ltd."},
		{"sentence preserves newlines and mixed", NormalizeSentence, "  grade a rice\n  pH 6.5 neutral  \n50kg bags ", "Grade a rice\npH 6.5 neutral\n50kg bags"},
		{"sentence post-period preserves abbrev", NormalizeSentence, "good quality. fresh harvest; e.g. rice. 50kg bags! ready now?", "Good quality. Fresh harvest; e.g. rice. 50kg bags! Ready now?"},
		{"code upper preserves multiline", NormalizeCodeUpper, "  consignee: dubai  \n  cargo: goats ", "CONSIGNEE: DUBAI\nCARGO: GOATS"},
		{"compact code strips space", NormalizeCompactCode, "  mscu 1234567 ", "MSCU1234567"},
		{"port delhi safe", NormalizePortNameOrCode, "delhi", "Delhi"},
		{"port australia safe", NormalizePortNameOrCode, "australia", "Australia"},
		{"port paren unlocode", NormalizePortNameOrCode, "port of houston (ushou)", "Port of Houston (USHOU)"},
		{"port city abbr", NormalizePortNameOrCode, "houston, usa", "Houston, USA"},
		{"port explicit upper", NormalizePortNameOrCode, "USLAX", "USLAX"},
		{"port digit terminal", NormalizePortNameOrCode, "innsa1", "INNSA1"},
		{"email lower trim", NormalizeEmail, "  Buyer.Name@Example.COM ", "buyer.name@example.com"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.fn(tc.in)
			if got != tc.want {
				t.Errorf("Normalize(%q) = %q, want %q", tc.in, got, tc.want)
			}
			// Strict Idempotency Check
			if again := tc.fn(got); again != got {
				t.Errorf("not idempotent for %q: second pass gave %q", got, again)
			}
		})
	}
}
