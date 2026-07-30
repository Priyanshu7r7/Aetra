package main

import (
	"log"

	"exim-backend/internal/config"
	"exim-backend/internal/database"
	"exim-backend/internal/models"
)

func main() {
	log.Println("Starting Database Migration for Global Compliance Update...")

	cfg := config.Load()
	db := database.Connect(cfg)

	// In postgres, rename column safely if the old column exists
	// Check if old column ebrc_filed exists in lead_products
	if db.Migrator().HasColumn(&models.LeadProduct{}, "ebrc_filed") {
		log.Println("Migrating ebrc_filed to export_declaration_filed...")
		err := db.Exec("UPDATE lead_products SET export_declaration_filed = ebrc_filed").Error
		if err != nil {
			log.Printf("Warning: Failed to copy ebrc_filed data: %v\n", err)
		} else {
			log.Println("Successfully copied ebrc_filed data!")
			db.Exec("ALTER TABLE lead_products DROP COLUMN ebrc_filed")
		}
	}

	if db.Migrator().HasColumn(&models.LeadProduct{}, "ebrc_filed_at") {
		log.Println("Migrating ebrc_filed_at to export_declaration_filed_at...")
		err := db.Exec("UPDATE lead_products SET export_declaration_filed_at = ebrc_filed_at").Error
		if err != nil {
			log.Printf("Warning: Failed to copy ebrc_filed_at data: %v\n", err)
		} else {
			log.Println("Successfully copied ebrc_filed_at data!")
			db.Exec("ALTER TABLE lead_products DROP COLUMN ebrc_filed_at")
		}
	}

	// Update firm_profiles to add a default 30 limit for existing records if null
	log.Println("Setting default 30 day export declaration limit for existing firm profiles...")
	db.Exec("UPDATE firm_profiles SET export_declaration_days_limit = 30 WHERE export_declaration_days_limit IS NULL OR export_declaration_days_limit = 0")

	log.Println("Migration Complete!")
}
