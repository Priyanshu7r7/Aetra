package service

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"
)

// LeadService contains business logic for lead operations.
type LeadService struct {
	repo *repository.LeadRepository
}

// NewLeadService creates a new LeadService.
func NewLeadService(repo *repository.LeadRepository) *LeadService {
	return &LeadService{repo: repo}
}

// GetAllLeads returns all leads.
func (s *LeadService) GetAllLeads(firmID uint) ([]models.Lead, error) {
	return s.repo.FindAll(firmID)
}

// GetLeadByID returns a single lead or an error if not found.
func (s *LeadService) GetLeadByID(firmID uint, id uint) (*models.Lead, error) {
	lead, err := s.repo.FindByID(firmID, id)
	if err != nil {
		return nil, fmt.Errorf("lead with ID %d not found", id)
	}
	return lead, nil
}

// CreateLead validates and creates a new lead with its initial products.
func (s *LeadService) CreateLead(lead *models.Lead) error {
	// Validation
	if lead.ContactName == "" {
		return errors.New("contact name is required")
	}
	if len(lead.Products) == 0 {
		return errors.New("at least one product interest is required")
	}
	if lead.CurrentPlatform == "" {
		return errors.New("current platform is required")
	}

	// Create lead (Products will be created automatically if included in the slice)
	if err := s.repo.Create(lead); err != nil {
		return fmt.Errorf("failed to create lead: %w", err)
	}

	// Create initial platform history entry
	history := &models.PlatformHistory{
		LeadID:   lead.ID,
		Platform: lead.CurrentPlatform,
	}
	if err := s.repo.CreatePlatformHistory(history); err != nil {
		return fmt.Errorf("lead created but failed to save initial platform history: %w", err)
	}

	return nil
}

// AddPlatformHistory adds a new platform entry and updates the lead's current platform.
func (s *LeadService) AddPlatformHistory(firmID uint, leadID uint, platform string) (*models.PlatformHistory, error) {
	if platform == "" {
		return nil, errors.New("platform name is required")
	}

	lead, err := s.repo.FindByID(firmID, leadID)
	if err != nil {
		return nil, fmt.Errorf("lead with ID %d not found", leadID)
	}

	// Update the lead's current platform
	lead.CurrentPlatform = platform
	if err := s.repo.Update(lead); err != nil {
		return nil, fmt.Errorf("failed to update lead platform: %w", err)
	}

	// Create history entry
	history := &models.PlatformHistory{
		LeadID:   lead.ID,
		Platform: platform,
	}
	if err := s.repo.CreatePlatformHistory(history); err != nil {
		return nil, fmt.Errorf("failed to add platform history: %w", err)
	}

	return history, nil
}

// UpdateLeadStatus updates the status, scam reason, remarks, and role for a lead.
func (s *LeadService) UpdateLeadStatus(firmID uint, id uint, status string, reason string, remarks string, role string) (*models.Lead, error) {
	lead, err := s.repo.FindByID(firmID, id)
	if err != nil {
		return nil, fmt.Errorf("lead with ID %d not found", id)
	}

	lead.Status = status
	lead.ScamReason = reason
	lead.Remarks = remarks
	if role != "" {
		lead.LeadRole = role
	}

	if err := s.repo.Update(lead); err != nil {
		return nil, fmt.Errorf("failed to update lead details: %w", err)
	}

	return lead, nil
}

// CreateLeadProduct persists a fully-constructed LeadProduct struct (used by enhanced handler).
func (s *LeadService) CreateLeadProduct(product *models.LeadProduct) error {
	if product.ProductName == "" {
		return errors.New("product name is required")
	}
	return s.repo.CreateProduct(product)
}

