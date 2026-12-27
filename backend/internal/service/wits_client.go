package service

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

var (
	// errWITSAllNonAdValorem indicates every national tariff line in WITS for the latest year
	// is specific/compound (weight/unit-based), so no numeric % rate can be safely reported.
	errWITSAllNonAdValorem = errors.New("WITS: all tariff lines are non-ad-valorem / N/A")
	// errWITSMixedNonAdValorem indicates at least one sub-line in WITS is non-ad-valorem
	// (e.g., Japan rice 100630 with tot=2, na=1, obs=0%), so showing a % average or 0% free is unsafe.
	errWITSMixedNonAdValorem = errors.New("WITS: heading contains non-ad-valorem sub-lines")
)

// witsBaseURL is the World Bank WITS SDMX v2.1 API base.
// No API key required — this is a fully open World Bank endpoint.
const witsBaseURL = "https://wits.worldbank.org/API/V1/SDMX/V21/datasource"

// witsHTTPClient is a shared, reusable HTTP client with a timeout.
// Never use http.Get() directly — it creates a new connection every call.
var witsHTTPClient = &http.Client{Timeout: 8 * time.Second}

// knownMFNRates is a last-resort hardcoded fallback for well-known MFN tariff rates.
// Used ONLY when the WITS API fails to parse/return data for the given trade lane.
// Source: GCC Unified Customs Tariff, EU TARIC, and official customs portals.
// These are the standard MFN rates applied to most manufactured goods.
var knownMFNRates = map[string]float64{
	"784": 5.0, // UAE — GCC unified 5% customs duty on most goods
	"682": 5.0, // Saudi Arabia — GCC unified 5%
	"414": 5.0, // Kuwait — GCC unified 5%
	"512": 5.0, // Oman — GCC unified 5%
	"634": 5.0, // Qatar — GCC unified 5%
	"048": 5.0, // Bahrain — GCC unified 5%
	"826": 3.5, // UK — average MFN manufactured goods post-Brexit
	"840": 3.5, // USA — legacy ISO numeric fallback
	"842": 3.5, // USA — UN M49 trade code used by witsCountryCodes
	"156": 8.0, // China — average MFN manufactured goods
	"036": 5.0, // Australia — average MFN manufactured goods
}

