package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"exim-backend/internal/compliance"
	"exim-backend/internal/models"

	"gorm.io/gorm"
)

// ProductIntelligenceFTA represents a verified or indicative FTA entry.
type ProductIntelligenceFTA struct {
	AgreementName string   `json:"agreement_name"`
	DutyPercent   *float64 `json:"duty_percent"`
	Certificate   string   `json:"certificate,omitempty"`
	Authority     string   `json:"issuing_authority,omitempty"`
}

// ProductIntelligenceSources exposes exact field-level provenance so the UI never presents
// an unverified estimate or missing rate as an official fact.
type ProductIntelligenceSources struct {
	Tariffs    string `json:"tariffs"`    // "wits_live" | "estimated_fallback" | "unavailable"
	FTARate    string `json:"fta_rate"`   // "wits_live" | "unavailable"
	Taxes      string `json:"taxes"`      // "not_verified"
	Compliance string `json:"compliance"` // "rule_engine_verified"
	Advisories string `json:"advisories"` // "wto_eping" | "none"
	Playbook   string `json:"playbook"`   // "ai_translated" | "deterministic_fallback"
}

// ProductIntelligenceView is the unified Phase 1 intelligence response shared with
// FtaService (World Bank WITS), DeterministicEngine (198 countries), and AdvisoryEPingService (WTO).
// Nullable *float64 fields prevent misleading fake "0%" display when a tax/rate is unverified.
type ProductIntelligenceView struct {
	ProductID          uint   `json:"product_id"`
	ProductName        string `json:"product_name"`
	HsCode             string `json:"hs_code"`
	OriginCountry      string `json:"origin_country"`
	DestinationCountry string `json:"destination_country"`
	OriginName         string `json:"origin_name,omitempty"`
	DestinationName    string `json:"destination_name,omitempty"`

	// Tariffs & Taxes (nil = Not Checked / Unavailable / Specific-Compound — NEVER fake 0%)
	ImportDutyPercent *float64 `json:"import_duty_percent"`
	FTARatePercent    *float64 `json:"fta_rate_percent"`
	VATPercent        *float64 `json:"vat_percent"`
	VATName           string   `json:"vat_name,omitempty"`
	VATNote           string   `json:"vat_note,omitempty"`
	VATYear           int      `json:"vat_year,omitempty"`
	AntiDumpingDuty   *float64 `json:"anti_dumping_duty"`
	ExportTaxes       *float64 `json:"export_taxes"`
	DataYear          int      `json:"data_year,omitempty"`
	NationalHSCode    string   `json:"national_hs_code,omitempty"`
	RawMFNText        string   `json:"raw_mfn_text,omitempty"`
	RawFTAText        string   `json:"raw_fta_text,omitempty"`
	DutyKind          string   `json:"duty_kind,omitempty"`
	FTADutyKind       string   `json:"fta_duty_kind,omitempty"`
	SourceLabel       string   `json:"source_label,omitempty"`
	TariffFootnotes   []string `json:"tariff_footnotes,omitempty"`

	// Confidence & Selectable Sub-Lines (Phases B & C)
	ConfidenceLevel  string                           `json:"confidence_level"`            // "official_verified" | "global_estimate" | "verify_required"
	ConfidenceLabel  string                           `json:"confidence_label"`            // Plain-English badge label
	ConfidenceReason string                           `json:"confidence_reason"`           // Plain-English explanation
	HSCandidates     []TariffCandidate                `json:"hs_candidates,omitempty"`     // Selectable 8/10-digit codes
	RemedyAdvisories []compliance.TradeRemedyAdvisory `json:"remedy_advisories,omitempty"` // Honest non-numeric AD/CVD & export restriction watches

	// Regulatory / Compliance (from deterministic 198-country engine + WTO + FtaService)
	ProhibitedStatus     string                             `json:"prohibited_status"` // "Allowed" | "Restricted" | "Prohibited" | "Verify Required"
	FreeTradeAgreements  []ProductIntelligenceFTA           `json:"free_trade_agreements"`
	NonTariffBarriers    []string                           `json:"non_tariff_barriers"`
	WorkflowSteps        []string                           `json:"workflow_steps"`
	IdentifiedComponents []string                           `json:"identified_components"`
	RequiredCertificates []string                           `json:"required_certificates"`
	ClearingAgencies     []string                           `json:"clearing_agencies"`
	LegalReferences      []string                           `json:"legal_references,omitempty"`
	ChecklistSuggestions []ProductIntelligenceDocSuggestion `json:"checklist_suggestions"`
	WTONotices           []compliance.ComplianceAdvisory    `json:"wto_notices,omitempty"`
	Summary              string                             `json:"summary"`

	// Provenance & Cache Metadata
	Sources     ProductIntelligenceSources `json:"sources"`
	CacheKey    string                     `json:"cache_key"`
	FromCache   bool                       `json:"from_cache"`
	LastUpdated time.Time                  `json:"last_updated"`
}

