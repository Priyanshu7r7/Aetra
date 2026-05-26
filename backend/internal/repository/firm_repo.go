package repository

import (
	"exim-backend/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type FirmRepository struct {
	db *gorm.DB
}

func NewFirmRepository(db *gorm.DB) *FirmRepository {
	return &FirmRepository{db: db}
}

// Upsert creates or updates the firm profile for a given user.
// Uses GORM's "ON CONFLICT DO UPDATE" for atomic upsert on user_id.
func (r *FirmRepository) Upsert(profile *models.FirmProfile) error {
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"company_name", "company_address", "iec_code", "gstin", "ad_code",
			"bank_name", "bank_branch", "bank_account_no", "bank_swift", "bank_iban",
			"default_loading_port", "default_payment_term", "default_incoterm",
			"default_currency", "firm_country", "vat_number", "eori_number",
			"ein_number", "abn_number", "trn_number", "tax_id1", "tax_id2", "tax_id3",
			"generic_tax_id", "generic_trade_license", "company_logo_path",
			"rodtep_rate", "company_stamp_path", "signature_path", "updated_at",
		}),
	}).Create(profile).Error
}

// FindByUserID returns the firm profile for a given user.
func (r *FirmRepository) FindByUserID(userID uint) (*models.FirmProfile, error) {
	var profile models.FirmProfile
	if err := r.db.Where("user_id = ?", userID).First(&profile).Error; err != nil {
		return nil, err
	}
	return &profile, nil
}

// UpdateFilePath updates a single file path column for the given user's profile.
func (r *FirmRepository) UpdateFilePath(userID uint, column string, path string) error {
	return r.db.Model(&models.FirmProfile{}).Where("user_id = ?", userID).Update(column, path).Error
}
// FindByID returns the firm profile for a given profile ID.
func (r *FirmRepository) FindByID(id uint) (*models.FirmProfile, error) {
	var profile models.FirmProfile
	if err := r.db.First(&profile, id).Error; err != nil {
		return nil, err
	}
	return &profile, nil
}
