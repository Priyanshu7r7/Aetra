package service

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const defaultSimplyDutyBaseURL = "https://www.api.simplyduty.com/api"

// simplyDutyProvider queries the SimplyDuty REST API using a SINGLE configured
// SIMPLYDUTY_API_KEY from backend/.env. It sits strictly BEHIND free official live
// national APIs (UK HMRC, USITC HTS, Canada CBSA, EU TARIC local DB) so paid/limited
// credits are never spent on corridors already covered by authoritative government feeds.
type simplyDutyProvider struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client

	mu           sync.Mutex
	backoffUntil time.Time
	warned       bool
}

func newSimplyDutyProvider(baseURL, apiKey string, client *http.Client) *simplyDutyProvider {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultSimplyDutyBaseURL
	}
	if strings.TrimSpace(apiKey) == "" {
		apiKey = strings.TrimSpace(os.Getenv("SIMPLYDUTY_API_KEY"))
	}
	if client == nil {
		client = &http.Client{Timeout: 6 * time.Second}
	}
	return &simplyDutyProvider{
		baseURL:    strings.TrimRight(baseURL, "/"),
		apiKey:     apiKey,
		httpClient: client,
	}
}

func (p *simplyDutyProvider) Configured() bool {
	return p != nil && strings.TrimSpace(p.apiKey) != ""
}

type simplyDutyGetDutyReq struct {
	HSCode                 string `json:"HSCode"`
	OriginCountryCode      string `json:"OriginCountryCode"`
	DestinationCountryCode string `json:"DestinationCountryCode"`
}

type simplyDutyNestedDuty struct {
	DutyRate   any    `json:"DutyRate"`
	DutyType   string `json:"DutyType"`
	DutyHSCode any    `json:"DutyHSCode"`
}

type simplyDutyGetDutyResp struct {
	// Live /api/duty/getduty schema wraps values under "duty" with string DutyRate.
	HSCode string                `json:"HSCode"`
	Duty   *simplyDutyNestedDuty `json:"duty"`

	// Flat Calculation-style schema fallback (numeric or string values).
	DutyRate    any      `json:"DutyRate"`
	VatRate     any      `json:"VatRate"`
	DutyMinimis *float64 `json:"DutyMinimis"`
	VatMinimis  *float64 `json:"VatMinimis"`
	HsCode      any      `json:"HsCode"`
	DutyType    string   `json:"DutyType"`
}

func parseFlexibleFloat(v any) (*float64, bool) {
	if v == nil {
		return nil, false
	}
	switch t := v.(type) {
	case float64:
		if t >= 0 {
			return &t, true
		}
	case json.Number:
		if f, err := t.Float64(); err == nil && f >= 0 {
			return &f, true
		}
	case string:
		s := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(t), "%"))
		if s == "" {
			return nil, false
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil && f >= 0 {
			return &f, true
		}
	}
	return nil, false
}

func formatSimplyDutyHS(digits string) string {
	d := reNonDigits.ReplaceAllString(strings.TrimSpace(digits), "")
	if len(d) >= 6 {
		return d[0:4] + "." + d[4:6]
	}
	return d
}

func makeRequestID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return fmt.Sprintf("%s-%s-%s-%s-%s", h[0:8], h[8:12], h[12:16], h[16:20], h[20:32])
}

func (p *simplyDutyProvider) tripBackoff(d time.Duration, reason string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.backoffUntil = time.Now().Add(d)
	if !p.warned {
		p.warned = true
		log.Printf("[SimplyDuty] soft-disabled for %v: %s", d, reason)
	}
}

