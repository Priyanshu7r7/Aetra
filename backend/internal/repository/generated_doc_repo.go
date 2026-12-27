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

// DB returns the underlying gorm.DB instance
func (r *GeneratedDocRepository) DB() *gorm.DB {
	return r.db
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

// DocumentVersionDTO represents a lightweight version of a document.
type DocumentVersionDTO struct {
	ID           uint       `json:"id"`
	Version      int        `json:"version"`
	Status       string     `json:"status"`
	DocNumber    string     `json:"doc_number"`
	ShipmentID   *uint      `json:"shipment_id,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	FinalizedAt  *time.Time `json:"finalized_at"`
	SupersededAt *time.Time `json:"superseded_at"`
	SupersededBy *uint      `json:"superseded_by"`
}

// FindVersionsByDealAndType returns lightweight version history for a deal, doctype, and specific shipment.
// Handles SQL three-valued logic null safety: when shipmentID == nil, filters shipment_id IS NULL for master docs.
func (r *GeneratedDocRepository) FindVersionsByDealAndType(productID uint, docType string, shipmentID *uint) ([]DocumentVersionDTO, error) {
	var versions []DocumentVersionDTO
	query := r.db.Model(&models.GeneratedDocument{}).
		Select("id, version, status, doc_number, shipment_id, created_at, finalized_at, superseded_at, superseded_by").
		Where("product_id = ? AND doc_type = ? AND status IN (?, ?, ?, ?, ?)",
			productID, docType, "draft", "final", "finalized", "superseded", "superseded_draft")

	if shipmentID != nil {
		query = query.Where("shipment_id = ?", *shipmentID)
	} else {
		query = query.Where("shipment_id IS NULL")
	}

	err := query.Order("version DESC").Find(&versions).Error
	return versions, err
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
		Order("version desc").First(&doc).Error; err != nil {
		return nil, err
	}
	return &doc, nil
}

// FindMostRecentActive returns the latest active (draft or finalized) doc of a given type,
// scoped to a specific shipment. If shipmentID is nil, only master-level docs (shipment_id IS NULL) are matched.
func (r *GeneratedDocRepository) FindMostRecentActive(productID uint, docType string, shipmentID *uint) (*models.GeneratedDocument, error) {
	var doc models.GeneratedDocument
	query := r.db.Where("product_id = ? AND doc_type = ? AND status IN (?, ?)", productID, docType, "draft", "finalized")
	if shipmentID != nil {
		query = query.Where("shipment_id = ?", *shipmentID)
	} else {
		query = query.Where("shipment_id IS NULL")
	}
	if err := query.Order("version desc").First(&doc).Error; err != nil {
		return nil, err
	}
	return &doc, nil
}

// GetNextVersion returns the next version number for a doc type, scoped to a specific shipment.
func (r *GeneratedDocRepository) GetNextVersion(productID uint, docType string, shipmentID *uint) int {
	var maxVersion int
	query := r.db.Model(&models.GeneratedDocument{}).
		Where("product_id = ? AND doc_type = ?", productID, docType)
	if shipmentID != nil {
		query = query.Where("shipment_id = ?", *shipmentID)
	} else {
		query = query.Where("shipment_id IS NULL")
	}
	query.Select("COALESCE(MAX(version), 0)").Scan(&maxVersion)
	return maxVersion + 1
}

// Delete removes a generated document by ID.
func (r *GeneratedDocRepository) Delete(id uint) error {
	return r.db.Delete(&models.GeneratedDocument{}, id).Error
}

// UpdateStatus updates the status of a document (e.g., draft→finalized).
func (r *GeneratedDocRepository) UpdateStatus(id uint, status string) error {
	return r.db.Model(&models.GeneratedDocument{}).Where("id = ?", id).Update("status", status).Error
}

// Updates applies multiple changes to a document (used for versioning).
func (r *GeneratedDocRepository) Updates(id uint, data map[string]interface{}) error {
	return r.db.Model(&models.GeneratedDocument{}).Where("id = ?", id).Updates(data).Error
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
