package handler

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
	"errors"

	"exim-backend/internal/authz"
	"exim-backend/internal/middleware"
	"exim-backend/internal/models"
	"exim-backend/internal/service"
	"exim-backend/internal/service/ledger"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type SanctionsHandler struct {
	db                   *gorm.DB
	osClient             *service.OpenSanctionsClient
	s3                   *service.S3Service
	serper               *service.SerperService
	gemini               *service.GeminiService
	osintHealMu          sync.Mutex
	osintLastHealAttempt map[uint]time.Time
}

func NewSanctionsHandler(db *gorm.DB, osClient *service.OpenSanctionsClient, s3 *service.S3Service, serper *service.SerperService, gemini *service.GeminiService) *SanctionsHandler {
	return &SanctionsHandler{
		db:                   db,
		osClient:             osClient,
		s3:                   s3,
		serper:               serper,
		gemini:               gemini,
		osintLastHealAttempt: make(map[uint]time.Time),
	}
}

// verifyDealOwnership checks that the deal belongs to the authenticated user's firm.
// Returns the product, lead, and firm, or writes an error response and returns false.
func (h *SanctionsHandler) verifyDealOwnership(c *gin.Context, dealID uint) (*models.LeadProduct, *models.Lead, *models.FirmProfile, bool) {
	var product models.LeadProduct
	if err := h.db.First(&product, dealID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Deal not found"})
		return nil, nil, nil, false
	}

	var lead models.Lead
	if err := h.db.First(&lead, product.LeadID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Lead not found"})
		return nil, nil, nil, false
	}

	// Verify the deal belongs to the requesting user's firm AND AccessScope (if present)
	role := c.GetString("role")
	if role == "buyer" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		return nil, nil, nil, false
	}
	if scope, hasScope := middleware.GetAccessScope(c); hasScope {
		if ok, err := authz.CanAccessDeal(h.db, scope, dealID, false); err != nil || !ok {
			c.JSON(http.StatusNotFound, gin.H{"error": "Deal not found"})
			return nil, nil, nil, false
		}
	} else if role != "super_admin" {
		targetFirmID := getTargetFirmID(c)
		if lead.FirmID != targetFirmID {
			c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
			return nil, nil, nil, false
		}
	}

	// Fetch the correct firm profile for THIS user
	var firm models.FirmProfile
	h.db.Where("user_id = ?", lead.UserID).First(&firm)

	return &product, &lead, &firm, true
}

// verifyLeadOwnership verifies that a contact/lead belongs to the authenticated user's firm.
func (h *SanctionsHandler) verifyLeadOwnership(c *gin.Context, leadID uint) (*models.Lead, bool) {
	var lead models.Lead
	if err := h.db.First(&lead, leadID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Lead not found"})
		return nil, false
	}

	role := c.GetString("role")
	if role == "buyer" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		return nil, false
	}
	if scope, hasScope := middleware.GetAccessScope(c); hasScope {
		if ok, err := authz.CanAccessLead(h.db, scope, leadID, false); err != nil || !ok {
			c.JSON(http.StatusNotFound, gin.H{"error": "Lead not found"})
			return nil, false
		}
	} else if role != "super_admin" {
		targetFirmID := getTargetFirmID(c)
		if lead.FirmID != targetFirmID {
			c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
			return nil, false
		}
	}
	return &lead, true
}

// formatScreeningEntityBlock formats a screening log consistently for deal and contact compliance views.
func formatScreeningEntityBlock(db *gorm.DB, log models.SanctionsScreeningLog) (gin.H, bool, bool) {
	engineMode := log.EngineMode
	if engineMode == "" {
		engineMode = service.EngineModeLive
	}
	block := gin.H{
		"id":            log.ID,
		"status":        log.Result,
		"result":        log.Result,
		"engine_mode":   engineMode,
		"error_message": log.ErrorMessage,
		"score":         log.Score,
		"screened_at":   log.ScreenedAt,
		"entity_name":   log.EntityName,
		"entity_type":   log.EntityType,
	}

	if len(log.OsintResult) > 0 && string(log.OsintResult) != "null" {
		var osint service.OSINTResult
		if err := json.Unmarshal(log.OsintResult, &osint); err == nil && osint.EntityName != "" {
			block["osint_result"] = osint
		}
	}

	if log.Result != "CLEAR" && log.Result != "ERROR" {
		block["matched_id"] = log.MatchedID
		block["matched_caption"] = log.MatchedCaption
		block["triggered_alias"] = log.TriggeredAlias
		if log.MatchedAliases != nil {
			var aliases []string
			json.Unmarshal(log.MatchedAliases, &aliases)
			block["matched_aliases"] = aliases
		}
		if log.MatchedPrograms != nil {
			var programs []string
			json.Unmarshal(log.MatchedPrograms, &programs)
			block["matched_programs"] = programs
		}
		if log.MatchedDatasets != nil {
			var datasets []string
			json.Unmarshal(log.MatchedDatasets, &datasets)
			block["matched_datasets"] = datasets
		}
		if log.MatchedCountries != nil {
			var countries []string
			json.Unmarshal(log.MatchedCountries, &countries)
			block["matched_countries"] = countries
		}
	}

	if log.OFAC50Status != nil {
		block["ofac50_status"] = *log.OFAC50Status
		if log.OFAC50OwnerName != nil {
			block["ofac50_owner_name"] = *log.OFAC50OwnerName
		}
		if log.OFAC50OwnershipPct != nil {
			block["ofac50_ownership_pct"] = *log.OFAC50OwnershipPct
		}
	}

	var overrideCount int64
	db.Model(&models.SanctionsOverride{}).Where("screening_log_id = ?", log.ID).Count(&overrideCount)
	hasOverride := false
	hasUnresolvedMatch := false
	if overrideCount > 0 {
		hasOverride = true
		block["overridden"] = true
	} else if log.Result == "MATCH" {
		hasUnresolvedMatch = true
	}

	if log.Result != "CLEAR" && log.Result != "UNSCREENED" && log.Result != "ERROR" {
		block["latest_log"] = log
	}
	return block, hasOverride, hasUnresolvedMatch
}

