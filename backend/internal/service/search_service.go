package service

import (
	"strconv"
	"strings"

	"exim-backend/internal/authz"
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

// GlobalSearch remains as a firm-scoped wrapper for unrestricted callers.
func (s *SearchService) GlobalSearch(firmID uint, query string) (*SearchResults, error) {
	return s.GlobalSearchScoped(authz.SystemScope(firmID), query)
}

// GlobalSearchScoped enforces AccessScope across leads (shared-lead rule), deals,
// and generated documents, and redacts unit cost fields when HideCosts applies.
func (s *SearchService) GlobalSearchScoped(scope authz.AccessScope, query string) (*SearchResults, error) {
	results := &SearchResults{
		Leads:     []models.Lead{},
		Deals:     []models.LeadProduct{},
		Documents: []models.GeneratedDocument{},
	}

	if query == "" || scope.IsDenied() {
		return results, nil
	}

	searchPattern := "%" + query + "%"

	// 1. Search Leads (shared-lead rule so owners of reassigned deals still find the buyer)
	leadQuery := authz.ApplySharedLeadScope(s.db.Table("leads l").Select("l.*"), scope, "l").
		Where("l.deleted_at IS NULL").
		Where("l.organization_name ILIKE ? OR l.contact_name ILIKE ? OR l.email ILIKE ? OR l.mobile_no ILIKE ? OR l.product ILIKE ?", searchPattern, searchPattern, searchPattern, searchPattern, searchPattern).
		Limit(10)
	if err := leadQuery.Find(&results.Leads).Error; err != nil {
		return nil, err
	}

	// 2. Search Deals (LeadProducts) — supports product, route, PO ref, and DEAL-005 / #5 / 5 codes.
	type dealWithLeadPub struct {
		models.LeadProduct
		LeadPublicID string `gorm:"column:lead_public_id"`
		BuyerName    string `gorm:"column:buyer_name"`
	}
	normQuery := strings.ToLower(strings.TrimSpace(query))
	strippedCode := normQuery
	for _, prefix := range []string{"deal-", "deal ", "deal", "dl-", "dl", "#"} {
		if strings.HasPrefix(strippedCode, prefix) {
			strippedCode = strings.TrimSpace(strings.TrimPrefix(strippedCode, prefix))
			break
		}
	}
	strippedCode = strings.TrimLeft(strippedCode, "0")
	dealQuery := s.db.Table("lead_products lp").
		Select("lp.*, l.public_id AS lead_public_id, COALESCE(NULLIF(l.organization_name, ''), l.contact_name) AS buyer_name").
		Joins("JOIN leads l ON l.id = lp.lead_id AND l.deleted_at IS NULL").
		Where("lp.deleted_at IS NULL")
	dealQuery = authz.ApplyDealScope(dealQuery, scope, "l", "lp")

	if dealNum, err := strconv.Atoi(strippedCode); err == nil && dealNum > 0 {
		dealQuery = dealQuery.Where(
			"lp.product_name ILIKE ? OR lp.destination_country ILIKE ? OR lp.origin_country ILIKE ? OR lp.purchase_order_ref ILIKE ? OR lp.deal_number = ?",
			searchPattern, searchPattern, searchPattern, searchPattern, dealNum,
		)
	} else {
		dealQuery = dealQuery.Where(
			"lp.product_name ILIKE ? OR lp.destination_country ILIKE ? OR lp.origin_country ILIKE ? OR lp.purchase_order_ref ILIKE ?",
			searchPattern, searchPattern, searchPattern, searchPattern,
		)
	}

	var dealRows []dealWithLeadPub
	if err := dealQuery.Limit(10).Find(&dealRows).Error; err != nil {
		return nil, err
	}
	hideCosts := !scope.CanViewCosts()
	for _, r := range dealRows {
		r.LeadProduct.LeadPublicID = r.LeadPublicID
		r.LeadProduct.BuyerName = r.BuyerName
		if hideCosts {
			r.LeadProduct.EstimatedUnitCost = 0
			r.LeadProduct.UnitCostCurrency = ""
		}
		results.Deals = append(results.Deals, r.LeadProduct)
	}

	// 3. Search GeneratedDocuments via parent deal ownership
	docQuery := s.db.Table("generated_documents gd").
		Select("gd.*, lp.lead_id as lead_id").
		Joins("JOIN lead_products lp ON lp.id = gd.product_id AND lp.deleted_at IS NULL").
		Joins("JOIN leads l ON l.id = lp.lead_id AND l.deleted_at IS NULL").
		Where("gd.deleted_at IS NULL").
		Where("gd.doc_number ILIKE ? OR gd.doc_type ILIKE ?", searchPattern, searchPattern)
	docQuery = authz.ApplyDealScope(docQuery, scope, "l", "lp")
	if err := docQuery.Limit(10).Find(&results.Documents).Error; err != nil {
		return nil, err
	}

	return results, nil
}