// ProductIntelligenceInput carries the exact deal context into the deterministic engine.
type ProductIntelligenceInput struct {
	Ctx                context.Context
	ProductID          uint
	ProductName        string
	HsCode             string
	OriginCountry      string
	DispatchCountry    string
	DestinationCountry string
	PaymentMethod      string
	DepositPercent     float64
	Incoterm           string
	TransportMode      string
	IsHazardous        bool
	DealValueUSD       float64
	Currency           string
	IsSample           bool
	HasWoodPackaging   *bool
	CustomDocSlots     []byte
	ForceRefresh       bool
}

type productIntelNarrative struct {
	ProhibitedStatus     string   `json:"prohibited_status"`
	WorkflowSteps        []string `json:"workflow_steps"`
	IdentifiedComponents []string `json:"identified_components"`
	Summary              string   `json:"summary"`
}

type piNarrativeCacheEntry struct {
	data      productIntelNarrative
	fetchedAt time.Time
	expiresAt time.Time
}

type inflightPICall struct {
	wg  sync.WaitGroup
	res *ProductIntelligenceView
	err error
}

type ProductIntelligenceService struct {
	db       *gorm.DB
	gemini   *GeminiService
	serper   *SerperService
	fta      *FtaService
	advisory *AdvisoryEPingService
	engine   *compliance.DeterministicEngine

	cacheMu        sync.RWMutex
	narrativeCache map[string]piNarrativeCacheEntry
	flightMu       sync.Mutex
	inflight       map[string]*inflightPICall
}

const piNarrativeTTL = 7 * 24 * time.Hour

func NewProductIntelligenceService(
	db *gorm.DB,
	gemini *GeminiService,
	serper *SerperService,
	fta *FtaService,
	advisory *AdvisoryEPingService,
) *ProductIntelligenceService {
	if fta == nil {
		fta = NewFtaService(db, gemini)
	}
	if advisory == nil {
		advisory = SharedAdvisoryEPingService(db)
	}
	return &ProductIntelligenceService{
		db:             db,
		gemini:         gemini,
		serper:         serper,
		fta:            fta,
		advisory:       advisory,
		engine:         compliance.NewDeterministicEngineWithDB(db),
		narrativeCache: make(map[string]piNarrativeCacheEntry, 64),
		inflight:       make(map[string]*inflightPICall),
	}
}

// ExtractComponentCompliance preserves backwards compatibility for existing callers.
func (s *ProductIntelligenceService) ExtractComponentCompliance(
	productID uint,
	productName, hsCode, origin, destination string,
) (*ProductIntelligenceView, error) {
	return s.GetUnifiedIntelligence(ProductIntelligenceInput{
		ProductID:          productID,
		ProductName:        productName,
		HsCode:             hsCode,
		OriginCountry:      origin,
		DestinationCountry: destination,
		Currency:           "USD",
	})
}

