package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

type OSMatchQuery struct {
	Schema     string            `json:"schema"`
	Properties OSMatchQueryProps `json:"properties"`
}

type OSOwnershipLink struct {
	Schema     string `json:"schema"`
	Properties struct {
		Owner      []string `json:"owner"`
		Asset      []string `json:"asset"`
		Percentage []string `json:"percentage"`
	} `json:"properties"`
}

type OSEntityResponse struct {
	ID         string `json:"id"`
	Schema     string `json:"schema"`
	Properties struct {
		Name                []string          `json:"name"`
		Topics              []string          `json:"topics"`
		Ownership           []OSOwnershipLink `json:"ownership"`
		ControllingEntities []string          `json:"controllingEntities,omitempty"`
		Predecessors        []string          `json:"predecessors,omitempty"`
		Datasets            []string          `json:"datasets,omitempty"`
	} `json:"properties"`
}

type OSMatchQueryProps struct {
	Name               []string `json:"name"`
	Country            []string `json:"country,omitempty"`
	Jurisdiction       []string `json:"jurisdiction,omitempty"`
	TaxNumber          []string `json:"taxNumber,omitempty"`
	RegistrationNumber []string `json:"registrationNumber,omitempty"`
	BirthDate          []string `json:"birthDate,omitempty"`
	Nationality        []string `json:"nationality,omitempty"`
	ImoNumber          []string `json:"imoNumber,omitempty"`
	SwiftBic           []string `json:"swiftBic,omitempty"`
	LeiCode            []string `json:"leiCode,omitempty"`
	VatCode            []string `json:"vatCode,omitempty"`
	InnCode            []string `json:"innCode,omitempty"`
	OgrnCode           []string `json:"ogrnCode,omitempty"`
}

type OSMatchRequest struct {
	Queries map[string]OSMatchQuery `json:"queries"`
}

type OSMatchResult struct {
	ID         string             `json:"id"`
	Caption    string             `json:"caption"`
	Schema     string             `json:"schema"`
	Score      float64            `json:"score"`
	Match      bool               `json:"match"`
	Datasets   []string           `json:"datasets"`
	Properties OSResultProperties `json:"properties"`
}

type OSResultProperties struct {
	Name         []string `json:"name"`
	Alias        []string `json:"alias"`
	PreviousName []string `json:"previousName,omitempty"`
	WeakAlias    []string `json:"weakAlias,omitempty"`
	Country      []string `json:"country"`
	Topics       []string `json:"topics"`
	Program      []string `json:"program"`
	Notes        []string `json:"notes"`
	EndDate      []string `json:"endDate,omitempty"`
	Status       []string `json:"status,omitempty"`
}

type OSQueryResponse struct {
	Results []OSMatchResult `json:"results"`
}

type OSMatchResponse struct {
	Responses map[string]OSQueryResponse `json:"responses"`
}

type OpenSanctionsClient struct {
	BaseURL                       string
	APIKey                        string
	HTTPClient                    *http.Client
	localWatchlists               *WatchlistSyncService
	openSanctionsAuthFailed       atomic.Bool
	openSanctionsCreditsExhausted atomic.Bool
}

const (
	EngineModeLive      = "LIVE_OPENSANCTIONS"
	EngineModeGovLists  = "LIVE_GOV_WATCHLISTS"
	EngineModeSimulator = "SIMULATOR"
	EngineModeAPIError  = "API_ERROR"
)

func (c *OpenSanctionsClient) SetLocalWatchlists(w *WatchlistSyncService) {
	c.localWatchlists = w
}

