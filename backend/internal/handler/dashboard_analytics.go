package handler

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/utils"
)

// sanitizeCSVCell defends exported CSV cells against spreadsheet formula injection
// (OWASP CSV Injection: values starting with =, +, -, @, tab, or CR).
// Pure finite numeric literals (such as negative gross profit "-500.00") are preserved
// so spreadsheets still compute sums cleanly.
func sanitizeCSVCell(val string) string {
	if val == "" {
		return val
	}
	first := val[0]
	if first == '=' || first == '+' || first == '-' || first == '@' || first == '\t' || first == '\r' {
		if (first == '-' || first == '+') && isFiniteDecimalLiteral(val) {
			return val
		}
		return "'" + val
	}
	return val
}

func isFiniteDecimalLiteral(val string) bool {
	f, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return false
	}
	// Reject expressions like "+1+1" (already fails ParseFloat) and ensure no whitespace tricks.
	return !strings.ContainsAny(val, " \t\r\n")
}

// sanitizeCSVRow applies sanitizeCSVCell to every element in a CSV row.
func sanitizeCSVRow(row []string) []string {
	for i, cell := range row {
		row[i] = sanitizeCSVCell(cell)
	}
	return row
}

var commonCountryAliases = map[string]string{
	"UAE":                      "AE",
	"UNITED ARAB EMIRATES":     "AE",
	"USA":                      "US",
	"U.S.A.":                   "US",
	"UNITED STATES":            "US",
	"UNITED STATES OF AMERICA": "US",
	"UK":                       "GB",
	"U.K.":                     "GB",
	"UNITED KINGDOM":           "GB",
	"GREAT BRITAIN":            "GB",
	"ENGLAND":                  "GB",
	"INDIA":                    "IN",
	"GERMANY":                  "DE",
	"FRANCE":                   "FR",
	"ITALY":                    "IT",
	"SPAIN":                    "ES",
	"NETHERLANDS":              "NL",
	"BELGIUM":                  "BE",
	"SWITZERLAND":              "CH",
	"SAUDI ARABIA":             "SA",
	"QATAR":                    "QA",
	"OMAN":                     "OM",
	"KUWAIT":                   "KW",
	"BAHRAIN":                  "BH",
	"EGYPT":                    "EG",
	"SOUTH AFRICA":             "ZA",
	"KENYA":                    "KE",
	"NIGERIA":                  "NG",
	"CHINA":                    "CN",
	"JAPAN":                    "JP",
	"SOUTH KOREA":              "KR",
	"SINGAPORE":                "SG",
	"MALAYSIA":                 "MY",
	"INDONESIA":                "ID",
	"THAILAND":                 "TH",
	"VIETNAM":                  "VN",
	"BANGLADESH":               "BD",
	"PAKISTAN":                 "PK",
	"SRI LANKA":                "LK",
	"AUSTRALIA":                "AU",
	"NEW ZEALAND":              "NZ",
	"CANADA":                   "CA",
	"MEXICO":                   "MX",
	"BRAZIL":                   "BR",
	"TURKEY":                   "TR",
	"TURKIYE":                  "TR",
	"RUSSIA":                   "RU",
	"POLAND":                   "PL",
}

func normalizeCountryCode(raw string) string {
	trimmed := strings.ToUpper(strings.TrimSpace(raw))
	if trimmed == "" || trimmed == "UNKNOWN" || trimmed == "N/A" || trimmed == "-" {
		return ""
	}
	if iso, ok := commonCountryAliases[trimmed]; ok {
		return iso
	}
	return trimmed
}

type dashboardFXConverter interface {
	TryConvert(fromCur, toCur string, amount float64) (converted, rate float64, label string, ok bool)
}

type dashboardFXStatusProvider interface {
	GetSyncStatus() (isLive bool, lastUpdated time.Time)
}

var _ dashboardFXConverter = (*utils.CurrencyService)(nil)
var _ dashboardFXStatusProvider = (*utils.CurrencyService)(nil)

type marketAccumulator struct {
	Country           string  `json:"country"`
	Count             int     `json:"count"`
	ValueUSD          float64 `json:"value_usd"`
	HasComplianceRisk bool    `json:"has_compliance_risk"`
}

