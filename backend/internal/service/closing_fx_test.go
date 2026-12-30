package service

import (
	"testing"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"exim-backend/internal/utils"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestClosingFXSnapshot_IdempotencyOfflineAndTamperSafety(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)

	if err := db.AutoMigrate(&models.FirmProfile{}, &models.FirmDealCounter{}, &models.Lead{}, &models.LeadProduct{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	db.Create(&models.FirmProfile{UserID: 5, CompanyName: "Test Exim", FirmCountry: "IN"})
	lead := models.Lead{FirmID: 5, OrganizationName: "Buyer Co", ContactName: "Alice", CurrentPlatform: "Direct"}
	db.Create(&lead)
	prod := models.LeadProduct{LeadID: lead.ID, ProductName: "Rice", PipelineStage: 8}
	db.Create(&prod)

	// 1. Fresh offline CurrencyService MUST NOT lock fallback rate (84.50).
	offlineFX := &utils.CurrencyService{}
	if cur, rate, _ := LockClosingFXSnapshot(db, prod.ID, 5, offlineFX); cur != "" || rate != 0 {
		t.Fatalf("expected offline FX not to lock, got cur=%q rate=%v", cur, rate)
	}
	var afterOffline models.LeadProduct
	db.First(&afterOffline, prod.ID)
	if afterOffline.ClosingFxRate != nil {
		t.Fatalf("expected ClosingFxRate to remain nil when offline, got %v", *afterOffline.ClosingFxRate)
	}

	// 2. Manual lock simulates live-synced snapshot; subsequent LockClosingFXSnapshot MUST return it untouched.
	lockedRate := 92.3456
	lockedAt := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	db.Table("lead_products").Where("id = ?", prod.ID).Updates(map[string]interface{}{
		"closing_fx_currency":  "INR",
		"closing_fx_rate":      lockedRate,
		"closing_fx_locked_at": lockedAt,
	})
	cur, rate, _ := LockClosingFXSnapshot(db, prod.ID, 5, offlineFX)
	if cur != "INR" || rate != lockedRate {
		t.Fatalf("expected existing locked INR/%v returned unchanged, got %q/%v", lockedRate, cur, rate)
	}

	// 3. LeadRepository.UpdateProduct MUST omit closing_fx_* so edits cannot overwrite locked snapshot.
	repo := repository.NewLeadRepository(db)
	tampered := afterOffline
	badRate := 10.0
	tampered.ClosingFxCurrency = "EUR"
	tampered.ClosingFxRate = &badRate
	tampered.ProductName = "Rice Updated"
	if err := repo.UpdateProduct(&tampered); err != nil {
		t.Fatalf("UpdateProduct failed: %v", err)
	}
	var afterUpdate models.LeadProduct
	db.First(&afterUpdate, prod.ID)
	if afterUpdate.ClosingFxCurrency != "INR" || afterUpdate.ClosingFxRate == nil || *afterUpdate.ClosingFxRate != lockedRate {
		t.Fatalf("expected UpdateProduct to preserve locked INR/%v, got %q/%v", lockedRate, afterUpdate.ClosingFxCurrency, afterUpdate.ClosingFxRate)
	}
}
