package repository

import (
	"exim-backend/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SpaClauseRepository struct {
	db *gorm.DB
}

func NewSpaClauseRepository(db *gorm.DB) *SpaClauseRepository {
	return &SpaClauseRepository{db: db}
}

func (r *SpaClauseRepository) DB() *gorm.DB {
	return r.db
}

func (r *SpaClauseRepository) GetOverridesByProduct(productID uint) ([]models.SpaClauseOverride, error) {
	var overrides []models.SpaClauseOverride
	err := r.db.Where("product_id = ?", productID).Find(&overrides).Error
	return overrides, err
}

func (r *SpaClauseRepository) GetOverride(productID uint, clauseKey string) (*models.SpaClauseOverride, error) {
	var override models.SpaClauseOverride
	err := r.db.Where("product_id = ? AND clause_key = ?", productID, clauseKey).First(&override).Error
	if err != nil {
		return nil, err
	}
	return &override, nil
}

func (r *SpaClauseRepository) UpsertOverride(override *models.SpaClauseOverride) error {
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "product_id"}, {Name: "clause_key"}},
		DoUpdates: clause.AssignmentColumns([]string{"content_html", "clause_title", "is_default", "updated_at"}),
	}).Create(override).Error
}

func (r *SpaClauseRepository) DeleteOverride(productID uint, clauseKey string) error {
	return r.db.Where("product_id = ? AND clause_key = ?", productID, clauseKey).Delete(&models.SpaClauseOverride{}).Error
}
