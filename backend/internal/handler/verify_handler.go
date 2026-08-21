package handler

import (
	"encoding/json"
	"net/http"

	"exim-backend/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type VerifyHandler struct {
	db *gorm.DB
}

func NewVerifyHandler(db *gorm.DB) *VerifyHandler {
	return &VerifyHandler{db: db}
}

// 8.8 — GET /api/public/verify/:certId
func (h *VerifyHandler) VerifyCertificate(c *gin.Context) {
	certID := c.Param("certId")
	
	if certID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Missing certificate ID"})
		return
	}

	var cert models.ComplianceCertificate
	if err := h.db.Where("public_id = ?", certID).First(&cert).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Certificate not found or invalid"})
		return
	}

	// Parse snapshot data for basic display info without exposing everything
	var snapshot struct {
		FirmName                string  `json:"firm_name"`
		ProductName             string  `json:"product_name"`
		TargetPrice             float64 `json:"target_price"`
		TargetCurrency          string  `json:"target_currency"`
		DestinationCountry      string  `json:"destination_country"`
		ContactName             string  `json:"contact_name"`
		OverallComplianceStatus string  `json:"overall_compliance_status"`
	}
	
	if cert.SnapshotData != nil {
		json.Unmarshal(cert.SnapshotData, &snapshot)
	}

	c.JSON(http.StatusOK, gin.H{
		"certificate_id":   cert.PublicID,
		"sha256_hash":      cert.Sha256Hash,
		"tsa_status":       cert.TsaStatus,
		"tsa_provider":     cert.TsaProvider,
		"tsa_secured_at":   cert.TsaSecuredAt,
		"generated_at":     cert.GeneratedAt,
		"snapshot_hash":    cert.SnapshotHash,
		"deal_details": gin.H{
			"firm_name":                 snapshot.FirmName,
			"product_name":              snapshot.ProductName,
			"buyer_name":                snapshot.ContactName,
			"destination":               snapshot.DestinationCountry,
			"value":                     snapshot.TargetPrice,
			"currency":                  snapshot.TargetCurrency,
			"overall_compliance_status": snapshot.OverallComplianceStatus,
		},
		"verification_instructions": "To cryptographically verify this record, compare the SHA-256 hash of the PDF file against the sha256_hash provided here. If they match, the file is authentic. If tsa_status is SECURED, the timestamp is cryptographically bound to the hash.",
		"limitations_and_disclosures": []string{
			"For United Nations (UN) designated entities, OpenSanctions (Source 3) acts as the sole automated trigger. Revoxim's 3-source fallback verification does not natively parse UN resolutions.",
			"Sanctions screening relies on public governmental datasets and AI adverse media scraping. Revoxim does not guarantee absolute coverage of shadow fleets or proxy companies.",
		},
	})
}
