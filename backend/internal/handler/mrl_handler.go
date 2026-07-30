package handler

import (
	"exim-backend/internal/service"
	"github.com/gin-gonic/gin"
	"net/http"
)

type MrlHandler struct {
	mrlService *service.MrlAdvisoryService
}

func NewMrlHandler(mrlService *service.MrlAdvisoryService) *MrlHandler {
	return &MrlHandler{mrlService: mrlService}
}

type mrlRequest struct {
	Product string `json:"product"`
	Country string `json:"country"`
}

func (h *MrlHandler) GetAdvisory(c *gin.Context) {
	var req mrlRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	res, err := h.mrlService.RunMRLDeepDive(req.Product, req.Country)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}
