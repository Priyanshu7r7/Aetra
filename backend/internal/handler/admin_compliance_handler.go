package handler

import (
	"encoding/json"
	"net/http"

	"exim-backend/internal/models"
	"exim-backend/internal/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type AdminComplianceHandler struct {
	db      *gorm.DB
	gemini  *service.GeminiService
	scraper *service.ScraperService
	baseSvc *service.BaselineService
}

func NewAdminComplianceHandler(db *gorm.DB, gemini *service.GeminiService, scraper *service.ScraperService, baseSvc *service.BaselineService) *AdminComplianceHandler {
	return &AdminComplianceHandler{db: db, gemini: gemini, scraper: scraper, baseSvc: baseSvc}
}

func (h *AdminComplianceHandler) GetPendingUpdates(c *gin.Context) {
	var updates []models.ComplianceUpdate
	h.db.Where("status = ?", "PENDING").Find(&updates)
	c.JSON(http.StatusOK, updates)
}

func (h *AdminComplianceHandler) ApproveUpdate(c *gin.Context) {
	id := c.Param("id")
	var update models.ComplianceUpdate
	if err := h.db.First(&update, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "update not found"})
		return
	}

	// Upsert into ProductArchetype
	var proposed models.ProductArchetype
	if err := json.Unmarshal(update.ProposedRuleJSON, &proposed); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid proposed json"})
		return
	}

	var existing models.ProductArchetype
	if err := h.db.Where("hs_code_prefix = ? AND destination_country = ?", update.HSCodePrefix, update.DestinationCountry).First(&existing).Error; err == nil {
		existing.CategoryName = proposed.CategoryName
		existing.RequiredDocuments = proposed.RequiredDocuments
		existing.UISchema = proposed.UISchema
		existing.AdvisoryNotes = proposed.AdvisoryNotes
		existing.SpecialWarning = proposed.SpecialWarning
		h.db.Save(&existing)
	} else {
		proposed.HsCodePrefix = update.HSCodePrefix
		proposed.DestinationCountry = update.DestinationCountry
		h.db.Create(&proposed)
	}

	update.Status = "APPROVED"
	h.db.Save(&update)

	c.JSON(http.StatusOK, gin.H{"message": "approved successfully"})
}

func (h *AdminComplianceHandler) RunScraper(c *gin.Context) {
	go h.scraper.RunWeeklyScrape()
	c.JSON(http.StatusOK, gin.H{"message": "scraper triggered in background"})
}

func (h *AdminComplianceHandler) GenerateBaselines(c *gin.Context) {
	go func() {
		h.baseSvc.GenerateBaseline("IN", "India")
		h.baseSvc.GenerateBaseline("BR", "Brazil")
		h.baseSvc.GenerateBaseline("JP", "Japan")
	}()
	c.JSON(http.StatusOK, gin.H{"message": "baseline generation started"})
}
