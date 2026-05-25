package service

import (
	"exim-backend/internal/models"
	"gorm.io/gorm"
)

type SearchService struct {
	db *gorm.DB
}

func NewSearchService(db *gorm.DB) *SearchService {
	return &SearchService{db: db}
}

type SearchResults struct {
	Leads     []models.Lead              `json:"leads"`
	Deals     []models.LeadProduct       `json:"deals"`
	Documents []models.GeneratedDocument `json:"documents"`
}

func (s *SearchService) GlobalSearch(firmID uint, query string) (*SearchResults, error) {
	results := &SearchResults{
		Leads:     []models.Lead{},
		Deals:     []models.LeadProduct{},
		Documents: []models.GeneratedDocument{},
	}

	if query == "" {
		return results, nil
	}

	searchPattern := "%" + query + "%"

	// 1. Search Leads
	if err := s.db.Where("firm_id = ?", firmID).
		Where("contact_name ILIKE ? OR email ILIKE ? OR mobile_no ILIKE ? OR product ILIKE ?", searchPattern, searchPattern, searchPattern, searchPattern).
		Limit(10).
		Find(&results.Leads).Error; err != nil {
		return nil, err
	}

	// 2. Search Deals (LeadProducts)
	// We need to join with leads to filter by firmID
	if err := s.db.Joins("JOIN leads ON leads.id = lead_products.lead_id").
		Where("leads.firm_id = ?", firmID).
		Where("product_name ILIKE ? OR destination_country ILIKE ? OR origin_country ILIKE ?", searchPattern, searchPattern, searchPattern).
		Limit(10).
		Find(&results.Deals).Error; err != nil {
		return nil, err
	}

	// 3. Search GeneratedDocuments
	// Follow the chain: GeneratedDocument -> LeadProduct -> Lead -> Firm
	if err := s.db.Table("generated_documents").
		Select("generated_documents.*, lead_products.lead_id as lead_id").
		Joins("JOIN lead_products ON lead_products.id = generated_documents.product_id").
		Joins("JOIN leads ON leads.id = lead_products.lead_id").
		Where("leads.firm_id = ?", firmID).
		Where("generated_documents.doc_number ILIKE ? OR generated_documents.doc_type ILIKE ?", searchPattern, searchPattern).
		Limit(10).
		Find(&results.Documents).Error; err != nil {
		return nil, err
	}

	return results, nil
}
