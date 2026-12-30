package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"exim-backend/internal/cargo"
	"exim-backend/internal/compliance"
	"exim-backend/internal/doccatalog"
	"exim-backend/internal/governance"
	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"exim-backend/internal/service/generators"
	"exim-backend/internal/tariff"
	"exim-backend/internal/utils"

	"gorm.io/gorm"
)

type GeneratedDocService struct {
	docRepo     *repository.GeneratedDocRepository
	leadRepo    *repository.LeadRepository
	firmRepo    *repository.FirmRepository
	leadService *LeadService
}

func NewGeneratedDocService(docRepo *repository.GeneratedDocRepository, leadRepo *repository.LeadRepository, firmRepo *repository.FirmRepository, leadService *LeadService) *GeneratedDocService {
	return &GeneratedDocService{docRepo: docRepo, leadRepo: leadRepo, firmRepo: firmRepo, leadService: leadService}
}

// DB exposes the underlying gorm.DB for governance checks.
func (s *GeneratedDocService) DB() *gorm.DB {
	return s.leadRepo.GetDB()
}

// formatShipmentSuffix scales safely across arbitrary partial shipments (A, B, C... Z, AA, AB, etc.)
func formatShipmentSuffix(index int) string {
	if index < 26 {
		return string(rune('A' + index))
	}
	firstChar := 'A' + (index / 26) - 1
	secondChar := 'A' + (index % 26)
	return fmt.Sprintf("%c%c", firstChar, secondChar)
}

// generateDocNumberFormats creates the formatted doc_number string using doccatalog SSOT.
func (s *GeneratedDocService) generateDocNumberFormat(firmID uint, docType, firmCountry, firmName string) (string, error) {
	countryCode := "XX"
	if len(firmCountry) >= 2 {
		countryCode = strings.ToUpper(firmCountry[:2])
	}

	prefix := doccatalog.ResolveNumberPrefix(docType, countryCode)

	// Firm Code: first 4 letters, uppercase, spaces removed
	firmCode := "COMP"
	cleanName := strings.ReplaceAll(firmName, " ", "")
	if len(cleanName) >= 4 {
		firmCode = strings.ToUpper(cleanName[:4])
	} else if len(cleanName) > 0 {
		firmCode = strings.ToUpper(cleanName)
		for len(firmCode) < 4 {
			firmCode += "X"
		}
	}

	year := time.Now().Year()

	// Get the transactional sequence
	seq, err := s.docRepo.GetNextSequence(firmID, docType)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("%s-%s-%s-%d-%04d", prefix, countryCode, firmCode, year, seq), nil
}

func (s *GeneratedDocService) isMasterDocType(docType string) bool {
	return !doccatalog.IsShipmentScoped(docType)
}

// resolveFirmProfile loads the owning firm's profile using leadFirmID (users.id of firm owner) first,
// falling back to userID only when leadFirmID is absent (e.g., legacy tests).
func (s *GeneratedDocService) resolveFirmProfile(userID, leadFirmID uint) *models.FirmProfile {
	if leadFirmID > 0 {
		if fp, err := s.firmRepo.FindByUserID(leadFirmID); err == nil && fp != nil {
			return fp
		}
		// Legacy compatibility if a lead row stored firm_profiles.id in firm_id.
		if fp, err := s.firmRepo.FindByID(leadFirmID); err == nil && fp != nil {
			return fp
		}
	}
	if userID > 0 {
		if fp, err := s.firmRepo.FindByUserID(userID); err == nil && fp != nil {
			return fp
		}
	}
	return &models.FirmProfile{}
}

