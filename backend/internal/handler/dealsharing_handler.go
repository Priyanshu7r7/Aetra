package handler

import (
	"net/http"
	"strconv"

	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
)

type DealSharingHandler struct {
	service *service.LeadService
}

func NewDealSharingHandler(s *service.LeadService) *DealSharingHandler {
	return &DealSharingHandler{service: s}
}

// GenerateShareToken handles POST /api/leads/products/:id/share-token
func (h *DealSharingHandler) GenerateShareToken(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id"})
		return
	}

	token, err := h.service.GenerateShareToken(uint(productID), getTargetFirmID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"token": token,
	})
}

// GetSharedDeal handles GET /api/share/:token
func (h *DealSharingHandler) GetSharedDeal(c *gin.Context) {
	token := c.Param("token")
	if token == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "token is required"})
		return
	}

	resp, err := h.service.GetDealByShareToken(token)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "This deal status link is no longer valid."})
		return
	}

	// Add Phase meta info (logic from PIPELINE_STAGES)
	phases := map[int]struct{ name, desc string }{
		1: {"Buyer Qualification", "You have received an enquiry from a buyer. Quotation & Proforma stage."},
		2: {"Payment Arrangement", "The buyer is arranging payment via TT or Letter of Credit."},
		3: {"Pre-Shipment Preparation", "Goods are being produced, sourced, or prepared for shipment."},
		4: {"Export Clearance", "Customs declaration is being filed with authorities."},
		5: {"Shipment", "Goods are loaded on the vessel. Bill of Lading stage."},
		6: {"Post-Shipment Documents", "Obtaining final Commercial Invoice and Origin Certificate."},
		7: {"Payment Collection", "Documents presented to bank or buyer for final payment."},
	}

	if meta, ok := phases[resp.CurrentPhaseNumber]; ok {
		resp.CurrentPhaseName = meta.name
		resp.CurrentPhaseDescription = meta.desc
	}

	c.JSON(http.StatusOK, resp)
}

// AcknowledgeDeal handles POST /api/share/:token/acknowledge
func (h *DealSharingHandler) AcknowledgeDeal(c *gin.Context) {
	token := c.Param("token")
	if token == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "token is required"})
		return
	}

	userID := c.GetUint("user_id")
	role := c.GetString("role")

	if role != "buyer" && role != "firm_owner" {
		c.JSON(http.StatusForbidden, gin.H{"error": "only buyers or firm owners can acknowledge deals"})
		return
	}

	err := h.service.AcknowledgeDeal(token, userID)
	if err != nil {
		if err.Error() == "deal already acknowledged" {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Deal successfully acknowledged"})
}