// GetUnifiedIntelligence executes the unified Phase 1 waterfall:
//  1. Normalized cache key (origin + destination + clean HS code) — never drops origin or HS.
//  2. FtaService (shared World Bank WITS + FTA + NTM source — zero conflict with Tab 3).
//  3. DeterministicEngine (198-country origin/destination agencies, permits & documents).
//  4. AdvisoryEPingService (live WTO ePing SPS/TBT notices).
//  5. Gemini JSON strictly as plain-English translator (never invents tax % or agencies).
func (s *ProductIntelligenceService) GetUnifiedIntelligence(in ProductIntelligenceInput) (*ProductIntelligenceView, error) {
	origin := strings.ToUpper(strings.TrimSpace(in.OriginCountry))
	dest := strings.ToUpper(strings.TrimSpace(in.DestinationCountry))
	if origin == "" || dest == "" {
		return nil, fmt.Errorf("origin and destination countries are required")
	}
	cleanHS := compliance.CleanHsCode(in.HsCode)
	hsKey := cleanHS
	if len(hsKey) > 6 {
		hsKey = hsKey[:6]
	}
	if hsKey == "" {
		hsKey = "NO_HS"
	}
	dispatch := strings.ToUpper(strings.TrimSpace(in.DispatchCountry))
	if dispatch == "" {
		dispatch = origin
	}
	cacheKey := fmt.Sprintf("lane_intel:v1:%s:%s:%s", origin, dest, hsKey)
	narrativeKey := buildNarrativeCacheKey(origin, dest, hsKey, in)

	if in.Ctx != nil && in.Ctx.Err() != nil {
		return nil, in.Ctx.Err()
	}

	// Single-flight coalescing per lane + HS + shipment traits (protects Gemini/WITS from duplicate clicks)
	flightKey := narrativeKey
	s.flightMu.Lock()
	if s.inflight == nil {
		s.inflight = make(map[string]*inflightPICall)
	}
	if call, running := s.inflight[flightKey]; running {
		s.flightMu.Unlock()
		call.wg.Wait()
		if call.err != nil {
			return nil, call.err
		}
		if call.res == nil {
			return nil, fmt.Errorf("intelligence generation returned empty result")
		}
		cp := *call.res
		cp.ProductID = in.ProductID
		cp.ProductName = in.ProductName
		return &cp, nil
	}
	call := &inflightPICall{}
	call.wg.Add(1)
	s.inflight[flightKey] = call
	s.flightMu.Unlock()

	defer func() {
		call.wg.Done()
		s.flightMu.Lock()
		delete(s.inflight, flightKey)
		s.flightMu.Unlock()
	}()

	originName := resolveCountryNameFromMaster(origin)
	destName := resolveCountryNameFromMaster(dest)

	// Layer 3 (instant, local): Deterministic 198-country Compliance Engine
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	if currency == "" {
		currency = "USD"
	}
	evalCtx := compliance.EvaluationContext{
		DealID:             in.ProductID,
		HsCode:             cleanHS,
		OriginCountry:      origin,
		DispatchCountry:    dispatch,
		DestinationCountry: dest,
		PaymentMethod:      in.PaymentMethod,
		DepositPercent:     in.DepositPercent,
		Incoterm:           in.Incoterm,
		TransportMode:      in.TransportMode,
		IsHazardous:        in.IsHazardous,
		DealValueUSD:       in.DealValueUSD,
		Currency:           currency,
		IsSample:           in.IsSample,
		HasWoodPackaging:   in.HasWoodPackaging,
	}
	var matrix *compliance.ComplianceMatrix
	if s.engine != nil {
		matrix = s.engine.Evaluate(&evalCtx)
	}
	requiredCerts, clearingAgencies, legalRefs, detStatus := extractDeterministicFacts(s.db, matrix, origin, dest, originName, destName)

	// Layers 1-2 in parallel: shared FtaService (WITS/FTA/NTM) + AdvisoryEPingService (WTO)
	var wg sync.WaitGroup
	var ftaRes *TradeIntelligenceResult
	var wtoNotices []compliance.ComplianceAdvisory

	wg.Add(2)
	go func() {
		defer wg.Done()
		if s.fta == nil || cleanHS == "" {
			return
		}
		res, err := s.fta.LookupTradeIntelligence(TradeIntelligenceRequest{
			Ctx:           in.Ctx,
			OriginISO:     origin,
			DestISO:       dest,
			HSCode:        cleanHS,
			ShipmentValue: in.DealValueUSD,
			Currency:      currency,
			ForceRefresh:  in.ForceRefresh,
		})
		if err != nil {
			log.Printf("[ProductIntel] FtaService lookup warning for %s->%s/%s: %v", origin, dest, cleanHS, err)
			return
		}
		ftaRes = res
	}()
	go func() {
		defer wg.Done()
		if s.advisory == nil || cleanHS == "" {
			return
		}
		wtoNotices, _ = s.advisory.GetAdvisoriesNonBlockingWithStatus(dest, cleanHS, 900*time.Millisecond)
	}()
	wg.Wait()

	// Build honest nullable tariff metrics (NEVER fake 0% when source is unavailable or non-ad-valorem)
	var importDutyPtr *float64
	var ftaRatePtr *float64
	var vatRatePtr *float64
	var vatName, vatNote string
	var vatYear int
	var hsCandidates []TariffCandidate
	tariffSource := TariffSourceUnavail
	ftaSource := TariffSourceUnavail
	taxesSource := "not_verified"
	dataYear := 0
	var nationalHSCode, rawMFNText, rawFTAText, dutyKind, ftaDutyKind, sourceLabel string
	var tariffFootnotes []string
	var ftas []ProductIntelligenceFTA
	ntbs := make([]string, 0)

	if ftaRes != nil && ftaRes.FTA != nil {
		dataYear = ftaRes.DataYear
		nationalHSCode = ftaRes.FTA.NationalHSCode
		rawMFNText = ftaRes.FTA.RawMFNText
		rawFTAText = ftaRes.FTA.RawFTAText
		dutyKind = ftaRes.FTA.DutyKind
		ftaDutyKind = ftaRes.FTA.FTADutyKind
		sourceLabel = ftaRes.FTA.SourceLabel
		tariffFootnotes = ftaRes.FTA.TariffFootnotes
		hsCandidates = ftaRes.FTA.HSCandidates
		vatName = ftaRes.FTA.VATName
		vatNote = ftaRes.FTA.VATNote
		vatYear = ftaRes.FTA.VATYear
		if ftaRes.FTA.RateSource != "" {
			tariffSource = ftaRes.FTA.RateSource
		}
		if ftaRes.FTA.FTARateSource != "" {
			ftaSource = ftaRes.FTA.FTARateSource
		}
		if ftaRes.FTA.VATRate != nil {
			v := *ftaRes.FTA.VATRate
			vatRatePtr = &v
			taxesSource = firstNonEmpty(ftaRes.FTA.VATSource, TariffSourceSimplyDuty)
		} else if ftaRes.FTA.VATSource != "" {
			taxesSource = ftaRes.FTA.VATSource
		}
		mfnNumericOK := dutyKind == "" || dutyKind == DutyKindAdValorem || dutyKind == DutyKindFree
		if tariffSource != TariffSourceUnavail && mfnNumericOK {
			v := ftaRes.FTA.MFNRate
			importDutyPtr = &v
		}
		ftaNumericOK := ftaDutyKind == "" || ftaDutyKind == DutyKindAdValorem || ftaDutyKind == DutyKindFree
		if ftaSource != TariffSourceUnavail && ftaNumericOK {
			v := ftaRes.FTA.FTARate
			ftaRatePtr = &v
		}
		ftaName := strings.TrimSpace(ftaRes.FTA.Name)
		syntheticFallback := ftaName == fmt.Sprintf("%s-%s Trade Agreement", origin, dest) && ftaRes.FTA.Certificate == "" && ftaRatePtr == nil && rawFTAText == ""
		if ftaName != "" && !syntheticFallback {
			ftas = append(ftas, ProductIntelligenceFTA{
				AgreementName: ftaName,
				DutyPercent:   ftaRatePtr,
				Certificate:   ftaRes.FTA.Certificate,
				Authority:     ftaRes.FTA.IssuingAuthority,
			})
		}
	}
	if ftas == nil {
		ftas = []ProductIntelligenceFTA{}
	}
	ntbs = appendFTANTMsToProductIntel(ntbs, ftaRes)

	// Layer 4: Plain-English narrative (cached 7d per lane + HS6 + exact shipment traits)
	// Strictly reads verified facts from Layers 1-3; never invents duties or agencies.
	narrative, fromCache, fetchedAt, playbookSource := s.getOrBuildNarrative(
		narrativeKey,
		in,
		origin, originName,
		dest, destName,
		cleanHS,
		requiredCerts, clearingAgencies, ntbs, wtoNotices,
		detStatus,
	)

	advisorySource := "none"
	if len(wtoNotices) > 0 {
		advisorySource = "wto_eping"
	}
	checklistSuggestions := buildChecklistSuggestions(dest, cleanHS, in.CustomDocSlots, matrix, ftaRes, ntbs)
	remedyAdvisories := buildRemedyAdvisories(origin, cleanHS, tariffFootnotes)
	confLevel, confLabel, confReason := computeConfidenceBadge(tariffSource, dutyKind, len(hsCandidates), len(cleanHS), dataYear, sourceLabel)

	view := &ProductIntelligenceView{
		ProductID:            in.ProductID,
		ProductName:          in.ProductName,
		HsCode:               cleanHS,
		OriginCountry:        origin,
		DestinationCountry:   dest,
		OriginName:           originName,
		DestinationName:      destName,
		ImportDutyPercent:    importDutyPtr,
		FTARatePercent:       ftaRatePtr,
		VATPercent:           vatRatePtr, // SimplyDuty live or standard headline advisory — never fake 0%
		VATName:              vatName,
		VATNote:              vatNote,
		VATYear:              vatYear,
		AntiDumpingDuty:      nil, // Not verified from official remedy API — never fake 0%
		ExportTaxes:          nil, // Not verified from official origin API — never fake 0%
		DataYear:             dataYear,
		NationalHSCode:       nationalHSCode,
		RawMFNText:           rawMFNText,
		RawFTAText:           rawFTAText,
		DutyKind:             dutyKind,
		FTADutyKind:          ftaDutyKind,
		SourceLabel:          sourceLabel,
		TariffFootnotes:      tariffFootnotes,
		ConfidenceLevel:      confLevel,
		ConfidenceLabel:      confLabel,
		ConfidenceReason:     confReason,
		HSCandidates:         hsCandidates,
		RemedyAdvisories:     remedyAdvisories,
		ProhibitedStatus:     narrative.ProhibitedStatus,
		FreeTradeAgreements:  ftas,
		NonTariffBarriers:    ntbs,
		WorkflowSteps:        narrative.WorkflowSteps,
		IdentifiedComponents: narrative.IdentifiedComponents,
		RequiredCertificates: requiredCerts,
		ClearingAgencies:     clearingAgencies,
		LegalReferences:      legalRefs,
		ChecklistSuggestions: checklistSuggestions,
		WTONotices:           wtoNotices,
		Summary:              narrative.Summary,
		Sources: ProductIntelligenceSources{
			Tariffs:    tariffSource,
			FTARate:    ftaSource,
			Taxes:      taxesSource,
			Compliance: "rule_engine_verified",
			Advisories: advisorySource,
			Playbook:   playbookSource,
		},
		CacheKey:    cacheKey,
		FromCache:   fromCache && (ftaRes == nil || ftaRes.FromCache),
		LastUpdated: fetchedAt,
	}

	call.res = view
	return view, nil
}

