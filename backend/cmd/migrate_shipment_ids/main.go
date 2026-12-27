package main

import (
	"encoding/json"
	"fmt"
	"log"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"exim-backend/internal/models"
)

func main() {
	dsn := "host=localhost user=yakuza password=exim_pass dbname=exim port=5432 sslmode=disable"
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	// Auto migrate to ensure column exists
	db.AutoMigrate(&models.GeneratedDocument{}, &models.ProductDocument{})

	var docs []models.GeneratedDocument
	if err := db.Where("shipment_id IS NULL").Find(&docs).Error; err != nil {
		log.Fatalf("Failed to fetch docs: %v", err)
	}

	updatedCount := 0
	for _, doc := range docs {
		var docData map[string]interface{}
		if err := json.Unmarshal([]byte(doc.DocData), &docData); err != nil {
			continue // Skip if JSON is invalid or missing
		}

		if sIdStr, ok := docData["shipment_id"].(string); ok && sIdStr != "" {
			var sId uint
			if _, err := fmt.Sscanf(sIdStr, "%d", &sId); err == nil {
				doc.ShipmentID = &sId
				if err := db.Save(&doc).Error; err != nil {
					log.Printf("Failed to update doc %d: %v", doc.ID, err)
				} else {
					updatedCount++
					fmt.Printf("Updated GeneratedDocument ID=%d with ShipmentID=%d\n", doc.ID, sId)
				}
			}
		} else if sIdFloat, ok := docData["shipment_id"].(float64); ok {
			sId := uint(sIdFloat)
			doc.ShipmentID = &sId
			if err := db.Save(&doc).Error; err != nil {
				log.Printf("Failed to update doc %d: %v", doc.ID, err)
			} else {
				updatedCount++
				fmt.Printf("Updated GeneratedDocument ID=%d with ShipmentID=%d\n", doc.ID, sId)
			}
		}
	}
	
	fmt.Printf("Successfully updated %d GeneratedDocuments.\n", updatedCount)
}
