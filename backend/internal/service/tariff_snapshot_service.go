package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"exim-backend/internal/compliance"
	"exim-backend/internal/doccatalog"
	"exim-backend/internal/models"
	"exim-backend/internal/service/ledger"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ProductIntelligenceDocSuggestion links an intelligence finding (permit/certificate/NTM)
// to a real canonical doccatalog slot so the user can add it to the deal's Step-by-Step Guide in 1 click.
type ProductIntelligenceDocSuggestion struct {
	SlotKey      string `json:"slot_key"`
	Label        string `json:"label"`
	Reason       string `json:"reason"`
	AlreadyAdded bool   `json:"already_added"`
}

// TariffSnapshotInput holds validated server-side context for saving an audit snapshot.
type TariffSnapshotInput struct {
	Product    models.LeadProduct
	FirmID     uint
	Origin     string
	Dest       string
	Note       string
	Actor      ledger.ActorContext
	AppliedKey string // "", "mfn", or "fta"
}

// ApplyTariffToPnLResult is returned after updating DealCosts.CustomsFees from an authoritative tariff.
type ApplyTariffToPnLResult struct {
	DealCosts           models.DealCosts      `json:"deal_costs"`
	Snapshot            models.TariffSnapshot `json:"snapshot"`
	PreviousCustomsFees float64               `json:"previous_customs_fees"`
	NewCustomsFees      float64               `json:"new_customs_fees"`
	RatePercent         float64               `json:"rate_percent"`
	RateType            string                `json:"rate_type"` // "mfn" | "fta"
	DealValue           float64               `json:"deal_value"`
	Currency            string                `json:"currency"`
	SourceLabel         string                `json:"source_label"`
}

