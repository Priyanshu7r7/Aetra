package repository

import (
	"exim-backend/internal/models"

	"gorm.io/gorm"
)

// LeadRepository encapsulates all database operations for leads.
type LeadRepository struct {
	db *gorm.DB
}

// NewLeadRepository creates a new LeadRepository.
func NewLeadRepository(db *gorm.DB) *LeadRepository {
	return &LeadRepository{db: db}
}

// FindAll returns all leads with their associations.
func (r *LeadRepository) FindAll(firmID uint) ([]models.Lead, error) {
	var leads []models.Lead
	err := r.db.Preload("Products.Documents").Preload("Products.Activities").Preload("Products.StageHistory").Preload("PlatformHistory").Preload("SCOs").Where("firm_id = ?", firmID).Find(&leads).Error
	return leads, err
}

// FindByID returns a single lead by ID with associations.
func (r *LeadRepository) FindByID(firmID uint, id uint) (*models.Lead, error) {
	var lead models.Lead
	err := r.db.Preload("Products.Documents").Preload("Products.Activities").Preload("Products.StageHistory").Preload("PlatformHistory").Preload("SCOs").Where("firm_id = ?", firmID).First(&lead, id).Error
	if err != nil {
		return nil, err
	}
	return &lead, nil
}

// Create inserts a new lead into the database.
func (r *LeadRepository) Create(lead *models.Lead) error {
	return r.db.Create(lead).Error
}

// Update saves changes to an existing lead.
func (r *LeadRepository) Update(lead *models.Lead) error {
	return r.db.Save(lead).Error
}

// CreatePlatformHistory inserts a new platform history entry.
func (r *LeadRepository) CreatePlatformHistory(history *models.PlatformHistory) error {
	return r.db.Create(history).Error
}

// CreateProduct inserts a new product entry for a lead.
func (r *LeadRepository) CreateProduct(product *models.LeadProduct) error {
	var maxDealNumber int
	// Find the current maximum deal number for this lead, including soft-deleted ones to avoid reuse
	r.db.Unscoped().Model(&models.LeadProduct{}).
		Where("lead_id = ?", product.LeadID).
		Select("COALESCE(MAX(deal_number), 0)").
		Scan(&maxDealNumber)

	product.DealNumber = maxDealNumber + 1
	return r.db.Create(product).Error
}

// DeleteProduct removes a product entry by ID.
func (r *LeadRepository) DeleteProduct(firmID uint, id uint) error {
	// Security: Verify the product belongs to a lead owned by this firm
	return r.db.Exec("DELETE FROM lead_products WHERE id = ? AND lead_id IN (SELECT id FROM leads WHERE firm_id = ?)", id, firmID).Error
}

// RestoreProduct removes the soft-delete flag from a specific product.
func (r *LeadRepository) RestoreProduct(firmID uint, id uint) error {
	// Security: Verify ownership before restoring
	return r.db.Unscoped().Model(&models.LeadProduct{}).
		Where("id = ? AND lead_id IN (SELECT id FROM leads WHERE firm_id = ?)", id, firmID).
		UpdateColumn("deleted_at", nil).Error
}

// FindDeletedProducts returns all soft-deleted products for a specific lead.
func (r *LeadRepository) FindDeletedProducts(firmID uint, leadID uint) ([]models.LeadProduct, error) {
	var products []models.LeadProduct
	err := r.db.Unscoped().
		Where("lead_id = ? AND deleted_at IS NOT NULL", leadID).
		Where("lead_id IN (SELECT id FROM leads WHERE firm_id = ?)", firmID).
		Find(&products).Error
	return products, err
}

// UpdateProduct updates an existing product entry.
func (r *LeadRepository) UpdateProduct(product *models.LeadProduct) error {
	return r.db.Model(product).Updates(product).Error
}

// FindProductByID returns a single product by its ID.
func (r *LeadRepository) FindProductByID(id uint) (*models.LeadProduct, error) {
	var product models.LeadProduct
	err := r.db.Preload("Documents").Preload("Activities").Preload("StageHistory").First(&product, id).Error
	if err != nil {
		return nil, err
	}
	return &product, nil
}

// FindAllDeleted returns only soft-deleted leads with their associations.
func (r *LeadRepository) FindAllDeleted(firmID uint) ([]models.Lead, error) {
	var leads []models.Lead
	// We use Unscoped() for both the main query AND the products preload because products can also be soft-deleted.
	err := r.db.Unscoped().
		Where("firm_id = ? AND leads.deleted_at IS NOT NULL", firmID).
		Preload("Products", func(db *gorm.DB) *gorm.DB {
			return db.Unscoped().Preload("Documents").Preload("Activities").Preload("StageHistory")
		}).
		Preload("PlatformHistory").
		Preload("SCOs").
		Where("firm_id = ?", firmID).Find(&leads).Error
	return leads, err
}

