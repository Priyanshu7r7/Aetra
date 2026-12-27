package service

import (
	"exim-backend/internal/models"
	"exim-backend/internal/repository"

	"gorm.io/gorm"
)

type SpaClauseService struct {
	repo *repository.SpaClauseRepository
}

func NewSpaClauseService(repo *repository.SpaClauseRepository) *SpaClauseService {
	return &SpaClauseService{repo: repo}
}

func (s *SpaClauseService) DB() *gorm.DB {
	return s.repo.DB()
}

func (s *SpaClauseService) GetOverridesByProduct(productID uint) ([]models.SpaClauseOverride, error) {
	return s.repo.GetOverridesByProduct(productID)
}

func (s *SpaClauseService) UpsertOverride(override *models.SpaClauseOverride) error {
	return s.repo.UpsertOverride(override)
}

func (s *SpaClauseService) DeleteOverride(productID uint, clauseKey string) error {
	return s.repo.DeleteOverride(productID, clauseKey)
}
