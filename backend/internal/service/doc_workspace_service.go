package service

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"exim-backend/internal/compliance"
	"exim-backend/internal/doccatalog"
	"exim-backend/internal/models"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// WorkspaceDocCard represents a normalized, ready-to-render document card across Deal Workspace, Studio, and Vault.
type WorkspaceDocCard struct {
	Key                string                    `json:"key"`
	Name               string                    `json:"name"`
	Description        string                    `json:"description"`
	Statute            string                    `json:"statute,omitempty"`
	RiskIfOmitted      string                    `json:"risk_if_omitted,omitempty"`
	Phase              int                       `json:"phase"`
	Scope              string                    `json:"scope"`
	SourceType         string                    `json:"source_type"` // "generated" | "upload"
	DocType            string                    `json:"doc_type,omitempty"`
	Required           bool                      `json:"required"`
	SortOrder          int                       `json:"sort_order"`
	ShipmentID         *uint                     `json:"shipment_id,omitempty"`
	Status             string                    `json:"status"` // missing | draft | final | sent | uploaded | verified
	StatusLabel        string                    `json:"status_label"`
	StatusClass        string                    `json:"status_class"`
	GeneratedDoc       *models.GeneratedDocument `json:"generated_doc,omitempty"`
	VaultDoc           *models.ProductDocument   `json:"vault_doc,omitempty"`
	LegacyGeneratedDoc *models.GeneratedDocument `json:"legacy_generated_doc,omitempty"`
	LegacyVaultDoc     *models.ProductDocument   `json:"legacy_vault_doc,omitempty"`
}

// WorkspacePhaseGroup groups document cards by trade phase in strict chronological sequence.
type WorkspacePhaseGroup struct {
	Phase       int                `json:"phase"`
	Name        string             `json:"name"`
	Guidance    string             `json:"guidance"`
	StatusColor string             `json:"status_color"` // green | amber | red | grey
	StatusText  string             `json:"status_text"`
	Docs        []WorkspaceDocCard `json:"docs"`
}

// WorkspaceProgress summarizes required-document completion percentages consistently.
type WorkspaceProgress struct {
	Ready   int     `json:"ready"`
	Total   int     `json:"total"`
	Percent float64 `json:"percent"`
}

// WorkspaceShipmentVault holds Phases 3..7 for a specific consignment.
type WorkspaceShipmentVault struct {
	Shipment models.Shipment       `json:"shipment"`
	Phases   []WorkspacePhaseGroup `json:"phases"`
	Progress WorkspaceProgress     `json:"progress"`
}

// OptionalCatalogOption represents an extra optional document slot the buyer/user can attach to the deal.
type OptionalCatalogOption struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Statute     string `json:"statute,omitempty"`
	Phase       int    `json:"phase"`
	Scope       string `json:"scope"`
	SourceType  string `json:"source_type"`
	DocType     string `json:"doc_type,omitempty"`
}

// WorkspaceDocumentState is the canonical Single Source of Truth projection returned to all document UIs.
type WorkspaceDocumentState struct {
	DealID                   uint                            `json:"deal_id"`
	HasShipments             bool                            `json:"has_shipments"`
	MasterPhases             []WorkspacePhaseGroup           `json:"master_phases"`
	ShipmentVaults           []WorkspaceShipmentVault        `json:"shipment_vaults"`
	GlobalProgress           WorkspaceProgress               `json:"global_progress"`
	PhaseTabDots             map[int]string                  `json:"phase_tab_dots"`
	UnassignedCount          int                             `json:"unassigned_count"`
	Advisories               []compliance.ComplianceAdvisory `json:"advisories,omitempty"`
	AdvisoriesPending        bool                            `json:"advisories_pending,omitempty"`
	DismissedAdvisoryIDs     []string                        `json:"dismissed_advisory_ids,omitempty"`
	CustomDocSlots           []string                        `json:"custom_doc_slots,omitempty"`
	AvailableOptionalCatalog []OptionalCatalogOption         `json:"available_optional_catalog,omitempty"`
}

type generatedIndexKey struct {
	docType    string
	shipmentID uint // 0 represents nil / master / unsplit
}

type uploadIndexKey struct {
	slotKey    string
	shipmentID uint // 0 represents nil / master / unsplit
}

// DocWorkspaceService projects unified Deal Workspace / Studio / Vault document state in O(N + M + G + U).
type DocWorkspaceService struct {
	db              *gorm.DB
	engine          *compliance.DeterministicEngine
	advisoryService *AdvisoryEPingService
}

func NewDocWorkspaceService(db *gorm.DB) *DocWorkspaceService {
	return &DocWorkspaceService{
		db:              db,
		engine:          compliance.NewDeterministicEngineWithDB(db),
		advisoryService: SharedAdvisoryEPingService(db),
	}
}

// NewDocWorkspaceServiceWithEPing allows injecting a custom EPingClient for deterministic HTTP tests.
func NewDocWorkspaceServiceWithEPing(db *gorm.DB, epingClient *EPingClient) *DocWorkspaceService {
	return &DocWorkspaceService{
		db:              db,
		engine:          compliance.NewDeterministicEngineWithDB(db),
		advisoryService: NewAdvisoryEPingServiceWithClient(db, epingClient),
	}
}

// NewDocWorkspaceReadinessEvaluator returns a local-only DocWorkspaceService (no external WTO HTTP calls)
// for sub-5ms stage-aware documentary gate evaluation inside DealHealthService.
func NewDocWorkspaceReadinessEvaluator(db *gorm.DB) *DocWorkspaceService {
	return &DocWorkspaceService{
		db:              db,
		engine:          compliance.NewDeterministicEngineWithDB(db),
		advisoryService: nil,
	}
}

