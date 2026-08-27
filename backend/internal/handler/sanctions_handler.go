package handler

import (
	"encoding/json"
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

type SanctionsHandler struct {
	db       *gorm.DB
	osClient *service.OpenSanctionsClient
	s3       *service.S3Service
	serper   *service.SerperService
	gemini   *service.GeminiService
}

func NewSanctionsHandler(db *gorm.DB, osClient *service.OpenSanctionsClient, s3 *service.S3Service, serper *service.SerperService, gemini *service.GeminiService) *SanctionsHandler {
	return &SanctionsHandler{
		db:       db,
		osClient: osClient,
		s3:       s3,
		serper:   serper,
		gemini:   gemini,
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

	// Verify the deal belongs to the requesting user's firm
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")

	// Super admins can access everything
	if role != "super_admin" {
		firmID, hasFirm := c.Get("firm_id")
		if hasFirm && lead.FirmID != firmID.(uint) {
			c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
			return nil, nil, nil, false
		}
		// Fallback: if no firm_id in JWT, check user_id matches
		if !hasFirm && lead.UserID != userID.(uint) {
			c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
			return nil, nil, nil, false
		}
	}

	// Fetch the correct firm profile for THIS user
	var firm models.FirmProfile
	h.db.Where("user_id = ?", lead.UserID).First(&firm)

	return &product, &lead, &firm, true
}

// 8.1 — GET /api/compliance/deal/:dealId/status
func (h *SanctionsHandler) GetDealStatus(c *gin.Context) {
	dealIDStr := c.Param("dealId")
	dealID, err := strconv.ParseUint(dealIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid deal ID"})
		return
	}

	var product models.LeadProduct
	if err := h.db.First(&product, dealID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Deal not found"})
		return
	}

	var logs []models.SanctionsScreeningLog
	h.db.Where("(deal_id = ? OR lead_id = ?) AND is_latest = true", dealID, product.LeadID).Find(&logs)

	// Format entities block
	entities := map[string]interface{}{
		"BUYER":        gin.H{"status": "UNSCREENED"},
		"BANK":         gin.H{"status": "UNSCREENED"},
		"VESSEL":       gin.H{"status": "UNSCREENED"},
		"NOTIFY_PARTY": gin.H{"status": "UNSCREENED"},
	}

	hasUnresolvedMatch := false
	hasOverride := false

	for _, log := range logs {
		block := gin.H{
			"id":          log.ID,
			"status":      log.Result,
			"result":      log.Result,
			"score":       log.Score,
			"screened_at": log.ScreenedAt,
			"entity_name": log.EntityName,
			"entity_type": log.EntityType,
		}

		if log.Result != "CLEAR" {
			block["matched_caption"] = log.MatchedCaption
			block["triggered_alias"] = log.TriggeredAlias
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

		// Check if overridden
		var overrideCount int64
		h.db.Model(&models.SanctionsOverride{}).Where("screening_log_id = ?", log.ID).Count(&overrideCount)
		if overrideCount > 0 {
			hasOverride = true
			block["overridden"] = true
		} else if log.Result == "MATCH" {
			hasUnresolvedMatch = true
		}

		entities[log.EntityType] = block
	}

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
		"red_flags":            redFlags,
		"red_flag_count":       product.RedFlagCount,
		"country_alert":        countryAlertRes,
		"has_unresolved_match": hasUnresolvedMatch,
		"has_override":         hasOverride,
		"limitations_and_disclosures": []string{
			"For United Nations (UN) designated entities, OpenSanctions (Source 3) acts as the sole automated trigger. Revoxim's 3-source fallback verification does not natively parse UN resolutions.",
			"Sanctions screening relies on public governmental datasets and AI adverse media scraping. Revoxim does not guarantee absolute coverage of shadow fleets or proxy companies.",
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

	var product models.LeadProduct
	if err := h.db.First(&product, dealID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Deal not found"})
		return
	}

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
	userID, _ := c.Get("user_id")
	uID := userID.(uint)

	var input struct {
		EntityType string `json:"entity_type"`
	}
	c.ShouldBindJSON(&input) // optional

	var product models.LeadProduct
	if err := h.db.First(&product, dealID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Deal not found"})
		return
	}

	var lead models.Lead
	if err := h.db.First(&lead, product.LeadID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Lead not found"})
		return
	}

	typesToScreen := []string{}
	if input.EntityType != "" {
		typesToScreen = append(typesToScreen, input.EntityType)
	} else {
		typesToScreen = []string{"BUYER", "BANK", "VESSEL", "NOTIFY_PARTY"}
	}

	for _, etype := range typesToScreen {
		var nameToScreen string
		switch etype {
		case "BUYER":
			nameToScreen = lead.OrganizationName
			if nameToScreen == "" {
				nameToScreen = lead.ContactName
			}
		case "BANK":
			nameToScreen = product.BankName
		case "VESSEL":
			nameToScreen = product.VesselName
		case "NOTIFY_PARTY":
			nameToScreen = product.NotifyPartyName
		}

		if nameToScreen != "" {
			res, err := service.ScreenEntity(h.osClient, nameToScreen, etype, product.DestinationCountry)
			if err != nil {
				fmt.Printf("Manual screening error for %s (%s): %v\n", nameToScreen, etype, err)
				continue
			}
			var dealIDPtr = &product.ID
			var leadIDPtr = &product.LeadID
			
			var finalLog *models.SanctionsScreeningLog
			if etype == "BUYER" {
				finalLog, _ = service.SaveScreeningResult(h.db, res, nil, leadIDPtr, &uID, "MANUAL")
			} else {
				finalLog, _ = service.SaveScreeningResult(h.db, res, dealIDPtr, nil, &uID, "MANUAL")
			}

			// OSINT TRIGGER on Manual Screen
			if finalLog != nil && service.ShouldRunOSINT(res, product) {
				go func(deal models.LeadProduct, logID uint, currentLead models.Lead, searchName string) {
					osintRes, err := service.RunAdverseMediaSearch(h.serper, h.gemini, searchName, deal.DestinationCountry)
					if err == nil && osintRes != nil {
						b, _ := json.Marshal(osintRes)
						h.db.Model(&models.SanctionsScreeningLog{}).Where("id = ?", logID).Update("osint_result", b)
						
						// Upgrade CLEAR to POSSIBLE if risk is HIGH
						if osintRes.Risk == "HIGH" {
							h.db.Model(&models.Lead{}).Where("id = ? AND sanctions_status = 'CLEAR'", currentLead.ID).Update("sanctions_status", "POSSIBLE")
						}
					}
				}(product, finalLog.ID, lead, nameToScreen)
			}
			
			// OFAC 50% TRAVERSAL TRIGGER
			if finalLog != nil && res.MatchedID != "" && res.Score != nil && *res.Score >= 0.80 {
				go service.TraverseOwnershipAsync(h.osClient, res.MatchedID, finalLog.ID, h.db)
			}
		}
	}

	// Recalculate overall compliance status for this deal
	service.RecalculateOverallComplianceStatus(h.db, product.ID)

	// Run red flags after manual re-screening
	// Re-fetch product to get updated sanctions statuses
	h.db.First(&product, product.ID)
	flags := service.DetectRedFlags(product, lead)
	service.SaveRedFlags(h.db, product.ID, flags)

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "Manual screening completed"})
}

// 8.4 — POST /api/compliance/override
func (h *SanctionsHandler) CreateOverride(c *gin.Context) {
	userID, _ := c.Get("user_id")
	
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

	var log models.SanctionsScreeningLog
	if err := h.db.First(&log, input.ScreeningLogID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Screening log not found"})
		return
	}

	if log.Result == "CLEAR" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cannot override a CLEAR status"})
		return
	}

	if log.Result == "POSSIBLE" && len(input.Reason) < 20 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Reason must be at least 20 characters for POSSIBLE matches"})
		return
	}

	if log.Result == "MATCH" {
		if len(input.Reason) < 50 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Reason must be at least 50 characters for CONFIRMED MATCH overrides"})
			return
		}
		if input.ReferenceDocument == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Reference document is required for CONFIRMED MATCH overrides"})
			return
		}
	}

	now := time.Now()
	override := models.SanctionsOverride{
		ScreeningLogID:    log.ID,
		DealID:            log.DealID,
		LeadID:            log.LeadID,
		Decision:          input.Decision,
		Reason:            input.Reason,
		ReferenceDocument: input.ReferenceDocument,
		OverrideBy:        userID.(uint),
		OverrideAt:        now,
	}

	if err := h.db.Create(&override).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create override"})
		return
	}

	if log.DealID != nil {
		service.RecalculateOverallComplianceStatus(h.db, *log.DealID)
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

	var log models.SanctionsScreeningLog
	if err := h.db.Where("lead_id = ? AND entity_type = 'BUYER' AND is_latest = true", leadID).First(&log).Error; err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "UNSCREENED"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":      log.Result,
		"score":       log.Score,
		"screened_at": log.ScreenedAt,
		"entity_name": log.EntityName,
	})
}

