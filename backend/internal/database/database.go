package database

import (
	"fmt"
	"log"

	"exim-backend/internal/config"
	"exim-backend/internal/models"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Connect opens a PostgreSQL database and runs auto-migrations.
func Connect(cfg *config.Config) *gorm.DB {
	// Construction of the PostgreSQL connection string (DSN)
	dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=disable",
		cfg.DBHost, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBPort)

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	log.Println("Database connection successfully opened (PostgreSQL)")

	if err := db.AutoMigrate(
		&models.User{},
		&models.Lead{},
		&models.PlatformHistory{},
		&models.SCO{},
		&models.LeadProduct{},
		&models.ProductDocument{},
		&models.DealActivity{},
		&models.ProductStageHistory{},
	); err != nil {
		log.Fatalf("Failed to run database migrations: %v", err)
	}
	log.Println("Database migrations completed")

	return db
}
