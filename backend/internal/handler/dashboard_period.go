package handler

import (
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"exim-backend/internal/authz"
	"exim-backend/internal/models"

	"github.com/gin-gonic/gin"
)

type dashboardPeriod struct {
	Key        string
	Month      string // YYYY-MM when Key == "month"
	Label      string
	Start      time.Time // UTC inclusive
	End        time.Time // UTC exclusive
	IsFiltered bool
}

func (p dashboardPeriod) contains(t time.Time) bool {
	if !p.IsFiltered {
		return true
	}
	u := t.UTC()
	return !u.Before(p.Start) && u.Before(p.End)
}

func parseDashboardPeriod(rawPeriod, rawMonth string, now time.Time) (dashboardPeriod, error) {
	nowUTC := now.UTC()
	p := strings.ToLower(strings.TrimSpace(rawPeriod))
	m := strings.TrimSpace(rawMonth)

	if p == "" {
		if m != "" {
			p = "month"
		} else {
			p = "all"
		}
	}

	switch p {
	case "all":
		return dashboardPeriod{Key: "all", Label: "All Time", IsFiltered: false}, nil
	case "this_month":
		start := time.Date(nowUTC.Year(), nowUTC.Month(), 1, 0, 0, 0, 0, time.UTC)
		end := start.AddDate(0, 1, 0)
		return dashboardPeriod{Key: "this_month", Month: start.Format("2006-01"), Label: start.Format("January 2006"), Start: start, End: end, IsFiltered: true}, nil
	case "last_month":
		start := time.Date(nowUTC.Year(), nowUTC.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
		end := start.AddDate(0, 1, 0)
		return dashboardPeriod{Key: "last_month", Month: start.Format("2006-01"), Label: start.Format("January 2006"), Start: start, End: end, IsFiltered: true}, nil
	case "last_3m":
		end := time.Date(nowUTC.Year(), nowUTC.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0)
		start := end.AddDate(0, -3, 0)
		return dashboardPeriod{Key: "last_3m", Label: "Last 3 Months", Start: start, End: end, IsFiltered: true}, nil
	case "this_quarter":
		qStartMonth := time.Month(((int(nowUTC.Month())-1)/3)*3 + 1)
		qNum := ((int(nowUTC.Month()) - 1) / 3) + 1
		start := time.Date(nowUTC.Year(), qStartMonth, 1, 0, 0, 0, 0, time.UTC)
		end := start.AddDate(0, 3, 0)
		return dashboardPeriod{Key: "this_quarter", Label: fmt.Sprintf("Q%d %d", qNum, nowUTC.Year()), Start: start, End: end, IsFiltered: true}, nil
	case "this_year":
		start := time.Date(nowUTC.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
		end := start.AddDate(1, 0, 0)
		return dashboardPeriod{Key: "this_year", Label: fmt.Sprintf("%d", nowUTC.Year()), Start: start, End: end, IsFiltered: true}, nil
	case "month":
		if m == "" {
			return dashboardPeriod{}, fmt.Errorf("month parameter (YYYY-MM) is required when period=month")
		}
		parsed, err := time.Parse("2006-01", m)
		if err != nil {
			return dashboardPeriod{}, fmt.Errorf("invalid month format: expected YYYY-MM")
		}
		start := time.Date(parsed.Year(), parsed.Month(), 1, 0, 0, 0, 0, time.UTC)
		end := start.AddDate(0, 1, 0)
		return dashboardPeriod{Key: "month", Month: m, Label: start.Format("January 2006"), Start: start, End: end, IsFiltered: true}, nil
	default:
		return dashboardPeriod{}, fmt.Errorf("invalid period: must be all, this_month, last_month, last_3m, this_quarter, this_year, or month")
	}
}

func isDealClosed(p models.LeadProduct) bool {
	return p.PipelineStage >= 8 || (p.PipelineStage >= 7 && p.PaymentReceivedAt != nil && p.ExportDeclarationFiled)
}

func resolveDealClosedAt(p models.LeadProduct) time.Time {
	closedAt := p.UpdatedAt
	if p.PaymentReceivedAt != nil {
		closedAt = *p.PaymentReceivedAt
	} else if len(p.StageHistory) > 0 {
		closedAt = p.StageHistory[0].CreatedAt
		for _, sh := range p.StageHistory {
			if sh.CreatedAt.After(closedAt) {
				closedAt = sh.CreatedAt
			}
		}
	}
	return closedAt.UTC()
}

func parseOwnerIDFilter(c *gin.Context, scope authz.AccessScope) (uint, int, string) {
	rawOwner := strings.TrimSpace(c.Query("owner_id"))
	if rawOwner == "" {
		return 0, 0, ""
	}
	parsed, err := strconv.ParseUint(rawOwner, 10, 32)
	if err != nil || parsed == 0 {
		return 0, http.StatusBadRequest, "invalid owner_id"
	}
	if !scope.Unrestricted && !scope.IsSuperAdmin && !scope.CanAccessUser(uint(parsed)) {
		return 0, http.StatusForbidden, "forbidden"
	}
	return uint(parsed), 0, ""
}

type analyticsDealItem struct {
	ProductID       uint    `json:"product_id"`
	ProductPublicID string  `json:"product_public_id"`
	LeadID          uint    `json:"lead_id"`
	LeadPublicID    string  `json:"lead_public_id"`
	DealNumber      int     `json:"deal_number"`
	ProductName     string  `json:"product_name"`
	BuyerName       string  `json:"buyer_name"`
	DealDate        string  `json:"deal_date"`
	dealDateUnix    int64
	SalesUSD        float64 `json:"sales_usd"`
	SalesLocal      float64 `json:"sales_local"`
	CostsUSD        float64 `json:"costs_usd"`
	CostsLocal      float64 `json:"costs_local"`
	ProfitUSD       float64 `json:"profit_usd"`
	ProfitLocal     float64 `json:"profit_local"`
	MarginPct       float64 `json:"margin_pct"`
	HasOverrun      bool    `json:"has_overrun"`
	OverrunUSD      float64 `json:"overrun_usd"`
	OverrunLocal    float64 `json:"overrun_local"`
	FXRateLocked    bool    `json:"fx_rate_locked"`
}

func buildAnalyticsDealsPayload(
	leads []models.Lead,
	fx dashboardFXConverter,
	scope string,
	period dashboardPeriod,
	searchQ string,
	sortBy string,
	page int,
	limit int,
	localCurrency string,
	liveRateFromUSD float64,
) map[string]interface{} {
	localCurrency = strings.ToUpper(strings.TrimSpace(localCurrency))
	if localCurrency == "" {
		localCurrency = "USD"
	}
	if localCurrency == "USD" || liveRateFromUSD <= 0 {
		liveRateFromUSD = 1.0
	}

	convertUSD := func(currency string, amount float64) (float64, float64, bool) {
		cur := strings.ToUpper(strings.TrimSpace(currency))
		if cur == "" {
			cur = "USD"
		}
		if cur == "USD" {
			return amount, 1.0, true
		}
		if fx == nil {
			return 0, 0, false
		}
		conv, rate, _, ok := fx.TryConvert(cur, "USD", amount)
		if !ok || math.IsNaN(conv) || math.IsInf(conv, 0) {
			return 0, 0, false
		}
		return conv, rate, true
	}

	normQ := strings.ToLower(strings.TrimSpace(searchQ))
	strippedCode := normQ
	for _, prefix := range []string{"deal-", "deal ", "deal", "dl-", "dl", "#"} {
		if strings.HasPrefix(strippedCode, prefix) {
			strippedCode = strings.TrimSpace(strings.TrimPrefix(strippedCode, prefix))
			break
		}
	}
	strippedCode = strings.TrimLeft(strippedCode, "0")
	exactDealNum, errDealNum := strconv.Atoi(strippedCode)
	hasExactDealNum := errDealNum == nil && exactDealNum > 0

	items := make([]analyticsDealItem, 0)
	var sumSalesUSD, sumSalesLocal, sumCostsUSD, sumCostsLocal, sumProfitUSD, sumProfitLocal float64

	for _, lead := range leads {
		buyerName := strings.TrimSpace(lead.OrganizationName)
		if buyerName == "" {
			buyerName = strings.TrimSpace(lead.ContactName)
		}
		for _, p := range lead.Products {
			closed := isDealClosed(p)
			active := !closed && p.PipelineStage >= 1 && p.PipelineStage <= 7

			if scope == "closed" && !closed {
				continue
			}
			if scope == "open" && !active {
				continue
			}

			var dealTime time.Time
			if closed {
				dealTime = resolveDealClosedAt(p)
				if period.IsFiltered && !period.contains(dealTime) {
					continue
				}
			} else {
				dealTime = p.CreatedAt.UTC()
			}

			costs := p.Costs
			quotedSum := costs.CostOfGoods + costs.FreightCost + costs.InsuranceCost +
				costs.InspectionFees + costs.CustomsFees + costs.BankCharges + costs.OtherCosts
			actualSum := costs.ActualCostOfGoods + costs.ActualFreightCost + costs.ActualInsuranceCost +
				costs.ActualInspectionFees + costs.ActualCustomsFees + costs.ActualBankCharges + costs.ActualOtherCosts
			_, _, _, _, _, _, _, effSum := effectiveDealCostsBreakdown(costs)
			hasCosts := (active && effSum > 0) || (closed && actualSum > 0)
			if !hasCosts {
				continue
			}

			var rawRev float64
			hasValidRev := p.TargetPrice > 0 && p.EstimatedQty > 0 &&
				!math.IsNaN(p.TargetPrice) && !math.IsInf(p.TargetPrice, 0) &&
				!math.IsNaN(p.EstimatedQty) && !math.IsInf(p.EstimatedQty, 0)
			if hasValidRev {
				rawRev = p.TargetPrice * p.EstimatedQty
			}
			revUSD, _, revOK := convertUSD(p.TargetCurrency, rawRev)
			if !hasValidRev {
				revUSD = 0
				revOK = true
			}
			effCostsUSD, costRate, costsOK := convertUSD(costs.Currency, effSum)
			if !revOK || !costsOK {
				continue
			}

			localFXRate, usedLocked := resolveDealLocalFXRate(p, closed, localCurrency, liveRateFromUSD)
			quotedCostsUSD := quotedSum * costRate
			actualUSD := actualSum * costRate
			hasOverrun := actualSum > 0 && quotedCostsUSD > 0 && actualUSD > quotedCostsUSD+0.01
			overrunUSD := 0.0
			if hasOverrun {
				overrunUSD = actualUSD - quotedCostsUSD
			}

			profitUSD := revUSD - effCostsUSD
			marginPct := 0.0
			if revUSD > 0 {
				marginPct = (profitUSD / revUSD) * 100
			}

			// Search filter (product name, buyer name, or DEAL-XXX).
			if normQ != "" {
				matched := strings.Contains(strings.ToLower(p.ProductName), normQ) ||
					strings.Contains(strings.ToLower(buyerName), normQ) ||
					strings.Contains(strings.ToLower(lead.ContactName), normQ) ||
					(hasExactDealNum && p.DealNumber == exactDealNum)
				if !matched {
					continue
				}
			}

			sumSalesUSD += revUSD
			sumSalesLocal += revUSD * localFXRate
			sumCostsUSD += effCostsUSD
			sumCostsLocal += effCostsUSD * localFXRate
			sumProfitUSD += profitUSD
			sumProfitLocal += profitUSD * localFXRate

			items = append(items, analyticsDealItem{
				ProductID:       p.ID,
				ProductPublicID: p.PublicID,
				LeadID:          lead.ID,
				LeadPublicID:    lead.PublicID,
				DealNumber:      p.DealNumber,
				ProductName:     p.ProductName,
				BuyerName:       buyerName,
				DealDate:        dealTime.Format("2006-01-02"),
				dealDateUnix:    dealTime.Unix(),
				SalesUSD:        round2(revUSD),
				SalesLocal:      round2(revUSD * localFXRate),
				CostsUSD:        round2(effCostsUSD),
				CostsLocal:      round2(effCostsUSD * localFXRate),
				ProfitUSD:       round2(profitUSD),
				ProfitLocal:     round2(profitUSD * localFXRate),
				MarginPct:       round2(marginPct),
				HasOverrun:      hasOverrun,
				OverrunUSD:      round2(overrunUSD),
				OverrunLocal:    round2(overrunUSD * localFXRate),
				FXRateLocked:    usedLocked,
			})
		}
	}

	sort.Slice(items, func(i, j int) bool {
		switch sortBy {
		case "profit_desc":
			if items[i].ProfitUSD != items[j].ProfitUSD {
				return items[i].ProfitUSD > items[j].ProfitUSD
			}
		case "margin_asc":
			if items[i].MarginPct != items[j].MarginPct {
				return items[i].MarginPct < items[j].MarginPct
			}
		case "sales_desc":
			if items[i].SalesUSD != items[j].SalesUSD {
				return items[i].SalesUSD > items[j].SalesUSD
			}
		default: // "newest"
			if items[i].dealDateUnix != items[j].dealDateUnix {
				return items[i].dealDateUnix > items[j].dealDateUnix
			}
		}
		return items[i].ProductID > items[j].ProductID
	})

	total := len(items)
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	totalPages := 0
	if total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(limit)))
	}
	if page <= 0 {
		page = 1
	}
	if totalPages > 0 && page > totalPages {
		page = totalPages
	}
	startIdx := (page - 1) * limit
	endIdx := startIdx + limit
	if startIdx > total {
		startIdx = total
	}
	if endIdx > total {
		endIdx = total
	}
	pageItems := items[startIdx:endIdx]

	return map[string]interface{}{
		"items":           pageItems,
		"total":           total,
		"page":            page,
		"limit":           limit,
		"total_pages":     totalPages,
		"scope":           scope,
		"period":          period.Key,
		"month":           period.Month,
		"period_label":    period.Label,
		"local_currency":  localCurrency,
		"live_rate_from_usd": math.Round(liveRateFromUSD*10000) / 10000,
		"summary": map[string]interface{}{
			"sales_usd":    round2(sumSalesUSD),
			"sales_local":  round2(sumSalesLocal),
			"costs_usd":    round2(sumCostsUSD),
			"costs_local":  round2(sumCostsLocal),
			"profit_usd":   round2(sumProfitUSD),
			"profit_local": round2(sumProfitLocal),
		},
	}
}