// buildDashboardAnalyticsPayload preserves the original helper signature for existing tests.
func buildDashboardAnalyticsPayload(
	leads []models.Lead,
	ownerNameMap map[uint]string,
	fx dashboardFXConverter,
	stuckDaysLimit float64,
	idleDaysLimit float64,
	hideCosts bool,
	now time.Time,
	appendCommitments func(pendingActions []map[string]interface{}) []map[string]interface{},
) map[string]interface{} {
	return buildDashboardAnalyticsPayloadWithLocalCurrency(
		leads, ownerNameMap, fx, stuckDaysLimit, idleDaysLimit, hideCosts, now, appendCommitments, "USD", 1.0,
	)
}

// buildDashboardAnalyticsPayloadWithLocalCurrency preserves the helper signature for existing tests.
func buildDashboardAnalyticsPayloadWithLocalCurrency(
	leads []models.Lead,
	ownerNameMap map[uint]string,
	fx dashboardFXConverter,
	stuckDaysLimit float64,
	idleDaysLimit float64,
	hideCosts bool,
	now time.Time,
	appendCommitments func(pendingActions []map[string]interface{}) []map[string]interface{},
	localCurrency string,
	liveRateFromUSD float64,
) map[string]interface{} {
	return buildDashboardAnalyticsPayloadWithOptions(
		leads, ownerNameMap, fx, stuckDaysLimit, idleDaysLimit, hideCosts, now, appendCommitments,
		localCurrency, liveRateFromUSD, dashboardPeriod{Key: "all", Label: "All Time", IsFiltered: false},
	)
}

