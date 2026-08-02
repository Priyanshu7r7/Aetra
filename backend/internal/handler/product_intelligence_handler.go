package handler

import (
	"net/http"
	"strconv"

	"exim-backend/internal/models"
	"exim-backend/internal/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type ProductIntelligenceHandler struct {
	db      *gorm.DB
	service *service.ProductIntelligenceService
}

func NewProductIntelligenceHandler(db *gorm.DB, service *service.ProductIntelligenceService) *ProductIntelligenceHandler {
	return &ProductIntelligenceHandler{db: db, service: service}
}

func (h *ProductIntelligenceHandler) GetProductIntelligence(c *gin.Context) {
	productIDStr := c.Param("id")
	productID, err := strconv.ParseUint(productIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid product ID"})
		return
	}

	var product models.LeadProduct
	if err := h.db.First(&product, productID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Product not found"})
		return
	}

	if product.OriginCountry == "" || product.DestinationCountry == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Product must have origin and destination countries set"})
		return
	}

	intelligence, err := h.service.ExtractComponentCompliance(
		uint(productID),
		product.ProductName,
		product.HsCode,
		product.OriginCountry,
		product.DestinationCountry,
	)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate intelligence: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, intelligence)
}
