package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"exim-backend/internal/compliance"
	"exim-backend/internal/models"

	"gorm.io/gorm"
)

var nonDigitFTARegex = regexp.MustCompile(`[^0-9]`)

type ftaMemCacheEntry struct {
	result    *TradeIntelligenceResult
	fetchedAt time.Time
	expiresAt time.Time
}

type inflightFTACall struct {
	wg     sync.WaitGroup
	result *TradeIntelligenceResult
	err    error
}

// FtaService orchestrates the Hybrid Trade Intelligence engine.
// It runs official national/WITS/WTO tariff lookups, WTO QR (import + export),
// WTO ePing SPS/TBT notices, UN Comtrade market stats, and a single fast JSON
// Gemini enrichment call in parallel, protected by memory/DB caching and single-flight coalescing.
type FtaService struct {
	db        *gorm.DB
	gemini    *GeminiService
	waterfall *TariffWaterfall
	comtrade  *UNComtradeClient
	wtoAPI    *WTOAPIClient
	eping     *AdvisoryEPingService
	cacheMu   sync.RWMutex
	memCache  map[string]ftaMemCacheEntry
	flightMu  sync.Mutex
	inflight  map[string]*inflightFTACall
}

func NewFtaService(db *gorm.DB, gemini *GeminiService) *FtaService {
	wtoAPI := NewWTOAPIClient("", "", "", nil)
	wf := newDefaultTariffWaterfall()
	wf.wto = wtoAPI
	wf.eu = newEUTaricDBProvider(db)
	var eping *AdvisoryEPingService
	if db != nil {
		eping = SharedAdvisoryEPingService(db)
	}
	return &FtaService{
		db:        db,
		gemini:    gemini,
		waterfall: wf,
		comtrade:  NewUNComtradeClient("", "", nil),
		wtoAPI:    wtoAPI,
		eping:     eping,
		memCache:  make(map[string]ftaMemCacheEntry, 64),
		inflight:  make(map[string]*inflightFTACall),
	}
}

// TradeIntelligenceRequest is the POST body from the frontend.
type TradeIntelligenceRequest struct {
	Ctx           context.Context `json:"-"`
	OriginISO     string          `json:"origin_iso"`     // ISO-3 code of exporting country, e.g., "IND"
	DestISO       string          `json:"dest_iso"`       // ISO-3 code of importing country, e.g., "GBR"
	HSCode        string          `json:"hs_code"`        // 6-digit HS product code, e.g., "610910"
	ShipmentValue float64         `json:"shipment_value"` // Invoice value in the given currency
	Currency      string          `json:"currency"`       // e.g., "USD", "GBP"
	ForceRefresh  bool            `json:"force_refresh,omitempty"`
}

// FTADetail holds qualitative FTA data (from Gemini)
// and quantitative tariff data (from official national APIs or World Bank WITS).
type FTADetail struct {
	Name             string            `json:"name"`                        // e.g., "India-UK Trade Agreement"
	Certificate      string            `json:"certificate"`                 // e.g., "Form AI"
	IssuingAuthority string            `json:"issuing_authority"`           // e.g., "Export Inspection Council"
	MFNRate          float64           `json:"mfn_rate"`                    // Standard ad valorem duty rate (%)
	FTARate          float64           `json:"fta_rate"`                    // Preferential ad valorem duty rate (%)
	VATRate          *float64          `json:"vat_rate,omitempty"`          // Destination VAT/GST (%) from SimplyDuty or standard headline table
	VATSource        string            `json:"vat_source,omitempty"`        // "simplyduty_api" | "standard_reference" | ""
	VATName          string            `json:"vat_name,omitempty"`          // e.g., "VAT", "GST", "IGST", "Sales Tax (No Federal VAT)"
	VATNote          string            `json:"vat_note,omitempty"`          // Advisory reduced-rate/exemption warning
	VATYear          int               `json:"vat_year,omitempty"`          // Reference table review year
	DutySaved        float64           `json:"duty_saved"`                  // Calculated savings in shipment currency
	Currency         string            `json:"currency"`                    // Currency of the duty_saved figure
	HasBenefit       bool              `json:"has_benefit"`                 // true only if verified ad valorem FTA < MFN
	RateSource       string            `json:"rate_source,omitempty"`       // "uk_hmrc_live" | "us_itc_live" | "wits_live" | "estimated_fallback" | "unavailable"
	FTARateSource    string            `json:"fta_rate_source,omitempty"`   // "uk_hmrc_live" | "us_itc_live" | "wits_live" | "unavailable"
	SourceLabel      string            `json:"source_label,omitempty"`      // e.g., "Official Live · UK HMRC"
	NationalHSCode   string            `json:"national_hs_code,omitempty"`  // e.g., "1006.30.21.10" or "1006.30.90"
	RawMFNText       string            `json:"raw_mfn_text,omitempty"`      // e.g., "1.4¢/kg" or "£121.00 / 1,000 kg"
	RawFTAText       string            `json:"raw_fta_text,omitempty"`      // e.g., "Free" or "5% + £2/100kg"
	DutyKind         string            `json:"duty_kind,omitempty"`         // "ad_valorem" | "free" | "specific" | "compound" | "unknown"
	FTADutyKind      string            `json:"fta_duty_kind,omitempty"`     // "ad_valorem" | "free" | "specific" | "compound" | "unknown"
	ProgramMatched   string            `json:"program_matched,omitempty"`   // e.g., "US-Australia FTA" or "Developing Countries Trading Scheme"
	TariffFootnotes  []string          `json:"tariff_footnotes,omitempty"`  // Chapter 99, UK controls, EU TARIC note, multi-line warning
	HSCandidates     []TariffCandidate `json:"hs_candidates,omitempty"`     // Selectable 8/10-digit official sub-lines
}

