package handler

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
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
		ProductName        string `json:"product_name" binding:"required"`
		Category           string `json:"category"`
		SubCategory        string `json:"sub_category"`
		PipelineStage      int    `json:"pipeline_stage"`
		DestinationPort    string `json:"destination_port"`
		Specifications     string `json:"specifications"`
		Incoterm           string `json:"incoterm"`
		EstimatedQty       string `json:"estimated_qty"`
		EstimatedQtyUnit   string `json:"estimated_qty_unit"`
		TargetPrice        string `json:"target_price"`
		TargetCurrency     string `json:"target_currency"`
		DestinationCountry string `json:"destination_country"`
		OriginCountry      string `json:"origin_country"`
		PackagingType      string `json:"packaging_type"`
		LoadingPort        string `json:"loading_port"`
		ValidityPeriod     string `json:"validity_period"`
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
		DestinationCountry: input.DestinationCountry,
		OriginCountry:      input.OriginCountry,
		PackagingType:      input.PackagingType,
		LoadingPort:        input.LoadingPort,
		ValidityPeriod:     input.ValidityPeriod,
		PipelineStage:      1,
	}

	if err := h.service.CreateLeadProduct(product); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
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
	c.Status(http.StatusNoContent)
}

// UpdateProduct handles PUT /api/leads/products/:id
func (h *LeadHandler) UpdateProduct(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	var input struct {
		ProductName     string `json:"product_name" binding:"required"`
		Category        string `json:"category"`
		SubCategory     string `json:"sub_category"`
		PipelineStage   int    `json:"pipeline_stage"`
		DestinationPort string `json:"destination_port"`
		Specifications  string `json:"specifications"`
		Incoterm        string `json:"incoterm"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	product, err := h.service.UpdateLeadProduct(uint(id), input.ProductName, input.Category, input.SubCategory, input.DestinationPort, input.Specifications, input.Incoterm, input.PipelineStage)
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
	if stage < 1 || stage > 8 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid stage"})
		return
	}

	file, err := c.FormFile("document")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "document file is required"})
		return
	}

	// Get leadID to build path
	leadID, err := h.service.GetLeadProductID(uint(productID))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}

	// Save the file
	filePath := h.service.BuildProductFilePath(leadID, uint(productID), stage, file.Filename)
	if err := c.SaveUploadedFile(file, filePath); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save file"})
		return
	}

	// Persist metadata
	doc, err := h.service.AddProductDocument(uint(productID), stage, file.Filename, filePath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save document metadata"})
		return
	}

	c.JSON(http.StatusOK, doc)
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

// GetDeleted handles GET /api/leads/deleted
func (h *LeadHandler) GetDeleted(c *gin.Context) {
	leads, err := h.service.GetDeletedLeads(getTargetFirmID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, leads)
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
	c.Status(http.StatusNoContent)
}

// Restore handles POST /api/leads/:id/restore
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
	c.Status(http.StatusNoContent)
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
		ContactName     string `json:"contact_name" binding:"required"`
		Email           string `json:"email"`
		MobileNo        string `json:"mobile_no" binding:"required"`
		CurrentPlatform string `json:"current_platform"`
		LeadRole        string `json:"lead_role"`
	}

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	lead, err := h.service.UpdateLeadDetails(
		getTargetFirmID(c), 
		uint(id), 
		input.ContactName, 
		input.Email, 
		input.MobileNo,
		input.CurrentPlatform,
		input.LeadRole,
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
		StageID    int    `json:"stage_id" binding:"required"`
		OccurredAt string `json:"occurred_at"`
	}

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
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
	leads, err := h.service.GetAllLeads(getTargetFirmID(c))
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

	for _, lead := range leads {
		if lead.Status == "verified" {
			verifiedLeads++
		}
		if lead.Status == "scam" {
			scamLeads++
		}
		for _, p := range lead.Products {
			totalDeals++
			if p.PipelineStage >= 9 {
				completedDeals++
			} else {
				activeDeals++
			}
			totalDocs += len(p.Documents)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"total_leads":     totalLeads,
		"total_deals":     totalDeals,
		"active_deals":    activeDeals,
		"completed_deals": completedDeals,
		"verified_leads":  verifiedLeads,
		"scam_leads":      scamLeads,
		"total_docs":      totalDocs,
	})
}
