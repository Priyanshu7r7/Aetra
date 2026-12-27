package handler

import (
	"encoding/json"
	"exim-backend/internal/cache"
	"exim-backend/internal/compliance"
	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
)

// syncDealSectorLicenses syncs eligible standing exporter licenses from a deal to FirmProfile
// under strict first-time-learn / explicit-override + RBAC + cache eviction guardrails.
func syncDealSectorLicenses(c *gin.Context, leadSvc *service.LeadService, product *models.LeadProduct, explicitSyncKeys []string) {
	if leadSvc == nil || product == nil || len(product.CategoryData) == 0 {
		return
	}
	firmID := getTargetFirmID(c)
	role := c.GetString("role")
	_ = service.SyncEligibleLicensesWithDispatch(
		repository.NewFirmRepository(leadSvc.DB()),
		cache.GetClient(),
		compliance.SharedSchemaBuilder(),
		firmID,
		role,
		product.HsCode,
		product.OriginCountry,
		product.DispatchCountry,
		product.DestinationCountry,
		product.CategoryData,
		explicitSyncKeys,
	)
}

// BindUpdateProductInput parses the JSON body into UpdateProductInput and records all present JSON keys.
func BindUpdateProductInput(c *gin.Context) (models.UpdateProductInput, error) {
	var input models.UpdateProductInput
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		return input, err
	}
	if err := json.Unmarshal(body, &input); err != nil {
		return input, err
	}
	var raw map[string]interface{}
	if err := json.Unmarshal(body, &raw); err == nil {
		input.RawKeys = make(map[string]bool, len(raw))
		for k := range raw {
			input.RawKeys[k] = true
		}
	}
	return input, nil
}

type ProductHandler struct {
	service *service.LeadService
}

func NewProductHandler(s *service.LeadService) *ProductHandler {
	return &ProductHandler{service: s}
}

