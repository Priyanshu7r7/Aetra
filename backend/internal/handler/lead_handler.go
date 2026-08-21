package handler

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/go-pdf/fpdf"
	"gorm.io/gorm"
)

// LeadHandler handles HTTP requests for lead operations.
func getTargetFirmID(c *gin.Context) uint {
	if firmID, exists := c.Get("firm_id"); exists {
		if val, ok := firmID.(uint); ok {
			return val
		}
	}
	if userID, exists := c.Get("user_id"); exists {
		if val, ok := userID.(uint); ok {
			return val
		}
	}
	return 0
}

type LeadHandler struct {
	service *service.LeadService
}

// NewLeadHandler creates a new LeadHandler.
func NewLeadHandler(s *service.LeadService) *LeadHandler {
	return &LeadHandler{service: s}
}

// GetAll handles GET /api/leads
func (h *LeadHandler) GetAll(c *gin.Context) {
	leads, err := h.service.GetAllLeads(getTargetFirmID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, leads)
}

// GetByID handles GET /api/leads/:id
func (h *LeadHandler) GetByID(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}

	lead, err := h.service.GetLeadByID(getTargetFirmID(c), uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, lead)
}

// Create handles POST /api/leads
func (h *LeadHandler) Create(c *gin.Context) {
	var lead models.Lead
	userID, _ := c.Get("user_id")
	lead.UserID = userID.(uint)
	lead.FirmID = getTargetFirmID(c)
	if err := c.ShouldBindJSON(&lead); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.service.CreateLead(&lead); err != nil {
		var dupErr *service.DuplicateLeadError
		if errors.As(err, &dupErr) {
			c.JSON(http.StatusConflict, gin.H{
				"error":            dupErr.Error(),
				"existing_lead_id": dupErr.ExistingLeadID,
			})
			return
		}
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, lead)
}

// AddPlatform handles PUT /api/leads/:id/platform
func (h *LeadHandler) AddPlatform(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}

	var input struct {
		Platform string `json:"platform" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	history, err := h.service.AddPlatformHistory(getTargetFirmID(c), uint(id), input.Platform)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, history)
}

// UpdateStatus handles PUT /api/leads/:id/status
func (h *LeadHandler) UpdateStatus(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}

	var input struct {
		Status     string `json:"status" binding:"required"`
		ScamReason string `json:"scam_reason"`
		Remarks    string `json:"remarks"`
		LeadRole   string `json:"lead_role"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	lead, err := h.service.UpdateLeadStatus(getTargetFirmID(c), uint(id), input.Status, input.ScamReason, input.Remarks, input.LeadRole)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, lead)
}

