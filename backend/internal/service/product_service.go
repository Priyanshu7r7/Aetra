package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"exim-backend/internal/cargo"
	"exim-backend/internal/compliance"
	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"exim-backend/internal/service/ledger"
	"exim-backend/internal/utils"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ProductService manages deal (LeadProduct) lifecycle, updates, pipeline progression, and background screening.
type ProductService struct {
	repo          *repository.LeadRepository
	firmRepo      *repository.FirmRepository
	scraper       *ScraperService
	osClient      *OpenSanctionsClient
	shipmentRepo  repository.ShipmentRepository
	aisStream     *AISStreamService
	healthService *DealHealthService
}

// NewProductService creates a new ProductService.
func NewProductService(
	repo *repository.LeadRepository,
	firmRepo *repository.FirmRepository,
	scraper *ScraperService,
	osClient *OpenSanctionsClient,
	shipmentRepo repository.ShipmentRepository,
	aisStream *AISStreamService,
	healthService *DealHealthService,
) *ProductService {
	return &ProductService{
		repo:          repo,
		firmRepo:      firmRepo,
		scraper:       scraper,
		osClient:      osClient,
		shipmentRepo:  shipmentRepo,
		aisStream:     aisStream,
		healthService: healthService,
	}
}

func (s *ProductService) CreateLeadProduct(product *models.LeadProduct) error {
	NormalizeProductForSave(product, compliance.SharedSchemaBuilder())
	if product.ProductName == "" {
		return errors.New("product name is required")
	}
	err := s.repo.CreateProduct(product)
	if err == nil {
		RecalculateOverallComplianceStatus(s.repo.GetDB(), product.ID)
		s.triggerJITScrape(product.HsCode, product.DestinationCountry)
	}
	return err
}

func (s *ProductService) GetLeadProductByID(id uint) (*models.LeadProduct, error) {
	return s.repo.FindProductByID(id)
}

// AddLeadProduct adds a new product interest to a lead (legacy simple version).
func (s *ProductService) AddLeadProduct(leadID uint, productName, category, subCategory, destinationPort, specifications, incoterm string) (*models.LeadProduct, error) {
	if productName == "" {
		return nil, errors.New("product name is required")
	}

	product := &models.LeadProduct{
		LeadID:          leadID,
		ProductName:     productName,
		Category:        category,
		SubCategory:     subCategory,
		PipelineStage:   1, // Default stage: RFQ
		DestinationPort: destinationPort,
		Specifications:  specifications,
		Incoterm:        incoterm,
	}
	NormalizeProductForSave(product, compliance.SharedSchemaBuilder())

	if err := s.repo.CreateProduct(product); err != nil {
		return nil, fmt.Errorf("failed to add product interest: %w", err)
	}

	return product, nil
}

// RemoveProduct deletes a product entry for a lead.
func (s *ProductService) RemoveProduct(firmID uint, productID uint) error {
	return s.repo.DeleteProduct(firmID, productID)
}

// RemoveProductWithMeta soft-deletes a product entry with actor and reason metadata.
func (s *ProductService) RemoveProductWithMeta(firmID uint, productID uint, actorID uint, actorName, reason string) error {
	return s.repo.DeleteProductWithMeta(firmID, productID, actorID, actorName, reason)
}

// PermanentDeleteProduct permanently removes a product and all its associations.
func (s *ProductService) PermanentDeleteProduct(firmID uint, productID uint) error {
	return s.repo.PermanentDeleteProduct(firmID, productID)
}

// GetDeletedProductsByLead returns all soft-deleted products for a specific lead.
func (s *ProductService) GetDeletedProductsByLead(firmID uint, leadID uint) ([]models.LeadProduct, error) {
	return s.repo.FindDeletedProducts(firmID, leadID)
}

// RestoreProduct restores a soft-deleted product.
func (s *ProductService) RestoreProduct(firmID uint, productID uint) error {
	return s.repo.RestoreProduct(firmID, productID)
}

// RestoreAllProducts restores all archived products for a lead.
func (s *ProductService) RestoreAllProducts(firmID uint, leadID uint) error {
	return s.repo.RestoreAllProducts(firmID, leadID)
}

// DeleteAllProducts permanently deletes all archived products for a lead.
func (s *ProductService) DeleteAllProducts(firmID uint, leadID uint) error {
	return s.repo.DeleteAllProducts(firmID, leadID)
}