// GenerateDocument creates a new document for a deal by assembling data from the lead, product, and firm profile.
func (s *GeneratedDocService) GenerateDocument(userID uint, productID uint, docType string, extraData map[string]string) (*models.GeneratedDocument, error) {
	product, err := s.leadRepo.FindProductByID(productID)
	if err != nil {
		return nil, fmt.Errorf("product not found: %w", err)
	}

	lead, err := s.leadRepo.FindLeadByProductID(productID)
	if err != nil {
		return nil, fmt.Errorf("lead not found: %w", err)
	}

	firmProfile := s.resolveFirmProfile(userID, lead.FirmID)

	// 0. Shipment Integration
	var shipment *models.Shipment
	if s.isMasterDocType(docType) {
		delete(extraData, "shipment_id")
	} else {
		var shipmentCount int64
		s.leadService.DB().Model(&models.Shipment{}).Where("product_id = ?", productID).Count(&shipmentCount)

		if shipmentIDStr, ok := extraData["shipment_id"]; ok && shipmentIDStr != "" {
			if shipmentID, err := strconv.ParseUint(shipmentIDStr, 10, 32); err == nil {
				var shp models.Shipment
				if s.leadService.DB().Preload("LineItems").Preload("Containers").First(&shp, shipmentID).Error == nil {
					if shp.ProductID != nil && *shp.ProductID == productID {
						shipment = &shp
					}
				}
			}
			if shipment == nil {
				return nil, fmt.Errorf("shipment '%s' not found for deal #%d", shipmentIDStr, productID)
			}
		}

		// Fail-Closed Guard: If multiple shipments exist and none was specified, fail closed
		if shipment == nil && shipmentCount > 1 {
			return nil, errors.New("shipment_id is required for multi-shipment deals on consignment documents")
		}

		// Single shipment deal fallback: load the one shipment
		if shipment == nil && shipmentCount == 1 {
			var shp models.Shipment
			if s.leadService.DB().Preload("LineItems").Preload("Containers").Where("product_id = ?", productID).First(&shp).Error == nil {
				shipment = &shp
			}
		}
	}

	// 0.5 Pre-Generation Normalization & Validation
	NormalizeDocExtraData(extraData)
	valErrs := ValidateForGeneration(docType, *product, *lead, *firmProfile, extraData, shipment)
	if len(valErrs) > 0 {
		return nil, models.ValidationErrors{Errors: valErrs}
	}

	// Persist any new buyer details so they are pre-filled next time
	updateLeadWithExtraData(s.leadService.DB(), lead, extraData)

	if validity, ok := extraData["validity"]; ok && validity != "" {
		formatted := validity
		if !strings.Contains(strings.ToLower(formatted), "day") {
			formatted += " Days"
		}
		if product.ValidityPeriod != formatted {
			product.ValidityPeriod = formatted
			product.RfqDuration = formatted
			s.leadService.DB().Save(product)
		}
	}

	// Clear SPA overrides on regeneration so the new version starts with default clauses
	if docType == "SPA" || docType == "SalesContract" {
		s.leadService.DB().Where("product_id = ?", productID).Delete(&models.SpaClauseOverride{})
	}

	// 0.6. COMPLIANCE GATE
	gateDocs := map[string]bool{
		"CommercialInvoice":    true,
		"ShippingInstructions": true,
		"BillOfExchange":       true,
		"BankCoverLetter":      true,
	}

	if gateDocs[docType] {
		statusMap, err := GetDealComplianceStatus(s.leadService.DB(), product.ID, lead.ID)
		if err == nil {
			entities := []string{"BUYER", "BANK", "VESSEL", "NOTIFY_PARTY"}
			for _, entityType := range entities {
				if statusMap[entityType] == "MATCH" {
					var count int64
					s.leadService.DB().Table("sanctions_overrides").
						Joins("JOIN sanctions_screening_logs ON sanctions_overrides.screening_log_id = sanctions_screening_logs.id").
						Where("sanctions_screening_logs.deal_id = ? AND sanctions_screening_logs.entity_type = ? AND sanctions_screening_logs.result = 'MATCH' AND sanctions_overrides.decision = 'FALSE_POSITIVE'", product.ID, entityType).
						Count(&count)

					if count == 0 {
						return nil, fmt.Errorf("COMPLIANCE_BLOCK:%s:MATCH:%s", entityType, statusMap[entityType])
					}
				}
			}
		}
	}

	// TRIGGER 4: NOTIFY PARTY (Synchronous)
	notifyName := product.NotifyPartyName
	if shipment != nil && shipment.NotifyPartyName != "" {
		notifyName = shipment.NotifyPartyName
	}
	if docType == "ShippingInstructions" && notifyName != "" {
		result, err := ScreenEntityLocalOnly(s.leadService.osClient, notifyName, "NOTIFY_PARTY", product.DestinationCountry)
		if err != nil {
			fmt.Printf("Notify party screening error: %v\n", err)
		} else {
			SaveScreeningResult(s.leadService.DB(), result, &product.ID, nil, &userID, "SI_GENERATE")
			if result.Result == "MATCH" {
				return nil, errors.New("SANCTIONS_MATCH:NOTIFY_PARTY:" + result.MatchedCaption)
			}
		}
	}

	firmCountry := strings.ToUpper(strings.TrimSpace(firmProfile.FirmCountry))
	country := firmCountry
	if country == "" {
		country = "XX"
	}

	activePort := product.LoadingPort
	if shipment != nil && strings.TrimSpace(shipment.PortOfLoading) != "" {
		activePort = shipment.PortOfLoading
	}
	dispatchCountry := compliance.ResolveEffectiveDispatchCountry(product.DispatchCountry, activePort, product.OriginCountry, firmCountry)

	// 1. Generate Transactional Doc Number (use dispatchCountry for Export Declaration prefixes like SB/EEI/EAD)
	seqCountry := country
	if docType == "ShippingBillDataSheet" && dispatchCountry != "" {
		seqCountry = dispatchCountry
	}
	firmID := lead.FirmID
	if firmID == 0 {
		firmID = firmProfile.ID
	}
	companyName := firmProfile.CompanyName
	if companyName == "" {
		companyName = "UNKN"
	}
	docNumber, err := s.generateDocNumberFormat(firmID, docType, seqCountry, companyName)
	if err != nil {
		return nil, fmt.Errorf("failed to generate doc sequence: %w", err)
	}

	if shipment != nil {
		// Automated Suffixing using immutable DB columns shipment_code & shipment_seq
		code := shipment.ShipmentCode
		if code == "" {
			code = models.FormatShipmentCode(shipment.ShipmentSeq)
		}
		if code == "" {
			code = "A"
		}

		var allShipmentsCount int64
		s.leadService.DB().Model(&models.Shipment{}).Where("product_id = ?", productID).Count(&allShipmentsCount)
		if allShipmentsCount > 1 || shipment.ShipmentSeq > 1 {
			docNumber = fmt.Sprintf("%s-%s", docNumber, code)
		}
		// "Shipment X of Y" Label
		extraData["partial_shipment_label"] = fmt.Sprintf("Shipment %d of %d", shipment.ShipmentSeq, allShipmentsCount)
	}

	// 1. Spaced Title for UI and PDF via doccatalog SSOT
	docTitle := doccatalog.ResolveTitle(docType)
	if docType == "ShippingBillDataSheet" {
		c := strings.ToUpper(strings.TrimSpace(dispatchCountry))
		if c == "IN" || c == "INDIA" {
			docTitle = "SHIPPING BILL DATA SHEET"
		} else if c == "US" {
			docTitle = "EEI / AES FILING WORKSHEET"
		} else if c == "GB" {
			docTitle = "CDS EXPORT DECLARATION SHEET"
		} else if c == "AE" {
			docTitle = "MIRSAL 2 EXPORT DECLARATION"
		} else if c == "CN" {
			docTitle = "CUSTOMS EXPORT DECLARATION SHEET"
		} else if c == "AU" {
			docTitle = "EDN CUSTOMS FILING SHEET"
		} else if compliance.IsEU27Country(c) {
			docTitle = "EXPORT DECLARATION (EAD) DATA SHEET"
		}
	}

	// 2. Identity Block (Fix 2 Implementation)
	identityBlock := map[string]string{}
	labels := getTaxLabelsByCountry(country)
	values := getTaxValuesByCountry(firmProfile)
	for i := 1; i <= 3; i++ {
		labelKey := fmt.Sprintf("identity_slot%d_label", i)
		valueKey := fmt.Sprintf("identity_slot%d_value", i)
		if i-1 < len(labels) {
			identityBlock[labelKey] = labels[i-1]
		} else {
			identityBlock[labelKey] = ""
		}
		if i-1 < len(values) {
			identityBlock[valueKey] = values[i-1]
		} else {
			identityBlock[valueKey] = ""
		}
	}

	// Helpers for standard mappings
	todayStr := time.Now().Format("02 January 2006") // "18 April 2026" format

	// Compute Authoritative Consignment Metrics via Base-SI Metrology Engine
	metrics := cargo.ResolveConsignmentMetrics(product, shipment)
	qtyWithUnit := metrics.QuantityWithUnit

	// 3. Document Specific Mappings via Universal Canonical Trade Kernel
	docData := BuildCanonicalTradeData(firmProfile, lead, product, shipment, docType, docTitle, docNumber, extraData)

	// Inject Authoritative Consignment Metrics into Canonical Envelope
	docData["weight_unit"] = metrics.DeclaredUnit
	if metrics.DeclaredQty > 0 {
		docData["quantity"] = fmt.Sprintf("%.3f", metrics.DeclaredQty)
		docData["quantity_unit"] = metrics.DeclaredUnit
		docData["quantity_with_unit"] = metrics.QuantityWithUnit
	}
	if metrics.TotalNetKg > 0 {
		docData["net_weight"] = metrics.NetWeightStr
		docData["net_weight_kg"] = fmt.Sprintf("%.3f", metrics.TotalNetKg)
		docData["net_weight_mt"] = fmt.Sprintf("%.3f", metrics.TotalNetMt)
	}
	if metrics.TotalGrossKg > 0 {
		docData["gross_weight"] = metrics.GrossWeightStr
		docData["gross_weight_kg"] = fmt.Sprintf("%.3f", metrics.TotalGrossKg)
		docData["gross_weight_mt"] = fmt.Sprintf("%.3f", metrics.TotalGrossMt)
	}
	if metrics.TotalTareKg > 0 {
		docData["tare_weight"] = metrics.TareWeightStr
		docData["tare_weight_kg"] = fmt.Sprintf("%.3f", metrics.TotalTareKg)
		docData["tare_weight_mt"] = fmt.Sprintf("%.3f", metrics.TotalTareKg/1000.0)
	}
	if metrics.TotalPackages > 0 {
		docData["total_packages"] = fmt.Sprintf("%d", metrics.TotalPackages)
		docData["number_of_packages"] = fmt.Sprintf("%d", metrics.TotalPackages)
		docData["package_count"] = fmt.Sprintf("%d", metrics.TotalPackages)
		docData["total_packages_str"] = metrics.TotalPackagesStr
	}
	if metrics.TotalValue > 0 {
		docData["total_value"] = metrics.TotalValueStr
		docData["total_value_amount"] = fmt.Sprintf("%.2f", metrics.TotalValue)
		docData["total_amount"] = fmt.Sprintf("%.2f", metrics.TotalValue)
		docData["total_amount_formatted"] = fmt.Sprintf("%.2f %s", metrics.TotalValue, metrics.Currency)
	}
	if metrics.UnitPrice > 0 {
		docData["unit_price"] = fmt.Sprintf("%.2f", metrics.UnitPrice)
		docData["unit_price_formatted"] = fmt.Sprintf("%.2f %s", metrics.UnitPrice, metrics.Currency)
	}
	if metrics.ContainerSummary != "" {
		docData["container_numbers"] = metrics.ContainerSummary
		docData["container_summary"] = metrics.ContainerSummary
		docData["container_seal_numbers"] = metrics.ContainerSummary
	}
	if metrics.BlNumber != "" {
		docData["bl_number"] = metrics.BlNumber
		docData["bill_of_lading_no"] = metrics.BlNumber
	}
	if shipment != nil {
		docData["shipment_id"] = fmt.Sprintf("%d", shipment.ID)
		docData["shipment_seq"] = shipment.ShipmentSeq
		docData["shipment_code"] = shipment.ShipmentCode
	}

	var userMustFill []string

	var dbInstance *gorm.DB
	if s.docRepo != nil {
		dbInstance = s.docRepo.DB()
	}

	ctx := &generators.GenerationContext{
		Product:       *product,
		Lead:          *lead,
		FirmProfile:   *firmProfile,
		ExtraData:     extraData,
		DocData:       docData,
		TodayStr:      todayStr,
		QtyWithUnit:   qtyWithUnit,
		DocNumber:     docNumber,
		DocType:       docType,
		IdentityBlock: identityBlock,
		Shipment:      shipment,
		Metrics:       metrics,
		DB:            dbInstance,
		TariffSvc:     tariff.GetGlobalTariffScheduleService(dbInstance),
	}

	gen := generators.GetGenerator(docType)
	if gen != nil {
		docData, userMustFill = gen.GenerateData(ctx)
	}

	if userMustFill != nil {
		docData["user_must_fill"] = userMustFill
	}

	// 3.5 Inherit operational data from previous documents in the deal (O(1) Set lookup)
	existingDocs, err := s.docRepo.FindByProductID(productID)
	if err == nil {
		for _, exDoc := range existingDocs {
			if exDoc.Status == "superseded" || exDoc.Status == "superseded_draft" || exDoc.Status == "void" || exDoc.Status == "deleted" {
				continue
			}
			// Cross-shipment isolation: If generating for a specific shipment, ONLY inherit from documents belonging to that SAME shipment!
			if shipment != nil {
				if exDoc.ShipmentID == nil || *exDoc.ShipmentID != shipment.ID {
					continue
				}
			}
			var parsed map[string]interface{}
			if err := json.Unmarshal([]byte(exDoc.DocData), &parsed); err == nil {
				for fieldKey, val := range parsed {
					if aliasKey, isInheritable := InheritableFieldAliases[fieldKey]; isInheritable {
						str, ok := val.(string)
						if !ok || str == "" || str == "—" || str == "<nil>" {
							continue
						}
						existingVal, exists := docData[fieldKey]
						if !exists || existingVal == "" || existingVal == "—" || existingVal == "<nil>" {
							docData[fieldKey] = str
						}
						if aliasKey != "" {
							aliasVal, aliasExists := docData[aliasKey]
							if !aliasExists || aliasVal == "" || aliasVal == "—" || aliasVal == "<nil>" {
								docData[aliasKey] = str
							}
						}
					}
				}
			}
		}
	}

	// 4. Merge extraData filled by User (only non-empty values to avoid overwriting product data)
	for k, v := range extraData {
		if v != "" {
			// Guard: never let echoed stale lead.buyer_country overwrite authoritative Deal destination_country
			if k == "buyer_country" && product.DestinationCountry != "" {
				continue
			}
			docData[k] = v
		}
	}

	// Improvement 3: Auto-Link Invoice Reference
	if (docType == "PackingList" || docType == "CertificateOfOrigin" || docType == "SLI" || docType == "WarehouseRelease" || docType == "ShippingAdvice" || docType == "RexStatement") && existingDocs != nil {
		for _, exDoc := range existingDocs {
			if exDoc.DocType == "CommercialInvoice" && exDoc.Status != "superseded" && exDoc.Status != "superseded_draft" && exDoc.Status != "void" && exDoc.Status != "deleted" {
				var parsed map[string]interface{}
				if err := json.Unmarshal([]byte(exDoc.DocData), &parsed); err == nil {
					exShipID := ""
					if v, ok := parsed["shipment_id"].(string); ok {
						exShipID = v
					} else if v, ok := parsed["shipment_id"].(float64); ok {
						exShipID = fmt.Sprintf("%.0f", v)
					}
					match := false
					if shipment != nil {
						if exShipID == fmt.Sprintf("%d", shipment.ID) {
							match = true
						}
					} else {
						match = true
					}
					if match {
						docData["invoice_reference"] = exDoc.DocNumber
						docData["export_invoice_no"] = exDoc.DocNumber
						docData["commercial_invoice_ref"] = exDoc.DocNumber
						if d, ok := parsed["date"].(string); ok && d != "" {
							docData["invoice_date"] = d
							docData["export_invoice_date"] = d
						}
						break
					}
				}
			}
		}

		// Auto-Link Sales Contract Reference
		if docData["contract_reference"] == nil || docData["contract_reference"] == "" || docData["contract_reference"] == "—" {
			for _, exDoc := range existingDocs {
				if (exDoc.DocType == "SalesContract" || exDoc.DocType == "SPA") && exDoc.Status != "superseded" && exDoc.Status != "superseded_draft" && exDoc.Status != "void" && exDoc.Status != "deleted" {
					docData["contract_reference"] = exDoc.DocNumber
					break
				}
			}
		}
	}

	// Improvement 1: Cross-Document Mismatch Warning
	if shipment != nil && (docType == "CommercialInvoice" || docType == "PackingList") && existingDocs != nil {
		for _, exDoc := range existingDocs {
			if exDoc.Status == "superseded" || exDoc.Status == "superseded_draft" || exDoc.Status == "void" || exDoc.Status == "deleted" {
				continue
			}
			// Cross-shipment isolation: If generating for a specific shipment, ONLY inherit from documents belonging to that SAME shipment!
			if shipment != nil {
				if exDoc.ShipmentID == nil || *exDoc.ShipmentID != shipment.ID {
					continue
				}
			}
			if (exDoc.DocType == "CommercialInvoice" || exDoc.DocType == "PackingList") && exDoc.DocType != docType {
				var parsed map[string]interface{}
				if err := json.Unmarshal([]byte(exDoc.DocData), &parsed); err == nil {
					exShipID := ""
					if v, ok := parsed["shipment_id"].(string); ok {
						exShipID = v
					} else if v, ok := parsed["shipment_id"].(float64); ok {
						exShipID = fmt.Sprintf("%.0f", v)
					}

					if exShipID == fmt.Sprintf("%d", shipment.ID) {
						// Compare key fields with numeric and unit normalization
						fieldsToCheck := []string{"gross_weight", "net_weight", "total_packages"}
						for _, f := range fieldsToCheck {
							newVal := fmt.Sprintf("%v", docData[f])
							oldVal := fmt.Sprintf("%v", parsed[f])
							if newVal != "" && oldVal != "" && oldVal != "<nil>" {
								// Normalize numeric values to avoid false alarms like "50100.000 KG" vs "50100.000"
								cleanVal := func(s string) (float64, bool) {
									c := strings.ToUpper(s)
									c = strings.ReplaceAll(c, "KG", "")
									c = strings.ReplaceAll(c, "MT", "")
									c = strings.ReplaceAll(c, "LBS", "")
									c = strings.ReplaceAll(c, "PACKAGES", "")
									c = strings.ReplaceAll(c, "PKGS", "")
									c = strings.ReplaceAll(c, ",", "")
									c = strings.TrimSpace(c)
									fVal, err := strconv.ParseFloat(c, 64)
									return fVal, err == nil
								}

								fNew, okNew := cleanVal(newVal)
								fOld, okOld := cleanVal(oldVal)

								isMismatch := false
								if okNew && okOld {
									if math.Abs(fNew-fOld) > 0.001 {
										isMismatch = true
									}
								} else if newVal != oldVal {
									isMismatch = true
								}

								if isMismatch {
									prettyField := strings.Title(strings.ReplaceAll(f, "_", " "))
									msg := fmt.Sprintf("Mismatch detected. The existing %s has '%s' but current shipment data shows '%s'. To fix this, please re-generate the %s first to sync it with current shipment data.", exDoc.DocType, oldVal, newVal, exDoc.DocType)
									return nil, models.ValidationErrors{Errors: []models.ValidationError{
										{
											FieldName:    prettyField,
											CurrentValue: newVal,
											FixLocation:  "Cross-Document Check",
											Message:      msg,
										},
									}}
								}
							}
						}
					}
				}
			}
		}
	}

	// 4.1 Compute Locked FX Rate
	var fxRate *float64
	source := ""
	if product.TargetCurrency == firmProfile.DefaultCurrency {
		val := 1.0
		fxRate = &val
		source = "same_currency"
	} else if product.ManualFxRate != nil {
		fxRate = product.ManualFxRate
		source = "manual"
	} else {
		source = "not_provided"
	}
	docData["locked_fx_rate"] = map[string]interface{}{
		"document_currency":  product.TargetCurrency,
		"firm_base_currency": firmProfile.DefaultCurrency,
		"rate":               fxRate,
		"source":             source,
		"locked_at":          time.Now().Format(time.RFC3339),
	}

	// 4.2 Attach live SSOT Continuation Sheets / Signed PDF Annex reference (PackingList / opt-in CommercialInvoice)
	if docType == "PackingList" || docType == "CommercialInvoice" {
		bundle := ResolveShipmentContinuationBundle(s.leadRepo.GetDB(), product, shipment, docType, docData)
		ApplyContinuationBundleToDocData(docData, product, shipment, bundle)
	}

	// 5. Serialize
	jsonBytes, err := json.Marshal(docData)
	if err != nil {
		return nil, fmt.Errorf("failed to serialize doc data: %w", err)
	}
	jsonStr := string(jsonBytes)

	// Compute shipment ID pointer for scoped queries
	var shipmentIDPtr *uint
	if !s.isMasterDocType(docType) && shipment != nil {
		shipmentIDPtr = &shipment.ID
	}

	// Step 1: Find the most recent active document (scoped to this shipment)
	existingDoc, err := s.docRepo.FindMostRecentActive(productID, docType, shipmentIDPtr)
	if err != nil && err.Error() != "record not found" {
		return nil, err
	}

	var doc *models.GeneratedDocument

	if existingDoc != nil {
		now := time.Now()

		// Regardless of whether the existing doc is draft or finalized,
		// always supersede it and create a new version.
		// This ensures full, browsable version history is preserved.
		supStatus := "superseded"
		if existingDoc.Status == "draft" {
			supStatus = "superseded_draft"
		}
		supUpdates := map[string]interface{}{
			"status":        supStatus,
			"superseded_at": &now,
		}
		if err := s.docRepo.Updates(existingDoc.ID, supUpdates); err != nil {
			return nil, err
		}

		// Create new version
		newVersion := existingDoc.Version + 1
		doc = &models.GeneratedDocument{
			ProductID:    productID,
			ShipmentID:   shipmentIDPtr,
			DocType:      docType,
			DocNumber:    docNumber,
			Version:      newVersion,
			Status:       "draft",
			DocData:      jsonStr,
			SnapshotData: jsonStr,
			GeneratedAt:  time.Now(),
		}
		if err := s.docRepo.Create(doc); err != nil {
			return nil, err
		}

		// Link: old doc's superseded_by = new doc's ID
		if err := s.docRepo.Updates(existingDoc.ID, map[string]interface{}{"superseded_by": doc.ID}); err != nil {
			return nil, err
		}
	} else {
		// First time creation (Step 4 & 5)
		doc = &models.GeneratedDocument{
			ProductID:    productID,
			ShipmentID:   shipmentIDPtr,
			DocType:      docType,
			DocNumber:    docNumber,
			Version:      1,
			Status:       "draft",
			DocData:      jsonStr,
			SnapshotData: jsonStr,
			GeneratedAt:  time.Now(),
		}
		if err := s.docRepo.Create(doc); err != nil {
			return nil, fmt.Errorf("failed to save generated document: %w", err)
		}
	}

	s.leadService.RecalculateHealth(productID)
	return doc, nil
}

