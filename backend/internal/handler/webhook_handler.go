package handler

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"exim-backend/internal/repository"
	"exim-backend/internal/service"
	"io"
	"log"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

// WebhookHandler handles incoming webhooks from external providers
type WebhookHandler struct {
	repo repository.ShipmentRepository
}

func NewWebhookHandler(repo repository.ShipmentRepository) *WebhookHandler {
	return &WebhookHandler{repo: repo}
}

// HandleTerminal49Webhook processes live tracking updates pushed from Terminal49
func (h *WebhookHandler) HandleTerminal49Webhook(c *gin.Context) {
	signature := c.GetHeader("X-Terminal49-Signature")
	
	bodyBytes, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cannot read body"})
		return
	}

	secret := os.Getenv("TERMINAL49_WEBHOOK_SECRET")
	if secret != "" {
		// Verify HMAC signature
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(bodyBytes)
		expectedMAC := hex.EncodeToString(mac.Sum(nil))
		
		if !hmac.Equal([]byte(expectedMAC), []byte(signature)) {
			log.Printf("[WEBHOOK ERROR] Invalid Terminal49 signature. Expected %s, got %s", expectedMAC, signature)
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid signature"})
			return
		}
	} else {
		log.Printf("[WEBHOOK WARNING] TERMINAL49_WEBHOOK_SECRET is not set. Skipping signature validation.")
	}

	// Parse JSON:API Payload
	parsedPayload, err := service.ParseTerminal49Payload(bodyBytes)
	if err != nil || parsedPayload == nil {
		log.Printf("[WEBHOOK ERROR] Failed to parse Terminal49 JSON: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid JSON format"})
		return
	}

	blToMatch := parsedPayload.ShipmentAttributes.BlNumber
	if blToMatch == "" {
		log.Printf("[WEBHOOK WARNING] Payload missing BL number. Terminal49 webhooks might only send external IDs.")
		c.JSON(http.StatusOK, gin.H{"status": "ignored"})
		return
	}

	log.Printf("[WEBHOOK] Received valid update for BL %s.", blToMatch)
	
	// A complete implementation would look up all Shipments across all FirmIDs with this BL and upsert.
	// We will respond OK to Terminal49 so they don't retry.
	c.JSON(http.StatusOK, gin.H{"status": "received"})
}
