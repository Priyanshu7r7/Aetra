package handler

import (
	"archive/zip"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"exim-backend/internal/authz"
	"exim-backend/internal/middleware"
	"exim-backend/internal/models"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
)

type DocumentHandler struct {
	service *service.LeadService
}

func NewDocumentHandler(s *service.LeadService) *DocumentHandler {
	return &DocumentHandler{service: s}
}

// parseOptionalShipmentID strictly parses a positive shipment_id form field.
// Empty string means omitted (nil, true); malformed or zero values return (nil, false).
func parseOptionalShipmentID(raw string) (*uint, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, true
	}
	sid, err := strconv.ParseUint(trimmed, 10, 32)
	if err != nil || sid == 0 {
		return nil, false
	}
	val := uint(sid)
	return &val, true
}

// validateUploadShipmentScope verifies a caller-supplied shipment_id belongs to productID
// and is accessible under the active AccessScope.
func validateUploadShipmentScope(c *gin.Context, s *service.LeadService, productID uint, shipmentID *uint) bool {
	if shipmentID == nil {
		return true
	}
	var ship models.Shipment
	if err := s.DB().Select("id, product_id").Where("id = ? AND product_id = ?", *shipmentID, productID).First(&ship).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "shipment not found for this deal"})
		return false
	}
	if scope, hasScope := middleware.GetAccessScope(c); hasScope {
		if ok, err := authz.CanAccessShipment(s.DB(), scope, *shipmentID); err != nil || !ok {
			c.JSON(http.StatusNotFound, gin.H{"error": "shipment not found"})
			return false
		}
	}
	return true
}

// UploadProductDocument handles POST /api/leads/products/:id/documents
func (h *DocumentHandler) UploadProductDocument(c *gin.Context) {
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
	shipmentIDStr := c.PostForm("shipment_id")

	shipmentID, validShip := parseOptionalShipmentID(shipmentIDStr)
	if !validShip {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid shipment_id"})
		return
	}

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

	if !validateUploadShipmentScope(c, h.service, uint(productID), shipmentID) {
		return
	}

	var uploadedBy *uint
	if uid, ok := extractAuthenticatedUserID(c); ok {
		uploadedBy = &uid
	}

	// Open the file to get an io.Reader
	fileReader, err := file.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not read file"})
		return
	}
	defer fileReader.Close()

	// Upload to R2 and Persist metadata
	doc, err := h.service.UploadAndAddProductDocumentWithActor(uint(productID), stage, file.Filename, docSlot, notes, expiresAt, shipmentID, uploadedBy, fileReader)
	if err != nil {
		if strings.Contains(err.Error(), "shipment_id is required") {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save document metadata"})
		return
	}

	c.JSON(http.StatusOK, doc)
}

// GetVaultDocuments handles GET /api/leads/products/:id/documents/vault
func (h *DocumentHandler) GetVaultDocuments(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	var shipmentIDPtr *uint
	if sidStr := c.Query("shipment_id"); sidStr != "" {
		if sid, parseErr := strconv.ParseUint(sidStr, 10, 32); parseErr == nil {
			val := uint(sid)
			shipmentIDPtr = &val
		}
	}

	vault, err := h.service.GetVaultDocumentsScoped(uint(productID), shipmentIDPtr)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, vault)
}

// GetWorkspaceDocuments handles GET /api/leads/products/:id/workspace-documents
func (h *DocumentHandler) GetWorkspaceDocuments(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	ws := service.NewDocWorkspaceService(h.service.DB())
	state, err := ws.GetWorkspaceDocumentState(uint(productID))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, state)
}