// NTMAlert is a single Non-Tariff Measure warning with explicit provenance metadata.
type NTMAlert struct {
	Code        string `json:"code"`                   // UNCTAD/WTO code, e.g., "WTO-QR P31" or "A31"
	Type        string `json:"type"`                   // Category name
	Description string `json:"description"`            // Human-readable explanation
	Severity    string `json:"severity"`               // "high", "medium", "low"
	Source      string `json:"source,omitempty"`       // "wto_qr" | "wto_eping" | "ai_advisory"
	OfficialURL string `json:"official_url,omitempty"` // Verified link to official WTO document/notice
	PublishedAt string `json:"published_at,omitempty"` // In-force or notification date
	Flow        string `json:"flow,omitempty"`         // "import" | "export"
	MatchLevel  string `json:"match_level,omitempty"`  // "hs6" | "hs4"
	Symbol      string `json:"symbol,omitempty"`       // WTO symbol e.g. G/MA/QR/N/IND/3
}

// TradeIntelExternalLinks holds verified official government/intergovernmental portal links.
type TradeIntelExternalLinks struct {
	ITCRooURL           string `json:"itc_roo_url,omitempty"`
	EUAccess2MarketsURL string `json:"eu_access2markets_url,omitempty"`
}

// MarketIntelligence holds UN Comtrade live stats (or Gemini estimate fallback) for the trade lane.
type MarketIntelligence struct {
	TotalImportsUSD      float64 `json:"total_imports_usd"`       // Total market size
	OriginMarketSharePct float64 `json:"origin_market_share_pct"` // Exporter's current market share
	YoYGrowthPct         float64 `json:"yoy_growth_pct"`          // Year-over-year growth
	OpportunityLabel     string  `json:"opportunity_label"`       // Label derived from live data or AI
	Source               string  `json:"source,omitempty"`        // "un_comtrade_live" | "ai_estimate"
	DataYear             int     `json:"data_year,omitempty"`     // Latest UN Comtrade calendar year
}

// TradeIntelligenceResult is the unified 3-in-1 API response.
type TradeIntelligenceResult struct {
	FTA              *FTADetail                       `json:"fta"`
	NTMAlerts        []NTMAlert                       `json:"ntm_alerts"`
	MarketIntel      *MarketIntelligence              `json:"market_intelligence"`
	RemedyAdvisories []compliance.TradeRemedyAdvisory `json:"remedy_advisories,omitempty"`
	Links            *TradeIntelExternalLinks         `json:"links,omitempty"`
	DataYear         int                              `json:"data_year"`             // Most recent tariff data year
	Disclaimer       string                           `json:"disclaimer"`            // Data attribution notice
	FromCache        bool                             `json:"from_cache,omitempty"`  // true when served from memory/DB cache
	FetchedAt        *time.Time                       `json:"fetched_at,omitempty"`  // when data was originally fetched
	ExpiresAt        *time.Time                       `json:"expires_at,omitempty"`  // cache expiration timestamp
}

