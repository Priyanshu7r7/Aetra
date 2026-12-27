package service

import (
	"exim-backend/internal/models"
	"exim-backend/internal/repository"
)

type ClauseLibraryService struct {
	repo *repository.ClauseLibraryRepository
}

func NewClauseLibraryService(repo *repository.ClauseLibraryRepository) *ClauseLibraryService {
	return &ClauseLibraryService{repo: repo}
}

func (s *ClauseLibraryService) GetClausesByFirm(firmID uint) ([]models.ClauseLibrary, error) {
	return s.repo.GetClausesByFirm(firmID)
}

func (s *ClauseLibraryService) CreateClause(clause *models.ClauseLibrary) error {
	return s.repo.CreateClause(clause)
}

func (s *ClauseLibraryService) UpdateClause(clause *models.ClauseLibrary) error {
	return s.repo.UpdateClause(clause)
}

func (s *ClauseLibraryService) DeleteClause(id uint, firmID uint) error {
	return s.repo.DeleteClause(id, firmID)
}
