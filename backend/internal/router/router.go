package router

import (
	"net/http"

	"exim-backend/internal/audit"
	"exim-backend/internal/authz"
	"exim-backend/internal/billing"
	"exim-backend/internal/governance"
	"exim-backend/internal/handler"
	"exim-backend/internal/middleware"
	"exim-backend/internal/models"
	"exim-backend/internal/service"
	"exim-backend/internal/service/ledger"

	"encoding/json"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// Setup creates and configures the Gin router with all routes.
func Setup(
	authHandler *handler.AuthHandler,
	leadHandler *handler.LeadHandler,
	analyticsHandler *handler.AnalyticsHandler,
	dealActivityHandler *handler.DealActivityHandler,
	documentHandler *handler.DocumentHandler,
	dealHealthHandler *handler.DealHealthHandler,
	dealSharingHandler *handler.DealSharingHandler,
	productHandler *handler.ProductHandler,
	scoHandler *handler.SCOHandler,
	firmHandler *handler.FirmHandler,
	genDocHandler *handler.GeneratedDocHandler,
	notifHandler *handler.NotificationHandler,
	complianceHandler *handler.ComplianceHandler,
	globalComplianceHandler *handler.GlobalComplianceHandler,
	searchHandler *handler.SearchHandler,
	lcComplianceHandler *handler.LcComplianceHandler,
	schemaHandler *handler.SchemaHandler,
	sanctionsHandler *handler.SanctionsHandler,
	productIntelligenceHandler *handler.ProductIntelligenceHandler,
	shipmentHandler *handler.ShipmentHandler,
	webhookHandler *handler.WebhookHandler,
	auditHandler *handler.AuditHandler,
	jobHandler *handler.JobHandler,
	ftaHandler *handler.FtaHandler,
	spaClauseHandler *handler.SpaClauseHandler,
	clauseLibraryHandler *handler.ClauseLibraryHandler,
	tariffHandler *handler.TariffHandler,
	auditWriter *audit.Writer,
	uploadDir string,
	jwtSecret string,
	redisClient *redis.Client,
) *gin.Engine {
	r := gin.Default()

	configHandler := handler.NewConfigHandler()
	catalogHandler := handler.NewCatalogHandler()
	db := leadHandler.Service().DB()
	authzResolver := authz.NewResolver(db)
	billingResolver := billing.NewResolver(db)
	billingSvc := billing.NewSubscriptionService(db, billingResolver, authzResolver)
	billingAdminHandler := handler.NewBillingAdminHandler(billingSvc)
	authHandler.SetAuthzResolver(authzResolver)
	authHandler.SetBillingResolver(billingResolver)
	govEngine := governance.NewEngine(db)
	govEngine.SetApplyApprovedCallback(governance.ApplyApprovedDomainEffect)
	dealLedgerSvc := service.NewDealLedgerService(db)
	govEngine.SetLedgerCallback(func(tx *gorm.DB, req *models.ApprovalRequest, eventType string, actor governance.ActorMeta, reason string) error {
		if req.ProductID == nil || *req.ProductID == 0 {
			return nil
		}
		actorCtx := ledger.ResolveActorFromDB(tx, actor.UserID, req.FirmID, actor.Role, ledger.SourceUserUI, actor.ClientIP)
		makerCtx := ledger.ResolveActorFromDB(tx, req.MakerUserID, req.FirmID, "", ledger.SourceUserUI, "")
		decisionWord := strings.ToUpper(strings.TrimSpace(eventType))
		eventLower := strings.ToLower(strings.TrimSpace(eventType))
		summary := "Approval " + eventLower + ": " + req.EntityType
		if req.Summary != "" {
			summary += " — " + req.Summary
		}
		if makerCtx.Name != "" && actorCtx.UserID != req.MakerUserID {
			summary += " (prepared by " + makerCtx.Name + ", " + eventLower + " by " + actorCtx.Name + ")"
		}
		metaBytes, _ := json.Marshal(map[string]interface{}{
			"kind":          "four_eyes_decision",
			"approval_id":   req.ID,
			"entity_type":   req.EntityType,
			"decision":      decisionWord,
			"maker_user_id": req.MakerUserID,
			"maker_name":    makerCtx.Name,
			"maker_role":    makerCtx.Role,
			"checker_name":  actorCtx.Name,
			"checker_role":  actorCtx.Role,
			"reason":        strings.TrimSpace(reason),
		})
		_, err := dealLedgerSvc.AppendEventTx(tx, service.AppendLedgerEventInput{
			ProductID:        *req.ProductID,
			EventClass:       models.EventClassGovernanceApproval,
			Visibility:       models.VisibilityComplianceLocked,
			Direction:        "INTERNAL",
			ActivityType:     "approval_" + eventLower,
			Summary:          summary,
			Remarks:          reason,
			DiffJSON:         string(metaBytes),
			LinkedEntityType: "approval_request",
			LinkedEntityID:   &req.ID,
			Actor:            actorCtx,
		})
		return err
	})
	govHandler := handler.NewGovernanceHandler(db, govEngine, billingResolver)
	activityFeedHandler := handler.NewActivityFeedHandler(db)
	firmHandler.SetGovernanceEngine(govEngine)
	shipmentHandler.SetDB(db)
	verifyHandler := handler.NewVerifyHandler(db)
	accessControlHandler := handler.NewAccessControlHandler(db, authzResolver)
	orgHierarchyHandler := handler.NewOrgHierarchyHandler(db, authzResolver)
	ownershipHandler := handler.NewOwnershipHandler(db, authzResolver, authHandler.AuthService())
	ownershipHandler.SetBillingResolver(billingResolver)
	readinessHandler := handler.NewReadinessHandler(db)
	kybHandler := handler.NewKybHandler(db, uploadDir)
	leadNotesHandler := handler.NewLeadNotesHandler(db)
	dealActivityHandler.SetUploadDir(uploadDir)

	// CORS configuration
	corsConfig := cors.DefaultConfig()
	corsConfig.AllowOrigins = []string{"http://localhost:4200"}
	corsConfig.AllowCredentials = true
	corsConfig.AllowHeaders = []string{"Origin", "Content-Length", "Content-Type", "Authorization", "Idempotency-Key"}
	corsConfig.ExposeHeaders = []string{"X-Revoxim-Cert-ID"}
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
		api.GET("/documents/catalog", catalogHandler.GetCatalog)
		api.POST("/auth/signup", middleware.AuthRateLimit(), authHandler.SignUp)
		api.POST("/auth/buyer-signup", middleware.AuthRateLimit(), authHandler.BuyerSignup)
		api.POST("/auth/login", middleware.AuthRateLimit(), authHandler.Login)
		api.POST("/auth/refresh", middleware.AuthRateLimit(), authHandler.Refresh)
		api.GET("/share/:token", leadHandler.GetSharedDeal)
		api.GET("/public/verify/pack/:packUuid", dealActivityHandler.VerifyAuditPack)
		api.GET("/public/verify/cert/:certId", verifyHandler.VerifyCertificate)

		// Webhooks (Public, but secured via HMAC signatures inside the handler)
		api.POST("/webhooks/terminal49", webhookHandler.HandleTerminal49Webhook)

		// Protected routes — require valid JWT
		protected := api.Group("")
		protected.Use(middleware.AuthMiddleware(jwtSecret))
		protected.Use(middleware.UserRateLimit())
		protected.Use(middleware.AccessScopeMiddleware(authzResolver))
		protected.Use(middleware.SubscriptionGuard(billingResolver))
		protected.Use(middleware.RequireEntityOwnership(db))
		protected.Use(middleware.AuditMiddleware(auditWriter))
		{
			// ── Jobs ──────────────────────────────────────────────────
			protected.GET("/jobs/:id", jobHandler.GetJobStatus)

			// ── Billing & Entitlements (firm usage + upgrade funnel) ──
			protected.GET("/billing/entitlements", billingAdminHandler.GetEntitlements)
			protected.POST("/billing/upgrade-request", billingAdminHandler.RequestUpgrade)

			// Admin
			protected.GET("/admin/audit-logs", middleware.RequireRole("super_admin", "firm_owner"), auditHandler.GetLogs)
			adminBilling := protected.Group("/admin")
			adminBilling.Use(middleware.RequireRole("super_admin"))
			{
				adminBilling.GET("/plans", billingAdminHandler.ListPlans)
				adminBilling.POST("/plans", billingAdminHandler.CreatePlan)
				adminBilling.PUT("/plans/:id", billingAdminHandler.UpdatePlan)
				adminBilling.GET("/subscriptions", billingAdminHandler.ListTenantSubscriptions)
				adminBilling.PUT("/firms/:firmId/subscription", billingAdminHandler.AssignFirmSubscription)
				adminBilling.POST("/firms/:firmId/tokens", billingAdminHandler.AdjustFirmTokens)
				adminBilling.GET("/firms/:firmId/token-ledger", billingAdminHandler.ListTokenLedger)
				adminBilling.GET("/upgrade-requests", billingAdminHandler.ListUpgradeRequests)
				adminBilling.POST("/upgrade-requests/:id/resolve", billingAdminHandler.ResolveUpgradeRequest)
				adminBilling.GET("/audit-events", billingAdminHandler.ListAdminAuditEvents)
			}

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
			protected.GET("/users/my-team-summary", middleware.RequireRole("firm_owner", "manager", "super_admin"), ownershipHandler.GetMyTeamSummary)
			protected.GET("/users/assignable", middleware.RequireRole("firm_owner", "manager", "super_admin"), ownershipHandler.GetAssignableUsers)
			protected.POST("/users/:id/reassign-and-deactivate", middleware.RequireRole("firm_owner", "manager", "super_admin"), ownershipHandler.ReassignAndDeactivate)
			protected.PUT("/users/:id/manager", middleware.RequireRole("firm_owner", "super_admin"), orgHierarchyHandler.UpdateUserManager)
			protected.GET("/users/platform-tenants", middleware.RequireRole("super_admin"), authHandler.GetAllPlatformTenants)
			protected.DELETE("/users/:id", middleware.RequireRole("super_admin"), authHandler.DeleteUser)
			protected.PUT("/users/:id", middleware.RequireRole("super_admin"), authHandler.UpdateUser)

			// Archive Bin (view/restore for owner, individual, manager; permanent wipe for owner/individual only)
			protected.GET("/archive", middleware.RequireRole("firm_owner", "individual", "manager", "super_admin"), leadHandler.GetArchiveItems)

			// Lead routes (accessible by firm_owner, manager, employee; permanent delete locked to owner/individual)
			protected.GET("/leads", leadHandler.GetAll)
			protected.POST("/leads", leadHandler.Create)
			protected.GET("/leads/deleted", middleware.RequireRole("firm_owner", "individual", "manager", "super_admin"), leadHandler.GetDeleted)
			protected.GET("/leads/deals/:dealRef/resolve", leadHandler.ResolveDeal)
			protected.POST("/leads/bulk-delete", leadHandler.BulkDelete)
			protected.POST("/leads/restore-all", middleware.RequireRole("firm_owner", "individual", "manager", "super_admin"), leadHandler.RestoreDeleted)
			protected.PUT("/leads/:id/restore", middleware.RequireRole("firm_owner", "individual", "manager", "super_admin"), leadHandler.Restore)
			protected.DELETE("/leads/:id", leadHandler.Delete)
			protected.DELETE("/leads/:id/permanent", middleware.RequireRole("firm_owner", "individual", "super_admin"), leadHandler.PermanentDelete)
			protected.DELETE("/leads/deleted", middleware.RequireRole("firm_owner", "individual", "super_admin"), leadHandler.EmptyDeleted)
			protected.GET("/leads/:id", leadHandler.GetByID)
			protected.GET("/leads/:id/deals", leadHandler.GetLeadDeals)
			protected.PATCH("/leads/:id/owner", middleware.RequireRole("firm_owner", "manager", "super_admin"), ownershipHandler.ReassignLeadOwner)
			protected.PUT("/leads/:id", leadHandler.Update)
			protected.PATCH("/leads/:id/notes", leadHandler.UpdateLeadNotes)
			protected.GET("/leads/:id/notes", leadNotesHandler.ListNotes)
			protected.POST("/leads/:id/notes", leadNotesHandler.CreateNote)
			protected.PATCH("/leads/buyer-notes/:noteId", leadNotesHandler.UpdateNote)
			protected.DELETE("/leads/buyer-notes/:noteId", leadNotesHandler.DeleteNote)
			protected.PUT("/leads/:id/platform", leadHandler.AddPlatform)
			protected.PUT("/leads/:id/status", leadHandler.UpdateStatus)
			protected.POST("/leads/:id/products", leadHandler.AddProduct)
			protected.GET("/leads/:id/products/deleted", middleware.RequireRole("firm_owner", "individual", "manager", "super_admin"), leadHandler.GetDeletedProductsByLead)
			protected.POST("/leads/:id/products/restore-all", middleware.RequireRole("firm_owner", "individual", "manager", "super_admin"), leadHandler.RestoreAllProducts)
			protected.DELETE("/leads/:id/products/deleted", middleware.RequireRole("firm_owner", "individual", "super_admin"), leadHandler.EmptyDeletedProductsByLead)
			protected.PUT("/leads/products/:id/restore", middleware.RequireRole("firm_owner", "individual", "manager", "super_admin"), leadHandler.RestoreProduct)
			protected.PUT("/leads/products/:id", leadHandler.UpdateProduct)
			protected.PATCH("/leads/products/:id/stage", leadHandler.UpdateProductStage)
			protected.PATCH("/leads/products/:id/notes", leadHandler.UpdateProductNotes)
			protected.PATCH("/leads/products/:id/rfq", leadHandler.UpdateProductRFQ)
			protected.PATCH("/leads/products/:id/payment-method", leadHandler.UpdatePaymentMethod)
			protected.POST("/leads/products/:id/documents", leadHandler.UploadProductDocument)
			protected.GET("/leads/products/:id/documents/vault", leadHandler.GetVaultDocuments)
			protected.GET("/leads/products/:id/workspace-documents", documentHandler.GetWorkspaceDocuments)
			protected.POST("/leads/products/:id/workspace-documents/custom-slots", documentHandler.ManageCustomDocSlot)
			protected.POST("/leads/products/:id/workspace-documents/advisories/dismiss", documentHandler.DismissWorkspaceAdvisory)
			protected.POST("/leads/products/:id/documents/:docId/assign-shipment", documentHandler.AssignDocumentShipment)
			protected.GET("/leads/products/:id/documents/bulk", leadHandler.BulkDownloadDocuments)
			protected.POST("/leads/documents/:id/verify", leadHandler.VerifyDocument)
			protected.POST("/leads/documents/:id/verify-ai", leadHandler.AIVerifyDocument)
			protected.POST("/leads/documents/:id/override", documentHandler.OverrideDocument)
			protected.DELETE("/leads/products/:id/documents/:stage", leadHandler.DeleteProductDocument)
			protected.DELETE("/leads/products/:id", leadHandler.RemoveProduct)
			protected.DELETE("/leads/products/:id/permanent", middleware.RequireRole("firm_owner", "individual", "super_admin"), leadHandler.PermanentDeleteProduct)
			// Enterprise Deal Ledger, Structured Notes, Commitments & Evidence routes
			protected.GET("/leads/products/:id/ledger", dealActivityHandler.GetLedger)
			protected.POST("/leads/products/:id/activities", dealActivityHandler.AddActivity)
			protected.POST("/leads/activities/:id/amend", dealActivityHandler.AmendActivity)
			protected.DELETE("/leads/activities/:id", dealActivityHandler.DeleteActivity)
			protected.GET("/leads/activities/:id/evidence", dealActivityHandler.DownloadEvidence)
			protected.GET("/leads/products/:id/notes", dealActivityHandler.ListNotes)
			protected.POST("/leads/products/:id/notes", dealActivityHandler.CreateNote)
			protected.PATCH("/leads/notes/:noteId", dealActivityHandler.UpdateNote)
			protected.DELETE("/leads/notes/:noteId", dealActivityHandler.DeleteNote)
			protected.GET("/leads/commitments/alerts", dealActivityHandler.ListGlobalCommitmentAlerts)
			protected.GET("/leads/products/:id/commitments", dealActivityHandler.ListCommitments)
			protected.POST("/leads/products/:id/commitments", dealActivityHandler.CreateCommitment)
			protected.PATCH("/leads/commitments/:commitmentId", dealActivityHandler.UpdateCommitmentStatus)
			protected.GET("/leads/products/:id/health", leadHandler.GetProductHealth)
			protected.GET("/leads/products/:id/assignable-owners", middleware.RequireRole("firm_owner", "manager", "super_admin"), accessControlHandler.GetAssignableOwners)
			protected.PUT("/leads/products/:id/owner", middleware.RequireRole("firm_owner", "manager", "super_admin"), accessControlHandler.ReassignDealOwner)
			protected.GET("/leads/products/:id/costs", leadHandler.GetDealCosts)
			protected.PUT("/leads/products/:id/costs", leadHandler.UpsertDealCosts)
			protected.POST("/leads/products/:id/duplicate", leadHandler.DuplicateProduct)
			protected.POST("/leads/products/:id/share-token", leadHandler.GenerateShareToken)
			protected.GET("/leads/products/:id/readiness", readinessHandler.GetBatchReadiness)
			protected.GET("/leads/products/:id/readiness/:docType", readinessHandler.GetDocumentReadiness)
			protected.POST("/leads/products/:id/copy-shipment-to/:targetId", leadHandler.CopyShipmentDetails)

			// Product Shipments (via productHandler)
			protected.GET("/leads/:id/products/:productId/shipments", productHandler.GetProductShipments)
			protected.POST("/leads/:id/products/:productId/shipments", productHandler.CreateProductShipment)
			protected.PUT("/leads/:id/products/:productId/shipments/:shipment_id", productHandler.UpdateProductShipment)
			protected.DELETE("/leads/:id/products/:productId/shipments/:shipment_id", productHandler.DeleteProductShipment)

			// SPA Clauses
			protected.GET("/leads/:id/products/:productId/spa-clauses", spaClauseHandler.GetOverrides)
			protected.PUT("/leads/:id/products/:productId/spa-clauses/:clauseKey", spaClauseHandler.UpsertOverride)
			protected.DELETE("/leads/:id/products/:productId/spa-clauses/:clauseKey", spaClauseHandler.DeleteOverride)

			// ── Firm Clause Library (reusable sanitized SPA clauses) ──
			protected.GET("/clause-library", clauseLibraryHandler.GetClauses)
			protected.POST("/clause-library", clauseLibraryHandler.CreateClause)
			protected.PUT("/clause-library/:id", clauseLibraryHandler.UpdateClause)
			protected.DELETE("/clause-library/:id", clauseLibraryHandler.DeleteClause)
			// Confirmations & Sharing
			protected.POST("/share/:token/acknowledge", dealSharingHandler.AcknowledgeDeal)
			protected.GET("/leads/products/:id/confirmations", leadHandler.GetDealConfirmations)
			protected.POST("/leads/products/:id/confirmations", leadHandler.SaveDealConfirmation)
			protected.DELETE("/leads/products/:id/confirmations/:key", leadHandler.DeleteDealConfirmation)
			protected.GET("/search", searchHandler.Search)
			protected.GET("/products/schema", schemaHandler.GetProductSchema)
			protected.GET("/products/sector-licenses", schemaHandler.GetSectorLicenses)
			protected.GET("/tariff/lookup", tariffHandler.LookupTariffBenefit)

			// SCO routes
			protected.POST("/leads/:id/sco", scoHandler.Upload)

			// Firm Profile routes (read allowed for team members to populate docs/deals; writes owner/individual only)
			protected.GET("/firm/profile", middleware.APICache(redisClient, 5*time.Minute), middleware.RequireRole("firm_owner", "individual", "manager", "employee"), firmHandler.GetProfile)
			protected.GET("/firm/access-policy", middleware.RequireRole("firm_owner", "individual", "manager", "employee", "super_admin"), accessControlHandler.GetAccessPolicy)
			protected.PUT("/firm/access-policy", middleware.RequireRole("firm_owner", "individual"), accessControlHandler.UpdateAccessPolicy)
			protected.PUT("/firm/profile", middleware.RequireRole("firm_owner", "individual"), firmHandler.SaveProfile)
			protected.GET("/firm/governance-policy", middleware.RequireRole("firm_owner", "individual", "manager", "employee"), govHandler.GetGovernancePolicy)
			protected.PUT("/firm/governance-policy", middleware.RequireRole("firm_owner", "individual"), govHandler.UpdateGovernancePolicy)
			protected.POST("/firm/bank-change/revert", middleware.RequireRole("firm_owner", "individual"), govHandler.RevertBankChange)
			protected.POST("/firm/bank-change/acknowledge", middleware.RequireRole("firm_owner", "individual"), govHandler.AcknowledgeBankChange)

			// ── Governance & Four-Eyes Approvals ─────────────────────
			internalOnly := middleware.RequireRole("firm_owner", "individual", "manager", "employee", "super_admin")
			protected.GET("/approvals", internalOnly, govHandler.ListApprovals)
			protected.GET("/approvals/:id", internalOnly, govHandler.GetApprovalDetail)
			protected.POST("/approvals", internalOnly, govHandler.SubmitApproval)
			protected.POST("/approvals/:id/decide", internalOnly, govHandler.DecideApproval)
			protected.GET("/users/me/ooo", internalOnly, govHandler.GetMyOOO)
			protected.PUT("/users/me/ooo", internalOnly, govHandler.UpdateMyOOO)
			protected.GET("/users/ooo-candidates", internalOnly, govHandler.GetOOOCandidates)
			protected.PUT("/users/:id/desk", middleware.RequireRole("firm_owner", "manager"), govHandler.UpdateUserDesk)
			protected.POST("/firm/profile/stamp", middleware.RequireRole("firm_owner", "individual"), firmHandler.UploadStamp)
			protected.POST("/firm/profile/signature", middleware.RequireRole("firm_owner", "individual"), firmHandler.UploadSignature)
			protected.POST("/firm/profile/logo", middleware.RequireRole("firm_owner", "individual"), firmHandler.UploadLogo)

			// Document Generation routes
			protected.POST("/leads/products/:id/generate/:docType", genDocHandler.Generate)
			protected.GET("/leads/products/:id/generated", genDocHandler.List)
			protected.GET("/leads/products/generated/:docId", genDocHandler.GetOne)
			protected.GET("/leads/products/generated/:docId/versions", genDocHandler.GetVersions)
			protected.DELETE("/leads/products/generated/:docId", genDocHandler.Delete)
			protected.PATCH("/leads/products/generated/:docId/data", genDocHandler.UpdateData)
			protected.PATCH("/leads/products/generated/:docId/finalize", genDocHandler.Finalize)
			protected.GET("/leads/products/generated/:docId/pdf", genDocHandler.DownloadPDF)
			protected.POST("/leads/products/generated/:docId/send", genDocHandler.SendEmail)

			// Analytics routes (Phase 6)
			protected.GET("/analytics/dashboard", middleware.RequireRole("firm_owner", "individual", "manager", "employee"), leadHandler.GetAnalytics)
			protected.GET("/analytics/deals", middleware.RequireRole("firm_owner", "individual", "manager", "employee"), leadHandler.GetAnalyticsDeals)
			protected.GET("/analytics/activity", middleware.RequireRole("firm_owner", "individual", "manager", "employee"), activityFeedHandler.GetRecentActivity)
			protected.GET("/analytics/export", middleware.RequireRole("firm_owner", "individual", "manager", "employee"), leadHandler.ExportCSV)
			protected.GET("/leads/products/:id/diary", dealActivityHandler.ExportDealDiary)

			// System routes
			protected.GET("/system/config", middleware.APICache(redisClient, 1*time.Hour), configHandler.GetSystemConfig)

			// Notification routes
			protected.GET("/notifications", notifHandler.GetNotifications)
			protected.GET("/notifications/unread-count", notifHandler.GetUnreadCount)
			protected.PATCH("/notifications/:id/read", notifHandler.MarkRead)
			protected.PATCH("/notifications/read-all", notifHandler.MarkAllRead)

			// Compliance routes
			protected.GET("/trade-intelligence", ftaHandler.GetCached)
			protected.POST("/trade-intelligence", middleware.ForceRefreshRateLimit(), ftaHandler.Lookup)
			protected.GET("/compliance/rules", middleware.APICache(redisClient, 1*time.Hour), complianceHandler.GetRules)
			protected.GET("/products/:id/intelligence", productIntelligenceHandler.GetProductIntelligence)
			protected.POST("/products/:id/intelligence/unlock", middleware.ForceRefreshRateLimit(), productIntelligenceHandler.UnlockProductIntelligence)
			protected.GET("/products/:id/intelligence/report.pdf", productIntelligenceHandler.DownloadReportPDF)
			protected.POST("/products/:id/intelligence/select-hs", productIntelligenceHandler.SelectExactHS)
			protected.GET("/products/:id/intelligence/snapshots", productIntelligenceHandler.ListSnapshots)
			protected.POST("/products/:id/intelligence/snapshots", productIntelligenceHandler.SaveSnapshot)
			protected.POST("/products/:id/intelligence/apply-to-pnl", productIntelligenceHandler.ApplyToPnL)
			protected.GET("/products/:id/intelligence/origin-declaration", productIntelligenceHandler.GetOriginDeclaration)
			protected.PUT("/products/:id/intelligence/origin-declaration", productIntelligenceHandler.UpsertOriginDeclaration)
			protected.GET("/leads/products/:id/lc-compliance", lcComplianceHandler.GetLcCompliance)
			protected.PUT("/leads/products/:id/lc-compliance", lcComplianceHandler.UpdateLcCompliance)
			protected.GET("/leads/products/:id/compliance-matrix", complianceHandler.GetDealComplianceMatrix)

			// Global Export Compliance routes (firm internal roles only; buyer/super_admin blocked)
			complianceRoles := middleware.RequireRole("firm_owner", "individual", "manager", "employee")
			protected.POST("/compliance/products/:id/mark-payment", complianceRoles, globalComplianceHandler.MarkPaymentReceived)
			protected.PUT("/compliance/products/:id/export-declaration-status", complianceRoles, globalComplianceHandler.UpdateExportDeclarationStatus)
			protected.GET("/compliance/export-declarations", complianceRoles, globalComplianceHandler.GetExportDeclarations)

			// Sanctions Screening routes
			protected.GET("/compliance/deal/:dealId/status", sanctionsHandler.GetDealStatus)
			protected.GET("/compliance/deal/:dealId/history", sanctionsHandler.GetDealHistory)
			protected.POST("/compliance/deal/:dealId/screen/manual", sanctionsHandler.ManualScreen)
			protected.POST("/compliance/deal/:dealId/red-flag/acknowledge", sanctionsHandler.AcknowledgeRedFlag)
			protected.POST("/compliance/override", sanctionsHandler.CreateOverride)
			protected.GET("/compliance/lead/:leadId/status", sanctionsHandler.GetLeadStatus)
			protected.POST("/compliance/lead/:leadId/screen", sanctionsHandler.ManualScreenLead)
			protected.POST("/compliance/lead/:leadId/osint/refresh", sanctionsHandler.RefreshLeadOSINT)
			protected.GET("/compliance/lead/:leadId/history", kybHandler.GetLeadHistory)
			protected.GET("/compliance/lead/:leadId/kyb", kybHandler.GetLeadKYB)
			protected.POST("/compliance/lead/:leadId/kyb/documents", kybHandler.UploadKybDocument)
			protected.POST("/compliance/lead/kyb/documents/:docId/verify", kybHandler.VerifyKybDocument)
			protected.DELETE("/compliance/lead/kyb/documents/:docId", kybHandler.DeleteKybDocument)
			protected.GET("/compliance/lead/kyb/documents/:docId/download", kybHandler.DownloadKybDocument)
			protected.GET("/compliance/health", middleware.RequireRole("super_admin"), sanctionsHandler.HealthCheck)
			protected.GET("/compliance/deal/:dealId/certificate", sanctionsHandler.GetComplianceCertificate)
		}
	}

	return r
}