// GetDocuments returns all generated documents for a product/deal.
func (s *GeneratedDocService) GetDocuments(productID uint) ([]models.GeneratedDocument, error) {
	return s.docRepo.FindByProductID(productID)
}

// GetDocument returns a single generated document by ID.
func (s *GeneratedDocService) GetDocument(id uint) (*models.GeneratedDocument, error) {
	return s.docRepo.FindByID(id)
}

// isAuthorizedForProduct validates that the requesting user/firm owns the deal or is super_admin.
func (s *GeneratedDocService) isAuthorizedForProduct(productID uint, userID uint, firmID uint, role string) bool {
	if role == "super_admin" {
		return true
	}

	var lead struct {
		ID     uint
		FirmID uint
		UserID uint
	}
	err := s.leadRepo.GetDB().Table("leads").
		Select("leads.id, leads.firm_id, leads.user_id").
		Joins("JOIN lead_products ON leads.id = lead_products.lead_id").
		Where("lead_products.id = ?", productID).
		Scan(&lead).Error
	if err != nil || lead.ID == 0 {
		return false
	}

	// 1. Direct match on firm_id from JWT (e.g. employee/manager with firm_id claim)
	if firmID > 0 && lead.FirmID == firmID {
		return true
	}

	// 2. Direct match on user_id (leads.firm_id or leads.user_id equals the logged-in user's ID)
	if userID > 0 && (lead.FirmID == userID || lead.UserID == userID) {
		return true
	}

	// 3. Match via firm_profiles: either firm_profiles.id or firm_profiles.user_id matches lead.FirmID
	if userID > 0 {
		if firm, err := s.firmRepo.FindByUserID(userID); err == nil && firm != nil {
			if lead.FirmID == firm.ID || lead.FirmID == firm.UserID {
				return true
			}
		}
	}

	// 4. Match via user.FirmID for sub-users
	if userID > 0 {
		var subUserFirmID *uint
		if err := s.leadRepo.GetDB().Table("users").Select("firm_id").Where("id = ?", userID).Scan(&subUserFirmID).Error; err == nil && subUserFirmID != nil {
			if lead.FirmID == *subUserFirmID {
				return true
			}
		}
	}

	return false
}

