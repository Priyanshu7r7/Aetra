package service

import (
	"exim-backend/internal/models"
	"fmt"
	"gorm.io/gorm"
	"log"
	"net/smtp"
	"os"
	"strings"
	"sync"
	"time"
)

// RunMidFlightRescan finds all active deals and safely re-screens them against the live Sanctions DB.
// BUYER and PERSON entities are deduplicated per lead_id so multi-deal contacts are screened strictly once per cycle.
func RunMidFlightRescan(leadService *LeadService, osClient *OpenSanctionsClient) {
	db := leadService.DB()
	log.Println("[SanctionsRescan] Starting mid-flight differential scan...")

	var deals []models.LeadProduct
	if err := db.Where(activeDealSQLCondition, true).Find(&deals).Error; err != nil {
		log.Printf("[SanctionsRescan] Error fetching deals: %v\n", err)
		return
	}

	dealsByLead := make(map[uint][]models.LeadProduct)
	for _, d := range deals {
		dealsByLead[d.LeadID] = append(dealsByLead[d.LeadID], d)
	}

	var wg sync.WaitGroup
	sem := make(chan struct{}, 5) // max 5 concurrent workers

	// Pass 1: Screen unique Leads (BUYER + PERSON) once per lead_id
	for leadID, leadDeals := range dealsByLead {
		wg.Add(1)
		go func(leadID uint, leadDeals []models.LeadProduct) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			var lead models.Lead
			if err := db.First(&lead, leadID).Error; err != nil {
				return
			}

			buyerName := strings.TrimSpace(lead.OrganizationName)
			if buyerName == "" {
				buyerName = strings.TrimSpace(lead.ContactName)
			}
			personName := strings.TrimSpace(lead.ContactName)
			if strings.EqualFold(buyerName, personName) {
				personName = ""
			}

			refDeal := leadDeals[0]
			countryCtx := strings.TrimSpace(lead.BuyerCountry)
			if countryCtx == "" {
				countryCtx = strings.TrimSpace(refDeal.DestinationCountry)
			}

			leadChanged := false
			worsened := false
			for _, pair := range []struct {
				entityType string
				entityName string
			}{
				{"BUYER", buyerName},
				{"PERSON", personName},
			} {
				if strings.TrimSpace(pair.entityName) == "" {
					continue
				}
				var latest models.SanctionsScreeningLog
				if err := db.Where("lead_id = ? AND entity_type = ? AND is_latest = true", lead.ID, pair.entityType).First(&latest).Error; err != nil {
					continue
				}
				oldStatus := latest.Result
				if oldStatus == "UNSCREENED" || oldStatus == "" || oldStatus == "ERROR" {
					continue
				}
				changed, isWorsened := rescreenCronEntity(db, osClient, refDeal, lead, pair.entityType, pair.entityName, oldStatus, countryCtx, false)
				if changed {
					leadChanged = true
				}
				if isWorsened {
					worsened = true
				}
			}

			if leadChanged {
				_ = SyncLeadAndDealsFromBuyerScreening(db, lead.ID)
			}
			if worsened {
				for _, d := range leadDeals {
					RecalculateOverallComplianceStatus(db, d.ID)
					flags := DetectRedFlags(db, d, lead)
					SaveRedFlags(db, d.ID, flags)
				}
			}
		}(leadID, leadDeals)
	}
	wg.Wait()

	// Pass 2: Screen deal-specific parties (BANK, VESSEL, NOTIFY_PARTY) per deal
	for _, deal := range deals {
		wg.Add(1)
		go func(deal models.LeadProduct) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			var lead models.Lead
			if err := db.First(&lead, deal.LeadID).Error; err != nil {
				return
			}

			statusMap, err := GetDealComplianceStatus(db, deal.ID, lead.ID)
			if err != nil {
				return
			}

			partyChanged := false
			worsened := false
			vesselName, exactIMO := ResolveDealVesselIMOAndName(db, osClient, deal)
			for _, pair := range []struct {
				entityType string
				entityName string
				exactIMO   string
				exactSWIFT string
			}{
				{"BANK", deal.BankName, "", deal.BankSwift},
				{"VESSEL", vesselName, exactIMO, ""},
				{"NOTIFY_PARTY", deal.NotifyPartyName, "", ""},
			} {
				if strings.TrimSpace(pair.entityName) == "" && strings.TrimSpace(pair.exactIMO) == "" && strings.TrimSpace(pair.exactSWIFT) == "" {
					continue
				}
				oldStatus := statusMap[pair.entityType]
				if oldStatus == "UNSCREENED" || oldStatus == "" || oldStatus == "ERROR" {
					continue
				}
				changed, isWorsened := rescreenCronEntityWithIDs(db, osClient, deal, lead, pair.entityType, pair.entityName, oldStatus, strings.TrimSpace(deal.DestinationCountry), true, pair.exactIMO, pair.exactSWIFT)
				if changed {
					partyChanged = true
				}
				if isWorsened {
					worsened = true
				}
			}

			// Recalculate whenever a party status improved (delisted) OR worsened
			if partyChanged || worsened {
				RecalculateOverallComplianceStatus(db, deal.ID)
				flags := DetectRedFlags(db, deal, lead)
				SaveRedFlags(db, deal.ID, flags)
			}
		}(deal)
	}

	wg.Wait()
	log.Println("[SanctionsRescan] Mid-flight differential scan completed.")
}