var countryNameToISO2 = map[string]string{
	"afghanistan":                      "AF",
	"albania":                          "AL",
	"algeria":                          "DZ",
	"andorra":                          "AD",
	"angola":                           "AO",
	"antigua and barbuda":              "AG",
	"argentina":                        "AR",
	"armenia":                          "AM",
	"australia":                        "AU",
	"austria":                          "AT",
	"azerbaijan":                       "AZ",
	"bahamas":                          "BS",
	"bahrain":                          "BH",
	"bangladesh":                       "BD",
	"barbados":                         "BB",
	"belarus":                          "BY",
	"belgium":                          "BE",
	"belize":                           "BZ",
	"benin":                            "BJ",
	"bhutan":                           "BT",
	"bolivia":                          "BO",
	"bosnia and herzegovina":           "BA",
	"botswana":                         "BW",
	"brazil":                           "BR",
	"brunei":                           "BN",
	"brunei darussalam":                "BN",
	"bulgaria":                         "BG",
	"burkina faso":                     "BF",
	"burundi":                          "BI",
	"cabo verde":                       "CV",
	"cape verde":                       "CV",
	"cambodia":                         "KH",
	"cameroon":                         "CM",
	"canada":                           "CA",
	"central african republic":         "CF",
	"chad":                             "TD",
	"chile":                            "CL",
	"china":                            "CN",
	"colombia":                         "CO",
	"comoros":                          "KM",
	"congo":                            "CG",
	"dr congo":                         "CD",
	"democratic republic of the congo": "CD",
	"republic of the congo":            "CG",
	"costa rica":                       "CR",
	"cote d'ivoire":                    "CI",
	"ivory coast":                      "CI",
	"croatia":                          "HR",
	"cuba":                             "CU",
	"cyprus":                           "CY",
	"czechia":                          "CZ",
	"czech republic":                   "CZ",
	"denmark":                          "DK",
	"djibouti":                         "DJ",
	"dominica":                         "DM",
	"dominican republic":               "DO",
	"ecuador":                          "EC",
	"egypt":                            "EG",
	"el salvador":                      "SV",
	"equatorial guinea":                "GQ",
	"eritrea":                          "ER",
	"estonia":                          "EE",
	"eswatini":                         "SZ",
	"swaziland":                        "SZ",
	"ethiopia":                         "ET",
	"fiji":                             "FJ",
	"finland":                          "FI",
	"france":                           "FR",
	"gabon":                            "GA",
	"gambia":                           "GM",
	"georgia":                          "GE",
	"germany":                          "DE",
	"ghana":                            "GH",
	"greece":                           "GR",
	"grenada":                          "GD",
	"guatemala":                        "GT",
	"guinea":                           "GN",
	"guinea-bissau":                    "GW",
	"guyana":                           "GY",
	"haiti":                            "HT",
	"honduras":                         "HN",
	"hong kong":                        "HK",
	"hungary":                          "HU",
	"iceland":                          "IS",
	"india":                            "IN",
	"indonesia":                        "ID",
	"iran":                             "IR",
	"iraq":                             "IQ",
	"ireland":                          "IE",
	"israel":                           "IL",
	"italy":                            "IT",
	"jamaica":                          "JM",
	"japan":                            "JP",
	"jordan":                           "JO",
	"kazakhstan":                       "KZ",
	"kenya":                            "KE",
	"kiribati":                         "KI",
	"korea":                            "KR",
	"south korea":                      "KR",
	"republic of korea":                "KR",
	"north korea":                      "KP",
	"kuwait":                           "KW",
	"kyrgyzstan":                       "KG",
	"laos":                             "LA",
	"latvia":                           "LV",
	"lebanon":                          "LB",
	"lesotho":                          "LS",
	"liberia":                          "LR",
	"libya":                            "LY",
	"liechtenstein":                    "LI",
	"lithuania":                        "LT",
	"luxembourg":                       "LU",
	"macao":                            "MO",
	"macau":                            "MO",
	"madagascar":                       "MG",
	"malawi":                           "MW",
	"malaysia":                         "MY",
	"maldives":                         "MV",
	"mali":                             "ML",
	"malta":                            "MT",
	"marshall islands":                 "MH",
	"mauritania":                       "MR",
	"mauritius":                        "MU",
	"mexico":                           "MX",
	"micronesia":                       "FM",
	"moldova":                          "MD",
	"monaco":                           "MC",
	"mongolia":                         "MN",
	"montenegro":                       "ME",
	"morocco":                          "MA",
	"mozambique":                       "MZ",
	"myanmar":                          "MM",
	"burma":                            "MM",
	"namibia":                          "NA",
	"nauru":                            "NR",
	"nepal":                            "NP",
	"netherlands":                      "NL",
	"new zealand":                      "NZ",
	"nicaragua":                        "NI",
	"niger":                            "NE",
	"nigeria":                          "NG",
	"north macedonia":                  "MK",
	"macedonia":                        "MK",
	"norway":                           "NO",
	"oman":                             "OM",
	"pakistan":                         "PK",
	"palau":                            "PW",
	"panama":                           "PA",
	"papua new guinea":                 "PG",
	"paraguay":                         "PY",
	"peru":                             "PE",
	"philippines":                      "PH",
	"poland":                           "PL",
	"portugal":                         "PT",
	"qatar":                            "QA",
	"romania":                          "RO",
	"russia":                           "RU",
	"russian federation":               "RU",
	"rwanda":                           "RW",
	"saint kitts and nevis":            "KN",
	"saint lucia":                      "LC",
	"saint vincent":                    "VC",
	"saint vincent and the grenadines": "VC",
	"samoa":                            "WS",
	"san marino":                       "SM",
	"sao tome and principe":            "ST",
	"são tomé and príncipe":            "ST",
	"saudi arabia":                     "SA",
	"ksa":                              "SA",
	"senegal":                          "SN",
	"serbia":                           "RS",
	"seychelles":                       "SC",
	"sierra leone":                     "SL",
	"singapore":                        "SG",
	"slovakia":                         "SK",
	"slovenia":                         "SI",
	"solomon islands":                  "SB",
	"somalia":                          "SO",
	"south africa":                     "ZA",
	"south sudan":                      "SS",
	"spain":                            "ES",
	"sri lanka":                        "LK",
	"sudan":                            "SD",
	"suriname":                         "SR",
	"sweden":                           "SE",
	"switzerland":                      "CH",
	"syria":                            "SY",
	"taiwan":                           "TW",
	"tajikistan":                       "TJ",
	"tanzania":                         "TZ",
	"thailand":                         "TH",
	"timor-leste":                      "TL",
	"togo":                             "TG",
	"tonga":                            "TO",
	"trinidad and tobago":              "TT",
	"tunisia":                          "TN",
	"turkey":                           "TR",
	"turkiye":                          "TR",
	"türkiye":                          "TR",
	"turkmenistan":                     "TM",
	"tuvalu":                           "TV",
	"uganda":                           "UG",
	"ukraine":                          "UA",
	"uae":                              "AE",
	"united arab emirates":             "AE",
	"united kingdom":                   "GB",
	"uk":                               "GB",
	"great britain":                    "GB",
	"united states":                    "US",
	"united states of america":         "US",
	"usa":                              "US",
	"uruguay":                          "UY",
	"uzbekistan":                       "UZ",
	"vanuatu":                          "VU",
	"vatican city":                     "VA",
	"venezuela":                        "VE",
	"vietnam":                          "VN",
	"viet nam":                         "VN",
	"yemen":                            "YE",
	"zambia":                           "ZM",
	"zimbabwe":                         "ZW",
}

