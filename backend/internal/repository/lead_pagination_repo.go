package repository

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"exim-backend/internal/models"
	"gorm.io/gorm"
)

// ResolveLeadID maps either a numeric ID ("30") or opaque public_id ("lead_...") to the internal Lead ID,
// strictly scoped to firmID when firmID > 0.
func (r *LeadRepository) ResolveLeadID(firmID uint, ref string) (uint, error) {
	trimmed := strings.TrimSpace(ref)
	if trimmed == "" {
		return 0, gorm.ErrRecordNotFound
	}
	q := r.db.Model(&models.Lead{}).Select("id")
	if firmID > 0 {
		q = q.Where("firm_id = ?", firmID)
	}
	if numID, err := strconv.ParseUint(trimmed, 10, 64); err == nil && numID > 0 {
		q = q.Where("id = ?", numID)
	} else {
		q = q.Where("public_id = ?", trimmed)
	}
	var id uint
	if err := q.Take(&id).Error; err != nil {
		return 0, err
	}
	return id, nil
}

// ResolveDealRef resolves either an opaque deal public_id ("deal_...") or numeric product ID ("51")
// into its canonical parent lead and deal metadata, enforcing firm ownership when firmID > 0.
func (r *LeadRepository) ResolveDealRef(firmID uint, dealRef string) (*models.ResolvedDealRef, error) {
	trimmed := strings.TrimSpace(dealRef)
	if trimmed == "" {
		return nil, gorm.ErrRecordNotFound
	}
	q := r.db.Table("lead_products lp").
		Select("l.id AS lead_id, l.public_id AS lead_public_id, lp.id AS deal_id, lp.public_id AS deal_public_id, lp.deal_number").
		Joins("JOIN leads l ON l.id = lp.lead_id AND l.deleted_at IS NULL").
		Where("lp.deleted_at IS NULL")
	if firmID > 0 {
		q = q.Where("l.firm_id = ?", firmID)
	}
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

const closedDealSQLCondition = "(pipeline_stage >= 8 OR (pipeline_stage >= 7 AND payment_received_at IS NOT NULL AND export_declaration_filed = ?))"

// parseDealSearchNumber parses queries like "DEAL-005", "#5", "005", or "5" into either an exact
// deal_number (when explicitly prefixed like DEAL-005 or #5) or a LIKE pattern.
func parseDealSearchNumber(normSearch string) (exactNum int, useExact bool, numLikePattern string) {
	trimmed := strings.TrimSpace(normSearch)
	hasCodePrefix := false
	for _, prefix := range []string{"deal-", "deal ", "deal", "dl-", "dl", "#"} {
		if strings.HasPrefix(trimmed, prefix) {
			trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, prefix))
			hasCodePrefix = true
			break
		}
	}
	stripped := strings.TrimLeft(trimmed, "0")
	if stripped == "" && trimmed != "" {
		stripped = "0"
	}
	if n, err := strconv.Atoi(stripped); err == nil && n > 0 {
		if hasCodePrefix {
			return n, true, ""
		}
		return 0, false, "%" + stripped + "%"
	}
	return 0, false, "%" + strings.TrimPrefix(normSearch, "#") + "%"
}

// FindAllMinimal returns lightweight lead records for selector dropdowns without any child preloads.
func (r *LeadRepository) FindAllMinimal(firmID uint) ([]models.LeadMinimalItem, error) {
	items := make([]models.LeadMinimalItem, 0)
	err := r.db.Model(&models.Lead{}).
		Select("id, public_id, organization_name, contact_name, buyer_country, status").
		Where("firm_id = ?", firmID).
		Order("organization_name ASC, id DESC").
		Scan(&items).Error
	return items, err
}

