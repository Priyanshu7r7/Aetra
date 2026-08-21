package router

import (
	"net/http"

	"exim-backend/internal/handler"
	"exim-backend/internal/middleware"
	"exim-backend/internal/audit"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"time"
)

// Setup creates and configures the Gin router with all routes.
func Setup(authHandler *handler.AuthHandler, leadHandler *handler.LeadHandler, scoHandler *handler.SCOHandler, firmHandler *handler.FirmHandler, genDocHandler *handler.GeneratedDocHandler, notifHandler *handler.NotificationHandler, complianceHandler *handler.ComplianceHandler, globalComplianceHandler *handler.GlobalComplianceHandler, searchHandler *handler.SearchHandler, lcComplianceHandler *handler.LcComplianceHandler, schemaHandler *handler.SchemaHandler, sanctionsHandler *handler.SanctionsHandler, productIntelligenceHandler *handler.ProductIntelligenceHandler, shipmentHandler *handler.ShipmentHandler, webhookHandler *handler.WebhookHandler, auditHandler *handler.AuditHandler, jobHandler *handler.JobHandler, auditWriter *audit.Writer, uploadDir string, jwtSecret string, redisClient *redis.Client) *gin.Engine {
	r := gin.Default()

	configHandler := handler.NewConfigHandler()

	// CORS configuration
	corsConfig := cors.DefaultConfig()
	corsConfig.AllowOrigins = []string{"http://localhost:4200"}
	corsConfig.AllowCredentials = true
	corsConfig.AllowHeaders = []string{"Origin", "Content-Length", "Content-Type", "Authorization"}
	r.Use(cors.New(corsConfig))

	// Local fallback for R2 bypass
	r.Static("/uploads", "./uploads")


	// Health check
	r.GET("/ping", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "pong"})
	})

	// Root path welcome status
	r.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":      "running",
			"application": "Revoxim EXIM Backend",
			"version":     "1.0.0",
		})
	})

	// Favicon bypass
	r.GET("/favicon.ico", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	// API routes
	api := r.Group("/api")
	api.Use(middleware.GlobalRateLimit())
	{
		// Public auth routes
		api.POST("/auth/signup", authHandler.SignUp)
		api.POST("/auth/login", middleware.AuthRateLimit(), authHandler.Login)
		api.POST("/auth/refresh", middleware.AuthRateLimit(), authHandler.Refresh)
		api.GET("/share/:token", leadHandler.GetSharedDeal)

		// Webhooks (Public, but secured via HMAC signatures inside the handler)
		api.POST("/webhooks/terminal49", webhookHandler.HandleTerminal49Webhook)

		// Protected routes — require valid JWT
		protected := api.Group("")
		protected.Use(middleware.AuthMiddleware(jwtSecret))
		protected.Use(middleware.UserRateLimit())
		protected.Use(middleware.AuditMiddleware(auditWriter))
		{
			// ── Jobs ──────────────────────────────────────────────────
			protected.GET("/jobs/:id", jobHandler.GetJobStatus)

			// Admin
			protected.GET("/admin/audit-logs", middleware.RequireRole("super_admin", "firm_owner"), auditHandler.GetLogs)

			// Auth
			protected.GET("/auth/me", authHandler.GetMe)
			protected.POST("/auth/logout", authHandler.Logout)
			protected.PUT("/auth/password", authHandler.ChangePassword)

			// Shipments tracking
			protected.POST("/shipments/track", shipmentHandler.TrackNewShipment)
			protected.GET("/shipments/:id", shipmentHandler.GetShipmentByID)
			protected.GET("/shipments/deal/:product_id", shipmentHandler.GetDealShipment)
			protected.GET("/shipments/global", shipmentHandler.GetGlobalShipments)
			protected.PUT("/shipments/:id/mmsi", shipmentHandler.UpdateMMSI)
			protected.PUT("/shipments/:id/mode", shipmentHandler.UpdateTransportMode)
			protected.GET("/shipments/:id/track", shipmentHandler.GetTrackHistory)
			protected.POST("/users", middleware.RequireRole("firm_owner", "manager"), authHandler.CreateUser)
			protected.GET("/users/my-team", middleware.RequireRole("firm_owner", "manager"), authHandler.GetMyTeam)
			protected.GET("/users/platform-tenants", middleware.RequireRole("super_admin"), authHandler.GetAllPlatformTenants)
			protected.DELETE("/users/:id", middleware.RequireRole("super_admin"), authHandler.DeleteUser)
			protected.PUT("/users/:id", middleware.RequireRole("super_admin"), authHandler.UpdateUser)

			// Archive Bin
			protected.GET("/archive", leadHandler.GetArchiveItems)

			// Lead routes (accessible by firm_owner, manager, employee)
			protected.GET("/leads", leadHandler.GetAll)
			protected.POST("/leads", leadHandler.Create)
			protected.GET("/leads/deleted", leadHandler.GetDeleted)
			protected.POST("/leads/bulk-delete", leadHandler.BulkDelete)
			protected.POST("/leads/restore-all", leadHandler.RestoreDeleted)
			protected.PUT("/leads/:id/restore", leadHandler.Restore)
			protected.DELETE("/leads/:id", leadHandler.Delete)
			protected.DELETE("/leads/:id/permanent", leadHandler.PermanentDelete)
			protected.DELETE("/leads/deleted", leadHandler.EmptyDeleted)
			protected.GET("/leads/:id", leadHandler.GetByID)
			protected.PUT("/leads/:id", leadHandler.Update)
			protected.PATCH("/leads/:id/notes", leadHandler.UpdateLeadNotes)
			protected.PUT("/leads/:id/platform", leadHandler.AddPlatform)
			protected.PUT("/leads/:id/status", leadHandler.UpdateStatus)
			protected.POST("/leads/:id/products", leadHandler.AddProduct)
			protected.GET("/leads/:id/products/deleted", leadHandler.GetDeletedProductsByLead)
			protected.POST("/leads/:id/products/restore-all", leadHandler.RestoreAllProducts)
			protected.DELETE("/leads/:id/products/deleted", leadHandler.EmptyDeletedProductsByLead)
			protected.PUT("/leads/products/:id/restore", leadHandler.RestoreProduct)
			protected.PUT("/leads/products/:id", leadHandler.UpdateProduct)
			protected.PATCH("/leads/products/:id/stage", leadHandler.UpdateProductStage)
			protected.PATCH("/leads/products/:id/notes", leadHandler.UpdateProductNotes)
			protected.PATCH("/leads/products/:id/rfq", leadHandler.UpdateProductRFQ)
			protected.PATCH("/leads/products/:id/payment-method", leadHandler.UpdatePaymentMethod)
			protected.POST("/leads/products/:id/documents", leadHandler.UploadProductDocument)
			protected.GET("/leads/products/:id/documents/vault", leadHandler.GetVaultDocuments)
			protected.GET("/leads/products/:id/documents/bulk", leadHandler.BulkDownloadDocuments)
			protected.POST("/leads/documents/:id/verify", leadHandler.VerifyDocument)
			protected.DELETE("/leads/products/:id/documents/:stage", leadHandler.DeleteProductDocument)
			protected.DELETE("/leads/products/:id", leadHandler.RemoveProduct)
			protected.DELETE("/leads/products/:id/permanent", leadHandler.PermanentDeleteProduct)
			protected.POST("/leads/products/:id/activities", leadHandler.AddActivity)
			protected.DELETE("/leads/activities/:id", leadHandler.DeleteActivity)
			protected.GET("/leads/products/:id/health", leadHandler.GetProductHealth)
			protected.GET("/leads/products/:id/costs", leadHandler.GetDealCosts)
			protected.PUT("/leads/products/:id/costs", leadHandler.UpsertDealCosts)
			protected.POST("/leads/products/:id/duplicate", leadHandler.DuplicateProduct)
			protected.POST("/leads/products/:id/share-token", leadHandler.GenerateShareToken)
			protected.GET("/leads/products/:id/readiness/:docType", leadHandler.GetDocumentReadiness)
			protected.POST("/leads/products/:id/copy-shipment-to/:targetId", leadHandler.CopyShipmentDetails)
			
			// Confirmations
			protected.GET("/leads/products/:id/confirmations", leadHandler.GetDealConfirmations)
			protected.POST("/leads/products/:id/confirmations", leadHandler.SaveDealConfirmation)
			protected.DELETE("/leads/products/:id/confirmations/:key", leadHandler.DeleteDealConfirmation)
			protected.GET("/search", searchHandler.Search)
			protected.GET("/products/schema", schemaHandler.GetProductSchema)

			// SCO routes
			protected.POST("/leads/:id/sco", scoHandler.Upload)

			// Firm Profile routes
			protected.GET("/firm/profile", middleware.APICache(redisClient, 5*time.Minute), middleware.RequireRole("firm_owner", "individual"), firmHandler.GetProfile)
			protected.PUT("/firm/profile", middleware.RequireRole("firm_owner", "individual"), firmHandler.SaveProfile)
			protected.POST("/firm/profile/stamp", middleware.RequireRole("firm_owner", "individual"), firmHandler.UploadStamp)
			protected.POST("/firm/profile/signature", middleware.RequireRole("firm_owner", "individual"), firmHandler.UploadSignature)
			protected.POST("/firm/profile/logo", middleware.RequireRole("firm_owner", "individual"), firmHandler.UploadLogo)

			// Document Generation routes
			protected.POST("/leads/products/:id/generate/:docType", genDocHandler.Generate)
			protected.GET("/leads/products/:id/generated", genDocHandler.List)
			protected.GET("/leads/products/generated/:docId", genDocHandler.GetOne)
			protected.GET("/leads/products/generated/:docId/versions", genDocHandler.GetVersions)
			protected.DELETE("/leads/products/generated/:docId", genDocHandler.Delete)
			protected.PATCH("/leads/products/generated/:docId/finalize", genDocHandler.Finalize)
			protected.GET("/leads/products/generated/:docId/pdf", genDocHandler.DownloadPDF)
			protected.POST("/leads/products/generated/:docId/send", genDocHandler.SendEmail)

			// Analytics routes (Phase 6)
			protected.GET("/analytics/dashboard", leadHandler.GetAnalytics)
			protected.GET("/analytics/export", leadHandler.ExportCSV)
			protected.GET("/leads/products/:id/diary", leadHandler.ExportDealDiary)

			// System routes
			protected.GET("/system/config", middleware.APICache(redisClient, 1*time.Hour), configHandler.GetSystemConfig)

			// Notification routes
			protected.GET("/notifications", notifHandler.GetNotifications)
			protected.GET("/notifications/unread-count", notifHandler.GetUnreadCount)
			protected.PATCH("/notifications/:id/read", notifHandler.MarkRead)
			protected.PATCH("/notifications/read-all", notifHandler.MarkAllRead)

			// Compliance routes
			protected.GET("/compliance/rules", middleware.APICache(redisClient, 1*time.Hour), complianceHandler.GetRules)
			protected.GET("/products/:id/intelligence", productIntelligenceHandler.GetProductIntelligence)
			protected.GET("/leads/products/:id/lc-compliance", lcComplianceHandler.GetLcCompliance)
			protected.PUT("/leads/products/:id/lc-compliance", lcComplianceHandler.UpdateLcCompliance)

			// India Compliance routes (403 for non-IN firms — enforced in handler)
			protected.POST("/compliance/products/:id/mark-payment", globalComplianceHandler.MarkPaymentReceived)
			protected.PUT("/compliance/products/:id/export-declaration-status", globalComplianceHandler.UpdateExportDeclarationStatus)
			protected.GET("/compliance/export-declarations", globalComplianceHandler.GetExportDeclarations)

			// Sanctions Screening routes
			protected.GET("/compliance/deal/:dealId/status", sanctionsHandler.GetDealStatus)
			protected.GET("/compliance/deal/:dealId/history", sanctionsHandler.GetDealHistory)
			protected.POST("/compliance/deal/:dealId/screen/manual", sanctionsHandler.ManualScreen)
			protected.POST("/compliance/override", sanctionsHandler.CreateOverride)
			protected.GET("/compliance/lead/:leadId/status", sanctionsHandler.GetLeadStatus)
			protected.GET("/compliance/health", sanctionsHandler.HealthCheck)
			protected.GET("/compliance/deal/:dealId/certificate", sanctionsHandler.GetComplianceCertificate)
		}
	}

	return r
}