// TradeIntelligenceCacheResponse is returned by the read-only GET /api/trade-intelligence endpoint.
type TradeIntelligenceCacheResponse struct {
	Found     bool                     `json:"found"`
	Data      *TradeIntelligenceResult `json:"data,omitempty"`
	FetchedAt *time.Time               `json:"fetched_at,omitempty"`
	ExpiresAt *time.Time               `json:"expires_at,omitempty"`
}

func normalizeTradeIntelKey(originISO, destISO, hsCode string) (string, string, string, string) {
	origin := strings.ToUpper(strings.TrimSpace(originISO))
	dest := strings.ToUpper(strings.TrimSpace(destISO))
	hs := nonDigitFTARegex.ReplaceAllString(strings.TrimSpace(hsCode), "")
	if hs == "" {
		hs = strings.ToUpper(strings.TrimSpace(hsCode))
	}
	return origin, dest, hs, fmt.Sprintf("trade_intel:v9:%s:%s:%s", origin, dest, hs)
}

func buildTradeIntelExternalLinks(originISO, destISO, hsCode string) *TradeIntelExternalLinks {
	destISO2 := resolveTariffISO2(destISO)
	originISO2 := resolveTariffISO2(originISO)
	hsClean := nonDigitFTARegex.ReplaceAllString(strings.TrimSpace(hsCode), "")
	if len(hsClean) > 6 {
		hsClean = hsClean[:6]
	}

	links := &TradeIntelExternalLinks{}
	// ITC Rules of Origin Facilitator uses reporter/partner UN M49 trade codes (IND=699, USA=842)
	if destISO2 != "" && originISO2 != "" && len(hsClean) >= 4 {
		destM49, dErr := ToWITSCode(destISO2)
		origM49, oErr := ToWITSCode(originISO2)
		if dErr == nil && oErr == nil && destM49 != "" && origM49 != "" && destM49 != "000" && origM49 != "000" {
			links.ITCRooURL = fmt.Sprintf(
				"https://findrulesoforigin.org/en/home/compare?reporter=%s&partner=%s&product=%s",
				destM49, origM49, hsClean,
			)
		}
	}
	if isEU27ISO2(destISO2) {
		links.EUAccess2MarketsURL = "https://trade.ec.europa.eu/access-to-markets/en/home"
	}
	if links.ITCRooURL == "" && links.EUAccess2MarketsURL == "" {
		return nil
	}
	return links
}

func mapEPingAdvisoriesToNTMAlerts(advisories []compliance.ComplianceAdvisory) []NTMAlert {
	if len(advisories) == 0 {
		return nil
	}
	out := make([]NTMAlert, 0, 3)
	for _, adv := range advisories {
		title := strings.TrimSpace(adv.Title)
		summary := strings.TrimSpace(adv.Summary)
		desc := summary
		if title != "" && summary != "" && !strings.Contains(strings.ToLower(summary), strings.ToLower(title)) {
			desc = fmt.Sprintf("%s — %s", title, summary)
		} else if desc == "" {
			desc = title
		}
		if len(desc) > 260 {
			desc = desc[:260] + "…"
		}
		if desc == "" {
			continue
		}
		area := strings.ToUpper(strings.TrimSpace(adv.Area))
		if area == "" {
			area = "SPS/TBT"
		}
		alertType := fmt.Sprintf("WTO ePing %s Notice", area)
		symbol := strings.TrimSpace(adv.DocumentSymbol)
		code := "WTO-EPING"
		if area == "SPS" || area == "TBT" {
			code = "WTO-" + area
		}
		if symbol != "" {
			code = symbol
		}
		pubDate := strings.TrimSpace(adv.PublishedDate)
		if len(pubDate) > 10 {
			pubDate = pubDate[:10]
		}
		sev := "medium"
		if area == "SPS" {
			sev = "high"
		}
		out = append(out, NTMAlert{
			Code:        code,
			Type:        alertType,
			Description: desc,
			Severity:    sev,
			Source:      "wto_eping",
			OfficialURL: safeHTTPSURL(adv.NoticeURL),
			PublishedAt: pubDate,
			Flow:        "import",
			Symbol:      symbol,
		})
		if len(out) >= 3 {
			break
		}
	}
	return out
}

