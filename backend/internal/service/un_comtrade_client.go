package service

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const defaultUNComtradeBaseURL = "https://comtradeapi.un.org/data/v1/get/C/A/HS"

// UNComtradeClient fetches official bilateral & global HS6 import statistics from
// the UN Comtrade v1 API using UN_COMTRADE_API_KEY.
type UNComtradeClient struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

func NewUNComtradeClient(baseURL, apiKey string, client *http.Client) *UNComtradeClient {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultUNComtradeBaseURL
	}
	if strings.TrimSpace(apiKey) == "" {
		apiKey = strings.TrimSpace(os.Getenv("UN_COMTRADE_API_KEY"))
	}
	if client == nil {
		client = &http.Client{Timeout: 6 * time.Second}
	}
	return &UNComtradeClient{
		baseURL:    strings.TrimRight(baseURL, "/"),
		apiKey:     apiKey,
		httpClient: client,
	}
}

func (c *UNComtradeClient) Configured() bool {
	return c != nil && strings.TrimSpace(c.apiKey) != ""
}

type comtradeResponse struct {
	Count int           `json:"count"`
	Data  []comtradeRow `json:"data"`
}

type comtradeRow struct {
	Period       string  `json:"period"`
	RefYear      int     `json:"refYear"`
	ReporterCode int     `json:"reporterCode"`
	PartnerCode  int     `json:"partnerCode"`
	PrimaryValue float64 `json:"primaryValue"`
	CIFValue     float64 `json:"cifvalue"`
}

// toComtradeM49 maps the 3 verified ISO-3166 numeric codes that differ in UN Comtrade's
// Reporters.json reference table (France 250→251, Switzerland 756→757, Norway 578→579).
func toComtradeM49(code string) string {
	switch strings.TrimSpace(code) {
	case "250":
		return "251"
	case "756":
		return "757"
	case "578":
		return "579"
	default:
		return strings.TrimSpace(code)
	}
}

// FetchMarketIntelligence queries official UN Comtrade annual HS6 imports for the
// destination country (World partner 0 + exporter origin M49 code) over the last 4 years.
// Returns (nil, false) cleanly when key is unset, rate-limited, or data is missing.
func (c *UNComtradeClient) FetchMarketIntelligence(originInput, destInput, hsCode string) (*MarketIntelligence, bool) {
	if !c.Configured() {
		return nil, false
	}
	destM49, err := ToWITSCode(destInput)
	if err != nil || destM49 == "" {
		if d2 := resolveTariffISO2(destInput); d2 != "" {
			destM49, err = ToWITSCode(d2)
		}
		if err != nil || destM49 == "" {
			return nil, false
		}
	}
	destM49 = toComtradeM49(destM49)
	originM49, oErr := ToWITSCode(originInput)
	if oErr != nil || originM49 == "" {
		if o2 := resolveTariffISO2(originInput); o2 != "" {
			originM49, oErr = ToWITSCode(o2)
		}
	}
	if oErr == nil && originM49 != "" {
		originM49 = toComtradeM49(originM49)
	}
	hs6 := nonDigitFTARegex.ReplaceAllString(strings.TrimSpace(hsCode), "")
	if len(hs6) > 6 {
		hs6 = hs6[:6]
	}
	if len(hs6) < 4 {
		return nil, false
	}

	curYear := time.Now().Year()
	periods := fmt.Sprintf("%d,%d,%d,%d", curYear-4, curYear-3, curYear-2, curYear-1)
	partners := "0"
	originInt := -1
	if oErr == nil && originM49 != "" && originM49 != "000" {
		if parsed, pErr := strconv.Atoi(strings.TrimLeft(originM49, "0")); pErr == nil && parsed > 0 {
			partners = fmt.Sprintf("0,%d", parsed)
			originInt = parsed
		}
	}
	destTrim := strings.TrimLeft(destM49, "0")
	if destTrim == "" {
		return nil, false
	}

	endpoint := fmt.Sprintf(
		"%s?reporterCode=%s&partnerCode=%s&partner2Code=0&motCode=0&customsCode=C00&cmdCode=%s&flowCode=M&period=%s",
		c.baseURL, destTrim, partners, hs6, periods,
	)

	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, false
	}
	req.Header.Set("Ocp-Apim-Subscription-Key", c.apiKey)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		log.Printf("[UNComtrade] request failed for %s->%s/%s: %v", originInput, destInput, hs6, err)
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		log.Printf("[UNComtrade] HTTP %d for %s->%s/%s", resp.StatusCode, originInput, destInput, hs6)
		return nil, false
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, false
	}
	var payload comtradeResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, false
	}
	return parseComtradeMarketIntel(payload.Data, originInt)
}

func parseComtradeMarketIntel(rows []comtradeRow, originCode int) (*MarketIntelligence, bool) {
	worldByYear := make(map[int]float64)
	originByYear := make(map[int]float64)

	for _, r := range rows {
		yr := r.RefYear
		if yr == 0 && r.Period != "" {
			yr, _ = strconv.Atoi(strings.TrimSpace(r.Period))
		}
		if yr < 2000 {
			continue
		}
		val := r.PrimaryValue
		if val <= 0 {
			val = r.CIFValue
		}
		if val <= 0 {
			continue
		}
		if r.PartnerCode == 0 {
			if val > worldByYear[yr] {
				worldByYear[yr] = val
			}
		} else if originCode > 0 && r.PartnerCode == originCode {
			if val > originByYear[yr] {
				originByYear[yr] = val
			}
		}
	}

	if len(worldByYear) == 0 {
		return nil, false
	}
	years := make([]int, 0, len(worldByYear))
	for y := range worldByYear {
		years = append(years, y)
	}
	sort.Ints(years)
	latestYear := years[len(years)-1]
	totalUSD := worldByYear[latestYear]

	var sharePct float64
	if originCode > 0 && totalUSD > 0 {
		if ov, ok := originByYear[latestYear]; ok && ov > 0 && ov <= totalUSD {
			sharePct = math.Round((ov/totalUSD)*1000) / 10
		}
	}

	var yoyPct float64
	if len(years) >= 2 && years[len(years)-1]-years[len(years)-2] == 1 {
		prevYear := years[len(years)-2]
		prevVal := worldByYear[prevYear]
		if prevVal > 0 {
			yoyPct = math.Round(((totalUSD-prevVal)/prevVal)*1000) / 10
		}
	}

	label := fmt.Sprintf("Stable Market (UN Comtrade %d)", latestYear)
	switch {
	case yoyPct >= 10:
		label = fmt.Sprintf("High Growth Market (UN Comtrade %d)", latestYear)
	case yoyPct >= 3:
		label = fmt.Sprintf("Growing Market (UN Comtrade %d)", latestYear)
	case yoyPct <= -3:
		label = fmt.Sprintf("Contracting Market (UN Comtrade %d)", latestYear)
	}

	return &MarketIntelligence{
		TotalImportsUSD:      math.Round(totalUSD),
		OriginMarketSharePct: sharePct,
		YoYGrowthPct:         yoyPct,
		OpportunityLabel:     label,
		Source:               "un_comtrade_live",
		DataYear:             latestYear,
	}, true
}