// DeleteBulk soft-deletes multiple leads by their IDs.
func (r *LeadRepository) DeleteBulk(firmID uint, ids []uint) error {
	return r.db.Where("firm_id = ?", firmID).Delete(&models.Lead{}, ids).Error
}

// Restore removes the soft-delete flag from a lead.
func (r *LeadRepository) Restore(firmID uint, id uint) error {
	return r.db.Unscoped().Model(&models.Lead{}).Where("firm_id = ? AND id = ?", firmID, id).Update("deleted_at", nil).Error
}

// CreateActivity adds a new communication log for a product.
func (r *LeadRepository) CreateActivity(activity *models.DealActivity) error {
	return r.db.Create(activity).Error
}

// CreateStageHistory adds a record of a product moving to a new stage.
func (r *LeadRepository) CreateStageHistory(history *models.ProductStageHistory) error {
	return r.db.Create(history).Error
}

// DeleteActivity removes an activity log.
func (r *LeadRepository) DeleteActivity(id uint) error {
	return r.db.Delete(&models.DealActivity{}, id).Error
}

// DeletePermanently removes a lead record entirely from the database.
func (r *LeadRepository) DeletePermanently(firmID uint, id uint) error {
	return r.db.Unscoped().Where("firm_id = ?", firmID).Delete(&models.Lead{}, id).Error
}

// EmptyAllDeleted removes all soft-deleted lead records and their associations permanently.
func (r *LeadRepository) EmptyAllDeleted(firmID uint) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		// 1. Find all IDs of the soft-deleted leads
		var leadIDs []uint
		if err := tx.Unscoped().Model(&models.Lead{}).Where("firm_id = ? AND leads.deleted_at IS NOT NULL", firmID).Pluck("id", &leadIDs).Error; err != nil {
			return err
		}

		if len(leadIDs) == 0 {
			return nil
		}

		// 2. Permanently delete all associations for these leads
		// We use Unscoped() for associations that also have soft-delete (like LeadProduct)
		if err := tx.Unscoped().Where("lead_id IN ?", leadIDs).Delete(&models.LeadProduct{}).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Where("lead_id IN ?", leadIDs).Delete(&models.PlatformHistory{}).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Where("lead_id IN ?", leadIDs).Delete(&models.SCO{}).Error; err != nil {
			return err
		}

		// 2.1 Permanently delete product documents for these leads' products
		if err := tx.Unscoped().Exec("DELETE FROM product_documents WHERE product_id IN (SELECT id FROM lead_products WHERE lead_id IN ?)", leadIDs).Error; err != nil {
			return err
		}

		// 3. Permanently delete the leads themselves
		if err := tx.Unscoped().Where("id IN ?", leadIDs).Delete(&models.Lead{}).Error; err != nil {
			return err
		}

		return nil
	})
}

// RestoreAllDeleted removes the soft-delete flag from all leads in the bin.
func (r *LeadRepository) RestoreAllDeleted(firmID uint) error {
	return r.db.Unscoped().Model(&models.Lead{}).Where("firm_id = ? AND leads.deleted_at IS NOT NULL", firmID).UpdateColumn("deleted_at", nil).Error
}

// CreateProductDocument inserts a new document for a product interest.
func (r *LeadRepository) CreateProductDocument(doc *models.ProductDocument) error {
	return r.db.Create(doc).Error
}

// FindDocumentsByProductID returns all documents for a specific product interest.
func (r *LeadRepository) FindDocumentsByProductID(productID uint) ([]models.ProductDocument, error) {
	var docs []models.ProductDocument
	err := r.db.Where("product_id = ?", productID).Find(&docs).Error
	return docs, err
}

// FindDocumentByStage returns a specific document for a product and stage.
func (r *LeadRepository) FindDocumentByStage(productID uint, stage int) (*models.ProductDocument, error) {
	var doc models.ProductDocument
	err := r.db.Where("product_id = ? AND stage = ?", productID, stage).First(&doc).Error
	return &doc, err
}

// DeleteProductDocument removes a document metadata record from the database.
func (r *LeadRepository) DeleteProductDocument(productID uint, stage int) error {
	return r.db.Where("product_id = ? AND stage = ?", productID, stage).Delete(&models.ProductDocument{}).Error
}

// FindLeadByProductID returns the parent lead for a given product ID.
func (r *LeadRepository) FindLeadByProductID(productID uint) (*models.Lead, error) {
	var product models.LeadProduct
	if err := r.db.First(&product, productID).Error; err != nil {
		return nil, err
	}
	var lead models.Lead
	if err := r.db.First(&lead, product.LeadID).Error; err != nil {
		return nil, err
	}
	return &lead, nil
}
