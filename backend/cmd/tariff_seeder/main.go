package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"

	"exim-backend/internal/config"
	"exim-backend/internal/database"
	"exim-backend/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type JSONTariffRecord struct {
	CountryCode   string   `json:"country_code"`
	SchemeType    string   `json:"scheme_type"`
	EntryNumber   int      `json:"entry_number"`
	HsCode        string   `json:"hsn_code"`
	Description   string   `json:"description"`
	RateType      string   `json:"rate_type"`
	RateValue     float64  `json:"rate_value"`
	CapPerUnit    *float64 `json:"cap_per_unit"`
	Uqc           string   `json:"uqc"`
	EffectiveFrom string   `json:"effective_from"`
	Notification  string   `json:"notification"`
	IsActive      bool     `json:"is_active"`
}

func main() {
	startTime := time.Now()
	log.Println("Starting RoDTEP Tariff Master Seeder...")

	jsonPaths := []string{
		"cmd/tariff_seeder/rodtep_rates_2024.json",
		"backend/cmd/tariff_seeder/rodtep_rates_2024.json",
		"rodtep_rates_2024.json",
	}

	var data []byte
	var loadedPath string
	for _, p := range jsonPaths {
		if d, err := os.ReadFile(p); err == nil {
			data = d
			loadedPath = p
			break
		}
	}

	if data == nil {
		log.Fatalf("Failed to locate tariff JSON file in candidate paths: %v", jsonPaths)
	}
	log.Printf("Loaded raw data from %s", loadedPath)

	var jsonRecords []JSONTariffRecord
	if err := json.Unmarshal(data, &jsonRecords); err != nil {
		log.Fatalf("Failed to unmarshal JSON: %v", err)
	}
	log.Printf("Loaded %d verified tariff records", len(jsonRecords))

	cfg := config.Load()
	db := database.Connect(cfg)

	// Convert JSON records to GORM models
	tariffModels := make([]models.CustomsTariffSchedule, len(jsonRecords))
	for i, r := range jsonRecords {
		effDate, _ := time.Parse("2006-01-02", r.EffectiveFrom)
		if effDate.IsZero() {
			effDate = time.Date(2024, 10, 10, 0, 0, 0, 0, time.UTC)
		}

		tariffModels[i] = models.CustomsTariffSchedule{
			CountryCode:   r.CountryCode,
			SchemeType:    r.SchemeType,
			EntryNumber:   r.EntryNumber,
			HsCode:        r.HsCode,
			Description:   r.Description,
			RateType:      r.RateType,
			RateValue:     r.RateValue,
			CapPerUnit:    r.CapPerUnit,
			Uqc:           r.Uqc,
			EffectiveFrom: effDate,
			Notification:  r.Notification,
			IsActive:      r.IsActive,
		}
	}

	log.Printf("Beginning atomic batch insertion of %d rows (Chunk size: 500)...", len(tariffModels))

	// Execute batch insertion inside an ACID transaction
	txErr := db.Transaction(func(tx *gorm.DB) error {
		chunkSize := 500
		for i := 0; i < len(tariffModels); i += chunkSize {
			end := i + chunkSize
			if end > len(tariffModels) {
				end = len(tariffModels)
			}
			chunk := tariffModels[i:end]

			// Upsert via ON CONFLICT (country_code, scheme_type, entry_number, notification)
			if err := tx.Clauses(clause.OnConflict{
				Columns: []clause.Column{
					{Name: "country_code"},
					{Name: "scheme_type"},
					{Name: "entry_number"},
					{Name: "notification"},
				},
				DoUpdates: clause.AssignmentColumns([]string{
					"hsn_code", "description", "rate_type", "rate_value",
					"cap_per_unit", "uqc", "effective_from", "is_active", "updated_at",
				}),
			}).Create(&chunk).Error; err != nil {
				return fmt.Errorf("failed inserting chunk %d-%d: %w", i, end, err)
			}
			log.Printf("  Seeded chunk %d to %d (%d%%)", i+1, end, (end*100)/len(tariffModels))
		}
		return nil
	})

	if txErr != nil {
		log.Fatalf("Transaction failed and rolled back cleanly: %v", txErr)
	}

	// Verify row count in DB
	var dbCount int64
	db.Model(&models.CustomsTariffSchedule{}).Where("country_code = ? AND scheme_type = ?", "IN", "RODTEP").Count(&dbCount)

	log.Printf("SUCCESS! Database now contains %d active RoDTEP tariff records.", dbCount)
	log.Printf("Total Seeder Elapsed Time: %v\n", time.Since(startTime))
}
