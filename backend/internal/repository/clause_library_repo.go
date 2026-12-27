package repository

import (
	"exim-backend/internal/models"

	"gorm.io/gorm"
)

type ClauseLibraryRepository struct {
	db *gorm.DB
}

func NewClauseLibraryRepository(db *gorm.DB) *ClauseLibraryRepository {
	return &ClauseLibraryRepository{db: db}
}

func (r *ClauseLibraryRepository) GetClausesByFirm(firmID uint) ([]models.ClauseLibrary, error) {
	var clauses []models.ClauseLibrary
	err := r.db.Where("firm_id = ?", firmID).Order("created_at desc").Find(&clauses).Error
	return clauses, err
}

func (r *ClauseLibraryRepository) CreateClause(clause *models.ClauseLibrary) error {
	return r.db.Create(clause).Error
}

func (r *ClauseLibraryRepository) UpdateClause(clause *models.ClauseLibrary) error {
	res := r.db.Model(&models.ClauseLibrary{}).
		Where("id = ? AND firm_id = ?", clause.ID, clause.FirmID).
		Updates(map[string]any{
			"clause_title": clause.ClauseTitle,
			"content_html": clause.ContentHTML,
			"category":     clause.Category,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return r.db.Where("id = ? AND firm_id = ?", clause.ID, clause.FirmID).First(clause).Error
}

func (r *ClauseLibraryRepository) DeleteClause(id uint, firmID uint) error {
	res := r.db.Where("id = ? AND firm_id = ?", id, firmID).Delete(&models.ClauseLibrary{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