// StageDocReadinessSummary summarizes mandatory documentary completion up to a deal stage.
type StageDocReadinessSummary struct {
	MandatoryReady        int
	MandatoryTotal        int
	MissingDocNames       []string
	HasVerifiedPaymentDoc bool
	HasVerifiedCustomsDoc bool
}

// isPaymentProofSlot returns true for uploaded/finalized payment verification documents.
func isPaymentProofSlot(keyLower string) bool {
	return strings.Contains(keyLower, "letter_of_credit") ||
		strings.Contains(keyLower, "mt700") ||
		strings.Contains(keyLower, "wire_transfer") ||
		strings.Contains(keyLower, "wire_receipt") ||
		strings.Contains(keyLower, "mt103") ||
		strings.Contains(keyLower, "tt_receipt") ||
		strings.Contains(keyLower, "tt_advance") ||
		strings.Contains(keyLower, "tt_balance") ||
		strings.Contains(keyLower, "payment_receipt")
}

// isCustomsClearanceUploadSlot returns true only for actual uploaded export customs clearance documents
// (excluding pre-filing generated worksheets such as shipping_bill_data_sheet).
func isCustomsClearanceUploadSlot(keyLower, sourceType string) bool {
	if sourceType != "upload" || keyLower == "shipping_bill_data_sheet" {
		return false
	}
	switch keyLower {
	case "shipping_bill", "export_declaration", "export_declaration_upload",
		"customs_export_declaration_upload", "customs_clearance", "bill_of_entry",
		"aes_itn", "cds_export_declaration", "china_customs_declaration",
		"mirsal_export_bill", "nafeza_export_release", "naccs_export_permit",
		"unipass_export_certificate", "ics_edn", "cers_export_declaration",
		"customs_export_bill", "ead_mrn":
		return true
	}
	return strings.HasSuffix(keyLower, "_export_declaration") ||
		strings.HasSuffix(keyLower, "_export_permit") ||
		strings.HasSuffix(keyLower, "_export_bill") ||
		strings.HasSuffix(keyLower, "_export_release")
}

// EvaluateStageMandatoryReadiness evaluates mandatory document completion across phases 1..upToStage
// without performing any external network I/O.
func (s *DocWorkspaceService) EvaluateStageMandatoryReadiness(productID uint, upToStage int) (StageDocReadinessSummary, error) {
	if upToStage < 1 {
		upToStage = 1
	}
	if upToStage > 7 {
		upToStage = 7
	}
	state, err := s.GetWorkspaceDocumentState(productID)
	if err != nil {
		return StageDocReadinessSummary{}, err
	}

	var summary StageDocReadinessSummary
	missingSeen := make(map[string]bool)

	tallyPhase := func(pg WorkspacePhaseGroup) {
		if pg.Phase > upToStage {
			return
		}
		for _, doc := range pg.Docs {
			k := strings.ToLower(doc.Key)
			isDoneDoc := doc.Status == "verified" || doc.Status == "final" || doc.Status == "sent"
			if isDoneDoc && isPaymentProofSlot(k) {
				summary.HasVerifiedPaymentDoc = true
			}
			if isDoneDoc && isCustomsClearanceUploadSlot(k, doc.SourceType) {
				summary.HasVerifiedCustomsDoc = true
			}
			if !doc.Required {
				continue
			}
			summary.MandatoryTotal++
			if doc.Status == "final" || doc.Status == "sent" || doc.Status == "verified" {
				summary.MandatoryReady++
			} else if !missingSeen[doc.Name] {
				missingSeen[doc.Name] = true
				summary.MissingDocNames = append(summary.MissingDocNames, doc.Name)
			}
		}
	}

	for _, pg := range state.MasterPhases {
		tallyPhase(pg)
	}
	if len(state.ShipmentVaults) > 0 && upToStage >= 3 {
		for _, pg := range state.ShipmentVaults[0].Phases {
			tallyPhase(pg)
		}
	}
	return summary, nil
}

