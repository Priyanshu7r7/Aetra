package router

import (
	"net/http"

	"exim-backend/internal/handler"
	"exim-backend/internal/middleware"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

// Setup creates and configures the Gin router with all routes.
func Setup(authHandler *handler.AuthHandler, leadHandler *handler.LeadHandler, scoHandler *handler.SCOHandler, firmHandler *handler.FirmHandler, genDocHandler *handler.GeneratedDocHandler, uploadDir string, jwtSecret string) *gin.Engine {
	r := gin.Default()

	// CORS configuration
	corsConfig := cors.DefaultConfig()
	corsConfig.AllowAllOrigins = true
	corsConfig.AllowHeaders = []string{"Origin", "Content-Length", "Content-Type", "Authorization"}
	r.Use(cors.New(corsConfig))

	// Serve uploaded files statically
	r.Static("/uploads", "./"+uploadDir)

	// Health check
	r.GET("/ping", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "pong"})
	})

	// API routes
	api := r.Group("/api")
	{
		// Public auth routes
		api.POST("/auth/signup", authHandler.SignUp)
		api.POST("/auth/login", authHandler.Login)

		// Protected routes — require valid JWT
		protected := api.Group("")
		protected.Use(middleware.AuthMiddleware(jwtSecret))
		{
			// User management
			protected.GET("/users/me", authHandler.GetMe)
			protected.POST("/users", middleware.RequireRole("firm_owner", "manager"), authHandler.CreateUser)
			protected.GET("/users/my-team", middleware.RequireRole("firm_owner", "manager"), authHandler.GetMyTeam)
			protected.GET("/users/firm-owners", middleware.RequireRole("super_admin"), authHandler.GetAllFirmOwners)
			protected.DELETE("/users/:id", middleware.RequireRole("super_admin"), authHandler.DeleteUser)

			// Lead routes (accessible by firm_owner, manager, employee)
			protected.GET("/leads", leadHandler.GetAll)
			protected.POST("/leads", leadHandler.Create)
			protected.GET("/leads/deleted", leadHandler.GetDeleted)
			protected.POST("/leads/bulk-delete", leadHandler.BulkDelete)
			protected.POST("/leads/restore-all", leadHandler.RestoreDeleted)
			protected.POST("/leads/:id/restore", leadHandler.Restore)
			protected.DELETE("/leads/:id/permanent", leadHandler.PermanentDelete)
			protected.DELETE("/leads/deleted", leadHandler.EmptyDeleted)
			protected.GET("/leads/:id", leadHandler.GetByID)
			protected.PUT("/leads/:id", leadHandler.Update)
			protected.PUT("/leads/:id/platform", leadHandler.AddPlatform)
			protected.PUT("/leads/:id/status", leadHandler.UpdateStatus)
			protected.POST("/leads/:id/products", leadHandler.AddProduct)
			protected.GET("/leads/:id/products/deleted", leadHandler.GetDeletedProductsByLead)
			protected.POST("/leads/products/:id/restore", leadHandler.RestoreProduct)
			protected.PUT("/leads/products/:id", leadHandler.UpdateProduct)
			protected.PATCH("/leads/products/:id/stage", leadHandler.UpdateProductStage)
			protected.PATCH("/leads/products/:id/rfq", leadHandler.UpdateProductRFQ)
			protected.POST("/leads/products/:id/documents", leadHandler.UploadProductDocument)
			protected.DELETE("/leads/products/:id/documents/:stage", leadHandler.DeleteProductDocument)
			protected.DELETE("/leads/products/:id", leadHandler.RemoveProduct)
			protected.POST("/leads/products/:id/activities", leadHandler.AddActivity)
			protected.DELETE("/leads/activities/:id", leadHandler.DeleteActivity)

			// SCO routes
			protected.POST("/leads/:id/sco", scoHandler.Upload)

			// Firm Profile routes
			protected.GET("/firm/profile", middleware.RequireRole("firm_owner", "individual"), firmHandler.GetProfile)
			protected.PUT("/firm/profile", middleware.RequireRole("firm_owner", "individual"), firmHandler.SaveProfile)
			protected.POST("/firm/profile/stamp", middleware.RequireRole("firm_owner", "individual"), firmHandler.UploadStamp)
			protected.POST("/firm/profile/signature", middleware.RequireRole("firm_owner", "individual"), firmHandler.UploadSignature)

			// Document Generation routes
			protected.POST("/leads/products/:id/generate/:docType", genDocHandler.Generate)
			protected.GET("/leads/products/:id/generated", genDocHandler.List)
			protected.GET("/leads/products/generated/:docId", genDocHandler.GetOne)
			protected.DELETE("/leads/products/generated/:docId", genDocHandler.Delete)
			protected.PATCH("/leads/products/generated/:docId/finalize", genDocHandler.Finalize)

			// Analytics routes (Phase 6)
			protected.GET("/analytics/dashboard", leadHandler.GetAnalytics)
		}
	}

	return r
}
