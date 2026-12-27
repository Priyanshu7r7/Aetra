package service

import (
	"errors"
	"strings"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/service/ledger"

	"gorm.io/gorm"
)

var allowedNoteCategories = map[string]bool{
	models.NoteCategoryCommercial: true,
	models.NoteCategoryBankingLC:  true,
	models.NoteCategoryCompliance: true,
	models.NoteCategoryLogistics:  true,
	models.NoteCategoryRisk:       true,
	models.NoteCategoryGeneral:    true,
}

// DealNotesService manages multi-author categorized internal deal notes with optimistic locking.
type DealNotesService struct {
	db *gorm.DB
}

// NewDealNotesService creates a DealNotesService instance.
func NewDealNotesService(db *gorm.DB) *DealNotesService {
	return &DealNotesService{db: db}
}

func normalizeNoteCategory(c string) string {
	c = strings.ToUpper(strings.TrimSpace(c))
	if allowedNoteCategories[c] {
		return c
	}
	return models.NoteCategoryGeneral
}

func normalizeNoteVisibility(v string) string {
	v = strings.ToUpper(strings.TrimSpace(v))
	if v == models.VisibilityAuditEligible {
		return models.VisibilityAuditEligible
	}
	return models.VisibilityTeamInternal
}

// ListNotes returns all team notes for a deal (pinned first, newest first). Buyers are strictly blocked.
func (s *DealNotesService) ListNotes(productID, firmID uint, role string) ([]models.DealNoteEntry, error) {
	if _, _, err := ledger.VerifyDealOwnership(s.db, productID, firmID, role, true); err != nil {
		return nil, err
	}
	var notes []models.DealNoteEntry
	if err := s.db.Where("product_id = ?", productID).
		Order("is_pinned DESC, created_at DESC").
		Find(&notes).Error; err != nil {
		return nil, err
	}
	return notes, nil
}

// CreateNote inserts a new authored note entry inside deal_note_entries.
func (s *DealNotesService) CreateNote(productID, firmID uint, category, body, visibility string, isPinned bool, actor ledger.ActorContext) (*models.DealNoteEntry, error) {
	_, lead, err := ledger.VerifyDealOwnership(s.db, productID, firmID, actor.Role, true)
	if err != nil {
		return nil, err
	}
	cleanBody := strings.TrimSpace(body)
	if cleanBody == "" {
		return nil, errors.New("note body must not be empty")
	}
	if len(cleanBody) > 4000 {
		return nil, errors.New("note body exceeds 4000 characters")
	}

	now := time.Now().UTC()
	entry := &models.DealNoteEntry{
		ProductID:    productID,
		FirmID:       lead.FirmID,
		AuthorUserID: actor.UserID,
		AuthorName:   actor.Name,
		AuthorRole:   actor.Role,
		Category:     normalizeNoteCategory(category),
		Body:         cleanBody,
		IsPinned:     isPinned,
		Visibility:   normalizeNoteVisibility(visibility),
		Version:      1,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.db.Create(entry).Error; err != nil {
		return nil, err
	}
	return entry, nil
}

// UpdateNote modifies a note using optimistic concurrency control (version match).
// Returns ledger.ErrVersionConflict if another user saved a newer version first.
func (s *DealNotesService) UpdateNote(noteID, firmID uint, role, category, body, visibility string, isPinned *bool, expectedVersion int) (*models.DealNoteEntry, error) {
	var existing models.DealNoteEntry
	if err := s.db.First(&existing, noteID).Error; err != nil {
		return nil, err
	}
	if _, _, err := ledger.VerifyDealOwnership(s.db, existing.ProductID, firmID, role, true); err != nil {
		return nil, err
	}
	cleanBody := strings.TrimSpace(body)
	if cleanBody == "" {
		return nil, errors.New("note body must not be empty")
	}
	if expectedVersion <= 0 {
		expectedVersion = existing.Version
	}

	updates := map[string]interface{}{
		"body":       cleanBody,
		"category":   normalizeNoteCategory(category),
		"visibility": normalizeNoteVisibility(visibility),
		"version":    expectedVersion + 1,
		"updated_at": time.Now().UTC(),
	}
	if isPinned != nil {
		updates["is_pinned"] = *isPinned
	}

	res := s.db.Model(&models.DealNoteEntry{}).
		Where("id = ? AND version = ?", noteID, expectedVersion).
		Updates(updates)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, ledger.ErrVersionConflict
	}

	var updated models.DealNoteEntry
	if err := s.db.First(&updated, noteID).Error; err != nil {
		return nil, err
	}
	return &updated, nil
}

// DeleteNote soft-deletes a team note after strict ownership and role validation.
func (s *DealNotesService) DeleteNote(noteID, firmID uint, role string) error {
	var existing models.DealNoteEntry
	if err := s.db.First(&existing, noteID).Error; err != nil {
		return err
	}
	if _, _, err := ledger.VerifyDealOwnership(s.db, existing.ProductID, firmID, role, true); err != nil {
		return err
	}
	return s.db.Delete(&existing).Error
}
