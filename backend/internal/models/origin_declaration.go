package models

import "time"

const (
	OriginBasisWhollyObtained          = "wholly_obtained"
	OriginBasisSubstantialTransform    = "substantial_transformation"
	OriginBasisUnsure                  = "unsure"
)

// OriginDeclaration captures a deal-level exporter self-declaration for FTA
// preferential origin screening. Strictly self-declared (never a legally
// binding government or BOM certificate of origin).
type OriginDeclaration struct {
	ID                  uint      `gorm:"primaryKey" json:"id"`
	ProductID           uint      `gorm:"not null;uniqueIndex" json:"product_id"`
	FirmID              uint      `gorm:"not null;default:0;index:idx_origin_declarations_firm" json:"firm_id"`
	OriginCountry       string    `gorm:"type:varchar(16);not null;default:''" json:"origin_country"`
	DestinationCountry  string    `gorm:"type:varchar(16);not null;default:''" json:"destination_country"`
	HsCode              string    `gorm:"type:varchar(32);not null;default:''" json:"hs_code"`
	FTAName             string    `gorm:"type:varchar(200);not null;default:''" json:"fta_name,omitempty"`
	QualificationBasis  string    `gorm:"type:varchar(40);not null;default:'unsure'" json:"qualification_basis"`
	NonOriginatingPct   *float64  `json:"non_originating_pct,omitempty"`
	CTCMet              bool      `gorm:"not null;default:false" json:"ctc_met"`
	DirectTransportMet  bool      `gorm:"not null;default:false" json:"direct_transport_met"`
	COORequested        bool      `gorm:"not null;default:false" json:"coo_requested"`
	Notes               string    `gorm:"type:text;not null;default:''" json:"notes,omitempty"`
	DeclaredByUserID    uint      `gorm:"not null;default:0" json:"declared_by_user_id"`
	DeclaredByName      string    `gorm:"type:varchar(150);not null;default:''" json:"declared_by_name"`
	DeclarationSHA256   string    `gorm:"type:varchar(64);not null;default:''" json:"declaration_sha256"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}