// 8.1 — GET /api/compliance/deal/:dealId/status
func (h *SanctionsHandler) GetDealStatus(c *gin.Context) {
	dealIDStr := c.Param("dealId")
	dealID, err := strconv.ParseUint(dealIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid deal ID"})
		return
	}

	productPtr, leadPtr, _, ok := h.verifyDealOwnership(c, uint(dealID))
	if !ok {
		return
	}
	product := *productPtr
	lead := *leadPtr

	var logs []models.SanctionsScreeningLog
	h.db.Where("(deal_id = ? OR lead_id = ?) AND is_latest = true", dealID, product.LeadID).Find(&logs)

	entities := map[string]interface{}{
		"BUYER":        gin.H{"status": "UNSCREENED"},
		"PERSON":       gin.H{"status": "UNSCREENED"},
		"BANK":         gin.H{"status": "UNSCREENED"},
		"VESSEL":       gin.H{"status": "UNSCREENED"},
		"NOTIFY_PARTY": gin.H{"status": "UNSCREENED"},
	}

	hasUnresolvedMatch := false
	hasOverride := false

	for _, log := range logs {
		block, ov, unres := formatScreeningEntityBlock(h.db, log)
		if ov {
			hasOverride = true
		}
		if unres {
			hasUnresolvedMatch = true
		}
		entities[log.EntityType] = block
	}
	h.maybeAutoHealBuyerOSINT(lead, logs)
	if personMap, ok := entities["PERSON"].(gin.H); ok && personMap["status"] == "UNSCREENED" && strings.TrimSpace(lead.ContactName) != "" {
		entities["PERSON"] = gin.H{"status": "UNSCREENED", "entity_name": lead.ContactName}
	}
	if bankMap, ok := entities["BANK"].(gin.H); ok && bankMap["status"] == "UNSCREENED" && strings.TrimSpace(product.BankName) != "" {
		entities["BANK"] = gin.H{"status": "UNSCREENED", "entity_name": product.BankName}
	}
	if vesselMap, ok := entities["VESSEL"].(gin.H); ok && vesselMap["status"] == "UNSCREENED" && strings.TrimSpace(product.VesselName) != "" {
		entities["VESSEL"] = gin.H{"status": "UNSCREENED", "entity_name": product.VesselName}
	}
	if npMap, ok := entities["NOTIFY_PARTY"].(gin.H); ok && npMap["status"] == "UNSCREENED" && strings.TrimSpace(product.NotifyPartyName) != "" {
		entities["NOTIFY_PARTY"] = gin.H{"status": "UNSCREENED", "entity_name": product.NotifyPartyName}
	}

	var kybDocs []models.LeadKybDocument
	h.db.Where("lead_id = ? AND deleted_at IS NULL", product.LeadID).Find(&kybDocs)
	kybSummary := service.NewKybIdentityService().EvaluateContactKYB(lead, []models.LeadProduct{product}, kybDocs, logs, false)

	// Parse red flags
	var redFlags []service.RedFlag
	if product.RedFlags != nil {
		json.Unmarshal(product.RedFlags, &redFlags)
	} else {
		redFlags = []service.RedFlag{}
	}

	// Check for active OFAC country alerts
	var countryAlert models.Notification
	err = h.db.Where("deal_product_id = ? AND type = 'ofac_country_alert'", dealID).Order("created_at desc").First(&countryAlert).Error
	var countryAlertRes map[string]string
	if err == nil {
		var latestOfacEvent models.OFACDelistingEvent
		parts := strings.Split(countryAlert.Title, "(")
		if len(parts) > 1 {
			docID := strings.TrimSuffix(parts[len(parts)-1], ")")
			h.db.Where("source_document_id = ?", docID).First(&latestOfacEvent)
		}

		ruleChange := ""
		if latestOfacEvent.ID != 0 {
			ruleChange = latestOfacEvent.EntityName + "\n\n" + latestOfacEvent.ReasonText
		}

		countryAlertRes = map[string]string{
			"title":       countryAlert.Title,
			"message":     countryAlert.Message,
			"rule_change": ruleChange,
			"date":        countryAlert.CreatedAt.Format("02 Jan 2006, 15:04 MST"),
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"overall_status":       product.OverallComplianceStatus,
		"entities":             entities,
		"kyb_summary":          kybSummary,
		"token_policy":         service.GetLeadTokenPolicy(h.db, lead.FirmID, lead.ID),
		"engine_mode":          h.osClient.EngineMode(),
		"ofac50_enabled":       os.Getenv("OFAC_50_TRAVERSAL_ENABLED") == "true",
		"watchlist_health":     h.osClient.GetWatchlistHealth(),
		"red_flags":            redFlags,
		"red_flag_count":       product.RedFlagCount,
		"country_alert":        countryAlertRes,
		"has_unresolved_match": hasUnresolvedMatch,
		"has_override":         hasOverride,
		"limitations_and_disclosures": []string{
			"Local watchlist screening natively syncs 8 official government regimes: US OFAC SDN, US Trade CSL (BIS Entity List, DPL, UVL, MEU, SSI, ITAR, CMIC), UK FCDO, UN SC XML, EU FSF, Canada SEMA, Switzerland SECO, and Australia DFAT (with exact IMO, SWIFT/BIC & LEI/INN/OGRN/VAT matching).",
			"Local-only party checks (Bank, Vessel, Notify Party) do not traverse corporate 50% ownership graphs. Revoxim does not guarantee coverage of undisclosed proxy owners or AIS-spoofed vessels.",
		},
	})
}