// GetWorkspaceDocumentState builds a single deterministic, shipment-isolated view across all 7 trade phases.
func (s *DocWorkspaceService) GetWorkspaceDocumentState(productID uint) (*WorkspaceDocumentState, error) {
	var product models.LeadProduct
	if err := s.db.Preload("Shipments", func(db *gorm.DB) *gorm.DB {
		return db.Order("shipment_seq ASC, id ASC")
	}).First(&product, productID).Error; err != nil {
		return nil, fmt.Errorf("deal product not found: %w", err)
	}

	origin, dealDispatch := resolveProductOriginAndDispatch(s.db, &product, nil)

	var genDocs []models.GeneratedDocument
	if err := s.db.Where("product_id = ?", productID).Find(&genDocs).Error; err != nil {
		return nil, fmt.Errorf("failed to fetch generated documents: %w", err)
	}

	var vaultDocs []models.ProductDocument
	if err := s.db.Where("product_id = ?", productID).Find(&vaultDocs).Error; err != nil {
		return nil, fmt.Errorf("failed to fetch uploaded documents: %w", err)
	}

	genIdx := buildGeneratedDocIndex(genDocs)
	uploadIdx := buildUploadDocIndex(vaultDocs)

	hasShipments := len(product.Shipments) > 0
	isMultiShipment := len(product.Shipments) > 1
	allowLegacyFallback := len(product.Shipments) == 1

	customSlots := parseStringSliceJSON(product.CustomDocSlots)
	dismissedIDs := parseStringSliceJSON(product.DismissedAdvisories)
	var advisories []compliance.ComplianceAdvisory
	var advisoriesPending bool
	if s.advisoryService != nil {
		advisories, advisoriesPending = s.advisoryService.GetAdvisoriesNonBlockingWithStatus(product.DestinationCountry, product.HsCode, 900*time.Millisecond)
	}

	state := &WorkspaceDocumentState{
		DealID:               productID,
		HasShipments:         hasShipments,
		PhaseTabDots:         make(map[int]string, 7),
		Advisories:           advisories,
		AdvisoriesPending:    advisoriesPending,
		DismissedAdvisoryIDs: dismissedIDs,
		CustomDocSlots:       customSlots,
	}

	if !hasShipments {
		cards := s.buildUnifiedCardMap(&product, nil, origin, dealDispatch)
		ensureExistingDocsVisible(cards, genDocs, vaultDocs, &product, nil, origin, dealDispatch)
		hydrateCardStatuses(cards, genIdx, uploadIdx, nil, false, true)
		state.MasterPhases = bucketAndSortPhases(cards, 1, 7, &product)
		state.GlobalProgress = computeProgressFromPhases(state.MasterPhases)
		state.AvailableOptionalCatalog = buildAvailableOptionalCatalog(cards, &product, origin, dealDispatch)
		for _, p := range state.MasterPhases {
			state.PhaseTabDots[p.Phase] = p.StatusColor
		}
		return state, nil
	}

	// Multi-shipment or single-shipment deal with explicit Shipments table rows:
	// Master Deal Documents strictly cover Phases 1..2; each Shipment covers Phases 3..7.
	masterCards := s.buildUnifiedCardMap(&product, nil, origin, dealDispatch)
	ensureExistingDocsVisible(masterCards, genDocs, vaultDocs, &product, nil, origin, dealDispatch)
	hydrateCardStatuses(masterCards, genIdx, uploadIdx, nil, false, false)
	state.MasterPhases = bucketAndSortPhases(masterCards, 1, 2, &product)
	for _, p := range state.MasterPhases {
		state.PhaseTabDots[p.Phase] = p.StatusColor
	}

	unassignedSeen := make(map[string]bool)
	state.ShipmentVaults = make([]WorkspaceShipmentVault, 0, len(product.Shipments))
	var firstShipCards map[string]*WorkspaceDocCard
	for i := range product.Shipments {
		ship := product.Shipments[i]
		_, shipDispatch := resolveProductOriginAndDispatch(s.db, &product, &ship)
		shipCards := s.buildUnifiedCardMap(&product, &ship, origin, shipDispatch)
		ensureExistingDocsVisible(shipCards, genDocs, vaultDocs, &product, &ship, origin, shipDispatch)
		hydrateCardStatuses(shipCards, genIdx, uploadIdx, &ship.ID, isMultiShipment, allowLegacyFallback)

		if i == 0 {
			firstShipCards = shipCards
		}

		for _, card := range shipCards {
			if card.Phase >= 3 && card.LegacyGeneratedDoc != nil {
				unassignedSeen[fmt.Sprintf("gen:%d", card.LegacyGeneratedDoc.ID)] = true
			}
			if card.Phase >= 3 && card.LegacyVaultDoc != nil {
				unassignedSeen[fmt.Sprintf("up:%d", card.LegacyVaultDoc.ID)] = true
			}
		}

		phases := bucketAndSortPhases(shipCards, 3, 7, &product)
		vault := WorkspaceShipmentVault{
			Shipment: ship,
			Phases:   phases,
			Progress: computeProgressFromPhases(phases),
		}
		state.ShipmentVaults = append(state.ShipmentVaults, vault)

		if i == 0 {
			for _, p := range phases {
				state.PhaseTabDots[p.Phase] = p.StatusColor
			}
		}
	}
	state.UnassignedCount = len(unassignedSeen)

	combinedPresent := make(map[string]*WorkspaceDocCard, len(masterCards)+len(firstShipCards))
	for k, v := range masterCards {
		combinedPresent[k] = v
	}
	for k, v := range firstShipCards {
		if v.Phase >= 3 {
			combinedPresent[k] = v
		}
	}
	state.AvailableOptionalCatalog = buildAvailableOptionalCatalog(combinedPresent, &product, origin, dealDispatch)

	combinedPhases := append([]WorkspacePhaseGroup{}, state.MasterPhases...)
	if len(state.ShipmentVaults) > 0 {
		combinedPhases = append(combinedPhases, state.ShipmentVaults[0].Phases...)
	}
	state.GlobalProgress = computeProgressFromPhases(combinedPhases)

	return state, nil
}

// AssignGeneratedDocShipment binds a legacy unassigned GeneratedDocument to a specific shipment.
func (s *DocWorkspaceService) AssignGeneratedDocShipment(productID, docID, shipmentID uint) (*models.GeneratedDocument, error) {
	var doc models.GeneratedDocument
	if err := s.db.Where("id = ? AND product_id = ?", docID, productID).First(&doc).Error; err != nil {
		return nil, fmt.Errorf("generated document not found: %w", err)
	}
	var ship models.Shipment
	if err := s.db.Where("id = ? AND product_id = ?", shipmentID, productID).First(&ship).Error; err != nil {
		return nil, fmt.Errorf("target shipment not found for deal: %w", err)
	}
	doc.ShipmentID = &shipmentID
	if err := s.db.Save(&doc).Error; err != nil {
		return nil, err
	}
	return &doc, nil
}

