package handler

import (
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"

	"exim-backend/internal/authz"
	"exim-backend/internal/dto"
	"exim-backend/internal/middleware"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// isAuthError checks if the error message indicates an unauthorized access attempt
func isAuthError(err error) bool {
	return strings.Contains(err.Error(), "unauthorized access")
}

// isNotFoundError checks if the error is a database record not found
func isNotFoundError(err error) bool {
	return strings.Contains(err.Error(), "record not found")
}

type ShipmentHandler struct {
	shipmentService service.ShipmentService
	db              *gorm.DB
}

func NewShipmentHandler(shipmentService service.ShipmentService) *ShipmentHandler {
	return &ShipmentHandler{shipmentService: shipmentService}
}

// SetDB attaches the database handle used for AccessScope validation on body IDs and global lists.
func (h *ShipmentHandler) SetDB(db *gorm.DB) {
	h.db = db
}

func (h *ShipmentHandler) TrackNewShipment(c *gin.Context) {
	firmID := getTargetFirmID(c)

	var req struct {
		BlNumber  string `json:"bl_number" binding:"required"`
		ProductID *uint  `json:"product_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid payload: bl_number is required"})
		return
	}
	if req.ProductID != nil && *req.ProductID > 0 && h.db != nil {
		scope, hasScope := middleware.GetAccessScope(c)
		if !hasScope {
			scope = authz.SystemScope(firmID)
		}
		allowed, err := authz.CanAccessDeal(h.db, scope, *req.ProductID, false)
		if err != nil || !allowed {
			c.JSON(http.StatusNotFound, gin.H{"error": "deal not found"})
			return
		}
	}

	shipment, err := h.shipmentService.TrackShipment(firmID, req.ProductID, req.BlNumber)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, dto.ToShipmentDTO(shipment))
}

func (h *ShipmentHandler) GetShipmentByID(c *gin.Context) {
	publicID := c.Param("id")
	if publicID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid shipment ID"})
		return
	}

	firmID := getTargetFirmID(c)
	shipment, err := h.shipmentService.GetShipmentByPublicID(publicID, firmID)
	if err != nil {
		if isAuthError(err) || isNotFoundError(err) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Shipment not found"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	c.JSON(http.StatusOK, dto.ToShipmentDTO(shipment))
}

func (h *ShipmentHandler) GetDealShipment(c *gin.Context) {
	productID, err := strconv.ParseUint(c.Param("product_id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid product ID"})
		return
	}

	firmID := getTargetFirmID(c)
	shipment, err := h.shipmentService.GetDealShipment(uint(productID), firmID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "No shipment linked to this deal"})
		return
	}

	c.JSON(http.StatusOK, dto.ToShipmentDTO(shipment))
}

func (h *ShipmentHandler) GetGlobalShipments(c *gin.Context) {
	firmID := getTargetFirmID(c)
	scope, hasScope := middleware.GetAccessScope(c)
	if !hasScope {
		scope = authz.SystemScope(firmID)
	}
	if scope.IsDenied() {
		c.JSON(http.StatusOK, []dto.ShipmentDTO{})
		return
	}
	shipments, err := h.shipmentService.GetGlobalShipments(firmID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if !scope.Unrestricted && !scope.IsSuperAdmin && h.db != nil && len(shipments) > 0 {
		var allowedIDs []uint
		q := h.db.Table("shipments s").
			Select("s.id").
			Joins("JOIN lead_products lp ON lp.id = s.product_id AND lp.deleted_at IS NULL").
			Joins("JOIN leads l ON l.id = lp.lead_id AND l.deleted_at IS NULL").
			Where("s.firm_id = ?", scope.FirmID)
		q = authz.ApplyDealScope(q, scope, "l", "lp")
		if err := q.Pluck("s.id", &allowedIDs).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		allowedSet := make(map[uint]struct{}, len(allowedIDs))
		for _, id := range allowedIDs {
			allowedSet[id] = struct{}{}
		}
		filtered := shipments[:0]
		for _, sh := range shipments {
			if _, ok := allowedSet[sh.ID]; ok {
				filtered = append(filtered, sh)
			}
		}
		shipments = filtered
	}
	c.JSON(http.StatusOK, dto.ToShipmentDTOs(shipments))
}

func (h *ShipmentHandler) UpdateMMSI(c *gin.Context) {
	publicID := c.Param("id")
	if publicID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid shipment ID"})
		return
	}

	var req struct {
		MMSI string `json:"mmsi" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid payload: mmsi is required"})
		return
	}

	if match, _ := regexp.MatchString(`^[0-9]{9}$`, req.MMSI); !match {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid payload: MMSI must be exactly 9 digits"})
		return
	}

	firmID := getTargetFirmID(c)
	err := h.shipmentService.UpdateShipmentMMSI(publicID, firmID, req.MMSI)
	if err != nil {
		if isAuthError(err) {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		} else if isNotFoundError(err) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Shipment not found"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "MMSI updated successfully"})
}

func (h *ShipmentHandler) UpdateTransportMode(c *gin.Context) {
	publicID := c.Param("id")
	if publicID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid shipment ID"})
		return
	}

	var req struct {
		Mode string `json:"mode" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid payload: mode is required"})
		return
	}

	if req.Mode != "OCEAN" && req.Mode != "AIR" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Mode must be OCEAN or AIR"})
		return
	}

	firmID := getTargetFirmID(c)
	err := h.shipmentService.UpdateTransportMode(publicID, firmID, req.Mode)
	if err != nil {
		if isAuthError(err) {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		} else if isNotFoundError(err) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Shipment not found"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "Transport mode updated successfully"})
}

func (h *ShipmentHandler) GetTrackHistory(c *gin.Context) {
	publicID := c.Param("id")
	if publicID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid shipment ID"})
		return
	}

	firmID := getTargetFirmID(c)
	points, r2Key, err := h.shipmentService.GetTrackHistory(publicID, firmID)
	if err != nil {
		if isAuthError(err) || isNotFoundError(err) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Shipment not found"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	if r2Key != nil {
		// Frontend should fetch directly from public R2 bucket URL
		publicURL := os.Getenv("R2_PUBLIC_URL")
		fullURL := fmt.Sprintf("%s/%s", publicURL, *r2Key)
		c.JSON(http.StatusOK, gin.H{
			"source": "r2",
			"r2_url": fullURL,
			"track":  [][]float64{},
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"source": "db",
		"track":  points,
	})
}