func normalizeCountryISO2(country string) string {
	trimmed := strings.TrimSpace(country)
	if trimmed == "" {
		return ""
	}
	if len(trimmed) == 2 {
		return strings.ToUpper(trimmed)
	}
	if code, ok := countryNameToISO2[strings.ToLower(trimmed)]; ok {
		return code
	}
	return strings.ToUpper(trimmed)
}

func (c *OpenSanctionsClient) EngineMode() string {
	if os.Getenv("USE_SIMULATOR") == "true" {
		return EngineModeSimulator
	}
	if c.localWatchlists != nil && (c.APIKey == "" || c.openSanctionsAuthFailed.Load() || c.openSanctionsCreditsExhausted.Load()) {
		return EngineModeGovLists
	}
	return EngineModeLive
}

func NewOpenSanctionsClient() *OpenSanctionsClient {
	baseURL := os.Getenv("OPENSANCTIONS_API_URL")
	if baseURL == "" {
		baseURL = "https://api.opensanctions.org"
	}

	apiKey := os.Getenv("OPENSANCTIONS_API_KEY")

	return &OpenSanctionsClient{
		BaseURL: baseURL,
		APIKey:  apiKey,
		HTTPClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

func (c *OpenSanctionsClient) MatchEntity(name string, schema string, country string) ([]OSMatchResult, error) {
	results, _, err := c.MatchEntityWithMeta(name, schema, country)
	return results, err
}

func (c *OpenSanctionsClient) MatchEntityWithMeta(name string, schema string, country string) ([]OSMatchResult, string, error) {
	return c.MatchEntityWithIdentifiers(name, schema, country, "", "")
}

func simulatorMatchResult(name string, schema string, country string) []OSMatchResult {
	if strings.Contains(strings.ToLower(name), "sanction") || strings.Contains(strings.ToLower(name), "terror") {
		return []OSMatchResult{
			{
				ID:       "mock-123",
				Caption:  name,
				Schema:   schema,
				Score:    0.95,
				Match:    true,
				Datasets: []string{"us_ofac_sdn"},
				Properties: OSResultProperties{
					Name:    []string{name},
					Topics:  []string{"sanction"},
					Country: []string{normalizeCountryISO2(country)},
				},
			},
		}
	}
	return []OSMatchResult{}
}

// GetWatchlistHealth returns per-source local government watchlist sync status and staleness.
func (c *OpenSanctionsClient) GetWatchlistHealth() WatchlistHealth {
	if c == nil || c.localWatchlists == nil {
		return WatchlistHealth{IsStale: true, StaleSources: []string{"Watchlists Not Initialized"}}
	}
	return c.localWatchlists.GetSourceHealth()
}

func (c *OpenSanctionsClient) queryLocalWatchlistsWithIDs(name string, schema string, country string, taxNumber string, registrationNumber string, exactIMO string, exactSWIFT string, fallbackReason error) ([]OSMatchResult, string, error) {
	if c.localWatchlists != nil {
		res, localErr := c.localWatchlists.SearchWatchlistsWithExactIDs(name, schema, country, taxNumber, registrationNumber, exactIMO, exactSWIFT)
		if localErr == nil {
			return res, EngineModeGovLists, nil
		}
		if fallbackReason != nil {
			return nil, EngineModeAPIError, fmt.Errorf("%v (local gov fallback also failed: %w)", fallbackReason, localErr)
		}
		return nil, EngineModeAPIError, fmt.Errorf("local gov watchlists search failed: %w", localErr)
	}
	if fallbackReason != nil {
		return nil, EngineModeAPIError, fallbackReason
	}
	return nil, EngineModeAPIError, fmt.Errorf("local gov watchlists not initialized")
}

func (c *OpenSanctionsClient) queryLocalWatchlists(name string, schema string, country string, taxNumber string, registrationNumber string, fallbackReason error) ([]OSMatchResult, string, error) {
	return c.queryLocalWatchlistsWithIDs(name, schema, country, taxNumber, registrationNumber, "", "", fallbackReason)
}

// MatchEntityLocalOnlyWithIDs screens against local gov watchlists using exact IMO / SWIFT-BIC
// matching across ALL schemas plus fuzzy name/tax/reg matching.
func (c *OpenSanctionsClient) MatchEntityLocalOnlyWithIDs(name string, schema string, country string, taxNumber string, registrationNumber string, exactIMO string, exactSWIFT string) ([]OSMatchResult, string, error) {
	if os.Getenv("USE_SIMULATOR") == "true" {
		return simulatorMatchResult(name, schema, country), EngineModeSimulator, nil
	}
	return c.queryLocalWatchlistsWithIDs(name, schema, country, taxNumber, registrationNumber, exactIMO, exactSWIFT, nil)
}

// MatchEntityLocalOnly screens exclusively against local synced official government watchlists
// (OFAC, UK FCDO, EU FSF, UN SC) with zero external OpenSanctions API credit usage.
func (c *OpenSanctionsClient) MatchEntityLocalOnly(name string, schema string, country string, taxNumber string, registrationNumber string) ([]OSMatchResult, string, error) {
	return c.MatchEntityLocalOnlyWithIDs(name, schema, country, taxNumber, registrationNumber, "", "")
}

func populateCorpIDQueryProps(props *OSMatchQueryProps, taxNumber, registrationNumber string) {
	classify := func(raw string) {
		tok := normalizeIDToken(raw)
		if tok == "" {
			return
		}
		switch {
		case isValidSWIFTCode(tok):
			props.SwiftBic = append(props.SwiftBic, tok)
		case len(tok) == 20 && tok[18] >= '0' && tok[18] <= '9' && tok[19] >= '0' && tok[19] <= '9':
			props.LeiCode = append(props.LeiCode, tok)
		case isAllDigits(tok) && (len(tok) == 10 || len(tok) == 12):
			props.InnCode = append(props.InnCode, tok)
		case isAllDigits(tok) && (len(tok) == 13 || len(tok) == 15):
			props.OgrnCode = append(props.OgrnCode, tok)
		case len(tok) >= 8 && len(tok) <= 15 && tok[0] >= 'A' && tok[0] <= 'Z' && tok[1] >= 'A' && tok[1] <= 'Z':
			props.VatCode = append(props.VatCode, tok)
		}
	}
	if tn := strings.TrimSpace(taxNumber); tn != "" {
		props.TaxNumber = []string{tn}
		classify(tn)
	}
	if rn := strings.TrimSpace(registrationNumber); rn != "" {
		props.RegistrationNumber = []string{rn}
		classify(rn)
	}
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func filterExpiredOSMatches(results []OSMatchResult, now time.Time) []OSMatchResult {
	if len(results) == 0 {
		return results
	}
	today := now.UTC().Format("2006-01-02")
	out := make([]OSMatchResult, 0, len(results))
	for _, r := range results {
		expired := false
		for _, st := range r.Properties.Status {
			low := strings.ToLower(strings.TrimSpace(st))
			if low == "expired" || low == "delisted" || low == "inactive" {
				expired = true
				break
			}
		}
		if !expired && len(r.Properties.EndDate) > 0 {
			allPast := true
			for _, ed := range r.Properties.EndDate {
				d := strings.TrimSpace(ed)
				if len(d) >= 10 {
					d = d[:10]
				}
				switch {
				case d == "":
					allPast = false
				case len(d) == 4 && d >= today[:4]:
					allPast = false
				case len(d) == 7 && d >= today[:7]:
					allPast = false
				case len(d) >= 10 && d >= today:
					allPast = false
				}
				if !allPast {
					break
				}
			}
			if allPast {
				expired = true
			}
		}
		if !expired {
			out = append(out, r)
		}
	}
	return out
}

func (c *OpenSanctionsClient) MatchEntityWithIdentifiers(name string, schema string, country string, taxNumber string, registrationNumber string) ([]OSMatchResult, string, error) {
	if os.Getenv("USE_SIMULATOR") == "true" {
		return simulatorMatchResult(name, schema, country), EngineModeSimulator, nil
	}

	if c.openSanctionsCreditsExhausted.Load() {
		return c.queryLocalWatchlists(name, schema, country, taxNumber, registrationNumber, fmt.Errorf("opensanctions credits exhausted (HTTP 402 cached)"))
	}

	if (c.APIKey == "" || c.openSanctionsAuthFailed.Load()) && strings.Contains(c.BaseURL, "api.opensanctions.org") {
		return c.queryLocalWatchlists(name, schema, country, taxNumber, registrationNumber, fmt.Errorf("OPENSANCTIONS_API_KEY is missing or unauthorized for live OpenSanctions screening"))
	}

	url := fmt.Sprintf("%s/match/sanctions?algorithm=logic-v2&threshold=0.65", c.BaseURL)

	props := OSMatchQueryProps{
		Name: []string{name},
	}
	if iso := normalizeCountryISO2(country); iso != "" {
		props.Country = []string{iso}
	}
	if schema == "Company" || schema == "Organization" || schema == "LegalEntity" {
		populateCorpIDQueryProps(&props, taxNumber, registrationNumber)
	}

	reqBody := OSMatchRequest{
		Queries: map[string]OSMatchQuery{
			"q1": {
				Schema:     schema,
				Properties: props,
			},
		},
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, EngineModeAPIError, fmt.Errorf("failed to marshal match request: %w", err)
	}

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, EngineModeAPIError, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", fmt.Sprintf("ApiKey %s", c.APIKey))
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return c.queryLocalWatchlists(name, schema, country, taxNumber, registrationNumber, fmt.Errorf("http request failed: %w", err))
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		if resp.StatusCode == 401 || resp.StatusCode == 403 {
			c.openSanctionsAuthFailed.Store(true)
		} else if resp.StatusCode == 402 {
			c.openSanctionsCreditsExhausted.Store(true)
		}
		return c.queryLocalWatchlists(name, schema, country, taxNumber, registrationNumber, fmt.Errorf("opensanctions API returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(bodyBytes))))
	}

	var matchResp OSMatchResponse
	if err := json.NewDecoder(resp.Body).Decode(&matchResp); err != nil {
		return c.queryLocalWatchlists(name, schema, country, taxNumber, registrationNumber, fmt.Errorf("failed to decode response: %w", err))
	}

	queryResp, ok := matchResp.Responses["q1"]
	if !ok {
		return []OSMatchResult{}, EngineModeLive, nil
	}

	return filterExpiredOSMatches(queryResp.Results, time.Now()), EngineModeLive, nil
}

func (c *OpenSanctionsClient) IsHealthy() bool {
	if c.localWatchlists != nil && c.localWatchlists.EntryCount() > 0 {
		return true
	}
	client := &http.Client{
		Timeout: 5 * time.Second,
	}

	for _, path := range []string{"/healthz", "/health"} {
		resp, err := client.Get(fmt.Sprintf("%s%s", c.BaseURL, path))
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				return true
			}
		}
	}
	return false
}

func (c *OpenSanctionsClient) GetEntity(entityID string) (*OSEntityResponse, error) {
	if c.openSanctionsAuthFailed.Load() || c.openSanctionsCreditsExhausted.Load() {
		return nil, nil
	}
	url := fmt.Sprintf("%s/entities/%s?nested=true", c.BaseURL, entityID)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	if c.APIKey != "" {
		req.Header.Set("Authorization", fmt.Sprintf("ApiKey %s", c.APIKey))
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == 404 {
		return nil, nil // Entity not found
	}
	if resp.StatusCode != 200 {
		if resp.StatusCode == 401 || resp.StatusCode == 403 {
			c.openSanctionsAuthFailed.Store(true)
		} else if resp.StatusCode == 402 {
			c.openSanctionsCreditsExhausted.Store(true)
		}
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("opensanctions API returned status %d: %s", resp.StatusCode, string(bodyBytes))
	}

	var entity OSEntityResponse
	if err := json.NewDecoder(resp.Body).Decode(&entity); err != nil {
		return nil, fmt.Errorf("failed to decode entity response: %w", err)
	}

	return &entity, nil
}