func cloneTradeIntelWithValue(src *TradeIntelligenceResult, shipmentValue float64, currency string) *TradeIntelligenceResult {
	if src == nil {
		return nil
	}
	cp := *src
	if src.FTA != nil {
		fta := *src.FTA
		mfnKindOK := fta.DutyKind == "" || fta.DutyKind == DutyKindAdValorem || fta.DutyKind == DutyKindFree
		ftaKindOK := fta.FTADutyKind == "" || fta.FTADutyKind == DutyKindAdValorem || fta.FTADutyKind == DutyKindFree
		if !isAuthoritativeTariffSource(fta.RateSource) || !isAuthoritativeTariffSource(fta.FTARateSource) || !mfnKindOK || !ftaKindOK {
			fta.DutySaved = 0
			fta.HasBenefit = false
		} else {
			fta.DutySaved = CalculateDutySavings(shipmentValue, fta.MFNRate, fta.FTARate)
			fta.HasBenefit = fta.DutySaved > 0
		}
		if currency != "" {
			fta.Currency = currency
		}
		cp.FTA = &fta
	}
	return &cp
}

// GetCachedTradeIntelligence performs a strictly read-only cache lookup (memory -> PostgreSQL)
// with zero Gemini or WITS calls so opening a deal hydrates previously analysed results in <5ms.
func (s *FtaService) GetCachedTradeIntelligence(req TradeIntelligenceRequest) *TradeIntelligenceCacheResponse {
	_, _, _, cacheKey := normalizeTradeIntelKey(req.OriginISO, req.DestISO, req.HSCode)
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = "USD"
	}

	s.cacheMu.RLock()
	if entry, ok := s.memCache[cacheKey]; ok && time.Now().Before(entry.expiresAt) && entry.result != nil {
		s.cacheMu.RUnlock()
		cloned := cloneTradeIntelWithValue(entry.result, req.ShipmentValue, currency)
		cloned.FromCache = true
		ft := entry.fetchedAt
		et := entry.expiresAt
		if cloned.FetchedAt == nil && !ft.IsZero() {
			cloned.FetchedAt = &ft
		}
		if cloned.ExpiresAt == nil && !et.IsZero() {
			cloned.ExpiresAt = &et
		}
		return &TradeIntelligenceCacheResponse{
			Found:     true,
			Data:      cloned,
			FetchedAt: cloned.FetchedAt,
			ExpiresAt: cloned.ExpiresAt,
		}
	}
	s.cacheMu.RUnlock()

	if s.db != nil {
		var cached models.TradeIntelligenceCache
		if err := s.db.Where("cache_key = ?", cacheKey).First(&cached).Error; err == nil {
			if time.Now().Before(cached.ExpiresAt) {
				var result TradeIntelligenceResult
				if err := json.Unmarshal([]byte(cached.DataJSON), &result); err == nil {
					fetchedAt := cached.UpdatedAt
					if fetchedAt.IsZero() {
						fetchedAt = cached.CreatedAt
					}
					expiresAt := cached.ExpiresAt
					result.FetchedAt = &fetchedAt
					result.ExpiresAt = &expiresAt
					result.FromCache = true
					s.writeFTAMemCache(cacheKey, &result, fetchedAt, 30*time.Minute)
					cloned := cloneTradeIntelWithValue(&result, req.ShipmentValue, currency)
					return &TradeIntelligenceCacheResponse{
						Found:     true,
						Data:      cloned,
						FetchedAt: &fetchedAt,
						ExpiresAt: &expiresAt,
					}
				}
			}
		}
	}

	return &TradeIntelligenceCacheResponse{Found: false}
}