// appendFTANTMsToProductIntel appends non-ePing NTM alerts from FtaService into Screen 1's NTBs.
// Screen 1 fetches WTO ePing separately into wtoNotices, so wto_eping alerts are skipped to avoid duplicates.
func appendFTANTMsToProductIntel(ntbs []string, ftaRes *TradeIntelligenceResult) []string {
	if ftaRes == nil {
		return ntbs
	}
	for _, alert := range ftaRes.NTMAlerts {
		if alert.Source == "wto_eping" {
			continue
		}
		label := strings.TrimSpace(alert.Type)
		if alert.Code != "" {
			label = fmt.Sprintf("[%s] %s", alert.Code, label)
		}
		desc := strings.TrimSpace(alert.Description)
		if desc != "" {
			ntbs = append(ntbs, fmt.Sprintf("%s: %s", label, desc))
		} else if label != "" {
			ntbs = append(ntbs, label)
		}
	}
	return ntbs
}

func buildNarrativeCacheKey(origin, dest, hsKey string, in ProductIntelligenceInput) string {
	mode := strings.ToLower(strings.TrimSpace(in.TransportMode))
	if mode == "" {
		mode = "any"
	}
	incoterm := strings.ToUpper(strings.TrimSpace(in.Incoterm))
	if incoterm == "" {
		incoterm = "any"
	}
	haz := "0"
	if in.IsHazardous {
		haz = "1"
	}
	wood := "u"
	if in.HasWoodPackaging != nil {
		if *in.HasWoodPackaging {
			wood = "1"
		} else {
			wood = "0"
		}
	}
	sample := "0"
	if in.IsSample {
		sample = "1"
	}
	return fmt.Sprintf("lane_narr:v2:%s:%s:%s:%s:%s:haz%s:wood%s:s%s", origin, dest, hsKey, mode, incoterm, haz, wood, sample)
}

