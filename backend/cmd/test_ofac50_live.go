package main

import (
	"fmt"
	"log"
	"os"

	"exim-backend/internal/models"
	"exim-backend/internal/service"

	"github.com/joho/godotenv"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func main() {
	err := godotenv.Load(".env")
	if err != nil {
		log.Printf("Warning: no .env file found: %v", err)
	}
	
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	db.AutoMigrate(&models.SanctionsScreeningLog{}, &models.OwnershipTraversalLog{})

	client := service.NewOpenSanctionsClient()

	testCases := []string{
		"Acme Trading Co",
		"Gazprom",
		"En+ Group Plc",
		"Meroe Gold",
	}

	for _, tc := range testCases {
		fmt.Printf("\n========================================\n")
		fmt.Printf("Testing: %s\n", tc)

		results, err := client.MatchEntity(tc, "Company", "")
		if err != nil {
			fmt.Printf("API Error: %v\n", err)
			continue
		}

		if len(results) == 0 {
			fmt.Printf("No matches found in OpenSanctions for %s.\n", tc)
			continue
		}

		bestMatch := results[0]
		fmt.Printf("Best Match: ID=%s, Caption=%s, Score=%f\n", bestMatch.ID, bestMatch.Caption, bestMatch.Score)
        fmt.Printf("Is Direct Match? %v\n", bestMatch.Match)
        
        logEntry := models.SanctionsScreeningLog{
            EntityName: tc,
            EntityType: "BUYER",
            Result:     "POSSIBLE",
        }
        db.Create(&logEntry)
        
        os.Setenv("OFAC_50_TRAVERSAL_ENABLED", "true")
        
        fmt.Printf("Running OFAC 50%% Traversal on %s...\n", bestMatch.ID)
        service.TraverseOwnershipAsync(client, bestMatch.ID, logEntry.ID, db)
        
        var updated models.SanctionsScreeningLog
        db.First(&updated, logEntry.ID)
        
		if updated.OFAC50Status != nil {
        	fmt.Printf("Final OFAC 50 Status: %s\n", *updated.OFAC50Status)
        	if *updated.OFAC50Status == "OFAC50_MATCH" {
            	fmt.Printf("🚨 SANCTIONED UBO DETECTED: %s owns %.2f%%\n", *updated.OFAC50OwnerName, *updated.OFAC50OwnershipPct)
        	}
		} else {
			fmt.Printf("Final OFAC 50 Status: <nil>\n")
		}
	}
}
