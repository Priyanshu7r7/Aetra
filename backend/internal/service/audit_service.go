package service

import (
	"exim-backend/internal/models"
	"exim-backend/internal/repository"
)

type AuditService interface {
	GetLogs(firmID *uint, userID *uint, action string, page, limit int) ([]models.AuditLog, int64, error)
}

type auditService struct {
	auditRepo repository.AuditRepository
}

func NewAuditService(auditRepo repository.AuditRepository) AuditService {
	return &auditService{auditRepo: auditRepo}
}

func (s *auditService) GetLogs(firmID *uint, userID *uint, action string, page, limit int) ([]models.AuditLog, int64, error) {
	// Add business logic/validation if needed
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 50 // cap limit at 100
	}
	return s.auditRepo.GetLogs(firmID, userID, action, page, limit)
}
