package doccatalog

import (
	"strings"
	"unicode"
)

// PaymentChannel categorizes raw payment terms using token-safe Single Source of Truth rules.
type PaymentChannel struct {
	IsLC bool
	IsTT bool
	IsDP bool
	IsDA bool
	IsOA bool
}

// ClassifyPaymentMethod classifies payment terms without substring collisions
// (e.g. prevents "LETTER OF CREDIT" from matching the "TT" inside "LETTER").
func ClassifyPaymentMethod(raw string) PaymentChannel {
	upper := strings.ToUpper(strings.TrimSpace(raw))
	if upper == "" {
		return PaymentChannel{}
	}

	tokens := strings.FieldsFunc(upper, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	hasToken := func(candidates ...string) bool {
		for _, tok := range tokens {
			for _, cand := range candidates {
				if tok == cand {
					return true
				}
			}
		}
		return false
	}

	// Evaluate explicit documentary / collection channels first.
	isLC := strings.Contains(upper, "LETTER OF CREDIT") ||
		strings.Contains(upper, "DOCUMENTARY CREDIT") ||
		strings.Contains(upper, "L/C") ||
		hasToken("LC")
	isDP := strings.Contains(upper, "DOCUMENTS AGAINST PAYMENT") ||
		strings.Contains(upper, "D/P") ||
		hasToken("DP")
	isDA := strings.Contains(upper, "DOCUMENTS AGAINST ACCEPTANCE") ||
		strings.Contains(upper, "D/A") ||
		hasToken("DA")

	if isLC {
		return PaymentChannel{IsLC: true}
	}
	if isDP {
		return PaymentChannel{IsDP: true}
	}
	if isDA {
		return PaymentChannel{IsDA: true}
	}

	isOA := strings.Contains(upper, "OPEN ACCOUNT") ||
		strings.Contains(upper, "NET 30") ||
		strings.Contains(upper, "NET 60") ||
		strings.Contains(upper, "NET 90") ||
		hasToken("OA")
	if isOA {
		return PaymentChannel{IsOA: true}
	}

	isTT := strings.Contains(upper, "T/T") ||
		strings.Contains(upper, "TELEGRAPHIC") ||
		strings.Contains(upper, "WIRE") ||
		hasToken("TT", "SPLIT", "ADVANCE")

	return PaymentChannel{IsTT: isTT}
}
