package repository

import (
	"time"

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

// UpdateFilePath sets the file_path for a generated document after PDF rendering.
func (r *GeneratedDocRepository) UpdateFilePath(id uint, filePath string) error {
	return r.db.Model(&models.GeneratedDocument{}).Where("id = ?", id).Update("file_path", filePath).Error
}

// UpdateSentStatus marks the document as sent via email and explicitly updates the tracking headers.
func (r *GeneratedDocRepository) UpdateSentStatus(id uint, sentToEmail string, sentAt *time.Time) error {
	return r.db.Model(&models.GeneratedDocument{}).Where("id = ?", id).Updates(map[string]interface{}{
		"sent_to_email": sentToEmail,
		"sent_at":       sentAt,
	}).Error
}

// GetNextSequence safely gets and increments the next document sequence inside a transaction.
func (r *GeneratedDocRepository) GetNextSequence(firmID uint, docType string) (int, error) {
	var nextSeq int
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var seq models.DocumentSequence
		// Fetch with Row-Level Lock
		if err := tx.Set("gorm:query_option", "FOR UPDATE").
			Where("firm_id = ? AND doc_type = ?", firmID, docType).
			First(&seq).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				// Initialize if none exists
				seq = models.DocumentSequence{
					FirmID:             firmID,
					DocType:            docType,
					LastSequenceNumber: 1,
				}
				if err := tx.Create(&seq).Error; err != nil {
					return err
				}
				nextSeq = 1
				return nil
			}
			return err
		}

		// Increment sequence securely
		seq.LastSequenceNumber++
		if err := tx.Save(&seq).Error; err != nil {
			return err
		}
		nextSeq = seq.LastSequenceNumber
		return nil
	})

	return nextSeq, err
}
