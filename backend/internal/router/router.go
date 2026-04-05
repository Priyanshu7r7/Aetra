package router

import (
	"net/http"

	"exim-backend/internal/handler"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

// Setup creates and configures the Gin router with all routes.
func Setup(leadHandler *handler.LeadHandler, scoHandler *handler.SCOHandler, uploadDir string) *gin.Engine {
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

	// API v1 routes
	api := r.Group("/api")
	{
		// Lead routes
		api.GET("/leads", leadHandler.GetAll)
		api.POST("/leads", leadHandler.Create)
		api.GET("/leads/deleted", leadHandler.GetDeleted) // Register this BEFORE /leads/:id to avoid conflict
		api.POST("/leads/bulk-delete", leadHandler.BulkDelete)
		api.POST("/leads/restore-all", leadHandler.RestoreDeleted)
		api.POST("/leads/:id/restore", leadHandler.Restore)
		api.DELETE("/leads/:id/permanent", leadHandler.PermanentDelete)
		api.DELETE("/leads/deleted", leadHandler.EmptyDeleted)
		api.GET("/leads/:id", leadHandler.GetByID)
		api.PUT("/leads/:id", leadHandler.Update)
		api.PUT("/leads/:id/platform", leadHandler.AddPlatform)
		api.PUT("/leads/:id/status", leadHandler.UpdateStatus)
		api.POST("/leads/:id/products", leadHandler.AddProduct)
		api.PUT("/leads/products/:id", leadHandler.UpdateProduct)
		api.PATCH("/leads/products/:id/stage", leadHandler.UpdateProductStage)
		api.PATCH("/leads/products/:id/rfq", leadHandler.UpdateProductRFQ)
		api.POST("/leads/products/:id/documents", leadHandler.UploadProductDocument)
		api.DELETE("/leads/products/:id/documents/:stage", leadHandler.DeleteProductDocument)
		api.DELETE("/leads/products/:id", leadHandler.RemoveProduct)
		api.POST("/leads/products/:id/activities", leadHandler.AddActivity)
		api.DELETE("/leads/activities/:id", leadHandler.DeleteActivity)


		// SCO routes
		api.POST("/leads/:id/sco", scoHandler.Upload)
	}

	return r
}
