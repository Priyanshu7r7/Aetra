package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"exim-backend/internal/authz"
	"exim-backend/internal/middleware"
	"exim-backend/internal/models"
	"exim-backend/internal/service"
	"exim-backend/internal/service/ledger"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// DealActivityHandler is the single consolidated HTTP controller for the Enterprise Deal Ledger,
// multi-author Team Notes, closed-loop Commitments, Evidence files, and Dual-Mode Audit Pack PDFs.
type DealActivityHandler struct {
	service   *service.LeadService
	uploadDir string
}

// NewDealActivityHandler constructs a DealActivityHandler backed by LeadService.
func NewDealActivityHandler(s *service.LeadService) *DealActivityHandler {
	return &DealActivityHandler{service: s, uploadDir: "uploads"}
}

// SetUploadDir overrides the local evidence storage directory injected by router.Setup.
func (h *DealActivityHandler) SetUploadDir(dir string) {
	if strings.TrimSpace(dir) != "" {
		h.uploadDir = dir
	}
}

func (h *DealActivityHandler) actorFromContext(c *gin.Context) ledger.ActorContext {
	userID := getTargetUserID(c)
	firmID := getTargetFirmID(c)
	role := c.GetString("role")
	return ledger.ResolveActorFromDB(h.service.DB(), userID, firmID, role, ledger.SourceUserUI, c.ClientIP())
}

func handleLedgerError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ledger.ErrForbiddenBuyer), errors.Is(err, ledger.ErrDealNotOwned), errors.Is(err, ledger.ErrImmutableEntry):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, ledger.ErrVersionConflict):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, ledger.ErrInvalidAmendment):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "record not found"})
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	}
}

// GetLedger handles GET /api/leads/products/:id/ledger?cursor=0&limit=30.
func (h *DealActivityHandler) GetLedger(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}
	cursorSeq, _ := strconv.ParseInt(c.DefaultQuery("cursor", "0"), 10, 64)
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "30"))

	svc := service.NewDealLedgerService(h.service.DB())
	page, err := svc.ListLedgerCursor(uint(productID), getTargetFirmID(c), c.GetString("role"), cursorSeq, limit)
	if err != nil {
		handleLedgerError(c, err)
		return
	}
	c.JSON(http.StatusOK, page)
}

// AddActivity handles POST /api/leads/products/:id/activities (supports JSON or multipart/form-data with evidence file).
func (h *DealActivityHandler) AddActivity(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}

	var input struct {
		Platform            string `json:"platform" form:"platform"`
		ActivityType        string `json:"activity_type" form:"activity_type"`
		Direction           string `json:"direction" form:"direction"`
		Outcome             string `json:"outcome" form:"outcome"`
		CounterpartyContact string `json:"counterparty_contact" form:"counterparty_contact"`
		Summary             string `json:"summary" form:"summary"`
		Remarks             string `json:"remarks" form:"remarks"`
		BuyerResponse       string `json:"buyer_response" form:"buyer_response"`
		NextAction          string `json:"next_action" form:"next_action"`
		FollowUpDate        string `json:"follow_up_date" form:"follow_up_date"`
		StageID             int    `json:"stage_id" form:"stage_id"`
		OccurredAt          string `json:"occurred_at" form:"occurred_at"`
		LinkedEntityType    string `json:"linked_entity_type" form:"linked_entity_type"`
		LinkedEntityID      *uint  `json:"linked_entity_id" form:"linked_entity_id"`
	}

	contentType := c.GetHeader("Content-Type")
	if strings.HasPrefix(contentType, "multipart/form-data") {
		if err := c.ShouldBind(&input); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	} else {
		if err := c.ShouldBindJSON(&input); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}

	if strings.TrimSpace(input.Platform) == "" {
		input.Platform = "WhatsApp"
	}
	if strings.TrimSpace(input.Summary) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "summary must not be empty or whitespace only"})
		return
	}

	occurredTime := parseFlexibleTime(input.OccurredAt)
	followUpTime := parseFlexibleTime(input.FollowUpDate)

	actor := h.actorFromContext(c)
	firmID := getTargetFirmID(c)
	if _, _, err := ledger.VerifyDealOwnership(h.service.DB(), uint(productID), firmID, actor.Role, true); err != nil {
		handleLedgerError(c, err)
		return
	}

	var evPath, evName, evHash string
	if strings.HasPrefix(contentType, "multipart/form-data") {
		if fh, err := c.FormFile("evidence"); err == nil && fh != nil {
			evSvc := service.NewDealEvidenceService(h.service.DB(), h.uploadDir)
			evPath, evName, evHash, err = evSvc.StoreEvidence(uint(productID), fh)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
		}
	}

	svc := service.NewDealLedgerService(h.service.DB())
	created, err := svc.AppendOwnedComms(firmID, actor.UserID, actor.Role, service.AppendLedgerEventInput{
		ProductID:           uint(productID),
		StageID:             input.StageID,
		Platform:            input.Platform,
		ActivityType:        input.ActivityType,
		Direction:           input.Direction,
		Outcome:             input.Outcome,
		CounterpartyContact: input.CounterpartyContact,
		Summary:             input.Summary,
		Remarks:             input.Remarks,
		BuyerResponse:       input.BuyerResponse,
		NextAction:          input.NextAction,
		FollowUpDate:        followUpTime,
		LinkedEntityType:    input.LinkedEntityType,
		LinkedEntityID:      input.LinkedEntityID,
		EvidenceFilePath:    evPath,
		EvidenceFileName:    evName,
		EvidenceSHA256:      evHash,
		OccurredAt:          occurredTime,
		Actor:               actor,
	})
	if err != nil {
		handleLedgerError(c, err)
		return
	}
	c.JSON(http.StatusCreated, created)
}