// AddLeadProduct adds a new product interest to a lead (legacy simple version).
func (s *LeadService) AddLeadProduct(leadID uint, productName, category, subCategory, destinationPort, specifications, incoterm string) (*models.LeadProduct, error) {
	if productName == "" {
		return nil, errors.New("product name is required")
	}

	product := &models.LeadProduct{
		LeadID:          leadID,
		ProductName:     productName,
		Category:        category,
		SubCategory:     subCategory,
		PipelineStage:   1, // Default stage: RFQ
		DestinationPort: destinationPort,
		Specifications:  specifications,
		Incoterm:        incoterm,
	}

	if err := s.repo.CreateProduct(product); err != nil {
		return nil, fmt.Errorf("failed to add product interest: %w", err)
	}

	return product, nil
}

// RemoveProduct deletes a product entry for a lead.
func (s *LeadService) RemoveProduct(firmID uint, productID uint) error {
	return s.repo.DeleteProduct(firmID, productID)
}

// GetDeletedProductsByLead returns all soft-deleted products for a specific lead.
func (s *LeadService) GetDeletedProductsByLead(firmID uint, leadID uint) ([]models.LeadProduct, error) {
	return s.repo.FindDeletedProducts(firmID, leadID)
}

// RestoreProduct restores a soft-deleted product.
func (s *LeadService) RestoreProduct(firmID uint, productID uint) error {
	return s.repo.RestoreProduct(firmID, productID)
}

// UpdateLeadProduct updates an existing product interest.
func (s *LeadService) UpdateLeadProduct(id uint, name, category, subCategory, destinationPort, specs, incoterm string, stage int) (*models.LeadProduct, error) {
	if name == "" {
		return nil, errors.New("product name is required")
	}

	// Fetch existing product to preserve LeadID and metadata
	product, err := s.repo.FindProductByID(id)
	if err != nil {
		return nil, fmt.Errorf("failed to find product with ID %d: %w", id, err)
	}

	// Update fields
	product.ProductName = name
	product.Category = category
	product.SubCategory = subCategory
	product.DestinationPort = destinationPort
	product.Specifications = specs
	product.Incoterm = incoterm
	if stage > 0 {
		product.PipelineStage = stage
	}

	if err := s.repo.UpdateProduct(product); err != nil {
		return nil, fmt.Errorf("failed to update product interest: %w", err)
	}

	return product, nil
}

// UpdateProductStage updates just the pipeline stage of a product interest and logs history.
func (s *LeadService) UpdateProductStage(id uint, stage int) error {
	product, err := s.repo.FindProductByID(id)
	if err != nil {
		return err
	}
	product.PipelineStage = stage
	if err := s.repo.UpdateProduct(product); err != nil {
		return err
	}

	// Log Stage history for the timeline
	history := &models.ProductStageHistory{
		ProductID: id,
		StageID:   stage,
	}
	return s.repo.CreateStageHistory(history)
}

// UpdateProductRFQ updates the RFQ inquiry details (quantity, quality, duration).
func (s *LeadService) UpdateProductRFQ(id uint, quantity, quality, duration string) error {
	product, err := s.repo.FindProductByID(id)
	if err != nil {
		return err
	}
	product.RfqQuantity = quantity
	product.RfqQuality = quality
	product.RfqDuration = duration
	return s.repo.UpdateProduct(product)
}

// AddProductDocument registers a new official trade document for a product.
func (s *LeadService) AddProductDocument(productID uint, stage int, fileName, filePath string) (*models.ProductDocument, error) {
	doc := &models.ProductDocument{
		ProductID: productID,
		Stage:     stage,
		FileName:  fileName,
		FilePath:  filePath,
	}

	if err := s.repo.CreateProductDocument(doc); err != nil {
		return nil, fmt.Errorf("failed to save product document metadata: %w", err)
	}

	return doc, nil
}

// GetProductDocuments returns all documents for a specific product.
func (s *LeadService) GetProductDocuments(productID uint) ([]models.ProductDocument, error) {
	return s.repo.FindDocumentsByProductID(productID)
}