func computeTariffSnapshotHash(s *models.TariffSnapshot) string {
	payload := struct {
		ProductID          uint     `json:"product_id"`
		OriginCountry      string   `json:"origin_country"`
		DestinationCountry string   `json:"destination_country"`
		HsCode             string   `json:"hs_code"`
		NationalHSCode     string   `json:"national_hs_code"`
		DutyKind           string   `json:"duty_kind"`
		FTADutyKind        string   `json:"fta_duty_kind"`
		MFNRatePercent     *float64 `json:"mfn_rate_percent"`
		FTARatePercent     *float64 `json:"fta_rate_percent"`
		RawMFNText         string   `json:"raw_mfn_text"`
		RawFTAText         string   `json:"raw_fta_text"`
		AppliedRateType    string   `json:"applied_rate_type"`
		AppliedDutyAmount  *float64 `json:"applied_duty_amount"`
		DealValue          float64  `json:"deal_value"`
		Currency           string   `json:"currency"`
		Source             string   `json:"source"`
		DataYear           int      `json:"data_year"`
		FTAName            string   `json:"fta_name"`
		CapturedAt         string   `json:"captured_at"`
	}{
		ProductID:          s.ProductID,
		OriginCountry:      s.OriginCountry,
		DestinationCountry: s.DestinationCountry,
		HsCode:             s.HsCode,
		NationalHSCode:     s.NationalHSCode,
		DutyKind:           s.DutyKind,
		FTADutyKind:        s.FTADutyKind,
		MFNRatePercent:     s.MFNRatePercent,
		FTARatePercent:     s.FTARatePercent,
		RawMFNText:         s.RawMFNText,
		RawFTAText:         s.RawFTAText,
		AppliedRateType:    s.AppliedRateType,
		AppliedDutyAmount:  s.AppliedDutyAmount,
		DealValue:          s.DealValue,
		Currency:           s.Currency,
		Source:             s.Source,
		DataYear:           s.DataYear,
		FTAName:            s.FTAName,
		CapturedAt:         s.CreatedAt.UTC().Format(time.RFC3339),
	}
	b, _ := json.Marshal(payload)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func resolveDealInvoiceValue(p models.LeadProduct) (float64, string) {
	unitPrice := p.TargetPrice
	currency := strings.ToUpper(strings.TrimSpace(p.TargetCurrency))
	if unitPrice <= 0 {
		unitPrice = p.EstimatedUnitCost
		if cur := strings.ToUpper(strings.TrimSpace(p.UnitCostCurrency)); cur != "" {
			currency = cur
		}
	}
	if currency == "" {
		currency = "USD"
	}
	return p.EstimatedQty * unitPrice, currency
}

// buildChecklistSuggestions maps intelligence NTM/FTA findings strictly to REAL canonical
// doccatalog slot keys, scopes country-specific permits by destination country, guards against
// wrong HS-chapter matches (e.g., live animals HS 01 never get plant phytosanitary or factory CoC),
// and marks slots already active on the deal.
func buildChecklistSuggestions(destISO, hsCode string, existingCustomSlots datatypes.JSON, matrix *compliance.ComplianceMatrix, ftaRes *TradeIntelligenceResult, ntbs []string) []ProductIntelligenceDocSuggestion {
	dest := strings.ToUpper(strings.TrimSpace(destISO))
	cleanHS := reNonDigits.ReplaceAllString(strings.TrimSpace(hsCode), "")
	hsChapter := ""
	if len(cleanHS) >= 2 {
		hsChapter = cleanHS[:2]
	}
	existing := make(map[string]bool)
	for _, raw := range parseStringSliceJSON(existingCustomSlots) {
		existing[doccatalog.ResolveCanonicalSlot(raw)] = true
	}
	if matrix != nil {
		for _, req := range matrix.Checklist {
			if req.DocType != "" {
				existing[doccatalog.ResolveCanonicalSlot(req.DocType)] = true
			}
		}
	}

	var corpusBuilder strings.Builder
	if ftaRes != nil && ftaRes.FTA != nil && ftaRes.FTA.Certificate != "" {
		corpusBuilder.WriteString(" " + strings.ToLower(ftaRes.FTA.Certificate))
	}
	for _, n := range ntbs {
		corpusBuilder.WriteString(" " + strings.ToLower(n))
	}
	corpus := corpusBuilder.String()
	if strings.TrimSpace(corpus) == "" {
		return []ProductIntelligenceDocSuggestion{}
	}

	type matcher struct {
		slotKey         string
		destOnly        []string // optional ISO-2 allowlist so country-specific permits never leak to other countries
		blockedChapters []string // HS2 chapters where this document never applies (e.g. live animals != plant phyto)
		keywords        []string
		reason          string
	}
	matchers := []matcher{
		{"certificate_of_origin", nil, nil, []string{"certificate of origin", "cepa", "form ai", "form e", "eur.1", "coo"}, "Required to claim preferential FTA duty rate"},
		{"rex_statement", []string{"AT", "BE", "BG", "HR", "CY", "CZ", "DK", "EE", "FI", "FR", "DE", "GR", "HU", "IE", "IT", "LV", "LT", "LU", "MT", "NL", "PL", "PT", "RO", "SK", "SI", "ES", "SE"}, nil, []string{"rex", "registered exporter"}, "EU Registered Exporter origin declaration"},
		{"phytosanitary", nil, []string{"01", "02", "03", "04", "05"}, []string{"phytosanitary", "plant quarantine", "plant health", "aphis", "pqis"}, "SPS plant-health clearance requirement"},
		{"health_cert", nil, nil, []string{"health cert", "veterinary", "food safety", "sanitary"}, "Food / animal health import clearance"},
		{"halal_cert", nil, nil, []string{"halal"}, "Destination religious/food compliance certificate"},
		{"fumigation_cert", nil, []string{"01", "02", "03", "04"}, []string{"fumigat", "methyl bromide", "ispm-15", "ispm 15"}, "Pest-free fumigation proof for cargo/packaging"},
		{"wood_packaging_declaration", nil, nil, []string{"ispm-15", "ispm 15", "wood packaging", "wooden pallet", "dunnage"}, "Wood packaging heat-treatment declaration"},
		{"coa", nil, []string{"01"}, []string{"residue", "mrl", "aflatoxin", "analysis", "coa", "lab test"}, "Lab purity / MRL certificate of analysis"},
		{"certificate_of_conformity", nil, []string{"01", "02", "03", "04", "05"}, []string{"certificate of conformity", "esma", "ukca", "ce mark"}, "Product conformity / standards compliance proof"},
		{"saber_coc", []string{"SA"}, nil, []string{"saber", "saso"}, "Saudi SABER conformity certificate"},
		{"uae_import_permit", []string{"AE"}, nil, []string{"uae", "moccae", "import permit"}, "UAE prior import permit"},
		{"nafeza_acid", []string{"EG"}, nil, []string{"nafeza", "acid"}, "Egypt NAFEZA advance cargo ID"},
		{"daff_biosecurity_permit", []string{"AU"}, nil, []string{"daff", "bicon", "biosecurity"}, "Australia biosecurity import permit"},
		{"eu_cbam_report", []string{"AT", "BE", "BG", "HR", "CY", "CZ", "DK", "EE", "FI", "FR", "DE", "GR", "HU", "IE", "IT", "LV", "LT", "LU", "MT", "NL", "PL", "PT", "RO", "SK", "SI", "ES", "SE"}, nil, []string{"cbam", "carbon border"}, "EU Carbon Border Adjustment report"},
		{"eudr_due_diligence", []string{"AT", "BE", "BG", "HR", "CY", "CZ", "DK", "EE", "FI", "FR", "DE", "GR", "HU", "IE", "IT", "LV", "LT", "LU", "MT", "NL", "PL", "PT", "RO", "SK", "SI", "ES", "SE"}, nil, []string{"eudr", "deforestation"}, "EU deforestation-free due diligence statement"},
		{"un383_test_summary", nil, nil, []string{"un 38.3", "un38.3", "lithium"}, "Lithium battery transport test summary"},
		{"gmp_certificate", nil, []string{"01"}, []string{"gmp", "good manufacturing"}, "Good Manufacturing Practice certificate"},
		{"mill_test_cert", nil, nil, []string{"mill test", "en 10204", "mtc"}, "Metallurgical mill test certificate"},
		{"inspection_cert", nil, nil, []string{"pre-shipment inspection", "sgs", "intertek", "bureau veritas"}, "Third-party pre-shipment inspection proof"},
	}

	seen := make(map[string]bool)
	out := make([]ProductIntelligenceDocSuggestion, 0)
	for _, m := range matchers {
		if len(m.blockedChapters) > 0 && hsChapter != "" {
			blocked := false
			for _, ch := range m.blockedChapters {
				if ch == hsChapter {
					blocked = true
					break
				}
			}
			if blocked {
				continue
			}
		}
		if len(m.destOnly) > 0 && dest != "" {
			allowed := false
			for _, d := range m.destOnly {
				if d == dest {
					allowed = true
					break
				}
			}
			if !allowed {
				continue
			}
		}
		hit := false
		for _, kw := range m.keywords {
			if strings.Contains(corpus, kw) {
				hit = true
				break
			}
		}
		if !hit {
			continue
		}
		canon := doccatalog.ResolveCanonicalSlot(m.slotKey)
		if seen[canon] {
			continue
		}
		desc := doccatalog.Resolve(canon)
		if desc == nil {
			continue
		}
		seen[canon] = true
		out = append(out, ProductIntelligenceDocSuggestion{
			SlotKey:      canon,
			Label:        desc.Label,
			Reason:       m.reason,
			AlreadyAdded: existing[canon],
		})
	}
	return out
}

// ListTariffSnapshots returns append-only audit snapshots for a deal newest-first.
func (s *ProductIntelligenceService) ListTariffSnapshots(productID uint) ([]models.TariffSnapshot, error) {
	if s.db == nil {
		return []models.TariffSnapshot{}, nil
	}
	var items []models.TariffSnapshot
	if err := s.db.Where("product_id = ?", productID).Order("created_at DESC, id DESC").Limit(50).Find(&items).Error; err != nil {
		return nil, err
	}
	if items == nil {
		items = []models.TariffSnapshot{}
	}
	return items, nil
}

// SaveTariffSnapshot captures an immutable, SHA-256-hashed tariff snapshot from the server's
// authoritative FtaService (cached-first or live lookup) and logs an immutable COMPLIANCE_AUDIT entry.
func (s *ProductIntelligenceService) SaveTariffSnapshot(in TariffSnapshotInput) (*models.TariffSnapshot, error) {
	if s.db == nil {
		return nil, errors.New("database unavailable")
	}
	if s.fta == nil {
		return nil, errors.New("tariff intelligence service unavailable")
	}

	hsClean := nonDigitFTARegex.ReplaceAllString(strings.TrimSpace(in.Product.HsCode), "")
	dealVal, currency := resolveDealInvoiceValue(in.Product)

	var ftaRes *TradeIntelligenceResult
	if hsClean != "" {
		req := TradeIntelligenceRequest{
			OriginISO:     in.Origin,
			DestISO:       in.Dest,
			HSCode:        hsClean,
			ShipmentValue: dealVal,
			Currency:      currency,
		}
		if cached := s.fta.GetCachedTradeIntelligence(req); cached != nil && cached.Found && cached.Data != nil {
			ftaRes = cached.Data
		} else {
			res, err := s.fta.LookupTradeIntelligence(req)
			if err != nil {
				return nil, fmt.Errorf("failed to resolve tariff quote: %w", err)
			}
			ftaRes = res
		}
	}

	snap := s.buildSnapshotFromResult(in, hsClean, dealVal, currency, ftaRes, nil)
	if err := s.db.Create(snap).Error; err != nil {
		return nil, err
	}

	ledgerSvc := NewDealLedgerService(s.db)
	summary := fmt.Sprintf("Saved tariff audit snapshot (%s → %s, HS %s, %s)", snap.OriginCountry, snap.DestinationCountry, firstNonEmpty(snap.NationalHSCode, snap.HsCode), firstNonEmpty(snap.SourceLabel, snap.Source))
	if snap.RawMFNText != "" {
		summary += fmt.Sprintf(" · MFN %s", snap.RawMFNText)
	}
	_, _ = ledgerSvc.AppendEvent(AppendLedgerEventInput{
		ProductID:        in.Product.ID,
		StageID:          in.Product.PipelineStage,
		EventClass:       models.EventClassComplianceAudit,
		Visibility:       models.VisibilityComplianceLocked,
		Platform:         "System",
		ActivityType:     "Tariff Snapshot",
		Direction:        "INTERNAL",
		Outcome:          "RECORDED",
		Summary:          summary,
		Remarks:          snap.Note,
		LinkedEntityType: "tariff_snapshot",
		LinkedEntityID:   &snap.ID,
		Actor:            in.Actor,
	})
	return snap, nil
}

// ApplyTariffToPnL server-authoritatively calculates estimated import duty from an authoritative
// ad-valorem/free tariff rate, updates DealCosts.CustomsFees, saves an immutable TariffSnapshot,
// and appends a SYSTEM_DIFF event into the hash-chained deal ledger.
func (s *ProductIntelligenceService) ApplyTariffToPnL(in TariffSnapshotInput, rateType string) (*ApplyTariffToPnLResult, error) {
	if s.db == nil {
		return nil, errors.New("database unavailable")
	}
	if s.fta == nil {
		return nil, errors.New("tariff intelligence service unavailable")
	}

	rt := strings.ToLower(strings.TrimSpace(rateType))
	if rt != "mfn" && rt != "fta" {
		rt = "mfn"
	}

	hsClean := nonDigitFTARegex.ReplaceAllString(strings.TrimSpace(in.Product.HsCode), "")
	if hsClean == "" {
		return nil, errors.New("HS code is required before applying customs duty to P&L")
	}
	dealVal, currency := resolveDealInvoiceValue(in.Product)
	if dealVal <= 0 {
		return nil, errors.New("deal must have quantity and price greater than 0 before applying duty to P&L")
	}

	req := TradeIntelligenceRequest{
		OriginISO:     in.Origin,
		DestISO:       in.Dest,
		HSCode:        hsClean,
		ShipmentValue: dealVal,
		Currency:      currency,
	}
	var ftaRes *TradeIntelligenceResult
	if cached := s.fta.GetCachedTradeIntelligence(req); cached != nil && cached.Found && cached.Data != nil {
		ftaRes = cached.Data
	} else {
		res, err := s.fta.LookupTradeIntelligence(req)
		if err != nil {
			return nil, fmt.Errorf("failed to resolve tariff quote: %w", err)
		}
		ftaRes = res
	}
	if ftaRes == nil || ftaRes.FTA == nil {
		return nil, errors.New("no tariff data available for this corridor")
	}

	fta := ftaRes.FTA
	var chosenRate float64
	var chosenSource, chosenKind string
	if rt == "fta" {
		chosenRate = fta.FTARate
		chosenSource = fta.FTARateSource
		chosenKind = fta.FTADutyKind
	} else {
		chosenRate = fta.MFNRate
		chosenSource = fta.RateSource
		chosenKind = fta.DutyKind
	}

	if !isAuthoritativeTariffSource(chosenSource) {
		return nil, fmt.Errorf("cannot apply %s rate to P&L because its source (%s) is not verified live/official", strings.ToUpper(rt), firstNonEmpty(chosenSource, "unavailable"))
	}
	if chosenKind != "" && chosenKind != DutyKindAdValorem && chosenKind != DutyKindFree {
		return nil, fmt.Errorf("cannot auto-calculate %s duty for a %s tariff (%s) — enter exact weight/unit duty manually in Profit & Costs", strings.ToUpper(rt), chosenKind, firstNonEmpty(fta.RawMFNText, fta.RawFTAText))
	}

	newDuty := math.Round(dealVal*(chosenRate/100)*100) / 100

	var dealCosts models.DealCosts
	prevCustoms := 0.0
	err := s.db.Where("product_id = ?", in.Product.ID).First(&dealCosts).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		dealCosts = models.DealCosts{
			ProductID:   in.Product.ID,
			CustomsFees: newDuty,
			Currency:    currency,
		}
		if err := s.db.Create(&dealCosts).Error; err != nil {
			return nil, err
		}
	} else {
		prevCustoms = dealCosts.CustomsFees
		dealCosts.CustomsFees = newDuty
		if strings.TrimSpace(dealCosts.Currency) == "" {
			dealCosts.Currency = currency
		}
		if err := s.db.Save(&dealCosts).Error; err != nil {
			return nil, err
		}
	}

	in.AppliedKey = rt
	snap := s.buildSnapshotFromResult(in, hsClean, dealVal, currency, ftaRes, &newDuty)
	if err := s.db.Create(snap).Error; err != nil {
		return nil, err
	}

	diffBytes, _ := json.Marshal([]map[string]any{
		{
			"field": "customs_fees",
			"old":   prevCustoms,
			"new":   newDuty,
		},
	})
	ledgerSvc := NewDealLedgerService(s.db)
	_, _ = ledgerSvc.AppendEvent(AppendLedgerEventInput{
		ProductID:        in.Product.ID,
		StageID:          in.Product.PipelineStage,
		EventClass:       models.EventClassSystemDiff,
		Visibility:       models.VisibilityComplianceLocked,
		Platform:         "System",
		ActivityType:     "Tariff Applied to P&L",
		Direction:        "INTERNAL",
		Outcome:          "UPDATED",
		Summary:          fmt.Sprintf("Applied %s duty (%.2f%% from %s) to Profit & Costs: %s %.2f → %s %.2f", strings.ToUpper(rt), chosenRate, firstNonEmpty(snap.SourceLabel, snap.Source), currency, prevCustoms, currency, newDuty),
		Remarks:          snap.Note,
		LinkedEntityType: "tariff_snapshot",
		LinkedEntityID:   &snap.ID,
		DiffJSON:         string(diffBytes),
		Actor:            in.Actor,
	})

	return &ApplyTariffToPnLResult{
		DealCosts:           dealCosts,
		Snapshot:            *snap,
		PreviousCustomsFees: prevCustoms,
		NewCustomsFees:      newDuty,
		RatePercent:         chosenRate,
		RateType:            rt,
		DealValue:           dealVal,
		Currency:            currency,
		SourceLabel:         snap.SourceLabel,
	}, nil
}

