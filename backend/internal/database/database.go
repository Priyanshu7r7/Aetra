package database

import (
	"fmt"
	"log"
	"os"
	"time"

	"exim-backend/internal/config"
	"exim-backend/internal/models"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Connect opens a PostgreSQL database and runs auto-migrations.
func Connect(cfg *config.Config) *gorm.DB {
	// Construction of the PostgreSQL connection string (DSN)
	dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=disable",
		cfg.DBHost, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBPort)

	newLogger := logger.New(
		log.New(os.Stdout, "\r\n", log.LstdFlags), // io writer
		logger.Config{
			SlowThreshold:             200 * time.Millisecond,
			LogLevel:                  logger.Warn,
			IgnoreRecordNotFoundError: true, // Suppress "record not found" warning logs
			Colorful:                  true,
		},
	)

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: newLogger,
	})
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
		&models.FirmProfile{},
		&models.GeneratedDocument{},
		&models.DocumentSequence{},
		&models.Notification{},
		&models.DealCosts{},
		&models.DealPhaseConfirmation{},
		&models.LcComplianceRecord{},
		&models.ProductArchetype{},
		&models.ComplianceUpdate{},
		&models.ScraperRun{},
		&models.SanctionsScreeningLog{},
		&models.SanctionsOverride{},
		&models.ComplianceCertificate{},
		&models.OFACDelistingEvent{},
		&models.CountryBaseline{},
		&models.EmergencyAlert{},
		&models.SystemSetting{},
		&models.ProductIntelligence{},
	); err != nil {
		log.Fatalf("Failed to run database migrations: %v", err)
	}
	log.Println("Database migrations completed")

	// Seed super_admin if none exists
	seedSuperAdmin(db)

	return db
}

// seedSuperAdmin creates the platform owner account if it doesn't exist.
func seedSuperAdmin(db *gorm.DB) {
	email := os.Getenv("ADMIN_EMAIL")
	if email == "" {
		email = "admin@aetra.com"
	}
	password := os.Getenv("ADMIN_PASSWORD")
	if password == "" {
		password = "admin123"
	}

	var count int64
	db.Model(&models.User{}).Where("role = ?", "super_admin").Count(&count)
	if count > 0 {
		log.Println("Super Admin already exists, skipping seed")
		return
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("Failed to hash super admin password: %v", err)
		return
	}

	admin := &models.User{
		Name:         "Super Admin",
		Email:        email,
		PasswordHash: string(hashedPassword),
		Role:         "super_admin",
	}

	if err := db.Create(admin).Error; err != nil {
		log.Printf("Failed to seed super admin: %v", err)
		return
	}
	log.Printf("Super Admin seeded: %s", email)
}