// 8.2 — GET /api/compliance/deal/:dealId/history
func (h *SanctionsHandler) GetDealHistory(c *gin.Context) {
	dealIDStr := c.Param("dealId")
	dealID, err := strconv.ParseUint(dealIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid deal ID"})
		return
	}

	productPtr, _, _, ok := h.verifyDealOwnership(c, uint(dealID))
	if !ok {
		return
	}
	product := *productPtr

	var logs []models.SanctionsScreeningLog
	h.db.Where("(deal_id = ? OR lead_id = ?)", dealID, product.LeadID).Order("screened_at DESC").Limit(50).Find(&logs)

	c.JSON(http.StatusOK, logs)
}

// 8.3 — POST /api/compliance/deal/:dealId/screen/manual
func (h *SanctionsHandler) ManualScreen(c *gin.Context) {
	dealIDStr := c.Param("dealId")
	dealID, err := strconv.ParseUint(dealIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid deal ID"})
		return
	}
	userID, ok := extractAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	uID := userID

	var input struct {
		EntityType string `json:"entity_type"`
	}
	c.ShouldBindJSON(&input) // optional

	productPtr, leadPtr, _, ok := h.verifyDealOwnership(c, uint(dealID))
	if !ok {
		return
	}
	product := *productPtr
	lead := *leadPtr

	hasValidBuyerScreen := false
	var buyerLogCount int64
	h.db.Model(&models.SanctionsScreeningLog{}).
		Where("lead_id = ? AND entity_type = 'BUYER' AND is_latest = true AND result IN ('CLEAR', 'POSSIBLE', 'MATCH') AND (engine_mode IS NULL OR engine_mode <> 'LEGACY_SIMULATOR')", lead.ID).
		Count(&buyerLogCount)
	if buyerLogCount > 0 {
		hasValidBuyerScreen = true
	}

	typesToScreen := []string{}
	reqType := strings.ToUpper(strings.TrimSpace(input.EntityType))
	switch reqType {
	case "DEAL_PARTIES":
		typesToScreen = []string{"BANK", "VESSEL", "NOTIFY_PARTY"}
	case "":
		if hasValidBuyerScreen {
			// Buyer already screened on Contact or previous deal: only screen this deal's shipment parties for free
			typesToScreen = []string{"BANK", "VESSEL", "NOTIFY_PARTY"}
		} else {
			typesToScreen = []string{"BUYER", "BANK", "VESSEL", "NOTIFY_PARTY"}
		}
	default:
		typesToScreen = append(typesToScreen, reqType)
	}

	screenedBuyer := false
	for _, etype := range typesToScreen {
		if etype == "BUYER" {
			policyBefore, tokErr := service.ReserveManualScreenToken(h.db, lead.FirmID, lead.ID)
			if tokErr != nil {
				status := http.StatusInternalServerError
				if errors.Is(tokErr, service.ErrInsufficientScreeningTokens) {
					status = http.StatusPaymentRequired
				}
				c.JSON(status, gin.H{
					"error":        tokErr.Error(),
					"token_policy": policyBefore,
				})
				return
			}
			logRec, err := service.ScreenLeadBuyer(h.db, h.osClient, h.serper, h.gemini, lead.ID, uID, product.DestinationCountry, "MANUAL")
			if err != nil {
				_ = service.RefundManualScreenToken(h.db, lead.FirmID, policyBefore.NextScanTokenCost)
				fmt.Printf("Manual BUYER screening error for lead %d: %v\n", lead.ID, err)
			} else if logRec != nil {
				_, _, billErr := service.SettleReservedManualScreenToken(h.db, lead.FirmID, policyBefore.NextScanTokenCost, logRec.ID, logRec.Result)
				if billErr != nil {
					c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to finalize screening token billing"})
					return
				}
				screenedBuyer = true
			} else {
				_ = service.RefundManualScreenToken(h.db, lead.FirmID, policyBefore.NextScanTokenCost)
			}
			continue
		}

		var nameToScreen, exactIMO, exactSWIFT string
		switch etype {
		case "BANK":
			nameToScreen = product.BankName
			exactSWIFT = product.BankSwift
		case "VESSEL":
			nameToScreen, exactIMO = service.ResolveDealVesselIMOAndName(h.db, h.osClient, product)
		case "NOTIFY_PARTY":
			nameToScreen = product.NotifyPartyName
		}

		if nameToScreen != "" || exactIMO != "" || exactSWIFT != "" {
			res, err := service.ScreenEntityLocalOnlyWithIDs(h.osClient, nameToScreen, etype, product.DestinationCountry, exactIMO, exactSWIFT)
			if err != nil {
				fmt.Printf("Manual screening error for %s (%s): %v\n", nameToScreen, etype, err)
			}
			var dealIDPtr = &product.ID
			finalLog, _ := service.SaveScreeningResult(h.db, res, dealIDPtr, nil, &uID, "MANUAL")

			if finalLog != nil && service.ShouldRunOSINT(res, product) {
				go func(deal models.LeadProduct, logID uint, currentLead models.Lead, searchName string) {
					osintRes, err := service.RunAdverseMediaSearch(h.serper, h.gemini, searchName, deal.DestinationCountry)
					if err == nil && osintRes != nil {
						b, _ := json.Marshal(osintRes)
						h.db.Model(&models.SanctionsScreeningLog{}).Where("id = ?", logID).Update("osint_result", b)
					}
				}(product, finalLog.ID, lead, nameToScreen)
			}

			if finalLog != nil && res.EngineMode == service.EngineModeLive && res.MatchedID != "" && res.Score != nil && *res.Score >= 0.85 {
				go service.TraverseOwnershipAsync(h.osClient, res.MatchedID, finalLog.ID, h.db)
			}
		}
	}

	// Recalculate overall compliance status for this deal, attributing strictly to the real user clicking Screen.
	prevComplianceStatus := product.OverallComplianceStatus
	manualActor := extractActorContext(c, h.db, ledger.SourceUserUI)
	_ = service.RecalculateOverallComplianceStatusWithActor(h.db, product.ID, manualActor)

	// Run red flags after manual re-screening
	// Re-fetch product to get updated sanctions statuses
	h.db.First(&product, product.ID)
	// Ensure a manual screening click is recorded in the team activity feed even when status stayed unchanged (no duplicate if status changed).
	if product.OverallComplianceStatus == prevComplianceStatus && manualActor.UserID > 0 {
		screenedLabel := strings.Join(typesToScreen, ", ")
		if screenedLabel == "" {
			screenedLabel = "DEAL PARTIES"
		}
		_, _ = service.NewDealLedgerService(h.db).AppendEvent(service.AppendLedgerEventInput{
			ProductID:    product.ID,
			StageID:      product.PipelineStage,
			EventClass:   models.EventClassComplianceAudit,
			Visibility:   models.VisibilityComplianceLocked,
			Platform:     "User Action",
			ActivityType: "Manual Screening",
			Direction:    "INTERNAL",
			Outcome:      product.OverallComplianceStatus,
			Summary:      fmt.Sprintf("%s manually screened %s (%s)", manualActor.Name, screenedLabel, product.OverallComplianceStatus),
			Actor:        manualActor,
		})
	}
	flags := service.DetectRedFlags(h.db, product, lead)
	service.SaveRedFlags(h.db, product.ID, flags)

	c.JSON(http.StatusOK, gin.H{
		"status":         "success",
		"message":        "Manual screening completed",
		"screened_buyer": screenedBuyer,
		"token_policy":   service.GetLeadTokenPolicy(h.db, lead.FirmID, lead.ID),
	})
}

