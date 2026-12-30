package handler

import (
	"math"
	"sort"
	"strings"

	"exim-backend/internal/models"
)

type dealMarginSnapshot struct {
	ProductID       uint    `json:"product_id"`
	ProductPublicID string  `json:"product_public_id"`
	LeadID          uint    `json:"lead_id"`
	LeadPublicID    string  `json:"lead_public_id"`
	DealNumber      int     `json:"deal_number"`
	ProductName     string  `json:"product_name"`
	ProfitUSD       float64 `json:"profit_usd"`
	MarginPct       float64 `json:"margin_pct"`
}

type uncostedDealRef struct {
	ProductID       uint    `json:"product_id"`
	ProductPublicID string  `json:"product_public_id"`
	LeadID          uint    `json:"lead_id"`
	LeadPublicID    string  `json:"lead_public_id"`
	DealNumber      int     `json:"deal_number"`
	ProductName     string  `json:"product_name"`
	SalesUSD        float64 `json:"sales_usd"`
	SalesLocal      float64 `json:"sales_local"`
}

type overrunDealRef struct {
	ProductID       uint    `json:"product_id"`
	ProductPublicID string  `json:"product_public_id"`
	LeadID          uint    `json:"lead_id"`
	LeadPublicID    string  `json:"lead_public_id"`
	DealNumber      int     `json:"deal_number"`
	ProductName     string  `json:"product_name"`
	OverrunUSD      float64 `json:"overrun_usd"`
	OverrunLocal    float64 `json:"overrun_local"`
}

// dealBucketIntel tracks costed P&L, 7-category costs, uncosted sales, and
// quote-vs-actual variance in both USD and firm local currency for one bucket (Closed or Open).
type dealBucketIntel struct {
	count         int
	revenue       float64
	costs         float64
	goodsUSD      float64
	freightUSD    float64
	insuranceUSD  float64
	inspectionUSD float64
	customsUSD    float64
	bankUSD       float64
	otherUSD      float64

	revenueLocal    float64
	costsLocal      float64
	goodsLocal      float64
	freightLocal    float64
	insuranceLocal  float64
	inspectionLocal float64
	customsLocal    float64
	bankLocal       float64
	otherLocal      float64

	uncostedCount      int
	uncostedSalesUSD   float64
	uncostedSalesLocal float64
	uncostedDeals      []uncostedDealRef

	dealsWithActuals     int
	overrunDealsCount    int
	quotedOnActuals      float64
	actualTotalUSD       float64
	quotedOnActualsLocal float64
	actualTotalLocal     float64
	overrunDeals         []overrunDealRef

	lockedFXCount   int
	lockedFXDateMin string
	lockedFXDateMax string
}

func effectiveCostItem(actual, budget float64) float64 {
	if actual > 0 {
		return actual
	}
	return budget
}

func effectiveDealCostsBreakdown(c models.DealCosts) (goods, freight, insurance, inspection, customs, bank, other, total float64) {
	goods = effectiveCostItem(c.ActualCostOfGoods, c.CostOfGoods)
	freight = effectiveCostItem(c.ActualFreightCost, c.FreightCost)
	insurance = effectiveCostItem(c.ActualInsuranceCost, c.InsuranceCost)
	inspection = effectiveCostItem(c.ActualInspectionFees, c.InspectionFees)
	customs = effectiveCostItem(c.ActualCustomsFees, c.CustomsFees)
	bank = effectiveCostItem(c.ActualBankCharges, c.BankCharges)
	other = effectiveCostItem(c.ActualOtherCosts, c.OtherCosts)
	total = goods + freight + insurance + inspection + customs + bank + other
	return
}

func (b *dealBucketIntel) recordLockMeta(p models.LeadProduct, usedLocked bool) {
	if !usedLocked {
		return
	}
	b.lockedFXCount++
	if p.ClosingFxLockedAt != nil && !p.ClosingFxLockedAt.IsZero() {
		day := p.ClosingFxLockedAt.UTC().Format("2006-01-02")
		if b.lockedFXDateMin == "" || day < b.lockedFXDateMin {
			b.lockedFXDateMin = day
		}
		if b.lockedFXDateMax == "" || day > b.lockedFXDateMax {
			b.lockedFXDateMax = day
		}
	}
}

