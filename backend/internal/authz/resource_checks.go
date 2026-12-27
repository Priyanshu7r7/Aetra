package authz

import "gorm.io/gorm"

func existsRow(q *gorm.DB) (bool, error) {
	var id uint
	err := q.Limit(1).Take(&id).Error
	if err == gorm.ErrRecordNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return id > 0, nil
}

// CanAccessLead checks whether leadID is visible to scope (shared-lead rule).
func CanAccessLead(db *gorm.DB, scope AccessScope, leadID uint, includeDeleted bool) (bool, error) {
	if db == nil || leadID == 0 || scope.IsDenied() {
		return false, nil
	}
	q := db.Table("leads l").Select("l.id").Where("l.id = ?", leadID)
	if !includeDeleted {
		q = q.Where("l.deleted_at IS NULL")
	}
	return existsRow(ApplySharedLeadScope(q, scope, "l"))
}

// CanAccessDeal checks whether productID is visible to scope.
func CanAccessDeal(db *gorm.DB, scope AccessScope, productID uint, includeDeleted bool) (bool, error) {
	if db == nil || productID == 0 || scope.IsDenied() {
		return false, nil
	}
	q := db.Table("lead_products lp").
		Select("lp.id").
		Joins("JOIN leads l ON l.id = lp.lead_id").
		Where("lp.id = ?", productID)
	if !includeDeleted {
		q = q.Where("lp.deleted_at IS NULL AND l.deleted_at IS NULL")
	}
	return existsRow(ApplyDealScope(q, scope, "l", "lp"))
}

// CanAccessDocument checks product_documents ownership via parent deal.
func CanAccessDocument(db *gorm.DB, scope AccessScope, docID uint) (bool, error) {
	if db == nil || docID == 0 || scope.IsDenied() {
		return false, nil
	}
	q := db.Table("product_documents pd").
		Select("pd.id").
		Joins("JOIN lead_products lp ON lp.id = pd.product_id").
		Joins("JOIN leads l ON l.id = lp.lead_id").
		Where("pd.id = ? AND lp.deleted_at IS NULL AND l.deleted_at IS NULL", docID)
	return existsRow(ApplyDealScope(q, scope, "l", "lp"))
}

// CanAccessGeneratedDoc checks generated_documents ownership via parent deal.
func CanAccessGeneratedDoc(db *gorm.DB, scope AccessScope, docID uint) (bool, error) {
	if db == nil || docID == 0 || scope.IsDenied() {
		return false, nil
	}
	q := db.Table("generated_documents gd").
		Select("gd.id").
		Joins("JOIN lead_products lp ON lp.id = gd.product_id").
		Joins("JOIN leads l ON l.id = lp.lead_id").
		Where("gd.id = ? AND gd.deleted_at IS NULL AND lp.deleted_at IS NULL AND l.deleted_at IS NULL", docID)
	return existsRow(ApplyDealScope(q, scope, "l", "lp"))
}

// CanAccessShipment checks shipments ownership via parent deal (or firm_id if unlinked).
func CanAccessShipment(db *gorm.DB, scope AccessScope, shipmentID uint) (bool, error) {
	if db == nil || shipmentID == 0 || scope.IsDenied() {
		return false, nil
	}
	q := db.Table("shipments s").
		Select("s.id").
		Joins("LEFT JOIN lead_products lp ON lp.id = s.product_id").
		Joins("LEFT JOIN leads l ON l.id = lp.lead_id").
		Where("s.id = ?", shipmentID)
	if !scope.IsSuperAdmin {
		q = q.Where("s.firm_id = ?", scope.FirmID)
	}
	if !scope.Unrestricted && !scope.IsSuperAdmin {
		q = q.Where("lp.id IS NOT NULL AND lp.deleted_at IS NULL AND l.deleted_at IS NULL AND l.firm_id = ? AND COALESCE(lp.owner_user_id, l.user_id) IN ?", scope.FirmID, scope.AllowedUserIDs)
	}
	return existsRow(q)
}

// CanAccessActivity checks deal_activities ownership via parent deal.
func CanAccessActivity(db *gorm.DB, scope AccessScope, activityID uint) (bool, error) {
	if db == nil || activityID == 0 || scope.IsDenied() {
		return false, nil
	}
	q := db.Table("deal_activities da").
		Select("da.id").
		Joins("JOIN lead_products lp ON lp.id = da.product_id").
		Joins("JOIN leads l ON l.id = lp.lead_id").
		Where("da.id = ? AND lp.deleted_at IS NULL AND l.deleted_at IS NULL", activityID)
	return existsRow(ApplyDealScope(q, scope, "l", "lp"))
}

