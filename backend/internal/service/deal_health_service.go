package service

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"

	"gorm.io/gorm"
)

// DealHealthService handles the calculation and persistence of enterprise EXIM deal health scores.
type DealHealthService struct {
	repo *repository.LeadRepository
}

// NewDealHealthService creates a new DealHealthService.
func NewDealHealthService(repo *repository.LeadRepository) *DealHealthService {
	return &DealHealthService{repo: repo}
}

// RecalculateDealHealthDB recomputes and stores health_score using only a *gorm.DB handle.
func RecalculateDealHealthDB(db *gorm.DB, dealID uint) error {
	if db == nil || dealID == 0 {
		return nil
	}
	svc := NewDealHealthService(repository.NewLeadRepository(db))
	return svc.RecalculateHealth(dealID)
}

// AnalyzeDealHealth evaluates a deal across 4 weighted EXIM pillars with stage awareness
// and hard compliance circuit breakers. Executes locally with zero external network calls.
func (s *DealHealthService) AnalyzeDealHealth(dealID uint) models.DealHealthAnalysis {
	product, err := s.repo.FindProductByID(dealID)
	if err != nil {
		return models.DealHealthAnalysis{
			RiskBand:  "BLOCKED",
			Pillars:   []models.HealthPillarSummary{},
			Breakdown: []models.HealthCriterion{},
		}
	}

	stage := product.PipelineStage
	if stage < 1 {
		stage = 1
	} else if stage > 7 {
		stage = 7
	}

	db := s.repo.GetDB()
	var shipments []models.Shipment
	db.Preload("Containers").Where("product_id = ?", product.ID).Order("shipment_seq ASC, id ASC").Find(&shipments)

	var breakdown []models.HealthCriterion
	var capCandidate *models.HealthCapInfo

	applyCap := func(maxScore int, reason, targetTab string) {
		if capCandidate == nil || maxScore < capCandidate.MaxScore {
			capCandidate = &models.HealthCapInfo{
				Capped:    true,
				MaxScore:  maxScore,
				Reason:    reason,
				TargetTab: targetTab,
			}
		}
	}

	docSummary, docErr := NewDocWorkspaceReadinessEvaluator(db).EvaluateStageMandatoryReadiness(product.ID, stage)

	compPillar, compItems := s.evaluateCompliancePillar(db, product, stage, applyCap)
	docPillar, docItems := s.evaluateDocumentPillar(db, product, stage, shipments, docSummary, docErr == nil)
	commPillar, commItems := s.evaluateCommercialPillar(product, stage, docSummary, docErr == nil, applyCap)
	logPillar, logItems := s.evaluateLogisticsPillar(product, stage, shipments)

	pillars := []models.HealthPillarSummary{compPillar, docPillar, commPillar, logPillar}
	breakdown = append(breakdown, compItems...)
	breakdown = append(breakdown, docItems...)
	breakdown = append(breakdown, commItems...)
	breakdown = append(breakdown, logItems...)

	// Sort failing / warning criteria ahead of met items, highest point loss first
	sort.SliceStable(breakdown, func(i, j int) bool {
		if breakdown[i].Met != breakdown[j].Met {
			return !breakdown[i].Met
		}
		lossI := breakdown[i].PointsPossible - breakdown[i].PointsEarned
		lossJ := breakdown[j].PointsPossible - breakdown[j].PointsEarned
		if lossI != lossJ {
			return lossI > lossJ
		}
		return breakdown[i].PointsPossible > breakdown[j].PointsPossible
	})

	rawScore := compPillar.Earned + docPillar.Earned + commPillar.Earned + logPillar.Earned
	if rawScore < 0 {
		rawScore = 0
	} else if rawScore > 100 {
		rawScore = 100
	}

	finalScore := rawScore
	var activeCap *models.HealthCapInfo
	if capCandidate != nil && rawScore > capCandidate.MaxScore {
		finalScore = capCandidate.MaxScore
		activeCap = capCandidate
	} else if capCandidate != nil && capCandidate.MaxScore <= 49 {
		// Even if rawScore is already below cap, surface critical blocker reason
		activeCap = capCandidate
	}

	return models.DealHealthAnalysis{
		Score:          finalScore,
		RawScore:       rawScore,
		RiskBand:       resolveRiskBand(finalScore, activeCap),
		StageEvaluated: stage,
		CapApplied:     activeCap,
		Pillars:        pillars,
		Breakdown:      breakdown,
	}
}