func resolveProductOriginAndDispatch(db *gorm.DB, product *models.LeadProduct, ship *models.Shipment) (string, string) {
	origin := strings.ToUpper(strings.TrimSpace(product.OriginCountry))
	firmCountry := ""
	if origin == "" || strings.TrimSpace(product.DispatchCountry) == "" {
		if db != nil && product.LeadID > 0 {
			var lead models.Lead
			if err := db.Select("firm_id").First(&lead, product.LeadID).Error; err == nil && lead.FirmID > 0 {
				var firm models.FirmProfile
				if err := db.Select("firm_country").Where("user_id = ?", lead.FirmID).First(&firm).Error; err == nil && firm.FirmCountry != "" {
					firmCountry = strings.ToUpper(strings.TrimSpace(firm.FirmCountry))
				}
			}
		}
	}
	if origin == "" {
		if firmCountry != "" {
			origin = firmCountry
		} else {
			origin = "IN"
		}
	}
	activePort := product.LoadingPort
	if ship != nil && strings.TrimSpace(ship.PortOfLoading) != "" {
		activePort = ship.PortOfLoading
	}
	dispatch := compliance.ResolveEffectiveDispatchCountry(product.DispatchCountry, activePort, origin, firmCountry)
	return origin, dispatch
}

func matchesJurisdictionFilter(slotKey, filter, origin, dispatch string) bool {
	if slotKey == "rodtep_claim_sheet" {
		return dispatch == "IN" && origin == "IN"
	}
	if filter == "" {
		return true
	}
	return filter == dispatch
}

func buildGeneratedDocIndex(docs []models.GeneratedDocument) map[generatedIndexKey]*models.GeneratedDocument {
	idx := make(map[generatedIndexKey]*models.GeneratedDocument, len(docs))
	for i := range docs {
		d := &docs[i]
		status := strings.ToLower(strings.TrimSpace(d.Status))
		if status == "superseded" || status == "superseded_draft" {
			continue
		}
		var sid uint
		if d.ShipmentID != nil {
			sid = *d.ShipmentID
		}
		k := generatedIndexKey{docType: canonicalDocTypeName(d.DocType), shipmentID: sid}
		existing, ok := idx[k]
		if !ok || d.Version > existing.Version || (d.Version == existing.Version && d.ID > existing.ID) {
			idx[k] = d
		}
	}
	return idx
}

func buildUploadDocIndex(docs []models.ProductDocument) map[uploadIndexKey]*models.ProductDocument {
	idx := make(map[uploadIndexKey]*models.ProductDocument, len(docs))
	for i := range docs {
		d := &docs[i]
		slot := doccatalog.ResolveCanonicalSlot(d.DocSlot)
		if slot == "" {
			continue
		}
		var sid uint
		if d.ShipmentID != nil {
			sid = *d.ShipmentID
		}
		k := uploadIndexKey{slotKey: slot, shipmentID: sid}
		existing, ok := idx[k]
		if !ok || d.CreatedAt.After(existing.CreatedAt) || (d.CreatedAt.Equal(existing.CreatedAt) && d.ID > existing.ID) {
			idx[k] = d
		}
	}
	return idx
}

func canonicalDocTypeName(raw string) string {
	if desc := doccatalog.Resolve(raw); desc != nil && desc.SourceType == "generated" {
		return desc.CanonicalType
	}
	return raw
}

func dealChannelFlags(product *models.LeadProduct, ship *models.Shipment) (mode string, isOcean, isAir, isLC, isTT, isSplitTT, isHaz bool) {
	mode = product.TransportMode
	isHaz = product.IsHazardous
	if ship != nil {
		if strings.TrimSpace(ship.TransportMode) != "" {
			mode = ship.TransportMode
		}
		if ship.IsHazardous {
			isHaz = true
		}
	}
	isAir = strings.Contains(strings.ToLower(mode), "air")
	isOcean = !isAir && !strings.Contains(strings.ToLower(mode), "road") && !strings.Contains(strings.ToLower(mode), "rail") && !strings.Contains(strings.ToLower(mode), "truck")

	payChan := doccatalog.ClassifyPaymentMethod(product.PaymentMethod)
	isLC = payChan.IsLC
	isTT = payChan.IsTT
	depPct := product.PaymentDepositPercent
	if depPct <= 0 {
		depPct = 100
	}
	isSplitTT = isTT && depPct < 100
	return
}

