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

// GetDB returns the underlying gorm.DB instance for complex queries.
func (r *LeadRepository) GetDB() *gorm.DB {
	return r.db
}

// FindAll returns all leads with their associations.
func (r *LeadRepository) FindAll(firmID uint) ([]models.Lead, error) {
	var leads []models.Lead
	err := r.db.Preload("Products.Documents").Preload("Products.Activities").Preload("Products.StageHistory").Preload("Products.Costs").Preload("PlatformHistory").Preload("SCOs").Where("firm_id = ?", firmID).Find(&leads).Error
	return leads, err
}

// FindByID returns a single lead by ID with associations.
func (r *LeadRepository) FindByID(firmID uint, id uint) (*models.Lead, error) {
	var lead models.Lead
	err := r.db.Preload("Products.Documents").Preload("Products.Activities").Preload("Products.StageHistory").Preload("Products.Costs").Preload("PlatformHistory").Preload("SCOs").Where("firm_id = ?", firmID).First(&lead, id).Error
	if err != nil {
		return nil, err
	}
	return &lead, nil
}

// FindByContactInfo checks if a lead already exists in the same firm with the same email or mobile number.
func (r *LeadRepository) FindByContactInfo(firmID uint, email string, mobileNo string) (*models.Lead, error) {
	var lead models.Lead

	query := r.db.Where("firm_id = ?", firmID)

	if email != "" && mobileNo != "" {
		query = query.Where("email = ? OR mobile_no = ?", email, mobileNo)
	} else if email != "" {
		query = query.Where("email = ?", email)
	} else if mobileNo != "" {
		query = query.Where("mobile_no = ?", mobileNo)
	} else {
		return nil, gorm.ErrRecordNotFound
	}

	err := query.First(&lead).Error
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
	return r.db.Where("id = ? AND lead_id IN (SELECT id FROM leads WHERE firm_id = ?)", id, firmID).Delete(&models.LeadProduct{}).Error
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
	err := r.db.Preload("Documents").Preload("Activities").Preload("StageHistory").Preload("Costs").Preload("LcComplianceRecord").First(&product, id).Error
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
		var productIDs []uint
		if err := tx.Unscoped().Model(&models.LeadProduct{}).Where("lead_id IN ?", leadIDs).Pluck("id", &productIDs).Error; err != nil {
			return err
		}

		if len(productIDs) > 0 {
			if err := tx.Unscoped().Where("product_id IN ?", productIDs).Delete(&models.ProductDocument{}).Error; err != nil {
				return err
			}
			if err := tx.Unscoped().Where("product_id IN ?", productIDs).Delete(&models.DealActivity{}).Error; err != nil {
				return err
			}
			if err := tx.Unscoped().Where("product_id IN ?", productIDs).Delete(&models.ProductStageHistory{}).Error; err != nil {
				return err
			}
			if err := tx.Unscoped().Where("product_id IN ?", productIDs).Delete(&models.DealCosts{}).Error; err != nil {
				return err
			}
			if err := tx.Unscoped().Where("product_id IN ?", productIDs).Delete(&models.DealPhaseConfirmation{}).Error; err != nil {
				return err
			}
			if err := tx.Unscoped().Where("product_id IN ?", productIDs).Delete(&models.GeneratedDocument{}).Error; err != nil {
				return err
			}
			if err := tx.Unscoped().Where("deal_product_id IN ?", productIDs).Delete(&models.Notification{}).Error; err != nil {
				return err
			}
			if err := tx.Unscoped().Where("deal_id IN ?", productIDs).Delete(&models.SanctionsScreeningLog{}).Error; err != nil {
				return err
			}
			if err := tx.Unscoped().Where("deal_id IN ?", productIDs).Delete(&models.SanctionsOverride{}).Error; err != nil {
				return err
			}
			if err := tx.Unscoped().Where("deal_id IN ?", productIDs).Delete(&models.ComplianceCertificate{}).Error; err != nil {
				return err
			}
			if err := tx.Unscoped().Where("product_id IN ?", productIDs).Delete(&models.LcComplianceRecord{}).Error; err != nil {
				return err
			}
		}

		if err := tx.Unscoped().Where("lead_id IN ?", leadIDs).Delete(&models.LeadProduct{}).Error; err != nil {
			return err
		}

		if err := tx.Unscoped().Where("lead_id IN ?", leadIDs).Delete(&models.PlatformHistory{}).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Where("lead_id IN ?", leadIDs).Delete(&models.SCO{}).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Where("lead_id IN ?", leadIDs).Delete(&models.SanctionsScreeningLog{}).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Where("lead_id IN ?", leadIDs).Delete(&models.SanctionsOverride{}).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Where("lead_id IN ?", leadIDs).Delete(&models.ComplianceCertificate{}).Error; err != nil {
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

// FindDocumentByID returns a specific document by its primary key.
func (r *LeadRepository) FindDocumentByID(id uint) (*models.ProductDocument, error) {
	var doc models.ProductDocument
	err := r.db.First(&doc, id).Error
	return &doc, err
}

// UpdateProductDocument updates an existing document record.
func (r *LeadRepository) UpdateProductDocument(doc *models.ProductDocument) error {
	return r.db.Save(doc).Error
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

// GetDealCosts returns the cost records for a product, or a default zeroed record if none exists.
func (r *LeadRepository) GetDealCosts(productID uint) (*models.DealCosts, error) {
	var costs models.DealCosts
	err := r.db.Where("product_id = ?", productID).First(&costs).Error
	if err == gorm.ErrRecordNotFound {
		// return a zeroed template
		return &models.DealCosts{
			ProductID: productID,
			Currency:  "USD",
		}, nil
	}
	return &costs, err
}

// UpsertDealCosts saves or updates a product's costs.
func (r *LeadRepository) UpsertDealCosts(costs *models.DealCosts) error {
	var existing models.DealCosts
	err := r.db.Where("product_id = ?", costs.ProductID).First(&existing).Error
	if err == gorm.ErrRecordNotFound {
		return r.db.Create(costs).Error
	} else if err == nil {
		costs.ID = existing.ID
		return r.db.Save(costs).Error
	}
	return err
}

// PermanentDeleteProduct removes a product entry entirely from the database.
func (r *LeadRepository) PermanentDeleteProduct(firmID uint, id uint) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		// Verify ownership
		var count int64
		if err := tx.Unscoped().Table("lead_products").
			Joins("JOIN leads ON leads.id = lead_products.lead_id").
			Where("lead_products.id = ? AND leads.firm_id = ?", id, firmID).
			Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return gorm.ErrRecordNotFound
		}

		// Delete associations
		tx.Unscoped().Where("product_id = ?", id).Delete(&models.ProductDocument{})
		tx.Unscoped().Where("product_id = ?", id).Delete(&models.DealActivity{})
		tx.Unscoped().Where("product_id = ?", id).Delete(&models.ProductStageHistory{})
		tx.Unscoped().Where("product_id = ?", id).Delete(&models.DealCosts{})
		tx.Unscoped().Where("product_id = ?", id).Delete(&models.DealPhaseConfirmation{})
		tx.Unscoped().Where("product_id = ?", id).Delete(&models.GeneratedDocument{})
		tx.Unscoped().Where("deal_product_id = ?", id).Delete(&models.Notification{})

		// Delete the product
		return tx.Unscoped().Delete(&models.LeadProduct{}, id).Error
	})
}

