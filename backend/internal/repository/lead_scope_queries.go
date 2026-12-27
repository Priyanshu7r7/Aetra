package repository

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"exim-backend/internal/authz"
	"exim-backend/internal/models"

	"gorm.io/gorm"
)

func dealScopePreload(scope authz.AccessScope, leadOwnerMap map[uint]uint, includeCosts bool) func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		db = db.Where("lead_products.deleted_at IS NULL")
		if !scope.Unrestricted && !scope.IsSuperAdmin {
			db = db.Joins("JOIN leads _az_l ON _az_l.id = lead_products.lead_id").
				Where("COALESCE(lead_products.owner_user_id, _az_l.user_id) IN ?", scope.AllowedUserIDs).
				Select("lead_products.*")
		}
		_ = leadOwnerMap
		if includeCosts {
			return db.Preload("Costs", "deleted_at IS NULL")
		}
		return db
	}
}

// populateLeadOwnerNames resolves lead.OwnerName in a single batched query (O(N), zero N+1).
func populateLeadOwnerNames(db *gorm.DB, leads []models.Lead) {
	if db == nil || len(leads) == 0 {
		return
	}
	idSet := make(map[uint]struct{}, len(leads))
	ids := make([]uint, 0, len(leads))
	for i := range leads {
		uid := leads[i].UserID
		if uid == 0 {
			continue
		}
		if _, seen := idSet[uid]; !seen {
			idSet[uid] = struct{}{}
			ids = append(ids, uid)
		}
	}
	if len(ids) == 0 {
		return
	}
	var users []struct {
		ID   uint   `gorm:"column:id"`
		Name string `gorm:"column:name"`
	}
	if err := db.Table("users").Select("id, name").Where("id IN ?", ids).Scan(&users).Error; err != nil {
		return
	}
	nameByID := make(map[uint]string, len(users))
	for _, u := range users {
		nameByID[u.ID] = u.Name
	}
	for i := range leads {
		leads[i].OwnerName = nameByID[leads[i].UserID]
	}
}

// FindAllScoped returns leads visible to scope with only in-scope active deals preloaded.
func (r *LeadRepository) FindAllScoped(scope authz.AccessScope) ([]models.Lead, error) {
	if scope.IsDenied() {
		return []models.Lead{}, nil
	}
	var leads []models.Lead
	q := authz.ApplySharedLeadScope(r.db.Model(&models.Lead{}), scope, "leads").
		Preload("Products", dealScopePreload(scope, nil, scope.CanViewCosts())).
		Preload("Products.Documents").
		Preload("Products.Activities").
		Preload("Products.StageHistory").
		Preload("PlatformHistory").
		Preload("SCOs")
	if err := q.Find(&leads).Error; err != nil {
		return nil, err
	}
	populateLeadOwnerNames(r.db, leads)
	return leads, nil
}

// FindAllForContactsScoped returns leads visible to scope with lightweight in-scope deal summaries.
func (r *LeadRepository) FindAllForContactsScoped(scope authz.AccessScope) ([]models.Lead, error) {
	if scope.IsDenied() {
		return []models.Lead{}, nil
	}
	var leads []models.Lead
	q := authz.ApplySharedLeadScope(r.db.Model(&models.Lead{}), scope, "leads").
		Preload("Products", dealScopePreload(scope, nil, false))
	if err := q.Find(&leads).Error; err != nil {
		return nil, err
	}
	populateLeadOwnerNames(r.db, leads)
	return leads, nil
}

// FindAllMinimalScoped returns lightweight lead selector rows visible to scope.
func (r *LeadRepository) FindAllMinimalScoped(scope authz.AccessScope) ([]models.LeadMinimalItem, error) {
	items := make([]models.LeadMinimalItem, 0)
	if scope.IsDenied() {
		return items, nil
	}
	q := authz.ApplySharedLeadScope(
		r.db.Model(&models.Lead{}).
			Select("leads.id, leads.public_id, leads.organization_name, leads.contact_name, leads.buyer_country, leads.status"),
		scope,
		"leads",
	).Order("leads.organization_name ASC, leads.id DESC")
	return items, q.Scan(&items).Error
}

// FindByIDScoped returns a single visible lead with only in-scope active deals preloaded.
func (r *LeadRepository) FindByIDScoped(scope authz.AccessScope, id uint) (*models.Lead, error) {
	if scope.IsDenied() {
		return nil, gorm.ErrRecordNotFound
	}
	var lead models.Lead
	q := authz.ApplySharedLeadScope(r.db.Model(&models.Lead{}), scope, "leads").
		Preload("Products", dealScopePreload(scope, nil, scope.CanViewCosts())).
		Preload("Products.Documents").
		Preload("Products.Activities").
		Preload("Products.StageHistory").
		Preload("PlatformHistory").
		Preload("SCOs")
	if err := q.First(&lead, id).Error; err != nil {
		return nil, err
	}
	slice := []models.Lead{lead}
	populateLeadOwnerNames(r.db, slice)
	lead.OwnerName = slice[0].OwnerName
	return &lead, nil
}

