package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"exim-backend/internal/doccatalog"
	"exim-backend/internal/models"
	"exim-backend/internal/service/ledger"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// OriginDeclarationInput carries validated server-side context plus user-submitted
// self-declaration fields for a single deal product.
type OriginDeclarationInput struct {
	Product            models.LeadProduct
	FirmID             uint
	Origin             string
	Dest               string
	FTAName            string
	QualificationBasis string
	NonOriginatingPct  *float64
	CTCMet             bool
	DirectTransportMet bool
	COORequested       bool
	Notes              string
	Actor              ledger.ActorContext
}

// OriginDeclarationResponse is returned by GET /api/products/:id/intelligence/origin-declaration.
type OriginDeclarationResponse struct {
	Found       bool                      `json:"found"`
	Declaration *models.OriginDeclaration `json:"declaration,omitempty"`
	IsStale     bool                      `json:"is_stale,omitempty"`
	StaleReason string                    `json:"stale_reason,omitempty"`
	CooInGuide  bool                      `json:"coo_in_guide,omitempty"`
}

func truncateRunes(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max])
}

func normalizeOriginBasis(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case models.OriginBasisWhollyObtained:
		return models.OriginBasisWhollyObtained, nil
	case models.OriginBasisSubstantialTransform:
		return models.OriginBasisSubstantialTransform, nil
	case models.OriginBasisUnsure:
		return models.OriginBasisUnsure, nil
	default:
		return "", fmt.Errorf("qualification_basis must be wholly_obtained, substantial_transformation, or unsure")
	}
}

func computeOriginDeclarationHash(d *models.OriginDeclaration) string {
	payload := struct {
		ProductID          uint     `json:"product_id"`
		OriginCountry      string   `json:"origin_country"`
		DestinationCountry string   `json:"destination_country"`
		HsCode             string   `json:"hs_code"`
		FTAName            string   `json:"fta_name"`
		QualificationBasis string   `json:"qualification_basis"`
		NonOriginatingPct  *float64 `json:"non_originating_pct"`
		CTCMet             bool     `json:"ctc_met"`
		DirectTransportMet bool     `json:"direct_transport_met"`
		COORequested       bool     `json:"coo_requested"`
		Notes              string   `json:"notes"`
		DeclaredByUserID   uint     `json:"declared_by_user_id"`
		UpdatedAt          string   `json:"updated_at"`
	}{
		ProductID:          d.ProductID,
		OriginCountry:      d.OriginCountry,
		DestinationCountry: d.DestinationCountry,
		HsCode:             d.HsCode,
		FTAName:            d.FTAName,
		QualificationBasis: d.QualificationBasis,
		NonOriginatingPct:  d.NonOriginatingPct,
		CTCMet:             d.CTCMet,
		DirectTransportMet: d.DirectTransportMet,
		COORequested:       d.COORequested,
		Notes:              d.Notes,
		DeclaredByUserID:   d.DeclaredByUserID,
		UpdatedAt:          d.UpdatedAt.UTC().Format(time.RFC3339),
	}
	b, _ := json.Marshal(payload)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func canonicalOriginCountry(raw string) string {
	iso2 := resolveTariffISO2(raw)
	if iso2 != "" {
		return iso2
	}
	return strings.ToUpper(strings.TrimSpace(raw))
}

func checkOriginDeclarationStale(decl *models.OriginDeclaration, origin, dest, hsCode string) (bool, string) {
	if decl == nil {
		return false, ""
	}
	curOrigin := canonicalOriginCountry(origin)
	declOrigin := canonicalOriginCountry(decl.OriginCountry)
	curDest := canonicalOriginCountry(dest)
	declDest := canonicalOriginCountry(decl.DestinationCountry)
	curHS := nonDigitFTARegex.ReplaceAllString(strings.TrimSpace(hsCode), "")
	declHS := nonDigitFTARegex.ReplaceAllString(strings.TrimSpace(decl.HsCode), "")

	var reasons []string
	if curOrigin != "" && declOrigin != "" && curOrigin != declOrigin {
		reasons = append(reasons, fmt.Sprintf("origin changed (%s → %s)", declOrigin, curOrigin))
	}
	if curDest != "" && declDest != "" && curDest != declDest {
		reasons = append(reasons, fmt.Sprintf("destination changed (%s → %s)", declDest, curDest))
	}
	if curHS != "" && declHS != "" && curHS != declHS {
		reasons = append(reasons, fmt.Sprintf("HS code changed (%s → %s)", declHS, curHS))
	}
	if len(reasons) == 0 {
		return false, ""
	}
	return true, "Declared before " + strings.Join(reasons, ", ") + " — review and re-save."
}

func hasCustomDocSlot(product *models.LeadProduct, targetSlot string) bool {
	if product == nil {
		return false
	}
	want := doccatalog.ResolveCanonicalSlot(targetSlot)
	for _, slot := range parseStringSliceJSON(product.CustomDocSlots) {
		if doccatalog.ResolveCanonicalSlot(slot) == want {
			return true
		}
	}
	return false
}

// GetOriginDeclaration loads the latest deal-level self-declaration and flags staleness
// if the deal's origin, destination, or HS code changed since declaration time.
func (s *ProductIntelligenceService) GetOriginDeclaration(productID uint, origin, dest, hsCode string) (*OriginDeclarationResponse, error) {
	if s.db == nil {
		return &OriginDeclarationResponse{Found: false}, nil
	}
	var product models.LeadProduct
	cooInGuide := false
	if err := s.db.Select("id", "custom_doc_slots").First(&product, productID).Error; err == nil {
		cooInGuide = hasCustomDocSlot(&product, "certificate_of_origin")
	}

	var decl models.OriginDeclaration
	err := s.db.Where("product_id = ?", productID).First(&decl).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &OriginDeclarationResponse{Found: false, CooInGuide: cooInGuide}, nil
	}
	if err != nil {
		return nil, err
	}
	stale, reason := checkOriginDeclarationStale(&decl, origin, dest, hsCode)
	return &OriginDeclarationResponse{
		Found:       true,
		Declaration: &decl,
		IsStale:     stale,
		StaleReason: reason,
		CooInGuide:  cooInGuide || decl.COORequested,
	}, nil
}