// AmendActivity handles POST /api/leads/activities/:id/amend.
func (h *DealActivityHandler) AmendActivity(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid activity ID"})
		return
	}
	var input struct {
		Summary       string `json:"summary" binding:"required"`
		Remarks       string `json:"remarks"`
		BuyerResponse string `json:"buyer_response"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	actor := h.actorFromContext(c)
	amended, err := service.NewDealLedgerService(h.service.DB()).
		AmendCommsEntry(uint(id), getTargetFirmID(c), actor.Role, input.Summary, input.Remarks, input.BuyerResponse, actor)
	if err != nil {
		handleLedgerError(c, err)
		return
	}
	c.JSON(http.StatusCreated, amended)
}

// DeleteActivity handles DELETE /api/leads/activities/:id by enforcing immutability (403)
// and softly retracting eligible comms entries via an append-only RETRACTION event.
func (h *DealActivityHandler) DeleteActivity(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid activity ID"})
		return
	}
	reason := c.Query("reason")
	actor := h.actorFromContext(c)
	retraction, err := service.NewDealLedgerService(h.service.DB()).
		RetractCommsEntry(uint(id), getTargetFirmID(c), actor.Role, reason, actor)
	if err != nil {
		handleLedgerError(c, err)
		return
	}
	c.JSON(http.StatusOK, retraction)
}

// DownloadEvidence handles GET /api/leads/activities/:id/evidence with strict ownership checks.
func (h *DealActivityHandler) DownloadEvidence(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid activity ID"})
		return
	}
	evSvc := service.NewDealEvidenceService(h.service.DB(), h.uploadDir)
	filePath, fileName, err := evSvc.ResolveDownload(uint(id), getTargetFirmID(c), c.GetString("role"))
	if err != nil {
		handleLedgerError(c, err)
		return
	}
	c.FileAttachment(filePath, fileName)
}

// ListNotes handles GET /api/leads/products/:id/notes.
func (h *DealActivityHandler) ListNotes(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}
	notes, err := service.NewDealNotesService(h.service.DB()).ListNotes(uint(productID), getTargetFirmID(c), c.GetString("role"))
	if err != nil {
		handleLedgerError(c, err)
		return
	}
	c.JSON(http.StatusOK, notes)
}

// CreateNote handles POST /api/leads/products/:id/notes.
func (h *DealActivityHandler) CreateNote(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}
	var input struct {
		Category   string `json:"category"`
		Body       string `json:"body" binding:"required"`
		Visibility string `json:"visibility"`
		IsPinned   bool   `json:"is_pinned"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	actor := h.actorFromContext(c)
	note, err := service.NewDealNotesService(h.service.DB()).
		CreateNote(uint(productID), getTargetFirmID(c), input.Category, input.Body, input.Visibility, input.IsPinned, actor)
	if err != nil {
		handleLedgerError(c, err)
		return
	}
	c.JSON(http.StatusCreated, note)
}

