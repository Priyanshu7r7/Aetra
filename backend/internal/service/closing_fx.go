package service

import (
	"time"

	"exim-backend/internal/utils"

	"gorm.io/gorm"
)

// LockClosingFXSnapshot snapshots the firm's live local-currency FX rate (units per 1 USD)
// onto a closed deal idempotently (WHERE closing_fx_rate IS NULL).
// It NEVER permanently locks an offline fallback rate: if open.er-api.com has not synced live
// rates yet, it leaves the deal unlocked until live rates are available.
// If the row was already locked, it reloads and returns the existing locked snapshot from DB.
func LockClosingFXSnapshot(db *gorm.DB, productID uint, firmID uint, fx *utils.CurrencyService) (string, float64, *time.Time) {
	if db == nil || productID == 0 {
		return "", 0, nil
	}
	if fx == nil {
		fx = utils.GetGlobalCurrencyService()
	}

	// Return existing locked snapshot immediately if already set.
	var existing struct {
		ClosingFxCurrency string     `gorm:"column:closing_fx_currency"`
		ClosingFxRate     *float64   `gorm:"column:closing_fx_rate"`
		ClosingFxLockedAt *time.Time `gorm:"column:closing_fx_locked_at"`
	}
	if err := db.Table("lead_products").
		Select("closing_fx_currency, closing_fx_rate, closing_fx_locked_at").
		Where("id = ?", productID).
		Scan(&existing).Error; err == nil && existing.ClosingFxRate != nil && *existing.ClosingFxRate > 0 {
		return existing.ClosingFxCurrency, *existing.ClosingFxRate, existing.ClosingFxLockedAt
	}

	// Do NOT permanently freeze an offline fallback rate (e.g. INR=84.50 before initial sync).
	isLive, _ := fx.GetSyncStatus()
	if !isLive {
		return "", 0, nil
	}

	if firmID == 0 {
		var meta struct {
			FirmID uint
		}
		_ = db.Table("lead_products lp").
			Select("l.firm_id").
			Joins("JOIN leads l ON l.id = lp.lead_id").
			Where("lp.id = ?", productID).
			Scan(&meta).Error
		firmID = meta.FirmID
	}
	var firmCountry string
	if firmID > 0 {
		_ = db.Table("firm_profiles").
			Select("firm_country").
			Where("user_id = ?", firmID).
			Scan(&firmCountry).Error
	}
	localCur := utils.CountryToCurrency(firmCountry)
	if localCur == "" {
		localCur = "USD"
	}
	rate, ok := fx.GetRateFromUSD(localCur)
	if !ok || rate <= 0 {
		return "", 0, nil
	}

	now := time.Now().UTC()
	res := db.Table("lead_products").
		Where("id = ? AND closing_fx_rate IS NULL", productID).
		Updates(map[string]interface{}{
			"closing_fx_currency":  localCur,
			"closing_fx_rate":      rate,
			"closing_fx_locked_at": now,
		})
	if res.Error != nil {
		return "", 0, nil
	}
	if res.RowsAffected == 0 {
		// Another concurrent request locked this row first — return the DB's real snapshot.
		var latest struct {
			ClosingFxCurrency string     `gorm:"column:closing_fx_currency"`
			ClosingFxRate     *float64   `gorm:"column:closing_fx_rate"`
			ClosingFxLockedAt *time.Time `gorm:"column:closing_fx_locked_at"`
		}
		if err := db.Table("lead_products").
			Select("closing_fx_currency, closing_fx_rate, closing_fx_locked_at").
			Where("id = ?", productID).
			Scan(&latest).Error; err == nil && latest.ClosingFxRate != nil && *latest.ClosingFxRate > 0 {
			return latest.ClosingFxCurrency, *latest.ClosingFxRate, latest.ClosingFxLockedAt
		}
		return "", 0, nil
	}
	return localCur, rate, &now
}