// CalculateDealHealth returns the final score and breakdown slice for backward compatibility.
func (s *DealHealthService) CalculateDealHealth(dealID uint) (int, []models.HealthCriterion) {
	analysis := s.AnalyzeDealHealth(dealID)
	return analysis.Score, analysis.Breakdown
}

// RecalculateHealth computes the health score and persists it to lead_products.health_score.
func (s *DealHealthService) RecalculateHealth(dealID uint) error {
	analysis := s.AnalyzeDealHealth(dealID)
	return s.repo.GetDB().Model(&models.LeadProduct{}).Where("id = ?", dealID).Update("health_score", analysis.Score).Error
}

func makeCriterion(key, pillar, label, desc string, earned, max int, met bool, actionLabel, actionTab string, targetStage int) models.HealthCriterion {
	cType := "positive"
	severity := "ok"
	impact := fmt.Sprintf("+%d", earned)
	if !met {
		loss := max - earned
		if earned == 0 && max >= 12 {
			cType = "negative"
			severity = "blocker"
		} else if earned == 0 {
			cType = "negative"
			severity = "warning"
		} else {
			cType = "warning"
			severity = "warning"
		}
		if loss > 0 {
			impact = fmt.Sprintf("-%d", loss)
		}
	}
	return models.HealthCriterion{
		Key:            key,
		Pillar:         pillar,
		Name:           label,
		Label:          label,
		Description:    desc,
		Type:           cType,
		Impact:         impact,
		PointsEarned:   earned,
		PointsPossible: max,
		ActionIfNotMet: desc,
		Met:            met,
		Severity:       severity,
		ActionLabel:    actionLabel,
		ActionTab:      actionTab,
		TargetStage:    targetStage,
	}
}

func pillarStatus(earned, possible int, hasBlocker bool) string {
	if hasBlocker {
		return "blocked"
	}
	if possible <= 0 {
		return "healthy"
	}
	pct := float64(earned) * 100.0 / float64(possible)
	if pct >= 80 {
		return "healthy"
	}
	if pct >= 50 {
		return "attention"
	}
	return "at_risk"
}

func resolveRiskBand(score int, capInfo *models.HealthCapInfo) string {
	if capInfo != nil && capInfo.MaxScore <= 15 {
		return "BLOCKED"
	}
	if score < 20 {
		return "BLOCKED"
	}
	if score < 50 {
		return "AT_RISK"
	}
	if score < 80 {
		return "ATTENTION"
	}
	return "HEALTHY"
}