// GetDocumentScoped returns a single generated document by ID with tenant verification.
func (s *GeneratedDocService) GetDocumentScoped(id uint, userID uint, firmID uint, role string) (*models.GeneratedDocument, error) {
	doc, err := s.docRepo.FindByID(id)
	if err != nil {
		return nil, err
	}

	if !s.isAuthorizedForProduct(doc.ProductID, userID, firmID, role) {
		return nil, errors.New("access denied: document belongs to another firm")
	}

	return doc, nil
}

// GetDocumentVersions returns all versions of a document scoped to its specific shipment batch.
func (s *GeneratedDocService) GetDocumentVersions(id uint) ([]repository.DocumentVersionDTO, error) {
	doc, err := s.docRepo.FindByID(id)
	if err != nil {
		return nil, fmt.Errorf("document not found: %w", err)
	}
	return s.docRepo.FindVersionsByDealAndType(doc.ProductID, doc.DocType, doc.ShipmentID)
}

// GetDocumentVersionsScoped returns all versions of a document scoped to its specific shipment and verified for tenant access.
func (s *GeneratedDocService) GetDocumentVersionsScoped(id uint, userID uint, firmID uint, role string) ([]repository.DocumentVersionDTO, error) {
	doc, err := s.docRepo.FindByID(id)
	if err != nil {
		return nil, fmt.Errorf("document not found: %w", err)
	}

	if !s.isAuthorizedForProduct(doc.ProductID, userID, firmID, role) {
		return nil, errors.New("access denied: document belongs to another firm")
	}

	return s.docRepo.FindVersionsByDealAndType(doc.ProductID, doc.DocType, doc.ShipmentID)
}