func rescreenCronEntity(
	db *gorm.DB,
	osClient *OpenSanctionsClient,
	deal models.LeadProduct,
	lead models.Lead,
	entityType string,
	entityName string,
	oldStatus string,
	countryCtx string,
	isDealScoped bool,
) (changed bool, isWorsened bool) {
	return rescreenCronEntityWithIDs(db, osClient, deal, lead, entityType, entityName, oldStatus, countryCtx, isDealScoped, "", "")
}

func rescreenCronEntityWithIDs(
	db *gorm.DB,
	osClient *OpenSanctionsClient,
	deal models.LeadProduct,
	lead models.Lead,
	entityType string,
	entityName string,
	oldStatus string,
	countryCtx string,
	isDealScoped bool,
	exactIMO string,
	exactSWIFT string,
) (changed bool, isWorsened bool) {
	var res ScreeningResult
	var err error
	if entityType == "BUYER" {
		res, err = ScreenEntityWithIdentifiersLocalOnly(osClient, entityName, entityType, countryCtx, lead.TaxID, lead.RegistrationNumber)
	} else {
		res, err = ScreenEntityLocalOnlyWithIDs(osClient, entityName, entityType, countryCtx, exactIMO, exactSWIFT)
	}
	if err != nil {
		log.Printf("[SanctionsRescan] Error screening %s (%s): %v\n", entityName, entityType, err)
		return false, false
	}

	newStatus := res.Result
	if oldStatus == "CLEAR" && (newStatus == "POSSIBLE" || newStatus == "MATCH") {
		isWorsened = true
	} else if oldStatus == "POSSIBLE" && newStatus == "MATCH" {
		isWorsened = true
	}

	statusChange := "UNCHANGED"
	if isWorsened {
		statusChange = "WORSENED"
	} else if (oldStatus == "MATCH" || oldStatus == "POSSIBLE") && newStatus == "CLEAR" {
		statusChange = "IMPROVED"
	}

	var delistingHint string
	if statusChange == "IMPROVED" {
		event := SearchDelistingEvent(db, entityName)
		if event != nil {
			delistingHint = fmt.Sprintf("%s (%s): %s", event.Source, event.PublishedAt.Format("Jan 02"), event.ReasonText)
		} else {
			delistingHint = "Cleared by watchlist API"
		}
		now := time.Now()
		db.Model(&models.Lead{}).Where("id = ?", lead.ID).Updates(map[string]interface{}{
			"monitoring_elevated":       true,
			"monitoring_elevated_since": now,
		})
	}

	if statusChange != "UNCHANGED" {
		changed = true
		var logRecord *models.SanctionsScreeningLog
		if isDealScoped {
			dealIDPtr := deal.ID
			logRecord, _ = SaveScreeningResult(db, res, &dealIDPtr, nil, nil, "CRON_RESCAN")
		} else {
			leadIDPtr := lead.ID
			logRecord, _ = SaveScreeningResult(db, res, nil, &leadIDPtr, nil, "CRON_RESCAN")
		}
		if logRecord != nil {
			db.Model(&models.SanctionsScreeningLog{}).Where("id = ?", logRecord.ID).Updates(map[string]interface{}{
				"status_change":         statusChange,
				"delisting_reason_hint": delistingHint,
				"tokens_used":           0,
				"billing_tier":          BillingTierSystemMonitor,
			})
		}
	}

	if isWorsened {
		sendComplianceAlertEmail(db, dealAlertRecipient(&deal, &lead), deal, lead, entityType, entityName, oldStatus, res)
	}
	return changed, isWorsened
}

// RevertExpiredElevatedMonitoring cleans up the 12-month TTL for monitoring_elevated flags.
func RevertExpiredElevatedMonitoring(db *gorm.DB) {
	log.Println("[Sanctions TTL] Checking for expired monitoring flags...")

	twelveMonthsAgo := time.Now().Add(-365 * 24 * time.Hour)

	res := db.Model(&models.Lead{}).
		Where("monitoring_elevated = true AND monitoring_elevated_since < ?", twelveMonthsAgo).
		Updates(map[string]interface{}{
			"monitoring_elevated": false,
			// We can leave monitoring_elevated_since as the historical marker, or set it to NULL.
			// Setting to false is enough to stop the elevated polling.
		})

	if res.Error != nil {
		log.Printf("[Sanctions TTL] Error reverting flags: %v", res.Error)
	} else if res.RowsAffected > 0 {
		log.Printf("[Sanctions TTL] Successfully reverted %d expired entities.", res.RowsAffected)
	}
}