// ManageCustomDocSlot handles POST /api/leads/products/:id/workspace-documents/custom-slots
func (h *DocumentHandler) ManageCustomDocSlot(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}
	db := h.service.DB()
	var product models.LeadProduct
	if err := db.First(&product, productID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Product not found"})
		return
	}
	var lead models.Lead
	if err := db.First(&lead, product.LeadID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Lead not found"})
		return
	}
	role := c.GetString("role")
	if role == "buyer" || (role != "super_admin" && lead.FirmID != getTargetFirmID(c)) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		return
	}
	var req struct {
		SlotKey string `json:"slot_key" binding:"required"`
		Action  string `json:"action"` // "add" (default) or "remove"
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "slot_key is required"})
		return
	}
	add := strings.ToLower(strings.TrimSpace(req.Action)) != "remove"
	ws := service.NewDocWorkspaceService(db)
	state, err := ws.AddCustomDocumentSlot(uint(productID), req.SlotKey, add)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, state)
}

// DismissWorkspaceAdvisory handles POST /api/leads/products/:id/workspace-documents/advisories/dismiss
func (h *DocumentHandler) DismissWorkspaceAdvisory(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}
	var req struct {
		AdvisoryID string `json:"advisory_id" binding:"required"`
		Dismiss    *bool  `json:"dismiss"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "advisory_id is required"})
		return
	}
	dismiss := true
	if req.Dismiss != nil {
		dismiss = *req.Dismiss
	}
	ws := service.NewDocWorkspaceService(h.service.DB())
	state, err := ws.DismissAdvisory(uint(productID), req.AdvisoryID, dismiss)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, state)
}

// AssignDocumentShipment handles POST /api/leads/products/:id/documents/:docId/assign-shipment
func (h *DocumentHandler) AssignDocumentShipment(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}
	docID, err := strconv.ParseUint(c.Param("docId"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document ID"})
		return
	}

	var req struct {
		ShipmentID uint   `json:"shipment_id" binding:"required"`
		SourceType string `json:"source_type"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "shipment_id is required"})
		return
	}
	if scope, hasScope := middleware.GetAccessScope(c); hasScope {
		if ok, err := authz.CanAccessShipment(h.service.DB(), scope, req.ShipmentID); err != nil || !ok {
			c.JSON(http.StatusNotFound, gin.H{"error": "shipment not found"})
			return
		}
		var docOK bool
		var docErr error
		if req.SourceType == "generated" {
			docOK, docErr = authz.CanAccessGeneratedDoc(h.service.DB(), scope, uint(docID))
		} else {
			docOK, docErr = authz.CanAccessDocument(h.service.DB(), scope, uint(docID))
		}
		if docErr != nil || !docOK {
			c.JSON(http.StatusNotFound, gin.H{"error": "document not found"})
			return
		}
	}

	if req.SourceType == "generated" {
		ws := service.NewDocWorkspaceService(h.service.DB())
		genDoc, err := ws.AssignGeneratedDocShipment(uint(productID), uint(docID), req.ShipmentID)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, genDoc)
		return
	}

	vaultDoc, err := h.service.AssignDocumentShipment(uint(productID), uint(docID), req.ShipmentID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, vaultDoc)
}