func (s *DealHealthService) evaluateCompliancePillar(
	db *gorm.DB,
	product *models.LeadProduct,
	stage int,
	applyCap func(int, string, string),
) (models.HealthPillarSummary, []models.HealthCriterion) {
	var items []models.HealthCriterion
	hasBlocker := false

	// 1A. Sanctions Watchlist Screening (18 pts)
	status := strings.ToUpper(strings.TrimSpace(product.OverallComplianceStatus))
	if status == "" {
		status = "UNSCREENED"
	}
	subMatch := strings.EqualFold(product.BankSanctionsStatus, "MATCH") ||
		strings.EqualFold(product.VesselSanctionsStatus, "MATCH") ||
		strings.EqualFold(product.NotifyPartySanctionsStatus, "MATCH")
	if subMatch {
		status = "MATCH"
	}

	sEarned := 0
	sMet := false
	sDesc := ""
	switch status {
	case "CLEAR":
		sEarned = 18
		sMet = true
		sDesc = "Buyer and screened trade entities cleared OFAC / global watchlists."
	case "POSSIBLE":
		var overrideCount int64
		db.Model(&models.SanctionsOverride{}).Where("deal_id = ? AND decision = 'FALSE_POSITIVE'", product.ID).Count(&overrideCount)
		if overrideCount > 0 {
			sEarned = 14
			sMet = true
			sDesc = "Possible watchlist match documented and cleared via compliance override."
		} else {
			sEarned = 5
			hasBlocker = true
			sDesc = "Unresolved potential sanctions match — review and log decision in Buyer Check."
			applyCap(49, "Unresolved possible sanctions match requires compliance review.", "compliance")
		}
	case "MATCH":
		sEarned = 0
		hasBlocker = true
		sDesc = "Confirmed sanctions watchlist hit detected — shipment cannot proceed."
		applyCap(15, "Confirmed sanctions watchlist MATCH — deal is blocked until resolved.", "compliance")
	default: // UNSCREENED
		sEarned = 0
		sDesc = "Run automated OFAC & global sanctions screening before confirming terms."
		if stage >= 2 {
			applyCap(69, "Sanctions screening has not been run yet on this active deal.", "compliance")
		}
	}
	items = append(items, makeCriterion(
		"sanctions_screening", "compliance",
		fmt.Sprintf("Sanctions Screening (%s)", status),
		sDesc, sEarned, 18, sMet, "Open Screening", "compliance", 0,
	))

	// 1B. Behavioral Risk Indicators & Red Flags (12 pts)
	var flags []RedFlag
	if len(product.RedFlags) > 0 {
		_ = json.Unmarshal(product.RedFlags, &flags)
	}
	highCount, medCount := 0, 0
	acknowledgedCount := 0
	var topFlagName string
	for _, f := range flags {
		sev := strings.ToUpper(f.Severity)
		if sev == "HIGH" {
			highCount++
			if topFlagName == "" {
				topFlagName = f.PatternName
			}
		} else if f.Acknowledged {
			acknowledgedCount++
		} else {
			medCount++
			if topFlagName == "" {
				topFlagName = f.PatternName
			}
		}
	}

	rfEarned := 12
	rfMet := true
	rfDesc := "Zero transshipment, shadow-fleet, or dual-use corridor red flags."
	if highCount > 0 {
		rfEarned = 0
		rfMet = false
		hasBlocker = true
		rfDesc = fmt.Sprintf("%d high-severity alert (%s) — address compliance action required.", highCount, topFlagName)
		applyCap(49, fmt.Sprintf("High behavioral risk flag detected: %s.", topFlagName), "compliance")
	} else if medCount > 0 {
		rfEarned = 4
		rfMet = false
		rfDesc = fmt.Sprintf("%d medium advisory flag (%s) — verify and document mitigation.", medCount, topFlagName)
		applyCap(69, fmt.Sprintf("Medium behavioral risk flag open: %s.", topFlagName), "compliance")
	} else if acknowledgedCount > 0 {
		rfDesc = fmt.Sprintf("%d advisory check(s) verified and mitigation documented.", acknowledgedCount)
	}
	items = append(items, makeCriterion(
		"behavioral_risk_flags", "compliance",
		"Behavioral & Corridor Risk Checks",
		rfDesc, rfEarned, 12, rfMet, "Review Flags", "compliance", 0,
	))

	earned := sEarned + rfEarned
	return models.HealthPillarSummary{
		Key:      "compliance",
		Label:    "Compliance & Screening",
		Earned:   earned,
		Possible: 30,
		Status:   pillarStatus(earned, 30, hasBlocker),
	}, items
}

