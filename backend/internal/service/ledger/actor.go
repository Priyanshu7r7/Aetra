package ledger

import (
	"errors"

	"exim-backend/internal/models"

	"gorm.io/gorm"
)

// Common authorization & immutability sentinel errors returned by ledger services.
var (
	ErrForbiddenBuyer   = errors.New("buyers cannot access internal team notes or internal compliance ledgers")
	ErrDealNotOwned     = errors.New("deal does not belong to your firm")
	ErrImmutableEntry   = errors.New("immutable compliance or system ledger records cannot be modified or deleted")
	ErrVersionConflict  = errors.New("note was modified by another teammate; refresh to merge changes")
	ErrInvalidAmendment = errors.New("only active trade communication records can be amended or retracted")
)

// SourceEngine constants identify whether an event came from a user action or a domain engine.
const (
	SourceUserUI          = "USER_UI"
	SourceProductEngine   = "PRODUCT_ENGINE"
	SourceStageEngine     = "STAGE_ENGINE"
	SourceDocEngine       = "DOC_ENGINE"
	SourceSanctionsEngine = "SANCTIONS_ENGINE"
	SourceShipmentEngine  = "SHIPMENT_ENGINE"
	SourceSystemCron      = "SYSTEM_CRON"
)

// ActorContext captures verified server-side actor identity and request origin.
type ActorContext struct {
	UserID       uint
	FirmID       uint
	Name         string
	Role         string
	ClientIP     string
	SourceEngine string
}

// ResolveActorFromDB looks up the user display name and role directly from PostgreSQL/SQLite.
// Returns safe defaults for internal background engines while never trusting client-supplied names.
func ResolveActorFromDB(db *gorm.DB, userID, firmID uint, roleFallback, sourceEngine, clientIP string) ActorContext {
	if sourceEngine == "" {
		sourceEngine = SourceUserUI
	}
	ctx := ActorContext{
		UserID:       userID,
		FirmID:       firmID,
		Role:         roleFallback,
		ClientIP:     clientIP,
		SourceEngine: sourceEngine,
	}

	if userID > 0 && db != nil {
		var u models.User
		if err := db.Select("id", "name", "role").First(&u, userID).Error; err == nil {
			if u.Name != "" {
				ctx.Name = u.Name
			}
			if u.Role != "" {
				ctx.Role = u.Role
			}
		}
	}

	if ctx.Name == "" {
		switch sourceEngine {
		case SourceUserUI:
			ctx.Name = "Team Member"
		default:
			ctx.Name = "System Engine"
		}
	}
	return ctx
}

// VerifyDealOwnership verifies firm ownership of productID (bypassing only super_admin) and
// optionally rejects buyer role tokens for internal-only endpoints.
func VerifyDealOwnership(db *gorm.DB, productID, firmID uint, role string, rejectBuyer bool) (*models.LeadProduct, *models.Lead, error) {
	if rejectBuyer && role == "buyer" {
		return nil, nil, ErrForbiddenBuyer
	}

	var product models.LeadProduct
	if err := db.First(&product, productID).Error; err != nil {
		return nil, nil, err
	}

	var lead models.Lead
	if err := db.First(&lead, product.LeadID).Error; err != nil {
		return nil, nil, err
	}

	if role != "super_admin" && lead.FirmID != firmID {
		return nil, nil, ErrDealNotOwned
	}

	return &product, &lead, nil
}