func computeConfidenceBadge(tariffSource, dutyKind string, candidateCount, hsLen, dataYear int, sourceLabel string) (level, label, reason string) {
	isNonAdValorem := dutyKind == DutyKindSpecific || dutyKind == DutyKindCompound
	switch {
	case isLiveNationalTariffSource(tariffSource) && !isNonAdValorem && (candidateCount <= 1 || hsLen >= 8):
		return "official_verified",
			"Official Government Data",
			fmt.Sprintf("Matched from %s. Confirm any product-specific exemptions or anti-dumping orders before final filing.", firstNonEmpty(sourceLabel, "official customs schedule"))
	case isLiveNationalTariffSource(tariffSource) && candidateCount > 1 && hsLen < 8:
		return "verify_required",
			"Needs Sub-Code Confirmation",
			fmt.Sprintf("Official schedule (%s) lists %d matching 8/10-digit sub-codes — select your exact product below to lock the duty.", firstNonEmpty(sourceLabel, "government API"), candidateCount)
	case isNonAdValorem:
		return "verify_required",
			"Needs Broker Confirmation",
			"This product carries a weight/unit-based (specific or compound) customs duty rather than a flat percentage — confirm exact landed duty with your broker."
	case tariffSource == TariffSourceWITSLive || tariffSource == TariffSourceWTOLive:
		yr := ""
		if dataYear > 1990 {
			yr = fmt.Sprintf(" (%d data)", dataYear)
		}
		return "global_estimate",
			"Global Database Estimate",
			fmt.Sprintf("Sourced from World Bank WITS / WTO%s — confirm final national sub-line duty with your customs broker.", yr)
	default:
		return "verify_required",
			"Needs Broker Confirmation",
			"Authoritative live customs rate is unavailable or uses a commercial estimate — verify exact duty and taxes with a licensed customs broker."
	}
}

