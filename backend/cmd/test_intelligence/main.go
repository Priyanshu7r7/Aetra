package main

import (
	"encoding/json"
	"fmt"
	"log"

	"exim-backend/internal/config"
	"exim-backend/internal/database"
	"exim-backend/internal/service"
)

func main() {
	cfg := config.Load()
	db := database.Connect(cfg)

	gemini := service.NewGeminiService()
	serper := service.NewSerperService()
	intelService := service.NewProductIntelligenceService(db, gemini, serper)

	fmt.Println("Testing Component Extraction and Tariff Engine for Apples...")
	
	intel, err := intelService.ExtractComponentCompliance(35, "Apples", "080810", "IN", "JP")
	if err != nil {
		log.Fatalf("FAILED: %v", err)
	}

	b, _ := json.MarshalIndent(intel, "", "  ")
	fmt.Printf("SUCCESS! Intelligence Generated:\n%s\n", string(b))
}