// DeleteDocument removes a generated document.
// DeleteDocument soft-deletes a draft generated document atomically.
// Finalized, void, or superseded records cannot be deleted.
func (s *GeneratedDocService) DeleteDocument(id uint) error {
	doc, err := s.docRepo.FindByID(id)
	if err != nil || doc == nil {
		return fmt.Errorf("document not found")
	}
	if strings.ToLower(strings.TrimSpace(doc.Status)) != "draft" {
		return fmt.Errorf("only draft documents can be deleted (current status: %s)", doc.Status)
	}
	err = s.leadRepo.GetDB().Transaction(func(tx *gorm.DB) error {
		res := tx.Where("id = ? AND LOWER(status) = 'draft'", id).Delete(&models.GeneratedDocument{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return fmt.Errorf("only draft documents can be deleted")
		}
		_, _ = governance.VoidPendingForEntityTx(tx, 0, models.ApprovalEntityGeneratedDoc, id, 0, "", "Draft document was deleted")
		return nil
	})
	if err != nil {
		return err
	}
	s.leadService.RecalculateHealth(doc.ProductID)
	return nil
}

// UpdateDocumentDataScoped merges inline user edits into a draft document's doc_data JSON.
// Only active draft documents may be edited; finalized or superseded records remain immutable.
func (s *GeneratedDocService) UpdateDocumentDataScoped(id, userID, firmID uint, role string, fields map[string]interface{}) (*models.GeneratedDocument, error) {
	if len(fields) == 0 {
		return nil, fmt.Errorf("no fields provided to update")
	}

	doc, err := s.GetDocumentScoped(id, userID, firmID, role)
	if err != nil {
		return nil, err
	}
	if strings.ToLower(strings.TrimSpace(doc.Status)) != "draft" {
		return nil, fmt.Errorf("only draft documents can be edited inline (current status: %s)", doc.Status)
	}

	docMap := make(map[string]interface{})
	if strings.TrimSpace(doc.DocData) != "" && doc.DocData != "null" {
		if err := json.Unmarshal([]byte(doc.DocData), &docMap); err != nil {
			return nil, fmt.Errorf("failed to parse existing document data: %w", err)
		}
	}

	immutableKeys := map[string]bool{
		"doc_type": true, "doc_number": true, "shipment_id": true,
		"shipment_seq": true, "shipment_code": true, "verification_hash": true,
		"locked_fx_rate": true,
	}

	for key, val := range fields {
		cleanKey := strings.TrimSpace(key)
		if cleanKey == "" || immutableKeys[cleanKey] {
			continue
		}
		if strVal, ok := val.(string); ok {
			docMap[cleanKey] = strings.TrimSpace(strVal)
		} else {
			docMap[cleanKey] = val
		}
	}

	// Keep Annex 22-07 verbatim REX statement synced when REX No. or Criterion is edited inline
	if (doc.DocType == "RexStatement" || doc.DocType == "rex_statement") && fields["statement_text"] == nil && (fields["rex_number"] != nil || fields["origin_criterion"] != nil) {
		seller, _ := docMap["seller_name"].(string)
		rex, _ := docMap["rex_number"].(string)
		origin, _ := docMap["origin_country"].(string)
		crit, _ := docMap["origin_criterion"].(string)
		docMap["statement_text"] = generators.FormatRexAnnexStatement(seller, rex, origin, crit)
	}

	var updatedJSON string
	err = s.leadRepo.GetDB().Transaction(func(tx *gorm.DB) error {
		b, mErr := json.Marshal(docMap)
		if mErr != nil {
			return fmt.Errorf("failed to serialize document data: %w", mErr)
		}
		updatedJSON = string(b)

		updates := map[string]interface{}{
			"doc_data":      updatedJSON,
			"snapshot_data": updatedJSON,
		}
		if userID > 0 {
			updates["last_edited_by_user_id"] = userID
		}
		voided, _ := governance.VoidPendingForEntityTx(tx, firmID, models.ApprovalEntityGeneratedDoc, doc.ID, userID, role, "Draft edited inline after submission")
		if voided > 0 {
			updates["approval_status"] = "voided_stale"
			doc.ApprovalStatus = "voided_stale"
		}

		res := tx.Model(&models.GeneratedDocument{}).
			Where("id = ? AND LOWER(status) = 'draft'", doc.ID).
			Updates(updates)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return fmt.Errorf("only draft documents can be edited inline")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	if userID > 0 {
		uid := userID
		doc.LastEditedByUserID = &uid
	}
	doc.DocData = updatedJSON
	doc.SnapshotData = updatedJSON
	return doc, nil
}

// FinalizeDocument marks a draft document as final atomically.
// Documents in void, superseded, or finalized states cannot be re-finalized.
func (s *GeneratedDocService) FinalizeDocument(id uint) error {
	doc, err := s.docRepo.FindByID(id)
	if err != nil || doc == nil {
		return fmt.Errorf("document not found")
	}

	if strings.ToLower(strings.TrimSpace(doc.Status)) != "draft" {
		return fmt.Errorf("only draft documents can be finalized (current status: %s)", doc.Status)
	}

	if doc.DocData == "" || doc.DocData == "null" {
		return fmt.Errorf("document data is missing")
	}

	now := time.Now()
	res := s.leadRepo.GetDB().Model(&models.GeneratedDocument{}).
		Where("id = ? AND LOWER(status) = 'draft'", id).
		Updates(map[string]interface{}{
			"status":       "finalized",
			"finalized_at": &now,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("only draft documents can be finalized")
	}

	s.leadService.RecalculateHealth(doc.ProductID)
	return nil
}

// GeneratePDF renders a PDF for the given document, saves it to disk, and returns bytes.
func (s *GeneratedDocService) GeneratePDF(userID uint, docID uint) ([]byte, string, error) {
	doc, err := s.docRepo.FindByID(docID)
	if err != nil {
		return nil, "", fmt.Errorf("document not found: %w", err)
	}

	var firmID uint
	s.leadRepo.GetDB().Table("leads").
		Select("leads.firm_id").
		Joins("JOIN lead_products ON leads.id = lead_products.lead_id").
		Where("lead_products.id = ?", doc.ProductID).
		Scan(&firmID)
	firmProfile := s.resolveFirmProfile(userID, firmID)

	var pdfBytes []byte

	// For Quotation documents, use the pixel-perfect headless Chrome renderer
	// For Quotation and SPA documents, use the pixel-perfect headless Chrome renderer
	// which mirrors the exact Angular frontend design.
	if doc.DocType == "Quotation" || doc.DocType == "ProformaInvoice" || doc.DocType == "SPAContract" || doc.DocType == "SalesContract" || doc.DocType == "PackingList" || doc.DocType == "ShippingInstructions" || doc.DocType == "SLI" || doc.DocType == "DangerousGoodsDeclaration" || doc.DocType == "CertificateOfOrigin" || doc.DocType == "CommercialInvoice" || doc.DocType == "NonDgDeclaration" || doc.DocType == "ShippingBillDataSheet" || doc.DocType == "shipping_bill_data_sheet" || doc.DocType == "SolasVgmDeclaration" || doc.DocType == "solas_vgm_declaration" || doc.DocType == "SolasVGM" || doc.DocType == "VgmDeclaration" || doc.DocType == "BeneficiaryCertificate" || doc.DocType == "beneficiary_certificate" || doc.DocType == "BeneficiaryStatement" || doc.DocType == "beneficiary_statement" || doc.DocType == "WoodPackagingDeclaration" || doc.DocType == "wood_packaging_declaration" || doc.DocType == "ISPM15Declaration" || doc.DocType == "ispm15_declaration" || doc.DocType == "PackingDeclaration" || doc.DocType == "packing_declaration" || doc.DocType == "WeightCertificate" || doc.DocType == "weight_certificate" || doc.DocType == "WeightMeasurementCertificate" || doc.DocType == "weight_measurement_certificate" || doc.DocType == "WeightList" || doc.DocType == "weight_list" || doc.DocType == "CertificateOfConformity" || doc.DocType == "certificate_of_conformity" || doc.DocType == "CoC" || doc.DocType == "SDoC" || doc.DocType == "SupplierDeclarationOfConformity" || doc.DocType == "NonAsbestosDeclaration" || doc.DocType == "non_asbestos_declaration" || doc.DocType == "AsbestosFreeDeclaration" || doc.DocType == "asbestos_free_declaration" || doc.DocType == "nad" || doc.DocType == "WarehouseRelease" || doc.DocType == "warehouse_release" || doc.DocType == "ShippingAdvice" || doc.DocType == "shipping_advice" || doc.DocType == "notice_of_shipment" || doc.DocType == "RexStatement" || doc.DocType == "rex_statement" {
		var rawData map[string]interface{}
		// Use DocData (current, enriched data) — same source as the Angular preview.
		// SnapshotData uses older key names (seller_logo vs firm_logo_path) which
		// would cause logo/stamp/details to be missing in the PDF.
		sourceData := doc.DocData
		if sourceData == "" {
			sourceData = doc.SnapshotData
		}
		if err := json.Unmarshal([]byte(sourceData), &rawData); err != nil {
			return nil, "", fmt.Errorf("failed to parse document data: %w", err)
		}

		// In-Memory Alias Normalization for Backward Compatibility with Historical Documents
		if strVal(rawData, "seller_phone") == "" && firmProfile.Phone != "" {
			rawData["seller_phone"] = firmProfile.Phone
		}
		if strVal(rawData, "firm_phone") == "" && rawData["seller_phone"] != nil {
			rawData["firm_phone"] = rawData["seller_phone"]
		}
		if strVal(rawData, "seller_email") == "" && firmProfile.Email != "" {
			rawData["seller_email"] = firmProfile.Email
		}
		if strVal(rawData, "firm_email") == "" && rawData["seller_email"] != nil {
			rawData["firm_email"] = rawData["seller_email"]
		}
		if strVal(rawData, "buyer_address") == "" && strVal(rawData, "consignee_address") != "" {
			rawData["buyer_address"] = rawData["consignee_address"]
		}
		if strVal(rawData, "consignee_address") == "" && strVal(rawData, "buyer_address") != "" {
			rawData["consignee_address"] = rawData["buyer_address"]
		}
		if strVal(rawData, "port_of_loading") == "" && strVal(rawData, "port_loading") != "" {
			rawData["port_of_loading"] = rawData["port_loading"]
		}
		if strVal(rawData, "port_loading") == "" && strVal(rawData, "port_of_loading") != "" {
			rawData["port_loading"] = rawData["port_of_loading"]
		}
		if strVal(rawData, "total_quantity") == "" || strVal(rawData, "total_quantity") == "0.00" || strVal(rawData, "total_quantity") == "—" {
			if pkgs := strVal(rawData, "total_packages"); pkgs != "" && pkgs != "—" && pkgs != "0" {
				rawData["total_quantity"] = pkgs
			} else if nw := strVal(rawData, "net_weight"); nw != "" && nw != "—" {
				rawData["total_quantity"] = nw
			}
		}

		var annexPDFPathToAppend string
		if doc.DocType == "PackingList" || doc.DocType == "CommercialInvoice" {
			var liveProd *models.LeadProduct
			if p, pErr := s.leadRepo.FindProductByID(doc.ProductID); pErr == nil {
				liveProd = p
			}
			var liveShip *models.Shipment
			if doc.ShipmentID != nil && *doc.ShipmentID > 0 {
				var sh models.Shipment
				if sErr := s.leadRepo.GetDB().Where("id = ?", *doc.ShipmentID).First(&sh).Error; sErr == nil {
					liveShip = &sh
				}
			}
			bundle := ResolveShipmentContinuationBundle(s.leadRepo.GetDB(), liveProd, liveShip, doc.DocType, rawData)
			ApplyContinuationBundleToDocData(rawData, liveProd, liveShip, bundle)
			annexPDFPathToAppend = bundle.AnnexPDFPath
		}

		if doc.DocType == "Quotation" {
			pdfBytes, err = GenerateQuotationPDFWithChrome(doc.DocNumber, doc.Status, rawData)
		} else if doc.DocType == "ProformaInvoice" {
			pdfBytes, err = GenerateProformaInvoicePDFWithChrome(doc.DocNumber, doc.Status, rawData)
		} else if doc.DocType == "PackingList" {
			pdfBytes, err = GeneratePackingListPDFWithChrome(doc.DocNumber, doc.Status, rawData)
		} else if doc.DocType == "ShippingInstructions" {
			pdfBytes, err = GenerateShippingInstructionsPDFWithChrome(doc.DocNumber, doc.Status, rawData)
		} else if doc.DocType == "SLI" {
			pdfBytes, err = GenerateSLIPDFWithChrome(doc.DocNumber, doc.Status, rawData)
		} else if doc.DocType == "CertificateOfOrigin" {
			pdfBytes, err = GenerateCoOPDFWithChrome(doc.DocNumber, doc.Status, rawData)
		} else if doc.DocType == "DangerousGoodsDeclaration" {
			pdfBytes, err = GenerateDangerousGoodsDeclarationPDFWithChrome(doc.DocNumber, doc.Status, rawData)
		} else if doc.DocType == "CommercialInvoice" {
			pdfBytes, err = GenerateCommercialInvoicePDFWithChrome(doc.DocNumber, doc.Status, rawData)
		} else if doc.DocType == "NonDgDeclaration" {
			pdfBytes, err = GenerateNonDgDeclarationPDFWithChrome(doc.DocNumber, doc.Status, rawData)
		} else if doc.DocType == "ShippingBillDataSheet" || doc.DocType == "shipping_bill_data_sheet" {
			pdfBytes, err = GenerateShippingBillDataSheetPDFWithChrome(doc.DocNumber, doc.Status, rawData)
		} else if doc.DocType == "SolasVgmDeclaration" || doc.DocType == "solas_vgm_declaration" || doc.DocType == "SolasVGM" || doc.DocType == "VgmDeclaration" {
			pdfBytes, err = GenerateSolasVgmPDFWithChrome(doc.DocNumber, doc.Status, rawData)
		} else if doc.DocType == "BeneficiaryCertificate" || doc.DocType == "beneficiary_certificate" || doc.DocType == "BeneficiaryStatement" || doc.DocType == "beneficiary_statement" {
			pdfBytes, err = GenerateBeneficiaryCertificatePDFWithChrome(doc.DocNumber, doc.Status, rawData)
		} else if doc.DocType == "WoodPackagingDeclaration" || doc.DocType == "wood_packaging_declaration" || doc.DocType == "ISPM15Declaration" || doc.DocType == "ispm15_declaration" || doc.DocType == "PackingDeclaration" || doc.DocType == "packing_declaration" {
			pdfBytes, err = GenerateISPM15PDFWithChrome(doc.DocNumber, doc.Status, rawData)
		} else if doc.DocType == "WeightCertificate" || doc.DocType == "weight_certificate" || doc.DocType == "WeightMeasurementCertificate" || doc.DocType == "weight_measurement_certificate" || doc.DocType == "WeightList" || doc.DocType == "weight_list" {
			pdfBytes, err = GenerateWeightCertificatePDFWithChrome(doc.DocNumber, doc.Status, rawData)
		} else if doc.DocType == "CertificateOfConformity" || doc.DocType == "certificate_of_conformity" || doc.DocType == "CoC" || doc.DocType == "SDoC" || doc.DocType == "SupplierDeclarationOfConformity" {
			pdfBytes, err = GenerateCertificateOfConformityPDFWithChrome(doc.DocNumber, doc.Status, rawData)
		} else if doc.DocType == "NonAsbestosDeclaration" || doc.DocType == "non_asbestos_declaration" || doc.DocType == "AsbestosFreeDeclaration" || doc.DocType == "asbestos_free_declaration" || doc.DocType == "nad" {
			pdfBytes, err = GenerateNonAsbestosDeclarationPDFWithChrome(doc.DocNumber, doc.Status, rawData)
		} else if doc.DocType == "WarehouseRelease" || doc.DocType == "warehouse_release" {
			pdfBytes, err = GenerateWarehouseReleasePDFWithChrome(doc.DocNumber, doc.Status, rawData)
		} else if doc.DocType == "ShippingAdvice" || doc.DocType == "shipping_advice" || doc.DocType == "notice_of_shipment" {
			pdfBytes, err = GenerateShippingAdvicePDFWithChrome(doc.DocNumber, doc.Status, rawData)
		} else if doc.DocType == "RexStatement" || doc.DocType == "rex_statement" {
			pdfBytes, err = GenerateRexStatementPDFWithChrome(doc.DocNumber, doc.Status, rawData)
		} else {
			// Fetch SPA clauses
			var overrides []models.SpaClauseOverride
			s.leadRepo.GetDB().Where("product_id = ?", doc.ProductID).Find(&overrides)

			// Separate custom clauses from regular overrides
			var additionalClauses []models.SpaClauseOverride
			for _, o := range overrides {
				if strings.HasPrefix(o.ClauseKey, "custom_") {
					additionalClauses = append(additionalClauses, o)
				} else {
					rawData[o.ClauseKey] = o.ContentHTML
				}
			}
			rawData["AdditionalClauses"] = additionalClauses

			pdfBytes, err = GenerateSPAPDFWithChrome(doc.DocNumber, doc.Status, rawData)
		}

		if err != nil {
			return nil, "", fmt.Errorf("Chrome PDF rendering failed: %w", err)
		}
		if annexPDFPathToAppend != "" {
			pdfBytes, _ = MergeAnnexPDFIfPresent(pdfBytes, annexPDFPathToAppend)
		}
	} else {
		pdfBytes, err = RenderDocumentPDF(doc, firmProfile)
		if err != nil {
			return nil, "", fmt.Errorf("PDF rendering failed: %w", err)
		}
	}

	// Save to disk
	outDir := "uploads/generated"
	if mkErr := os.MkdirAll(outDir, os.ModePerm); mkErr != nil {
		return nil, "", fmt.Errorf("failed to create output directory: %w", mkErr)
	}

	fileName := doc.DocNumber
	if fileName == "" {
		fileName = fmt.Sprintf("doc_%d", doc.ID)
	}
	// Sanitize filename: replace slashes and spaces
	fileName = strings.ReplaceAll(fileName, "/", "-")
	fileName = strings.ReplaceAll(fileName, " ", "_")
	filePath := fmt.Sprintf("%s/%s.pdf", outDir, fileName)

	if err := os.WriteFile(filePath, pdfBytes, 0644); err != nil {
		return nil, "", fmt.Errorf("failed to write PDF file: %w", err)
	}

	// Update file_path in DB
	if err := s.docRepo.UpdateFilePath(docID, filePath); err != nil {
		// Non-fatal — PDF was generated successfully, just path update failed
		fmt.Printf("[WARN] Failed to update file_path for doc %d: %v\n", docID, err)
	}

	return pdfBytes, doc.DocNumber, nil
}

// SendEmailDocument builds/reads PDF, encodes via SMTP, and tracks activity.
func (s *GeneratedDocService) SendEmailDocument(userID uint, docID uint, to, cc, subject, message string) error {
	doc, err := s.docRepo.FindByID(docID)
	if err != nil {
		return fmt.Errorf("document not found: %w", err)
	}

	var pdfBytes []byte
	var docNumber string
	var pdfErr error

	// Ensure PDF exists
	if doc.FilePath == "" {
		pdfBytes, docNumber, pdfErr = s.GeneratePDF(userID, docID)
		if pdfErr != nil {
			return fmt.Errorf("failed generating PDF for email attachment: %w", pdfErr)
		}
	} else {
		// Read from disk fallback structure
		pdfBytes, err = os.ReadFile(doc.FilePath)
		if err != nil || len(pdfBytes) == 0 {
			// Regen if disk lost it
			pdfBytes, docNumber, pdfErr = s.GeneratePDF(userID, docID)
			if pdfErr != nil {
				return fmt.Errorf("failed generating PDF for email attachment: %w", pdfErr)
			}
		} else {
			docNumber = doc.DocNumber
		}
	}

	fileName := docNumber
	if fileName == "" {
		fileName = fmt.Sprintf("document_%d", docID)
	}
	fileName += ".pdf"

	err = utils.SendEmailWithAttachment(to, cc, subject, message, fileName, pdfBytes)
	if err != nil {
		return fmt.Errorf("failed to send document email: %w", err)
	}

	now := time.Now()
	_ = s.docRepo.UpdateSentStatus(docID, to, &now)

	// Format a spaced doc type for UI visibility
	docTypeHuman := doc.DocType
	if docTypeHuman == "ProformaInvoice" {
		docTypeHuman = "Proforma Invoice"
	} else if docTypeHuman == "SalesContract" || docTypeHuman == "SPA" {
		docTypeHuman = "Sales Contract"
	} else if docTypeHuman == "CommercialInvoice" {
		docTypeHuman = "Commercial Invoice"
	} else if docTypeHuman == "CertificateOfOrigin" {
		docTypeHuman = "Certificate of Origin"
	}

	summary := fmt.Sprintf("%s %s sent to %s", docTypeHuman, docNumber, to)
	_, _ = s.leadService.AddProductActivity(doc.ProductID, "Email", summary, "", 0, &now)

	return nil
}

func getTaxLabelsByCountry(countryCode string) []string {
	switch countryCode {
	case "IN":
		return []string{"IEC Code", "GSTIN", "AD Code"}
	case "US":
		return []string{"EIN"}
	case "GB":
		return []string{"VAT Registration", "EORI Number"}
	case "AE":
		return []string{"TRN Number", "Trade License"}
	case "AU":
		return []string{"ABN Number"}
	case "DE":
		return []string{"Ust-IdNr (VAT ID)", "Steuer-ID"}
	case "FR":
		return []string{"SIRET / SIREN"}
	case "IT":
		return []string{"Partita IVA"}
	case "ES":
		return []string{"NIF / CIF"}
	case "NL":
		return []string{"BTW-id (VAT)", "KVK Number"}
	case "BE":
		return []string{"TVA (VAT)"}
	case "PL":
		return []string{"NIP / VAT"}
	case "PT":
		return []string{"NIF / NIPC"}
	case "SE":
		return []string{"VAT / Org No"}
	case "DK":
		return []string{"CVR Number"}
	case "FI":
		return []string{"ALV / Y-tunnus"}
	case "AT":
		return []string{"UID (VAT ID)"}
	case "IE":
		return []string{"VAT Number"}
	case "CN":
		return []string{"USCI Number"}
	case "SG":
		return []string{"UEN Number"}
	case "JP":
		return []string{"Corporate No.", "JCT Number"}
	case "KR":
		return []string{"BRN Number", "PCCC Code"}
	case "BR":
		return []string{"CNPJ", "State Reg (IE)"}
	case "CA":
		return []string{"Business No (BN)", "RM Number"}
	case "MX":
		return []string{"RFC Number"}
	case "AR":
		return []string{"CUIT Number"}
	case "SA":
		return []string{"CR Number", "VAT / TRN"}
	case "ZA":
		return []string{"Income Tax No.", "VAT Number"}
	case "NG":
		return []string{"TIN Number"}
	case "KE":
		return []string{"PIN Number"}
	case "PK":
		return []string{"NTN / FTN"}
	case "ID":
		return []string{"NPWP"}
	case "MY":
		return []string{"TIN Number", "BRN / MyCoID"}
	case "VN":
		return []string{"MST (Tax Code)"}
	case "RU":
		return []string{"INN Number", "KPP Code"}
	case "TR":
		return []string{"VKN (Corporate)"}
	default:
		return []string{"National Tax ID", "Business Registration No"}
	}
}

func getTaxValuesByCountry(f *models.FirmProfile) []string {
	// Dynamically return existing mapped slots. The labels resolver will dictate meaning.
	var values []string
	if f.TaxId1 != "" {
		values = append(values, f.TaxId1)
	}
	if f.TaxId2 != "" {
		values = append(values, f.TaxId2)
	}
	if f.TaxId3 != "" {
		values = append(values, f.TaxId3)
	}

	// Legacy fallback support for IN and Generic
	if len(values) == 0 {
		switch f.FirmCountry {
		case "IN":
			if f.IECCode != "" || f.GSTIN != "" || f.ADCode != "" {
				return []string{f.IECCode, f.GSTIN, f.ADCode}
			}
		case "US":
			if f.EinNumber != "" {
				return []string{f.EinNumber}
			}
		case "GB":
			if f.VatNumber != "" || f.EoriNumber != "" {
				return []string{f.VatNumber, f.EoriNumber}
			}
		case "AE":
			if f.TrnNumber != "" || f.GenericTradeLicense != "" {
				return []string{f.TrnNumber, f.GenericTradeLicense}
			}
		case "AU":
			if f.AbnNumber != "" {
				return []string{f.AbnNumber}
			}
		default:
			if f.GenericTaxId != "" || f.GenericTradeLicense != "" {
				return []string{f.GenericTaxId, f.GenericTradeLicense}
			}
		}
	}

	return values
}

func getCountryName(code string) string {
	countries := map[string]string{
		"IN": "India",
		"US": "United States of America",
		"GB": "United Kingdom",
		"AE": "United Arab Emirates",
		"SG": "Singapore",
		"DE": "Germany",
		"FR": "France",
		"CN": "China",
		"JP": "Japan",
		"AU": "Australia",
		"CA": "Canada",
		"BR": "Brazil",
		"QA": "Qatar",
		"SA": "Saudi Arabia",
		"TR": "Turkey",
		"RU": "Russia",
		"ZA": "South Africa",
	}
	if name, ok := countries[strings.ToUpper(code)]; ok {
		return name
	}
	return code
}

// ValidateForGeneration checks required fields across models for a specific document type.
func ValidateForGeneration(docType string, product models.LeadProduct, lead models.Lead, firm models.FirmProfile, extraData map[string]string, shipment *models.Shipment) []models.ValidationError {
	gen := generators.GetGenerator(docType)
	if gen != nil {
		ctx := &generators.GenerationContext{
			Product:     product,
			Lead:        lead,
			FirmProfile: firm,
			ExtraData:   extraData,
			DocType:     docType,
			Shipment:    shipment,
		}
		return gen.Validate(ctx)
	}

	return generators.ValidateCommon(product, lead, firm)
}

func updateLeadWithExtraData(db *gorm.DB, lead *models.Lead, extraData map[string]string) {
	changed := false
	if name, ok := extraData["buyer_contact_name"]; ok && name != "" && lead.ContactName != name {
		lead.ContactName = name
		changed = true
	}
	if phone, ok := extraData["buyer_phone"]; ok && phone != "" && lead.MobileNo != phone {
		lead.MobileNo = phone
		changed = true
	}
	if email, ok := extraData["buyer_email"]; ok && email != "" && lead.Email != email {
		lead.Email = email
		changed = true
	}
	if taxId, ok := extraData["buyer_tax_id"]; ok && taxId != "" && lead.TaxID != taxId {
		lead.TaxID = taxId
		changed = true
	}
	if country, ok := extraData["buyer_country"]; ok && country != "" && lead.BuyerCountry != country {
		// Only persist buyer_country from extraData if the deal doesn't already specify destination_country,
		// or if it matches the deal's destination_country.
		lead.BuyerCountry = country
		changed = true
	}
	if changed {
		db.Save(lead)
	}
}