// DeleteProductDocument removes a document from the database and the file system.
func (s *LeadService) DeleteProductDocument(productID uint, stage int) error {
	doc, err := s.repo.FindDocumentByStage(productID, stage)
	if err != nil {
		return fmt.Errorf("document not found: %w", err)
	}

	// Attempt to delete physical file, but don't fail if it's already missing
	if doc.FilePath != "" {
		_ = os.Remove(doc.FilePath)
	}

	return s.repo.DeleteProductDocument(productID, stage)
}

// BuildProductFilePath returns a structured path for product documents.
func (s *LeadService) BuildProductFilePath(leadID, productID uint, stage int, filename string) string {
	// Structure: uploads/l_1/p_1/s_1/filename
	subDir := fmt.Sprintf("l_%d/p_%d/s_%d", leadID, productID, stage)
	fullPath := filepath.Join("uploads", subDir)
	_ = os.MkdirAll(fullPath, os.ModePerm)
	return filepath.Join(fullPath, filename)
}

// GetLeadProductID returns the LeadID for a product.
func (s *LeadService) GetLeadProductID(productID uint) (uint, error) {
	p, err := s.repo.FindProductByID(productID)
	if err != nil {
		return 0, err
	}
	return p.LeadID, nil
}

// GetDeletedLeads returns all soft-deleted leads.
func (s *LeadService) GetDeletedLeads(firmID uint) ([]models.Lead, error) {
	return s.repo.FindAllDeleted(firmID)
}

// BulkDeleteLeads soft-deletes multiple leads.
func (s *LeadService) BulkDeleteLeads(firmID uint, ids []uint) error {
	if len(ids) == 0 {
		return errors.New("no lead IDs provided for deletion")
	}
	return s.repo.DeleteBulk(firmID, ids)
}

// RestoreLead restores a soft-deleted lead.
func (s *LeadService) RestoreLead(firmID uint, id uint) error {
	return s.repo.Restore(firmID, id)
}

// PermanentDeleteLead hard-deletes a lead.
func (s *LeadService) PermanentDeleteLead(firmID uint, id uint) error {
	return s.repo.DeletePermanently(firmID, id)
}

// EmptyRecycleBin removes all soft-deleted leads permanently.
func (s *LeadService) EmptyRecycleBin(firmID uint) error {
	return s.repo.EmptyAllDeleted(firmID)
}

// UpdateLeadDetails modifies basic contact information and role data for a lead.
func (s *LeadService) UpdateLeadDetails(firmID uint, id uint, name, email, mobileNo, platform, role string) (*models.Lead, error) {
	lead, err := s.repo.FindByID(firmID, id)
	if err != nil {
		return nil, fmt.Errorf("lead with ID %d not found", id)
	}

	lead.ContactName = name
	lead.Email = email
	lead.MobileNo = mobileNo
	lead.CurrentPlatform = platform
	lead.LeadRole = role

	if err := s.repo.Update(lead); err != nil {
		return nil, fmt.Errorf("failed to update lead: %w", err)
	}

	return lead, nil
}

// RestoreRecycleBin removes the soft-delete flag from all leads.
func (s *LeadService) RestoreRecycleBin(firmID uint) error {
	return s.repo.RestoreAllDeleted(firmID)
}

// AddProductActivity logs a new communication update for a product.
func (s *LeadService) AddProductActivity(productID uint, platform, summary string, remarks string, stage int, occurredAt *time.Time) (*models.DealActivity, error) {
	if summary == "" {
		return nil, errors.New("activity summary is required")
	}

	activity := &models.DealActivity{
		ProductID:    productID,
		Platform:     platform,
		Summary:      summary,
		Remarks:      remarks,
		StageID:      uint(stage),
		ActivityType: "Interaction",
		OccurredAt:   occurredAt,
	}

	if err := s.repo.CreateActivity(activity); err != nil {
		return nil, fmt.Errorf("failed to log activity: %w", err)
	}

	return activity, nil
}

// DeleteProductActivity removes a specific activity log.
func (s *LeadService) DeleteProductActivity(id uint) error {
	return s.repo.DeleteActivity(id)
}
