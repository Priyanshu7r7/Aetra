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
	notifRepo := repository.NewNotificationRepository(db)

	// ── 5. Initialize services ─────────────────────────────────
	authService := service.NewAuthService(userRepo, cfg.JWTSecret)
	leadService := service.NewLeadService(leadRepo, firmRepo)
	scoService := service.NewSCOService(scoRepo, leadRepo, cfg.UploadDir)
	firmService := service.NewFirmService(firmRepo, cfg.UploadDir)
	genDocService := service.NewGeneratedDocService(genDocRepo, leadRepo, firmRepo, leadService)
	notifService := service.NewNotificationService(notifRepo)
	scannerService := service.NewScannerService(leadService, notifService)
	complianceService := service.NewComplianceService()
	searchService := service.NewSearchService(db)

	ruleEngine := service.NewRuleEngineService(db)

	// ── 6. Initialize handlers ─────────────────────────────────
	authHandler := handler.NewAuthHandler(authService)
	leadHandler := handler.NewLeadHandler(leadService)
	scoHandler := handler.NewSCOHandler(scoService)
	firmHandler := handler.NewFirmHandler(firmService)
	genDocHandler := handler.NewGeneratedDocHandler(genDocService)
	notifHandler := handler.NewNotificationHandler(notifService)
	complianceHandler := handler.NewComplianceHandler(complianceService)
	indiaHandler := handler.NewIndiaHandler(db, firmRepo)
	searchHandler := handler.NewSearchHandler(searchService)
	lcComplianceHandler := handler.NewLcComplianceHandler(db)
	schemaHandler := handler.NewSchemaHandler(ruleEngine)

	// ── 7. Setup router ────────────────────────────────────────
	r := router.Setup(authHandler, leadHandler, scoHandler, firmHandler, genDocHandler, notifHandler, complianceHandler, indiaHandler, searchHandler, lcComplianceHandler, schemaHandler, cfg.UploadDir, cfg.JWTSecret)

	// ── 7.5 Start background scanner ──────────────────────────
	scannerService.StartScanner()

	// ── 8. Start server ────────────────────────────────────────
	log.Printf("Magic happens on port 🧞 %s", cfg.Port)
	if err := r.Run(":" + cfg.Port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
