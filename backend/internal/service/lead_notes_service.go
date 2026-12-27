package service

import (
	"errors"
	"strings"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/service/ledger"

	"gorm.io/gorm"
)

var allowedLeadNoteCategories = map[string]bool{
	models.LeadNoteCategoryPaymentRisk: true,
	models.LeadNoteCategoryPreference:  true,
	models.LeadNoteCategoryInspection:  true,
	models.LeadNoteCategoryGeneral:     true,
}

// LeadNotesService manages author-stamped, categorized, pinnable buyer-wide playbook notes.
type LeadNotesService struct {
	db *gorm.DB
}

// NewLeadNotesService constructs a LeadNotesService backed by db.
func NewLeadNotesService(db *gorm.DB) *LeadNotesService {
	return &LeadNotesService{db: db}
}

func normalizeLeadNoteCategory(c string) string {
	c = strings.ToUpper(strings.TrimSpace(c))
	if allowedLeadNoteCategories[c] {
		return c
	}
	return models.LeadNoteCategoryGeneral
}

func verifyLeadNotesAccess(db *gorm.DB, leadID, firmID uint, role string) (*models.Lead, error) {
	if strings.EqualFold(strings.TrimSpace(role), "buyer") {
		return nil, ledger.ErrForbiddenBuyer
	}
	var lead models.Lead
	if err := db.Where("id = ? AND firm_id = ?", leadID, firmID).First(&lead).Error; err != nil {
		return nil, err
	}
	return &lead, nil
}

// ListNotes returns all buyer-wide playbook & team notes (pinned first, newest first).
func (s *LeadNotesService) ListNotes(leadID, firmID uint, role string) ([]models.LeadNoteEntry, error) {
	if _, err := verifyLeadNotesAccess(s.db, leadID, firmID, role); err != nil {
		return nil, err
	}
	var notes []models.LeadNoteEntry
	if err := s.db.Where("lead_id = ?", leadID).
		Order("is_pinned DESC, created_at DESC").
		Find(&notes).Error; err != nil {
		return nil, err
	}
	return notes, nil
}

// CreateNote inserts a new author-stamped, timestamped note entry for a buyer contact.
func (s *LeadNotesService) CreateNote(leadID, firmID uint, category, body string, isPinned bool, actor ledger.ActorContext) (*models.LeadNoteEntry, error) {
	lead, err := verifyLeadNotesAccess(s.db, leadID, firmID, actor.Role)
	if err != nil {
		return nil, err
	}
	cleanBody := strings.TrimSpace(body)
	if cleanBody == "" {
		return nil, errors.New("note body must not be empty")
	}
	if len(cleanBody) > 2000 {
		return nil, errors.New("note body exceeds 2000 characters")
	}

	now := time.Now().UTC()
	entry := &models.LeadNoteEntry{
		LeadID:       leadID,
		FirmID:       lead.FirmID,
		AuthorUserID: actor.UserID,
		AuthorName:   actor.Name,
		AuthorRole:   actor.Role,
		Category:     normalizeLeadNoteCategory(category),
		Body:         cleanBody,
		IsPinned:     isPinned,
		Version:      1,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.db.Create(entry).Error; err != nil {
		return nil, err
	}
	return entry, nil
}

// UpdateNote modifies a buyer note (body/category/pin state) with optimistic version checking.
func (s *LeadNotesService) UpdateNote(noteID, firmID uint, role, category, body string, isPinned *bool, expectedVersion int) (*models.LeadNoteEntry, error) {
	var existing models.LeadNoteEntry
	if err := s.db.First(&existing, noteID).Error; err != nil {
		return nil, err
	}
	if _, err := verifyLeadNotesAccess(s.db, existing.LeadID, firmID, role); err != nil {
		return nil, err
	}

	cleanBody := strings.TrimSpace(body)
	if cleanBody == "" {
		cleanBody = existing.Body
	}
	if len(cleanBody) > 2000 {
		return nil, errors.New("note body exceeds 2000 characters")
	}
	nextCategory := existing.Category
	if strings.TrimSpace(category) != "" {
		nextCategory = normalizeLeadNoteCategory(category)
	}
	if expectedVersion <= 0 {
		expectedVersion = existing.Version
	}

	updates := map[string]interface{}{
		"body":       cleanBody,
		"category":   nextCategory,
		"version":    expectedVersion + 1,
		"updated_at": time.Now().UTC(),
	}
	if isPinned != nil {
		updates["is_pinned"] = *isPinned
	}

	res := s.db.Model(&models.LeadNoteEntry{}).
		Where("id = ? AND version = ?", noteID, expectedVersion).
		Updates(updates)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, ledger.ErrVersionConflict
	}

	var updated models.LeadNoteEntry
	if err := s.db.First(&updated, noteID).Error; err != nil {
		return nil, err
	}
	return &updated, nil
}

// DeleteNote soft-deletes a buyer note after strict firm & role verification.
func (s *LeadNotesService) DeleteNote(noteID, firmID uint, role string) error {
	var existing models.LeadNoteEntry
	if err := s.db.First(&existing, noteID).Error; err != nil {
		return err
	}
	if _, err := verifyLeadNotesAccess(s.db, existing.LeadID, firmID, role); err != nil {
		return err
	}
	return s.db.Delete(&existing).Error
}
