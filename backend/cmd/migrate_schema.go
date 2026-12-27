package main

import (
	"log"
	"os"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"exim-backend/internal/models"
)

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "host=localhost user=yakuza password=exim_pass dbname=exim port=5432 sslmode=disable"
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatal(err)
	}

	err = db.AutoMigrate(&models.ShipmentLineItem{})
	if err != nil {
		log.Fatal("AutoMigrate failed:", err)
	}
	log.Println("Migrated ShipmentLineItem with new fields")
}