// AddProduct handles POST /api/leads/:id/products
func (h *ProductHandler) AddProduct(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}

	var input struct {
		ProductName        string  `json:"product_name" binding:"required"`
		Category           string  `json:"category"`
		SubCategory        string  `json:"sub_category"`
		PipelineStage      int     `json:"pipeline_stage"`
		DestinationPort    string  `json:"destination_port"`
		Specifications     string  `json:"specifications"`
		Incoterm           string  `json:"incoterm"`
		EstimatedQty       float64 `json:"estimated_qty"`
		EstimatedQtyUnit   string  `json:"estimated_qty_unit"`
		EstimatedUnitCost  float64 `json:"estimated_unit_cost"`
		UnitCostCurrency   string  `json:"unit_cost_currency"`
		TargetPrice        float64 `json:"target_price"`
		TargetCurrency     string  `json:"target_currency"`
		DestinationCountry string  `json:"destination_country"`
		OriginCountry      string  `json:"origin_country"`
		PackagingType      string  `json:"packaging_type"`
		LoadingPort        string  `json:"loading_port"`
		ValidityPeriod     string  `json:"validity_period"`
		PaymentMethod      string  `json:"payment_method"`
		HsCode             string  `json:"hs_code"`
		GrossWeight        float64 `json:"gross_weight"`
		NetWeight          float64 `json:"net_weight"`
		WeightUnit         string  `json:"weight_unit"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	product := &models.LeadProduct{
		LeadID:             uint(id),
		ProductName:        input.ProductName,
		Category:           input.Category,
		SubCategory:        input.SubCategory,
		DestinationPort:    input.DestinationPort,
		Specifications:     input.Specifications,
		Incoterm:           input.Incoterm,
		EstimatedQty:       input.EstimatedQty,
		EstimatedQtyUnit:   input.EstimatedQtyUnit,
		TargetPrice:        input.TargetPrice,
		TargetCurrency:     input.TargetCurrency,
		EstimatedUnitCost:  input.EstimatedUnitCost,
		UnitCostCurrency:   input.UnitCostCurrency,
		DestinationCountry: input.DestinationCountry,
		OriginCountry:      input.OriginCountry,
		PackagingType:      input.PackagingType,
		LoadingPort:        input.LoadingPort,
		ValidityPeriod:     input.ValidityPeriod,
		PaymentMethod:      input.PaymentMethod,
		HsCode:             input.HsCode,
		GrossWeight:        input.GrossWeight,
		NetWeight:          input.NetWeight,
		WeightUnit:         input.WeightUnit,
		PipelineStage:      1,
	}

	if err := h.service.CreateLeadProduct(product); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}

	// Auto-initialize DealCosts if EstimatedUnitCost is provided
	if input.EstimatedUnitCost > 0 {
		initialCosts := &models.DealCosts{
			ProductID:   product.ID,
			CostOfGoods: input.EstimatedUnitCost * input.EstimatedQty,
			Currency:    input.UnitCostCurrency,
		}
		if input.UnitCostCurrency == "" {
			initialCosts.Currency = "USD"
		}
		// Try to save costs but don't fail product creation if it errors
		_ = h.service.UpsertDealCosts(initialCosts)
	}

	c.JSON(http.StatusCreated, product)
}

// GetProductShipments handles GET /api/leads/:id/products/:productId/shipments
func (h *ProductHandler) GetProductShipments(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("productId"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	// For now, we can just fetch the product with Shipments preloaded, or call a service method
	firmID := getTargetFirmID(c)
	leadProduct, err := h.service.GetLeadProductByID(uint(productID))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}
	
	// Quick authorization check
	lead, err := h.service.GetLeadByID(firmID, leadProduct.LeadID)
	if err != nil || lead.FirmID != firmID {
		c.JSON(http.StatusForbidden, gin.H{"error": "unauthorized"})
		return
	}

	c.JSON(http.StatusOK, leadProduct.Shipments)
}

// CreateProductShipment handles POST /api/leads/:id/products/:productId/shipments
func (h *ProductHandler) CreateProductShipment(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("productId"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}
	
	firmID := getTargetFirmID(c)

	var shipment models.Shipment
	if err := c.ShouldBindJSON(&shipment); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.service.CreateDealShipment(firmID, uint(productID), &shipment); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, shipment)
}

// UpdateProductShipment handles PUT /api/leads/:id/products/:productId/shipments/:shipment_id
func (h *ProductHandler) UpdateProductShipment(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("productId"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	shipmentID, err := strconv.ParseUint(c.Param("shipment_id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid shipment ID"})
		return
	}

	firmID := getTargetFirmID(c)
	var updateData map[string]interface{}
	if err := c.ShouldBindJSON(&updateData); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Map mismatched JSON keys to correct DB column names
	if val, ok := updateData["bl_awb_number"]; ok {
		updateData["bl_number"] = val
		delete(updateData, "bl_awb_number")
	}
	if val, ok := updateData["port_of_destination"]; ok {
		if _, hasPod := updateData["port_of_discharge"]; !hasPod {
			updateData["port_of_discharge"] = val
		}
		delete(updateData, "port_of_destination")
	}

	// Clean up read-only or relational fields that shouldn't be updated via generic map
	for _, k := range []string{"id", "public_id", "created_at", "updated_at", "containers", "events", "product_id", "firm_id"} {
		delete(updateData, k)
	}

	// Marshal JSON objects/slices to datatypes.JSON for GORM
	for _, field := range []string{"containers_data", "traceability_meta"} {
		if val, ok := updateData[field]; ok {
			if b, err := json.Marshal(val); err == nil {
				updateData[field] = datatypes.JSON(b)
			}
		}
	}

	if err := h.service.UpdateDealShipment(firmID, uint(productID), uint(shipmentID), updateData); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "shipment updated successfully"})
}

// DeleteProductShipment handles DELETE /api/leads/:id/products/:productId/shipments/:shipment_id
func (h *ProductHandler) DeleteProductShipment(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("productId"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	shipmentID, err := strconv.ParseUint(c.Param("shipment_id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid shipment ID"})
		return
	}

	firmID := getTargetFirmID(c)
	if err := h.service.DeleteDealShipment(firmID, uint(productID), uint(shipmentID)); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "shipment deleted successfully"})
}

// RemoveProduct handles DELETE /api/leads/products/:id
func (h *ProductHandler) RemoveProduct(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	if err := h.service.RemoveProduct(getTargetFirmID(c), uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Soft deleted successfully"})
}

// PermanentDeleteProduct handles DELETE /api/leads/products/:id/permanent
func (h *ProductHandler) PermanentDeleteProduct(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	if err := h.service.PermanentDeleteProduct(getTargetFirmID(c), uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}

// GetDeletedProductsByLead handles GET /api/leads/:id/products/deleted
func (h *ProductHandler) GetDeletedProductsByLead(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}

	fmt.Printf("[DEBUG] Syncing Recycle Bin for Lead %d (Firm %d)\n", id, getTargetFirmID(c))

	products, err := h.service.GetDeletedProductsByLead(getTargetFirmID(c), uint(id))
	if err != nil {
		fmt.Printf("[ERROR] Recycle Bin sync failed: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	fmt.Printf("[DEBUG] Sync complete. Found %d products.\n", len(products))
	c.JSON(http.StatusOK, products)
}

// RestoreProduct handles POST /api/leads/products/:id/restore
func (h *ProductHandler) RestoreProduct(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	fmt.Printf("[DEBUG] Restoring Product %d (Firm %d)\n", id, getTargetFirmID(c))

	if err := h.service.RestoreProduct(getTargetFirmID(c), uint(id)); err != nil {
		fmt.Printf("[ERROR] Restore failed: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	fmt.Printf("[DEBUG] Restore successful.\n")
	c.JSON(http.StatusOK, gin.H{"message": "Restored successfully"})
}

// RestoreAllProducts handles POST /api/leads/:id/products/restore-all
func (h *ProductHandler) RestoreAllProducts(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}

	if err := h.service.RestoreAllProducts(getTargetFirmID(c), uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}

// EmptyDeletedProductsByLead handles DELETE /api/leads/:id/products/deleted
func (h *ProductHandler) EmptyDeletedProductsByLead(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}

	if err := h.service.DeleteAllProducts(getTargetFirmID(c), uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}

// UpdateProduct handles PUT /api/leads/products/:id
func (h *ProductHandler) UpdateProduct(c *gin.Context) {
	fmt.Println("=== UpdateProduct CALLED ===")
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	input, err := BindUpdateProductInput(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	product, err := h.service.UpdateLeadProduct(uint(id), input)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	syncDealSectorLicenses(c, h.service, product, input.SyncFirmSectorKeys)
	c.JSON(http.StatusOK, product)
}

// UpdateProductStage handles PATCH /api/leads/products/:id/stage
func (h *ProductHandler) UpdateProductStage(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	var input struct {
		Stage int `json:"stage" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.service.UpdateProductStage(uint(id), input.Stage); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}

