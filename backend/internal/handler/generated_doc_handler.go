package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"

	"exim-backend/internal/models"
	"exim-backend/internal/service"
	"exim-backend/internal/service/ledger"
	"exim-backend/internal/worker"

	"github.com/gin-gonic/gin"
)

type GeneratedDocHandler struct {
	docService *service.GeneratedDocService
	taskClient *worker.TaskClient
}

func NewGeneratedDocHandler(s *service.GeneratedDocService, taskClient *worker.TaskClient) *GeneratedDocHandler {
	return &GeneratedDocHandler{
		docService: s,
		taskClient: taskClient,
	}
}

// Generate creates a new document for a deal.
// POST /api/leads/products/:id/generate/:docType
func (h *GeneratedDocHandler) Generate(c *gin.Context) {
	userID, _ := c.Get("user_id")

	var productID uint
	if _, err := fmt.Sscanf(c.Param("id"), "%d", &productID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	docType := c.Param("docType")
	if docType == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "doc type is required"})
		return
	}

	// Parse optional extra data from request body (gracefully handle strings, booleans, numbers, and arrays)
	extraData := make(map[string]string)
	var rawData map[string]interface{}
	if err := c.ShouldBindJSON(&rawData); err == nil && rawData != nil {
		for k, v := range rawData {
			if v == nil {
				continue
			}
			switch val := v.(type) {
			case string:
				extraData[k] = val
			case bool:
				extraData[k] = strconv.FormatBool(val)
			case float64:
				if val == float64(int64(val)) {
					extraData[k] = strconv.FormatInt(int64(val), 10)
				} else {
					extraData[k] = fmt.Sprintf("%g", val)
				}
			default:
				if b, err := json.Marshal(val); err == nil {
					extraData[k] = string(b)
				} else {
					extraData[k] = fmt.Sprintf("%v", val)
				}
			}
		}
	}

	doc, err := h.docService.GenerateDocument(userID.(uint), productID, docType, extraData)
	if err != nil {
		if strings.HasPrefix(err.Error(), "COMPLIANCE_BLOCK:") {
			parts := strings.Split(err.Error(), ":")
			entityType := "UNKNOWN"
			if len(parts) >= 2 {
				entityType = parts[1]
			}
			c.JSON(http.StatusForbidden, gin.H{
				"error":      "compliance_blocked",
				"blocked_by": entityType,
				"result":     "MATCH",
				"message":    fmt.Sprintf("This document cannot be generated because %s has a confirmed sanctions match. A compliance override is required before generating Commercial Invoices or shipping documents.", entityType),
			})
			return
		}

		if valErrs, ok := err.(models.ValidationErrors); ok {
			c.JSON(http.StatusUnprocessableEntity, valErrs)
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if creatorID := userID.(uint); creatorID > 0 && doc != nil && doc.ID > 0 {
		_ = h.docService.DB().Model(&models.GeneratedDocument{}).
			Where("id = ?", doc.ID).
			Update("created_by_user_id", creatorID).Error
		doc.CreatedByUserID = &creatorID
	}
	if doc != nil && doc.ProductID > 0 {
		h.logDocActivity(c, doc.ProductID, doc.ID, "Document Generated", doc.DocType, doc.DocNumber, doc.Version, "generated", "INFO")
	}

	c.JSON(http.StatusCreated, doc)
}

// List returns all generated documents for a deal.
// GET /api/leads/products/:id/generated
func (h *GeneratedDocHandler) List(c *gin.Context) {
	var productID uint
	if _, err := fmt.Sscanf(c.Param("id"), "%d", &productID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	docs, err := h.docService.GetDocuments(productID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, docs)
}

// GetOne returns a single generated document.
// GET /api/leads/products/generated/:docId
func (h *GeneratedDocHandler) GetOne(c *gin.Context) {
	var docID uint
	if _, err := fmt.Sscanf(c.Param("docId"), "%d", &docID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document id"})
		return
	}

	userID := c.GetUint("user_id")
	firmID := getTargetFirmID(c)
	roleStr := c.GetString("role")

	doc, err := h.docService.GetDocumentScoped(docID, userID, firmID, roleStr)
	if err != nil {
		if strings.Contains(err.Error(), "access denied") {
			c.JSON(http.StatusForbidden, gin.H{"error": "access denied"})
			return
		}
		c.JSON(http.StatusNotFound, gin.H{"error": "document not found"})
		return
	}

	c.JSON(http.StatusOK, doc)
}

// GetVersions returns all versions of a document.
// GET /api/leads/products/generated/:docId/versions
func (h *GeneratedDocHandler) GetVersions(c *gin.Context) {
	var docID uint
	if _, err := fmt.Sscanf(c.Param("docId"), "%d", &docID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document id"})
		return
	}

	userID := c.GetUint("user_id")
	firmID := getTargetFirmID(c)
	roleStr := c.GetString("role")

	versions, err := h.docService.GetDocumentVersionsScoped(docID, userID, firmID, roleStr)
	if err != nil {
		if strings.Contains(err.Error(), "access denied") {
			c.JSON(http.StatusForbidden, gin.H{"error": "access denied"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, versions)
}

// Delete removes a draft generated document.
// DELETE /api/leads/products/generated/:docId
func (h *GeneratedDocHandler) Delete(c *gin.Context) {
	role := strings.ToLower(strings.TrimSpace(c.GetString("role")))
	switch role {
	case "firm_owner", "individual", "manager":
	default:
		c.JSON(http.StatusForbidden, gin.H{"error": "only managers or firm owners can delete documents"})
		return
	}

	parsedDocID, err := strconv.ParseUint(c.Param("docId"), 10, 32)
	if err != nil || parsedDocID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document id"})
		return
	}
	docID := uint(parsedDocID)

	var docMeta models.GeneratedDocument
	_ = h.docService.DB().Select("id, product_id, doc_type, doc_number, version").First(&docMeta, docID).Error

	if err := h.docService.DeleteDocument(docID); err != nil {
		msg := err.Error()
		switch {
		case msg == "document not found":
			c.JSON(http.StatusNotFound, gin.H{"error": msg})
		case strings.Contains(msg, "only draft documents"):
			c.JSON(http.StatusConflict, gin.H{"error": msg})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": msg})
		}
		return
	}
	if docMeta.ProductID > 0 {
		h.logDocActivity(c, docMeta.ProductID, docMeta.ID, "Document Deleted", docMeta.DocType, docMeta.DocNumber, docMeta.Version, "deleted draft", "INFO")
	}

	c.JSON(http.StatusOK, gin.H{"message": "document deleted"})
}

// UpdateData merges inline Studio field edits into a draft document's DocData.
// PATCH /api/leads/products/generated/:docId/data
func (h *GeneratedDocHandler) UpdateData(c *gin.Context) {
	parsedDocID, err := strconv.ParseUint(c.Param("docId"), 10, 32)
	if err != nil || parsedDocID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document id"})
		return
	}
	docID := uint(parsedDocID)

	var req struct {
		Fields map[string]interface{} `json:"fields"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.Fields) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "fields payload is required"})
		return
	}

	userID := c.GetUint("user_id")
	firmID := getTargetFirmID(c)
	roleStr := c.GetString("role")

	updated, err := h.docService.UpdateDocumentDataScoped(docID, userID, firmID, roleStr, req.Fields)
	if err != nil {
		msg := err.Error()
		switch {
		case strings.Contains(msg, "access denied"):
			c.JSON(http.StatusForbidden, gin.H{"error": msg})
		case strings.Contains(msg, "only draft documents"), strings.Contains(msg, "no fields provided"):
			c.JSON(http.StatusBadRequest, gin.H{"error": msg})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": msg})
		}
		return
	}

	if updated != nil && updated.ProductID > 0 {
		h.logDocActivity(c, updated.ProductID, updated.ID, "Document Edited", updated.DocType, updated.DocNumber, updated.Version, "edited draft", "INFO")
	}
	c.JSON(http.StatusOK, updated)
}

// Finalize marks a draft document as final.
// PATCH /api/leads/products/generated/:docId/finalize
func (h *GeneratedDocHandler) Finalize(c *gin.Context) {
	role := strings.ToLower(strings.TrimSpace(c.GetString("role")))
	switch role {
	case "firm_owner", "individual", "manager":
	default:
		c.JSON(http.StatusForbidden, gin.H{"error": "only managers or firm owners can finalize documents"})
		return
	}

	parsedDocID, err := strconv.ParseUint(c.Param("docId"), 10, 32)
	if err != nil || parsedDocID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document id"})
		return
	}
	docID := uint(parsedDocID)

	if firmID := getTargetFirmID(c); firmID > 0 {
		var mode string
		_ = h.docService.DB().Table("firm_profiles").Select("governance_mode").Where("user_id = ?", firmID).Limit(1).Scan(&mode).Error
		if strings.EqualFold(strings.TrimSpace(mode), "strict_four_eyes") {
			c.JSON(http.StatusConflict, gin.H{
				"error": "Strict Four-Eyes governance is active. Submit this draft to the Approval Inbox for independent approval.",
				"code":  "APPROVAL_REQUIRED",
			})
			return
		}
	}

	var docMeta models.GeneratedDocument
	_ = h.docService.DB().Select("id, product_id, doc_type, doc_number, version").First(&docMeta, docID).Error

	if err := h.docService.FinalizeDocument(docID); err != nil {
		msg := err.Error()
		switch {
		case msg == "document not found":
			c.JSON(http.StatusNotFound, gin.H{"error": msg})
		case msg == "document data is missing":
			c.JSON(http.StatusBadRequest, gin.H{"error": "Document data is missing. Please re-generate the document before finalising."})
		case strings.Contains(msg, "only draft documents"):
			c.JSON(http.StatusConflict, gin.H{"error": msg})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": msg})
		}
		return
	}
	if docMeta.ProductID > 0 {
		h.logDocActivity(c, docMeta.ProductID, docMeta.ID, "Document Finalized", docMeta.DocType, docMeta.DocNumber, docMeta.Version, "finalized", "CONFIRMED")
	}

	c.JSON(http.StatusOK, gin.H{"message": "document finalized"})
}

// DownloadPDF generates and returns the PDF for a document.
// GET /api/leads/products/generated/:docId/pdf
func (h *GeneratedDocHandler) DownloadPDF(c *gin.Context) {
	userID, ok := extractAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	parsedDocID, err := strconv.ParseUint(c.Param("docId"), 10, 32)
	if err != nil || parsedDocID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document id"})
		return
	}
	docID := uint(parsedDocID)

	if h.taskClient.IsEnabled() {
		info, err := h.taskClient.EnqueueGeneratePDF(userID, docID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to queue job: " + err.Error()})
			return
		}
		c.JSON(http.StatusAccepted, gin.H{
			"status":  "processing",
			"job_id":  info.ID,
			"message": "Your document is generating in the background.",
		})
		return
	}

	pdfBytes, docNumber, err := h.docService.GeneratePDF(userID, docID)
	if err != nil {
		os.WriteFile("/tmp/backend_pdf_error.log", []byte(err.Error()), 0644)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	fileName := docNumber
	if fileName == "" {
		fileName = fmt.Sprintf("document_%d", docID)
	}
	fileName = fileName + ".pdf"

	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, fileName))
	c.Data(http.StatusOK, "application/pdf", pdfBytes)
}

func isSmtpReady() bool {
	host := os.Getenv("SMTP_HOST")
	port := os.Getenv("SMTP_PORT")
	user := os.Getenv("SMTP_USER")
	pass := os.Getenv("SMTP_PASS")
	return host != "" && port != "" && user != "" && pass != ""
}

// SendEmail accepts the email form and relays to service
func (h *GeneratedDocHandler) SendEmail(c *gin.Context) {
	userID, ok := extractAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	parsedDocID, err := strconv.ParseUint(c.Param("docId"), 10, 32)
	if err != nil || parsedDocID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document id"})
		return
	}
	docID := uint(parsedDocID)

	// Pause outbound document emailing while a bank-detail change awaits Owner acknowledge or revert.
	if firmID := getTargetFirmID(c); firmID > 0 {
		var bankUnacked bool
		_ = h.docService.DB().Table("firm_profiles").Select("bank_changed_unacked").Where("user_id = ?", firmID).Limit(1).Scan(&bankUnacked).Error
		if bankUnacked {
			c.JSON(http.StatusConflict, gin.H{
				"error": "Outbound document emails are paused while recent bank-detail changes remain unacknowledged. Acknowledge or revert the bank change in Firm Profile first.",
				"code":  "BANK_CHANGE_UNACKED",
			})
			return
		}
	}

	if !isSmtpReady() {
		downloadUrl := fmt.Sprintf("/api/leads/products/%s/generated/%d/pdf", c.Param("id"), docID)
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error":        "email_not_configured",
			"message":      "Email sending is not configured on this server. Please download the PDF and send manually.",
			"download_url": downloadUrl,
		})
		return
	}

	var req struct {
		To      string `json:"to"`
		CC      string `json:"cc"`
		Subject string `json:"subject"`
		Message string `json:"message"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}

	if err := h.docService.SendEmailDocument(userID, docID, req.To, req.CC, req.Subject, req.Message); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Email sent"})
}

func (h *GeneratedDocHandler) logDocActivity(c *gin.Context, productID, docID uint, activityType, docType, docNumber string, version int, verb, outcome string) {
	actor := extractActorContext(c, h.docService.DB(), ledger.SourceUserUI)
	if actor.UserID == 0 {
		return
	}
	label := humanDocLabel(docType)
	ref := strings.TrimSpace(docNumber)
	if version > 0 {
		if ref != "" {
			ref = fmt.Sprintf("%s · v%d", ref, version)
		} else {
			ref = fmt.Sprintf("v%d", version)
		}
	}
	summary := fmt.Sprintf("%s %s %s", actor.Name, verb, label)
	if ref != "" {
		summary += " (" + ref + ")"
	}
	var linkedID *uint
	if docID > 0 {
		idCopy := docID
		linkedID = &idCopy
	}
	_, _ = service.NewDealLedgerService(h.docService.DB()).AppendEvent(service.AppendLedgerEventInput{
		ProductID:        productID,
		EventClass:       models.EventClassComplianceAudit,
		Visibility:       models.VisibilityComplianceLocked,
		Platform:         "User Action",
		ActivityType:     activityType,
		Direction:        "INTERNAL",
		Outcome:          outcome,
		Summary:          summary,
		LinkedEntityType: "generated_document",
		LinkedEntityID:   linkedID,
		Actor:            actor,
	})
}

func humanDocLabel(docType string) string {
	var b strings.Builder
	for i, r := range docType {
		if i > 0 && r >= 'A' && r <= 'Z' {
			prev := rune(docType[i-1])
			if (prev >= 'a' && prev <= 'z') || (prev >= '0' && prev <= '9') {
				b.WriteByte(' ')
			}
		}
		b.WriteRune(r)
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return "Document"
	}
	return out
}
