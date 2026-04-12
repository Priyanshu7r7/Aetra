package repository

import (
	"exim-backend/internal/models"

	"gorm.io/gorm"
)

type GeneratedDocRepository struct {
	db *gorm.DB
}

func NewGeneratedDocRepository(db *gorm.DB) *GeneratedDocRepository {
	return &GeneratedDocRepository{db: db}
}

// Create inserts a new generated document record.
func (r *GeneratedDocRepository) Create(doc *models.GeneratedDocument) error {
	return r.db.Create(doc).Error
}

// FindByProductID returns all generated docs for a specific deal/product.
func (r *GeneratedDocRepository) FindByProductID(productID uint) ([]models.GeneratedDocument, error) {
	var docs []models.GeneratedDocument
	if err := r.db.Where("product_id = ?", productID).Order("created_at desc").Find(&docs).Error; err != nil {
		return nil, err
	}
	return docs, nil
}

// FindByID returns a single generated document.
func (r *GeneratedDocRepository) FindByID(id uint) (*models.GeneratedDocument, error) {
	var doc models.GeneratedDocument
	if err := r.db.First(&doc, id).Error; err != nil {
		return nil, err
	}
	return &doc, nil
}

// FindLatestByType returns the latest version of a given doc type for a product.
func (r *GeneratedDocRepository) FindLatestByType(productID uint, docType string) (*models.GeneratedDocument, error) {
	var doc models.GeneratedDocument
	if err := r.db.Where("product_id = ? AND doc_type = ?", productID, docType).
		Order("doc_version desc").First(&doc).Error; err != nil {
		return nil, err
	}
	return &doc, nil
}

// GetNextVersion returns the next version number for a doc type.
func (r *GeneratedDocRepository) GetNextVersion(productID uint, docType string) int {
	var maxVersion int
	r.db.Model(&models.GeneratedDocument{}).
		Where("product_id = ? AND doc_type = ?", productID, docType).
		Select("COALESCE(MAX(doc_version), 0)").Scan(&maxVersion)
	return maxVersion + 1
}

// Delete removes a generated document by ID.
func (r *GeneratedDocRepository) Delete(id uint) error {
	return r.db.Delete(&models.GeneratedDocument{}, id).Error
}

// UpdateStatus updates the status of a document (draft→final).
func (r *GeneratedDocRepository) UpdateStatus(id uint, status string) error {
	return r.db.Model(&models.GeneratedDocument{}).Where("id = ?", id).Update("status", status).Error
}