// FindByIDSummary returns a single lead and its platform history without preloading all deal child tables.
func (r *LeadRepository) FindByIDSummary(firmID uint, id uint) (*models.Lead, error) {
	var lead models.Lead
	err := r.db.Preload("PlatformHistory").
		Where("firm_id = ?", firmID).
		First(&lead, id).Error
	if err != nil {
		return nil, err
	}
	slice := []models.Lead{lead}
	populateLeadOwnerNames(r.db, slice)
	lead.OwnerName = slice[0].OwnerName
	return &lead, nil
}

// ListLeadDealsPage returns SQL-filtered, SQL-counted, and SQL-paginated deal rows for a buyer.
func (r *LeadRepository) ListLeadDealsPage(firmID uint, leadID uint, statusFilter, search string, page, limit int) (*models.LeadDealsPageResult, error) {
	var leadExists int64
	if err := r.db.Model(&models.Lead{}).
		Where("id = ? AND firm_id = ?", leadID, firmID).
		Count(&leadExists).Error; err != nil {
		return nil, err
	}
	if leadExists == 0 {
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

	// Aggregate KPIs across all active deals for this buyer in a single SQL pass.
	type leadDealsStats struct {
		AllCount           int64   `gorm:"column:all_count"`
		ClosedCount        int64   `gorm:"column:closed_count"`
		TotalPipelineValue float64 `gorm:"column:total_pipeline_value"`
	}
	var stats leadDealsStats
	aggExpr := fmt.Sprintf(
		"COUNT(*) AS all_count, COALESCE(SUM(CASE WHEN %s THEN 1 ELSE 0 END), 0) AS closed_count, COALESCE(SUM(CASE WHEN COALESCE(estimated_qty, 0) > 0 AND COALESCE(target_price, 0) > 0 THEN estimated_qty * target_price ELSE 0 END), 0) AS total_pipeline_value",
		closedDealSQLCondition,
	)
	if err := r.db.Model(&models.LeadProduct{}).
		Select(aggExpr, true).
		Where("lead_id = ?", leadID).
		Scan(&stats).Error; err != nil {
		return nil, err
	}

	runningCount := stats.AllCount - stats.ClosedCount
	if runningCount < 0 {
		runningCount = 0
	}

	filteredQuery := r.db.Model(&models.LeadProduct{}).Where("lead_id = ?", leadID)
	switch normStatus {
	case "closed":
		filteredQuery = filteredQuery.Where(closedDealSQLCondition, true)
	case "running":
		filteredQuery = filteredQuery.Where("NOT "+closedDealSQLCondition, true)
	}

	if normSearch != "" {
		likePattern := "%" + normSearch + "%"
		exactDealNum, useExactDealNum, dealNumPattern := parseDealSearchNumber(normSearch)
		dealNumCond := "CAST(deal_number AS TEXT) LIKE ?"
		var dealNumArg interface{} = dealNumPattern
		if useExactDealNum {
			dealNumCond = "deal_number = ?"
			dealNumArg = exactDealNum
		}
		filteredQuery = filteredQuery.Where(
			fmt.Sprintf(`(LOWER(COALESCE(product_name, '')) LIKE ? OR LOWER(COALESCE(category, '')) LIKE ? OR LOWER(COALESCE(destination_port, '')) LIKE ? OR LOWER(COALESCE(destination_country, '')) LIKE ? OR LOWER(COALESCE(incoterm, '')) LIKE ? OR LOWER(COALESCE(payment_method, '')) LIKE ? OR LOWER(COALESCE(hs_code, '')) LIKE ? OR LOWER(COALESCE(purchase_order_ref, '')) LIKE ? OR %s)`, dealNumCond),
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
		if err := filteredQuery.
			Order("id DESC").
			Limit(limit).
			Offset(offset).
			Find(&items).Error; err != nil {
			return nil, err
		}
	}

	var archivedCount int64
	if err := r.db.Unscoped().Model(&models.LeadProduct{}).
		Where("lead_id = ? AND deleted_at IS NOT NULL", leadID).
		Count(&archivedCount).Error; err != nil {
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
