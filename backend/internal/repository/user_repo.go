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

// GetDB returns the underlying gorm DB instance.
func (r *UserRepository) GetDB() *gorm.DB {
	return r.db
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

func (r *UserRepository) Update(user *models.User) error {
	return r.db.Save(user).Error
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

// FindPlatformTenants returns all top-level platform accounts (firm owners and individuals).
func (r *UserRepository) FindPlatformTenants() ([]models.User, error) {
	var users []models.User
	if err := r.db.Where("role IN ?", []string{"firm_owner", "individual"}).Find(&users).Error; err != nil {
		return nil, err
	}
	return users, nil
}

// FindByCreatedBy returns all users created by a specific parent user (audit only).
func (r *UserRepository) FindByCreatedBy(creatorID uint) ([]models.User, error) {
	var users []models.User
	if err := r.db.Where("created_by_id = ?", creatorID).Find(&users).Error; err != nil {
		return nil, err
	}
	return users, nil
}

// FindByManager returns all active team members directly reporting to managerID.
func (r *UserRepository) FindByManager(managerID uint) ([]models.User, error) {
	var users []models.User
	if err := r.db.Where("manager_id = ? AND deleted_at IS NULL AND LOWER(role) IN ('manager', 'employee')", managerID).Find(&users).Error; err != nil {
		return nil, err
	}
	return users, nil
}

// FindActiveByFirm returns all active team sub-users belonging to firmID (excludes buyers).
func (r *UserRepository) FindActiveByFirm(firmID uint) ([]models.User, error) {
	var users []models.User
	if err := r.db.Where("firm_id = ? AND deleted_at IS NULL AND LOWER(role) IN ('manager', 'employee')", firmID).Find(&users).Error; err != nil {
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

// PurgeFirmData performs a hard delete of a user and all their associated data across the platform.
func (r *UserRepository) PurgeFirmData(id uint) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		// 1. Delete associated Leads
		if err := tx.Unscoped().Where("firm_id = ? OR user_id = ?", id, id).Delete(&models.Lead{}).Error; err != nil {
			return err
		}

		// 2. Delete the FirmProfile
		if err := tx.Unscoped().Where("user_id = ?", id).Delete(&models.FirmProfile{}).Error; err != nil {
			return err
		}

		// 3. Delete sub-users belonging to this firm (never by creator audit field alone)
		if err := tx.Unscoped().Where("firm_id = ? AND id <> ?", id, id).Delete(&models.User{}).Error; err != nil {
			return err
		}

		// 4. Delete the User themselves
		if err := tx.Unscoped().Delete(&models.User{}, id).Error; err != nil {
			return err
		}

		return nil
	})
}
