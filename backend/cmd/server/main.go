package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"exim-backend/internal/audit"
	"exim-backend/internal/cache"
	"exim-backend/internal/config"
	"exim-backend/internal/database"
	"exim-backend/internal/governance"
	"exim-backend/internal/handler"
	"exim-backend/internal/repository"
	"exim-backend/internal/router"
	"exim-backend/internal/service"
	"exim-backend/internal/store"
	"exim-backend/internal/tariff"
	"exim-backend/internal/worker"

	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
)

func main() {
	// ── 1. Load config ─────────────────────────────────────────
	cfg := config.Load()

	// ── 2. Initialize database ─────────────────────────────────
	db := database.Connect(cfg)

	// ── 3. Create upload directory if it doesn't exist ─────────
	if err := os.MkdirAll(cfg.UploadDir, 0755); err != nil {
		log.Fatalf("Failed to create upload directory: %v", err)
	}

	// ── 4. Initialize repositories ─────────────────────────────
	userRepo := repository.NewUserRepository(db)
	leadRepo := repository.NewLeadRepository(db)
	scoRepo := repository.NewSCORepository(db)
	firmRepo := repository.NewFirmRepository(db)
	genDocRepo := repository.NewGeneratedDocRepository(db)
	notifRepo := repository.NewNotificationRepository(db)
	auditRepo := repository.NewAuditRepository(db)
	spaClauseRepo := repository.NewSpaClauseRepository(db)
	clauseLibraryRepo := repository.NewClauseLibraryRepository(db)

	// ── 5. Initialize services ─────────────────────────────────
	geminiService := service.NewGeminiService()
	serperService := service.NewSerperService()
	osClient := service.NewOpenSanctionsClient()
	watchlistSync := service.NewWatchlistSyncService(db)
	if count, err := watchlistSync.LoadFromDB(); err == nil && count > 0 {
		log.Printf("✅ Loaded %d live official government watchlist entries from DB", count)
	}
	osClient.SetLocalWatchlists(watchlistSync)
	scraperSvc := service.NewScraperService(db, geminiService, serperService)

	var tokenStore store.TokenStore
	var redisClient *redis.Client

	if cfg.RedisURL != "" {
		var err error
		redisClient, err = cache.InitRedis(cfg.RedisURL)
		if err != nil {
			log.Fatalf("Failed to connect to Redis: %v", err)
		}
		tokenStore = store.NewRedisStore(redisClient)
		log.Println("✅ Connected to Redis for Cache and Token Store")
	} else {
		tokenStore = store.NewMemoryStore()
		log.Println("✅ Using In-Memory Token Store")
	}

	authService := service.NewAuthService(userRepo, tokenStore, cfg.JWTSecret)

	ruleEngine := service.NewRuleEngineService(db)
	shipmentRepo := repository.NewShipmentRepository(db)

	// R2 Service
	r2Service := service.NewR2Service(cfg.R2AccountID, cfg.R2AccessKey, cfg.R2SecretKey, cfg.R2BucketName, cfg.R2PublicURL)

	// AISStream Worker
	aisStreamService := service.NewAISStreamService(cfg.AISStreamAPIKey, shipmentRepo, r2Service)
	aisStreamService.Start()

	// Air Tracking Worker
	airTrackingService := service.NewAirTrackingService(cfg.AirLabsAPIKey, shipmentRepo, db, cfg.UseSimulator)
	airTrackingService.Start()

	leadService := service.NewLeadService(leadRepo, firmRepo, geminiService, scraperSvc, osClient, serperService, shipmentRepo, aisStreamService, r2Service)
	scoService := service.NewSCOService(scoRepo, leadRepo, r2Service)
	firmService := service.NewFirmService(firmRepo, r2Service)
	genDocService := service.NewGeneratedDocService(genDocRepo, leadRepo, firmRepo, leadService)
	notifService := service.NewNotificationService(notifRepo)
	watchlistSync.SetNotifier(notifService)
	scannerService := service.NewScannerService(leadService, notifService)
	baselineService := service.NewBaselineService(db, geminiService, serperService)
	complianceService := service.NewComplianceService(db, baselineService)
	searchService := service.NewSearchService(db)
	ftaService := service.NewFtaService(db, geminiService)
	productIntelligenceService := service.NewProductIntelligenceService(db, geminiService, serperService, ftaService, service.SharedAdvisoryEPingService(db))
	euTaricSyncService := service.NewEUTaricSyncService(db)
	euTaricSyncService.SetNotifier(notifService)
	euTaricSyncService.StartBackgroundScheduler()
	auditSvc := service.NewAuditService(auditRepo)
	spaClauseService := service.NewSpaClauseService(spaClauseRepo)
	clauseLibraryService := service.NewClauseLibraryService(clauseLibraryRepo)

	// Start Audit Writer (Async Queue)
	auditWriter := audit.NewWriter(db)
	auditWriter.Start()

	shipmentService := service.NewShipmentService(shipmentRepo, cfg.Terminal49Keys, cfg.UseSimulator, aisStreamService)
	archivalService := service.NewArchivalService(shipmentRepo, r2Service)

	// ── 5.5 Initialize Background Job Worker (Asynq) ──────────
	redisOpt := asynq.RedisClientOpt{Addr: "localhost:6379"}
	if cfg.RedisURL != "" {
		redisOpt.Addr = cfg.RedisURL
	}
	taskClient := worker.NewTaskClient(redisOpt, cfg.UseAsyncQueue)
	taskServer := worker.NewTaskServer(redisOpt, cfg.UseAsyncQueue, genDocService)

	// ── 6. Initialize handlers ─────────────────────────────────
	authHandler := handler.NewAuthHandler(authService)
	leadHandler := handler.NewLeadHandler(leadService)
	analyticsHandler := handler.NewAnalyticsHandler(leadService)
	dealActivityHandler := handler.NewDealActivityHandler(leadService)
	documentHandler := handler.NewDocumentHandler(leadService)
	dealHealthHandler := handler.NewDealHealthHandler(leadService)
	dealSharingHandler := handler.NewDealSharingHandler(leadService)
	productHandler := handler.NewProductHandler(leadService)
	scoHandler := handler.NewSCOHandler(scoService)
	firmHandler := handler.NewFirmHandler(firmService)
	genDocHandler := handler.NewGeneratedDocHandler(genDocService, taskClient)
	notifHandler := handler.NewNotificationHandler(notifService)
	complianceHandler := handler.NewComplianceHandler(complianceService)
	globalComplianceHandler := handler.NewGlobalComplianceHandler(db, firmRepo)
	searchHandler := handler.NewSearchHandler(searchService)
	lcComplianceHandler := handler.NewLcComplianceHandler(db)
	schemaHandler := handler.NewSchemaHandler(ruleEngine)
	sanctionsHandler := handler.NewSanctionsHandler(db, osClient, nil, serperService, geminiService)
	productIntelligenceHandler := handler.NewProductIntelligenceHandler(db, productIntelligenceService)
	shipmentHandler := handler.NewShipmentHandler(shipmentService)
	webhookHandler := handler.NewWebhookHandler(shipmentRepo)
	auditHandler := handler.NewAuditHandler(auditSvc)
	jobHandler := handler.NewJobHandler(taskClient, redisOpt)
	ftaHandler := handler.NewFtaHandler(ftaService)
	spaClauseHandler := handler.NewSpaClauseHandler(spaClauseService)
	clauseLibraryHandler := handler.NewClauseLibraryHandler(clauseLibraryService)
	tariffSvc := tariff.GetGlobalTariffScheduleService(db)
	tariffHandler := handler.NewTariffHandler(tariffSvc)

	// ── 7. Setup router ────────────────────────────────────────
	routerEngine := router.Setup(
		authHandler,
		leadHandler,
		analyticsHandler,
		dealActivityHandler,
		documentHandler,
		dealHealthHandler,
		dealSharingHandler,
		productHandler,
		scoHandler,
		firmHandler,
		genDocHandler,
		notifHandler,
		complianceHandler,
		globalComplianceHandler,
		searchHandler,
		lcComplianceHandler,
		schemaHandler,
		sanctionsHandler,
		productIntelligenceHandler,
		shipmentHandler,
		webhookHandler,
		auditHandler,
		jobHandler,
		ftaHandler,
		spaClauseHandler,
		clauseLibraryHandler,
		tariffHandler,
		auditWriter,
		cfg.UploadDir,
		cfg.JWTSecret,
		redisClient,
	)

	// ── 7.5 Start background jobs ──────────────────────────────
	scannerService.StartScanner()
	archivalService.StartArchivalCron()
	govEscalationWorker := governance.NewEscalationWorker(db, 5*time.Minute)
	govEscalationWorker.Start()

	// OFAC Monitor & Official Watchlist Sync Cron Job (Layer 3)
	// Note: Retired OFAC RSS (Jan 2025) and broken EUR-Lex /RSSFL removed; real additions/removals
	// are now computed safely inside WatchlistSyncService via snapshot diffing (with >=80% count guard).
	go func() {
		log.Println("[OFAC Cron] Starting 24-hour OFAC & Official Watchlist sync...")
		if err := watchlistSync.SyncAllIfStale(24 * time.Hour); err != nil {
			log.Printf("[WatchlistSync] Startup sync warning: %v", err)
		}
		service.FetchFederalRegisterOFACNotices(db)

		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			log.Println("[OFAC Cron] Running scheduled OFAC & Official Watchlist sync...")
			_ = watchlistSync.SyncAll()
			service.FetchFederalRegisterOFACNotices(db)
		}
	}()

	if err := taskServer.Start(); err != nil {
		log.Fatalf("Failed to start task server: %v", err)
	}

	// ── 8. Start server with graceful shutdown ─────────────────
	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: routerEngine,
	}

	// Run server in a goroutine so we can catch signals below
	go func() {
		log.Printf("Magic happens on port 🧞 %s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// ── 9. Block until SIGINT / SIGTERM ───────────────────────
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit
	log.Println("⏳ Shutdown signal received — stopping services...")

	// ── 10. Graceful shutdown (5 second deadline) ─────────────
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Stop accepting new HTTP requests
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("⚠️  HTTP server forced to close: %v", err)
	}

	// Stop background workers
	govEscalationWorker.Stop()
	aisStreamService.Stop()
	airTrackingService.Stop()
	taskServer.Stop()
	auditWriter.Stop()

	log.Println("✅ Server exited cleanly")
}
