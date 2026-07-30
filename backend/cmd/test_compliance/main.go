package main

import (
	"log"
	"os"
	"time"

	"exim-backend/internal/config"
	"exim-backend/internal/database"
	"exim-backend/internal/service"
)

func main() {
	// Must run from the backend directory so it finds .env
	err := os.Chdir("/home/yakuza/aetra/backend")
	if err != nil {
		log.Fatalf("Failed to chdir: %v", err)
	}

	cfg := config.Load()
	db := database.Connect(cfg)

	geminiService := service.NewGeminiService()
	serperService := service.NewSerperService()
	scraperService := service.NewScraperService(db, geminiService, serperService)
	baselineService := service.NewBaselineService(db, geminiService, serperService)
	mrlService := service.NewMrlAdvisoryService(geminiService, serperService)

	log.Println("\n=======================================================")
	log.Println("1. Testing Baseline Generation for Nigeria (NG)...")
	err = baselineService.GenerateBaseline("NG", "Nigeria")
	if err != nil {
		log.Printf("Baseline Error: %v", err)
	} else {
		log.Println("✅ Baseline for Nigeria generated successfully! Check DB.")
	}

	log.Println("\n⏳ Sleeping 10 seconds to respect Gemini Free Tier limits...")
	time.Sleep(10 * time.Second)

	log.Println("\n=======================================================")
	log.Println("2. Testing AI Global Customs Scraper (Serper + Gemini) for Live Goats (01) to Nigeria (NG)...")
	// ProcessCountryChapter simulates fetching live customs data and using Gemini to structure them into the DB
	changed, err := scraperService.ProcessCountryChapter("NG", "01")
	if err != nil {
		log.Printf("Scraper Error: %v", err)
	} else {
		if changed {
			log.Println("✅ Scraper successfully detected changes and queued a PENDING update for NG-01.")
		} else {
			log.Println("✅ Scraper ran, but ZERO-GROWTH HASH detected no changes. Skipped Gemini billing!")
		}
	}

	log.Println("\n⏳ Sleeping 10 seconds to respect Gemini Free Tier limits...")
	time.Sleep(10 * time.Second)

	log.Println("\n=======================================================")
	log.Println("3. Testing MRL Advisory (Serper + Gemini) for Pesticides on Apples in UK...")
	res, err := mrlService.RunMRLDeepDive("Apples", "United Kingdom")
	if err != nil {
		log.Printf("MRL Error: %v", err)
	} else {
		log.Printf("✅ MRL Advisory:\n%s\n\nSources:\n%v", res.AdvisoryText, res.SourceLinks)
	}
	log.Println("=======================================================\n")
}
