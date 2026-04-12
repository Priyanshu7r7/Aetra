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
	userRepo := repository.NewUserRepository(db)
	leadRepo := repository.NewLeadRepository(db)
	scoRepo := repository.NewSCORepository(db)
	firmRepo := repository.NewFirmRepository(db)
	genDocRepo := repository.NewGeneratedDocRepository(db)

	// ── 5. Initialize services ─────────────────────────────────
	authService := service.NewAuthService(userRepo, cfg.JWTSecret)
	leadService := service.NewLeadService(leadRepo)
	scoService := service.NewSCOService(scoRepo, leadRepo, cfg.UploadDir)
	firmService := service.NewFirmService(firmRepo, cfg.UploadDir)
	genDocService := service.NewGeneratedDocService(genDocRepo, leadRepo, firmRepo)

	// ── 6. Initialize handlers ─────────────────────────────────
	authHandler := handler.NewAuthHandler(authService)
	leadHandler := handler.NewLeadHandler(leadService)
	scoHandler := handler.NewSCOHandler(scoService)
	firmHandler := handler.NewFirmHandler(firmService)
	genDocHandler := handler.NewGeneratedDocHandler(genDocService)

	// ── 7. Setup router ────────────────────────────────────────
	r := router.Setup(authHandler, leadHandler, scoHandler, firmHandler, genDocHandler, cfg.UploadDir, cfg.JWTSecret)

	// ── 8. Start server ────────────────────────────────────────
	log.Printf("Magic happens on port 🧞 %s", cfg.Port)
	if err := r.Run(":" + cfg.Port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
