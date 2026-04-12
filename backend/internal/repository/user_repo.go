package repository

import (
	"exim-backend/internal/models"

	"gorm.io/gorm"
)

type UserRepository struct {
	db *gorm.DB
}

func NewUserRepository(db *gorm.DB) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) FindByEmail(email string) (*models.User, error) {
	var user models.User
	if err := r.db.Where("email = ?", email).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *UserRepository) Create(user *models.User) error {
	return r.db.Create(user).Error
}

func (r *UserRepository) FindByID(id uint) (*models.User, error) {
	var user models.User
	if err := r.db.First(&user, id).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

// FindAll returns all users (for super_admin monitoring).
func (r *UserRepository) FindAll() ([]models.User, error) {
	var users []models.User
	if err := r.db.Find(&users).Error; err != nil {
		return nil, err
	}
	return users, nil
}

// FindByRole returns all users with a specific role.
func (r *UserRepository) FindByRole(role string) ([]models.User, error) {
	var users []models.User
	if err := r.db.Where("role = ?", role).Find(&users).Error; err != nil {
		return nil, err
	}
	return users, nil
}

// FindByCreatedBy returns all users created by a specific parent user.
func (r *UserRepository) FindByCreatedBy(creatorID uint) ([]models.User, error) {
	var users []models.User
	if err := r.db.Where("created_by_id = ?", creatorID).Find(&users).Error; err != nil {
		return nil, err
	}
	return users, nil
}

// FindByFirmID returns all users belonging to a specific firm.
func (r *UserRepository) FindByFirmID(firmID uint) ([]models.User, error) {
	var users []models.User
	if err := r.db.Where("firm_id = ?", firmID).Find(&users).Error; err != nil {
		return nil, err
	}
	return users, nil
}
// Delete removes a user by ID.
func (r *UserRepository) Delete(id uint) error {
	return r.db.Delete(&models.User{}, id).Error
}