// UpdateLeadProduct updates an existing product interest.
func (s *ProductService) UpdateLeadProduct(id uint, input models.UpdateProductInput) (*models.LeadProduct, error) {
	// Fetch existing product to preserve LeadID and metadata
	product, err := s.repo.FindProductByID(id)
	if err != nil {
		return nil, fmt.Errorf("failed to find product with ID %d: %w", id, err)
	}

	// Capture previous state before applying updates
	beforeSnapshot := *product
	prevProductName := product.ProductName
	prevHsCode := product.HsCode
	prevPackagingType := product.PackagingType
	prevPackageType := product.PackageType
	prevEstimatedQty := product.EstimatedQty
	prevGrossWeight := product.GrossWeight
	prevNetWeight := product.NetWeight
	prevWeightUnit := product.WeightUnit
	prevBankName := product.BankName
	prevBankSwift := product.BankSwift
	prevVesselName := product.VesselName
	prevDestPort := product.DestinationPort
	prevLoadPort := product.LoadingPort
	prevDestCountry := product.DestinationCountry

	if input.ProductName != "" {
		product.ProductName = input.ProductName
	}

	// hasField honors explicit empty/zero/false clears from full JSON forms while keeping partial struct callers safe.
	hasField := func(key string, nonZero bool) bool {
		if input.RawKeys != nil {
			return input.RawKeys[key]
		}
		return nonZero
	}

	// Update fields
	if hasField("category", input.Category != "") {
		product.Category = input.Category
	}
	if hasField("sub_category", input.SubCategory != "") {
		product.SubCategory = input.SubCategory
	}
	if hasField("destination_port", input.DestinationPort != "") {
		product.DestinationPort = strings.TrimSpace(input.DestinationPort)
	}
	if hasField("specifications", input.Specifications != "") {
		product.Specifications = input.Specifications
	}
	if hasField("incoterm", input.Incoterm != "") {
		product.Incoterm = input.Incoterm
	}
	if hasField("origin_country", input.OriginCountry != "") {
		product.OriginCountry = utils.NormalizeCountry(input.OriginCountry)
	}
	if hasField("dispatch_country", input.DispatchCountry != "") {
		product.DispatchCountry = utils.NormalizeCountry(input.DispatchCountry)
	}
	if hasField("destination_country", input.DestinationCountry != "") {
		product.DestinationCountry = utils.NormalizeCountry(input.DestinationCountry)
	}
	if hasField("loading_port", input.LoadingPort != "") {
		product.LoadingPort = strings.TrimSpace(input.LoadingPort)
	}
	if hasField("packaging_type", input.PackagingType != "") {
		product.PackagingType = input.PackagingType
	}
	if hasField("target_price", input.TargetPrice > 0) {
		product.TargetPrice = input.TargetPrice
	}
	if hasField("target_currency", input.TargetCurrency != "") {
		product.TargetCurrency = input.TargetCurrency
	}
	if hasField("estimated_unit_cost", input.EstimatedUnitCost > 0) {
		product.EstimatedUnitCost = input.EstimatedUnitCost
	}
	if input.UnitCostCurrency != "" {
		product.UnitCostCurrency = input.UnitCostCurrency
	}
	if hasField("estimated_qty", input.EstimatedQty > 0) {
		product.EstimatedQty = input.EstimatedQty
	}
	if hasField("estimated_qty_unit", input.EstimatedQtyUnit != "") {
		product.EstimatedQtyUnit = input.EstimatedQtyUnit
	}
	if product.EstimatedUnitCost > 0 && product.EstimatedQty > 0 && (hasField("estimated_unit_cost", input.EstimatedUnitCost > 0) || hasField("estimated_qty", input.EstimatedQty > 0) || hasField("unit_cost_currency", input.UnitCostCurrency != "")) {
		newCostOfGoods := product.EstimatedUnitCost * product.EstimatedQty
		var existingCosts models.DealCosts
		if err := s.repo.GetDB().Where("product_id = ?", product.ID).First(&existingCosts).Error; err != nil {
			curr := product.UnitCostCurrency
			if curr == "" {
				curr = "USD"
			}
			newCosts := &models.DealCosts{
				ProductID:   product.ID,
				CostOfGoods: newCostOfGoods,
				Currency:    curr,
			}
			_ = s.repo.GetDB().Create(newCosts).Error
		} else {
			existingCosts.CostOfGoods = newCostOfGoods
			if product.UnitCostCurrency != "" {
				existingCosts.Currency = product.UnitCostCurrency
			}
			_ = s.repo.GetDB().Save(&existingCosts).Error
		}
	}
	if hasField("validity_period", input.ValidityPeriod != "") {
		product.ValidityPeriod = input.ValidityPeriod
	}
	if hasField("payment_method", input.PaymentMethod != "") {
		product.PaymentMethod = input.PaymentMethod
	}
	if hasField("bank_name", input.BankName != "") {
		product.BankName = input.BankName
	}
	if hasField("bank_swift", input.BankSwift != "") {
		product.BankSwift = input.BankSwift
	}
	if hasField("collecting_bank_branch", input.CollectingBankBranch != "") {
		product.CollectingBankBranch = input.CollectingBankBranch
	}
	if hasField("collecting_bank_address", input.CollectingBankAddress != "") {
		product.CollectingBankAddress = input.CollectingBankAddress
	}
	if hasField("payment_tenor", input.PaymentTenor != "") {
		product.PaymentTenor = input.PaymentTenor
	}
	if input.PaymentDepositPercent != nil {
		product.PaymentDepositPercent = *input.PaymentDepositPercent
	}
	if input.BalancePaymentReference != "" {
		product.BalancePaymentReference = input.BalancePaymentReference
	}
	if input.BalancePaymentConfirmed != nil {
		product.BalancePaymentConfirmed = *input.BalancePaymentConfirmed
	}
	if input.TelexReleaseAuthorized != nil {
		product.TelexReleaseAuthorized = *input.TelexReleaseAuthorized
	}
	if hasField("hs_code", input.HsCode != "") {
		product.HsCode = input.HsCode
	}

	if input.CategoryData != nil {
		product.CategoryData = input.CategoryData
	}

	// Shipment Fields
	if hasField("gross_weight", input.GrossWeight > 0) {
		product.GrossWeight = input.GrossWeight
	}
	if hasField("net_weight", input.NetWeight > 0) {
		product.NetWeight = input.NetWeight
	}
	if hasField("weight_unit", input.WeightUnit != "") {
		product.WeightUnit = input.WeightUnit
	}
	if hasField("total_packages", input.TotalPackages > 0) {
		product.TotalPackages = input.TotalPackages
	}
	if hasField("package_type", input.PackageType != "") {
		product.PackageType = input.PackageType
	}
	if hasField("cbm", input.Cbm > 0) {
		product.Cbm = input.Cbm
	}
	if hasField("container_type", input.ContainerType != "") {
		product.ContainerType = input.ContainerType
	}
	if hasField("transport_mode", input.TransportMode != "") {
		product.TransportMode = input.TransportMode
	}
	if hasField("purchase_order_ref", input.PurchaseOrderRef != "") {
		product.PurchaseOrderRef = input.PurchaseOrderRef
	}
	if hasField("vgm_method", input.VgmMethod != "") {
		product.VgmMethod = input.VgmMethod
	}
	if hasField("notify_party_name", input.NotifyPartyName != "") {
		product.NotifyPartyName = input.NotifyPartyName
	}
	if hasField("notify_party_address", input.NotifyPartyAddress != "") {
		product.NotifyPartyAddress = input.NotifyPartyAddress
	}
	if hasField("also_notify_name", input.AlsoNotifyName != "") {
		product.AlsoNotifyName = input.AlsoNotifyName
	}
	if hasField("also_notify_address", input.AlsoNotifyAddress != "") {
		product.AlsoNotifyAddress = input.AlsoNotifyAddress
	}
	if input.IsHazardous != nil {
		product.IsHazardous = *input.IsHazardous
	}
	if input.IsSample != nil {
		product.IsSample = *input.IsSample
	}
	if hasField("has_wood_packaging", input.HasWoodPackaging != nil) {
		product.HasWoodPackaging = input.HasWoodPackaging
	}
	if hasField("un_number", input.UnNumber != "") {
		product.UnNumber = input.UnNumber
	}
	if hasField("imdg_class", input.ImdgClass != "") {
		product.ImdgClass = input.ImdgClass
	}
	if hasField("packing_group", input.PackingGroup != "") {
		product.PackingGroup = input.PackingGroup
	}
	if hasField("dg_proper_shipping_name", input.DgProperShippingName != "") {
		product.DgProperShippingName = input.DgProperShippingName
	}
	if hasField("dg_emergency_contact", input.DgEmergencyContact != "") {
		product.DgEmergencyContact = input.DgEmergencyContact
	}
	if hasField("manual_fx_rate", input.ManualFxRate != nil) {
		product.ManualFxRate = input.ManualFxRate
	}
	if hasField("fx_rate_note", input.FxRateNote != "") {
		product.FxRateNote = input.FxRateNote
	}
	if hasField("shipping_marks", input.ShippingMarks != "") {
		product.ShippingMarks = input.ShippingMarks
	}
	if hasField("vessel_name", input.VesselName != "") {
		product.VesselName = input.VesselName
	}
	if hasField("voyage_number", input.VoyageNumber != "") {
		product.VoyageNumber = input.VoyageNumber
	}
	if hasField("container_number", input.ContainerNumber != "") {
		product.ContainerNumber = input.ContainerNumber
	}
	if hasField("seal_no", input.SealNo != "") {
		product.SealNo = input.SealNo
	}
	if hasField("bl_awb_number", input.BlAwbNumber != "") {
		product.BlAwbNumber = input.BlAwbNumber
	}
	if hasField("dimensions_cm", input.DimensionsCm != "") {
		product.DimensionsCm = input.DimensionsCm
	}
	if input.ThirdPartyCertNo != nil {
		product.ThirdPartyCertNo = *input.ThirdPartyCertNo
	}

	// Keep Deal PackagingType <-> PackageType aligned when edited from either form
	if hasField("packaging_type", input.PackagingType != "") && product.PackagingType != prevPackagingType {
		if !hasField("package_type", input.PackageType != "") || product.PackageType == "" || strings.EqualFold(strings.TrimSpace(product.PackageType), strings.TrimSpace(prevPackagingType)) {
			product.PackageType = product.PackagingType
		}
	} else if hasField("package_type", input.PackageType != "") && product.PackageType != prevPackageType && product.PackageType != "" {
		if !hasField("packaging_type", input.PackagingType != "") && (product.PackagingType == "" || strings.EqualFold(strings.TrimSpace(product.PackagingType), strings.TrimSpace(prevPackageType))) {
			product.PackagingType = product.PackageType
		}
	}

	if input.ContainersData != nil {
		product.ContainersData = input.ContainersData
	}
	if input.LineItemsData != nil {
		product.LineItemsData = input.LineItemsData
	}

	if input.PipelineStage > 0 {
		product.PipelineStage = input.PipelineStage
	}

	NormalizeProductFields(product, compliance.SharedSchemaBuilder(), func(key string) bool {
		if input.RawKeys != nil {
			return input.RawKeys[key]
		}
		return true
	})

	// CRITICAL: Clear preloaded associations before saving.
	// FindProductByID preloads Shipments, LineItems, Documents, Activities, etc.
	// GORM's Updates() would re-INSERT all of them, creating duplicates.
	// We only want to update the flat product columns here.
	product.Shipments = nil
	product.Documents = nil
	product.Activities = nil
	product.StageHistory = nil
	product.LcComplianceRecord = nil

	diffs, diffJSON := ledger.ComputeProductDiffs(&beforeSnapshot, product)
	actor := ledger.ActorContext{
		UserID:       input.UpdatedByUserID,
		Name:         strings.TrimSpace(input.UpdatedBy),
		Role:         strings.TrimSpace(input.UpdatedByRole),
		ClientIP:     strings.TrimSpace(input.UpdatedByIP),
		SourceEngine: ledger.SourceProductEngine,
	}
	if actor.Name == "" {
		actor = ledger.ResolveActorFromDB(s.repo.GetDB(), input.UpdatedByUserID, 0, input.UpdatedByRole, ledger.SourceProductEngine, input.UpdatedByIP)
	}

	if err := s.repo.GetDB().Transaction(func(tx *gorm.DB) error {
		txRepo := repository.NewLeadRepository(tx)
		if err := txRepo.UpdateProduct(product); err != nil {
			return err
		}
		if product.PipelineStage >= 8 || (product.PipelineStage >= 7 && product.PaymentReceivedAt != nil && product.ExportDeclarationFiled) {
			LockClosingFXSnapshot(tx, product.ID, 0, nil)
		}
		if len(diffs) > 0 {
			_, err := NewDealLedgerService(tx).AppendEventTx(tx, AppendLedgerEventInput{
				ProductID:    product.ID,
				StageID:      product.PipelineStage,
				EventClass:   models.EventClassSystemDiff,
				Visibility:   models.VisibilityComplianceLocked,
				Platform:     "System Audit",
				ActivityType: "Field Revision",
				Direction:    "INTERNAL",
				Outcome:      "INFO",
				Summary:      ledger.FormatDiffSummary(actor.Name, diffs),
				DiffJSON:     diffJSON,
				Actor:        actor,
			})
			return err
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("failed to update product interest: %w", err)
	}
	s.syncDealEditsToShipmentsAndLead(product, prevProductName, prevHsCode, prevPackagingType, prevEstimatedQty, prevGrossWeight, prevNetWeight, prevWeightUnit, prevDestPort, prevLoadPort, prevDestCountry)
	s.healthService.RecalculateHealth(id)

	s.triggerJITScrape(product.HsCode, product.DestinationCountry)

	// TRIGGER 2: BANK (Update Product — covers L/C Issuing/Advising & DA/DP Collecting Banks locally for 0 credits)
	bankChanged := (product.BankName != "" && product.BankName != prevBankName) ||
		(strings.TrimSpace(product.BankSwift) != "" && strings.TrimSpace(product.BankSwift) != strings.TrimSpace(prevBankSwift))
	if bankChanged {
		go func(deal models.LeadProduct, userID uint) {
			result, err := ScreenEntityLocalOnlyWithIDs(s.osClient, deal.BankName, "BANK", deal.DestinationCountry, "", deal.BankSwift)
			if err != nil {
				fmt.Printf("Bank screening error for deal %d: %v\n", deal.ID, err)
				return
			}
			var lead models.Lead
			if err := s.repo.GetDB().First(&lead, deal.LeadID).Error; err == nil {
				SaveScreeningResult(s.repo.GetDB(), result, &deal.ID, nil, &lead.UserID, "BANK_ENTRY")
				_ = RecalculateOverallComplianceStatus(s.repo.GetDB(), deal.ID)
				flags := DetectRedFlags(s.repo.GetDB(), deal, lead)
				SaveRedFlags(s.repo.GetDB(), deal.ID, flags)
			}
		}(*product, 0)
	}

	// TRIGGER 3: VESSEL (Update Product — probes all shipment IMOs via ResolveDealVesselIMOAndName)
	if product.VesselName != "" && product.VesselName != prevVesselName {
		go func(deal models.LeadProduct, userID uint) {
			db := s.repo.GetDB()
			vesselName, exactIMO := ResolveDealVesselIMOAndName(db, s.osClient, deal)
			result, err := ScreenEntityLocalOnlyWithIDs(s.osClient, vesselName, "VESSEL", deal.DestinationCountry, exactIMO, "")
			if err != nil {
				fmt.Printf("Vessel screening error for deal %d: %v\n", deal.ID, err)
				return
			}
			var lead models.Lead
			if err := db.First(&lead, deal.LeadID).Error; err == nil {
				SaveScreeningResult(db, result, &deal.ID, nil, &lead.UserID, "MANUAL")
				_ = RecalculateOverallComplianceStatus(db, deal.ID)
				flags := DetectRedFlags(db, deal, lead)
				SaveRedFlags(db, deal.ID, flags)
			}
		}(*product, 0)
	}

	return product, nil
}

// =========================================================================
// SHIPMENT MANAGER (DSA ALLOCATION LEDGER)
// =========================================================================

// CreateDealShipment creates a child shipment for a Deal, enforcing DSA Allocation Ledger.
func (s *ProductService) CreateDealShipment(firmID uint, productID uint, shipment *models.Shipment) error {
	// 1. Get the Master Deal
	leadProduct, err := s.repo.FindProductByID(productID)
	if err != nil {
		return err
	}
	// Verify firm ownership
	lead, err := s.repo.FindByID(firmID, leadProduct.LeadID)
	if err != nil || lead.FirmID != firmID {
		return errors.New("unauthorized access to deal")
	}

	// 2. Enforce DSA Allocation Ledger Validation
	// Total ShipmentQty across all shipments cannot exceed the Deal's EstimatedQty
	existingShipments, err := s.shipmentRepo.GetShipmentsByProductID(productID)
	if err != nil {
		return err
	}

	var totalAllocated float64
	for _, es := range existingShipments {
		totalAllocated += es.ShipmentQty
	}

	if (totalAllocated + shipment.ShipmentQty) > leadProduct.EstimatedQty {
		return fmt.Errorf("DSA Ledger Violation: Cannot allocate %v. Only %v remaining from the total %v", shipment.ShipmentQty, leadProduct.EstimatedQty-totalAllocated, leadProduct.EstimatedQty)
	}

	// 3. Create the Shipment with immutable sequence & code
	shipment.ProductID = &productID
	shipment.FirmID = firmID

	if shipment.ShipmentSeq <= 0 {
		var maxSeq int
		row := s.repo.GetDB().Table("shipments").
			Where("product_id = ?", productID).
			Select("COALESCE(MAX(shipment_seq), 0)").
			Row()
		_ = row.Scan(&maxSeq)
		shipment.ShipmentSeq = maxSeq + 1
	}
	if shipment.ShipmentCode == "" {
		shipment.ShipmentCode = models.FormatShipmentCode(shipment.ShipmentSeq)
	}

	if shipment.ShipmentQty == 0 && shipment.NetWeight > 0 {
		shipment.ShipmentQty = shipment.NetWeight
	}
	if shipment.WeightUnit == "" {
		if leadProduct.WeightUnit != "" {
			shipment.WeightUnit = leadProduct.WeightUnit
		} else if leadProduct.EstimatedQtyUnit != "" {
			shipment.WeightUnit = leadProduct.EstimatedQtyUnit
		} else {
			shipment.WeightUnit = "KG"
		}
	}

	// Inherit Dangerous Goods parameters from Product Master if not explicitly set
	if !shipment.IsHazardous && shipment.UnNumber == "" && leadProduct.IsHazardous {
		shipment.IsHazardous = true
		shipment.UnNumber = leadProduct.UnNumber
		shipment.ImdgClass = leadProduct.ImdgClass
		shipment.PackingGroup = leadProduct.PackingGroup
		shipment.DgProperShippingName = leadProduct.DgProperShippingName
		shipment.DgEmergencyContact = leadProduct.DgEmergencyContact
	}

	// Inherit Notify Party & Route parameters from Product Master if not explicitly set
	if shipment.PortOfLoading == "" && leadProduct.LoadingPort != "" {
		shipment.PortOfLoading = leadProduct.LoadingPort
	}
	if shipment.PortOfDischarge == "" && leadProduct.DestinationPort != "" {
		shipment.PortOfDischarge = leadProduct.DestinationPort
	}
	if shipment.NotifyPartyName == "" && leadProduct.NotifyPartyName != "" {
		shipment.NotifyPartyName = leadProduct.NotifyPartyName
		shipment.NotifyPartyAddress = leadProduct.NotifyPartyAddress
	}
	if shipment.AlsoNotifyName == "" && leadProduct.AlsoNotifyName != "" {
		shipment.AlsoNotifyName = leadProduct.AlsoNotifyName
		shipment.AlsoNotifyAddress = leadProduct.AlsoNotifyAddress
	}

	// Normalize and validate shipment-level batch / ear-tag / serial traceability
	normMode, normRef, normMeta, err := normalizeShipmentTraceabilityForSave(
		leadProduct, shipment.ShipmentQty, shipment.TraceabilityMode, shipment.TraceabilityRef, shipment.TraceabilityMeta,
	)
	if err != nil {
		return err
	}
	shipment.TraceabilityMode = normMode
	shipment.TraceabilityRef = normRef
	shipment.TraceabilityMeta = normMeta

	NormalizeShipmentForSave(shipment)

	err = s.shipmentRepo.CreateShipment(shipment)
	if err != nil {
		return err
	}

	// 4. Auto-generate the shipment line item to strictly enforce allocation
	weightRatio := shipment.ShipmentQty
	if leadProduct.EstimatedQty > 0 {
		weightRatio = shipment.ShipmentQty / leadProduct.EstimatedQty
	} else {
		weightRatio = 1
	}

	// Priority: Use the exact weights the user manually entered in the Shipment form.
	// Fallback to proportional calculation of the master deal if they left it blank (0).
	allocatedGrossWeight := shipment.GrossWeight
	if allocatedGrossWeight == 0 {
		allocatedGrossWeight = leadProduct.GrossWeight * weightRatio
	}

	allocatedNetWeight := shipment.NetWeight
	if allocatedNetWeight == 0 {
		allocatedNetWeight = leadProduct.NetWeight * weightRatio
	}

	allocatedPkgs := shipment.TotalPackages
	if allocatedPkgs == 0 {
		allocatedPkgs = int(float64(leadProduct.TotalPackages) * weightRatio)
		if allocatedPkgs == 0 && leadProduct.TotalPackages > 0 {
			allocatedPkgs = 1
		}
	}

	allocatedPkgType := shipment.PackageType
	if allocatedPkgType == "" {
		allocatedPkgType = leadProduct.PackagingType
	}

	allocatedCbm := shipment.Cbm
	if allocatedCbm == 0 {
		allocatedCbm = leadProduct.Cbm * weightRatio
	}

	if len(shipment.LineItems) == 0 {
		lineItem := models.ShipmentLineItem{
			ShipmentID:  shipment.ID,
			ProductID:   productID,
			Description: leadProduct.ProductName,
			HsCode:      leadProduct.HsCode,
			Quantity:    shipment.ShipmentQty,
			GrossWeight: allocatedGrossWeight,
			NetWeight:   allocatedNetWeight,
			TotalPkgs:   allocatedPkgs,
			PackageType: allocatedPkgType,
			Cbm:         allocatedCbm,
			Dimensions:  shipment.DimensionsCm,
		}
		err = s.shipmentRepo.CreateShipmentLineItem(&lineItem)
		if err != nil {
			// Log error, but don't fail the entire shipment creation if it's just a line item issue
			fmt.Printf("Warning: Failed to auto-generate line item: %v\n", err)
		}
	}

	// Re-evaluate behavioral red flags (e.g., RF004 ITU MMSI vessel flag check) immediately
	if db := s.repo.GetDB(); db != nil && leadProduct != nil {
		var lead models.Lead
		_ = db.First(&lead, leadProduct.LeadID).Error
		flags := DetectRedFlags(db, *leadProduct, lead)
		_ = SaveRedFlags(db, productID, flags)
	}
	if s.osClient != nil && leadProduct != nil && (strings.TrimSpace(shipment.VesselImo) != "" || strings.TrimSpace(shipment.VesselName) != "") {
		go func(deal models.LeadProduct) {
			db := s.repo.GetDB()
			vesselName, exactIMO := ResolveDealVesselIMOAndName(db, s.osClient, deal)
			if vesselName == "" && exactIMO == "" {
				return
			}
			if result, err := ScreenEntityLocalOnlyWithIDs(s.osClient, vesselName, "VESSEL", deal.DestinationCountry, exactIMO, ""); err == nil {
				var lead models.Lead
				if err := db.First(&lead, deal.LeadID).Error; err == nil {
					SaveScreeningResult(db, result, &deal.ID, nil, &lead.UserID, "MANUAL")
					_ = RecalculateOverallComplianceStatus(db, deal.ID)
				}
			}
		}(*leadProduct)
	}

	// Calculate document readiness since shipment state changed
	s.healthService.RecalculateHealth(productID)
	return nil
}

// UpdateDealShipment updates a child shipment for a Deal, enforcing DSA Allocation Ledger.
func (s *ProductService) UpdateDealShipment(firmID uint, productID uint, shipmentID uint, updateData map[string]interface{}) error {
	// 1. Get the Master Deal
	leadProduct, err := s.repo.FindProductByID(productID)
	if err != nil {
		return err
	}
	lead, err := s.repo.FindByID(firmID, leadProduct.LeadID)
	if err != nil || lead.FirmID != firmID {
		return errors.New("unauthorized access to deal")
	}

	// 2. Get the Shipment
	shipment, err := s.shipmentRepo.GetShipmentByID(shipmentID, firmID)
	if err != nil || shipment.ProductID == nil || *shipment.ProductID != productID {
		return errors.New("shipment not found or unauthorized")
	}

	// Normalize alias keys before persisting
	if blAlias, ok := updateData["bl_awb_number"]; ok {
		if _, hasBl := updateData["bl_number"]; !hasBl {
			updateData["bl_number"] = blAlias
		}
		delete(updateData, "bl_awb_number")
	}
	if podAlias, ok := updateData["port_of_destination"]; ok {
		if _, hasPod := updateData["port_of_discharge"]; !hasPod {
			updateData["port_of_discharge"] = podAlias
		}
		delete(updateData, "port_of_destination")
	}

	NormalizeShipmentUpdateMap(updateData)

	// Sanitize header numeric & boolean fields to prevent Postgres type cast errors when inputs are cleared
	for _, numKey := range []string{"shipment_qty", "gross_weight", "net_weight", "total_packages", "cbm"} {
		if rawVal, exists := updateData[numKey]; exists {
			if strVal, isStr := rawVal.(string); isStr && strings.TrimSpace(strVal) == "" {
				updateData[numKey] = 0
			}
		}
	}
	if hazRaw, exists := updateData["is_hazardous"]; exists {
		if hazStr, isStr := hazRaw.(string); isStr {
			upper := strings.ToUpper(strings.TrimSpace(hazStr))
			updateData["is_hazardous"] = (upper == "YES" || upper == "TRUE" || upper == "1")
		}
	}

	// Invariant: shipment_seq, shipment_code, id, and product_id are immutable once created
	delete(updateData, "shipment_seq")
	delete(updateData, "shipment_code")
	delete(updateData, "id")
	delete(updateData, "product_id")
	delete(updateData, "firm_id")

	// Keep shipment_qty synchronized if net_weight is supplied alone
	if nw, hasNet := updateData["net_weight"]; hasNet {
		if _, hasQty := updateData["shipment_qty"]; !hasQty {
			switch v := nw.(type) {
			case float64:
				if v > 0 {
					updateData["shipment_qty"] = v
				}
			case int:
				if v > 0 {
					updateData["shipment_qty"] = float64(v)
				}
			}
		}
	}

	// 3. Enforce DSA Allocation Ledger Validation if shipment_qty is being updated
	if sq, hasQty := updateData["shipment_qty"]; hasQty {
		existingShipments, err := s.shipmentRepo.GetShipmentsByProductID(productID)
		if err == nil {
			var totalAllocated float64
			for _, es := range existingShipments {
				if es.ID != shipmentID {
					totalAllocated += es.ShipmentQty
				}
			}

			var newAllocated float64
			switch v := sq.(type) {
			case float64:
				newAllocated = v
			case int:
				newAllocated = float64(v)
			}

			if (totalAllocated + newAllocated) > leadProduct.EstimatedQty {
				return fmt.Errorf("DSA Ledger Violation: Cannot allocate %v. Only %v remaining from the total %v", newAllocated, leadProduct.EstimatedQty-totalAllocated, leadProduct.EstimatedQty)
			}
		}
	}

	// 3.5 Merge inline container updates from Document Readiness modal
	if _, fullSave := updateData["containers_data"]; !fullSave {
		needsContainerMerge := false
		var conts []map[string]interface{}
		if len(shipment.ContainersData) > 0 && string(shipment.ContainersData) != "[]" && string(shipment.ContainersData) != "null" {
			_ = json.Unmarshal(shipment.ContainersData, &conts)
		}
		if len(conts) == 0 {
			conts = append(conts, map[string]interface{}{})
		}

		if cNo, ok := updateData["container_number"]; ok {
			conts[0]["container_no"] = cNo
			delete(updateData, "container_number")
			needsContainerMerge = true
		}
		if sNo, ok := updateData["seal_no"]; ok {
			conts[0]["seal_no"] = sNo
			delete(updateData, "seal_no")
			needsContainerMerge = true
		}
		if cType, ok := updateData["container_type"]; ok {
			conts[0]["type"] = cType
			needsContainerMerge = true
		}
		if needsContainerMerge {
			if b, err := json.Marshal(conts); err == nil {
				updateData["containers_data"] = datatypes.JSON(b)
			}
		}
	}

	// 3.8 Handle relational LineItems if provided in updateData
	if lineItemsData, ok := updateData["line_items"]; ok {
		if b, err := json.Marshal(lineItemsData); err == nil {
			var updatedLines []models.ShipmentLineItem
			if err := json.Unmarshal(b, &updatedLines); err == nil {
				// Set foreign keys on every item
				for i := range updatedLines {
					updatedLines[i].ID = 0 // force INSERT not UPDATE
					updatedLines[i].ShipmentID = shipment.ID
					updatedLines[i].ProductID = productID
				}
				NormalizeShipmentLineItems(updatedLines)

				txErr := s.repo.GetDB().Transaction(func(tx *gorm.DB) error {
					res := tx.Where("shipment_id = ?", shipment.ID).Delete(&models.ShipmentLineItem{})
					if res.Error != nil {
						return res.Error
					}
					if len(updatedLines) > 0 {
						return tx.Create(&updatedLines).Error
					}
					return nil
				})
				if txErr != nil {
					return txErr
				}
			} else {
				return fmt.Errorf("failed to unmarshal line items: %w", err)
			}
		} else {
			return fmt.Errorf("failed to marshal line items: %w", err)
		}
		delete(updateData, "line_items")
	}

	// 3.9 Normalize & validate shipment traceability fields if updated
	_, hasMode := updateData["traceability_mode"]
	_, hasRef := updateData["traceability_ref"]
	_, hasMeta := updateData["traceability_meta"]
	if hasMode || hasRef || hasMeta {
		targetQty := shipment.ShipmentQty
		if sq, ok := updateData["shipment_qty"]; ok {
			switch v := sq.(type) {
			case float64:
				targetQty = v
			case int:
				targetQty = float64(v)
			}
		}
		targetMode := shipment.TraceabilityMode
		if m, ok := updateData["traceability_mode"].(string); ok {
			targetMode = m
		}
		targetRef := shipment.TraceabilityRef
		if r, ok := updateData["traceability_ref"].(string); ok {
			targetRef = r
		}
		targetMeta := shipment.TraceabilityMeta
		if mJSON, ok := updateData["traceability_meta"].(datatypes.JSON); ok {
			targetMeta = mJSON
		}

		normMode, normRef, normMeta, err := normalizeShipmentTraceabilityForSave(
			leadProduct, targetQty, targetMode, targetRef, targetMeta,
		)
		if err != nil {
			return err
		}
		updateData["traceability_mode"] = normMode
		updateData["traceability_ref"] = normRef
		updateData["traceability_meta"] = normMeta
	}

	// Whitelist valid shipments columns so extra UI keys (e.g. custom_tare_kg) never trigger SQL column errors
	allowedShipmentCols := map[string]bool{
		"shipment_qty": true, "transport_mode": true, "bl_number": true, "carrier_scac": true,
		"vessel_name": true, "vessel_imo": true, "vessel_mmsi": true, "voyage_number": true,
		"purchase_order_ref": true, "vgm_method": true, "notify_party_name": true, "notify_party_address": true,
		"also_notify_name": true, "also_notify_address": true, "bank_name": true, "is_hazardous": true,
		"un_number": true, "imdg_class": true, "packing_group": true, "dg_proper_shipping_name": true,
		"dg_emergency_contact": true, "port_of_loading": true, "port_of_discharge": true,
		"gross_weight": true, "net_weight": true, "weight_unit": true, "total_packages": true,
		"package_type": true, "shipping_marks": true, "traceability_mode": true, "traceability_ref": true,
		"traceability_meta": true, "cbm": true, "dimensions_cm": true,
		"container_type": true, "containers_data": true,
	}
	for k := range updateData {
		if !allowedShipmentCols[k] {
			delete(updateData, k)
		}
	}

	// Clear preloaded associations to prevent GORM from trying to re-save or duplicate them
	shipment.LineItems = nil
	shipment.Containers = nil
	shipment.Events = nil

	// 4. Update the Shipment
	prevShipVesselName := strings.TrimSpace(shipment.VesselName)
	prevShipVesselIMO := strings.TrimSpace(shipment.VesselImo)
	if len(updateData) > 0 {
		err = s.repo.GetDB().Model(shipment).Updates(updateData).Error
		if err != nil {
			return err
		}
	}

	// If vessel name or IMO changed on this shipment, re-screen deal vessels using exact IMO matching.
	newShipVesselName, _ := updateData["vessel_name"].(string)
	newShipVesselIMO, _ := updateData["vessel_imo"].(string)
	_, hasVName := updateData["vessel_name"]
	_, hasVIMO := updateData["vessel_imo"]
	if s.osClient != nil && leadProduct != nil &&
		((hasVName && strings.TrimSpace(newShipVesselName) != prevShipVesselName) ||
			(hasVIMO && strings.TrimSpace(newShipVesselIMO) != prevShipVesselIMO)) {
		go func(deal models.LeadProduct) {
			db := s.repo.GetDB()
			vesselName, exactIMO := ResolveDealVesselIMOAndName(db, s.osClient, deal)
			if vesselName == "" && exactIMO == "" {
				return
			}
			if result, err := ScreenEntityLocalOnlyWithIDs(s.osClient, vesselName, "VESSEL", deal.DestinationCountry, exactIMO, ""); err == nil {
				var lead models.Lead
				if err := db.First(&lead, deal.LeadID).Error; err == nil {
					SaveScreeningResult(db, result, &deal.ID, nil, &lead.UserID, "MANUAL")
					_ = RecalculateOverallComplianceStatus(db, deal.ID)
				}
			}
		}(*leadProduct)
	}

	// 5. Sync route & package fields back to LeadProduct when this is the sole active shipment
	s.syncRouteFromShipmentToDeal(leadProduct, updateData)

	// Re-evaluate behavioral red flags (e.g., RF004 ITU MMSI vessel flag check) immediately
	if db := s.repo.GetDB(); db != nil && leadProduct != nil {
		var refreshed models.LeadProduct
		if err := db.First(&refreshed, productID).Error; err == nil {
			var lead models.Lead
			_ = db.First(&lead, refreshed.LeadID).Error
			flags := DetectRedFlags(db, refreshed, lead)
			_ = SaveRedFlags(db, productID, flags)
		}
	}

	s.healthService.RecalculateHealth(productID)
	return nil
}

// normalizeShipmentTraceabilityForSave validates and normalizes shipment batch/tag/serial ranges
// in one shared path for both CreateDealShipment and UpdateDealShipment.
func normalizeShipmentTraceabilityForSave(
	leadProduct *models.LeadProduct,
	shipmentQty float64,
	rawMode string,
	rawRef string,
	rawMeta datatypes.JSON,
) (string, string, datatypes.JSON, error) {
	mode := strings.ToUpper(strings.TrimSpace(rawMode))
	ref := strings.TrimSpace(rawRef)

	var meta cargo.TraceabilityMeta
	if len(rawMeta) > 0 && string(rawMeta) != "null" {
		_ = json.Unmarshal(rawMeta, &meta)
	}

	if mode == "" {
		if ref != "" {
			mode = cargo.TraceModeRange
		} else if meta.AnnexAttached {
			mode = cargo.TraceModeManifest
		} else {
			mode = cargo.TraceModeNone
		}
	}

	switch mode {
	case cargo.TraceModeRange:
		if ref == "" {
			meta.Count = 0
			meta.FirstID = ""
			meta.LastID = ""
			meta.NormalizedRef = ""
			meta.ParityStatus = "UNSPECIFIED"
			if !meta.AnnexAttached {
				mode = cargo.TraceModeNone
			}
		} else {
			parsed, err := cargo.ParseAndMergeRanges(ref)
			if err != nil {
				return "", "", nil, err
			}
			parsed.AnnexAttached = meta.AnnexAttached
			parsed.ManifestDocID = meta.ManifestDocID
			parsed.ManifestDocName = meta.ManifestDocName
			parsed.ManifestSlot = meta.ManifestSlot
			if shipmentQty > 0 && parsed.Count > 0 {
				expected := int64(shipmentQty + 0.5)
				if parsed.Count == expected {
					parsed.ParityStatus = "MATCHED"
				} else {
					parsed.ParityStatus = "MISMATCH"
				}
			} else {
				parsed.ParityStatus = "UNSPECIFIED"
			}
			meta = parsed
			if parsed.NormalizedRef != "" {
				ref = parsed.NormalizedRef
			}
		}
	case cargo.TraceModeSingle:
		if ref == "" {
			mode = cargo.TraceModeNone
			meta.Count = 0
			meta.ParityStatus = "UNSPECIFIED"
		} else {
			meta.Count = 1
			meta.FirstID = ref
			meta.LastID = ref
			meta.NormalizedRef = ref
			meta.OverlapMerged = false
			meta.DuplicateCount = 0
			if shipmentQty > 0 && int64(shipmentQty+0.5) == 1 {
				meta.ParityStatus = "MATCHED"
			} else if shipmentQty > 1 {
				meta.ParityStatus = "MISMATCH"
			} else {
				meta.ParityStatus = "UNSPECIFIED"
			}
		}
	case cargo.TraceModeManifest:
		if ref == "" && !meta.AnnexAttached && meta.ManifestDocID == 0 {
			meta.ParityStatus = "UNSPECIFIED"
		}
	default:
		mode = cargo.TraceModeNone
		ref = ""
		meta.Count = 0
		meta.FirstID = ""
		meta.LastID = ""
		meta.NormalizedRef = ""
		meta.OverlapMerged = false
		meta.DuplicateCount = 0
		meta.ParityStatus = "UNSPECIFIED"
	}

	metaBytes, _ := json.Marshal(meta)
	_ = leadProduct
	return mode, ref, datatypes.JSON(metaBytes), nil
}

// syncDealEditsToShipmentsAndLead keeps child shipments, line items, and single-deal lead country aligned when Deal fields change.
func (s *ProductService) syncDealEditsToShipmentsAndLead(
	product *models.LeadProduct,
	prevProductName, prevHsCode, prevPackagingType string,
	prevEstimatedQty, prevGrossWeight, prevNetWeight float64,
	prevWeightUnit, prevDestPort, prevLoadPort, prevDestCountry string,
) {
	if product == nil || s.repo == nil || s.repo.GetDB() == nil {
		return
	}
	db := s.repo.GetDB()

	var shipments []models.Shipment
	if err := db.Where("product_id = ?", product.ID).Find(&shipments).Error; err == nil && len(shipments) > 0 {
		single := len(shipments) == 1
		for _, shp := range shipments {
			updates := make(map[string]interface{})

			// Route ports
			if product.DestinationPort != prevDestPort {
				curPod := strings.TrimSpace(shp.PortOfDischarge)
				if single || curPod == "" || strings.EqualFold(curPod, strings.TrimSpace(prevDestPort)) {
					if curPod != strings.TrimSpace(product.DestinationPort) {
						updates["port_of_discharge"] = product.DestinationPort
					}
				}
			}
			if product.LoadingPort != prevLoadPort {
				curPol := strings.TrimSpace(shp.PortOfLoading)
				if single || curPol == "" || strings.EqualFold(curPol, strings.TrimSpace(prevLoadPort)) {
					if curPol != strings.TrimSpace(product.LoadingPort) {
						updates["port_of_loading"] = product.LoadingPort
					}
				}
			}

			// Packaging Type -> Shipment Package Type
			if product.PackagingType != prevPackagingType && product.PackagingType != "" {
				curPkg := strings.TrimSpace(shp.PackageType)
				if (single && (curPkg == "" || strings.EqualFold(curPkg, strings.TrimSpace(prevPackagingType)))) ||
					(prevPackagingType != "" && strings.EqualFold(curPkg, strings.TrimSpace(prevPackagingType))) {
					if curPkg != strings.TrimSpace(product.PackagingType) {
						updates["package_type"] = product.PackagingType
					}
				}
			}

			// Single-shipment weight unit, qty & weights when matching prior unsplit deal values
			if single {
				if product.WeightUnit != "" && product.WeightUnit != prevWeightUnit {
					if shp.WeightUnit == "" || strings.EqualFold(shp.WeightUnit, prevWeightUnit) {
						updates["weight_unit"] = product.WeightUnit
					}
				}
				if product.EstimatedQty != prevEstimatedQty && (shp.ShipmentQty == prevEstimatedQty) {
					updates["shipment_qty"] = product.EstimatedQty
				}
				if product.GrossWeight != prevGrossWeight && (shp.GrossWeight == prevGrossWeight) {
					updates["gross_weight"] = product.GrossWeight
				}
				if product.NetWeight != prevNetWeight && (shp.NetWeight == prevNetWeight) {
					updates["net_weight"] = product.NetWeight
				}
			}

			if len(updates) > 0 {
				_ = db.Model(&models.Shipment{}).Where("id = ?", shp.ID).Updates(updates).Error
			}
		}
	}

	// Sync matching ShipmentLineItems when product_name, hs_code, or packaging_type changed
	if product.ProductName != prevProductName && product.ProductName != "" {
		_ = db.Model(&models.ShipmentLineItem{}).
			Where("product_id = ? AND (description = ? OR description = '')", product.ID, prevProductName).
			Update("description", product.ProductName).Error
	}
	if product.HsCode != prevHsCode {
		_ = db.Model(&models.ShipmentLineItem{}).
			Where("product_id = ? AND (hs_code = ? OR hs_code = '')", product.ID, prevHsCode).
			Update("hs_code", product.HsCode).Error
	}
	if product.PackagingType != prevPackagingType && product.PackagingType != "" && prevPackagingType != "" {
		_ = db.Model(&models.ShipmentLineItem{}).
			Where("product_id = ? AND package_type = ?", product.ID, prevPackagingType).
			Update("package_type", product.PackagingType).Error
	}

	if product.DestinationCountry != "" {
		var lead models.Lead
		if err := db.First(&lead, product.LeadID).Error; err == nil {
			var dealCount int64
			db.Model(&models.LeadProduct{}).Where("lead_id = ?", product.LeadID).Count(&dealCount)
			curLeadCountry := strings.TrimSpace(lead.BuyerCountry)
			if dealCount <= 1 || curLeadCountry == "" || strings.EqualFold(curLeadCountry, strings.TrimSpace(prevDestCountry)) {
				if curLeadCountry != strings.TrimSpace(product.DestinationCountry) {
					_ = db.Model(&models.Lead{}).Where("id = ?", lead.ID).Update("buyer_country", product.DestinationCountry).Error
				}
			}
		}
	}
}

// syncRouteFromShipmentToDeal mirrors route and package edits made on a single shipment back to the parent LeadProduct.
func (s *ProductService) syncRouteFromShipmentToDeal(leadProduct *models.LeadProduct, updateData map[string]interface{}) {
	if leadProduct == nil || s.repo == nil || s.repo.GetDB() == nil {
		return
	}
	db := s.repo.GetDB()

	var shipCount int64
	db.Model(&models.Shipment{}).Where("product_id = ?", leadProduct.ID).Count(&shipCount)

	dealUpdates := make(map[string]interface{})
	if pod, ok := updateData["port_of_discharge"].(string); ok {
		pod = strings.TrimSpace(pod)
		if pod != "" && (shipCount <= 1 || strings.TrimSpace(leadProduct.DestinationPort) == "") && strings.TrimSpace(leadProduct.DestinationPort) != pod {
			dealUpdates["destination_port"] = pod
		}
	}
	if pol, ok := updateData["port_of_loading"].(string); ok {
		pol = strings.TrimSpace(pol)
		if pol != "" && (shipCount <= 1 || strings.TrimSpace(leadProduct.LoadingPort) == "") && strings.TrimSpace(leadProduct.LoadingPort) != pol {
			dealUpdates["loading_port"] = pol
		}
	}
	if shipCount <= 1 {
		if pkgType, ok := updateData["package_type"].(string); ok {
			pkgType = strings.TrimSpace(pkgType)
			if pkgType != "" {
				if strings.TrimSpace(leadProduct.PackageType) != pkgType {
					dealUpdates["package_type"] = pkgType
				}
				if strings.TrimSpace(leadProduct.PackagingType) != pkgType {
					dealUpdates["packaging_type"] = pkgType
				}
			}
		}
		if wtUnit, ok := updateData["weight_unit"].(string); ok && strings.TrimSpace(wtUnit) != "" {
			dealUpdates["weight_unit"] = strings.TrimSpace(wtUnit)
		}
	}
	if len(dealUpdates) > 0 {
		_ = db.Model(&models.LeadProduct{}).Where("id = ?", leadProduct.ID).Updates(dealUpdates).Error
	}
}

// DeleteDealShipment deletes a child shipment
func (s *ProductService) DeleteDealShipment(firmID uint, productID uint, shipmentID uint) error {
	shipment, err := s.shipmentRepo.GetShipmentByID(shipmentID, firmID)
	if err != nil || shipment.ProductID == nil || *shipment.ProductID != productID {
		return errors.New("shipment not found or unauthorized")
	}

	err = s.shipmentRepo.DeleteShipment(shipmentID, firmID)
	if err == nil {
		s.healthService.RecalculateHealth(productID)
	}
	return err
}

// triggerJITScrape silently checks if we have rules for this lane, and if not, scrapes them
func (s *ProductService) triggerJITScrape(hsCode, destinationCountry string) {
	if s.scraper == nil || len(hsCode) < 2 || destinationCountry == "" {
		return
	}
	chapter := hsCode[:2]

	// Check if archetype already exists
	var archetype models.ProductArchetype
	err := s.repo.GetDB().Where("hs_code_prefix = ? AND destination_country = ?", chapter, destinationCountry).First(&archetype).Error

	if err != nil {
		// Cache Miss! Trigger background worker
		fmt.Printf("[JIT Scraper] Missing compliance rules for %s to %s. Launching background worker...\n", chapter, destinationCountry)
		go func(c, ch string) {
			changed, scrapeErr := s.scraper.ProcessCountryChapter(c, ch)
			if scrapeErr != nil {
				fmt.Printf("[JIT Scraper] Failed for %s-%s: %v\n", c, ch, scrapeErr)
			} else if changed {
				fmt.Printf("[JIT Scraper] Successfully extracted and stored rules for %s-%s!\n", c, ch)
			}
		}(destinationCountry, chapter)
	}
}

// UpdateProductStage updates just the pipeline stage of a product interest and logs history.
func (s *ProductService) UpdateProductStage(id uint, stage int) error {
	return s.UpdateProductStageWithActor(id, stage, ledger.ActorContext{SourceEngine: ledger.SourceStageEngine})
}

// UpdateProductStageWithActor updates the pipeline stage and attributes the immutable ledger event to the real actor.
func (s *ProductService) UpdateProductStageWithActor(id uint, stage int, actor ledger.ActorContext) error {
	product, err := s.repo.FindProductByID(id)
	if err != nil {
		return err
	}
	prevStage := product.PipelineStage
	product.PipelineStage = stage
	product.Shipments = nil
	product.Documents = nil
	product.Activities = nil
	product.StageHistory = nil
	product.LcComplianceRecord = nil

	if err := s.repo.GetDB().Transaction(func(tx *gorm.DB) error {
		txRepo := repository.NewLeadRepository(tx)
		if err := txRepo.UpdateProduct(product); err != nil {
			return err
		}
		if stage >= 8 || (stage >= 7 && product.PaymentReceivedAt != nil && product.ExportDeclarationFiled) {
			LockClosingFXSnapshot(tx, id, 0, nil)
		}
		if err := txRepo.CreateStageHistory(&models.ProductStageHistory{ProductID: id, StageID: stage}); err != nil {
			return err
		}
		if prevStage != stage {
			diffBytes, _ := json.Marshal([]models.FieldDiff{{
				Field: "pipeline_stage",
				Label: "Pipeline Stage",
				Old:   fmt.Sprintf("Stage %d", prevStage),
				New:   fmt.Sprintf("Stage %d", stage),
			}})
			resolvedActor := actor
			if resolvedActor.Name == "" {
				resolvedActor = ledger.ResolveActorFromDB(tx, actor.UserID, actor.FirmID, actor.Role, ledger.SourceStageEngine, actor.ClientIP)
			} else if resolvedActor.SourceEngine == "" {
				resolvedActor.SourceEngine = ledger.SourceStageEngine
			}
			_, err := NewDealLedgerService(tx).AppendEventTx(tx, AppendLedgerEventInput{
				ProductID:    id,
				StageID:      stage,
				EventClass:   models.EventClassMilestone,
				Visibility:   models.VisibilityComplianceLocked,
				Platform:     "System Audit",
				ActivityType: "Milestone",
				Direction:    "INTERNAL",
				Outcome:      "CONFIRMED",
				Summary:      fmt.Sprintf("Deal progressed from Stage %d to Stage %d", prevStage, stage),
				DiffJSON:     string(diffBytes),
				Actor:        resolvedActor,
			})
			if err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}

	// Archive historical tracks to R2 if the deal is marked as Complete (Stage 9)
	if stage == 9 {
		shipment, err := s.shipmentRepo.GetShipmentByProductID(id)
		if err == nil && shipment != nil && shipment.BlNumber != "" {
			// Run in goroutine so it doesn't block the request
			go s.aisStream.ArchiveTrack(shipment.ID, shipment.BlNumber)
		}
	}

	return s.healthService.RecalculateHealth(id)
}

// UpdatePaymentMethod updates the payment_method for a deal.
func (s *ProductService) UpdatePaymentMethod(id uint, method string) error {
	return s.UpdatePaymentMethodWithActor(id, method, ledger.ActorContext{SourceEngine: ledger.SourceProductEngine})
}

// UpdatePaymentMethodWithActor updates the payment_method and attributes the ledger revision to the real actor.
func (s *ProductService) UpdatePaymentMethodWithActor(id uint, method string, actor ledger.ActorContext) error {
	product, err := s.repo.FindProductByID(id)
	if err != nil {
		return err
	}
	prevMethod := product.PaymentMethod
	product.PaymentMethod = method
	product.Shipments = nil
	product.Documents = nil
	product.Activities = nil
	product.StageHistory = nil
	product.LcComplianceRecord = nil

	if err := s.repo.GetDB().Transaction(func(tx *gorm.DB) error {
		if err := repository.NewLeadRepository(tx).UpdateProduct(product); err != nil {
			return err
		}
		if prevMethod != method {
			diffBytes, _ := json.Marshal([]models.FieldDiff{{
				Field: "payment_method",
				Label: "Payment Method",
				Old:   prevMethod,
				New:   method,
			}})
			resolvedActor := actor
			if resolvedActor.Name == "" {
				resolvedActor = ledger.ResolveActorFromDB(tx, actor.UserID, actor.FirmID, actor.Role, ledger.SourceProductEngine, actor.ClientIP)
			} else if resolvedActor.SourceEngine == "" {
				resolvedActor.SourceEngine = ledger.SourceProductEngine
			}
			_, err := NewDealLedgerService(tx).AppendEventTx(tx, AppendLedgerEventInput{
				ProductID:    id,
				StageID:      product.PipelineStage,
				EventClass:   models.EventClassSystemDiff,
				Visibility:   models.VisibilityComplianceLocked,
				Platform:     "System Audit",
				ActivityType: "Terms Revision",
				Direction:    "INTERNAL",
				Outcome:      "INFO",
				Summary:      fmt.Sprintf("Payment method updated from %q to %q", prevMethod, method),
				DiffJSON:     string(diffBytes),
				Actor:        resolvedActor,
			})
			return err
		}
		return nil
	}); err != nil {
		return err
	}
	return s.healthService.RecalculateHealth(id)
}

// UpdateProductRFQ updates the RFQ inquiry details (quantity, quality, duration).
func (s *ProductService) UpdateProductRFQ(id uint, quantity, quality, duration string) error {
	product, err := s.repo.FindProductByID(id)
	if err != nil {
		return err
	}
	product.RfqQuantity = quantity
	product.RfqQuality = quality
	product.RfqDuration = duration
	if duration != "" {
		product.ValidityPeriod = duration
	}
	if err := s.repo.UpdateProduct(product); err != nil {
		return err
	}
	return s.healthService.RecalculateHealth(id)
}

// GetProductComplianceRules fetches the AI compliance rules for a product.
func (s *ProductService) GetProductComplianceRules(productID uint) (map[string]interface{}, error) {
	product, err := s.repo.FindProductByID(productID)
	if err != nil {
		return nil, fmt.Errorf("product not found: %w", err)
	}

	// Fetch Archetype for required docs
	var archetype models.ProductArchetype
	var requiredDocs []string
	if product.HsCode != "" {
		// Use a local DB fetch similar to RuleEngineService (we just fetch the most specific one)
		lengths := []int{}
		for i := len(product.HsCode); i >= 2; i -= 2 {
			lengths = append(lengths, i)
		}

		for _, l := range lengths {
			prefix := product.HsCode[:l]
			if err := s.repo.GetDB().Where("hs_code_prefix = ? AND (destination_country = ? OR destination_country = '')", prefix, product.DestinationCountry).Order("destination_country DESC").First(&archetype).Error; err == nil {
				json.Unmarshal(archetype.RequiredDocuments, &requiredDocs)
				break
			}
		}
	}

	// Fetch Baseline for mandatory banking forms
	var baseline models.CountryBaseline
	var mandatoryForms []string
	if product.DestinationCountry != "" {
		if err := s.repo.GetDB().Where("country_code = ?", product.DestinationCountry).First(&baseline).Error; err == nil {
			json.Unmarshal(baseline.MandatoryBankingForms, &mandatoryForms)
		}
	}

	return map[string]interface{}{
		"required_documents":      requiredDocs,
		"mandatory_banking_forms": mandatoryForms,
	}, nil
}

// CopyShipmentDetails copies shipment fields from one product to another.
func (s *ProductService) CopyShipmentDetails(firmID, sourceProductID, targetProductID uint) error {
	source, err := s.repo.FindProductByID(sourceProductID)
	if err != nil {
		return fmt.Errorf("source product not found: %w", err)
	}

	target, err := s.repo.FindProductByID(targetProductID)
	if err != nil {
		return fmt.Errorf("target product not found: %w", err)
	}

	// Verify both products belong to the firm
	sourceLead, err := s.repo.FindByID(firmID, source.LeadID)
	if err != nil || sourceLead.FirmID != firmID {
		return errors.New("unauthorized source product")
	}

	targetLead, err := s.repo.FindByID(firmID, target.LeadID)
	if err != nil || targetLead.FirmID != firmID {
		return errors.New("unauthorized target product")
	}

	// Copy shipment fields
	target.VesselName = source.VesselName
	target.VoyageNumber = source.VoyageNumber
	target.ContainerNumber = source.ContainerNumber
	target.ContainerType = source.ContainerType
	target.BlAwbNumber = source.BlAwbNumber
	target.NotifyPartyName = source.NotifyPartyName
	target.NotifyPartyAddress = source.NotifyPartyAddress
	target.AlsoNotifyName = source.AlsoNotifyName
	target.AlsoNotifyAddress = source.AlsoNotifyAddress
	target.GrossWeight = source.GrossWeight
	target.NetWeight = source.NetWeight
	target.WeightUnit = source.WeightUnit
	target.TotalPackages = source.TotalPackages
	target.PackageType = source.PackageType
	target.ShippingMarks = source.ShippingMarks
	target.Cbm = source.Cbm

	if err := s.repo.UpdateProduct(target); err != nil {
		return fmt.Errorf("failed to update target product: %w", err)
	}

	s.healthService.RecalculateHealth(targetProductID)
	return nil
}

// GetLeadProductID returns the LeadID for a product.
func (s *ProductService) GetLeadProductID(productID uint) (uint, error) {
	p, err := s.repo.FindProductByID(productID)
	if err != nil {
		return 0, err
	}
	return p.LeadID, nil
}

// AddProductActivity logs a hash-chained communication update for a product.
func (s *ProductService) AddProductActivity(productID uint, platform, summary string, remarks string, stage int, occurredAt *time.Time) (*models.DealActivity, error) {
	if strings.TrimSpace(summary) == "" {
		return nil, errors.New("activity summary is required")
	}

	return NewDealLedgerService(s.repo.GetDB()).AppendEvent(AppendLedgerEventInput{
		ProductID:    productID,
		StageID:      stage,
		EventClass:   models.EventClassTradeComms,
		Visibility:   models.VisibilityTradeRecord,
		Platform:     platform,
		ActivityType: "Interaction",
		Direction:    "OUTBOUND",
		Outcome:      "INFO",
		Summary:      summary,
		Remarks:      remarks,
		OccurredAt:   occurredAt,
		Actor:        ledger.ResolveActorFromDB(s.repo.GetDB(), 0, 0, "user", ledger.SourceUserUI, ""),
	})
}

// DeleteProductActivity enforces ledger immutability rules when deleting an activity by ID.
func (s *ProductService) DeleteProductActivity(id uint) error {
	var activity models.DealActivity
	if err := s.repo.GetDB().First(&activity, id).Error; err != nil {
		return err
	}
	if models.IsImmutableClass(activity.EventClass) {
		return ledger.ErrImmutableEntry
	}
	var lead models.Lead
	var product models.LeadProduct
	if err := s.repo.GetDB().First(&product, activity.ProductID).Error; err != nil {
		return err
	}
	_ = s.repo.GetDB().First(&lead, product.LeadID).Error
	actor := ledger.ResolveActorFromDB(s.repo.GetDB(), 0, lead.FirmID, "firm_owner", ledger.SourceUserUI, "")
	_, err := NewDealLedgerService(s.repo.GetDB()).RetractCommsEntry(id, lead.FirmID, actor.Role, "Retracted via activity log", actor)
	return err
}

// GetDealCosts wrapper for repo method
func (s *ProductService) GetDealCosts(productID uint) (*models.DealCosts, error) {
	return s.repo.GetDealCosts(productID)
}

// UpsertDealCosts wrapper for repo method updating health afterwards
func (s *ProductService) UpsertDealCosts(costs *models.DealCosts) error {
	err := s.repo.UpsertDealCosts(costs)
	if err == nil {
		s.healthService.RecalculateHealth(costs.ProductID)
	}
	return err
}

// DuplicateProduct clones an existing product and resets specific workflow fields.
func (s *ProductService) DuplicateProduct(firmID uint, productID uint, targetLeadID uint) (*models.LeadProduct, error) {
	product, err := s.repo.FindProductByID(productID)
	if err != nil {
		return nil, fmt.Errorf("failed to find original product: %w", err)
	}

	// Double check the original product belongs to the firm
	lead, err := s.repo.FindByID(firmID, product.LeadID)
	if err != nil || lead.FirmID != firmID {
		return nil, errors.New("unauthorized to duplicate this deal")
	}

	// Double check the target lead belongs to the firm
	_, err = s.repo.FindByID(firmID, targetLeadID)
	if err != nil {
		return nil, errors.New("unauthorized target lead")
	}

	cloned := &models.LeadProduct{
		LeadID:                   targetLeadID,
		ProductName:              product.ProductName,
		Category:                 product.Category,
		SubCategory:              product.SubCategory,
		Incoterm:                 product.Incoterm,
		LoadingPort:              product.LoadingPort,
		DestinationPort:          product.DestinationPort,
		TargetPrice:              product.TargetPrice,
		TargetCurrency:           product.TargetCurrency,
		EstimatedQty:             product.EstimatedQty,
		EstimatedQtyUnit:         product.EstimatedQtyUnit,
		Specifications:           product.Specifications,
		HsCode:                   product.HsCode,
		PackagingType:            product.PackagingType,
		OriginCountry:            product.OriginCountry,
		DestinationCountry:       product.DestinationCountry,
		ValidityPeriod:           product.ValidityPeriod,
		PaymentMethod:            product.PaymentMethod,
		PipelineStage:            1,
		PaymentReceivedAt:        nil,
		ExportDeclarationFiled:   false,
		ExportDeclarationFiledAt: nil,
		ClosingFxCurrency:        "",
		ClosingFxRate:            nil,
		ClosingFxLockedAt:        nil,
		HealthScore:              0,
		CreatedAt:                time.Now(),
	}

	// CreateProduct will set the correct max DealNumber + 1
	if err := s.repo.CreateProduct(cloned); err != nil {
		return nil, fmt.Errorf("failed to duplicate deal: %w", err)
	}

	return cloned, nil
}

// ExportDealDiary gathers deal activity data and renders a PDF diary.
func (s *ProductService) ExportDealDiary(productID uint) ([]byte, string, error) {
	product, err := s.repo.FindProductByID(productID)
	if err != nil {
		return nil, "", fmt.Errorf("failed to find product: %w", err)
	}

	lead, err := s.repo.FindByID(0, product.LeadID) // firmID 0 because FindProductByID already checked if it exists? Actually, we should probably verify.
	if err != nil {
		return nil, "", fmt.Errorf("failed to find lead: %w", err)
	}

	firm, err := s.firmRepo.FindByID(lead.FirmID)
	if err != nil {
		return nil, "", fmt.Errorf("failed to find firm profile: %w", err)
	}

	pdfBytes, err := RenderDealDiaryPDF(product, lead, firm)
	if err != nil {
		return nil, "", fmt.Errorf("failed to render PDF: %w", err)
	}

	fileName := fmt.Sprintf("Revoxim_DealDiary_%s_%s.pdf",
		strings.ReplaceAll(product.ProductName, " ", "_"),
		time.Now().Format("2006-01-02"))

	return pdfBytes, fileName, nil
}

// UpdateProductNotes updates the internal notes for a deal.
func (s *ProductService) UpdateProductNotes(firmID uint, productID uint, notes string) error {
	product, err := s.repo.FindProductByID(productID)
	if err != nil {
		return err
	}

	lead, err := s.repo.FindByID(firmID, product.LeadID)
	if err != nil || lead.FirmID != firmID {
		return errors.New("unauthorized to update this deal's notes")
	}

	return s.repo.GetDB().Model(&models.LeadProduct{}).Where("id = ?", productID).Update("deal_notes", notes).Error
}
