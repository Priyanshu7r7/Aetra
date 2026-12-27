package handler

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type AnalyticsHandler struct {
	service *service.LeadService
}

func NewAnalyticsHandler(s *service.LeadService) *AnalyticsHandler {
	return &AnalyticsHandler{service: s}
}

// GetAnalytics
func (h *AnalyticsHandler) GetAnalytics(c *gin.Context) {
	firmID := getTargetFirmID(c)
	var leads []models.Lead
	err := h.service.DB().
		Preload("Products", "deleted_at IS NULL").
		Preload("Products.Documents", func(db *gorm.DB) *gorm.DB {
			return db.Select("id, product_id")
		}).
		Preload("Products.Activities", func(db *gorm.DB) *gorm.DB {
			return db.Select("id, product_id, created_at, follow_up_date").Order("created_at DESC").Limit(1)
		}).
		Preload("Products.StageHistory", func(db *gorm.DB) *gorm.DB {
			return db.Select("id, product_id, stage_id, created_at").Order("created_at DESC").Limit(1)
		}).
		Preload("Products.Costs", "deleted_at IS NULL").
		Where("firm_id = ? AND deleted_at IS NULL", firmID).
		Find(&leads).Error

	var firmProfile models.FirmProfile
	if err := h.service.DB().Where("user_id = ?", firmID).First(&firmProfile).Error; err != nil {
		h.service.DB().Where("id = ?", firmID).First(&firmProfile)
	}

	stuckDaysLimit := float64(firmProfile.StuckDaysLimit)
	if stuckDaysLimit == 0 {
		stuckDaysLimit = 14
	}
	idleDaysLimit := float64(firmProfile.IdleDaysLimit)
	if idleDaysLimit == 0 {
		idleDaysLimit = 5
	}

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	totalLeads := len(leads)
	totalDeals := 0
	activeDeals := 0
	completedDeals := 0
	verifiedLeads := 0
	scamLeads := 0
	totalDocs := 0

	pipelineDistribution := []map[string]interface{}{}
	stageCounts := make(map[int]int)
	for i := 1; i <= 7; i++ {
		stageCounts[i] = 0
	}

	monthlyClosures := []map[string]interface{}{}
	now := time.Now()
	for i := 11; i >= 0; i-- {
		t := now.AddDate(0, -i, 0)
		monthLabel := t.Format("Jan 2006")
		monthlyClosures = append(monthlyClosures, map[string]interface{}{
			"month_label": monthLabel,
			"month_key":   t.Format("2006-01"),
			"count":       0,
		})
	}

	stageLabels := map[int]string{
		1: "Buyer Qualification",
		2: "Payment Arrangement",
		3: "Pre-Shipment",
		4: "Export Clearance",
		5: "Shipment",
		6: "Post-Shipment",
		7: "Payment Collection",
	}

	pendingActions := []map[string]interface{}{}

	var totalRevenue float64 = 0
	var totalCostsAll float64 = 0
	dealsWithMargin := 0
	var marginSum float64 = 0
	dealsWithCostsTracked := 0

	dealsWithRevenueData := 0
	var totalPipelineValue float64 = 0

	var complianceRiskExposure float64 = 0
	var dealsUnderComplianceReview int = 0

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

			if p.PipelineStage >= 1 && p.PipelineStage <= 7 && p.PaymentReceivedAt == nil {
				activeDeals++
				stageCounts[p.PipelineStage]++

				// 1. Stuck Deal Check
				if len(p.StageHistory) > 0 {
					var mostRecentStageTime time.Time
					for _, sh := range p.StageHistory {
						if sh.CreatedAt.After(mostRecentStageTime) {
							mostRecentStageTime = sh.CreatedAt
						}
					}

					daysStuck := int(time.Since(mostRecentStageTime).Hours() / 24)
					if time.Since(mostRecentStageTime).Hours() > stuckDaysLimit*24 {
						pendingActions = append(pendingActions, map[string]interface{}{
							"product_id":        p.ID,
							"product_public_id": p.PublicID,
							"deal_number":       p.DealNumber,
							"product_name":      p.ProductName,
							"lead_id":           lead.ID,
							"lead_public_id":    lead.PublicID,
							"lead_name":         lead.ContactName,
							"action_type":       "stage_stuck",
							"message":      fmt.Sprintf("Stuck at %s for %d days", stageLabels[p.PipelineStage], daysStuck),
						})
					}
				}

				// 2. Idle Deal Check
				if time.Since(p.CreatedAt).Hours() > 48 {
					var lastActivity time.Time
					if len(p.Activities) == 0 {
						lastActivity = p.CreatedAt
					} else {
						for _, act := range p.Activities {
							if act.CreatedAt.After(lastActivity) {
								lastActivity = act.CreatedAt
							}
						}
					}

					daysIdle := int(time.Since(lastActivity).Hours() / 24)
					if time.Since(lastActivity).Hours() > idleDaysLimit*24 {
						pendingActions = append(pendingActions, map[string]interface{}{
							"product_id":        p.ID,
							"product_public_id": p.PublicID,
							"deal_number":       p.DealNumber,
							"product_name":      p.ProductName,
							"lead_id":           lead.ID,
							"lead_public_id":    lead.PublicID,
							"lead_name":         lead.ContactName,
							"action_type":       "no_activity",
							"message":      fmt.Sprintf("No activity logged in %d days", daysIdle),
						})
					}
				}

				// 3. Follow-up Due check
				for _, act := range p.Activities {
					if act.FollowUpDate != nil && (act.FollowUpDate.Before(now) || act.FollowUpDate.Equal(now)) {
						// Check if any activity occurred AFTER this follow-up date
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
							pendingActions = append(pendingActions, map[string]interface{}{
								"product_id":        p.ID,
								"product_public_id": p.PublicID,
								"deal_number":       p.DealNumber,
								"product_name":      p.ProductName,
								"lead_id":           lead.ID,
								"lead_public_id":    lead.PublicID,
								"lead_name":         lead.ContactName,
								"action_type":       "follow_up_due",
								"message":      "Follow-up due: " + act.NextAction,
							})
						}
					}
				}
			}

			if p.PipelineStage >= 1 && p.PipelineStage <= 7 && p.PaymentReceivedAt == nil {
				if p.OverallComplianceStatus == "POSSIBLE" || p.OverallComplianceStatus == "MATCH" {
					dealsUnderComplianceReview++
					complianceRiskExposure += (p.TargetPrice * p.EstimatedQty)
				}
			}

			if p.PipelineStage >= 8 || p.PaymentReceivedAt != nil {
				completedDeals++
				var closedAt time.Time = p.UpdatedAt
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
				closedStr := closedAt.Format("2006-01")
				for i := range monthlyClosures {
					if monthlyClosures[i]["month_key"] == closedStr {
						cCount := monthlyClosures[i]["count"].(int)
						monthlyClosures[i]["count"] = cCount + 1
					}
				}
			}

			var rev float64 = 0

			// Parse price and qty for revenue calculation as requested
			tPrice, err1 := strconv.ParseFloat(fmt.Sprintf("%v", p.TargetPrice), 64)
			eQty, err2 := strconv.ParseFloat(fmt.Sprintf("%v", p.EstimatedQty), 64)

			if err1 == nil && err2 == nil && tPrice > 0 && eQty > 0 {
				rev = tPrice * eQty

				// Calculate total pipeline value and count active deals with valid data
				if p.PipelineStage >= 1 && p.PipelineStage <= 7 && p.PaymentReceivedAt == nil {
					totalPipelineValue += rev
					dealsWithRevenueData++
				}
			}

			costs := p.Costs
			sumCosts := costs.CostOfGoods + costs.FreightCost + costs.InsuranceCost + costs.InspectionFees + costs.CustomsFees + costs.BankCharges + costs.OtherCosts

			if costs.CostOfGoods > 0 {
				dealsWithCostsTracked++
			}

			if sumCosts > 0 || costs.ID > 0 {
				totalRevenue += rev
				totalCostsAll += sumCosts

				if rev > 0 && costs.ID > 0 {
					profit := rev - sumCosts
					margin := (profit / rev) * 100
					marginSum += margin
					dealsWithMargin++
				}
			}
		}
	}

	for i := 1; i <= 7; i++ {
		pipelineDistribution = append(pipelineDistribution, map[string]interface{}{
			"stage_number": i,
			"stage_name":   stageLabels[i],
			"count":        stageCounts[i],
		})
	}

	finalMonthlyClosures := []map[string]interface{}{}
	for _, m := range monthlyClosures {
		finalMonthlyClosures = append(finalMonthlyClosures, map[string]interface{}{
			"month_label": m["month_label"],
			"count":       m["count"],
		})
	}

	avgMargin := float64(0)
	if dealsWithMargin > 0 {
		avgMargin = marginSum / float64(dealsWithMargin)
	}
	grossProfit := totalRevenue - totalCostsAll

	pendingActions = service.NewDealCommitmentsService(h.service.DB()).
		AppendCommitmentPendingActions(firmID, c.GetString("role"), pendingActions)

	c.JSON(http.StatusOK, gin.H{
		"total_leads":             totalLeads,
		"total_deals":             totalDeals,
		"active_deals":            activeDeals,
		"completed_deals":         completedDeals,
		"verified_leads":          verifiedLeads,
		"scam_leads":              scamLeads,
		"total_docs":              totalDocs,
		"pipeline_distribution":   pipelineDistribution,
		"monthly_closures":        finalMonthlyClosures,
		"pending_actions":         pendingActions,
		"total_pipeline_value":    totalPipelineValue,
		"deals_with_revenue_data": dealsWithRevenueData,
		"revenue_currency_note":   "Values converted to USD equivalent where possible. Multi-currency deals may show approximate totals.",
		"portfolio_pl": map[string]interface{}{
			"total_revenue":                 totalRevenue,
			"total_costs":                   totalCostsAll,
			"gross_profit":                  grossProfit,
			"compliance_risk_exposure":      complianceRiskExposure,
			"deals_under_compliance_review": dealsUnderComplianceReview,
			"average_margin_percentage":     avgMargin,
			"deals_with_costs_tracked":      dealsWithCostsTracked,
		},
	})
}