// Lookup calls POST /api/duty/getduty using standard ISO-2 codes (verified live: GB, US, IN, AE, JP, AU, CA, DE).
// On 401/403/429 (invalid key or daily allowance exhausted), it enters a 30m cooldown so requests never stall.
func (p *simplyDutyProvider) Lookup(originISO2, destISO2, hsDigits string) (TariffQuote, bool) {
	if !p.Configured() || len(hsDigits) < 6 {
		return TariffQuote{}, false
	}
	p.mu.Lock()
	if time.Now().Before(p.backoffUntil) {
		p.mu.Unlock()
		return TariffQuote{}, false
	}
	p.mu.Unlock()

	origin := strings.ToUpper(strings.TrimSpace(originISO2))
	dest := strings.ToUpper(strings.TrimSpace(destISO2))
	if origin == "UK" {
		origin = "GB"
	}
	if dest == "UK" {
		dest = "GB"
	}
	if origin == "" || dest == "" {
		return TariffQuote{}, false
	}

	payload := simplyDutyGetDutyReq{
		HSCode:                 formatSimplyDutyHS(hsDigits),
		OriginCountryCode:      origin,
		DestinationCountryCode: dest,
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return TariffQuote{}, false
	}

	endpoint := p.baseURL + "/duty/getduty"
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return TariffQuote{}, false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("x-api-key", p.apiKey)
	req.Header.Set("x-request-id", makeRequestID())

	resp, err := p.httpClient.Do(req)
	if err != nil {
		p.tripBackoff(2*time.Minute, fmt.Sprintf("request error: %v", err))
		return TariffQuote{}, false
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		p.tripBackoff(30*time.Minute, fmt.Sprintf("HTTP %d (check SIMPLYDUTY_API_KEY or daily allowance)", resp.StatusCode))
		return TariffQuote{}, false
	}
	if resp.StatusCode != http.StatusOK {
		log.Printf("[SimplyDuty] HTTP %d for %s->%s/%s", resp.StatusCode, origin, dest, hsDigits)
		return TariffQuote{}, false
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return TariffQuote{}, false
	}
	return parseSimplyDutyResp(raw)
}

func parseSimplyDutyResp(raw []byte) (TariffQuote, bool) {
	var d simplyDutyGetDutyResp
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&d); err != nil {
		return TariffQuote{}, false
	}

	var dutyRate *float64
	dutyType := strings.TrimSpace(d.DutyType)
	hsRaw := d.HsCode
	if hsRaw == nil && strings.TrimSpace(d.HSCode) != "" {
		hsRaw = strings.TrimSpace(d.HSCode)
	}

	if d.Duty != nil {
		if r, ok := parseFlexibleFloat(d.Duty.DutyRate); ok {
			dutyRate = r
		}
		if dt := strings.TrimSpace(d.Duty.DutyType); dt != "" {
			dutyType = dt
		}
		if d.Duty.DutyHSCode != nil {
			hsRaw = d.Duty.DutyHSCode
		}
	}
	if dutyRate == nil {
		if r, ok := parseFlexibleFloat(d.DutyRate); ok {
			dutyRate = r
		}
	}
	vatRate, _ := parseFlexibleFloat(d.VatRate)

	if dutyRate == nil && vatRate == nil {
		return TariffQuote{}, false
	}

	q := TariffQuote{
		Source:        TariffSourceUnavail,
		FTARateSource: TariffSourceUnavail,
		SourceLabel:   "SimplyDuty API",
		DataYear:      time.Now().Year(),
		DutyKind:      DutyKindUnknown,
	}

	if hsRaw != nil {
		hsStr := strings.TrimSpace(fmt.Sprint(hsRaw))
		if hsStr != "" && hsStr != "<nil>" {
			q.NationalCode = hsStr
		}
	}

	if dutyRate != nil {
		v := *dutyRate
		q.MFNRate = &v
		q.Source = TariffSourceSimplyDuty
		if v == 0 {
			q.DutyKind = DutyKindFree
			q.RawMFNText = "Free"
		} else {
			q.DutyKind = DutyKindAdValorem
			q.RawMFNText = formatPercentRaw(v)
		}
	}

	if vatRate != nil {
		vv := *vatRate
		q.VATRate = &vv
		q.VATSource = TariffSourceSimplyDuty
	}

	if dutyType != "" {
		q.Footnotes = appendUniqueStr(q.Footnotes, "SimplyDuty rate basis: "+dutyType+" — verify current customs notification before binding DDP quotes.", 8)
	} else {
		q.Footnotes = appendUniqueStr(q.Footnotes, "Duty & VAT/GST returned by SimplyDuty API (commercial estimate) — confirm with your customs broker before binding DDP quotes.", 8)
	}
	if d.DutyMinimis != nil && *d.DutyMinimis > 0 {
		q.Footnotes = appendUniqueStr(q.Footnotes, fmt.Sprintf("Duty de minimis threshold: %.0f (destination currency).", *d.DutyMinimis), 8)
	}
	if d.VatMinimis != nil && *d.VatMinimis > 0 {
		q.Footnotes = appendUniqueStr(q.Footnotes, fmt.Sprintf("VAT/GST de minimis threshold: %.0f (destination currency).", *d.VatMinimis), 8)
	}
	return q, true
}
