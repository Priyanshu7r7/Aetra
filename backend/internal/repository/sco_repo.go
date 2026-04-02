package repository

import (
	"exim-backend/internal/models"

	"gorm.io/gorm"
)

// SCORepository encapsulates all database operations for SCOs.
type SCORepository struct {
	db *gorm.DB
}

// NewSCORepository creates a new SCORepository.
func NewSCORepository(db *gorm.DB) *SCORepository {
	return &SCORepository{db: db}
}

// Create inserts a new SCO record into the database.
func (r *SCORepository) Create(sco *models.SCO) error {
	return r.db.Create(sco).Error
}