func buildRemedyAdvisories(origin, cleanHS string, tariffFootnotes []string) []compliance.TradeRemedyAdvisory {
	out := make([]compliance.TradeRemedyAdvisory, 0)
	seen := make(map[string]bool)
	add := func(a compliance.TradeRemedyAdvisory) {
		k := strings.ToLower(a.Kind + "|" + a.Label + "|" + a.Reason)
		if seen[k] {
			return
		}
		seen[k] = true
		out = append(out, a)
	}

	// Surface already-verified official extra-duty / origin-override footnotes first.
	for _, fn := range tariffFootnotes {
		low := strings.ToLower(fn)
		switch {
		case strings.Contains(low, "chapter 99") || strings.Contains(low, "section 301") || strings.Contains(low, "section 232") || strings.Contains(low, "us additional duties"):
			add(compliance.TradeRemedyAdvisory{
				Kind:   "official_footnote",
				Label:  "US Extra / Trade Remedy Duties",
				Reason: fn,
			})
		case strings.Contains(low, "origin-specific eu measure") || strings.Contains(low, "column 2") || strings.Contains(low, "general tariff (code 003)"):
			add(compliance.TradeRemedyAdvisory{
				Kind:   "official_footnote",
				Label:  "Origin-Specific Tariff Override",
				Reason: fn,
			})
		}
	}

	for _, w := range compliance.EvaluateTradeRemedyWatches(origin, cleanHS) {
		add(w)
	}
	return out
}

func (s *ProductIntelligenceService) getOrBuildNarrative(
	cacheKey string,
	in ProductIntelligenceInput,
	origin, originName, dest, destName, cleanHS string,
	requiredCerts, clearingAgencies, ntbs []string,
	wtoNotices []compliance.ComplianceAdvisory,
	defaultStatus string,
) (productIntelNarrative, bool, time.Time, string) {
	force := in.ForceRefresh
	productName := in.ProductName
	if !force {
		s.cacheMu.RLock()
		if entry, ok := s.narrativeCache[cacheKey]; ok && time.Now().Before(entry.expiresAt) {
			s.cacheMu.RUnlock()
			return entry.data, true, entry.fetchedAt, "ai_translated"
		}
		s.cacheMu.RUnlock()

		if s.db != nil {
			var cached models.TradeIntelligenceCache
			if err := s.db.Where("cache_key = ?", cacheKey).First(&cached).Error; err == nil && time.Now().Before(cached.ExpiresAt) {
				var narr productIntelNarrative
				if err := json.Unmarshal([]byte(cached.DataJSON), &narr); err == nil && len(narr.WorkflowSteps) > 0 {
					fetchedAt := cached.UpdatedAt
					if fetchedAt.IsZero() {
						fetchedAt = cached.CreatedAt
					}
					s.writeNarrativeMemCache(cacheKey, narr, fetchedAt, 30*time.Minute)
					return narr, true, fetchedAt, "ai_translated"
				}
			}
		}
	}

	// Build fallback deterministically first (zero fake duties, zero wrong-country agencies)
	woodLabel := "Not specified"
	if in.HasWoodPackaging != nil {
		if *in.HasWoodPackaging {
			woodLabel = "Yes (ISPM-15 applies)"
		} else {
			woodLabel = "No wooden pallets/packaging"
		}
	}
	shipmentType := "Commercial shipment"
	if in.IsSample {
		shipmentType = "Sample / low-value shipment"
	}
	fallback := buildDeterministicNarrative(originName, destName, productName, cleanHS, requiredCerts, clearingAgencies, ntbs, defaultStatus, in)
	if s.gemini == nil {
		return fallback, false, time.Now(), "deterministic_fallback"
	}

	wtoTitles := make([]string, 0, minInt(len(wtoNotices), 4))
	for i, n := range wtoNotices {
		if i >= 4 {
			break
		}
		wtoTitles = append(wtoTitles, fmt.Sprintf("%s: %s", n.DocumentSymbol, n.Title))
	}

	prompt := fmt.Sprintf(`You are a plain-English global trade compliance translator.
Translate ONLY the verified facts below into a clear export checklist tailored to THIS exact shipment.
STRICT RULES:
- DO NOT invent any duty percentage, VAT percentage, anti-dumping rate, or export tax.
- DO NOT mention agencies from any country other than %s (origin) or %s (destination).
- If wooden packaging is "No", DO NOT recommend ISPM-15 fumigation.
- If shipment is a Sample, keep guidance lightweight and sample-appropriate.
- Keep every item short and practical for an exporter.

Verified Facts:
- Route: %s (%s) -> %s (%s)
- Product: %s | HS Code: %s
- Shipment Context: %s | Transport: %s | Incoterm: %s | Hazardous: %t | Wood Packaging: %s | Est. Value: %.2f %s
- Required Documents (Rule Engine): %s
- Governing Agencies (Rule Engine): %s
- Non-Tariff Measures: %s
- Recent WTO ePing Notices: %s

Return strictly valid JSON only:
{
  "prohibited_status": "Allowed | Restricted | Verify Required",
  "workflow_steps": ["Step 1...", "Step 2...", "Step 3...", "Step 4..."],
  "identified_components": ["Key compliance trigger 1", "Key compliance trigger 2"],
  "summary": "2 concise sentences explaining what the %s exporter must verify before shipping to %s."
}`,
		originName, destName,
		originName, origin, destName, dest,
		productName, cleanHS,
		shipmentType, nonEmpty(in.TransportMode, "Not specified"), nonEmpty(in.Incoterm, "Not specified"), in.IsHazardous, woodLabel, in.DealValueUSD, nonEmpty(in.Currency, "USD"),
		strings.Join(requiredCerts, "; "),
		strings.Join(clearingAgencies, "; "),
		strings.Join(ntbs, "; "),
		strings.Join(wtoTitles, "; "),
		originName, destName,
	)

	respText, err := s.gemini.GenerateJSONContent(prompt)
	if err != nil {
		log.Printf("[ProductIntel] Gemini narrative warning for %s: %v", cacheKey, err)
		return fallback, false, time.Now(), "deterministic_fallback"
	}
	var narr productIntelNarrative
	if err := json.Unmarshal([]byte(CleanJSON(respText)), &narr); err != nil || len(narr.WorkflowSteps) == 0 {
		log.Printf("[ProductIntel] Gemini narrative parse failed for %s: %v", cacheKey, err)
		return fallback, false, time.Now(), "deterministic_fallback"
	}
	narr.ProhibitedStatus = normalizeProhibitedStatus(narr.ProhibitedStatus, defaultStatus)
	if narr.IdentifiedComponents == nil {
		narr.IdentifiedComponents = []string{}
	}
	if strings.TrimSpace(narr.Summary) == "" {
		narr.Summary = fallback.Summary
	}

	now := time.Now()
	s.writeNarrativeMemCache(cacheKey, narr, now, 30*time.Minute)
	if s.db != nil {
		if raw, err := json.Marshal(narr); err == nil {
			var existing models.TradeIntelligenceCache
			entry := models.TradeIntelligenceCache{
				CacheKey:  cacheKey,
				DataJSON:  string(raw),
				ExpiresAt: now.Add(piNarrativeTTL),
			}
			_ = s.db.Where("cache_key = ?", cacheKey).Assign(entry).FirstOrCreate(&existing).Error
		}
	}
	return narr, false, now, "ai_translated"
}