func (s *ProductIntelligenceService) buildSnapshotFromResult(
	in TariffSnapshotInput,
	hsClean string,
	dealVal float64,
	currency string,
	ftaRes *TradeIntelligenceResult,
	appliedDuty *float64,
) *models.TariffSnapshot {
	snap := &models.TariffSnapshot{
		ProductID:          in.Product.ID,
		FirmID:             in.FirmID,
		CapturedByUserID:   in.Actor.UserID,
		CapturedByName:     in.Actor.Name,
		OriginCountry:      in.Origin,
		DestinationCountry: in.Dest,
		HsCode:             hsClean,
		DutyKind:           DutyKindUnknown,
		AppliedRateType:    in.AppliedKey,
		AppliedDutyAmount:  appliedDuty,
		DealValue:          dealVal,
		Currency:           currency,
		Source:             TariffSourceUnavail,
		Note:               strings.TrimSpace(in.Note),
		FootnotesJSON:      datatypes.JSON([]byte("[]")),
		CreatedAt:          time.Now().UTC(),
	}
	if ftaRes != nil && ftaRes.FTA != nil {
		f := ftaRes.FTA
		snap.NationalHSCode = f.NationalHSCode
		snap.DutyKind = firstNonEmpty(f.DutyKind, DutyKindUnknown)
		snap.FTADutyKind = f.FTADutyKind
		snap.RawMFNText = f.RawMFNText
		snap.RawFTAText = f.RawFTAText
		snap.Source = firstNonEmpty(f.RateSource, TariffSourceUnavail)
		snap.SourceLabel = f.SourceLabel
		snap.DataYear = ftaRes.DataYear
		snap.FTAName = f.Name
		snap.ProgramMatched = f.ProgramMatched
		snap.CertificateRequired = f.Certificate
		mfnNumericOK := f.DutyKind == "" || f.DutyKind == DutyKindAdValorem || f.DutyKind == DutyKindFree
		if f.RateSource != TariffSourceUnavail && mfnNumericOK {
			v := f.MFNRate
			snap.MFNRatePercent = &v
		}
		ftaNumericOK := f.FTADutyKind == "" || f.FTADutyKind == DutyKindAdValorem || f.FTADutyKind == DutyKindFree
		if f.FTARateSource != TariffSourceUnavail && ftaNumericOK {
			v := f.FTARate
			snap.FTARatePercent = &v
		}
		if len(f.TariffFootnotes) > 0 {
			if raw, err := json.Marshal(f.TariffFootnotes); err == nil {
				snap.FootnotesJSON = datatypes.JSON(raw)
			}
		}
	}
	snap.SnapshotSHA256 = computeTariffSnapshotHash(snap)
	return snap
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}
