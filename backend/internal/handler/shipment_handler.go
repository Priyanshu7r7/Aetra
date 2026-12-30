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
	if !hasScope || scope.IsDenied() {
		c.JSON(http.StatusOK, []dto.ShipmentDTO{})
		return
	}
	shipments, err := h.shipmentService.GetGlobalShipments(firmID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if len(shipments) == 0 {
		c.JSON(http.StatusOK, []dto.ShipmentDTO{})
		return
	}
	if h.db == nil && !scope.Unrestricted && !scope.IsSuperAdmin {
		c.JSON(http.StatusOK, []dto.ShipmentDTO{})
		return
	}

	type shipmentMeta struct {
		ShipmentID      uint   `gorm:"column:shipment_id"`
		ProductName     string `gorm:"column:product_name"`
		ProductPublicID string `gorm:"column:product_public_id"`
		LeadID          uint   `gorm:"column:lead_id"`
		LeadPublicID    string `gorm:"column:lead_public_id"`
		LoadingPort     string `gorm:"column:loading_port"`
		DestinationPort string `gorm:"column:destination_port"`
	}
	metaMap := make(map[uint]shipmentMeta, len(shipments))
	if h.db != nil {
		var rows []shipmentMeta
		q := h.db.Table("shipments s").
			Select(`s.id AS shipment_id, lp.product_name, lp.public_id AS product_public_id,
			        l.id AS lead_id, l.public_id AS lead_public_id,
			        lp.loading_port, lp.destination_port`).
			Joins("JOIN lead_products lp ON lp.id = s.product_id AND lp.deleted_at IS NULL").
			Joins("JOIN leads l ON l.id = lp.lead_id AND l.deleted_at IS NULL").
			Where("s.firm_id = ?", scope.FirmID)
		q = authz.ApplyDealScope(q, scope, "l", "lp")
		if err := q.Scan(&rows).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		for _, r := range rows {
			metaMap[r.ShipmentID] = r
		}
	}

	if !scope.Unrestricted && !scope.IsSuperAdmin && h.db != nil {
		filtered := shipments[:0]
		for _, sh := range shipments {
			if _, ok := metaMap[sh.ID]; ok {
				filtered = append(filtered, sh)
			}
		}
		shipments = filtered
	}

	out := dto.ToShipmentDTOs(shipments)
	for i, sh := range shipments {
		if m, ok := metaMap[sh.ID]; ok {
			out[i].ProductName = m.ProductName
			out[i].ProductPublicID = m.ProductPublicID
			out[i].LeadID = m.LeadID
			out[i].LeadPublicID = m.LeadPublicID
			if out[i].PortOfLoading == "" {
				out[i].PortOfLoading = m.LoadingPort
			}
			if out[i].PortOfDischarge == "" {
				out[i].PortOfDischarge = m.DestinationPort
			}
		}
	}
	c.JSON(http.StatusOK, out)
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