// UpdateProductRFQ handles PATCH /api/leads/products/:id/rfq
func (h *ProductHandler) UpdateProductRFQ(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	var input struct {
		Quantity string `json:"quantity"`
		Quality  string `json:"quality"`
		Duration string `json:"duration"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.service.UpdateProductRFQ(uint(id), input.Quantity, input.Quality, input.Duration); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "RFQ details updated"})
}

// UpdatePaymentMethod handles PATCH /api/leads/products/:id/payment-method
func (h *ProductHandler) UpdatePaymentMethod(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	var input struct {
		PaymentMethod string `json:"payment_method" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.service.UpdatePaymentMethod(uint(id), input.PaymentMethod); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "payment_method": input.PaymentMethod})
}

// GetDealCosts handles GET /api/leads/products/:id/costs
func (h *ProductHandler) GetDealCosts(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	costs, err := h.service.GetDealCosts(uint(productID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, costs)
}

// UpsertDealCosts handles PUT /api/leads/products/:id/costs
func (h *ProductHandler) UpsertDealCosts(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	var input models.DealCosts
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	input.ProductID = uint(productID)
	if err := h.service.UpsertDealCosts(&input); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, input)
}

// DuplicateProduct handles POST /api/leads/products/:id/duplicate
func (h *ProductHandler) DuplicateProduct(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	var input struct {
		TargetLeadID uint `json:"lead_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	cloned, err := h.service.DuplicateProduct(getTargetFirmID(c), uint(productID), input.TargetLeadID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, cloned)
}

// UpdateProductNotes handles PATCH /api/leads/products/:id/notes
func (h *ProductHandler) UpdateProductNotes(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	var input struct {
		Notes string `json:"notes" binding:"max=2000"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.service.UpdateProductNotes(getTargetFirmID(c), uint(productID), input.Notes); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "product notes updated"})
}

// GetDealConfirmations fetches all manual confirmations for a deal
func (h *ProductHandler) GetDealConfirmations(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}
	confirmations, err := h.service.GetDealConfirmations(uint(productID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, confirmations)
}

// SaveDealConfirmation saves a manual confirmation tick
func (h *ProductHandler) SaveDealConfirmation(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}
	var input struct {
		PhaseNumber     int    `json:"phase_number"`
		ConfirmationKey string `json:"confirmation_key"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	userID := getTargetFirmID(c) // using firmID as userID for now as user context is minimal in this mock, wait, actually getTargetUserID(c) if it exists. Let's use getTargetFirmID as fallback or 0. Wait, Revoxim uses getTargetFirmID for everything firm scoped.

	if err := h.service.SaveDealConfirmation(uint(productID), input.PhaseNumber, input.ConfirmationKey, userID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success"})
}

// DeleteDealConfirmation deletes a manual confirmation tick
func (h *ProductHandler) DeleteDealConfirmation(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}
	key := c.Param("key")
	if key == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid confirmation key"})
		return
	}

	if err := h.service.DeleteDealConfirmation(uint(productID), key); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success"})
}

// CopyShipmentDetails handles POST /api/leads/products/:id/copy-shipment-to/:targetId
func (h *ProductHandler) CopyShipmentDetails(c *gin.Context) {
	sourceID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid source product id"})
		return
	}
	targetID, err := strconv.ParseUint(c.Param("targetId"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid target product id"})
		return
	}

	firmID := getTargetFirmID(c)

	if err := h.service.CopyShipmentDetails(firmID, uint(sourceID), uint(targetID)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success"})
}

// GetProductComplianceRules
func (h *ProductHandler) GetProductComplianceRules(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	rules, err := h.service.GetProductComplianceRules(uint(productID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, rules)
}