func (s *DocWorkspaceService) buildUnifiedCardMap(product *models.LeadProduct, ship *models.Shipment, origin, dispatch string) map[string]*WorkspaceDocCard {
	mode, isOcean, isAir, isLC, isTT, isSplitTT, isHaz := dealChannelFlags(product, ship)

	dealVal := 0.0
	if product.TargetPrice > 0 && product.EstimatedQty > 0 {
		dealVal = product.TargetPrice * product.EstimatedQty
	}

	evalCtx := compliance.EvaluationContext{
		DealID:             product.ID,
		HsCode:             product.HsCode,
		OriginCountry:      origin,
		DispatchCountry:    dispatch,
		DestinationCountry: strings.ToUpper(strings.TrimSpace(product.DestinationCountry)),
		PaymentMethod:      product.PaymentMethod,
		DepositPercent:     product.PaymentDepositPercent,
		Incoterm:           strings.ToUpper(strings.TrimSpace(product.Incoterm)),
		TransportMode:      mode,
		IsHazardous:        isHaz,
		DealValueUSD:       dealVal,
		Currency:           product.TargetCurrency,
		IsSample:           product.IsSample,
		HasWoodPackaging:   product.HasWoodPackaging,
		CustomSlots:        parseStringSliceJSON(product.CustomDocSlots),
	}

	matrix := s.engine.Evaluate(&evalCtx)
	pmUpper := strings.ToUpper(strings.TrimSpace(product.PaymentMethod))

	cards := make(map[string]*WorkspaceDocCard, 36)

	// Step A: Baseline Catalog Cards (O(C) single pass over SSOT registry)
	for _, desc := range doccatalog.GetAllUnified() {
		if !desc.BaselineVisible {
			continue
		}
		if !matchesJurisdictionFilter(desc.SlotKey, desc.JurisdictionFilter, origin, dispatch) {
			continue
		}
		if !matchesChannelFilter(desc.ChannelFilter, isOcean, isAir, isLC, isTT, isSplitTT, isHaz) {
			continue
		}

		req := desc.IsMandatoryDefault
		if desc.SlotKey == "insurance_cert" && (evalCtx.Incoterm == "CIF" || evalCtx.Incoterm == "CIP") {
			req = true
		}
		if desc.SlotKey == "bill_of_exchange" && (pmUpper == "DP" || pmUpper == "DA") {
			req = true
		}

		name := desc.Label
		summary := desc.Desc
		statute := desc.Statute
		if desc.SlotKey == "shipping_bill_data_sheet" {
			name, summary, statute = localizeCustomsSheetLabel(dispatch)
		} else if desc.SlotKey == "non_asbestos_declaration" && (evalCtx.DestinationCountry == "AU" || evalCtx.DestinationCountry == "NZ") {
			if evalCtx.DestinationCountry == "AU" {
				summary = "Mandatory for Australia (ABF Reg 4C — Zero Tolerance 0.00%)"
				statute = "ABF Reg 4C (Zero Asbestos 0.00%)"
			} else {
				summary = "Recommended for New Zealand (NZ EPA / Customs Zero Tolerance)"
				statute = "NZ EPA / Customs Import Prohibition"
			}
		} else if desc.SlotKey == "bank_cover_letter" && (pmUpper == "DP" || pmUpper == "DA") {
			name = "Bank Collection Order (URC 522)"
		} else if desc.SlotKey == "bill_of_exchange" && pmUpper == "DP" {
			name = "Sight Bill of Exchange"
		} else if desc.SlotKey == "bill_of_exchange" && pmUpper == "DA" {
			name = "Usance Bill of Exchange"
		}

		cards[desc.SlotKey] = &WorkspaceDocCard{
			Key:         desc.SlotKey,
			Name:        name,
			Description: summary,
			Statute:     statute,
			Phase:       desc.Phase,
			Scope:       string(desc.Scope),
			SourceType:  desc.SourceType,
			DocType:     canonicalGeneratedType(desc),
			Required:    req,
			SortOrder:   desc.SortOrder,
			Status:      "missing",
			StatusLabel: statusTextMissing(req),
			StatusClass: statusClassMissing(req),
		}
	}

	// Step B: Merge 4-Vector Compliance Matrix Requirements (O(M))
	for _, req := range matrix.Checklist {
		slot := doccatalog.ResolveCanonicalSlot(req.SlotKey)
		if existing, ok := cards[slot]; ok {
			existing.Required = existing.Required || req.IsMandatory
			if req.Statute != "" {
				existing.Statute = req.Statute
			}
			if req.Description != "" {
				existing.Description = req.Description
			}
			if req.RiskIfOmitted != "" {
				existing.RiskIfOmitted = req.RiskIfOmitted
			}
			existing.StatusLabel = statusTextMissing(existing.Required)
			existing.StatusClass = statusClassMissing(existing.Required)
			continue
		}

		scope := string(doccatalog.ScopeShipment)
		sortOrder := 95
		if req.Phase <= 2 {
			scope = string(doccatalog.ScopeOrder)
		}
		if desc := doccatalog.Resolve(slot); desc != nil {
			scope = string(desc.Scope)
			sortOrder = desc.SortOrder
		}

		name := req.Name
		summary := req.Description
		statute := req.Statute
		if slot == "shipping_bill_data_sheet" {
			name, summary, statute = localizeCustomsSheetLabel(dispatch)
		} else if slot == "bank_cover_letter" && (pmUpper == "DP" || pmUpper == "DA") {
			name = "Bank Collection Order (URC 522)"
		} else if slot == "bill_of_exchange" && pmUpper == "DP" {
			name = "Sight Bill of Exchange"
		} else if slot == "bill_of_exchange" && pmUpper == "DA" {
			name = "Usance Bill of Exchange"
		}

		cards[slot] = &WorkspaceDocCard{
			Key:           slot,
			Name:          name,
			Description:   summary,
			Statute:       statute,
			RiskIfOmitted: req.RiskIfOmitted,
			Phase:         req.Phase,
			Scope:         scope,
			SourceType:    req.SourceType,
			DocType:       canonicalDocTypeName(req.DocType),
			Required:      req.IsMandatory,
			SortOrder:     sortOrder,
			Status:        "missing",
			StatusLabel:   statusTextMissing(req.IsMandatory),
			StatusClass:   statusClassMissing(req.IsMandatory),
		}
	}

	// Add helper methods for Buyer Custom Document Slots & WTO Advisory Dismissals
	return cards
}

// AddCustomDocumentSlot attaches or detaches a buyer-requested optional document slot on a deal.
// Uses a row-locking transaction so concurrent + Add clicks never overwrite each other.
func (s *DocWorkspaceService) AddCustomDocumentSlot(productID uint, slotKey string, add bool) (*WorkspaceDocumentState, error) {
	canon := doccatalog.ResolveCanonicalSlot(slotKey)
	if doccatalog.Resolve(canon) == nil {
		return nil, fmt.Errorf("unknown document slot: %s", slotKey)
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var product models.LeadProduct
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&product, productID).Error; err != nil {
			return fmt.Errorf("deal product not found: %w", err)
		}

		slots := parseStringSliceJSON(product.CustomDocSlots)
		next := make([]string, 0, len(slots)+1)
		found := false
		for _, existing := range slots {
			c := doccatalog.ResolveCanonicalSlot(existing)
			if c == canon {
				found = true
				if !add {
					continue
				}
			}
			next = append(next, c)
		}
		if add && !found {
			next = append(next, canon)
		}

		raw, _ := json.Marshal(next)
		return tx.Model(&product).Update("custom_doc_slots", datatypes.JSON(raw)).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetWorkspaceDocumentState(productID)
}

