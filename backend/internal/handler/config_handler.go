package handler

import (
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

type ConfigHandler struct{}

func NewConfigHandler() *ConfigHandler {
	return &ConfigHandler{}
}

func (h *ConfigHandler) GetSystemConfig(c *gin.Context) {
	smtpConfigured := os.Getenv("SMTP_HOST") != ""
	
	c.JSON(http.StatusOK, gin.H{
		"smtp_configured": smtpConfigured,
	})
}