// RestoreAllProducts restores all soft-deleted products for a specific lead.
func (r *LeadRepository) RestoreAllProducts(firmID uint, leadID uint) error {
	// Verify ownership before restoring
	return r.db.Unscoped().Model(&models.LeadProduct{}).
		Where("lead_id = ? AND lead_id IN (SELECT id FROM leads WHERE firm_id = ?)", leadID, firmID).
		UpdateColumn("deleted_at", nil).Error
}

// DeleteAllProducts permanently deletes all archived products for a specific lead.
func (r *LeadRepository) DeleteAllProducts(firmID uint, leadID uint) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		// 1. Find all IDs of the soft-deleted products for this lead
		var productIDs []uint
		if err := tx.Unscoped().Model(&models.LeadProduct{}).
			Joins("JOIN leads ON leads.id = lead_products.lead_id").
			Where("leads.id = ? AND leads.firm_id = ? AND lead_products.deleted_at IS NOT NULL", leadID, firmID).
			Pluck("lead_products.id", &productIDs).Error; err != nil {
			return err
		}

		if len(productIDs) == 0 {
			return nil
		}

		// 2. Permanently delete all associations for these products
		if err := tx.Unscoped().Where("product_id IN ?", productIDs).Delete(&models.ProductDocument{}).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Where("product_id IN ?", productIDs).Delete(&models.DealActivity{}).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Where("product_id IN ?", productIDs).Delete(&models.ProductStageHistory{}).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Where("product_id IN ?", productIDs).Delete(&models.DealCosts{}).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Where("product_id IN ?", productIDs).Delete(&models.DealPhaseConfirmation{}).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Where("product_id IN ?", productIDs).Delete(&models.GeneratedDocument{}).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Where("deal_product_id IN ?", productIDs).Delete(&models.Notification{}).Error; err != nil {
			return err
		}

		// 3. Permanently delete the products themselves
		if err := tx.Unscoped().Where("id IN ?", productIDs).Delete(&models.LeadProduct{}).Error; err != nil {
			return err
		}

		return nil
	})
}

// GetArchiveItems returns all soft-deleted leads and deals for a firm.
func (r *LeadRepository) GetArchiveItems(firmID uint) ([]models.ArchiveItem, error) {
	var items []models.ArchiveItem

	// 1. Get soft-deleted leads
	var leads []models.Lead
	if err := r.db.Unscoped().Where("firm_id = ? AND deleted_at IS NOT NULL", firmID).Find(&leads).Error; err != nil {
		return nil, err
	}
	for _, l := range leads {
		items = append(items, models.ArchiveItem{
			ID:        l.ID,
			Type:      "Lead",
			Name:      l.ContactName,
			DeletedAt: l.DeletedAt.Time,
		})
	}

	// 2. Get soft-deleted products
	var products []models.LeadProduct
	if err := r.db.Unscoped().
		Joins("JOIN leads ON leads.id = lead_products.lead_id").
		Where("leads.firm_id = ? AND lead_products.deleted_at IS NOT NULL", firmID).
		Find(&products).Error; err != nil {
		return nil, err
	}
	for _, p := range products {
		leadID := p.LeadID
		items = append(items, models.ArchiveItem{
			ID:        p.ID,
			Type:      "Deal",
			Name:      p.ProductName,
			ParentID:  &leadID,
			DeletedAt: p.DeletedAt.Time,
		})
	}

	return items, nil
}