func (s *ProductIntelligenceService) writeNarrativeMemCache(key string, narr productIntelNarrative, fetchedAt time.Time, ttl time.Duration) {
	s.cacheMu.Lock()
	if s.narrativeCache == nil {
		s.narrativeCache = make(map[string]piNarrativeCacheEntry, 64)
	}
	s.narrativeCache[key] = piNarrativeCacheEntry{
		data:      narr,
		fetchedAt: fetchedAt,
		expiresAt: time.Now().Add(ttl),
	}
	s.cacheMu.Unlock()
}

func resolveCountryNameFromMaster(iso2 string) string {
	if profile, ok := compliance.LookupCountry(strings.ToUpper(strings.TrimSpace(iso2))); ok && profile.Name != "" {
		return profile.Name
	}
	return strings.ToUpper(strings.TrimSpace(iso2))
}

func isLegalReferenceText(v string) bool {
	low := strings.ToLower(v)
	lawTokens := []string{
		"cisg", "ucp 600", "swift", "mt103", "solas", "hague-visby", "rotterdam rules",
		"cogsa", "uncitral", "incoterms", "kyoto convention", "section ", "art. ", "article ",
		"act 19", "act 20", "iso ", "mletr", "carriage obligation", "balance settlement",
		"model contract", "institute cargo clauses",
	}
	for _, tok := range lawTokens {
		if strings.Contains(low, tok) {
			return true
		}
	}
	return false
}