func (b *dealBucketIntel) recordCosted(lead models.Lead, p models.LeadProduct, c models.DealCosts, revUSD, effCostsUSD, quotedCostsUSD, costRate, localFXRate float64, usedLocked bool) {
	b.count++
	b.revenue += revUSD
	b.costs += effCostsUSD
	b.revenueLocal += revUSD * localFXRate
	b.costsLocal += effCostsUSD * localFXRate
	b.recordLockMeta(p, usedLocked)

	goods, freight, insurance, inspection, customs, bank, other, _ := effectiveDealCostsBreakdown(c)
	gUSD := goods * costRate
	fUSD := freight * costRate
	iUSD := insurance * costRate
	insUSD := inspection * costRate
	cusUSD := customs * costRate
	bkUSD := bank * costRate
	oUSD := other * costRate

	b.goodsUSD += gUSD
	b.freightUSD += fUSD
	b.insuranceUSD += iUSD
	b.inspectionUSD += insUSD
	b.customsUSD += cusUSD
	b.bankUSD += bkUSD
	b.otherUSD += oUSD

	b.goodsLocal += gUSD * localFXRate
	b.freightLocal += fUSD * localFXRate
	b.insuranceLocal += iUSD * localFXRate
	b.inspectionLocal += insUSD * localFXRate
	b.customsLocal += cusUSD * localFXRate
	b.bankLocal += bkUSD * localFXRate
	b.otherLocal += oUSD * localFXRate

	sumActual := c.ActualCostOfGoods + c.ActualFreightCost + c.ActualInsuranceCost +
		c.ActualInspectionFees + c.ActualCustomsFees + c.ActualBankCharges + c.ActualOtherCosts
	if sumActual > 0 && quotedCostsUSD > 0 {
		actualUSD := sumActual * costRate
		b.dealsWithActuals++
		b.quotedOnActuals += quotedCostsUSD
		b.actualTotalUSD += actualUSD
		b.quotedOnActualsLocal += quotedCostsUSD * localFXRate
		b.actualTotalLocal += actualUSD * localFXRate
		if actualUSD > quotedCostsUSD+0.01 {
			overrunUSD := actualUSD - quotedCostsUSD
			b.overrunDealsCount++
			b.overrunDeals = append(b.overrunDeals, overrunDealRef{
				ProductID:       p.ID,
				ProductPublicID: p.PublicID,
				LeadID:          lead.ID,
				LeadPublicID:    lead.PublicID,
				DealNumber:      p.DealNumber,
				ProductName:     p.ProductName,
				OverrunUSD:      round2(overrunUSD),
				OverrunLocal:    round2(overrunUSD * localFXRate),
			})
		}
	}
}

func (b *dealBucketIntel) recordUncosted(lead models.Lead, p models.LeadProduct, revUSD, localFXRate float64, usedLocked bool) {
	b.uncostedCount++
	if revUSD > 0 {
		b.uncostedSalesUSD += revUSD
		b.uncostedSalesLocal += revUSD * localFXRate
	}
	b.recordLockMeta(p, usedLocked)
	b.uncostedDeals = append(b.uncostedDeals, uncostedDealRef{
		ProductID:       p.ID,
		ProductPublicID: p.PublicID,
		LeadID:          lead.ID,
		LeadPublicID:    lead.PublicID,
		DealNumber:      p.DealNumber,
		ProductName:     p.ProductName,
		SalesUSD:        round2(revUSD),
		SalesLocal:      round2(revUSD * localFXRate),
	})
}

