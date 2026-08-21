package handler

import (
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"

	"exim-backend/internal/dto"
	"exim-backend/internal/service"
	"github.com/gin-gonic/gin"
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
}

func NewShipmentHandler(shipmentService service.ShipmentService) *ShipmentHandler {
	return &ShipmentHandler{shipmentService: shipmentService}
}

func (h *ShipmentHandler) TrackNewShipment(c *gin.Context) {
	firmID := c.GetUint("firm_id")
	
	var req struct {
		BlNumber  string `json:"bl_number" binding:"required"`
		ProductID *uint  `json:"product_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid payload: bl_number is required"})
		return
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

	firmID := c.GetUint("firm_id")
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
	// Not enforcing firm check strictly here since it's an internal demo, but normally would check permissions.
	productID, err := strconv.ParseUint(c.Param("product_id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid product ID"})
		return
	}

	firmID := c.GetUint("firm_id")
	shipment, err := h.shipmentService.GetDealShipment(uint(productID), firmID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "No shipment linked to this deal"})
		return
	}

	c.JSON(http.StatusOK, dto.ToShipmentDTO(shipment))
}

func (h *ShipmentHandler) GetGlobalShipments(c *gin.Context) {
	firmID := c.GetUint("firm_id")
	shipments, err := h.shipmentService.GetGlobalShipments(firmID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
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

	firmID := c.GetUint("firm_id")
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

	firmID := c.GetUint("firm_id")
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

	firmID := c.GetUint("firm_id")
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