// ResolveDealRefScoped resolves a deal public_id or numeric ID strictly inside scope.
func (r *LeadRepository) ResolveDealRefScoped(scope authz.AccessScope, dealRef string) (*models.ResolvedDealRef, error) {
	trimmed := strings.TrimSpace(dealRef)
	if trimmed == "" || scope.IsDenied() {
		return nil, gorm.ErrRecordNotFound
	}
	q := r.db.Table("lead_products lp").
		Select("l.id AS lead_id, l.public_id AS lead_public_id, lp.id AS deal_id, lp.public_id AS deal_public_id, lp.deal_number").
		Joins("JOIN leads l ON l.id = lp.lead_id AND l.deleted_at IS NULL").
		Where("lp.deleted_at IS NULL")
	q = authz.ApplyDealScope(q, scope, "l", "lp")
	if numID, err := strconv.ParseUint(trimmed, 10, 64); err == nil && numID > 0 {
		q = q.Where("lp.id = ?", numID)
	} else {
		q = q.Where("lp.public_id = ?", trimmed)
	}
	var res models.ResolvedDealRef
	if err := q.Take(&res).Error; err != nil {
		return nil, err
	}
	return &res, nil
}

// ListLeadDealsPageScoped returns SQL-filtered, paginated deals for a lead strictly inside scope.
func (r *LeadRepository) ListLeadDealsPageScoped(scope authz.AccessScope, leadID uint, statusFilter, search string, page, limit int) (*models.LeadDealsPageResult, error) {
	if scope.IsDenied() {
		return nil, gorm.ErrRecordNotFound
	}
	ok, err := authz.CanAccessLead(r.db, scope, leadID, false)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}

	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 8
	} else if limit > 50 {
		limit = 50
	}

	normStatus := strings.ToLower(strings.TrimSpace(statusFilter))
	if normStatus != "running" && normStatus != "closed" {
		normStatus = "all"
	}
	normSearch := strings.ToLower(strings.TrimSpace(search))

	baseDeals := func() *gorm.DB {
		q := r.db.Table("lead_products lp").
			Joins("JOIN leads l ON l.id = lp.lead_id AND l.deleted_at IS NULL").
			Where("lp.lead_id = ? AND lp.deleted_at IS NULL", leadID)
		return authz.ApplyDealScope(q, scope, "l", "lp")
	}

	type leadDealsStats struct {
		AllCount           int64   `gorm:"column:all_count"`
		ClosedCount        int64   `gorm:"column:closed_count"`
		TotalPipelineValue float64 `gorm:"column:total_pipeline_value"`
	}
	var stats leadDealsStats
	aggExpr := fmt.Sprintf(
		"COUNT(*) AS all_count, COALESCE(SUM(CASE WHEN %s THEN 1 ELSE 0 END), 0) AS closed_count, COALESCE(SUM(CASE WHEN COALESCE(lp.estimated_qty, 0) > 0 AND COALESCE(lp.target_price, 0) > 0 THEN lp.estimated_qty * lp.target_price ELSE 0 END), 0) AS total_pipeline_value",
		strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(closedDealSQLCondition, "pipeline_stage", "lp.pipeline_stage"), "payment_received_at", "lp.payment_received_at"), "export_declaration_filed", "lp.export_declaration_filed"),
	)
	if err := baseDeals().Select(aggExpr, true).Scan(&stats).Error; err != nil {
		return nil, err
	}

	runningCount := stats.AllCount - stats.ClosedCount
	if runningCount < 0 {
		runningCount = 0
	}

	lpClosedCond := strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(closedDealSQLCondition, "pipeline_stage", "lp.pipeline_stage"), "payment_received_at", "lp.payment_received_at"), "export_declaration_filed", "lp.export_declaration_filed")
	filteredQuery := baseDeals()
	switch normStatus {
	case "closed":
		filteredQuery = filteredQuery.Where(lpClosedCond, true)
	case "running":
		filteredQuery = filteredQuery.Where("NOT "+lpClosedCond, true)
	}

	if normSearch != "" {
		likePattern := "%" + normSearch + "%"
		exactDealNum, useExactDealNum, dealNumPattern := parseDealSearchNumber(normSearch)
		dealNumCond := "CAST(lp.deal_number AS TEXT) LIKE ?"
		var dealNumArg interface{} = dealNumPattern
		if useExactDealNum {
			dealNumCond = "lp.deal_number = ?"
			dealNumArg = exactDealNum
		}
		filteredQuery = filteredQuery.Where(
			fmt.Sprintf(`(LOWER(COALESCE(lp.product_name, '')) LIKE ? OR LOWER(COALESCE(lp.category, '')) LIKE ? OR LOWER(COALESCE(lp.destination_port, '')) LIKE ? OR LOWER(COALESCE(lp.destination_country, '')) LIKE ? OR LOWER(COALESCE(lp.incoterm, '')) LIKE ? OR LOWER(COALESCE(lp.payment_method, '')) LIKE ? OR LOWER(COALESCE(lp.hs_code, '')) LIKE ? OR LOWER(COALESCE(lp.purchase_order_ref, '')) LIKE ? OR %s)`, dealNumCond),
			likePattern, likePattern, likePattern, likePattern, likePattern, likePattern, likePattern, likePattern, dealNumArg,
		)
	}

	var filteredTotal int64
	if err := filteredQuery.Count(&filteredTotal).Error; err != nil {
		return nil, err
	}

	totalPages := 0
	if filteredTotal > 0 {
		totalPages = int(math.Ceil(float64(filteredTotal) / float64(limit)))
		if page > totalPages {
			page = totalPages
		}
	} else {
		page = 1
	}

	items := make([]models.LeadProduct, 0)
	if filteredTotal > 0 {
		offset := (page - 1) * limit
		if err := filteredQuery.Select("lp.*").Order("lp.id DESC").Limit(limit).Offset(offset).Find(&items).Error; err != nil {
			return nil, err
		}
	}

	var archivedCount int64
	archQ := r.db.Table("lead_products lp").
		Joins("JOIN leads l ON l.id = lp.lead_id").
		Where("lp.lead_id = ? AND lp.deleted_at IS NOT NULL", leadID)
	archQ = authz.ApplyDealScope(archQ, scope, "l", "lp")
	if err := archQ.Count(&archivedCount).Error; err != nil {
		return nil, err
	}

	return &models.LeadDealsPageResult{
		Items:              items,
		Page:               page,
		Limit:              limit,
		FilteredTotal:      filteredTotal,
		TotalPages:         totalPages,
		AllCount:           stats.AllCount,
		RunningCount:       runningCount,
		ClosedCount:        stats.ClosedCount,
		ArchivedCount:      archivedCount,
		TotalPipelineValue: stats.TotalPipelineValue,
	}, nil
}