func (b *dealBucketIntel) toMap() map[string]interface{} {
	profit := b.revenue - b.costs
	profitLocal := b.revenueLocal - b.costsLocal
	margin := 0.0
	if b.revenue > 0 {
		margin = (profit / b.revenue) * 100
	}
	otherCost := b.freightUSD + b.insuranceUSD + b.inspectionUSD + b.customsUSD + b.bankUSD + b.otherUSD
	otherCostLocal := b.freightLocal + b.insuranceLocal + b.inspectionLocal + b.customsLocal + b.bankLocal + b.otherLocal
	varianceUSD := b.actualTotalUSD - b.quotedOnActuals
	varianceLocal := b.actualTotalLocal - b.quotedOnActualsLocal
	variancePct := 0.0
	if b.quotedOnActuals > 0 {
		variancePct = (varianceUSD / b.quotedOnActuals) * 100
	}

	topUncosted := make([]uncostedDealRef, len(b.uncostedDeals))
	copy(topUncosted, b.uncostedDeals)
	sort.Slice(topUncosted, func(i, j int) bool {
		if topUncosted[i].SalesUSD != topUncosted[j].SalesUSD {
			return topUncosted[i].SalesUSD > topUncosted[j].SalesUSD
		}
		return topUncosted[i].ProductID < topUncosted[j].ProductID
	})
	if len(topUncosted) > 5 {
		topUncosted = topUncosted[:5]
	}

	topOverrun := make([]overrunDealRef, len(b.overrunDeals))
	copy(topOverrun, b.overrunDeals)
	sort.Slice(topOverrun, func(i, j int) bool {
		if topOverrun[i].OverrunUSD != topOverrun[j].OverrunUSD {
			return topOverrun[i].OverrunUSD > topOverrun[j].OverrunUSD
		}
		return topOverrun[i].ProductID < topOverrun[j].ProductID
	})
	if len(topOverrun) > 3 {
		topOverrun = topOverrun[:3]
	}

	return map[string]interface{}{
		"count":                b.count,
		"revenue":              round2(b.revenue),
		"revenue_local":        round2(b.revenueLocal),
		"costs":                round2(b.costs),
		"costs_local":          round2(b.costsLocal),
		"goods_cost":           round2(b.goodsUSD),
		"goods_cost_local":     round2(b.goodsLocal),
		"other_cost":           round2(otherCost),
		"other_cost_local":     round2(otherCostLocal),
		"profit":               round2(profit),
		"profit_local":         round2(profitLocal),
		"margin":               round2(margin),
		"uncosted_count":       b.uncostedCount,
		"uncosted_sales_usd":   round2(b.uncostedSalesUSD),
		"uncosted_sales_local": round2(b.uncostedSalesLocal),
		"uncosted_deals":       topUncosted,
		"locked_fx_count":      b.lockedFXCount,
		"locked_fx_date_min":   b.lockedFXDateMin,
		"locked_fx_date_max":   b.lockedFXDateMax,
		"breakdown": map[string]interface{}{
			"goods":      round2(b.goodsUSD),
			"freight":    round2(b.freightUSD),
			"insurance":  round2(b.insuranceUSD),
			"inspection": round2(b.inspectionUSD),
			"customs":    round2(b.customsUSD),
			"bank":       round2(b.bankUSD),
			"other":      round2(b.otherUSD),
		},
		"breakdown_local": map[string]interface{}{
			"goods":      round2(b.goodsLocal),
			"freight":    round2(b.freightLocal),
			"insurance":  round2(b.insuranceLocal),
			"inspection": round2(b.inspectionLocal),
			"customs":    round2(b.customsLocal),
			"bank":       round2(b.bankLocal),
			"other":      round2(b.otherLocal),
		},
		"actual_variance": map[string]interface{}{
			"deals_with_actuals":  b.dealsWithActuals,
			"overrun_deals_count": b.overrunDealsCount,
			"variance_usd":        round2(varianceUSD),
			"variance_local":      round2(varianceLocal),
			"variance_pct":        round2(variancePct),
			"overrun_deals":       topOverrun,
		},
	}
}