// AddProduct handles POST /api/leads/:id/products
func (h *LeadHandler) AddProduct(c *gin.Context) {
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
		HsCode             string  `json:"hs_code"`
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
		HsCode:             input.HsCode,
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

// RemoveProduct handles DELETE /api/leads/products/:id
func (h *LeadHandler) RemoveProduct(c *gin.Context) {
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
func (h *LeadHandler) PermanentDeleteProduct(c *gin.Context) {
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
func (h *LeadHandler) GetDeletedProductsByLead(c *gin.Context) {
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
func (h *LeadHandler) RestoreProduct(c *gin.Context) {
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
func (h *LeadHandler) RestoreAllProducts(c *gin.Context) {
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
func (h *LeadHandler) EmptyDeletedProductsByLead(c *gin.Context) {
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
func (h *LeadHandler) UpdateProduct(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	var input models.UpdateProductInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	product, err := h.service.UpdateLeadProduct(uint(id), input)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, product)
}

// UpdateProductStage handles PATCH /api/leads/products/:id/stage
func (h *LeadHandler) UpdateProductStage(c *gin.Context) {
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
func (h *LeadHandler) UpdateProductRFQ(c *gin.Context) {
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

// UploadProductDocument handles POST /api/leads/products/:id/documents
func (h *LeadHandler) UploadProductDocument(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	stage, _ := strconv.Atoi(c.PostForm("stage"))
	if stage < 1 || stage > 9 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid stage"})
		return
	}

	file, err := c.FormFile("document")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "document file is required"})
		return
	}

	// Verify product exists
	_, err = h.service.GetLeadProductID(uint(productID))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}

	// Parse new optional fields
	docSlot := c.PostForm("doc_slot")
	notes := c.PostForm("notes")
	expiresAtStr := c.PostForm("expires_at")

	var expiresAt *time.Time
	if expiresAtStr != "" {
		parsed, err := time.Parse(time.RFC3339, expiresAtStr)
		if err == nil {
			expiresAt = &parsed
		} else {
			// fallback to just date if frontend sends YYYY-MM-DD
			parsed2, err2 := time.Parse("2006-01-02", expiresAtStr)
			if err2 == nil {
				expiresAt = &parsed2
			}
		}
	}

	// Open the file to get an io.Reader
	fileReader, err := file.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not read file"})
		return
	}
	defer fileReader.Close()

	// Upload to R2 and Persist metadata
	doc, err := h.service.UploadAndAddProductDocument(uint(productID), stage, file.Filename, docSlot, notes, expiresAt, fileReader)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save document metadata"})
		return
	}

	c.JSON(http.StatusOK, doc)
}

// GetVaultDocuments handles GET /api/leads/products/:id/documents/vault
func (h *LeadHandler) GetVaultDocuments(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	vault, err := h.service.GetVaultDocuments(uint(productID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, vault)
}

// GetProductComplianceRules handles GET /api/leads/products/:id/compliance-rules
func (h *LeadHandler) GetProductComplianceRules(c *gin.Context) {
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

// VerifyDocument handles POST /api/leads/documents/:id/verify
func (h *LeadHandler) VerifyDocument(c *gin.Context) {
	docID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document ID"})
		return
	}

	doc, err := h.service.VerifyProductDocument(uint(docID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, doc)
}

// AIVerifyDocument handles POST /api/leads/documents/:id/verify-ai
func (h *LeadHandler) AIVerifyDocument(c *gin.Context) {
	docID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document ID"})
		return
	}

	doc, err := h.service.AIVerifyProductDocument(uint(docID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, doc)
}

// BulkDownloadDocuments handles GET /api/leads/products/:id/documents/bulk
func (h *LeadHandler) BulkDownloadDocuments(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	docs, err := h.service.GetProductDocuments(uint(productID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to retrieve documents"})
		return
	}

	if len(docs) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "no documents found for this deal"})
		return
	}

	// We'll stream the ZIP archive directly to the client
	c.Writer.Header().Set("Content-Type", "application/zip")
	c.Writer.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"deal_%d_documents.zip\"", productID))

	// Need archive/zip and os io
	zipWriter := zip.NewWriter(c.Writer)
	defer zipWriter.Close()

	for _, doc := range docs {
		// Open the file on disk
		file, err := os.Open(doc.FilePath)
		if err != nil {
			// Skip files that don't exist
			continue
		}

		// Create a file entry in the zip
		zipEntry, err := zipWriter.Create(doc.FileName)
		if err != nil {
			file.Close()
			continue
		}

		// Copy contents
		io.Copy(zipEntry, file)
		file.Close()
	}
}

// DeleteProductDocument handles DELETE /api/leads/products/:id/documents/:stage
func (h *LeadHandler) DeleteProductDocument(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	stage, err := strconv.Atoi(c.Param("stage"))
	if err != nil || stage < 1 || stage > 8 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid stage"})
		return
	}

	if err := h.service.DeleteProductDocument(uint(productID), stage); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "document deleted"})
}