// UpsertOriginDeclaration validates and persists a deal's self-declared FTA origin basis,
// computes a tamper-evident SHA-256 hash, and appends a COMPLIANCE_AUDIT ledger entry.
func (s *ProductIntelligenceService) UpsertOriginDeclaration(in OriginDeclarationInput) (*models.OriginDeclaration, error) {
	if s.db == nil {
		return nil, errors.New("database unavailable")
	}
	basis, err := normalizeOriginBasis(in.QualificationBasis)
	if err != nil {
		return nil, err
	}

	var nonOrig *float64
	if basis == models.OriginBasisSubstantialTransform && in.NonOriginatingPct != nil {
		v := *in.NonOriginatingPct
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 100 {
			return nil, errors.New("non_originating_pct must be between 0 and 100")
		}
		nonOrig = &v
	}

	ftaName := truncateRunes(strings.TrimSpace(in.FTAName), 200)
	notes := truncateRunes(strings.TrimSpace(in.Notes), 1000)

	hsClean := nonDigitFTARegex.ReplaceAllString(strings.TrimSpace(in.Product.HsCode), "")
	now := time.Now().UTC()
	decl := models.OriginDeclaration{
		ProductID:          in.Product.ID,
		FirmID:             in.FirmID,
		OriginCountry:      canonicalOriginCountry(in.Origin),
		DestinationCountry: canonicalOriginCountry(in.Dest),
		HsCode:             hsClean,
		FTAName:            ftaName,
		QualificationBasis: basis,
		NonOriginatingPct:  nonOrig,
		CTCMet:             basis == models.OriginBasisSubstantialTransform && in.CTCMet,
		DirectTransportMet: in.DirectTransportMet,
		COORequested:       in.COORequested,
		Notes:              notes,
		DeclaredByUserID:   in.Actor.UserID,
		DeclaredByName:     in.Actor.Name,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	decl.DeclarationSHA256 = computeOriginDeclarationHash(&decl)

	err = s.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "product_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"firm_id", "origin_country", "destination_country", "hs_code", "fta_name",
			"qualification_basis", "non_originating_pct", "ctc_met", "direct_transport_met",
			"coo_requested", "notes", "declared_by_user_id", "declared_by_name",
			"declaration_sha256", "updated_at",
		}),
	}).Create(&decl).Error
	if err != nil {
		return nil, err
	}

	// Re-read persisted row so ID/CreatedAt are accurate on update
	var saved models.OriginDeclaration
	if err := s.db.Where("product_id = ?", in.Product.ID).First(&saved).Error; err == nil {
		decl = saved
	}

	basisLabel := "Unsure — verify with broker"
	switch decl.QualificationBasis {
	case models.OriginBasisWhollyObtained:
		basisLabel = "Wholly Obtained (100% local)"
	case models.OriginBasisSubstantialTransform:
		basisLabel = "Substantial Transformation"
		if decl.NonOriginatingPct != nil {
			basisLabel = fmt.Sprintf("Substantial Transformation (%.1f%% non-originating)", *decl.NonOriginatingPct)
		}
	}
	ledgerSvc := NewDealLedgerService(s.db)
	if _, err := ledgerSvc.AppendEvent(AppendLedgerEventInput{
		ProductID:        in.Product.ID,
		StageID:          in.Product.PipelineStage,
		EventClass:       models.EventClassComplianceAudit,
		Visibility:       models.VisibilityComplianceLocked,
		Platform:         "System",
		ActivityType:     "Origin Self-Declaration",
		Direction:        "INTERNAL",
		Outcome:          "DECLARED",
		Summary:          fmt.Sprintf("Saved self-declared origin basis: %s (%s → %s, HS %s)", basisLabel, decl.OriginCountry, decl.DestinationCountry, firstNonEmpty(decl.HsCode, "n/a")),
		Remarks:          decl.Notes,
		LinkedEntityType: "origin_declaration",
		LinkedEntityID:   &decl.ID,
		Actor:            in.Actor,
	}); err != nil {
		return nil, fmt.Errorf("saved declaration but failed to record audit ledger entry: %w", err)
	}
	return &decl, nil
}
