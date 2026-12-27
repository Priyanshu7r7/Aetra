package main

import (
	"fmt"
	"log"
	"os"
	"github.com/joho/godotenv"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"exim-backend/internal/models"
)

func main() {
	// Load env
	if err := godotenv.Load(".env"); err != nil {
		log.Println("No .env file found or error loading, falling back to OS environment")
	}

	dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=disable TimeZone=UTC",
		os.Getenv("DB_HOST"),
		os.Getenv("DB_USER"),
		os.Getenv("DB_PASSWORD"),
		os.Getenv("DB_NAME"),
		os.Getenv("DB_PORT"),
	)
	
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	
	// Ensure the Shipments table has the new columns by auto-migrating
	err = db.AutoMigrate(&models.Shipment{}, &models.LeadProduct{})
	if err != nil {
		log.Fatalf("AutoMigrate failed: %v", err)
	}

	var leads []models.LeadProduct
	// Get all leads that have some logistical data but no shipments yet
	db.Preload("Shipments").Find(&leads)
	
	migratedCount := 0
	
	for _, lead := range leads {
		if len(lead.Shipments) == 0 {
			// If there is ANY logistics data, create Shipment 1
			hasContainers := lead.ContainersData != nil && string(lead.ContainersData) != "null" && string(lead.ContainersData) != "[]"
			hasLogistics := lead.VesselName != "" || lead.BlAwbNumber != "" || hasContainers
			
			if hasLogistics {
				shipment := models.Shipment{
					ProductID:  &lead.ID,
				}
				
				var parentLead struct {
				    FirmID uint
				}
				db.Table("leads").Select("firm_id").Where("id = ?", lead.LeadID).Scan(&parentLead)
				shipment.FirmID = parentLead.FirmID
				
				shipment.VesselName = lead.VesselName
				shipment.VoyageNumber = lead.VoyageNumber
				shipment.BlNumber = lead.BlAwbNumber // Mapped to BlNumber
				shipment.PortOfLoading = lead.LoadingPort
				shipment.PortOfDischarge = lead.DestinationPort
				shipment.GrossWeight = lead.GrossWeight
				shipment.NetWeight = lead.NetWeight
				shipment.WeightUnit = lead.WeightUnit
				shipment.TotalPackages = lead.TotalPackages
				shipment.PackageType = lead.PackageType
				shipment.ShippingMarks = lead.ShippingMarks
				shipment.Cbm = lead.Cbm
				shipment.DimensionsCm = lead.DimensionsCm
				shipment.ContainerType = lead.ContainerType
				shipment.ContainersData = lead.ContainersData
				shipment.LineItemsData = lead.LineItemsData
				shipment.TransportMode = lead.TransportMode
				
				if err := db.Create(&shipment).Error; err != nil {
					log.Printf("Error migrating lead %d: %v", lead.ID, err)
				} else {
					migratedCount++
					log.Printf("Migrated lead %d to Shipment %d", lead.ID, shipment.ID)
				}
			}
		}
	}
	
	log.Printf("Migration completed. Successfully created %d shipments.", migratedCount)
}