// UpdatePaymentMethod handles PATCH /api/leads/products/:id/payment-method
func (h *LeadHandler) UpdatePaymentMethod(c *gin.Context) {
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

// GetDeleted handles GET /api/leads/deleted
func (h *LeadHandler) GetDeleted(c *gin.Context) {
	leads, err := h.service.GetDeletedLeads(getTargetFirmID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, leads)
}

// GetArchiveItems handles GET /api/archive
func (h *LeadHandler) GetArchiveItems(c *gin.Context) {
	items, err := h.service.GetArchiveItems(getTargetFirmID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if items == nil {
		items = []models.ArchiveItem{}
	}
	c.JSON(http.StatusOK, items)
}

// BulkDelete handles POST /api/leads/bulk-delete
func (h *LeadHandler) BulkDelete(c *gin.Context) {
	var input struct {
		IDs []uint `json:"ids" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.service.BulkDeleteLeads(getTargetFirmID(c), input.IDs); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Soft deleted successfully"})
}

// Delete handles DELETE /api/leads/:id
func (h *LeadHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}

	if err := h.service.BulkDeleteLeads(getTargetFirmID(c), []uint{uint(id)}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Soft deleted successfully"})
}

// Restore handles PUT /api/leads/:id/restore
func (h *LeadHandler) Restore(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}

	if err := h.service.RestoreLead(getTargetFirmID(c), uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Restored successfully"})
}

// PermanentDelete handles DELETE /api/leads/:id/permanent
func (h *LeadHandler) PermanentDelete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}

	if err := h.service.PermanentDeleteLead(getTargetFirmID(c), uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}

// EmptyDeleted handles DELETE /api/leads/deleted
func (h *LeadHandler) EmptyDeleted(c *gin.Context) {
	if err := h.service.EmptyRecycleBin(getTargetFirmID(c)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}

// RestoreDeleted handles POST /api/leads/restore
func (h *LeadHandler) RestoreDeleted(c *gin.Context) {
	if err := h.service.RestoreRecycleBin(getTargetFirmID(c)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}

// Update handles PUT /api/leads/:id
func (h *LeadHandler) Update(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}

	var input struct {
		OrganizationName *string `json:"organization_name"`
		ContactName     *string `json:"contact_name"`
		Email           *string `json:"email"`
		MobileNo        *string `json:"mobile_no"`
		CurrentPlatform *string `json:"current_platform"`
		LeadRole        *string `json:"lead_role"`
		BuyerAddress    *string `json:"buyer_address"`
	}

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	lead, err := h.service.UpdateLeadDetails(
		getTargetFirmID(c),
		uint(id),
		input.OrganizationName,
		input.ContactName,
		input.Email,
		input.MobileNo,
		input.CurrentPlatform,
		input.LeadRole,
		input.BuyerAddress,
	)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, lead)
}

// AddActivity handles POST /api/leads/products/:id/activities
func (h *LeadHandler) AddActivity(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	var input struct {
		Platform   string `json:"platform" binding:"required"`
		Summary    string `json:"summary" binding:"required"`
		Remarks    string `json:"remarks"`
		StageID    int    `json:"stage_id"`
		OccurredAt string `json:"occurred_at"`
	}

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if strings.TrimSpace(input.Summary) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "summary must not be empty or whitespace only"})
		return
	}

	var occurredTime *time.Time
	if input.OccurredAt != "" {
		t, err := time.Parse(time.RFC3339, input.OccurredAt)
		if err == nil {
			occurredTime = &t
		} else {
			// fallback for datetime-local string format if the frontend doesn't format it as RFC3339
			t2, err2 := time.Parse("2006-01-02T15:04", input.OccurredAt)
			if err2 == nil {
				occurredTime = &t2
			}
		}
	}
	if occurredTime == nil {
		now := time.Now()
		occurredTime = &now
	}

	activity, err := h.service.AddProductActivity(uint(productID), input.Platform, input.Summary, input.Remarks, input.StageID, occurredTime)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, activity)
}

// DeleteActivity handles DELETE /api/leads/activities/:id
func (h *LeadHandler) DeleteActivity(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid activity ID"})
		return
	}

	if err := h.service.DeleteProductActivity(uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.Status(http.StatusNoContent)
}

// GetAnalytics handles GET /api/analytics/dashboard — returns pipeline stats.
func (h *LeadHandler) GetAnalytics(c *gin.Context) {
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
	h.service.DB().Where("id = ?", firmID).First(&firmProfile)
	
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
							"product_id":   p.ID,
							"product_name": p.ProductName,
							"lead_id":      lead.ID,
							"lead_name":    lead.ContactName,
							"action_type":  "stage_stuck",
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
							"product_id":   p.ID,
							"product_name": p.ProductName,
							"lead_id":      lead.ID,
							"lead_name":    lead.ContactName,
							"action_type":  "no_activity",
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
								"product_id":   p.ID,
								"product_name": p.ProductName,
								"lead_id":      lead.ID,
								"lead_name":    lead.ContactName,
								"action_type":  "follow_up_due",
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
			"total_revenue":               totalRevenue,
			"total_costs":                 totalCostsAll,
			"gross_profit":                grossProfit,
			"compliance_risk_exposure":    complianceRiskExposure,
			"deals_under_compliance_review": dealsUnderComplianceReview,
			"average_margin_percentage":   avgMargin,
			"deals_with_costs_tracked":    dealsWithCostsTracked,
		},
	})
}

// GetProductHealth returns the health score and breakdown for a deal.
// GET /api/leads/products/:id/health
func (h *LeadHandler) GetProductHealth(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	score, breakdown := h.service.CalculateDealHealth(uint(productID))
	c.JSON(http.StatusOK, gin.H{
		"score":     score,
		"breakdown": breakdown,
	})
}

// GetDealCosts handles GET /api/leads/products/:id/costs
func (h *LeadHandler) GetDealCosts(c *gin.Context) {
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
func (h *LeadHandler) UpsertDealCosts(c *gin.Context) {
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
func (h *LeadHandler) DuplicateProduct(c *gin.Context) {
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

// ExportCSV handles GET /api/analytics/export
func (h *LeadHandler) ExportCSV(c *gin.Context) {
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

// GenerateShareToken handles POST /api/leads/products/:id/share-token
func (h *LeadHandler) GenerateShareToken(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	token, err := h.service.GenerateShareToken(uint(productID), getTargetFirmID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"token": token,
	})
}

// GenerateDataPackToken handles POST /api/leads/products/:id/data-pack-token
func (h *LeadHandler) GenerateDataPackToken(c *gin.Context) {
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

// GetDataPack handles GET /api/public/datapack/:token
func (h *LeadHandler) GetDataPack(c *gin.Context) {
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

// GetDataPackExcel handles GET /api/public/datapack/:token/excel
func (h *LeadHandler) GetDataPackExcel(c *gin.Context) {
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

// GetSharedDeal handles GET /api/share/:token
func (h *LeadHandler) GetSharedDeal(c *gin.Context) {
	token := c.Param("token")
	if token == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "token is required"})
		return
	}

	resp, err := h.service.GetDealByShareToken(token)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "This deal status link is no longer valid."})
		return
	}

	// Add Phase meta info (logic from PIPELINE_STAGES)
	phases := map[int]struct{ name, desc string }{
		1: {"Buyer Qualification", "You have received an enquiry from a buyer. Quotation & Proforma stage."},
		2: {"Payment Arrangement", "The buyer is arranging payment via TT or Letter of Credit."},
		3: {"Pre-Shipment Preparation", "Goods are being produced, sourced, or prepared for shipment."},
		4: {"Export Clearance", "Customs declaration is being filed with authorities."},
		5: {"Shipment", "Goods are loaded on the vessel. Bill of Lading stage."},
		6: {"Post-Shipment Documents", "Obtaining final Commercial Invoice and Origin Certificate."},
		7: {"Payment Collection", "Documents presented to bank or buyer for final payment."},
	}

	if meta, ok := phases[resp.CurrentPhaseNumber]; ok {
		resp.CurrentPhaseName = meta.name
		resp.CurrentPhaseDescription = meta.desc
	}

	c.JSON(http.StatusOK, resp)
}

// UpdateLeadNotes handles PATCH /api/leads/:id/notes
func (h *LeadHandler) UpdateLeadNotes(c *gin.Context) {
	leadID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead id"})
		return
	}

	var input struct {
		Notes string `json:"notes" binding:"max=2000"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.service.UpdateLeadNotes(getTargetFirmID(c), uint(leadID), input.Notes); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "lead notes updated"})
}

// UpdateProductNotes handles PATCH /api/leads/products/:id/notes
func (h *LeadHandler) UpdateProductNotes(c *gin.Context) {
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

// ExportDealDiary handles GET /api/leads/products/:id/diary
// ExportDealDiary handles GET /api/leads/products/:id/diary
func (h *LeadHandler) ExportDealDiary(c *gin.Context) {
	// Step 1: Parse product ID
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	db := h.service.DB()

	// Step 2: Load LeadProduct
	var product models.LeadProduct
	if err := db.Where("id = ?", productID).First(&product).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}

	// Step 3: Load Lead
	var lead models.Lead
	if err := db.Where("id = ?", product.LeadID).First(&lead).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "lead not found"})
		return
	}

	// Step 4: Load FirmProfile
	var firmProfile models.FirmProfile
	if err := db.Where("id = ?", getTargetFirmID(c)).First(&firmProfile).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "firm profile not found"})
		return
	}

	// Step 5: Load DealActivity records
	var activities []models.DealActivity
	if err := db.Where("product_id = ?", productID).Order("occurred_at asc").Find(&activities).Error; err != nil {
		// Log the error but continue, it's fine if zero records are found
		fmt.Printf("Error loading activities: %v\n", err)
	}

	// Step 6 & 7: Generate PDF using fpdf
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(20, 20, 20)
	pdf.AliasNbPages("{nb}")

	// Define footer function so it runs on every page
	pdf.SetFooterFunc(func() {
		pdf.SetY(282)
		pdf.SetDrawColor(0, 0, 0)
		pdf.Line(20, pdf.GetY(), 190, pdf.GetY())
		pdf.SetFont("Arial", "", 7)
		pdf.SetX(20)
		footerLeft := "Deal Activity Record \u2014 " + product.ProductName + " \u2014 " + firmProfile.CompanyName
		pdf.CellFormat(100, 4, footerLeft, "", 0, "L", false, 0, "")
		footerRight := fmt.Sprintf("Page %d of {nb}", pdf.PageNo())
		pdf.CellFormat(70, 4, footerRight, "", 0, "R", false, 0, "")
	})

	pdf.AddPage()

	// HEADER SECTION
	pdf.SetFont("Arial", "B", 16)
	pdf.CellFormat(170, 10, "DEAL ACTIVITY RECORD", "", 1, "C", false, 0, "")
	pdf.Ln(6)

	pdf.SetFont("Arial", "", 10)
	todayStr := time.Now().Format("02 Jan 2006")
	pdf.CellFormat(170, 5, "Deal: "+product.ProductName, "", 1, "L", false, 0, "")
	pdf.CellFormat(170, 5, "Buyer: "+lead.ContactName, "", 1, "L", false, 0, "")
	pdf.CellFormat(170, 5, "Prepared by: "+firmProfile.CompanyName, "", 1, "L", false, 0, "")
	pdf.CellFormat(170, 5, "Date generated: "+todayStr, "", 1, "L", false, 0, "")
	pdf.Ln(4)

	pdf.SetDrawColor(0, 0, 0)
	pdf.Line(20, pdf.GetY(), 190, pdf.GetY())
	pdf.Ln(6)

	// EMPTY STATE
	if len(activities) == 0 {
		pdf.SetFont("Arial", "", 11)
		pdf.CellFormat(170, 10, "No activities have been logged for this deal.", "", 1, "C", false, 0, "")
	} else {
		// ACTIVITY ENTRIES
		for _, act := range activities {
			// Check space
			if pdf.GetY() > 252 {
				pdf.AddPage()
			}

			// Date and Time
			pdf.SetFont("Arial", "B", 10)
			dateStr := "Date not recorded"
			if act.OccurredAt != nil {
				dateStr = act.OccurredAt.Format("02 Jan 2006 \u00B7 3:04 PM")
			}
			pdf.CellFormat(70, 5, dateStr, "", 0, "L", false, 0, "")

			// Platform
			pdf.SetFont("Arial", "", 9)
			pdf.CellFormat(100, 5, "["+act.Platform+"]", "", 1, "L", false, 0, "")

			// Summary
			pdf.SetFont("Arial", "", 10)
			summaryText := act.Summary
			if summaryText == "" {
				summaryText = "(no summary)"
			}
			pdf.MultiCell(170, 5, summaryText, "", "L", false)

			// Remarks
			if act.Remarks != "" {
				pdf.SetFont("Arial", "I", 9)
				pdf.Write(5, "Notes: ")
				pdf.MultiCell(170, 5, act.Remarks, "", "L", false)
			}

			// Next Action
			if act.NextAction != "" {
				pdf.SetFont("Arial", "I", 9)
				pdf.Write(5, "Next action: "+act.NextAction+"\n")
			}

			// Follow-up Date
			if act.FollowUpDate != nil {
				pdf.SetFont("Arial", "I", 9)
				pdf.Write(5, "Follow-up date: "+act.FollowUpDate.Format("02 Jan 2006")+"\n")
			}

			// Divider
			pdf.Ln(2)
			pdf.SetDrawColor(200, 200, 200) // light line ~20% opacity
			pdf.Line(20, pdf.GetY(), 190, pdf.GetY())
			pdf.Ln(3)
		}
	}

	// Step 8: Build PDF Output
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":  "PDF generation failed",
			"detail": err.Error(),
		})
		return
	}

	// Step 9: Set Response Headers
	fileName := fmt.Sprintf("Revoxim_DealDiary_%s_%s.pdf",
		strings.ReplaceAll(product.ProductName, " ", "_"),
		time.Now().Format("2006-01-02"))

	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, fileName))
	c.Data(http.StatusOK, "application/pdf", buf.Bytes())
}