// witsCountryCodes maps ISO-3 alpha codes to UN M49 numeric codes required
// by the WITS API. Covers the most common trade lanes for Aetra customers.
// O(1) lookup — constant-time hash map, no linear scan.
var witsCountryCodes = map[string]string{
	// South Asia
	"IND": "699", "BGD": "050", "PAK": "586", "LKA": "144", "NPL": "524",
	// East Asia
	"CHN": "156", "JPN": "392", "KOR": "410", "VNM": "704", "THA": "764",
	"SGP": "702", "MYS": "458", "IDN": "360", "PHL": "608", "HKG": "344",
	"TWN": "158",
	// Europe
	"GBR": "826", "DEU": "276", "FRA": "250", "ITA": "380", "ESP": "724",
	"NLD": "528", "BEL": "056", "CHE": "756", "POL": "616", "SWE": "752",
	"NOR": "578", "DNK": "208", "FIN": "246", "AUT": "040", "PRT": "620",
	"GRC": "300", "CZE": "203", "ROU": "642", "HUN": "348", "IRL": "372",
	"BGR": "100", "HRV": "191", "CYP": "196", "EST": "233", "LVA": "428",
	"LTU": "440", "LUX": "442", "MLT": "470", "SVK": "703", "SVN": "705",
	"UKR": "804", "RUS": "643",
	// Middle East & Africa
	"UAE": "784", "SAU": "682", "QAT": "634", "KWT": "414", "OMN": "512",
	"BHR": "048", "JOR": "400", "MAR": "504",
	"TUR": "792", "ISR": "376", "EGY": "818", "ZAF": "710", "NGA": "566",
	"KEN": "404", "ETH": "231", "GHA": "288", "TZA": "834",
	// Americas
	"USA": "842", "CAN": "124", "MEX": "484", "BRA": "076", "ARG": "032",
	"CHL": "152", "COL": "170", "PER": "604", "PAN": "591", "URY": "858",
	// Oceania & SE Asia
	"AUS": "036", "NZL": "554", "KHM": "116", "MMR": "104",
	// ISO-2 and Common Name Aliases (verified against UN Comtrade & WITS official tables)
	"IN": "699", "INDIA": "699",
	"GB": "826", "UK": "826", "UNITED KINGDOM": "826", "GREAT BRITAIN": "826",
	"US": "842", "UNITED STATES": "842", "UNITED STATES OF AMERICA": "842",
	"CN": "156", "CHINA": "156",
	"DE": "276", "GERMANY": "276",
	"AE": "784", "UNITED ARAB EMIRATES": "784",
	"JP": "392", "JAPAN": "392",
	"KR": "410", "SOUTH KOREA": "410", "REPUBLIC OF KOREA": "410",
	"SG": "702", "SINGAPORE": "702",
	"AU": "036", "AUSTRALIA": "036", "CA": "124", "CANADA": "124",
	"NZ": "554", "NEW ZEALAND": "554",
	"FR": "250", "FRANCE": "250", "IT": "380", "ITALY": "380",
	"ES": "724", "SPAIN": "724", "NL": "528", "NETHERLANDS": "528",
	"AT": "040", "BE": "056", "BG": "100", "HR": "191", "CY": "196",
	"CZ": "203", "DK": "208", "EE": "233", "FI": "246", "GR": "300",
	"HU": "348", "IE": "372", "IRELAND": "372", "LV": "428", "LT": "440",
	"LU": "442", "MT": "470", "PL": "616", "PT": "620", "RO": "642",
	"SK": "703", "SI": "705", "SE": "752", "CH": "756", "SWITZERLAND": "756",
	"NO": "578", "NORWAY": "578", "UA": "804", "UKRAINE": "804", "RU": "643", "RUSSIA": "643",
	"VN": "704", "VIETNAM": "704", "VIET NAM": "704",
	"TH": "764", "THAILAND": "764", "MY": "458", "MALAYSIA": "458",
	"ID": "360", "INDONESIA": "360", "PH": "608", "PHILIPPINES": "608",
	"HK": "344", "HONG KONG": "344", "TW": "158", "TAIWAN": "158",
	"KH": "116", "CAMBODIA": "116", "MM": "104", "MYANMAR": "104",
	"BD": "050", "BANGLADESH": "050", "PK": "586", "PAKISTAN": "586",
	"LK": "144", "SRI LANKA": "144", "NP": "524", "NEPAL": "524",
	"SA": "682", "SAUDI ARABIA": "682", "QA": "634", "QATAR": "634",
	"KW": "414", "KUWAIT": "414", "OM": "512", "OMAN": "512",
	"BH": "048", "BAHRAIN": "048", "JO": "400", "JORDAN": "400",
	"IL": "376", "ISRAEL": "376", "MA": "504", "MOROCCO": "504",
	"TR": "792", "TURKEY": "792", "TÜRKIYE": "792",
	"EG": "818", "EGYPT": "818", "NG": "566", "NIGERIA": "566",
	"KE": "404", "KENYA": "404", "ET": "231", "ETHIOPIA": "231",
	"GH": "288", "GHANA": "288", "TZ": "834", "TANZANIA": "834",
	"ZA": "710", "SOUTH AFRICA": "710",
	"BR": "076", "BRAZIL": "076", "MX": "484", "MEXICO": "484",
	"AR": "032", "ARGENTINA": "032", "CL": "152", "CHILE": "152",
	"CO": "170", "COLOMBIA": "170", "PE": "604", "PERU": "604",
	"PA": "591", "PANAMA": "591", "UY": "858", "URUGUAY": "858",
	"WLD": "000", "WORLD": "000", "000": "000",
}

// witsSDMX is the minimal XML structure we need from the WITS SDMX response.
// By NOT specifying an XMLName, it dynamically accepts both <GenericData> and <StructureSpecificData>.
type witsSDMX struct {
	DataSets []witsDataSet `xml:"DataSet"`
}

type witsDataSet struct {
	Series []witsSeries `xml:"Series"`
}

type witsSeries struct {
	Obs []witsObs `xml:"Obs"`
}

type witsObs struct {
	TimePeriod   string `xml:"TIME_PERIOD,attr"`
	ObsValue     string `xml:"OBS_VALUE,attr"`
	LegacyValue  string `xml:"ObsValue,attr"`
	TotalLines   string `xml:"TOTALNOOFLINES,attr"`
	NbrNALines   string `xml:"NBR_NA_LINES,attr"`
}

// WITSTariffResult holds the parsed tariff rate, its data year, and provenance source.
type WITSTariffResult struct {
	Rate   float64
	Year   int
	Source string // "wits_live" | "estimated_fallback" | "unavailable"
}

