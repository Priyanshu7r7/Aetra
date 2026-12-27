package compliance

import "testing"

func TestInferCountryFromUNLOCODE(t *testing.T) {
	cases := []struct {
		port string
		want string
	}{
		{"INNSA", "IN"},
		{"USLAX", "US"},
		{"Port of Houston (USHOU)", "US"},
		{"AEJEA", "AE"},
		{"DEHAM", "DE"},
		// Free-text city names must NEVER false-match ISO-3166 prefixes (MU/SI/RO/SY)
		{"Mundra Port", ""},
		{"Mumbai", ""},
		{"Singapore", ""},
		{"Rotterdam", ""},
		{"Sydney", ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := InferCountryFromUNLOCODE(tc.port); got != tc.want {
			t.Errorf("InferCountryFromUNLOCODE(%q) = %q, want %q", tc.port, got, tc.want)
		}
	}
}

func TestResolveEffectiveDispatchCountry(t *testing.T) {
	if got := ResolveEffectiveDispatchCountry("IN", "USLAX", "US", "IN"); got != "IN" {
		t.Errorf("explicit dispatch should win, got %q", got)
	}
	if got := ResolveEffectiveDispatchCountry("", "USLAX", "IN", "IN"); got != "US" {
		t.Errorf("recognized UN/LOCODE should win on legacy empty dispatch, got %q", got)
	}
	if got := ResolveEffectiveDispatchCountry("", "Houston", "US", "IN"); got != "US" {
		t.Errorf("legacy empty dispatch with free-text port should fall back to origin US, got %q", got)
	}
	if got := ResolveEffectiveDispatchCountry("", "Nhava Sheva", "", "IN"); got != "IN" {
		t.Errorf("should fall back to firmCountry IN, got %q", got)
	}
}
