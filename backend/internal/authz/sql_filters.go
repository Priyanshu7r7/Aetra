package authz

import (
	"fmt"

	"gorm.io/gorm"
)

// ApplySharedLeadScope restricts a query on leads (aliased as leadAlias, e.g. "leads" or "l")
// to leads owned by the caller's scope OR having at least one active deal owned inside the scope.
// Uses EXISTS instead of JOIN+DISTINCT to avoid duplicate rows and stop on the first match.
func ApplySharedLeadScope(db *gorm.DB, scope AccessScope, leadAlias string) *gorm.DB {
	if scope.IsDenied() {
		return db.Where("1 = 0")
	}
	if !scope.IsSuperAdmin {
		db = db.Where(fmt.Sprintf("%s.firm_id = ?", leadAlias), scope.FirmID)
	}
	if scope.Unrestricted || scope.IsSuperAdmin {
		return db
	}
	ids := scope.AllowedUserIDs
	clause := fmt.Sprintf(
		"(%s.user_id IN ? OR EXISTS (SELECT 1 FROM lead_products _az_lp WHERE _az_lp.lead_id = %s.id AND _az_lp.deleted_at IS NULL AND COALESCE(_az_lp.owner_user_id, %s.user_id) IN ?))",
		leadAlias, leadAlias, leadAlias,
	)
	return db.Where(clause, ids, ids)
}

// ApplyLeadOnlyScope restricts a query strictly to leads directly owned inside the scope.
func ApplyLeadOnlyScope(db *gorm.DB, scope AccessScope, leadAlias string) *gorm.DB {
	if scope.IsDenied() {
		return db.Where("1 = 0")
	}
	if !scope.IsSuperAdmin {
		db = db.Where(fmt.Sprintf("%s.firm_id = ?", leadAlias), scope.FirmID)
	}
	if scope.Unrestricted || scope.IsSuperAdmin {
		return db
	}
	return db.Where(fmt.Sprintf("%s.user_id IN ?", leadAlias), scope.AllowedUserIDs)
}

// ApplyDealScope restricts a query joining leads (leadAlias) and lead_products (dealAlias)
// to deals whose effective owner (owner_user_id falling back to parent lead.user_id) is in scope.
func ApplyDealScope(db *gorm.DB, scope AccessScope, leadAlias, dealAlias string) *gorm.DB {
	if scope.IsDenied() {
		return db.Where("1 = 0")
	}
	if !scope.IsSuperAdmin {
		db = db.Where(fmt.Sprintf("%s.firm_id = ?", leadAlias), scope.FirmID)
	}
	if scope.Unrestricted || scope.IsSuperAdmin {
		return db
	}
	return db.Where(
		fmt.Sprintf("COALESCE(%s.owner_user_id, %s.user_id) IN ?", dealAlias, leadAlias),
		scope.AllowedUserIDs,
	)
}