func (s *DealHealthService) evaluateDocumentPillar(
	db *gorm.DB,
	product *models.LeadProduct,
	stage int,
	shipments []models.Shipment,
	summary StageDocReadinessSummary,
	hasSummary bool,
) (models.HealthPillarSummary, []models.HealthCriterion) {
	var items []models.HealthCriterion

	// 2A. Stage-Aware Mandatory Document Completion (22 pts)
	docEarned := 0
	docMet := false
	docDesc := ""
	if hasSummary && summary.MandatoryTotal > 0 {
		docEarned = int(math.Round(22.0 * float64(summary.MandatoryReady) / float64(summary.MandatoryTotal)))
		docMet = summary.MandatoryReady == summary.MandatoryTotal
		if docMet {
			docDesc = fmt.Sprintf("All %d mandatory Stage 1–%d documents finalized or verified.", summary.MandatoryTotal, stage)
		} else {
			previewMissing := summary.MissingDocNames
			if len(previewMissing) > 2 {
				previewMissing = append(previewMissing[:2], fmt.Sprintf("+%d more", len(summary.MissingDocNames)-2))
			}
			docDesc = fmt.Sprintf("%d of %d Stage 1–%d required documents ready (Missing: %s).",
				summary.MandatoryReady, summary.MandatoryTotal, stage, strings.Join(previewMissing, ", "))
		}
	} else {
		// Defensive fallback if workspace projection could not run
		var genCount int64
		db.Model(&models.GeneratedDocument{}).Where("product_id = ? AND status IN ('draft','finalized','final')", product.ID).Count(&genCount)
		if genCount > 0 {
			docEarned = 14
			docDesc = "Initial trade documents drafted; finish remaining stage checklists."
		} else {
			docDesc = "Generate your Stage 1 Proforma Invoice and Sales Contract."
		}
	}
	items = append(items, makeCriterion(
		"stage_mandatory_docs", "documents",
		fmt.Sprintf("Stage 1–%d Mandatory Documents", stage),
		docDesc, docEarned, 22, docMet, "Open Checklist", "workflow", stage,
	))

	// 2B. Customs & Carrier Title Hygiene (8 pts)
	hasBL := strings.TrimSpace(product.BlAwbNumber) != ""
	for _, sm := range shipments {
		if strings.TrimSpace(sm.BlNumber) != "" {
			hasBL = true
			break
		}
	}
	hasCustomsClearance := product.ExportDeclarationFiled || (hasSummary && summary.HasVerifiedCustomsDoc)
	hygEarned := 8
	hygMet := true
	hygDesc := "Customs filing and transport title gates are clear for current stage."
	hygStage := 4
	if stage == 4 && !hasCustomsClearance {
		hygEarned = 3
		hygMet = false
		hygDesc = "Stage 4 Customs clearance pending — file/verify Shipping Bill / export declaration."
	} else if stage >= 5 && (!hasCustomsClearance || !hasBL) {
		hygEarned = 2
		hygMet = false
		hygStage = 5
		if !hasBL {
			hygDesc = "Missing Master Bill of Lading / AWB number for shipped consignment."
		} else {
			hygDesc = "Confirm export customs clearance status alongside B/L verification."
		}
	}
	items = append(items, makeCriterion(
		"customs_title_hygiene", "documents",
		"Customs & B/L Gate Hygiene",
		hygDesc, hygEarned, 8, hygMet, "Go to Stage", "workflow", hygStage,
	))

	earned := docEarned + hygEarned
	return models.HealthPillarSummary{
		Key:      "documents",
		Label:    "Docs & Gates",
		Earned:   earned,
		Possible: 30,
		Status:   pillarStatus(earned, 30, false),
	}, items
}