// LookupTradeIntelligence is the master function — the single public entry point.
// It runs MFN tariff, FTA tariff, and a single fast JSON Gemini enrichment call concurrently,
// coalescing duplicate in-flight requests and caching results in memory + PostgreSQL.
func (s *FtaService) LookupTradeIntelligence(req TradeIntelligenceRequest) (*TradeIntelligenceResult, error) {
	if req.Ctx != nil && req.Ctx.Err() != nil {
		return nil, req.Ctx.Err()
	}
	origin, dest, hsCode, cacheKey := normalizeTradeIntelKey(req.OriginISO, req.DestISO, req.HSCode)
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = "USD"
	}

	// 1. O(1) In-Memory Cache lookup (skipped when force_refresh is requested)
	if !req.ForceRefresh {
		s.cacheMu.RLock()
		if entry, ok := s.memCache[cacheKey]; ok && time.Now().Before(entry.expiresAt) {
			s.cacheMu.RUnlock()
			cloned := cloneTradeIntelWithValue(entry.result, req.ShipmentValue, currency)
			cloned.FromCache = true
			return cloned, nil
		}
		s.cacheMu.RUnlock()
	}

	// 2. Single-flight request coalescing for duplicate clicks / concurrent tabs
	s.flightMu.Lock()
	if s.inflight == nil {
		s.inflight = make(map[string]*inflightFTACall)
	}
	if call, running := s.inflight[cacheKey]; running {
		s.flightMu.Unlock()
		call.wg.Wait()
		if call.err != nil {
			return nil, call.err
		}
		return cloneTradeIntelWithValue(call.result, req.ShipmentValue, currency), nil
	}
	call := &inflightFTACall{}
	call.wg.Add(1)
	s.inflight[cacheKey] = call
	s.flightMu.Unlock()

	defer func() {
		call.wg.Done()
		s.flightMu.Lock()
		delete(s.inflight, cacheKey)
		s.flightMu.Unlock()
	}()

	// 3. DB JIT Cache lookup (30-day TTL, skipped when force_refresh is requested)
	var cached models.TradeIntelligenceCache
	if !req.ForceRefresh && s.db != nil {
		if err := s.db.Where("cache_key = ?", cacheKey).First(&cached).Error; err == nil {
			if time.Now().Before(cached.ExpiresAt) {
				var result TradeIntelligenceResult
				if err := json.Unmarshal([]byte(cached.DataJSON), &result); err == nil {
					log.Printf("[FTA] DB Cache hit for %s", cacheKey)
					fetchedAt := cached.UpdatedAt
					if fetchedAt.IsZero() {
						fetchedAt = cached.CreatedAt
					}
					expiresAt := cached.ExpiresAt
					result.FetchedAt = &fetchedAt
					result.ExpiresAt = &expiresAt
					result.FromCache = true
					s.writeFTAMemCache(cacheKey, &result, fetchedAt, 30*time.Minute)
					call.result = &result
					return cloneTradeIntelWithValue(&result, req.ShipmentValue, currency), nil
				}
			}
		}
	}

	// ── Parallel data fetch (Ranked Tariff Waterfall + 1 combined fast JSON Gemini call) ──
	type bundleRes struct {
		data *tradeIntelBundle
		ok   bool
	}

	waterfall := s.waterfall
	if waterfall == nil {
		waterfall = newDefaultTariffWaterfall()
	}

	quoteCh := make(chan TariffQuote, 1)
	bundleCh := make(chan bundleRes, 1)
	comtradeCh := make(chan *MarketIntelligence, 1)
	qrCh := make(chan []NTMAlert, 1)
	epingCh := make(chan []NTMAlert, 1)

	var wg sync.WaitGroup
	wg.Add(5)

	go func() {
		defer wg.Done()
		quoteCh <- waterfall.Resolve(origin, dest, hsCode)
	}()

	go func() {
		defer wg.Done()
		data, ok := s.enrichTradeIntelBundle(origin, dest, hsCode)
		bundleCh <- bundleRes{data: data, ok: ok}
	}()

	go func() {
		defer wg.Done()
		if s.comtrade != nil && s.comtrade.Configured() {
			if mi, ok := s.comtrade.FetchMarketIntelligence(origin, dest, hsCode); ok {
				comtradeCh <- mi
				return
			}
		}
		comtradeCh <- nil
	}()

	go func() {
		defer wg.Done()
		if s.wtoAPI != nil && s.wtoAPI.Configured() {
			qrCh <- s.wtoAPI.FetchQRAlertsForLane(origin, dest, hsCode)
			return
		}
		qrCh <- nil
	}()

	go func() {
		defer wg.Done()
		if s.eping != nil {
			destISO2 := resolveTariffISO2(dest)
			if destISO2 != "" && hsCode != "" {
				advisories := s.eping.GetAdvisoriesNonBlocking(destISO2, hsCode, 2*time.Second)
				epingCh <- mapEPingAdvisoriesToNTMAlerts(advisories)
				return
			}
		}
		epingCh <- nil
	}()

	wg.Wait()
	quote := <-quoteCh
	bRes := <-bundleCh
	comtradeMI := <-comtradeCh
	qrAlerts := <-qrCh
	epingAlerts := <-epingCh

	var mfnRate, ftaRate float64
	if quote.MFNRate != nil {
		mfnRate = *quote.MFNRate
	}
	if quote.FTARate != nil {
		ftaRate = *quote.FTARate
	}
	mfnSource := quote.Source
	if mfnSource == "" {
		mfnSource = TariffSourceUnavail
	}
	ftaSource := quote.FTARateSource
	if ftaSource == "" {
		ftaSource = TariffSourceUnavail
	}

	var dutySaved float64
	var hasBenefit bool
	if canComputeAuthoritativeDutySaved(quote) {
		dutySaved = CalculateDutySavings(req.ShipmentValue, mfnRate, ftaRate)
		hasBenefit = dutySaved > 0
	}

	ftaDetail := &FTADetail{
		MFNRate:         mfnRate,
		FTARate:         ftaRate,
		VATRate:         quote.VATRate,
		VATSource:       quote.VATSource,
		DutySaved:       dutySaved,
		Currency:        currency,
		HasBenefit:      hasBenefit,
		RateSource:      mfnSource,
		FTARateSource:   ftaSource,
		SourceLabel:     quote.SourceLabel,
		NationalHSCode:  quote.NationalCode,
		RawMFNText:      quote.RawMFNText,
		RawFTAText:      quote.RawFTAText,
		DutyKind:        quote.DutyKind,
		FTADutyKind:     quote.FTADutyKind,
		ProgramMatched:  quote.ProgramMatched,
		TariffFootnotes: quote.Footnotes,
		HSCandidates:    quote.HSCandidates,
	}

	// Phase D: Fallback to curated standard headline VAT/GST table ONLY when SimplyDuty
	// did not return VAT. Strictly advisory — never pushed into DealCosts/P&L math.
	if ftaDetail.VATRate == nil {
		destISO2 := resolveTariffISO2(dest)
		if vatEntry, ok := compliance.LookupStandardVAT(destISO2); ok {
			ftaDetail.VATName = vatEntry.TaxName
			ftaDetail.VATNote = vatEntry.ReducedNote
			ftaDetail.VATYear = vatEntry.VerifiedYear
			ftaDetail.VATSource = "standard_reference"
			if vatEntry.StandardRate != nil {
				v := *vatEntry.StandardRate
				ftaDetail.VATRate = &v
			}
		}
	}

	// Ordered strictly by authority: 1. WTO QR official bans/quotas, 2. WTO ePing official notices, 3. AI advisories
	ntmAlerts := []NTMAlert{}
	if len(qrAlerts) > 0 {
		ntmAlerts = append(ntmAlerts, qrAlerts...)
	}
	if len(epingAlerts) > 0 {
		ntmAlerts = append(ntmAlerts, epingAlerts...)
	}
	marketIntel := &MarketIntelligence{OpportunityLabel: "Market Data Unavailable"}
	if bRes.data != nil {
		if bRes.data.FTAName != "" {
			ftaDetail.Name = bRes.data.FTAName
			ftaDetail.Certificate = bRes.data.Certificate
			ftaDetail.IssuingAuthority = bRes.data.IssuingAuthority
		}
		if len(bRes.data.NTMAlerts) > 0 {
			for _, a := range bRes.data.NTMAlerts {
				if strings.TrimSpace(a.Source) == "" {
					a.Source = "ai_advisory"
				}
				ntmAlerts = append(ntmAlerts, a)
			}
		}
		if bRes.data.MarketIntel != nil {
			mi := bRes.data.MarketIntel
			if mi.Source == "" {
				mi.Source = "ai_estimate"
			}
			marketIntel = mi
		}
	}
	// Official UN Comtrade live annual stats always override AI estimates
	if comtradeMI != nil {
		marketIntel = comtradeMI
	}
	if ftaDetail.Name == "" && quote.ProgramMatched != "" {
		ftaDetail.Name = quote.ProgramMatched
	}
	if ftaDetail.Name == "" && !bRes.ok {
		ftaDetail.Name = fmt.Sprintf("%s-%s Trade Agreement", origin, dest)
	}

	disclaimer := "Tariffs sourced from World Bank WITS / UNCTAD TRAINS. Official restrictions & SPS/TBT notices come from WTO QR & WTO ePing (labeled per item); AI Advisory items are guidance only — verify legally before shipment."
	if mfnSource == TariffSourceUKLive {
		disclaimer = "Tariff sourced live from GOV.UK Trade Tariff API v2 (HMRC). Restrictions & notices show WTO QR/ePing sources vs AI Advisory items separately. Confirm final 10-digit code, quotas, and origin proofs with your customs broker."
	} else if mfnSource == TariffSourceUSLive {
		disclaimer = "Tariff sourced live from USITC HTS REST API. Restrictions & notices show WTO QR/ePing sources vs AI Advisory items separately. Verify Chapter 99 remedies, additional duties, and origin rules with a licensed US customs broker."
	} else if mfnSource == TariffSourceCALive {
		disclaimer = "Tariff sourced live from Canada CBSA CARM Customs Tariff API. Restrictions & notices show WTO QR/ePing sources vs AI Advisory items separately. Confirm final 10-digit code, GST/HST, permits, and rules of origin with your broker."
	} else if mfnSource == TariffSourceEUTaric {
		disclaimer = "Tariff sourced from your versioned local EU 10-digit TARIC snapshot (updated monthly). Restrictions & notices show WTO QR/ePing sources vs AI Advisory items separately. Verify VAT, quotas, and origin proofs on Access2Markets."
	} else if mfnSource == TariffSourceWTOLive {
		disclaimer = "Tariff sourced from WTO Timeseries HS_A_0010 (simple average applied MFN across sub-lines — not an exact national tariff line). Confirm final 8/10-digit rate and specific duties with your customs broker."
	} else if mfnSource == TariffSourceSimplyDuty {
		disclaimer = "Duty & VAT/GST sourced from SimplyDuty API (commercial estimate). Restrictions & notices show WTO QR/ePing sources vs AI Advisory items separately. Confirm binding DDP quotes with a licensed customs broker."
	}

	remedyAdvisories := buildRemedyAdvisories(resolveTariffISO2(origin), hsCode, quote.Footnotes)
	extLinks := buildTradeIntelExternalLinks(origin, dest, hsCode)

	now := time.Now()
	dbTTL := 30 * 24 * time.Hour
	if isLiveNationalTariffSource(mfnSource) || mfnSource == TariffSourceWTOLive || len(qrAlerts) > 0 || len(epingAlerts) > 0 {
		dbTTL = 24 * time.Hour
	}
	expiresAt := now.Add(dbTTL)
	result := &TradeIntelligenceResult{
		FTA:              ftaDetail,
		NTMAlerts:        ntmAlerts,
		MarketIntel:      marketIntel,
		RemedyAdvisories: remedyAdvisories,
		Links:            extLinks,
		DataYear:         quote.DataYear,
		Disclaimer:       disclaimer,
		FromCache:        false,
		FetchedAt:        &now,
		ExpiresAt:        &expiresAt,
	}

	// Only persist to DB cache when Gemini enrichment succeeded so a transient Gemini blip
	// never caches empty FTA/certificate fields for 24h-30d (live Comtrade/WTO data is still
	// returned immediately and held in memory for 2m backoff).
	if bRes.ok {
		s.writeFTAMemCache(cacheKey, result, now, 30*time.Minute)
		if s.db != nil {
			if dataJSON, err := json.Marshal(result); err == nil {
				cacheEntry := models.TradeIntelligenceCache{
					CacheKey:  cacheKey,
					DataJSON:  string(dataJSON),
					ExpiresAt: expiresAt,
				}
				s.db.Where("cache_key = ?", cacheKey).Assign(cacheEntry).FirstOrCreate(&cached)
			}
		}
	} else {
		// Short backoff cache only so repeated clicks don't spam failing Gemini keys
		s.writeFTAMemCache(cacheKey, result, now, 2*time.Minute)
	}

	call.result = result
	return cloneTradeIntelWithValue(result, req.ShipmentValue, currency), nil
}