// buildDashboardAnalyticsPayloadWithOptions computes honest, multi-currency-aware dashboard KPIs,
// funnel values, dynamic deal aging, top markets, weighted P&L metrics, local-currency views
// (locked closing-day rate for Closed Deals; live rate for Open Deals), and optional period filtering.
// Safety rule: active pipeline, compliance hits, and stuck/idle alerts always stay LIVE.
func buildDashboardAnalyticsPayloadWithOptions(
	leads []models.Lead,
	ownerNameMap map[uint]string,
	fx dashboardFXConverter,
	stuckDaysLimit float64,
	idleDaysLimit float64,
	hideCosts bool,
	now time.Time,
	appendCommitments func(pendingActions []map[string]interface{}) []map[string]interface{},
	localCurrency string,
	liveRateFromUSD float64,
	period dashboardPeriod,
) map[string]interface{} {
	localCurrency = strings.ToUpper(strings.TrimSpace(localCurrency))
	if localCurrency == "" {
		localCurrency = "USD"
	}
	if localCurrency == "USD" || liveRateFromUSD <= 0 {
		liveRateFromUSD = 1.0
	}
	if stuckDaysLimit <= 0 {
		stuckDaysLimit = 14
	}
	if idleDaysLimit <= 0 {
		idleDaysLimit = 5
	}

	agingHalf := int(math.Max(1, math.Floor(stuckDaysLimit/2)))
	agingLimit := int(math.Max(float64(agingHalf+1), math.Round(stuckDaysLimit)))

	stageLabels := map[int]string{
		1: "Buyer Qualification",
		2: "Payment Arrangement",
		3: "Pre-Shipment",
		4: "Export Clearance",
		5: "Shipment",
		6: "Post-Shipment",
		7: "Payment Collection",
	}

	stageCounts := make(map[int]int, 7)
	stageValuesUSD := make(map[int]float64, 7)
	stageHasStuck := make(map[int]bool, 7)
	for i := 1; i <= 7; i++ {
		stageCounts[i] = 0
		stageValuesUSD[i] = 0
		stageHasStuck[i] = false
	}

	type monthBucket struct {
		Label    string
		Key      string
		Count    int
		ValueUSD float64
	}
	monthlyClosures := make([]monthBucket, 0, 12)
	monthIndex := make(map[string]int, 12)
	for i := 11; i >= 0; i-- {
		t := now.UTC().AddDate(0, -i, 0)
		key := t.Format("2006-01")
		monthIndex[key] = len(monthlyClosures)
		monthlyClosures = append(monthlyClosures, monthBucket{
			Label: t.Format("Jan 2006"),
			Key:   key,
		})
	}

	pendingActions := make([]map[string]interface{}, 0)
	complianceAlerts := make([]map[string]interface{}, 0)
	fxRatesUsedSet := make(map[string]struct{})
	unconvertedCurrSet := make(map[string]struct{})
	unconvertedDeals := 0

	marketMap := make(map[string]*marketAccumulator)
	var finIntel financialIntelAccumulator

	totalLeads := len(leads)
	totalDeals := 0
	activeDeals := 0
	completedDeals := 0
	verifiedLeads := 0
	scamLeads := 0
	totalDocs := 0

	activeDealsWithCosts := 0
	closedCostedDeals := 0
	dealsWithRevenueData := 0

	var totalPipelineValueUSD float64
	var costedActiveRevenueUSD float64
	var closedRevenueUSD float64
	var costedRevenueUSD float64
	var costedCostsUSD float64
	var complianceRiskExposureUSD float64
	dealsUnderComplianceReview := 0

	agingFresh := 0
	agingMid := 0
	agingStale := 0

	empPendingDocs := 0
	empOverdueFollowUps := 0

	resolveActionOwner := func(l models.Lead, p models.LeadProduct) (uint, string) {
		oid := l.UserID
		if p.OwnerUserID != nil && *p.OwnerUserID > 0 {
			oid = *p.OwnerUserID
		}
		return oid, ownerNameMap[oid]
	}

	convertUSDRate := func(rawCurrency string, amount float64) (float64, float64, bool, string) {
		cur := strings.ToUpper(strings.TrimSpace(rawCurrency))
		if cur == "" {
			cur = "USD"
		}
		if fx == nil {
			if cur == "USD" {
				return amount, 1.0, true, cur
			}
			return 0, 0, false, cur
		}
		conv, rate, label, ok := fx.TryConvert(cur, "USD", amount)
		if !ok {
			return 0, 0, false, cur
		}
		if cur != "USD" && amount != 0 && label != "" {
			fxRatesUsedSet[label] = struct{}{}
		}
		return conv, rate, true, cur
	}

	convertUSD := func(rawCurrency string, amount float64) (float64, bool, string) {
		conv, _, ok, cur := convertUSDRate(rawCurrency, amount)
		return conv, ok, cur
	}

	for _, lead := range leads {
		if lead.Status == "verified" {
			verifiedLeads++
		}
		if lead.Status == "scam" {
			scamLeads++
		}
		for _, p := range lead.Products {
			totalDeals++
			totalDocs += len(p.Documents)

			isClosed := isDealClosed(p)
			isActive := !isClosed && p.PipelineStage >= 1 && p.PipelineStage <= 7

			// Direct float64 revenue calculation (no string round-trip).
			var rawRev float64
			hasValidRev := p.TargetPrice > 0 && p.EstimatedQty > 0 &&
				!math.IsNaN(p.TargetPrice) && !math.IsInf(p.TargetPrice, 0) &&
				!math.IsNaN(p.EstimatedQty) && !math.IsInf(p.EstimatedQty, 0)
			if hasValidRev {
				rawRev = p.TargetPrice * p.EstimatedQty
			}

			revUSD := 0.0
			revOK := true
			revCur := strings.ToUpper(strings.TrimSpace(p.TargetCurrency))
			if revCur == "" {
				revCur = "USD"
			}
			if hasValidRev {
				revUSD, revOK, revCur = convertUSD(revCur, rawRev)
			}

			dealUnconverted := false
			if hasValidRev && !revOK {
				dealUnconverted = true
				unconvertedCurrSet[revCur] = struct{}{}
			}

			if isActive {
				activeDeals++
				stageCounts[p.PipelineStage]++

				if len(p.Documents) == 0 {
					empPendingDocs++
				} else {
					for _, doc := range p.Documents {
						if !doc.IsVerified {
							empPendingDocs++
							break
						}
					}
				}

				if hasValidRev {
					dealsWithRevenueData++
					if revOK {
						totalPipelineValueUSD += revUSD
						stageValuesUSD[p.PipelineStage] += revUSD
						finIntel.recordActivePaymentRisk(p, revUSD)
					}
				}

				// Determine time in current stage (fallback to CreatedAt).
				stageEnteredAt := p.CreatedAt
				if len(p.StageHistory) > 0 {
					var latest time.Time
					for _, sh := range p.StageHistory {
						if sh.CreatedAt.After(latest) {
							latest = sh.CreatedAt
						}
					}
					if !latest.IsZero() {
						stageEnteredAt = latest
					}
				}
				daysInStage := int(now.Sub(stageEnteredAt).Hours() / 24)
				if daysInStage < 0 {
					daysInStage = 0
				}
				if daysInStage < agingHalf {
					agingFresh++
				} else if daysInStage <= agingLimit {
					agingMid++
				} else {
					agingStale++
				}

				// 1. Stuck Deal Check
				if len(p.StageHistory) > 0 && now.Sub(stageEnteredAt).Hours() > stuckDaysLimit*24 {
					stageHasStuck[p.PipelineStage] = true
					oid, oname := resolveActionOwner(lead, p)
					pendingActions = append(pendingActions, map[string]interface{}{
						"product_id":        p.ID,
						"product_public_id": p.PublicID,
						"deal_number":       p.DealNumber,
						"product_name":      p.ProductName,
						"lead_id":           lead.ID,
						"lead_public_id":    lead.PublicID,
						"lead_name":         lead.ContactName,
						"owner_user_id":     oid,
						"owner_name":        oname,
						"action_type":       "stage_stuck",
						"value_usd":         math.Round(revUSD*100) / 100,
						"message":           fmt.Sprintf("Stuck at %s for %d days", stageLabels[p.PipelineStage], daysInStage),
					})
				}

				// 2. Idle Deal Check
				if now.Sub(p.CreatedAt).Hours() > 48 {
					lastActivity := p.CreatedAt
					for _, act := range p.Activities {
						if act.CreatedAt.After(lastActivity) {
							lastActivity = act.CreatedAt
						}
					}
					daysIdle := int(now.Sub(lastActivity).Hours() / 24)
					if now.Sub(lastActivity).Hours() > idleDaysLimit*24 {
						oid, oname := resolveActionOwner(lead, p)
						pendingActions = append(pendingActions, map[string]interface{}{
							"product_id":        p.ID,
							"product_public_id": p.PublicID,
							"deal_number":       p.DealNumber,
							"product_name":      p.ProductName,
							"lead_id":           lead.ID,
							"lead_public_id":    lead.PublicID,
							"lead_name":         lead.ContactName,
							"owner_user_id":     oid,
							"owner_name":        oname,
							"action_type":       "no_activity",
							"value_usd":         math.Round(revUSD*100) / 100,
							"message":           fmt.Sprintf("No activity logged in %d days", daysIdle),
						})
					}
				}

				// 3. Follow-up Due check
				for _, act := range p.Activities {
					if act.FollowUpDate != nil && (act.FollowUpDate.Before(now) || act.FollowUpDate.Equal(now)) {
						hasNewerActivity := false
						for _, otherAct := range p.Activities {
							otherTime := otherAct.CreatedAt
							if otherAct.OccurredAt != nil {
								otherTime = *otherAct.OccurredAt
							}
							if otherTime.After(*act.FollowUpDate) {
								hasNewerActivity = true
								break
							}
						}
						if !hasNewerActivity {
							empOverdueFollowUps++
							oid, oname := resolveActionOwner(lead, p)
							nextAct := strings.TrimSpace(act.NextAction)
							msg := "Follow-up due"
							if nextAct != "" {
								msg = "Follow-up due: " + nextAct
							}
							pendingActions = append(pendingActions, map[string]interface{}{
								"product_id":        p.ID,
								"product_public_id": p.PublicID,
								"deal_number":       p.DealNumber,
								"product_name":      p.ProductName,
								"lead_id":           lead.ID,
								"lead_public_id":    lead.PublicID,
								"lead_name":         lead.ContactName,
								"owner_user_id":     oid,
								"owner_name":        oname,
								"action_type":       "follow_up_due",
								"value_usd":         math.Round(revUSD*100) / 100,
								"message":           msg,
							})
						}
					}
				}

				// 4. Compliance Risk Exposure (USD)
				isCompFlagged := p.OverallComplianceStatus == "POSSIBLE" || p.OverallComplianceStatus == "MATCH"
				if isCompFlagged {
					dealsUnderComplianceReview++
					if hasValidRev && revOK {
						complianceRiskExposureUSD += revUSD
					}
					oid, oname := resolveActionOwner(lead, p)
					label := "Possible sanctions match — review required"
					if p.OverallComplianceStatus == "MATCH" {
						label = "Confirmed sanctions match — immediate hold"
					}
					complianceAlerts = append(complianceAlerts, map[string]interface{}{
						"product_id":                p.ID,
						"product_public_id":         p.PublicID,
						"deal_number":               p.DealNumber,
						"product_name":              p.ProductName,
						"lead_id":                   lead.ID,
						"lead_public_id":            lead.PublicID,
						"lead_name":                 lead.ContactName,
						"owner_user_id":             oid,
						"owner_name":                oname,
						"action_type":               "sanctions_review",
						"overall_compliance_status": p.OverallComplianceStatus,
						"value_usd":                 math.Round(revUSD*100) / 100,
						"message":                   label,
					})
				}

				// 5. Top Buyer Markets (active deals when All Time; filtered closed deals when period is selected)
				if !period.IsFiltered {
					if mkt := normalizeCountryCode(p.DestinationCountry); mkt != "" {
						acc, ok := marketMap[mkt]
						if !ok {
							acc = &marketAccumulator{Country: mkt}
							marketMap[mkt] = acc
						}
						acc.Count++
						if hasValidRev && revOK {
							acc.ValueUSD += revUSD
						}
						if isCompFlagged {
							acc.HasComplianceRisk = true
						}
					}
				}
			}

			inSelectedPeriod := true
			if isClosed {
				closedAt := resolveDealClosedAt(p)
				if idx, ok := monthIndex[closedAt.Format("2006-01")]; ok {
					monthlyClosures[idx].Count++
					if hasValidRev && revOK {
						monthlyClosures[idx].ValueUSD += revUSD
					}
				}
				inSelectedPeriod = period.contains(closedAt)
				if inSelectedPeriod {
					completedDeals++
					if hasValidRev && revOK {
						closedRevenueUSD += revUSD
					}
					if period.IsFiltered {
						if mkt := normalizeCountryCode(p.DestinationCountry); mkt != "" {
							acc, ok := marketMap[mkt]
							if !ok {
								acc = &marketAccumulator{Country: mkt}
								marketMap[mkt] = acc
							}
							acc.Count++
							if hasValidRev && revOK {
								acc.ValueUSD += revUSD
							}
						}
					}
				}
			}

			// Costs & Portfolio P&L (strictly use costs.Currency, NOT p.TargetCurrency;
			// Closed deals require Actual Invoiced > 0; Open deals use Actual when > 0, else Initial Budget).
			if !hideCosts && (!isClosed || inSelectedPeriod) {
				costs := p.Costs
				quotedSum := costs.CostOfGoods + costs.FreightCost + costs.InsuranceCost +
					costs.InspectionFees + costs.CustomsFees + costs.BankCharges + costs.OtherCosts
				actualSum := costs.ActualCostOfGoods + costs.ActualFreightCost + costs.ActualInsuranceCost +
					costs.ActualInspectionFees + costs.ActualCustomsFees + costs.ActualBankCharges + costs.ActualOtherCosts
				_, _, _, _, _, _, _, effSum := effectiveDealCostsBreakdown(costs)
				hasCosts := (isActive && effSum > 0) || (isClosed && actualSum > 0)

				localFXRate, usedLocked := resolveDealLocalFXRate(p, isClosed, localCurrency, liveRateFromUSD)
				if hasCosts {
					if isActive {
						activeDealsWithCosts++
					} else if isClosed {
						closedCostedDeals++
					}

					effCostsUSD, costRate, costsOK, costCur := convertUSDRate(costs.Currency, effSum)
					quotedCostsUSD := quotedSum * costRate
					if !costsOK {
						dealUnconverted = true
						unconvertedCurrSet[costCur] = struct{}{}
					}
					if revOK && costsOK {
						costedRevenueUSD += revUSD
						costedCostsUSD += effCostsUSD
						if isActive {
							costedActiveRevenueUSD += revUSD
						}
						finIntel.recordCostedDeal(lead, p, isActive, isClosed, revUSD, hasValidRev, effCostsUSD, quotedCostsUSD, costRate, localFXRate, usedLocked)
					}
				} else if isActive {
					finIntel.recordMissingCostDeal(lead, p, revUSD, liveRateFromUSD)
				} else if isClosed {
					finIntel.recordUncostedClosedDeal(lead, p, revUSD, localFXRate, usedLocked)
				}
			}

			if dealUnconverted {
				unconvertedDeals++
			}
		}
	}

	if appendCommitments != nil {
		pendingActions = appendCommitments(pendingActions)
	}

	// Unique deals at risk (O(N) set of product_ids)
	uniqueRiskDeals := make(map[uint]struct{}, len(pendingActions))
	for _, a := range pendingActions {
		if pid, ok := a["product_id"].(uint); ok && pid > 0 {
			uniqueRiskDeals[pid] = struct{}{}
		}
	}

	pipelineDistribution := make([]map[string]interface{}, 0, 7)
	for i := 1; i <= 7; i++ {
		pipelineDistribution = append(pipelineDistribution, map[string]interface{}{
			"stage_number": i,
			"stage_name":   stageLabels[i],
			"count":        stageCounts[i],
			"value_usd":    math.Round(stageValuesUSD[i]*100) / 100,
			"has_stuck":    stageHasStuck[i],
		})
	}

	finalMonthlyClosures := make([]map[string]interface{}, 0, len(monthlyClosures))
	for _, m := range monthlyClosures {
		finalMonthlyClosures = append(finalMonthlyClosures, map[string]interface{}{
			"month_key":   m.Key,
			"month_label": m.Label,
			"count":       m.Count,
			"value_usd":   math.Round(m.ValueUSD*100) / 100,
		})
	}

	// Top 5 buyer markets sorted by active USD value DESC, count DESC, country ASC.
	markets := make([]marketAccumulator, 0, len(marketMap))
	for _, acc := range marketMap {
		acc.ValueUSD = math.Round(acc.ValueUSD*100) / 100
		markets = append(markets, *acc)
	}
	sort.Slice(markets, func(i, j int) bool {
		if markets[i].ValueUSD != markets[j].ValueUSD {
			return markets[i].ValueUSD > markets[j].ValueUSD
		}
		if markets[i].Count != markets[j].Count {
			return markets[i].Count > markets[j].Count
		}
		return markets[i].Country < markets[j].Country
	})
	if len(markets) > 5 {
		markets = markets[:5]
	}

	fxRatesUsed := make([]string, 0, len(fxRatesUsedSet))
	for label := range fxRatesUsedSet {
		fxRatesUsed = append(fxRatesUsed, label)
	}
	sort.Strings(fxRatesUsed)

	unconvertedCurrencies := make([]string, 0, len(unconvertedCurrSet))
	for cur := range unconvertedCurrSet {
		unconvertedCurrencies = append(unconvertedCurrencies, cur)
	}
	sort.Strings(unconvertedCurrencies)

	fxSourceLive := false
	var fxLastUpdated interface{} = nil
	if sp, ok := fx.(dashboardFXStatusProvider); ok && sp != nil {
		live, syncedAt := sp.GetSyncStatus()
		fxSourceLive = live
		if live && !syncedAt.IsZero() {
			fxLastUpdated = syncedAt.UTC().Format(time.RFC3339)
		}
	}

	finIntelPayload := finIntel.buildPayload(hideCosts)
	grossProfitUSD := costedRevenueUSD - costedCostsUSD
	grossProfitLocal := (finIntel.closed.revenueLocal - finIntel.closed.costsLocal) + (finIntel.open.revenueLocal - finIntel.open.costsLocal)
	kpiRevenueUSD := costedRevenueUSD
	kpiCostsUSD := costedCostsUSD
	kpiCostedCount := activeDealsWithCosts + closedCostedDeals
	if period.IsFiltered && !hideCosts {
		kpiRevenueUSD = finIntel.closed.revenue
		kpiCostsUSD = finIntel.closed.costs
		grossProfitUSD = kpiRevenueUSD - kpiCostsUSD
		grossProfitLocal = finIntel.closed.revenueLocal - finIntel.closed.costsLocal
		kpiCostedCount = finIntel.closed.count
	}
	weightedMargin := 0.0
	hasCostedMargin := false
	if kpiRevenueUSD > 0 && kpiCostedCount > 0 {
		weightedMargin = (grossProfitUSD / kpiRevenueUSD) * 100
		hasCostedMargin = true
	}

	portfolioPL := map[string]interface{}{
		"total_revenue":                 math.Round(kpiRevenueUSD*100) / 100,
		"costed_active_revenue":         math.Round(costedActiveRevenueUSD*100) / 100,
		"closed_revenue":                math.Round(closedRevenueUSD*100) / 100,
		"total_costs":                   math.Round(kpiCostsUSD*100) / 100,
		"gross_profit":                  math.Round(grossProfitUSD*100) / 100,
		"gross_profit_local":            math.Round(grossProfitLocal*100) / 100,
		"compliance_risk_exposure":      math.Round(complianceRiskExposureUSD*100) / 100,
		"deals_under_compliance_review": dealsUnderComplianceReview,
		"average_margin_percentage":     math.Round(weightedMargin*100) / 100,
		"has_costed_margin":             hasCostedMargin,
		"deals_with_costs_tracked":      activeDealsWithCosts,
		"active_deals_with_costs":       activeDealsWithCosts,
		"closed_costed_deals":           closedCostedDeals,
		"total_costed_deals":            activeDealsWithCosts + closedCostedDeals,
		"is_period_filtered":            period.IsFiltered,
	}
	if hideCosts {
		portfolioPL["total_costs"] = nil
		portfolioPL["gross_profit"] = nil
		portfolioPL["gross_profit_local"] = nil
		portfolioPL["average_margin_percentage"] = nil
		portfolioPL["has_costed_margin"] = false
		portfolioPL["deals_with_costs_tracked"] = nil
		portfolioPL["active_deals_with_costs"] = nil
		portfolioPL["closed_costed_deals"] = nil
		portfolioPL["total_costed_deals"] = nil
		portfolioPL["costs_restricted"] = true
	}

	resp := map[string]interface{}{
		"total_leads":           totalLeads,
		"total_deals":           totalDeals,
		"active_deals":          activeDeals,
		"completed_deals":       completedDeals,
		"verified_leads":        verifiedLeads,
		"scam_leads":            scamLeads,
		"total_docs":            totalDocs,
		"pipeline_distribution": pipelineDistribution,
		"monthly_closures":      finalMonthlyClosures,
		"pending_actions":       pendingActions,
		"compliance_alerts":     complianceAlerts,
		"unique_deals_at_risk":  len(uniqueRiskDeals),
		"total_alerts":          len(pendingActions),
		"stuck_days_limit":      int(math.Round(stuckDaysLimit)),
		"idle_days_limit":       int(math.Round(idleDaysLimit)),
		"deal_aging": map[string]interface{}{
			"fresh":       agingFresh,
			"aging":       agingMid,
			"stale":       agingStale,
			"fresh_label": fmt.Sprintf("<%dd", agingHalf),
			"aging_label": fmt.Sprintf("%d-%dd", agingHalf, agingLimit),
			"stale_label": fmt.Sprintf(">%dd", agingLimit),
		},
		"top_markets":             markets,
		"total_pipeline_value":    math.Round(totalPipelineValueUSD*100) / 100,
		"deals_with_revenue_data": dealsWithRevenueData,
		"unconverted_deals_count": unconvertedDeals,
		"unconverted_currencies":  unconvertedCurrencies,
		"fx_rates_used":           fxRatesUsed,
		"fx_source_live":          fxSourceLive,
		"fx_last_updated":         fxLastUpdated,
		"local_currency":          localCurrency,
		"live_rate_from_usd":      math.Round(liveRateFromUSD*10000) / 10000,
		"selected_period":         period.Key,
		"selected_month":          period.Month,
		"period_label":            period.Label,
		"is_period_filtered":      period.IsFiltered,
		"revenue_currency_note":   "Converted to USD using live/fallback FX rates. Unconverted currencies are excluded and flagged.",
		"portfolio_pl":            portfolioPL,
		"financial_intel":         finIntelPayload,
	}

	if hideCosts {
		resp["employee_summary"] = map[string]interface{}{
			"assigned_active_deals": activeDeals,
			"deals_pending_docs":    empPendingDocs,
			"overdue_follow_ups":    empOverdueFollowUps,
		}
	}

	return resp
}