func extractDeterministicFacts(
	db *gorm.DB,
	matrix *compliance.ComplianceMatrix,
	origin, dest, originName, destName string,
) ([]string, []string, []string, string) {
	certs := make([]string, 0)
	agencies := make([]string, 0)
	legalRefs := make([]string, 0)
	seenCerts := make(map[string]bool)
	seenAgencies := make(map[string]bool)
	seenLegal := make(map[string]bool)
	addCert := func(v string) {
		v = strings.TrimSpace(v)
		k := strings.ToLower(v)
		if v != "" && !seenCerts[k] {
			seenCerts[k] = true
			certs = append(certs, v)
		}
	}
	addAgency := func(v string) {
		v = strings.TrimSpace(v)
		if v == "" || strings.Contains(strings.ToLower(v), "not mentioned in provided search results") {
			return
		}
		if isLegalReferenceText(v) {
			k := strings.ToLower(v)
			if !seenLegal[k] {
				seenLegal[k] = true
				legalRefs = append(legalRefs, v)
			}
			return
		}
		k := strings.ToLower(v)
		if !seenAgencies[k] {
			seenAgencies[k] = true
			agencies = append(agencies, v)
		}
	}
	addLegal := func(v string) {
		v = strings.TrimSpace(v)
		k := strings.ToLower(v)
		if v != "" && !seenLegal[k] {
			seenLegal[k] = true
			legalRefs = append(legalRefs, v)
		}
	}

	if matrix != nil {
		for _, doc := range matrix.Checklist {
			if doc.IsMandatory || doc.Tier == "mandatory" {
				addCert(doc.Name)
				if doc.Statute != "" {
					addLegal(doc.Statute)
				}
			}
		}
	}

	if prof, ok := compliance.LookupCountry(origin); ok && prof.OriginStatute != "" {
		addAgency(fmt.Sprintf("%s (%s Export Customs)", prof.OriginStatute, originName))
	}
	if db != nil && db.Migrator().HasTable(&models.CountryBaseline{}) {
		var baseline models.CountryBaseline
		if err := db.Where("country_code = ?", dest).First(&baseline).Error; err == nil {
			if baseline.CustomsAuthority != "" {
				addAgency(fmt.Sprintf("%s (%s Import Customs)", baseline.CustomsAuthority, destName))
			}
			if baseline.SPSAgency != "" {
				addAgency(fmt.Sprintf("%s (%s SPS / Inspection)", baseline.SPSAgency, destName))
			}
		}
	}
	if len(agencies) == 0 {
		addAgency(fmt.Sprintf("%s Customs Authority", originName))
		addAgency(fmt.Sprintf("%s Customs Authority", destName))
	}

	status := "Verify Required"
	if matrix != nil && len(certs) > 0 {
		status = "Restricted"
	}
	return certs, agencies, legalRefs, status
}

func buildDeterministicNarrative(
	originName, destName, productName, cleanHS string,
	requiredCerts, clearingAgencies, ntbs []string,
	defaultStatus string,
	in ProductIntelligenceInput,
) productIntelNarrative {
	steps := []string{
		fmt.Sprintf("Confirm HS code %s classification and export eligibility with %s customs before booking cargo.", nonEmpty(cleanHS, "N/A"), originName),
		fmt.Sprintf("Prepare required documents (%d identified) including core commercial, transport, and origin certificates.", len(requiredCerts)),
		fmt.Sprintf("Verify destination import permits, labeling, and customs pre-arrival requirements in %s before dispatch.", destName),
		fmt.Sprintf("Confirm exact MFN / preferential duty, VAT/GST, and any anti-dumping duties with a licensed broker in %s.", destName),
	}
	if in.IsSample {
		steps = []string{
			fmt.Sprintf("Mark commercial invoice as 'Sample — No Commercial Value' (HS %s) and confirm %s sample exemption limits.", nonEmpty(cleanHS, "N/A"), destName),
			fmt.Sprintf("Prepare simplified courier/proforma documentation (%d rule-engine items flagged) before dispatch.", len(requiredCerts)),
			fmt.Sprintf("Confirm whether %s requires SPS/import permits even for small samples.", destName),
		}
	}
	if in.HasWoodPackaging != nil && *in.HasWoodPackaging {
		steps = append(steps, "Ensure all wooden pallets/crates carry valid ISPM-15 heat-treatment stamps before loading.")
	}
	if in.IsHazardous {
		steps = append(steps, "Attach valid Dangerous Goods Declaration (DGD) and SDS/MSDS matching transport mode.")
	}
	components := make([]string, 0)
	if len(ntbs) > 0 {
		components = append(components, fmt.Sprintf("%d destination NTM compliance item(s) detected", len(ntbs)))
	}
	if len(requiredCerts) > 0 {
		components = append(components, fmt.Sprintf("%d mandatory rule-engine document(s) required", len(requiredCerts)))
	}
	return productIntelNarrative{
		ProhibitedStatus:     defaultStatus,
		WorkflowSteps:        steps,
		IdentifiedComponents: components,
		Summary:              fmt.Sprintf("Compliance blueprint generated for %s (%s → %s, HS %s) using your deterministic 198-country rule engine and shared tariff feed. Tax rates not confirmed by an official API are marked '— Not Checked' instead of 0%%.", nonEmpty(productName, "this shipment"), originName, destName, nonEmpty(cleanHS, "N/A")),
	}
}

func normalizeProhibitedStatus(raw, fallback string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "allowed":
		return "Allowed"
	case "restricted":
		return "Restricted"
	case "prohibited":
		return "Prohibited"
	case "verify required", "unverified":
		return "Verify Required"
	default:
		return fallback
	}
}

func nonEmpty(v, fb string) string {
	if strings.TrimSpace(v) == "" {
		return fb
	}
	return v
}
