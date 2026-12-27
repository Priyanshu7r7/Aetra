package service

import (
	"exim-backend/internal/authz"
	"exim-backend/internal/models"
)

func (s *LeadService) GetAllLeadsScoped(scope authz.AccessScope) ([]models.Lead, error) {
	return s.repo.FindAllScoped(scope)
}

func (s *LeadService) GetAllLeadsForContactsScoped(scope authz.AccessScope) ([]models.Lead, error) {
	return s.repo.FindAllForContactsScoped(scope)
}

func (s *LeadService) GetAllLeadsMinimalScoped(scope authz.AccessScope) ([]models.LeadMinimalItem, error) {
	return s.repo.FindAllMinimalScoped(scope)
}

func (s *LeadService) GetLeadByIDScoped(scope authz.AccessScope, id uint) (*models.Lead, error) {
	return s.repo.FindByIDScoped(scope, id)
}

func (s *LeadService) ResolveDealRefScoped(scope authz.AccessScope, dealRef string) (*models.ResolvedDealRef, error) {
	return s.repo.ResolveDealRefScoped(scope, dealRef)
}

func (s *LeadService) ListLeadDealsPageScoped(scope authz.AccessScope, leadID uint, statusFilter, search string, page, limit int) (*models.LeadDealsPageResult, error) {
	return s.repo.ListLeadDealsPageScoped(scope, leadID, statusFilter, search, page, limit)
}

func (s *LeadService) GetDeletedLeadsScoped(scope authz.AccessScope) ([]models.Lead, error) {
	return s.repo.FindAllDeletedScoped(scope)
}

func (s *LeadService) GetArchiveItemsScoped(scope authz.AccessScope) ([]models.ArchiveItem, error) {
	return s.repo.GetArchiveItemsScoped(scope)
}
