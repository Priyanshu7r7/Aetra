package handler

import (
	"net/http"
	"regexp"
	"strings"

	"exim-backend/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var certPublicIDPattern = regexp.MustCompile(`^cert_[0-9a-f]{24}$`)

type VerifyHandler struct {
	db *gorm.DB
}

func NewVerifyHandler(db *gorm.DB) *VerifyHandler {
	return &VerifyHandler{db: db}
}

// VerifyCertificate handles public GET /api/public/verify/cert/:certId.
// Strictly privacy-safe (matches VerifyAuditPack): exposes cryptographic proof metadata
// and honest screening-scope disclosures — never buyer names, product names, or deal prices.
func (h *VerifyHandler) VerifyCertificate(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")

	certID := strings.TrimSpace(c.Param("certId"))
	if !certPublicIDPattern.MatchString(certID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid certificate ID format"})
		return
	}

	var cert models.ComplianceCertificate
	if err := h.db.Where("public_id = ?", certID).First(&cert).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Certificate not found or invalid"})
		return
	}

	tsaStatus := "HASH_ONLY"
	if cert.TsaStatus == "SECURED" && len(cert.TsaToken) > 0 {
		tsaStatus = "SECURED"
	}

	resp := gin.H{
		"verification_status": "VALID",
		"certificate_id":      cert.PublicID,
		"sha256_hash":         cert.Sha256Hash,
		"snapshot_hash":       cert.SnapshotHash,
		"generated_at_utc":    cert.GeneratedAt.UTC(),
		"tsa_status":          tsaStatus,
		"verification_instructions": "Compute the SHA-256 hash of your PDF file and compare it against sha256_hash above. An exact match confirms the PDF was issued by Revoxim and has not been altered.",
		"limitations_and_disclosures": []string{
			"Direct screening checks 8 official government lists natively: US OFAC SDN, US Trade CSL (BIS/Entity List), UK FCDO, EU FSF, UN Security Council Consolidated List, Canada SEMA, Switzerland SECO, and Australia DFAT.",
			"Deep multi-layer corporate ownership traversal (OFAC/EU 50% Rule) runs only when enabled via live OpenSanctions API; direct local list checks do not traverse shareholding trees.",
			"Unless tsa_status is SECURED, verification is SHA-256 hash-based only (no external RFC 3161 timestamp authority token is attached).",
		},
	}
	if tsaStatus == "SECURED" {
		resp["tsa_provider"] = cert.TsaProvider
		resp["tsa_secured_at"] = cert.TsaSecuredAt
	}
	c.JSON(http.StatusOK, resp)
}