// financialIntelAccumulator aggregates Closed and Open P&L splits, payment risk,
// margin health, and standout deals.
type financialIntelAccumulator struct {
	closed dealBucketIntel
	open   dealBucketIntel

	securedUSD          float64
	securedCount        int
	creditExposureUSD   float64
	creditExposureCount int

	healthyCount            int
	thinCount               int
	lossCount               int
	complianceBlockedProfit float64
	complianceBlockedCount  int

	marginSnapshots []dealMarginSnapshot
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func isPaymentSecured(p models.LeadProduct) bool {
	pm := strings.ToUpper(strings.TrimSpace(p.PaymentMethod))
	isLC := pm == "LC" || pm == "L/C" || strings.Contains(pm, "LETTER OF CREDIT")
	return isLC || p.PaymentVerifiedAt != nil || p.BalancePaymentConfirmed
}

func (f *financialIntelAccumulator) recordActivePaymentRisk(p models.LeadProduct, revUSD float64) {
	if revUSD <= 0 {
		return
	}
	if isPaymentSecured(p) {
		f.securedUSD += revUSD
		f.securedCount++
	} else {
		f.creditExposureUSD += revUSD
		f.creditExposureCount++
	}
}

func resolveDealLocalFXRate(p models.LeadProduct, isClosed bool, localCurrency string, liveRateFromUSD float64) (float64, bool) {
	if localCurrency == "" || localCurrency == "USD" {
		return 1.0, false
	}
	if isClosed && p.ClosingFxRate != nil && *p.ClosingFxRate > 0 && strings.EqualFold(strings.TrimSpace(p.ClosingFxCurrency), localCurrency) {
		return *p.ClosingFxRate, true
	}
	if liveRateFromUSD > 0 {
		return liveRateFromUSD, false
	}
	return 1.0, false
}

func (f *financialIntelAccumulator) recordMissingCostDeal(lead models.Lead, p models.LeadProduct, revUSD, localFXRate float64) {
	f.open.recordUncosted(lead, p, revUSD, localFXRate, false)
}

func (f *financialIntelAccumulator) recordUncostedClosedDeal(lead models.Lead, p models.LeadProduct, revUSD, localFXRate float64, usedLocked bool) {
	f.closed.recordUncosted(lead, p, revUSD, localFXRate, usedLocked)
}

func (f *financialIntelAccumulator) recordCostedDeal(
	lead models.Lead,
	p models.LeadProduct,
	isActive bool,
	isClosed bool,
	revUSD float64,
	hasValidRev bool,
	effCostsUSD float64,
	quotedCostsUSD float64,
	costRate float64,
	localFXRate float64,
	usedLocked bool,
) {
	if isActive {
		f.open.recordCosted(lead, p, p.Costs, revUSD, effCostsUSD, quotedCostsUSD, costRate, localFXRate, false)
	} else if isClosed {
		f.closed.recordCosted(lead, p, p.Costs, revUSD, effCostsUSD, quotedCostsUSD, costRate, localFXRate, usedLocked)
	}

	if hasValidRev && revUSD > 0 {
		profit := revUSD - effCostsUSD
		margin := (profit / revUSD) * 100
		if margin > 15 {
			f.healthyCount++
		} else if margin >= 0 {
			f.thinCount++
		} else {
			f.lossCount++
		}

		if isActive {
			oc := strings.ToUpper(strings.TrimSpace(p.OverallComplianceStatus))
			if oc == "POSSIBLE" || oc == "MATCH" {
				f.complianceBlockedProfit += profit
				f.complianceBlockedCount++
			}
		}

		f.marginSnapshots = append(f.marginSnapshots, dealMarginSnapshot{
			ProductID:       p.ID,
			ProductPublicID: p.PublicID,
			LeadID:          lead.ID,
			LeadPublicID:    lead.PublicID,
			DealNumber:      p.DealNumber,
			ProductName:     p.ProductName,
			ProfitUSD:       round2(profit),
			MarginPct:       round2(margin),
		})
	}
}

func (f *financialIntelAccumulator) buildPayload(hideCosts bool) map[string]interface{} {
	paymentRisk := map[string]interface{}{
		"secured_usd":           round2(f.securedUSD),
		"secured_count":         f.securedCount,
		"credit_exposure_usd":   round2(f.creditExposureUSD),
		"credit_exposure_count": f.creditExposureCount,
	}

	if hideCosts {
		return map[string]interface{}{
			"payment_risk": paymentRisk,
		}
	}

	goodsTotal := f.closed.goodsUSD + f.open.goodsUSD
	freightTotal := f.closed.freightUSD + f.open.freightUSD
	insuranceTotal := f.closed.insuranceUSD + f.open.insuranceUSD
	inspectionTotal := f.closed.inspectionUSD + f.open.inspectionUSD
	customsTotal := f.closed.customsUSD + f.open.customsUSD
	bankTotal := f.closed.bankUSD + f.open.bankUSD
	otherTotal := f.closed.otherUSD + f.open.otherUSD

	dealsWithActuals := f.closed.dealsWithActuals + f.open.dealsWithActuals
	overrunCount := f.closed.overrunDealsCount + f.open.overrunDealsCount
	quotedOnActuals := f.closed.quotedOnActuals + f.open.quotedOnActuals
	actualTotal := f.closed.actualTotalUSD + f.open.actualTotalUSD
	varianceUSD := actualTotal - quotedOnActuals
	variancePct := 0.0
	if quotedOnActuals > 0 {
		variancePct = (varianceUSD / quotedOnActuals) * 100
	}

	var bestDeal *dealMarginSnapshot
	var worstDeal *dealMarginSnapshot
	if len(f.marginSnapshots) > 0 {
		b := f.marginSnapshots[0]
		w := f.marginSnapshots[0]
		for _, snap := range f.marginSnapshots[1:] {
			if snap.MarginPct > b.MarginPct || (snap.MarginPct == b.MarginPct && snap.ProfitUSD > b.ProfitUSD) {
				b = snap
			}
			if snap.MarginPct < w.MarginPct || (snap.MarginPct == w.MarginPct && snap.ProfitUSD < w.ProfitUSD) {
				w = snap
			}
		}
		bestDeal = &b
		if len(f.marginSnapshots) >= 2 && w.ProductID != b.ProductID {
			worstDeal = &w
		} else if len(f.marginSnapshots) == 1 && w.MarginPct < 0 {
			worstDeal = &w
		}
	}

	return map[string]interface{}{
		"realized":  f.closed.toMap(),
		"projected": f.open.toMap(),
		"cost_breakdown": map[string]interface{}{
			"goods":        round2(goodsTotal),
			"freight":      round2(freightTotal),
			"insurance":    round2(insuranceTotal),
			"inspection":   round2(inspectionTotal),
			"customs":      round2(customsTotal),
			"bank":         round2(bankTotal),
			"other":        round2(otherTotal),
			"logistics":    round2(freightTotal + insuranceTotal),
			"duties_other": round2(inspectionTotal + customsTotal + bankTotal + otherTotal),
		},
		"actual_variance": map[string]interface{}{
			"deals_with_actuals":  dealsWithActuals,
			"overrun_deals_count": overrunCount,
			"quoted_usd":          round2(quotedOnActuals),
			"actual_usd":          round2(actualTotal),
			"variance_usd":        round2(varianceUSD),
			"variance_pct":        round2(variancePct),
		},
		"payment_risk": paymentRisk,
		"margin_health": map[string]interface{}{
			"healthy_count":             f.healthyCount,
			"thin_count":                f.thinCount,
			"loss_count":                f.lossCount,
			"compliance_blocked_profit": round2(f.complianceBlockedProfit),
			"compliance_blocked_count":  f.complianceBlockedCount,
		},
		"standout_deals": map[string]interface{}{
			"best_deal":  bestDeal,
			"worst_deal": worstDeal,
		},
		"missing_costs": map[string]interface{}{
			"count":     f.open.uncostedCount,
			"value_usd": round2(f.open.uncostedSalesUSD),
		},
	}
}
