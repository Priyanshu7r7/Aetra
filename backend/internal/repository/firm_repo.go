package repository

import (
	"exim-backend/internal/models"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type FirmRepository struct {
	db *gorm.DB
}

func NewFirmRepository(db *gorm.DB) *FirmRepository {
	return &FirmRepository{db: db}
}

// GetDB returns the underlying gorm.DB instance.
func (r *FirmRepository) GetDB() *gorm.DB {
	return r.db
}

// firmProfileUpsertColumns lists the ONLY columns editable via SaveProfile.
// Privileged fields (screening_tokens_balance, deal_visibility_mode,
// hide_costs_from_employees, prev_bank_snapshot_json, bank_changed_unacked)
// are intentionally excluded from both INSERT and ON CONFLICT UPDATE.
var firmProfileUpsertColumns = []string{
	"company_name", "company_address", "email", "phone", "iec_code", "gstin", "ad_code",
	"bank_name", "bank_branch", "bank_account_no", "bank_swift", "bank_iban",
	"default_loading_port", "default_payment_term", "default_incoterm",
	"default_currency", "firm_country", "vat_number", "eori_number",
	"ein_number", "abn_number", "trn_number", "tax_id1", "tax_id2", "tax_id3",
	"generic_tax_id", "generic_trade_license", "sector_licenses", "company_logo_path",
	"rodtep_rate", "company_stamp_path", "signature_path",
	"stuck_days_limit", "idle_days_limit", "export_declaration_days_limit",
	"margin_drop_alert_threshold", "updated_at",
}

// Upsert creates or updates the firm profile for a given user.
// Uses GORM's "ON CONFLICT DO UPDATE" for atomic upsert on user_id.
// Protected columns are omitted on first INSERT so DB defaults apply strictly.
func (r *FirmRepository) Upsert(profile *models.FirmProfile) error {
	return r.UpsertTx(r.db, profile)
}

// UpsertTx performs the safe upsert inside a caller-supplied transaction.
func (r *FirmRepository) UpsertTx(tx *gorm.DB, profile *models.FirmProfile) error {
	if len(profile.SectorLicenses) == 0 {
		profile.SectorLicenses = datatypes.JSON([]byte(`{}`))
	}
	if len(profile.PrevBankSnapshotJSON) == 0 {
		profile.PrevBankSnapshotJSON = datatypes.JSON([]byte(`{}`))
	}
	if len(profile.PendingBankSnapshotJSON) == 0 {
		profile.PendingBankSnapshotJSON = datatypes.JSON([]byte(`{}`))
	}
	return tx.Omit(
		"screening_tokens_balance",
		"deal_visibility_mode",
		"hide_costs_from_employees",
		"prev_bank_snapshot_json",
		"bank_changed_unacked",
		"governance_mode",
		"approval_sla_hours",
		"require_bank_change_approval",
		"pending_bank_snapshot_json",
	).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns(firmProfileUpsertColumns),
	}).Create(profile).Error
}

// UpdateSectorLicenses atomically updates only the JSONB sector_licenses column for a firm user.
func (r *FirmRepository) UpdateSectorLicenses(userID uint, payload datatypes.JSON) error {
	if len(payload) == 0 {
		payload = datatypes.JSON([]byte(`{}`))
	}
	return r.db.Model(&models.FirmProfile{}).Where("user_id = ?", userID).Update("sector_licenses", payload).Error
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