// FindAllDeletedScoped returns soft-deleted leads visible to scope.
func (r *LeadRepository) FindAllDeletedScoped(scope authz.AccessScope) ([]models.Lead, error) {
	if scope.IsDenied() {
		return []models.Lead{}, nil
	}
	var leads []models.Lead
	q := authz.ApplyLeadOnlyScope(
		r.db.Unscoped().Where("leads.deleted_at IS NOT NULL"),
		scope,
		"leads",
	).Preload("Products", func(db *gorm.DB) *gorm.DB {
		db = db.Unscoped()
		if !scope.Unrestricted && !scope.IsSuperAdmin {
			db = db.Joins("JOIN leads _az_l ON _az_l.id = lead_products.lead_id").
				Where("COALESCE(lead_products.owner_user_id, _az_l.user_id) IN ?", scope.AllowedUserIDs).
				Select("lead_products.*")
		}
		return db.Preload("Documents").Preload("Activities").Preload("StageHistory")
	}).Preload("PlatformHistory").Preload("SCOs")
	if err := q.Find(&leads).Error; err != nil {
		return nil, err
	}
	return leads, nil
}

// GetArchiveItemsScoped returns soft-deleted leads and deals strictly inside scope.
func (r *LeadRepository) GetArchiveItemsScoped(scope authz.AccessScope) ([]models.ArchiveItem, error) {
	items := make([]models.ArchiveItem, 0)
	if scope.IsDenied() {
		return items, nil
	}

	var leads []models.Lead
	leadQ := authz.ApplyLeadOnlyScope(
		r.db.Unscoped().Where("leads.deleted_at IS NOT NULL"),
		scope,
		"leads",
	)
	if err := leadQ.Find(&leads).Error; err != nil {
		return nil, err
	}
	for _, l := range leads {
		items = append(items, models.ArchiveItem{
			ID:            l.ID,
			Type:          "Lead",
			Name:          l.ContactName,
			DeletedByName: l.DeletedByName,
			DeleteReason:  l.DeleteReason,
			DeletedAt:     l.DeletedAt.Time,
		})
	}

	var products []models.LeadProduct
	dealQ := r.db.Unscoped().Table("lead_products lp").
		Select("lp.*").
		Joins("JOIN leads l ON l.id = lp.lead_id").
		Where("lp.deleted_at IS NOT NULL")
	dealQ = authz.ApplyDealScope(dealQ, scope, "l", "lp")
	if err := dealQ.Find(&products).Error; err != nil {
		return nil, err
	}
	for _, p := range products {
		leadID := p.LeadID
		items = append(items, models.ArchiveItem{
			ID:            p.ID,
			Type:          "Deal",
			Name:          p.ProductName,
			ParentID:      &leadID,
			DeletedByName: p.DeletedByName,
			DeleteReason:  p.DeleteReason,
			DeletedAt:     p.DeletedAt.Time,
		})
	}

	sort.Slice(items, func(i, j int) bool {
		return items[i].DeletedAt.After(items[j].DeletedAt)
	})
	return items, nil
}
