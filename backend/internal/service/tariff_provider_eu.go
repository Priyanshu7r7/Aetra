package service

import (
	"fmt"
	"strings"
	"time"

	"exim-backend/internal/models"

	"gorm.io/gorm"
)

type euTaricDBProvider struct {
	db *gorm.DB
}

func newEUTaricDBProvider(db *gorm.DB) *euTaricDBProvider {
	return &euTaricDBProvider{db: db}
}

// Lookup queries the versioned local eu_taric_lines table (valid_to IS NULL) in <2ms
// for all 27 EU member states. Prefers an origin-specific row (e.g. RU/BY/MA/US) when
// present and falls back cleanly to 1011 (ERGA OMNES third-country MFN).
func (p *euTaricDBProvider) Lookup(originISO2, destISO2, hsDigits string) (TariffQuote, bool) {
	if p == nil || p.db == nil || len(hsDigits) < 4 {
		return TariffQuote{}, false
	}
	if !p.db.Migrator().HasTable(&models.EUTaricLine{}) {
		return TariffQuote{}, false
	}

	prefix := hsDigits
	if len(prefix) > 10 {
		prefix = prefix[:10]
	}

	var rows []models.EUTaricLine
	if err := p.db.Where("taric_code LIKE ? AND valid_to IS NULL", prefix+"%").
		Order("taric_code ASC").
		Limit(100).
		Find(&rows).Error; err != nil || len(rows) == 0 {
		return TariffQuote{}, false
	}

	byCode := make(map[string][]models.EUTaricLine)
	orderedCodes := make([]string, 0)
	for _, r := range rows {
		if _, exists := byCode[r.TaricCode]; !exists {
			orderedCodes = append(orderedCodes, r.TaricCode)
		}
		byCode[r.TaricCode] = append(byCode[r.TaricCode], r)
	}
	origin := strings.ToUpper(strings.TrimSpace(originISO2))
	var chosenCode string
	var chosenMFN *models.EUTaricLine
	var originOverride *models.EUTaricLine

	// Build candidate code order: exact 10-digit code first when supplied, else ascending.
	checkOrder := orderedCodes
	if len(hsDigits) == 10 {
		if _, ok := byCode[hsDigits]; ok {
			checkOrder = []string{hsDigits}
		}
	}

	// Strictly match exact origin override OR 1011 (ERGA OMNES MFN).
	// NEVER fall back to another country's row (e.g. RU/BY 50% retaliatory duty must NEVER leak onto India!).
	for _, code := range checkOrder {
		var mfn, ov *models.EUTaricLine
		cands := byCode[code]
		for i := range cands {
			row := &cands[i]
			if row.OriginGeo == "1011" && mfn == nil {
				mfn = row
			} else if origin != "" && row.OriginGeo == origin {
				ov = row
			}
		}
		if ov != nil || mfn != nil {
			chosenCode = code
			chosenMFN = mfn
			originOverride = ov
			break
		}
	}
	if chosenCode == "" {
		// Only non-matching origin-specific rows (e.g. RU/BY) exist — fall back honestly to WITS.
		return TariffQuote{}, false
	}

	active := originOverride
	if active == nil {
		active = chosenMFN
	}

	var footnotes []string
	if len(orderedCodes) > 1 {
		prefix6 := hsDigits
		if len(prefix6) > 6 {
			prefix6 = prefix6[:6]
		}
		footnotes = appendUniqueStr(footnotes, fmt.Sprintf("Multiple EU 10-digit TARIC codes (%d lines) match HS %s — confirm final code on Access2Markets or with your EU customs broker.", len(orderedCodes), prefix6), 8)
	}
	if originOverride != nil {
		footnotes = appendUniqueStr(footnotes, fmt.Sprintf("Origin-specific EU measure applies for %s (geo %s).", origin, originOverride.OriginGeo), 8)
	}
	if strings.ToUpper(strings.TrimSpace(destISO2)) == "FR" && active.FrVatPercent != nil {
		footnotes = appendUniqueStr(footnotes, fmt.Sprintf("France standard import VAT noted in RITA schedule: %s (confirm reduced-rate eligibility).", formatPercentRaw(*active.FrVatPercent)), 8)
	} else {
		footnotes = appendUniqueStr(footnotes, "EU Common Customs Tariff MFN synced locally — verify destination country VAT and any FTA preferential origin proof on Access2Markets.", 8)
	}

	dataYear := active.ValidFrom.Year()
	if dataYear < 2000 {
		dataYear = time.Now().Year()
	}

	var hsCandidates []TariffCandidate
	if len(orderedCodes) > 1 {
		limit := len(orderedCodes)
		if limit > 20 {
			limit = 20
		}
		hsCandidates = make([]TariffCandidate, 0, limit)
		for i := 0; i < limit; i++ {
			code := orderedCodes[i]
			var pick *models.EUTaricLine
			cands := byCode[code]
			for j := range cands {
				row := &cands[j]
				if origin != "" && row.OriginGeo == origin {
					pick = row
					break
				}
				if row.OriginGeo == "1011" && pick == nil {
					pick = row
				}
			}
			if pick == nil {
				continue
			}
			hsCandidates = append(hsCandidates, TariffCandidate{
				Code:        pick.TaricCode,
				DisplayCode: formatUKCode(pick.TaricCode),
				Description: strings.TrimSpace(pick.Description),
				Language:    "fr",
				RawMFNText:  pick.DutyExpr,
				DutyKind:    pick.DutyKind,
				MFNRate:     pick.DutyRatePercent,
				Source:      TariffSourceEUTaric,
			})
		}
	}

	return TariffQuote{
		NationalCode:  formatUKCode(active.TaricCode), // 10-digit XXXX.XX.XX.XX display
		MFNRate:       active.DutyRatePercent,
		RawMFNText:    active.DutyExpr,
		DutyKind:      active.DutyKind,
		Source:        TariffSourceEUTaric,
		FTARateSource: TariffSourceUnavail,
		SourceLabel:   "Official · EU TARIC",
		DataYear:      dataYear,
		Footnotes:     footnotes,
		HSCandidates:  hsCandidates,
	}, true
}