// DismissAdvisory persists dismissal or restoration of a WTO ePing advisory ID on a deal.
func (s *DocWorkspaceService) DismissAdvisory(productID uint, advisoryID string, dismiss bool) (*WorkspaceDocumentState, error) {
	idClean := strings.TrimSpace(advisoryID)
	if idClean == "" {
		return nil, fmt.Errorf("advisory_id is required")
	}
	var product models.LeadProduct
	if err := s.db.First(&product, productID).Error; err != nil {
		return nil, fmt.Errorf("deal product not found: %w", err)
	}

	ids := parseStringSliceJSON(product.DismissedAdvisories)
	next := make([]string, 0, len(ids)+1)
	found := false
	for _, existing := range ids {
		if existing == idClean {
			found = true
			if !dismiss {
				continue
			}
		}
		next = append(next, existing)
	}
	if dismiss && !found {
		next = append(next, idClean)
	}

	raw, _ := json.Marshal(next)
	product.DismissedAdvisories = datatypes.JSON(raw)
	if err := s.db.Model(&product).Update("dismissed_advisories", product.DismissedAdvisories).Error; err != nil {
		return nil, err
	}
	return s.GetWorkspaceDocumentState(productID)
}

func parseStringSliceJSON(raw datatypes.JSON) []string {
	if len(raw) == 0 {
		return nil
	}
	var out []string
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

// ensureExistingDocsVisible preserves any user-uploaded or generated documents already saved on the deal
// strictly when they still match the deal's active JurisdictionFilter and ChannelFilter (payment, transport, hazard).
func ensureExistingDocsVisible(cards map[string]*WorkspaceDocCard, genDocs []models.GeneratedDocument, vaultDocs []models.ProductDocument, product *models.LeadProduct, ship *models.Shipment, origin, dispatch string) {
	_, isOcean, isAir, isLC, isTT, isSplitTT, isHaz := dealChannelFlags(product, ship)
	isEligible := func(desc *doccatalog.DocumentDescriptor) bool {
		if desc == nil {
			return false
		}
		if !matchesJurisdictionFilter(desc.SlotKey, desc.JurisdictionFilter, origin, dispatch) {
			return false
		}
		return matchesChannelFilter(desc.ChannelFilter, isOcean, isAir, isLC, isTT, isSplitTT, isHaz)
	}

	for _, d := range vaultDocs {
		slot := doccatalog.ResolveCanonicalSlot(d.DocSlot)
		if slot == "" || cards[slot] != nil {
			continue
		}
		desc := doccatalog.Resolve(slot)
		// Never resurrect non-baseline / compliance-gated certificates (e.g. halal_cert/health_cert from an old country/product)
		// unless the active 195-country engine or CustomDocSlots explicitly requested them.
		// Explicitly uploaded non-gated optional annexes like id_manifest should stay visible in the shipment workspace.
		allowUploadedNonBaseline := desc != nil && !desc.ComplianceGated && desc.SlotKey == "id_manifest"
		if desc == nil || desc.ComplianceGated || (!desc.BaselineVisible && !allowUploadedNonBaseline) || !isEligible(desc) {
			continue
		}
		cards[slot] = &WorkspaceDocCard{
			Key:         desc.SlotKey,
			Name:        desc.Label,
			Description: desc.Desc,
			Statute:     desc.Statute,
			Phase:       desc.Phase,
			Scope:       string(desc.Scope),
			SourceType:  desc.SourceType,
			DocType:     canonicalGeneratedType(desc),
			Required:    false,
			SortOrder:   desc.SortOrder,
			Status:      "missing",
			StatusLabel: statusTextMissing(false),
			StatusClass: statusClassMissing(false),
		}
	}
	for _, g := range genDocs {
		desc := doccatalog.Resolve(g.DocType)
		if desc == nil || desc.ComplianceGated || !desc.BaselineVisible || !isEligible(desc) || cards[desc.SlotKey] != nil {
			continue
		}
		cards[desc.SlotKey] = &WorkspaceDocCard{
			Key:         desc.SlotKey,
			Name:        desc.Label,
			Description: desc.Desc,
			Statute:     desc.Statute,
			Phase:       desc.Phase,
			Scope:       string(desc.Scope),
			SourceType:  desc.SourceType,
			DocType:     desc.CanonicalType,
			Required:    false,
			SortOrder:   desc.SortOrder,
			Status:      "missing",
			StatusLabel: statusTextMissing(false),
			StatusClass: statusClassMissing(false),
		}
	}
}

func buildAvailableOptionalCatalog(present map[string]*WorkspaceDocCard, product *models.LeadProduct, origin, dispatch string) []OptionalCatalogOption {
	_, isOcean, isAir, isLC, isTT, isSplitTT, isHaz := dealChannelFlags(product, nil)

	var options []OptionalCatalogOption
	for _, desc := range doccatalog.GetAllUnified() {
		if present[desc.SlotKey] != nil {
			continue
		}
		if !matchesJurisdictionFilter(desc.SlotKey, desc.JurisdictionFilter, origin, dispatch) {
			continue
		}
		if !matchesChannelFilter(desc.ChannelFilter, isOcean, isAir, isLC, isTT, isSplitTT, isHaz) {
			continue
		}
		options = append(options, OptionalCatalogOption{
			Key:         desc.SlotKey,
			Name:        desc.Label,
			Description: desc.Desc,
			Statute:     desc.Statute,
			Phase:       desc.Phase,
			Scope:       string(desc.Scope),
			SourceType:  desc.SourceType,
			DocType:     canonicalGeneratedType(desc),
		})
	}
	return options
}

func hydrateCardStatuses(
	cards map[string]*WorkspaceDocCard,
	genIdx map[generatedIndexKey]*models.GeneratedDocument,
	uploadIdx map[uploadIndexKey]*models.ProductDocument,
	shipmentID *uint,
	isMultiShipment bool,
	allowLegacyFallback bool,
) {
	var targetSID uint
	if shipmentID != nil {
		targetSID = *shipmentID
	}

	for _, card := range cards {
		sid := targetSID
		if card.Scope == string(doccatalog.ScopeOrder) {
			sid = 0
		}
		card.ShipmentID = shipmentID
		if card.Scope == string(doccatalog.ScopeOrder) {
			card.ShipmentID = nil
		}

		if card.SourceType == "generated" {
			genDoc := genIdx[generatedIndexKey{docType: card.DocType, shipmentID: sid}]
			if genDoc == nil && sid != 0 {
				legacy := genIdx[generatedIndexKey{docType: card.DocType, shipmentID: 0}]
				if legacy != nil {
					if allowLegacyFallback {
						genDoc = legacy
					} else if isMultiShipment {
						card.LegacyGeneratedDoc = legacy
					}
				}
			}
			if genDoc != nil {
				card.GeneratedDoc = genDoc
				st := strings.ToLower(strings.TrimSpace(genDoc.Status))
				if st == "final" || st == "finalized" {
					if genDoc.SentAt != nil {
						card.Status = "sent"
						card.StatusLabel = "Sent"
						card.StatusClass = "badge-blue"
					} else {
						card.Status = "final"
						card.StatusLabel = "Generated — Final"
						card.StatusClass = "badge-teal"
					}
				} else {
					card.Status = "draft"
					card.StatusLabel = "Generated — Draft"
					card.StatusClass = "badge-amber"
				}
			}
			continue
		}

		upDoc := uploadIdx[uploadIndexKey{slotKey: card.Key, shipmentID: sid}]
		if upDoc == nil && sid != 0 {
			legacy := uploadIdx[uploadIndexKey{slotKey: card.Key, shipmentID: 0}]
			if legacy != nil {
				if allowLegacyFallback {
					upDoc = legacy
				} else if isMultiShipment {
					card.LegacyVaultDoc = legacy
				}
			}
		}
		if upDoc != nil {
			card.VaultDoc = upDoc
			if upDoc.IsVerified {
				card.Status = "verified"
				card.StatusLabel = "Verified"
				card.StatusClass = "badge-green"
			} else {
				card.Status = "uploaded"
				card.StatusLabel = "Uploaded"
				card.StatusClass = "badge-amber"
			}
		}
	}
}

func bucketAndSortPhases(cards map[string]*WorkspaceDocCard, minPhase, maxPhase int, product *models.LeadProduct) []WorkspacePhaseGroup {
	buckets := make(map[int][]WorkspaceDocCard, (maxPhase-minPhase)+1)
	for _, card := range cards {
		if card.Phase >= minPhase && card.Phase <= maxPhase {
			buckets[card.Phase] = append(buckets[card.Phase], *card)
		}
	}

	groups := make([]WorkspacePhaseGroup, 0, (maxPhase-minPhase)+1)
	for phase := minPhase; phase <= maxPhase; phase++ {
		docs := buckets[phase]
		if docs == nil {
			docs = []WorkspaceDocCard{}
		}
		sort.SliceStable(docs, func(i, j int) bool {
			if docs[i].Required != docs[j].Required {
				return docs[i].Required
			}
			if docs[i].SortOrder != docs[j].SortOrder {
				return docs[i].SortOrder < docs[j].SortOrder
			}
			return docs[i].Name < docs[j].Name
		})

		color, text := computePhaseStatus(phase, docs, product)
		groups = append(groups, WorkspacePhaseGroup{
			Phase:       phase,
			Name:        phaseDisplayName(phase),
			Guidance:    phaseGuidanceText(phase, product),
			StatusColor: color,
			StatusText:  text,
			Docs:        docs,
		})
	}
	return groups
}

func computePhaseStatus(phase int, docs []WorkspaceDocCard, product *models.LeadProduct) (string, string) {
	if len(docs) == 0 {
		return "grey", "No Actions Required"
	}
	hasMissingReq := false
	allReqReady := true
	hasReq := false
	hasAnyCompleted := false

	for _, d := range docs {
		if d.Status != "missing" {
			hasAnyCompleted = true
		}
		if !d.Required {
			continue
		}
		hasReq = true
		if d.Status == "missing" {
			hasMissingReq = true
			allReqReady = false
		} else if d.Status == "draft" || d.Status == "uploaded" {
			allReqReady = false
		}
	}

	color := "grey"
	if hasReq {
		if allReqReady {
			color = "green"
		} else if !hasMissingReq || hasAnyCompleted {
			color = "amber"
		} else {
			color = "red"
		}
	} else if hasAnyCompleted {
		color = "green"
	}

	stage := product.PipelineStage
	if stage <= 0 {
		stage = 1
	}
	text := "Pending"
	if allReqReady && hasReq {
		text = "Completed"
	} else if stage == phase {
		text = "In Progress"
	} else if stage > phase && !hasMissingReq {
		text = "Completed"
	}
	return color, text
}

func computeProgressFromPhases(phases []WorkspacePhaseGroup) WorkspaceProgress {
	var ready, total int
	for _, p := range phases {
		for _, d := range p.Docs {
			if !d.Required {
				continue
			}
			total++
			if d.Status == "final" || d.Status == "sent" || d.Status == "verified" {
				ready++
			}
		}
	}
	pct := 0.0
	if total > 0 {
		pct = float64(ready) * 100.0 / float64(total)
	}
	return WorkspaceProgress{Ready: ready, Total: total, Percent: pct}
}

func canonicalGeneratedType(desc *doccatalog.DocumentDescriptor) string {
	if desc.SourceType == "generated" {
		return desc.CanonicalType
	}
	return ""
}

func matchesChannelFilter(filter string, isOcean, isAir, isLC, isTT, isSplitTT, isHaz bool) bool {
	switch filter {
	case "":
		return true
	case "ocean":
		return isOcean
	case "air":
		return isAir
	case "lc":
		return isLC
	case "tt":
		return isTT
	case "split_tt":
		return isSplitTT
	case "non_tt":
		return !isTT
	case "non_haz":
		return !isHaz
	case "haz_ocean":
		return isHaz && !isAir
	case "haz_air":
		return isHaz && isAir
	default:
		return true
	}
}

func statusTextMissing(required bool) string {
	if required {
		return "Required · Missing"
	}
	return "Optional"
}

func statusClassMissing(required bool) string {
	if required {
		return "badge-red-dashed"
	}
	return "badge-grey-light"
}

func phaseDisplayName(phase int) string {
	switch phase {
	case 1:
		return "Phase 1: Deal Initiation & Quotation"
	case 2:
		return "Phase 2: Contract & Payment Terms"
	case 3:
		return "Phase 3: Pre-Shipment Preparation & Inspection"
	case 4:
		return "Phase 4: Export Customs & Clearance"
	case 5:
		return "Phase 5: Shipment & Transport (Bill of Lading)"
	case 6:
		return "Phase 6: Post-Shipment Trade Documents"
	case 7:
		return "Phase 7: Payment Collection & Banking Presentation"
	default:
		return fmt.Sprintf("Phase %d", phase)
	}
}

func phaseGuidanceText(phase int, product *models.LeadProduct) string {
	pm := strings.ToUpper(strings.TrimSpace(product.PaymentMethod))
	switch phase {
	case 1:
		return "Focus on finalizing the Quotation and securing the Proforma Invoice and Sales Contract."
	case 2:
		if pm == "DP" || pm == "DA" {
			return "Under ICC URC 522, no bank collection documents are required prior to shipment. Record the buyer's collecting bank."
		}
		return "Ensure the Sales Contract is signed and payment instruments (LC / Wire / Collecting Bank) are verified."
	case 3:
		return "Prepare packing lists, shipping instructions, and arrange pre-shipment inspections."
	case 4:
		return "File export customs declarations and obtain approved shipping bills from customs authorities."
	case 5:
		return "Review Bill of Lading drafts and verify original BL transport documents upon vessel loading."
	case 6:
		return "Generate the final Commercial Invoice, Certificate of Origin, and transit certificates."
	case 7:
		switch pm {
		case "DP":
			return "Remit transport documents to the buyer's collecting bank with a Sight Collection Order (ICC URC 522)."
		case "DA":
			return "Remit transport documents with a Usance Collection Order for release against buyer's acceptance of tenor (ICC URC 522)."
		case "TT ADVANCE", "TT":
			return "Commercial documents are dispatched directly to the buyer or held pending balance settlement receipt."
		default:
			return "Present shipping and compliance documents to the negotiating bank within the LC presentation period (ICC UCP 600)."
		}
	default:
		return "Complete the required documents for this phase."
	}
}

func localizeCustomsSheetLabel(dispatch string) (string, string, string) {
	switch dispatch {
	case "IN":
		return "Shipping Bill Data Sheet (ICEGATE)", "ICEGATE 2.0 electronic customs filing schedule", "Section 50, Customs Act, 1962"
	case "US":
		return "EEI / AES Filing Worksheet (ACE)", "Automated Commercial Environment (ACE) Electronic Export Information", "15 CFR Part 30 (Census & CBP ACE)"
	case "GB":
		return "CDS Export Declaration Sheet (HMRC)", "HMRC Customs Declaration Service electronic export schedule", "UK Taxation (Cross-border Trade) Act 2018"
	case "AE":
		return "Mirsal 2 Export Declaration Sheet", "Dubai Trade electronic customs declaration & port clearance schedule", "UAE Federal Law No. 14 / GCC Common Customs Law"
	case "CN":
		return "Customs Export Declaration Sheet (Single Window)", "China Single Window electronic export declaration schedule", "Customs Law of the People's Republic of China"
	case "AU":
		return "EDN Customs Filing Sheet (ABF ICS)", "Australian Integrated Cargo System (ICS) Export Declaration Network sheet", "Section 114, Customs Act 1901"
	default:
		if compliance.IsEU27Country(dispatch) {
			return "Export Declaration (EAD-MRN) Sheet", "EU Automated Export System (AES / ATLAS) Single Administrative Document", "Article 226, Union Customs Code (Regulation (EU) No 952/2013)"
		}
		return "Customs Export Declaration Sheet (WCO SAD)", "Single Administrative Document (SAD) for national customs / ASYCUDA", "WCO Revised Kyoto Convention Standard"
	}
}
