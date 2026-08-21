package database

import (
	"fmt"
	"log"
	"os"
	"time"

	"exim-backend/db/migration"
	"exim-backend/internal/config"
	"exim-backend/internal/models"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Connect opens a PostgreSQL database and runs auto-migrations.
func Connect(cfg *config.Config) *gorm.DB {
	sslMode := os.Getenv("DB_SSLMODE")
	if sslMode == "" {
		sslMode = "disable"
	}

	// Construction of the PostgreSQL connection string (DSN)
	dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=%s",
		cfg.DBHost, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBPort, sslMode)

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

	// Enterprise Scale: Configure strict connection limits to prevent DB crash
	sqlDB, err := db.DB()
	if err == nil {
		sqlDB.SetMaxOpenConns(25) 
		sqlDB.SetMaxIdleConns(10)
		sqlDB.SetConnMaxLifetime(5 * time.Minute)
		sqlDB.SetConnMaxIdleTime(2 * time.Minute)
	}

	// Run Enterprise Golang Migrations
	log.Println("Running database migrations from db/migration...")
	
	// Create DSN specifically for golang-migrate (needs standard postgres:// URI)
	migrateDSN := fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s",
		os.Getenv("DB_USER"),
		os.Getenv("DB_PASSWORD"),
		os.Getenv("DB_HOST"),
		os.Getenv("DB_PORT"),
		os.Getenv("DB_NAME"),
		sslMode,
	)
	
	d, err := iofs.New(migration.FS, ".")
	if err != nil {
		log.Fatalf("Failed to load embedded migration files: %v", err)
	}

	m, err := migrate.NewWithSourceInstance(
		"iofs",
		d,
		migrateDSN,
	)
	if err != nil {
		log.Fatalf("Failed to initialize migration engine: %v", err)
	}

	if err := m.Up(); err != nil && err != migrate.ErrNoChange {
		log.Fatalf("Failed to execute migrations: %v", err)
	}
	log.Println("Database migrations completed successfully")

	// Seed super_admin if none exists
	seedSuperAdmin(db)

	return db
}

// seedSuperAdmin creates the platform owner account if it doesn't exist.
func seedSuperAdmin(db *gorm.DB) {
	email := os.Getenv("ADMIN_EMAIL")
	if email == "" {
		email = "admin@revoxim.com"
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
