package main

import (
	"fmt"
	"log"
	
	"exim-backend/internal/config"
	"exim-backend/internal/database"
	"exim-backend/internal/models"
)

func main() {
	cfg := config.Load()
	db := database.Connect(cfg)
	
	// Ensure DB is auto-migrated with new fields!
	db.AutoMigrate(&models.Shipment{})

	var products []models.LeadProduct
	// Get all products that don't have shipments yet, but have some shipment data
	db.Preload("Shipments").Find(&products)

	migrated := 0
	for _, p := range products {
		if len(p.Shipments) == 0 && (p.VesselName != "" || p.TransportMode != "" || p.NetWeight != 0) {
			shipment := models.Shipment{
				ProductID:          &p.ID,
				TransportMode:      p.TransportMode,
				PurchaseOrderRef:   p.PurchaseOrderRef,
				VGMMethod:          p.VgmMethod,
				VesselName:         p.VesselName,
				VoyageNumber:       p.VoyageNumber,
				BlNumber:           p.BlAwbNumber,
				GrossWeight:        p.GrossWeight,
				NetWeight:          p.NetWeight,
				WeightUnit:         p.WeightUnit,
				TotalPackages:      p.TotalPackages,
				PackageType:        p.PackageType,
				ShippingMarks:      p.ShippingMarks,
				NotifyPartyName:    p.NotifyPartyName,
				NotifyPartyAddress: p.NotifyPartyAddress,
				BankName:           p.BankName,
				Cbm:                p.Cbm,
				DimensionsCm:       p.DimensionsCm,
				ContainersData:     p.ContainersData,
				LineItemsData:      p.LineItemsData,
			}
			
			// We need to fetch FirmID from Lead
			var lead models.Lead
			if err := db.First(&lead, p.LeadID).Error; err == nil {
				shipment.FirmID = lead.FirmID
				
				if err := db.Create(&shipment).Error; err != nil {
					log.Printf("Error migrating product %d: %v", p.ID, err)
				} else {
					migrated++
				}
			}
		}
	}
	fmt.Printf("Successfully migrated %d products to the new Shipments table\n", migrated)
}