// 8.6 — GET /api/compliance/opensanctions/health
func (h *SanctionsHandler) HealthCheck(c *gin.Context) {
	isHealthy := h.osClient.IsHealthy()
	c.JSON(http.StatusOK, gin.H{
		"healthy": isHealthy,
		"url":     h.osClient.BaseURL,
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

	pdfBytes, err := service.RenderComplianceCertificatePDF(product, lead, firm, logs, overrides, redFlags)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate certificate", "details": err.Error()})
		return
	}

	// ULTIMATE ARCHITECTURE: Snapshot and Queue for TSA
	// 1. Build canonical snapshot
	snapshotJSON, snapshotHash, err := service.BuildComplianceSnapshot(product, lead, firm, logs, overrides, redFlags)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to canonicalize snapshot", "details": err.Error()})
		return
	}

	// 2. Compute PDF Hash
	pdfHash := service.ComputeSHA256(pdfBytes)

	// 3. Save to DB Outbox (ComplianceCertificate)
	userID, _ := c.Get("user_id")
	certRecord := models.ComplianceCertificate{
		DealID:       product.ID,
		LeadID:       product.LeadID,
		Sha256Hash:   pdfHash,
		S3Url:        "", // Will be updated
		SnapshotData: snapshotJSON,
		SnapshotHash: snapshotHash,
		TsaStatus:    "PENDING",
		GeneratedBy:  userID.(uint),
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