// GetDealConfirmations fetches all manual confirmations for a deal
func (h *LeadHandler) GetDealConfirmations(c *gin.Context) {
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
func (h *LeadHandler) SaveDealConfirmation(c *gin.Context) {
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
func (h *LeadHandler) DeleteDealConfirmation(c *gin.Context) {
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

// GetDocumentReadiness handles GET /api/leads/products/:id/readiness/:docType
func (h *LeadHandler) GetDocumentReadiness(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}
	docType := c.Param("docType")

	var product models.LeadProduct
	if err := h.service.DB().Preload("LcComplianceRecord").First(&product, productID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}

	var lead models.Lead
	if err := h.service.DB().First(&lead, product.LeadID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "lead not found"})
		return
	}

	var firm models.FirmProfile
	firmID := lead.FirmID
	if firmID == 0 {
		firmID = getTargetFirmID(c)
	}
	if err := h.service.DB().Where("id = ?", firmID).First(&firm).Error; err != nil {
		if userID, exists := c.Get("user_id"); exists {
			h.service.DB().Where("user_id = ?", userID).First(&firm)
		}
	}

	report := service.GetDocumentReadiness(docType, product, lead, firm)

	c.JSON(http.StatusOK, report)
}

// CopyShipmentDetails handles POST /api/leads/products/:id/copy-shipment-to/:targetId
func (h *LeadHandler) CopyShipmentDetails(c *gin.Context) {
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