// ToWITSCode converts an ISO-3, ISO-2 code, or country name to the UN M49 numeric code.
// Returns an error if the country is not in the mapping table.
func ToWITSCode(input string) (string, error) {
	cleaned := strings.ToUpper(strings.TrimSpace(input))
	if code, ok := witsCountryCodes[cleaned]; ok {
		return code, nil
	}
	return "", fmt.Errorf("WITS: unsupported country code or name '%s'", input)
}

// normalizeWITSSDMXCode maps UN trade M49 codes (used by UN Comtrade / ITC RoO)
// to ISO-3166 numeric codes required by the World Bank WITS SDMX REST endpoint.
// Verified live: WITS SDMX accepts 356 (IN) & 840 (US), whereas 699 & 842 return 404.
func normalizeWITSSDMXCode(code string) string {
	switch strings.TrimSpace(code) {
	case "699":
		return "356"
	case "842":
		return "840"
	default:
		return strings.TrimSpace(code)
	}
}

// FetchTariffRate fetches the most recent reported tariff rate from WITS.
//
// reporter: UN M49 numeric code or ISO-3166 numeric code of the IMPORTING country
// partner:  UN M49 numeric code of the EXPORTING country, or "000" for MFN (world)
// hsCode:   6-digit HS product code
//
// Genuine 0% ad-valorem lines (NBR_NA_LINES == 0) are preserved as 0% wits_live.
// Specific or mixed non-ad-valorem headings (NBR_NA_LINES > 0) return Source="unavailable"
// with a sentinel error so callers never coerce weight-based duties to 0% or guessed 5%.
func FetchTariffRate(reporter, partner, hsCode string) (WITSTariffResult, error) {
	cacheKey := fmt.Sprintf("tariff:%s:%s:%s", reporter, partner, hsCode)
	sdmxReporter := normalizeWITSSDMXCode(reporter)
	sdmxPartner := normalizeWITSSDMXCode(partner)

	// WITS SDMX URL — TRAINS is the most comprehensive tariff dataset.
	// partner "000" = MFN (world), specific partner code = FTA/preferential rate.
	url := fmt.Sprintf(
		"%s/TRN/reporter/%s/partner/%s/product/%s/year/ALL/datatype/reported?format=XML",
		witsBaseURL, sdmxReporter, sdmxPartner, hsCode,
	)

	log.Printf("[WITS] Fetching: reporter=%s (sdmx=%s) partner=%s hs=%s", reporter, sdmxReporter, partner, hsCode)

	resp, err := witsHTTPClient.Get(url)
	if err != nil {
		// Network failure — use known fallback for MFN (labeled estimated_fallback)
		if partner == "000" {
			if rate, ok := knownMFNRates[reporter]; ok {
				log.Printf("[WITS] Network error for %s — using known MFN rate %.1f%%", cacheKey, rate)
				return WITSTariffResult{Rate: rate, Year: 2024, Source: "estimated_fallback"}, nil
			}
		}
		return WITSTariffResult{Rate: 0, Year: 0, Source: "unavailable"}, nil
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusNoContent {
		if partner == "000" {
			if rate, ok := knownMFNRates[reporter]; ok {
				log.Printf("[WITS] No data for %s — using known MFN rate %.1f%%", cacheKey, rate)
				return WITSTariffResult{Rate: rate, Year: 2024, Source: "estimated_fallback"}, nil
			}
		}
		return WITSTariffResult{Rate: 0, Year: 0, Source: "unavailable"}, nil
	}

	// Never treat upstream errors / rate limits (429/5xx/400) as XML failures that invent a 5% fallback.
	if resp.StatusCode != http.StatusOK {
		log.Printf("[WITS] HTTP %d for %s — returning unavailable", resp.StatusCode, cacheKey)
		return WITSTariffResult{Rate: 0, Year: 0, Source: "unavailable"}, nil
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return WITSTariffResult{Source: "unavailable"}, fmt.Errorf("WITS read body error: %w", err)
	}

	result, err := parseWITSTariff(body)
	if err != nil {
		// Specific or mixed non-ad-valorem headings MUST NOT fall back to guessed 5% or 0% free.
		if errors.Is(err, errWITSAllNonAdValorem) || errors.Is(err, errWITSMixedNonAdValorem) {
			log.Printf("[WITS] Non-ad-valorem guard triggered for %s (year=%d): %v", cacheKey, result.Year, err)
			return WITSTariffResult{Rate: 0, Year: result.Year, Source: "unavailable"}, err
		}
		// XML parse failed — use known MFN fallback (estimated_fallback)
		if partner == "000" {
			if rate, ok := knownMFNRates[reporter]; ok {
				log.Printf("[WITS] XML parse failed for %s — using known MFN rate %.1f%%", cacheKey, rate)
				return WITSTariffResult{Rate: rate, Year: 2024, Source: "estimated_fallback"}, nil
			}
		}
		log.Printf("[WITS] Parse warning for %s: %v — returning unavailable", cacheKey, err)
		return WITSTariffResult{Rate: 0, Year: 0, Source: "unavailable"}, nil
	}

	// Genuine reported ad-valorem rate (including verified 0% when NBR_NA_LINES == 0)
	result.Source = "wits_live"
	return result, nil
}

// parseWITSTariff extracts the most recent (latest TIME_PERIOD) tariff rate from WITS SDMX XML.
// Reads real OBS_VALUE + TIME_PERIOD attributes (with legacy ObsValue fallback) and rejects
// empty series or ANY heading containing non-ad-valorem lines (NBR_NA_LINES > 0) so
// specific or mixed weight-based duties (like Japan rice 100630) are NEVER reported as 0.0% free.
func parseWITSTariff(body []byte) (WITSTariffResult, error) {
	var sdmx witsSDMX
	if err := xml.Unmarshal(body, &sdmx); err != nil {
		return WITSTariffResult{}, fmt.Errorf("XML parse error: %w", err)
	}

	var latestRate float64
	var latestYear int
	var latestTotalLines int
	var latestNALines int
	var found bool

	for _, ds := range sdmx.DataSets {
		for _, series := range ds.Series {
			for i, obs := range series.Obs {
				rawVal := strings.TrimSpace(obs.ObsValue)
				if rawVal == "" {
					rawVal = strings.TrimSpace(obs.LegacyValue)
				}
				if rawVal == "" {
					continue
				}
				rate, err := strconv.ParseFloat(rawVal, 64)
				if err != nil || math.IsNaN(rate) || math.IsInf(rate, 0) || rate < 0 {
					continue
				}
				year := i
				if y, err := strconv.Atoi(strings.TrimSpace(obs.TimePeriod)); err == nil && y > 1900 {
					year = y
				}
				totalLines, _ := strconv.Atoi(strings.TrimSpace(obs.TotalLines))
				naLines, _ := strconv.Atoi(strings.TrimSpace(obs.NbrNALines))

				if !found || year > latestYear {
					found = true
					latestYear = year
					latestRate = rate
					latestTotalLines = totalLines
					latestNALines = naLines
				} else if year == latestYear {
					// Preserve conservative non-ad-valorem metadata if multiple rows share the latest year.
					if naLines > latestNALines {
						latestNALines = naLines
					}
					if totalLines > latestTotalLines {
						latestTotalLines = totalLines
					}
					if latestNALines == 0 {
						latestRate = rate
					}
				}
			}
		}
	}

	if !found {
		return WITSTariffResult{}, fmt.Errorf("WITS: no numeric tariff observations in response")
	}
	// If year fell back to a small slice index instead of a real calendar year, clear it to avoid fake dates.
	if latestYear < 1900 {
		latestYear = 0
	}
	if latestTotalLines > 0 && latestNALines >= latestTotalLines {
		return WITSTariffResult{Year: latestYear}, fmt.Errorf("%w for year %d (%d/%d lines)", errWITSAllNonAdValorem, latestYear, latestNALines, latestTotalLines)
	}
	if latestNALines > 0 {
		return WITSTariffResult{Year: latestYear}, fmt.Errorf("%w for year %d (%d/%d lines)", errWITSMixedNonAdValorem, latestYear, latestNALines, latestTotalLines)
	}

	return WITSTariffResult{Rate: latestRate, Year: latestYear}, nil
}

// CalculateDutySavings applies the standard duty savings formula.
// DutySaved = ShipmentValue × (MFNRate − FTARate) / 100
// Returns 0 if there is no difference (no FTA benefit) or if MFN <= FTA rate.
func CalculateDutySavings(shipmentValue, mfnRate, ftaRate float64) float64 {
	if mfnRate <= ftaRate {
		return 0
	}
	return shipmentValue * (mfnRate - ftaRate) / 100
}
