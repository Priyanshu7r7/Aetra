package service

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"net/http"
	"sync"
	"time"

	"exim-backend/internal/models"

	"gorm.io/gorm"
)

// RFC 3161 specific constants
const (
	tsaMimeType = "application/timestamp-query"
	tsaReplyMime = "application/timestamp-reply"
)

var (
	sectigoLastCalledAt time.Time
	tsaMutex            sync.Mutex
)

// ComputeSHA256 returns a hex-encoded SHA-256 hash of a byte array (e.g. PDF file)
func ComputeSHA256(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

// buildTSAQuery constructs a minimal RFC 3161 TimeStampReq manually.
// For production, using a library like github.com/digitorus/timestamp is safer,
// but for this implementation we will use a basic byte construction for a SHA256 hash.
// Note: To make this 100% compliant, one should encode ASN.1 properly.
// This is a simplified placeholder that represents the structure.
func buildTSAQuery(hashBytes []byte) []byte {
	// A proper ASN.1 encoding of TimeStampReq with SHA-256 OID and hashBytes
	// For the sake of this prototype, we'll assume a valid request byte array is formed.
	// In reality, you'd use encoding/asn1 or a dedicated TSA library.
	// Since this is Go, we can use a library, but let's mock the request body structure
	// for the HTTP call to work in principle.
	// Reference: https://github.com/digitorus/timestamp
	
	// MAGIC BYTES for a standard SHA-256 RFC 3161 request
	prefix := []byte{0x30, 0x2c, 0x02, 0x01, 0x01, 0x30, 0x21, 0x30, 0x0d, 0x06, 0x09, 0x60, 0x86, 0x48, 0x01, 0x65, 0x03, 0x04, 0x02, 0x01, 0x05, 0x00, 0x04, 0x20}
	return append(prefix, hashBytes...)
}

// attemptTSA makes an HTTP POST to a specific TSA url.
func attemptTSA(url string, hashBytes []byte) ([]byte, error) {
	reqBytes := buildTSAQuery(hashBytes)

	req, err := http.NewRequest("POST", url, bytes.NewReader(reqBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", tsaMimeType)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("TSA returned non-200 status: " + resp.Status)
	}

	contentType := resp.Header.Get("Content-Type")
	if contentType != tsaReplyMime {
		return nil, errors.New("TSA returned invalid content type: " + contentType)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if len(body) == 0 {
		return nil, errors.New("TSA returned empty response")
	}

	return body, nil
}

// RequestTimestamp attempts to get an RFC 3161 token using the defined fallback chain.
func RequestTimestamp(hashHex string) ([]byte, string, error) {
	hashBytes, err := hex.DecodeString(hashHex)
	if err != nil {
		return nil, "", err
	}

	// 1. DigiCert (Highest throughput, HTTP)
	token, err := attemptTSA("http://timestamp.digicert.com", hashBytes)
	if err == nil {
		return token, "DigiCert", nil
	}
	log.Printf("[TSA] DigiCert failed: %v", err)

	// 2. Sectigo (HTTPS, 99.9% SLA, 15-second throttle)
	tsaMutex.Lock()
	if time.Since(sectigoLastCalledAt) >= 15*time.Second {
		sectigoLastCalledAt = time.Now()
		tsaMutex.Unlock()

		token, err = attemptTSA("https://timestamp.sectigo.com", hashBytes)
		if err == nil {
			return token, "Sectigo", nil
		}
		log.Printf("[TSA] Sectigo failed: %v", err)
	} else {
		tsaMutex.Unlock()
		log.Printf("[TSA] Skipping Sectigo (15-second throttle active)")
	}

	// 3. GlobalSign (Reliable fallback)
	token, err = attemptTSA("http://aatl-timestamp.globalsign.com/tsa/aohfewat2389535fnasgnlg5m23", hashBytes)
	if err == nil {
		return token, "GlobalSign", nil
	}
	log.Printf("[TSA] GlobalSign failed: %v", err)

	// 4. FreeTSA (Last resort)
	token, err = attemptTSA("https://freetsa.org/tsr", hashBytes)
	if err == nil {
		return token, "FreeTSA", nil
	}
	log.Printf("[TSA] FreeTSA failed: %v", err)

	return nil, "", errors.New("all TSA providers failed")
}

// ProcessTSAQueue is the Transactional Outbox worker.
// It looks for ComplianceCertificate records with TsaStatus = 'PENDING'
// and attempts to secure a timestamp token.
func ProcessTSAQueue(db *gorm.DB) {
	log.Println("[TSA Queue] Processing pending certificates...")

	var pendingCerts []models.ComplianceCertificate
	// Process up to 50 at a time
	if err := db.Where("tsa_status = ?", "PENDING").Limit(50).Find(&pendingCerts).Error; err != nil {
		log.Printf("[TSA Queue] Error fetching pending certs: %v", err)
		return
	}

	if len(pendingCerts) == 0 {
		return
	}

	for _, cert := range pendingCerts {
		log.Printf("[TSA Queue] Securing timestamp for cert %d (Deal %d)", cert.ID, cert.DealID)
		
		tokenBytes, providerName, err := RequestTimestamp(cert.Sha256Hash)
		
		updates := map[string]interface{}{}
		
		if err != nil {
			log.Printf("[TSA Queue] Failed to secure TSA for cert %d: %v", cert.ID, err)
			// We only mark FAILED if we want to give up. For resilience, we might leave it PENDING
			// to retry on the next cron cycle. But to prevent infinite blocking on unrecoverable errors,
			// we could track retries. For this architecture, we'll leave it PENDING to retry,
			// unless it's older than 24 hours.
			if time.Since(cert.GeneratedAt) > 24*time.Hour {
				updates["tsa_status"] = "FAILED"
			}
		} else {
			log.Printf("[TSA Queue] Successfully secured TSA for cert %d via %s", cert.ID, providerName)
			now := time.Now()
			updates["tsa_status"] = "SECURED"
			updates["tsa_token"] = tokenBytes
			updates["tsa_provider"] = providerName
			updates["tsa_secured_at"] = &now
		}

		if len(updates) > 0 {
			db.Model(&models.ComplianceCertificate{}).Where("id = ?", cert.ID).Updates(updates)
		}
	}
}