func (s *DealHealthService) evaluateCommercialPillar(
	product *models.LeadProduct,
	stage int,
	docSummary StageDocReadinessSummary,
	hasSummary bool,
	applyCap func(int, string, string),
) (models.HealthPillarSummary, []models.HealthCriterion) {
	var items []models.HealthCriterion

	// 3A. Trade Contract & Tariff Baseline (8 pts)
	missingTerms := []string{}
	checks := []struct {
		ok   bool
		name string
	}{
		{product.TargetPrice > 0, "price"},
		{product.EstimatedQty > 0, "quantity"},
		{strings.TrimSpace(product.Incoterm) != "", "incoterm"},
		{strings.TrimSpace(product.LoadingPort) != "" && strings.TrimSpace(product.DestinationPort) != "", "POL/POD"},
		{len(strings.TrimSpace(product.Specifications)) > 20, "specs (>20 chars)"},
		{strings.TrimSpace(product.HsCode) != "", "HS code"},
	}
	passed := 0
	for _, c := range checks {
		if c.ok {
			passed++
		} else {
			missingTerms = append(missingTerms, c.name)
		}
	}
	termEarned := int(math.Round(8.0 * float64(passed) / float64(len(checks))))
	termMet := passed == len(checks)
	termDesc := "Price, quantity, HS code, Incoterm, POL/POD, and specs are all configured."
	if !termMet {
		termDesc = fmt.Sprintf("Missing trade baseline fields: %s.", strings.Join(missingTerms, ", "))
	}
	items = append(items, makeCriterion(
		"commercial_baseline", "commercial",
		"Contract Terms & HS Code",
		termDesc, termEarned, 8, termMet, "Edit Deal Info", "workflow", 1,
	))

	// 3B. Payment Security for Current Stage (9 pts)
	pm := strings.TrimSpace(product.PaymentMethod)
	hasAdvanceProof := product.PaymentVerifiedAt != nil ||
		strings.TrimSpace(product.PaymentReference) != "" ||
		(hasSummary && docSummary.HasVerifiedPaymentDoc)

	payEarned := 0
	payMet := false
	payDesc := ""
	if pm == "" {
		payDesc = "Select payment terms (L/C, TT, DP/DA) — required for PI & SPA generation."
		if stage >= 2 {
			applyCap(74, "Payment method and security instrument are not set.", "workflow")
		}
	} else if stage == 1 {
		payEarned = 9
		payMet = true
		payDesc = fmt.Sprintf("Payment terms agreed (%s); verification required in Stage 2.", pm)
	} else if stage < 7 {
		if hasAdvanceProof {
			payEarned = 9
			payMet = true
			payDesc = fmt.Sprintf("Payment instrument verified for %s.", pm)
		} else {
			payEarned = 3
			payMet = false
			payDesc = fmt.Sprintf("Stage %d active without verified %s receipt / MT700 proof.", stage, pm)
			if stage >= 3 {
				applyCap(74, fmt.Sprintf("Payment security proof (%s) is unverified past Stage 2.", pm), "workflow")
			}
		}
	} else {
		if product.BalancePaymentConfirmed || product.PaymentReceivedAt != nil || hasAdvanceProof {
			payEarned = 9
			payMet = true
			payDesc = "Full export proceeds realization confirmed."
		} else {
			payEarned = 2
			payMet = false
			payDesc = "Stage 7 requires final balance wire / eBRC realization confirmation."
			applyCap(74, "Final balance payment confirmation is missing at Stage 7.", "workflow")
		}
	}
	items = append(items, makeCriterion(
		"payment_security", "commercial",
		"Payment Instrument & Verification",
		payDesc, payEarned, 9, payMet, "Verify Payment", "workflow", 2,
	))

	// 3C. P&L Costs & Profit Margin Viability (8 pts)
	revenue := product.TargetPrice * product.EstimatedQty
	totalCost := totalDealCost(product.Costs)
	costCurrency := strings.ToUpper(strings.TrimSpace(product.Costs.Currency))
	revCurrency := strings.ToUpper(strings.TrimSpace(product.TargetCurrency))
	if costCurrency == "" {
		costCurrency = "USD"
	}
	if revCurrency == "" {
		revCurrency = "USD"
	}

	pnlEarned := 0
	pnlMet := false
	pnlDesc := "Enter deal COGS, freight, and banking fees to track real net margin."
	if product.Costs.ID != 0 && totalCost > 0 {
		if costCurrency != revCurrency && (product.ManualFxRate == nil || *product.ManualFxRate <= 0) {
			pnlEarned = 4
			pnlDesc = fmt.Sprintf("Costs in %s differ from deal currency (%s) — lock FX rate to compute margin.", costCurrency, revCurrency)
		} else {
			effCost := totalCost
			if costCurrency != revCurrency && product.ManualFxRate != nil && *product.ManualFxRate > 0 {
				// Convert cost from costCurrency to revCurrency safely if rate provided
				if revCurrency == "USD" && *product.ManualFxRate > 1.0 {
					effCost = totalCost / *product.ManualFxRate
				} else {
					effCost = totalCost * *product.ManualFxRate
				}
			}
			if revenue <= 0 {
				pnlEarned = 4
				pnlDesc = "Set deal Target Price & Quantity to compute net margin %."
			} else {
				marginPct := ((revenue - effCost) / revenue) * 100.0
				if marginPct <= 0 {
					pnlEarned = 0
					pnlMet = false
					pnlDesc = fmt.Sprintf("Negative net margin (%.1f%%) — deal is currently losing money.", marginPct)
					applyCap(69, fmt.Sprintf("Negative P&L profit margin detected (%.1f%%).", marginPct), "financials")
				} else if marginPct < 5.0 {
					pnlEarned = 5
					pnlMet = false
					pnlDesc = fmt.Sprintf("Low net margin (%.1f%%) — below 5%% safety buffer.", marginPct)
				} else {
					pnlEarned = 8
					pnlMet = true
					pnlDesc = fmt.Sprintf("Healthy net profit margin verified (+%.1f%%).", marginPct)
				}
			}
		}
	}
	items = append(items, makeCriterion(
		"pnl_margin_viability", "commercial",
		"P&L Costing & Profit Margin",
		pnlDesc, pnlEarned, 8, pnlMet, "Open Profit & Costs", "financials", 0,
	))

	earned := termEarned + payEarned + pnlEarned
	return models.HealthPillarSummary{
		Key:      "commercial",
		Label:    "Commercial & Margin",
		Earned:   earned,
		Possible: 25,
		Status:   pillarStatus(earned, 25, false),
	}, items
}