// UpdateNote handles PATCH /api/leads/notes/:noteId with optimistic version locking (409 on conflict).
func (h *DealActivityHandler) UpdateNote(c *gin.Context) {
	noteID, err := strconv.ParseUint(c.Param("noteId"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid note ID"})
		return
	}
	var input struct {
		Category   string `json:"category"`
		Body       string `json:"body" binding:"required"`
		Visibility string `json:"visibility"`
		IsPinned   *bool  `json:"is_pinned"`
		Version    int    `json:"version"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	updated, err := service.NewDealNotesService(h.service.DB()).
		UpdateNote(uint(noteID), getTargetFirmID(c), c.GetString("role"), input.Category, input.Body, input.Visibility, input.IsPinned, input.Version)
	if err != nil {
		handleLedgerError(c, err)
		return
	}
	c.JSON(http.StatusOK, updated)
}

// DeleteNote handles DELETE /api/leads/notes/:noteId.
func (h *DealActivityHandler) DeleteNote(c *gin.Context) {
	noteID, err := strconv.ParseUint(c.Param("noteId"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid note ID"})
		return
	}
	if err := service.NewDealNotesService(h.service.DB()).DeleteNote(uint(noteID), getTargetFirmID(c), c.GetString("role")); err != nil {
		handleLedgerError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ListGlobalCommitmentAlerts handles GET /api/leads/commitments/alerts.
func (h *DealActivityHandler) ListGlobalCommitmentAlerts(c *gin.Context) {
	scope, hasScope := middleware.GetAccessScope(c)
	if !hasScope {
		scope = authz.SystemScope(getTargetFirmID(c))
	}
	items, err := service.NewDealCommitmentsService(h.service.DB()).ListGlobalCommitmentAlertsScoped(scope, c.GetString("role"))
	if err != nil {
		handleLedgerError(c, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

// ListCommitments handles GET /api/leads/products/:id/commitments.
func (h *DealActivityHandler) ListCommitments(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}
	items, err := service.NewDealCommitmentsService(h.service.DB()).ListCommitments(uint(productID), getTargetFirmID(c), c.GetString("role"))
	if err != nil {
		handleLedgerError(c, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

// CreateCommitment handles POST /api/leads/products/:id/commitments.
func (h *DealActivityHandler) CreateCommitment(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product ID"})
		return
	}
	var input struct {
		Title            string `json:"title" binding:"required"`
		DueAt            string `json:"due_at"`
		AssignedToUserID uint   `json:"assigned_to_user_id"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	var due time.Time
	if parsed := parseFlexibleTime(input.DueAt); parsed != nil {
		due = *parsed
	}
	actor := h.actorFromContext(c)
	item, err := service.NewDealCommitmentsService(h.service.DB()).
		CreateCommitment(uint(productID), getTargetFirmID(c), input.Title, due, input.AssignedToUserID, actor)
	if err != nil {
		handleLedgerError(c, err)
		return
	}
	c.JSON(http.StatusCreated, item)
}

// UpdateCommitmentStatus handles PATCH /api/leads/commitments/:commitmentId (supports status change or snooze via due_at / snooze_minutes).
func (h *DealActivityHandler) UpdateCommitmentStatus(c *gin.Context) {
	commitmentID, err := strconv.ParseUint(c.Param("commitmentId"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid commitment ID"})
		return
	}
	var input struct {
		Status        string `json:"status"`
		DueAt         string `json:"due_at"`
		SnoozeMinutes int    `json:"snooze_minutes"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	actor := h.actorFromContext(c)
	svc := service.NewDealCommitmentsService(h.service.DB())

	if input.SnoozeMinutes > 0 {
		newDue := time.Now().UTC().Add(time.Duration(input.SnoozeMinutes) * time.Minute)
		item, err := svc.SnoozeCommitment(uint(commitmentID), getTargetFirmID(c), newDue, actor)
		if err != nil {
			handleLedgerError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
		return
	}
	if strings.TrimSpace(input.DueAt) != "" {
		parsed := parseFlexibleTime(input.DueAt)
		if parsed == nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid due_at timestamp"})
			return
		}
		item, err := svc.SnoozeCommitment(uint(commitmentID), getTargetFirmID(c), *parsed, actor)
		if err != nil {
			handleLedgerError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
		return
	}
	if strings.TrimSpace(input.Status) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "status, due_at, or snooze_minutes is required"})
		return
	}
	item, err := svc.UpdateStatus(uint(commitmentID), getTargetFirmID(c), input.Status, actor)
	if err != nil {
		handleLedgerError(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}

// UpdateLeadNotes updates notes for a lead.
func (h *DealActivityHandler) UpdateLeadNotes(c *gin.Context) {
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

// AddPlatform adds a communication platform record to a lead.
func (h *DealActivityHandler) AddPlatform(c *gin.Context) {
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

// ExportDealDiary handles GET /api/leads/products/:id/diary?mode=external|internal.
func (h *DealActivityHandler) ExportDealDiary(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}
	mode := c.DefaultQuery("mode", "external")
	actor := h.actorFromContext(c)
	pdfBytes, fileName, pack, err := service.GenerateAuditPackPDF(h.service.DB(), uint(productID), getTargetFirmID(c), mode, actor)
	if err != nil {
		handleLedgerError(c, err)
		return
	}

	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", `attachment; filename="`+fileName+`"`)
	if pack != nil {
		c.Header("X-Revoxim-Pack-ID", pack.PackUUID)
		c.Header("X-Revoxim-PDF-SHA256", pack.PDFSHA256)
	}
	c.Data(http.StatusOK, "application/pdf", pdfBytes)
}

// VerifyAuditPack handles public GET /api/public/verify/pack/:packUuid.
func (h *DealActivityHandler) VerifyAuditPack(c *gin.Context) {
	packUUID := strings.TrimSpace(c.Param("packUuid"))
	if packUUID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "pack UUID required"})
		return
	}
	var pack models.DealAuditPack
	if err := h.service.DB().Where("pack_uuid = ?", packUUID).First(&pack).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "audit pack not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"pack_uuid":       pack.PackUUID,
		"mode":            pack.Mode,
		"exported_by":     pack.ExportedByName,
		"exported_at_utc": pack.CreatedAt.UTC(),
		"chain_head_seq":  pack.ChainHeadSeq,
		"chain_head_hash": pack.ChainHeadHash,
		"included_count":  pack.IncludedCount,
		"redacted_count":  pack.RedactedCount,
		"pdf_sha256":      pack.PDFSHA256,
	})
}

func parseFlexibleTime(raw string) *time.Time {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			utc := t.UTC()
			return &utc
		}
	}
	return nil
}
