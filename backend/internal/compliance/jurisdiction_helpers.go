package compliance

import (
	"regexp"
	"strings"
)

var (
	strictUnlocodeTokenRe  = regexp.MustCompile(`^[A-Z]{2}[A-Z2-9]{3}$`)
	parenUnlocodeExtractRe = regexp.MustCompile(`\(([A-Z]{2}[A-Z2-9]{3})\)`)
)

// InferCountryFromUNLOCODE extracts a sovereign ISO-2 country code ONLY from an explicit
// 5-character uppercase UN/LOCODE token (e.g. "INNSA", "USLAX", "Port of Houston (USHOU)").
// Plain free-text city names ("Mumbai", "Mundra Port", "Singapore", "Rotterdam") safely return "".
func InferCountryFromUNLOCODE(port string) string {
	trimmed := strings.TrimSpace(port)
	if trimmed == "" {
		return ""
	}
	// Check exact 5-char uppercase UN/LOCODE input (must already be uppercase or digits, e.g. USLAX / INNSA)
	if strictUnlocodeTokenRe.MatchString(trimmed) {
		iso := trimmed[:2]
		if _, ok := LookupCountry(iso); ok {
			return iso
		}
	}
	// Check parenthesized UN/LOCODE e.g. "Port of Houston (USHOU)"
	if m := parenUnlocodeExtractRe.FindStringSubmatch(trimmed); len(m) == 2 {
		iso := m[1][:2]
		if _, ok := LookupCountry(iso); ok {
			return iso
		}
	}
	return ""
}

// ResolveEffectiveDispatchCountry resolves the physical customs exit country cleanly:
// 1. Explicit deal dispatch_country (normalized) wins when present.
// 2. Recognized UN/LOCODE loading port (for legacy drop-ships with blank dispatch_country).
// 3. Product origin country.
// 4. Firm office country.
// 5. Fallback "IN".
func ResolveEffectiveDispatchCountry(dispatch, loadingPort, productOrigin, firmCountry string) string {
	sb := SharedSchemaBuilder()
	if clean := strings.TrimSpace(dispatch); clean != "" {
		if norm := sb.NormalizeCountry(clean); norm != "" {
			return norm
		}
	}
	if portCountry := InferCountryFromUNLOCODE(loadingPort); portCountry != "" {
		return portCountry
	}
	if clean := strings.TrimSpace(productOrigin); clean != "" {
		if norm := sb.NormalizeCountry(clean); norm != "" {
			return norm
		}
	}
	if clean := strings.TrimSpace(firmCountry); clean != "" {
		if norm := sb.NormalizeCountry(clean); norm != "" {
			return norm
		}
	}
	return "IN"
}

// IsEU27Country returns true when the given country code/name belongs to the EU-27 bloc.
func IsEU27Country(country string) bool {
	sb := SharedSchemaBuilder()
	if prof, ok := sb.ResolveCountryProfile(country); ok {
		return prof.Bloc == "EU27"
	}
	return false
}
