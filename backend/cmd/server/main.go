package main

import (
	"log"
	"os"

	"exim-backend/internal/config"
	"exim-backend/internal/database"
	"exim-backend/internal/handler"
	"exim-backend/internal/repository"
	"exim-backend/internal/router"
	"exim-backend/internal/service"
)

func main() {
	// ── 1. Load configuration ──────────────────────────────────
	cfg := config.Load()

	// ── 2. Ensure upload directory exists ──────────────────────
	if err := os.MkdirAll(cfg.UploadDir, os.ModePerm); err != nil {
		log.Fatalf("Failed to create upload directory: %v", err)
	}

	// ── 3. Connect to database ─────────────────────────────────
	db := database.Connect(cfg)

	// ── 4. Initialize repositories ─────────────────────────────
	leadRepo := repository.NewLeadRepository(db)
	scoRepo := repository.NewSCORepository(db)

	// ── 5. Initialize services ─────────────────────────────────
	leadService := service.NewLeadService(leadRepo)
	scoService := service.NewSCOService(scoRepo, leadRepo, cfg.UploadDir)

	// ── 6. Initialize handlers ─────────────────────────────────
	leadHandler := handler.NewLeadHandler(leadService)
	scoHandler := handler.NewSCOHandler(scoService)

	// ── 7. Setup router ────────────────────────────────────────
	r := router.Setup(leadHandler, scoHandler, cfg.UploadDir)

	// ── 8. Start server ────────────────────────────────────────
	log.Printf("Server starting on port %s", cfg.Port)
	if err := r.Run(":" + cfg.Port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