func (s *DealHealthService) evaluateLogisticsPillar(
	product *models.LeadProduct,
	stage int,
	shipments []models.Shipment,
) (models.HealthPillarSummary, []models.HealthCriterion) {
	var items []models.HealthCriterion
	now := time.Now()

	// 4A. Cargo & Shipment Readiness (8 pts)
	shipEarned := 8
	shipMet := true
	shipDesc := "Routing ports and early-stage cargo terms configured."
	if stage >= 3 {
		hasVessel := strings.TrimSpace(product.VesselName) != ""
		hasContainer := strings.TrimSpace(product.ContainerNumber) != "" ||
			(len(product.ContainersData) > 2 && string(product.ContainersData) != "null")
		hasWeights := product.GrossWeight > 0 && product.NetWeight > 0
		hasPorts := strings.TrimSpace(product.LoadingPort) != "" && strings.TrimSpace(product.DestinationPort) != ""
		for _, sm := range shipments {
			if strings.TrimSpace(sm.VesselName) != "" {
				hasVessel = true
			}
			if len(sm.Containers) > 0 || (len(sm.ContainersData) > 2 && string(sm.ContainersData) != "null") {
				hasContainer = true
			}
			if sm.GrossWeight > 0 && sm.NetWeight > 0 {
				hasWeights = true
			}
			if strings.TrimSpace(sm.PortOfLoading) != "" && strings.TrimSpace(sm.PortOfDischarge) != "" {
				hasPorts = true
			}
		}
		missingShip := []string{}
		if !hasPorts {
			missingShip = append(missingShip, "ports")
		}
		if !hasWeights {
			missingShip = append(missingShip, "gross/net weight")
		}
		if !hasVessel {
			missingShip = append(missingShip, "vessel/carrier")
		}
		if !hasContainer {
			missingShip = append(missingShip, "container/seal")
		}
		passed := 4 - len(missingShip)
		shipEarned = int(math.Round(8.0 * float64(passed) / 4.0))
		shipMet = len(missingShip) == 0
		if shipMet {
			shipDesc = "Vessel, container/equipment, ports, and weights recorded."
		} else {
			shipDesc = fmt.Sprintf("Update shipment particulars: missing %s.", strings.Join(missingShip, ", "))
		}
	}
	items = append(items, makeCriterion(
		"shipment_execution", "logistics",
		"Cargo & Shipment Particulars",
		shipDesc, shipEarned, 8, shipMet, "Open Shipments", "cargo", 0,
	))

	// 4B. Engagement Velocity & SLA Clocks (7 pts)
	sevenDaysAgo := now.AddDate(0, 0, -7)
	recentActivity := false
	for _, a := range product.Activities {
		if a.Status == models.LedgerStatusRetracted {
			continue
		}
		// Prevent backdating client timestamps from masking real deal inactivity.
		actTime := a.CreatedAt
		if !a.RecordedAt.IsZero() && a.IsBackdated {
			actTime = a.RecordedAt
		} else if a.OccurredAt != nil {
			actTime = *a.OccurredAt
		}
		if actTime.After(sevenDaysAgo) {
			recentActivity = true
			break
		}
	}

	var overdueCommitments int64
	if s.repo != nil && s.repo.GetDB() != nil {
		_ = s.repo.GetDB().Model(&models.DealCommitment{}).
			Where("product_id = ? AND status = ? AND due_at < ?", product.ID, models.CommitmentOpen, now.UTC()).
			Count(&overdueCommitments).Error
	}

	demurrageRisk := false
	for _, sm := range shipments {
		if stage < 7 && sm.LastFreeDay != nil && sm.LastFreeDay.Before(now.Add(48*time.Hour)) {
			demurrageRisk = true
			break
		}
	}

	velEarned := 0
	velMet := false
	velDesc := ""
	if demurrageRisk {
		velEarned = 2
		velDesc = "Shipment Last Free Day (LFD) is within 48 hours or overdue — demurrage risk."
	} else if overdueCommitments > 0 {
		velEarned = 3
		velDesc = fmt.Sprintf("%d overdue follow-up commitment(s) require completion or rescheduling.", overdueCommitments)
	} else if recentActivity {
		velEarned = 7
		velMet = true
		velDesc = "Active deal follow-up recorded within the last 7 days; no overdue commitments or SLA alerts."
	} else {
		velEarned = 2
		velDesc = "No call, email, or update recorded in the last 7 days — log follow-up to avoid stall."
	}
	items = append(items, makeCriterion(
		"velocity_and_sla", "logistics",
		"Activity Momentum & Demurrage SLA",
		velDesc, velEarned, 7, velMet, "Log Activity", "activity", 0,
	))

	earned := shipEarned + velEarned
	return models.HealthPillarSummary{
		Key:      "logistics",
		Label:    "Logistics & Velocity",
		Earned:   earned,
		Possible: 15,
		Status:   pillarStatus(earned, 15, false),
	}, items
}

func effectiveLineCost(est, actual float64) float64 {
	if actual > 0 {
		return actual
	}
	return est
}

func totalDealCost(c models.DealCosts) float64 {
	if c.ID == 0 {
		return 0
	}
	return effectiveLineCost(c.CostOfGoods, c.ActualCostOfGoods) +
		effectiveLineCost(c.FreightCost, c.ActualFreightCost) +
		effectiveLineCost(c.InsuranceCost, c.ActualInsuranceCost) +
		effectiveLineCost(c.InspectionFees, c.ActualInspectionFees) +
		effectiveLineCost(c.CustomsFees, c.ActualCustomsFees) +
		effectiveLineCost(c.BankCharges, c.ActualBankCharges) +
		effectiveLineCost(c.OtherCosts, c.ActualOtherCosts)
}
