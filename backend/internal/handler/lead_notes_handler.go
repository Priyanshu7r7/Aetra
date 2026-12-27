package handler

import (
	"net/http"
	"strconv"

	"exim-backend/internal/service"
	"exim-backend/internal/service/ledger"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// LeadNotesHandler handles buyer-wide Playbook & author-stamped team note endpoints.
type LeadNotesHandler struct {
	db *gorm.DB
}

// NewLeadNotesHandler constructs a LeadNotesHandler backed by db.
func NewLeadNotesHandler(db *gorm.DB) *LeadNotesHandler {
	return &LeadNotesHandler{db: db}
}

func (h *LeadNotesHandler) actorFromContext(c *gin.Context) ledger.ActorContext {
	return ledger.ResolveActorFromDB(h.db, getTargetUserID(c), getTargetFirmID(c), c.GetString("role"), ledger.SourceUserUI, c.ClientIP())
}

// ListNotes handles GET /api/leads/:id/notes.
func (h *LeadNotesHandler) ListNotes(c *gin.Context) {
	leadID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}
	notes, err := service.NewLeadNotesService(h.db).ListNotes(uint(leadID), getTargetFirmID(c), c.GetString("role"))
	if err != nil {
		handleLedgerError(c, err)
		return
	}
	c.JSON(http.StatusOK, notes)
}

// CreateNote handles POST /api/leads/:id/notes.
func (h *LeadNotesHandler) CreateNote(c *gin.Context) {
	leadID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead ID"})
		return
	}
	var input struct {
		Category string `json:"category"`
		Body     string `json:"body" binding:"required"`
		IsPinned bool   `json:"is_pinned"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	note, err := service.NewLeadNotesService(h.db).
		CreateNote(uint(leadID), getTargetFirmID(c), input.Category, input.Body, input.IsPinned, h.actorFromContext(c))
	if err != nil {
		handleLedgerError(c, err)
		return
	}
	c.JSON(http.StatusCreated, note)
}

// UpdateNote handles PATCH /api/leads/buyer-notes/:noteId.
func (h *LeadNotesHandler) UpdateNote(c *gin.Context) {
	noteID, err := strconv.ParseUint(c.Param("noteId"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid note ID"})
		return
	}
	var input struct {
		Category string `json:"category"`
		Body     string `json:"body"`
		IsPinned *bool  `json:"is_pinned"`
		Version  int    `json:"version"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	updated, err := service.NewLeadNotesService(h.db).
		UpdateNote(uint(noteID), getTargetFirmID(c), c.GetString("role"), input.Category, input.Body, input.IsPinned, input.Version)
	if err != nil {
		handleLedgerError(c, err)
		return
	}
	c.JSON(http.StatusOK, updated)
}

// DeleteNote handles DELETE /api/leads/buyer-notes/:noteId.
func (h *LeadNotesHandler) DeleteNote(c *gin.Context) {
	noteID, err := strconv.ParseUint(c.Param("noteId"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid note ID"})
		return
	}
	if err := service.NewLeadNotesService(h.db).DeleteNote(uint(noteID), getTargetFirmID(c), c.GetString("role")); err != nil {
		handleLedgerError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
