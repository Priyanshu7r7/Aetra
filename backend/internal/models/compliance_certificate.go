package models

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ComplianceCertificate stores the immutable proof of screening.
type ComplianceCertificate struct {
	ID             uint           `gorm:"primaryKey" json:"id"`
	PublicID       string         `gorm:"uniqueIndex;type:varchar(32)" json:"public_id"`
	DealID         uint           `gorm:"index;not null" json:"deal_id"`
	LeadID         uint           `gorm:"index;not null" json:"lead_id"`
	Sha256Hash     string         `gorm:"not null;type:varchar(64)" json:"sha256_hash"`
	S3Url          string         `gorm:"type:text" json:"s3_url"`
	SnapshotData   datatypes.JSON `gorm:"type:jsonb" json:"snapshot_data"`
	SnapshotHash   string         `gorm:"not null;type:varchar(64)" json:"snapshot_hash"`
	TsaStatus      string         `gorm:"not null;type:varchar(20);default:'PENDING'" json:"tsa_status"` // PENDING, SECURED, FAILED
	TsaToken       []byte         `gorm:"type:bytea" json:"tsa_token"`
	TsaProvider    string         `gorm:"type:varchar(50)" json:"tsa_provider"`
	TsaSecuredAt   *time.Time     `json:"tsa_secured_at"`
	GeneratedAt    time.Time      `gorm:"not null;default:CURRENT_TIMESTAMP" json:"generated_at"`
	GeneratedBy    uint           `gorm:"not null" json:"generated_by"`
	User           User           `gorm:"foreignKey:GeneratedBy" json:"user,omitempty"`

	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

// BeforeCreate generates the cert_ prefixed PublicID
func (c *ComplianceCertificate) BeforeCreate(tx *gorm.DB) error {
	if c.PublicID == "" {
		bytes := make([]byte, 12)
		if _, err := rand.Read(bytes); err != nil {
			return err
		}
		c.PublicID = "cert_" + hex.EncodeToString(bytes)
	}
	return nil
}