func (s *FtaService) writeFTAMemCache(key string, res *TradeIntelligenceResult, fetchedAt time.Time, ttl time.Duration) {
	s.cacheMu.Lock()
	if s.memCache == nil {
		s.memCache = make(map[string]ftaMemCacheEntry, 64)
	}
	s.memCache[key] = ftaMemCacheEntry{
		result:    res,
		fetchedAt: fetchedAt,
		expiresAt: time.Now().Add(ttl),
	}
	s.cacheMu.Unlock()
}

type tradeIntelBundle struct {
	FTAName          string              `json:"fta_name"`
	Certificate      string              `json:"certificate"`
	IssuingAuthority string              `json:"issuing_authority"`
	NTMAlerts        []NTMAlert          `json:"ntm_alerts"`
	MarketIntel      *MarketIntelligence `json:"market_intelligence"`
}

// enrichTradeIntelBundle fetches FTA agreement/certificate metadata, NTM alerts, and market intel
// in a single strict JSON Gemini call (thinkingBudget=0 on gemini-3.6-flash) instead of 3-4 slow calls.
func (s *FtaService) enrichTradeIntelBundle(originISO, destISO, hsCode string) (*tradeIntelBundle, bool) {
	if os.Getenv("USE_SIMULATOR") == "true" {
		return &tradeIntelBundle{
			FTAName:          fmt.Sprintf("%s-%s Trade Agreement", originISO, destISO),
			Certificate:      "Preferential Certificate of Origin",
			IssuingAuthority: "Chamber of Commerce / Export Authority",
			NTMAlerts: []NTMAlert{
				{Code: "A31", Type: "Labeling requirements", Description: "Products must be labeled in the local language.", Severity: "high", Source: "ai_advisory"},
				{Code: "B83", Type: "Certification requirement", Description: "Safety certification required by local standards body.", Severity: "medium", Source: "ai_advisory"},
			},
			MarketIntel: &MarketIntelligence{
				TotalImportsUSD:      4200000000,
				OriginMarketSharePct: 4.2,
				YoYGrowthPct:         12.5,
				OpportunityLabel:     "High Growth Opportunity 📈",
			},
		}, true
	}

	if s.gemini == nil {
		return nil, false
	}

	prompt := fmt.Sprintf(`You are a global trade compliance lawyer and economist.
Trade route: exporter %s -> importer %s, HS Code %s.

Return ONE strict JSON object with all three sections concisely:
1. Active FTA / Preferential Trade Agreement between %s and %s (empty strings if none).
2. 2-4 real, legally enforced Non-Tariff Measures (NTMs) required to import HS %s into %s, citing the real government body (e.g., ESMA/MoIAT/MOCCAE for AE, SASO for SA, FDA/EPA/DOT/FCC for US, CE/REACH for EU, UKCA for GB, MARD/MOH/GVC for VN). Severity must be "high", "medium", or "low". Keep each description under 28 words.
3. Realistic market intelligence estimate for HS %s imports into %s and %s's share.

Strict JSON format only:
{
  "fta_name": "",
  "certificate": "",
  "issuing_authority": "",
  "ntm_alerts": [
    {"code": "REAL_CODE", "type": "Category", "description": "Concise real requirement citing authority", "severity": "high"}
  ],
  "market_intelligence": {
    "total_imports_usd": 4200000000,
    "origin_market_share_pct": 4.2,
    "yoy_growth_pct": 12.5,
    "opportunity_label": "High Growth Opportunity"
  }
}`, originISO, destISO, hsCode, originISO, destISO, hsCode, destISO, hsCode, destISO, originISO)

	respText, err := s.gemini.GenerateJSONContent(prompt)
	if err != nil {
		log.Printf("[FTA] Gemini bundle enrichment failed for %s->%s/%s: %v", originISO, destISO, hsCode, err)
		return nil, false
	}

	respText = CleanJSON(respText)
	var bundle tradeIntelBundle
	if err := json.Unmarshal([]byte(respText), &bundle); err != nil {
		log.Printf("[FTA] Gemini bundle parse failed for %s->%s/%s: %v | raw: %s", originISO, destISO, hsCode, err, respText)
		return nil, false
	}
	if bundle.NTMAlerts == nil {
		bundle.NTMAlerts = []NTMAlert{}
	}
	return &bundle, true
}