// VerifyDocument handles POST /api/leads/documents/:id/verify
func (h *DocumentHandler) VerifyDocument(c *gin.Context) {
	role := strings.ToLower(strings.TrimSpace(c.GetString("role")))
	switch role {
	case "firm_owner", "individual", "manager", "employee":
	default:
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied"})
		return
	}
	actorID, ok := extractAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	docID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document ID"})
		return
	}

	if firmID := getTargetFirmID(c); firmID > 0 {
		var mode string
		_ = h.service.DB().Table("firm_profiles").Select("governance_mode").Where("user_id = ?", firmID).Limit(1).Scan(&mode).Error
		if strings.EqualFold(strings.TrimSpace(mode), "strict_four_eyes") {
			c.JSON(http.StatusConflict, gin.H{
				"error": "Strict Four-Eyes governance is active. Submit this document to the Approval Inbox for independent verification.",
				"code":  "APPROVAL_REQUIRED",
			})
			return
		}
	}

	doc, err := h.service.VerifyProductDocumentByActor(uint(docID), actorID, role)
	if err != nil {
		switch {
		case err == service.ErrSelfVerificationForbidden:
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		case strings.Contains(err.Error(), "document not found"):
			c.JSON(http.StatusNotFound, gin.H{"error": "document not found"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	c.JSON(http.StatusOK, doc)
}

// AIVerifyDocument handles POST /api/leads/documents/:id/verify-ai
func (h *DocumentHandler) AIVerifyDocument(c *gin.Context) {
	role := strings.ToLower(strings.TrimSpace(c.GetString("role")))
	switch role {
	case "firm_owner", "individual", "manager", "employee":
	default:
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied"})
		return
	}
	actorID, ok := extractAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	docID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document ID"})
		return
	}

	if firmID := getTargetFirmID(c); firmID > 0 {
		var mode string
		_ = h.service.DB().Table("firm_profiles").Select("governance_mode").Where("user_id = ?", firmID).Limit(1).Scan(&mode).Error
		if strings.EqualFold(strings.TrimSpace(mode), "strict_four_eyes") {
			c.JSON(http.StatusConflict, gin.H{
				"error": "Strict Four-Eyes governance is active. Submit this document to the Approval Inbox for independent verification.",
				"code":  "APPROVAL_REQUIRED",
			})
			return
		}
	}

	doc, err := h.service.AIVerifyProductDocumentByActor(uint(docID), actorID, role)
	if err != nil {
		switch {
		case err == service.ErrSelfVerificationForbidden:
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		case strings.Contains(err.Error(), "document not found"):
			c.JSON(http.StatusNotFound, gin.H{"error": "document not found"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	c.JSON(http.StatusOK, doc)
}

// OverrideDocument handles POST /api/leads/documents/:id/override
func (h *DocumentHandler) OverrideDocument(c *gin.Context) {
	role := strings.ToLower(strings.TrimSpace(c.GetString("role")))
	switch role {
	case "firm_owner", "individual", "manager":
	default:
		c.JSON(http.StatusForbidden, gin.H{"error": "only managers or firm owners can override compliance documents"})
		return
	}
	actorID, ok := extractAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	docID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document ID"})
		return
	}

	var req struct {
		Justification string `json:"justification" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if strings.TrimSpace(req.Justification) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "justification is required"})
		return
	}

	if firmID := getTargetFirmID(c); firmID > 0 {
		var mode string
		_ = h.service.DB().Table("firm_profiles").Select("governance_mode").Where("user_id = ?", firmID).Limit(1).Scan(&mode).Error
		if strings.EqualFold(strings.TrimSpace(mode), "strict_four_eyes") {
			c.JSON(http.StatusConflict, gin.H{
				"error": "Strict Four-Eyes governance is active. Submit compliance overrides through the Approval Inbox.",
				"code":  "APPROVAL_REQUIRED",
			})
			return
		}
	}

	doc, err := h.service.OverrideProductDocumentByActor(uint(docID), actorID, req.Justification)
	if err != nil {
		if strings.Contains(err.Error(), "document not found") {
			c.JSON(http.StatusNotFound, gin.H{"error": "document not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, doc)
}

// BulkDownloadDocuments handles GET /api/leads/products/:id/documents/bulk
func (h *DocumentHandler) BulkDownloadDocuments(c *gin.Context) {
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
func (h *DocumentHandler) DeleteProductDocument(c *gin.Context) {
	role := strings.ToLower(strings.TrimSpace(c.GetString("role")))
	switch role {
	case "firm_owner", "individual", "manager", "employee":
	default:
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied"})
		return
	}

	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	stage, err := strconv.Atoi(c.Param("stage"))
	if err != nil || stage < 1 || stage > 9 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid stage"})
		return
	}

	if err := h.service.DeleteProductDocumentByActor(uint(productID), stage, role); err != nil {
		switch {
		case err == service.ErrVerifiedDocumentDeleteForbidden:
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		case strings.Contains(err.Error(), "document not found"):
			c.JSON(http.StatusNotFound, gin.H{"error": "document not found"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "document deleted"})
}
