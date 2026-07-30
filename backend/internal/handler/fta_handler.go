package handler

import (
	"exim-backend/internal/service"
	"github.com/gin-gonic/gin"
	"net/http"
)

type FtaHandler struct {
	ftaService *service.FtaService
}

func NewFtaHandler(ftaService *service.FtaService) *FtaHandler {
	return &FtaHandler{ftaService: ftaService}
}

func (h *FtaHandler) Lookup(c *gin.Context) {
	origin := c.Query("origin")
	dest := c.Query("dest")
	hs := c.Query("hs")

	if origin == "" || dest == "" || hs == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "origin, dest, hs required"})
		return
	}

	res, err := h.ftaService.LookupFTACertificate(origin, dest, hs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}