// 8.4 — POST /api/compliance/override
func (h *SanctionsHandler) CreateOverride(c *gin.Context) {
	role := strings.ToLower(strings.TrimSpace(c.GetString("role")))
	switch role {
	case "firm_owner", "individual", "manager":
	default:
		c.JSON(http.StatusForbidden, gin.H{"error": "only managers or firm owners can override sanctions matches"})
		return
	}

	userID, ok := extractAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	if firmID := getTargetFirmID(c); firmID > 0 {
		var mode string
		_ = h.db.Table("firm_profiles").Select("governance_mode").Where("user_id = ?", firmID).Limit(1).Scan(&mode).Error
		if strings.EqualFold(strings.TrimSpace(mode), "strict_four_eyes") {
			c.JSON(http.StatusConflict, gin.H{
				"error": "Strict Four-Eyes governance is active. Submit this sanctions override to the Approval Inbox for independent approval.",
				"code":  "APPROVAL_REQUIRED",
			})
			return
		}
	}

	var input struct {
		ScreeningLogID    uint   `json:"screening_log_id" binding:"required"`
		Decision          string `json:"decision" binding:"required"` // FALSE_POSITIVE, CONFIRMED_MATCH
		Reason            string `json:"reason" binding:"required"`
		ReferenceDocument string `json:"reference_document"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	decision := strings.ToUpper(strings.TrimSpace(input.Decision))
	if decision != "FALSE_POSITIVE" && decision != "CONFIRMED_MATCH" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "decision must be FALSE_POSITIVE or CONFIRMED_MATCH"})
		return
	}
	reason := strings.TrimSpace(input.Reason)
	refDoc := strings.TrimSpace(input.ReferenceDocument)

	var log models.SanctionsScreeningLog
	if err := h.db.First(&log, input.ScreeningLogID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Screening log not found"})
		return
	}

	if log.DealID == nil && log.LeadID == nil {
		// Fail closed on unowned / orphan screening logs.
		c.JSON(http.StatusNotFound, gin.H{"error": "Screening log not found"})
		return
	}
	if log.DealID != nil {
		if _, _, _, ok := h.verifyDealOwnership(c, *log.DealID); !ok {
			return
		}
	}
	if log.LeadID != nil {
		if _, ok := h.verifyLeadOwnership(c, *log.LeadID); !ok {
			return
		}
	}

	if log.Result != "POSSIBLE" && log.Result != "MATCH" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Only POSSIBLE or MATCH screening results can be overridden"})
		return
	}

	reasonLen := utf8.RuneCountInString(reason)
	if log.Result == "POSSIBLE" && reasonLen < 20 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Reason must be at least 20 characters for POSSIBLE matches"})
		return
	}

	if log.Result == "MATCH" {
		if reasonLen < 50 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Reason must be at least 50 characters for CONFIRMED MATCH overrides"})
			return
		}
		if refDoc == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Reference document is required for CONFIRMED MATCH overrides"})
			return
		}
	}

	now := time.Now()
	override := models.SanctionsOverride{
		ScreeningLogID:    log.ID,
		DealID:            log.DealID,
		LeadID:            log.LeadID,
		Decision:          decision,
		Reason:            reason,
		ReferenceDocument: refDoc,
		OverrideBy:        userID,
		OverrideAt:        now,
	}

	if err := h.db.Create(&override).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create override"})
		return
	}

	overrideActor := extractActorContext(c, h.db, ledger.SourceUserUI)
	if log.DealID != nil {
		_ = service.RecalculateOverallComplianceStatusWithActor(h.db, *log.DealID, overrideActor)
	}
	if log.LeadID != nil {
		_ = service.SyncLeadAndDealsFromBuyerScreeningWithActor(h.db, *log.LeadID, overrideActor)
	}

	c.JSON(http.StatusCreated, override)
}

// 8.5 — GET /api/compliance/lead/:leadId/status
func (h *SanctionsHandler) GetLeadStatus(c *gin.Context) {
	leadIDStr := c.Param("leadId")
	leadID, err := strconv.ParseUint(leadIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid lead ID"})
		return
	}

	lead, ok := h.verifyLeadOwnership(c, uint(leadID))
	if !ok {
		return
	}

	var logs []models.SanctionsScreeningLog
	h.db.Where("lead_id = ? AND entity_type IN ('BUYER','PERSON') AND is_latest = true", leadID).Find(&logs)

	var deals []models.LeadProduct
	h.db.Where("lead_id = ? AND deleted_at IS NULL", leadID).Find(&deals)
	var kybDocs []models.LeadKybDocument
	h.db.Where("lead_id = ? AND deleted_at IS NULL", leadID).Find(&kybDocs)

	kybSvc := service.NewKybIdentityService()
	var kybSummary service.ContactKybAssessment
	if lead.EmailMxStatus == "" || lead.EmailMxStatus == "UNCHECKED" {
		if persisted, pErr := kybSvc.EvaluateAndPersist(h.db, lead.ID); pErr == nil && persisted != nil {
			kybSummary = *persisted
		} else {
			kybSummary = kybSvc.EvaluateContactKYB(*lead, deals, kybDocs, logs, true)
		}
	} else {
		kybSummary = kybSvc.EvaluateContactKYB(*lead, deals, kybDocs, logs, false)
	}

	disclosures := []string{
		"Sanctions screening relies on governmental lists (OFAC, EU, DFAT, UN) and adverse media datasets.",
	}

	var defaultPerson interface{}
	if strings.TrimSpace(lead.OrganizationName) != "" && strings.TrimSpace(lead.ContactName) != "" && !strings.EqualFold(lead.OrganizationName, lead.ContactName) {
		defaultPerson = gin.H{"status": "UNSCREENED", "entity_name": lead.ContactName}
	}

	tokenPolicy := service.GetLeadTokenPolicy(h.db, lead.FirmID, lead.ID)

	if len(logs) == 0 {
		resp := gin.H{
			"status":                      "UNSCREENED",
			"engine_mode":                 h.osClient.EngineMode(),
			"entity_name":                 lead.OrganizationName,
			"contact_name":                lead.ContactName,
			"lead_status":                 lead.Status,
			"kyb_summary":                 kybSummary,
			"token_policy":                tokenPolicy,
			"limitations_and_disclosures": disclosures,
		}
		if defaultPerson != nil {
			resp["person"] = defaultPerson
		}
		c.JSON(http.StatusOK, resp)
		return
	}

	var buyerBlock gin.H
	var personBlock gin.H
	hasOverride := false
	worstRank := 0
	var primaryBlock gin.H
	var osintPayload interface{}

	rankFn := func(status string) int {
		switch status {
		case "MATCH":
			return 5
		case "POSSIBLE":
			return 4
		case "ERROR":
			return 3
		case "CLEAR":
			return 2
		default:
			return 1
		}
	}

	for _, lg := range logs {
		block, ov, _ := formatScreeningEntityBlock(h.db, lg)
		if ov {
			hasOverride = true
		}
		if lg.EntityType == "BUYER" {
			buyerBlock = block
			if val, exists := block["osint_result"]; exists {
				osintPayload = val
			}
		} else if lg.EntityType == "PERSON" {
			personBlock = block
			if osintPayload == nil {
				if val, exists := block["osint_result"]; exists {
					osintPayload = val
				}
			}
		}
		if r := rankFn(lg.Result); r > worstRank {
			worstRank = r
			primaryBlock = block
		}
	}
	if lead != nil {
		h.maybeAutoHealBuyerOSINT(*lead, logs)
	}

	if buyerBlock == nil {
		buyerBlock = primaryBlock
	}
	if primaryBlock == nil {
		primaryBlock = buyerBlock
	}

	// Copy primaryBlock cleanly and attach composite fields for Company + Person + KYB + OSINT
	resp := gin.H{}
	for k, v := range primaryBlock {
		resp[k] = v
	}
	if lead.OrganizationName != "" {
		resp["entity_name"] = lead.OrganizationName
	}
	resp["contact_name"] = lead.ContactName
	resp["lead_status"] = lead.Status
	resp["has_override"] = hasOverride
	resp["buyer"] = buyerBlock
	if personBlock != nil {
		resp["person"] = personBlock
	} else if defaultPerson != nil {
		resp["person"] = defaultPerson
	}
	if osintPayload != nil {
		resp["osint_result"] = osintPayload
	}
	resp["kyb_summary"] = kybSummary
	resp["token_policy"] = tokenPolicy
	resp["limitations_and_disclosures"] = disclosures
	c.JSON(http.StatusOK, resp)
}

// 8.5b — POST /api/compliance/lead/:leadId/screen
func (h *SanctionsHandler) ManualScreenLead(c *gin.Context) {
	leadID, err := strconv.ParseUint(c.Param("leadId"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid lead ID"})
		return
	}
	lead, ok := h.verifyLeadOwnership(c, uint(leadID))
	if !ok {
		return
	}
	userID, ok := extractAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	uID := userID

	policyBefore, tokErr := service.ReserveManualScreenToken(h.db, lead.FirmID, lead.ID)
	if tokErr != nil {
		status := http.StatusInternalServerError
		if errors.Is(tokErr, service.ErrInsufficientScreeningTokens) {
			status = http.StatusPaymentRequired
		}
		c.JSON(status, gin.H{
			"error":        tokErr.Error(),
			"token_policy": policyBefore,
		})
		return
	}

	logRec, err := service.ScreenLeadBuyer(h.db, h.osClient, h.serper, h.gemini, lead.ID, uID, lead.BuyerCountry, "MANUAL")
	if err != nil {
		_ = service.RefundManualScreenToken(h.db, lead.FirmID, policyBefore.NextScanTokenCost)
		c.JSON(http.StatusBadGateway, gin.H{"error": fmt.Sprintf("Buyer screening failed: %v", err)})
		return
	}

	var tokensUsed int
	billingTier := service.BillingTierIncluded
	if logRec != nil {
		var billErr error
		tokensUsed, billingTier, billErr = service.SettleReservedManualScreenToken(h.db, lead.FirmID, policyBefore.NextScanTokenCost, logRec.ID, logRec.Result)
		if billErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to finalize screening token billing"})
			return
		}
	} else {
		_ = service.RefundManualScreenToken(h.db, lead.FirmID, policyBefore.NextScanTokenCost)
	}

	_, _ = service.NewKybIdentityService().EvaluateAndPersist(h.db, lead.ID)

	var updatedLead models.Lead
	h.db.First(&updatedLead, lead.ID)

	engineMode := h.osClient.EngineMode()
	errorMsg := ""
	if logRec != nil {
		if logRec.EngineMode != "" {
			engineMode = logRec.EngineMode
		}
		errorMsg = logRec.ErrorMessage
	}

	c.JSON(http.StatusOK, gin.H{
		"status":           "success",
		"message":          "Buyer screening completed",
		"sanctions_status": updatedLead.SanctionsStatus,
		"lead_status":      updatedLead.Status,
		"engine_mode":      engineMode,
		"error_message":    errorMsg,
		"tokens_used":      tokensUsed,
		"billing_tier":     billingTier,
		"token_policy":     service.GetLeadTokenPolicy(h.db, lead.FirmID, lead.ID),
	})
}

func (h *SanctionsHandler) refreshBuyerOSINTLog(lead models.Lead, buyerLog *models.SanctionsScreeningLog) (*service.OSINTResult, error) {
	if buyerLog == nil {
		return nil, fmt.Errorf("buyer screening log missing")
	}
	searchName := strings.TrimSpace(lead.OrganizationName)
	if searchName == "" {
		searchName = strings.TrimSpace(lead.ContactName)
	}
	if searchName == "" {
		searchName = buyerLog.EntityName
	}

	osintRes, err := service.RunAdverseMediaSearch(h.serper, h.gemini, searchName, lead.BuyerCountry)
	if err != nil {
		return nil, err
	}
	if osintRes != nil {
		b, _ := json.Marshal(osintRes)
		if err := h.db.Model(&models.SanctionsScreeningLog{}).Where("id = ?", buyerLog.ID).Update("osint_result", b).Error; err != nil {
			return nil, err
		}
		if osintRes.Risk == "HIGH" {
			h.db.Model(&models.Lead{}).Where("id = ? AND sanctions_status = 'CLEAR'", lead.ID).Update("sanctions_status", "POSSIBLE")
			_ = service.SyncLeadAndDealsFromBuyerScreening(h.db, lead.ID)
		}
	}
	return osintRes, nil
}

// maybeAutoHealBuyerOSINT triggers at most one background news refresh per lead every 5 minutes
// when a previous BUYER log stored a stale UNAVAILABLE snapshot, costing 0 tokens and 0 OpenSanctions calls.
func (h *SanctionsHandler) maybeAutoHealBuyerOSINT(lead models.Lead, logs []models.SanctionsScreeningLog) {
	if h.serper == nil || h.gemini == nil || lead.ID == 0 {
		return
	}
	var buyerLog *models.SanctionsScreeningLog
	for i := range logs {
		if logs[i].EntityType == "BUYER" {
			buyerLog = &logs[i]
			break
		}
	}
	if buyerLog == nil || len(buyerLog.OsintResult) == 0 || string(buyerLog.OsintResult) == "null" {
		return
	}
	var existing service.OSINTResult
	if err := json.Unmarshal(buyerLog.OsintResult, &existing); err != nil {
		return
	}
	if existing.Status != "UNAVAILABLE" || time.Since(existing.SearchedAt) < 2*time.Minute {
		return
	}

	h.osintHealMu.Lock()
	if h.osintLastHealAttempt == nil {
		h.osintLastHealAttempt = make(map[uint]time.Time)
	}
	if last, ok := h.osintLastHealAttempt[lead.ID]; ok && time.Since(last) < 5*time.Minute {
		h.osintHealMu.Unlock()
		return
	}
	h.osintLastHealAttempt[lead.ID] = time.Now()
	h.osintHealMu.Unlock()

	lCopy := lead
	logCopy := *buyerLog
	go func() {
		_, _ = h.refreshBuyerOSINTLog(lCopy, &logCopy)
	}()
}

// POST /api/compliance/lead/:leadId/osint/refresh
// Refreshes adverse media news for an already-screened buyer with 0 Buyer Tokens and 0 OpenSanctions credits.
func (h *SanctionsHandler) RefreshLeadOSINT(c *gin.Context) {
	leadID, err := strconv.ParseUint(c.Param("leadId"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid lead ID"})
		return
	}
	lead, ok := h.verifyLeadOwnership(c, uint(leadID))
	if !ok {
		return
	}

	var buyerLog models.SanctionsScreeningLog
	if err := h.db.Where("lead_id = ? AND entity_type = 'BUYER' AND is_latest = true", lead.ID).First(&buyerLog).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Screen buyer watchlists first before refreshing news."})
		return
	}

	osintRes, err := h.refreshBuyerOSINTLog(*lead, &buyerLog)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": fmt.Sprintf("Failed to refresh news check: %v", err)})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":       "success",
		"osint_result": osintRes,
		"tokens_used":  0,
	})
}

// 8.6 — GET /api/compliance/health (super_admin only; omits internal service URL)
func (h *SanctionsHandler) HealthCheck(c *gin.Context) {
	isHealthy := h.osClient.IsHealthy()
	c.JSON(http.StatusOK, gin.H{
		"healthy":          isHealthy,
		"engine_mode":      h.osClient.EngineMode(),
		"watchlist_health": h.osClient.GetWatchlistHealth(),
	})
}

// 8.7 — GET /api/compliance/deal/:dealId/certificate
func (h *SanctionsHandler) GetComplianceCertificate(c *gin.Context) {
	dealIDStr := c.Param("dealId")
	dealID, err := strconv.ParseUint(dealIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid deal ID"})
		return
	}

	productPtr, leadPtr, firmPtr, ok := h.verifyDealOwnership(c, uint(dealID))
	if !ok {
		return
	}
	product := *productPtr
	lead := *leadPtr
	firm := *firmPtr

	var logs []models.SanctionsScreeningLog
	h.db.Where("(deal_id = ? OR lead_id = ?) AND is_latest = true", dealID, product.LeadID).Find(&logs)

	var overrides []models.SanctionsOverride
	if len(logs) > 0 {
		var logIDs []uint
		for _, l := range logs {
			logIDs = append(logIDs, l.ID)
		}
		h.db.Where("screening_log_id IN ?", logIDs).Preload("User").Find(&overrides)
	}

	var redFlags []service.RedFlag
	if product.RedFlags != nil {
		json.Unmarshal(product.RedFlags, &redFlags)
	} else {
		redFlags = []service.RedFlag{}
	}

	// Safety: Wait for any pending OFAC50 traversals to complete (max 10 seconds)
	service.WaitForPendingTraversals(h.db, uint(dealID), product.LeadID, 10*time.Second)

	// 1. Generate PublicID BEFORE rendering so the PDF embeds its own Certificate ID & verify URL.
	var randBuf [12]byte
	if _, err := rand.Read(randBuf[:]); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate certificate ID"})
		return
	}
	certPublicID := "cert_" + hex.EncodeToString(randBuf[:])

	pdfBytes, err := service.RenderComplianceCertificatePDFWithID(certPublicID, product, lead, firm, logs, overrides, redFlags)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate certificate", "details": err.Error()})
		return
	}

	// 2. Build canonical snapshot
	snapshotJSON, snapshotHash, err := service.BuildComplianceSnapshot(product, lead, firm, logs, overrides, redFlags)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to canonicalize snapshot", "details": err.Error()})
		return
	}

	// 3. Compute PDF SHA-256 AFTER embedding certPublicID
	pdfHash := service.ComputeSHA256(pdfBytes)

	// 4. Save immutable record (honest HASH_ONLY status until RFC 3161 TSA is configured)
	var generatedBy uint
	if v, ok := c.Get("user_id"); ok {
		if id, ok := v.(uint); ok {
			generatedBy = id
		}
	}
	certRecord := models.ComplianceCertificate{
		PublicID:     certPublicID,
		DealID:       product.ID,
		LeadID:       product.LeadID,
		Sha256Hash:   pdfHash,
		S3Url:        "", // Will be updated
		SnapshotData: snapshotJSON,
		SnapshotHash: snapshotHash,
		TsaStatus:    "HASH_ONLY",
		GeneratedBy:  generatedBy,
	}
	// We need the ID/PublicID for S3 naming, so create first
	if err := h.db.Create(&certRecord).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save certificate metadata", "details": err.Error()})
		return
	}

	// 4. Store PDF in S3 with AES-256 encryption
	s3Url := "local_fallback"
	if h.s3 != nil {
		url, err := h.s3.UploadCertificate(certRecord.PublicID, pdfBytes)
		if err == nil {
			s3Url = url
		} else {
			// Log error but don't fail the request since we can still send the PDF locally
			_ = err // log.Printf("[S3] Upload failed: %v", err)
		}
	}

	h.db.Model(&models.ComplianceCertificate{}).Where("id = ?", certRecord.ID).Update("s3_url", s3Url)

	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", `inline; filename="Compliance_Certificate_`+dealIDStr+`.pdf"`)
	// Also pass back the public ID in a custom header so the client knows it
	c.Header("X-Revoxim-Cert-ID", certRecord.PublicID)
	c.Data(http.StatusOK, "application/pdf", pdfBytes)
}

// POST /api/compliance/deal/:dealId/red-flag/acknowledge
func (h *SanctionsHandler) AcknowledgeRedFlag(c *gin.Context) {
	dealID, err := strconv.ParseUint(c.Param("dealId"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid deal ID"})
		return
	}

	var input struct {
		PatternCode string `json:"pattern_code" binding:"required"`
		Note        string `json:"note" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	actor := ledger.ResolveActorFromDB(h.db, getTargetUserID(c), getTargetFirmID(c), c.GetString("role"), ledger.SourceUserUI, c.ClientIP())
	updated, err := service.AcknowledgeRedFlag(h.db, uint(dealID), getTargetFirmID(c), input.PatternCode, input.Note, actor)
	if err != nil {
		handleLedgerError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":   "Advisory risk check verified",
		"red_flags": updated,
	})
}