// CanAccessNote checks deal_note_entries ownership via parent deal.
func CanAccessNote(db *gorm.DB, scope AccessScope, noteID uint) (bool, error) {
	if db == nil || noteID == 0 || scope.IsDenied() {
		return false, nil
	}
	q := db.Table("deal_note_entries dn").
		Select("dn.id").
		Joins("JOIN lead_products lp ON lp.id = dn.product_id").
		Joins("JOIN leads l ON l.id = lp.lead_id").
		Where("dn.id = ? AND dn.deleted_at IS NULL AND lp.deleted_at IS NULL AND l.deleted_at IS NULL", noteID)
	return existsRow(ApplyDealScope(q, scope, "l", "lp"))
}

// CanAccessBuyerNote checks lead_note_entries ownership via parent lead (shared-lead rule).
func CanAccessBuyerNote(db *gorm.DB, scope AccessScope, noteID uint) (bool, error) {
	if db == nil || noteID == 0 || scope.IsDenied() {
		return false, nil
	}
	q := db.Table("lead_note_entries ln").
		Select("ln.id").
		Joins("JOIN leads l ON l.id = ln.lead_id").
		Where("ln.id = ? AND ln.deleted_at IS NULL AND l.deleted_at IS NULL", noteID)
	return existsRow(ApplySharedLeadScope(q, scope, "l"))
}

// CanAccessCommitment checks deal_commitments ownership via parent deal.
func CanAccessCommitment(db *gorm.DB, scope AccessScope, commitmentID uint) (bool, error) {
	if db == nil || commitmentID == 0 || scope.IsDenied() {
		return false, nil
	}
	q := db.Table("deal_commitments dc").
		Select("dc.id").
		Joins("JOIN lead_products lp ON lp.id = dc.product_id").
		Joins("JOIN leads l ON l.id = lp.lead_id").
		Where("dc.id = ? AND lp.deleted_at IS NULL AND l.deleted_at IS NULL", commitmentID)
	return existsRow(ApplyDealScope(q, scope, "l", "lp"))
}

// CanAccessKybDoc checks lead_kyb_documents ownership via parent lead (shared-lead rule).
func CanAccessKybDoc(db *gorm.DB, scope AccessScope, docID uint) (bool, error) {
	if db == nil || docID == 0 || scope.IsDenied() {
		return false, nil
	}
	q := db.Table("lead_kyb_documents kd").
		Select("kd.id").
		Joins("JOIN leads l ON l.id = kd.lead_id").
		Where("kd.id = ? AND kd.deleted_at IS NULL AND l.deleted_at IS NULL", docID)
	return existsRow(ApplySharedLeadScope(q, scope, "l"))
}

// CanAccessScreeningLog checks sanctions_screening_logs ownership via deal_id or lead_id.
func CanAccessScreeningLog(db *gorm.DB, scope AccessScope, logID uint) (bool, error) {
	if db == nil || logID == 0 || scope.IsDenied() {
		return false, nil
	}
	var row struct {
		DealID *uint `gorm:"column:deal_id"`
		LeadID *uint `gorm:"column:lead_id"`
	}
	if err := db.Table("sanctions_screening_logs").
		Select("deal_id, lead_id").
		Where("id = ? AND deleted_at IS NULL", logID).
		Limit(1).
		Take(&row).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return false, nil
		}
		return false, err
	}
	if row.DealID != nil && *row.DealID > 0 {
		return CanAccessDeal(db, scope, *row.DealID, false)
	}
	if row.LeadID != nil && *row.LeadID > 0 {
		return CanAccessLead(db, scope, *row.LeadID, false)
	}
	return false, nil
}

// CanReassignTarget verifies targetUserID is an active user in the caller's firm AND
// inside the caller's AllowedUserIDs (so managers cannot reassign outside their own team).
func CanReassignTarget(db *gorm.DB, scope AccessScope, targetUserID uint) (bool, error) {
	if db == nil || targetUserID == 0 || scope.IsDenied() || !scope.CanManageTeam() {
		return false, nil
	}
	if !scope.CanAccessUser(targetUserID) {
		return false, nil
	}
	q := db.Table("users").
		Select("id").
		Where("id = ? AND deleted_at IS NULL AND LOWER(role) IN ('firm_owner', 'individual', 'manager', 'employee')", targetUserID)
	if !scope.IsSuperAdmin {
		q = q.Where("(id = ? OR firm_id = ?)", scope.FirmID, scope.FirmID)
	}
	return existsRow(q)
}