// RescanElevatedLeads independently rescans all leads with monitoring_elevated=true,
// regardless of whether they have an active deal in the pipeline.
func RescanElevatedLeads(db *gorm.DB, osClient *OpenSanctionsClient) {
	log.Println("[Sanctions Elevated] Rescanning elevated-monitoring leads...")

	var leads []models.Lead
	if err := db.Where("monitoring_elevated = true").Find(&leads).Error; err != nil {
		log.Printf("[Sanctions Elevated] Error fetching leads: %v", err)
		return
	}

	for _, lead := range leads {
		buyerName := strings.TrimSpace(lead.OrganizationName)
		if buyerName == "" {
			buyerName = strings.TrimSpace(lead.ContactName)
		}
		if buyerName == "" {
			continue
		}

		res, err := ScreenEntityWithIdentifiersLocalOnly(osClient, buyerName, "BUYER", lead.BuyerCountry, lead.TaxID, lead.RegistrationNumber)
		if err != nil {
			log.Printf("[Sanctions Elevated] Error screening BUYER %s: %v", buyerName, err)
			continue
		}

		changed := false
		if res.Result != lead.SanctionsStatus {
			leadIDPtr := lead.ID
			SaveScreeningResult(db, res, nil, &leadIDPtr, nil, "CRON_ELEVATED")
			changed = true
			log.Printf("[Sanctions Elevated] %s status changed: %s → %s", buyerName, lead.SanctionsStatus, res.Result)
		}
		if personName := strings.TrimSpace(lead.ContactName); personName != "" && !strings.EqualFold(personName, buyerName) {
			if pRes, pErr := ScreenEntityLocalOnly(osClient, personName, "PERSON", lead.BuyerCountry); pErr == nil && pRes.Result != "CLEAR" {
				leadIDPtr := lead.ID
				SaveScreeningResult(db, pRes, nil, &leadIDPtr, nil, "CRON_ELEVATED")
				changed = true
			}
		}
		if changed {
			_ = SyncLeadAndDealsFromBuyerScreening(db, lead.ID)
		}
	}
	log.Println("[Sanctions Elevated] Elevated monitoring scan completed.")
}

func sendComplianceAlertEmail(db *gorm.DB, userID uint, deal models.LeadProduct, lead models.Lead, entityType, entityName, oldResult string, newRes ScreeningResult) {
	var user models.User
	if err := db.First(&user, userID).Error; err != nil {
		return
	}
	if user.Email == "" {
		return
	}

	host := os.Getenv("SMTP_HOST")
	port := os.Getenv("SMTP_PORT")
	smtpUser := os.Getenv("SMTP_USER")
	pass := os.Getenv("SMTP_PASS")
	from := os.Getenv("SMTP_FROM")

	if host == "" || port == "" || smtpUser == "" || pass == "" || from == "" {
		log.Println("[SanctionsRescan] SMTP credentials not fully configured. Skipping email.")
		return
	}

	appURL := os.Getenv("FRONTEND_URL")
	if appURL == "" {
		appURL = "https://app.revoxim.net"
	}
	dealLink := fmt.Sprintf("%s/leads/%d/deal/%d", appURL, lead.ID, deal.ID)

	scoreStr := "N/A"
	if newRes.Score != nil {
		scoreStr = fmt.Sprintf("%.2f", *newRes.Score)
	}

	datasets := strings.Join(newRes.MatchedDatasets, ", ")

	safeFrom := sanitizeEmailHeader(from)
	safeTo := sanitizeEmailHeader(user.Email)
	subject := sanitizeEmailHeader(fmt.Sprintf("⚠️ Compliance Alert — Action Required: Deal %d", deal.ID))

	body := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\n"+
		"Content-Type: text/plain; charset=utf-8\r\n\r\n"+
		"A sanctions list was recently updated. One of the parties in your deal %s with %s has been flagged.\n\n"+
		"%s: %s\n"+
		"Previous Status: %s\n"+
		"New Status: %s\n"+
		"Match Score: %s\n"+
		"Matched With: %s\n"+
		"Lists: %s\n\n"+
		"Please log into Revoxim immediately and review this deal before proceeding with any shipment or document generation.\n\n"+
		"Deal Link: %s",
		safeFrom, safeTo, subject, deal.ProductName, lead.ContactName,
		entityType, entityName,
		oldResult,
		newRes.Result,
		scoreStr,
		newRes.MatchedCaption,
		datasets,
		dealLink)

	auth := smtp.PlainAuth("", smtpUser, pass, host)
	addr := fmt.Sprintf("%s:%s", host, port)

	err := smtp.SendMail(addr, auth, safeFrom, []string{safeTo}, []byte(body))
	if err != nil {
		log.Printf("[SanctionsRescan] Failed to send compliance alert email to %s: %v\n", user.Email, err)
	} else {
		log.Printf("[SanctionsRescan] Sent compliance alert email to %s for deal %d\n", user.Email, deal.ID)
	}
}
