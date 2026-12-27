package compliance

import (
	_ "embed"
	"encoding/json"
	"strings"
	"sync"
)

//go:embed standard_vat_rates.json
var standardVATRatesJSON []byte

// StandardVATEntry holds an advisory headline import VAT/GST rate.
// StandardRate is nil when no single national import VAT exists (e.g., US, BR).
type StandardVATEntry struct {
	ISO2         string   `json:"iso2"`
	TaxName      string   `json:"tax_name"`
	StandardRate *float64 `json:"standard_rate"`
	ReducedNote  string   `json:"reduced_note"`
	VerifiedYear int      `json:"verified_year"`
}

type standardVATFile struct {
	VerifiedYear int                `json:"verified_year"`
	Rates        []StandardVATEntry `json:"rates"`
}

var (
	vatOnce sync.Once
	vatMap  map[string]StandardVATEntry
)

func initVATMap() {
	vatOnce.Do(func() {
		vatMap = make(map[string]StandardVATEntry, 100)
		var f standardVATFile
		if err := json.Unmarshal(standardVATRatesJSON, &f); err != nil {
			return
		}
		for _, r := range f.Rates {
			code := strings.ToUpper(strings.TrimSpace(r.ISO2))
			if code == "" {
				continue
			}
			r.ISO2 = code
			r.VerifiedYear = f.VerifiedYear
			vatMap[code] = r
		}
	})
}

// LookupStandardVAT returns the curated headline import VAT/GST rate for an ISO-2 country.
// Returns (entry, true) even when StandardRate is nil (e.g., US/BR) so UI can explain why no single rate exists.
func LookupStandardVAT(iso2 string) (StandardVATEntry, bool) {
	initVATMap()
	code := strings.ToUpper(strings.TrimSpace(iso2))
	if code == "UK" {
		code = "GB"
	}
	e, ok := vatMap[code]
	return e, ok
}