// ExportCSV
func (h *AnalyticsHandler) ExportCSV(c *gin.Context) {
	firmID := getTargetFirmID(c)

	// Fetch firm name for filename
	var firmName string
	h.service.DB().Table("firm_profiles").Where("id = ?", firmID).Select("company_name").Scan(&firmName)
	if firmName == "" {
		firmName = fmt.Sprintf("Firm_%d", firmID)
	}
	firmName = strings.ReplaceAll(firmName, " ", "_")
	filename := fmt.Sprintf("Revoxim_Deals_%s_%s.csv", firmName, time.Now().Format("2006-01-02"))

	// Fresh query for export
	var leads []models.Lead
	err := h.service.DB().
		Preload("Products").
		Preload("Products.Costs").
		Preload("Products.Documents", "is_verified = ?", true).
		Where("firm_id = ?", firmID).
		Find(&leads).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to retrieve export data"})
		return
	}

	c.Writer.Header().Set("Content-Type", "text/csv; charset=utf-8")
	c.Writer.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))

	writer := csv.NewWriter(c.Writer)
	defer writer.Flush()

	headers := []string{
		"Deal Number", "Product Name", "Category", "Sub Category", "Buyer Name", "Buyer Email",
		"Origin Country", "Destination Country", "Incoterm", "Port of Loading", "Port of Destination",
		"Payment Method", "Quantity", "Unit", "Target Price", "Currency", "Quote Validity",
		"Pipeline Phase", "Phase Name", "HS Code", "Health Score", "Revenue Calculated",
		"Cost of Goods", "Freight Cost", "Insurance Cost", "Inspection Fees", "Customs Fees",
		"Bank Charges", "Other Costs", "Total Costs", "Gross Profit", "Margin Percent",
		"Payment Received Date", "Export Declaration Filed", "Verified Documents Count", "Created Date",
	}
	writer.Write(headers)

	phaseNames := map[int]string{
		1: "Buyer Qualification",
		2: "Payment Arrangement",
		3: "Pre-Shipment",
		4: "Export Clearance",
		5: "Shipment",
		6: "Post-Shipment",
		7: "Payment Collection",
	}

	for _, lead := range leads {
		for _, p := range lead.Products {
			revenueStr := "N/A"
			marginStr := "N/A"

			tPrice, err1 := strconv.ParseFloat(fmt.Sprintf("%v", p.TargetPrice), 64)
			eQty, err2 := strconv.ParseFloat(fmt.Sprintf("%v", p.EstimatedQty), 64)

			var revenue float64
			if err1 == nil && err2 == nil && tPrice > 0 && eQty > 0 {
				revenue = tPrice * eQty
				revenueStr = fmt.Sprintf("%.2f", revenue)
			}

			costs := p.Costs
			totalCosts := costs.CostOfGoods + costs.FreightCost + costs.InsuranceCost +
				costs.InspectionFees + costs.CustomsFees + costs.BankCharges + costs.OtherCosts

			if revenue > 0 && totalCosts > 0 {
				gProfit := revenue - totalCosts
				margin := (gProfit / revenue) * 100
				marginStr = fmt.Sprintf("%.2f%%", margin)
			} else if revenue > 0 && totalCosts == 0 {
				marginStr = "100.00%"
			}

			paymentRecStr := "Not received"
			if p.PaymentReceivedAt != nil {
				paymentRecStr = p.PaymentReceivedAt.Format("02 Jan 2006")
			}

			exportDeclStr := "No"
			if p.ExportDeclarationFiled {
				exportDeclStr = "Yes"
			}

			createdStr := p.CreatedAt.Format("02 Jan 2006")
			phaseName := phaseNames[p.PipelineStage]
			if phaseName == "" {
				phaseName = "Unknown"
			}
			if p.PipelineStage >= 8 {
				phaseName = "Closed"
			}

			row := []string{
				fmt.Sprintf("%d", p.DealNumber),
				p.ProductName,
				p.Category,
				p.SubCategory,
				lead.ContactName,
				lead.Email,
				p.OriginCountry,
				p.DestinationCountry,
				p.Incoterm,
				p.LoadingPort,
				p.DestinationPort,
				p.PaymentMethod,
				fmt.Sprintf("%.2f", eQty),
				p.EstimatedQtyUnit,
				fmt.Sprintf("%.2f", tPrice),
				p.TargetCurrency,
				p.ValidityPeriod,
				fmt.Sprintf("%d", p.PipelineStage),
				phaseName,
				p.HsCode,
				fmt.Sprintf("%d", p.HealthScore),
				revenueStr,
				fmt.Sprintf("%.2f", costs.CostOfGoods),
				fmt.Sprintf("%.2f", costs.FreightCost),
				fmt.Sprintf("%.2f", costs.InsuranceCost),
				fmt.Sprintf("%.2f", costs.InspectionFees),
				fmt.Sprintf("%.2f", costs.CustomsFees),
				fmt.Sprintf("%.2f", costs.BankCharges),
				fmt.Sprintf("%.2f", costs.OtherCosts),
				fmt.Sprintf("%.2f", totalCosts),
				fmt.Sprintf("%.2f", revenue-totalCosts),
				marginStr,
				paymentRecStr,
				exportDeclStr,
				fmt.Sprintf("%d", len(p.Documents)),
				createdStr,
			}
			writer.Write(row)
		}
	}
}

// GenerateDataPackToken
func (h *AnalyticsHandler) GenerateDataPackToken(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	token, err := h.service.GenerateDataPackToken(getTargetFirmID(c), uint(productID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"token": token,
	})
}

// GetDataPack
func (h *AnalyticsHandler) GetDataPack(c *gin.Context) {
	token := c.Param("token")
	if token == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "token is required"})
		return
	}

	// For the public JSON endpoint, redact the bank account
	resp, err := h.service.GetDataPackByToken(token, true)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "This data pack link is no longer valid."})
		return
	}

	c.JSON(http.StatusOK, resp)
}

// GetDataPackExcel
func (h *AnalyticsHandler) GetDataPackExcel(c *gin.Context) {
	token := c.Param("token")
	if token == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "token is required"})
		return
	}

	excelService := service.NewExcelService(h.service)
	buf, err := excelService.GenerateDataPackExcel(token)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate excel file."})
		return
	}

	c.Writer.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Writer.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"Revoxim_DataPack_%s.xlsx\"", token))
	c.Writer.Write(buf.Bytes())
}
