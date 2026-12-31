package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"exim-backend/internal/authz"
	"exim-backend/internal/models"

	"gorm.io/gorm"
)

const (
	DefaultActivityLimit = 15
	MaxActivityLimit     = 50
	MaxInlineDiffs       = 3
)

var costSensitiveDiffFields = map[string]bool{
	"estimated_unit_cost":  true,
	"unit_cost_currency":   true,
	"cost_of_goods":        true,
	"freight_cost":         true,
	"insurance_cost":       true,
	"inspection_fees":      true,
	"customs_fees":         true,
	"bank_charges":         true,
	"other_costs":          true,
	"actual_cost_of_goods": true,
	"actual_freight_cost":  true,
	"actual_insurance":     true,
	"actual_inspection":    true,
	"actual_customs":       true,
	"actual_bank_charges":  true,
	"actual_other_costs":   true,
	"manual_fx_rate":       true,
	"fx_rate_note":         true,
	"profit":               true,
	"margin":               true,
}

type ActivityFeedFilter struct {
	Category    string // all | edits | stages | approvals | ownership
	ActorUserID uint
	BeforeTS    *time.Time
	BeforeID    uint
	Limit       int
}

type ActivityDiffPreview struct {
	Field string `json:"field"`
	Label string `json:"label"`
	Old   string `json:"old"`
	New   string `json:"new"`
}

type ActivityFourEyesMeta struct {
	ApprovalID  uint   `json:"approval_id"`
	EntityType  string `json:"entity_type"`
	Decision    string `json:"decision"`
	MakerUserID uint   `json:"maker_user_id"`
	MakerName   string `json:"maker_name"`
	MakerRole   string `json:"maker_role,omitempty"`
	CheckerName string `json:"checker_name"`
	CheckerRole string `json:"checker_role,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

type ActivityActorOption struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
	Role string `json:"role,omitempty"`
}

type ActivityFeedItem struct {
	ID              uint                  `json:"id"`
	ProductID       uint                  `json:"product_id"`
	ProductPublicID string                `json:"product_public_id"`
	DealNumber      int                   `json:"deal_number"`
	ProductName     string                `json:"product_name"`
	LeadID          uint                  `json:"lead_id"`
	LeadPublicID    string                `json:"lead_public_id"`
	BuyerName       string                `json:"buyer_name"`
	EventClass      string                `json:"event_class"`
	ActivityType    string                `json:"activity_type"`
	Platform        string                `json:"platform"`
	Outcome         string                `json:"outcome"`
	ActorUserID     uint                  `json:"actor_user_id"`
	ActorName       string                `json:"actor_name"`
	ActorRole       string                `json:"actor_role,omitempty"`
	Summary         string                `json:"summary"`
	Diffs           []ActivityDiffPreview `json:"diffs,omitempty"`
	ExtraDiffsCount int                   `json:"extra_diffs_count,omitempty"`
	FourEyes        *ActivityFourEyesMeta `json:"four_eyes,omitempty"`
	ApprovalID      *uint                 `json:"approval_id,omitempty"`
	RecordedAt      time.Time             `json:"recorded_at"`
}

type ActivityFeedCursor struct {
	BeforeTS string `json:"before_ts"`
	BeforeID uint   `json:"before_id"`
}

type ActivityFeedPage struct {
	Items      []ActivityFeedItem    `json:"items"`
	Actors     []ActivityActorOption `json:"actors"`
	NextCursor *ActivityFeedCursor   `json:"next_cursor"`
	HasMore    bool                  `json:"has_more"`
}

// ActivityFeedService provides scoped, keyset-paginated firm activity feeds from immutable deal_activities.
type ActivityFeedService struct {
	db *gorm.DB
}

func NewActivityFeedService(db *gorm.DB) *ActivityFeedService {
	return &ActivityFeedService{db: db}
}

func (s *ActivityFeedService) ListRecentFirmActivity(scope authz.AccessScope, filter ActivityFeedFilter) (*ActivityFeedPage, error) {
	page := &ActivityFeedPage{
		Items:  make([]ActivityFeedItem, 0),
		Actors: make([]ActivityActorOption, 0),
	}
	if s.db == nil || scope.IsDenied() {
		return page, nil
	}

	limit := filter.Limit
	if limit <= 0 {
		limit = DefaultActivityLimit
	} else if limit > MaxActivityLimit {
		limit = MaxActivityLimit
	}

	type rawActivityRow struct {
		ID               uint      `gorm:"column:id"`
		ProductID        uint      `gorm:"column:product_id"`
		ProductPublicID  string    `gorm:"column:product_public_id"`
		DealNumber       int       `gorm:"column:deal_number"`
		ProductName      string    `gorm:"column:product_name"`
		LeadID           uint      `gorm:"column:lead_id"`
		LeadPublicID     string    `gorm:"column:lead_public_id"`
		BuyerName        string    `gorm:"column:buyer_name"`
		EventClass       string    `gorm:"column:event_class"`
		ActivityType     string    `gorm:"column:activity_type"`
		Platform         string    `gorm:"column:platform"`
		Outcome          string    `gorm:"column:outcome"`
		ActorUserID      uint      `gorm:"column:actor_user_id"`
		ActorName        string    `gorm:"column:actor_name"`
		ActorRole        string    `gorm:"column:actor_role"`
		Summary          string    `gorm:"column:summary"`
		DiffJSON         string    `gorm:"column:diff_json"`
		LinkedEntityType string    `gorm:"column:linked_entity_type"`
		LinkedEntityID   *uint     `gorm:"column:linked_entity_id"`
		RecordedAt       time.Time `gorm:"column:recorded_at"`
	}

	hideCosts := !scope.CanViewCosts()
	cursorTS := filter.BeforeTS
	cursorID := filter.BeforeID
	const maxScanBatches = 3

	for batch := 0; batch < maxScanBatches; batch++ {
		q := s.db.Table("deal_activities a").
			Select(`a.id, a.product_id, lp.public_id AS product_public_id, lp.deal_number, lp.product_name,
			        l.id AS lead_id, l.public_id AS lead_public_id, l.contact_name AS buyer_name,
			        a.event_class, a.activity_type, a.platform, a.outcome,
			        a.actor_user_id, a.actor_name, a.actor_role, a.summary, a.diff_json,
			        a.linked_entity_type, a.linked_entity_id, a.recorded_at`).
			Joins("JOIN lead_products lp ON lp.id = a.product_id AND lp.deleted_at IS NULL").
			Joins("JOIN leads l ON l.id = lp.lead_id AND l.deleted_at IS NULL").
			Where(`a.status = 'ACTIVE'
			       AND a.actor_user_id > 0
			       AND LOWER(COALESCE(a.actor_role, '')) <> 'system'
			       AND UPPER(COALESCE(a.source_engine, '')) NOT IN ('SANCTIONS_ENGINE', 'SYSTEM_CRON')
			       AND a.actor_name NOT IN ('System Engine', 'Authorized User')`)

		q = authz.ApplyDealScope(q, scope, "l", "lp")

		switch strings.ToLower(strings.TrimSpace(filter.Category)) {
		case "edits":
			q = q.Where("a.activity_type IN ('Field Revision', 'Terms Revision')")
		case "docs":
			q = q.Where("a.activity_type IN ('Document Generated', 'Document Finalized', 'Document Edited', 'Document Deleted')")
		case "stages":
			q = q.Where("a.event_class = ?", models.EventClassMilestone)
		case "approvals":
			q = q.Where("a.event_class = ? OR a.activity_type = 'Four-Eyes Approval'", models.EventClassGovernanceApproval)
		case "ownership":
			q = q.Where("a.activity_type = 'Ownership'")
		}

		if filter.ActorUserID > 0 {
			q = q.Where("a.actor_user_id = ?", filter.ActorUserID)
		}

		// Keyset cursor pagination: O(log N + limit) via idx_deal_activities_active_recent.
		if cursorTS != nil && !cursorTS.IsZero() && cursorID > 0 {
			q = q.Where("(a.recorded_at < ? OR (a.recorded_at = ? AND a.id < ?))", cursorTS.UTC(), cursorTS.UTC(), cursorID)
		}

		var rows []rawActivityRow
		if err := q.Order("a.recorded_at DESC, a.id DESC").Limit(limit + 1).Find(&rows).Error; err != nil {
			return nil, err
		}

		batchHasMore := len(rows) > limit
		if batchHasMore {
			rows = rows[:limit]
		}
		if len(rows) == 0 {
			page.HasMore = false
			page.NextCursor = nil
			break
		}

		consumedCount := 0
		for i, r := range rows {
			consumedCount = i + 1
			diffs, extraCount, fourEyes, allCostOnly, redactedAny := parseActivityDiffPayload(r.DiffJSON, hideCosts)
			if hideCosts && allCostOnly {
				// Skip cost-only revisions completely so restricted employees cannot infer unit-cost activity.
				continue
			}

			summary := r.Summary
			if hideCosts && redactedAny && len(diffs) > 0 {
				labels := make([]string, 0, len(diffs))
				for _, d := range diffs {
					labels = append(labels, d.Label)
				}
				actorLabel := strings.TrimSpace(r.ActorName)
				if actorLabel == "" {
					actorLabel = "Team Member"
				}
				if extraCount > 0 {
					summary = fmt.Sprintf("%s updated %s (+%d more)", actorLabel, strings.Join(labels, ", "), extraCount)
				} else {
					summary = fmt.Sprintf("%s updated %s", actorLabel, strings.Join(labels, ", "))
				}
			}

			item := ActivityFeedItem{
				ID:              r.ID,
				ProductID:       r.ProductID,
				ProductPublicID: r.ProductPublicID,
				DealNumber:      r.DealNumber,
				ProductName:     r.ProductName,
				LeadID:          r.LeadID,
				LeadPublicID:    r.LeadPublicID,
				BuyerName:       r.BuyerName,
				EventClass:      r.EventClass,
				ActivityType:    r.ActivityType,
				Platform:        r.Platform,
				Outcome:         r.Outcome,
				ActorUserID:     r.ActorUserID,
				ActorName:       r.ActorName,
				ActorRole:       r.ActorRole,
				Summary:         summary,
				Diffs:           diffs,
				ExtraDiffsCount: extraCount,
				FourEyes:        fourEyes,
				RecordedAt:      r.RecordedAt.UTC(),
			}
			if r.LinkedEntityType == "approval_request" && r.LinkedEntityID != nil && *r.LinkedEntityID > 0 {
				idCopy := *r.LinkedEntityID
				item.ApprovalID = &idCopy
			}
			page.Items = append(page.Items, item)

			if len(page.Items) == limit {
				// More rows remain in this batch or in subsequent batches.
				hasMoreRemaining := (i+1 < len(rows)) || batchHasMore
				page.HasMore = hasMoreRemaining
				break
			}
		}

		last := rows[consumedCount-1]
		ts := last.RecordedAt.UTC()
		cursorTS = &ts
		cursorID = last.ID

		if len(page.Items) >= limit {
			if page.HasMore {
				page.NextCursor = &ActivityFeedCursor{
					BeforeTS: ts.Format(time.RFC3339Nano),
					BeforeID: last.ID,
				}
			} else {
				page.NextCursor = nil
			}
			break
		}

		page.HasMore = batchHasMore
		if !batchHasMore {
			page.NextCursor = nil
			break
		}
		page.NextCursor = &ActivityFeedCursor{
			BeforeTS: ts.Format(time.RFC3339Nano),
			BeforeID: last.ID,
		}
		if !hideCosts {
			break
		}
	}

	// Populate the full scoped actor dropdown on page 1 so older teammates aren't missing from the filter.
	if filter.BeforeTS == nil && filter.BeforeID == 0 {
		type actorRow struct {
			ID   uint   `gorm:"column:actor_user_id"`
			Name string `gorm:"column:actor_name"`
			Role string `gorm:"column:actor_role"`
		}
		aq := s.db.Table("deal_activities a").
			Select("DISTINCT a.actor_user_id, a.actor_name, a.actor_role").
			Joins("JOIN lead_products lp ON lp.id = a.product_id AND lp.deleted_at IS NULL").
			Joins("JOIN leads l ON l.id = lp.lead_id AND l.deleted_at IS NULL").
			Where(`a.status = 'ACTIVE'
			       AND a.actor_user_id > 0
			       AND LOWER(COALESCE(a.actor_role, '')) <> 'system'
			       AND UPPER(COALESCE(a.source_engine, '')) NOT IN ('SANCTIONS_ENGINE', 'SYSTEM_CRON')
			       AND a.actor_name NOT IN ('System Engine', 'Authorized User')`)
		aq = authz.ApplyDealScope(aq, scope, "l", "lp")

		var actorRows []actorRow
		if err := aq.Order("a.actor_name ASC, a.actor_user_id ASC").Find(&actorRows).Error; err == nil {
			seen := make(map[uint]struct{}, len(actorRows))
			for _, ar := range actorRows {
				if ar.ID == 0 || strings.TrimSpace(ar.Name) == "" {
					continue
				}
				if _, ok := seen[ar.ID]; ok {
					continue
				}
				seen[ar.ID] = struct{}{}
				page.Actors = append(page.Actors, ActivityActorOption{
					ID:   ar.ID,
					Name: ar.Name,
					Role: ar.Role,
				})
			}
		}
	}

	return page, nil
}

// parseActivityDiffPayload decodes either a Four-Eyes metadata object or a FieldDiff array,
// redacting cost-sensitive keys when hideCosts is true.
func parseActivityDiffPayload(raw string, hideCosts bool) (diffs []ActivityDiffPreview, extra int, fourEyes *ActivityFourEyesMeta, allCostOnly bool, redactedAny bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "[]" || trimmed == "{}" {
		return nil, 0, nil, false, false
	}

	// Case 1: Structured Four-Eyes decision object
	if strings.HasPrefix(trimmed, "{") {
		var envelope struct {
			Kind string `json:"kind"`
			ActivityFourEyesMeta
		}
		if err := json.Unmarshal([]byte(trimmed), &envelope); err == nil && envelope.Kind == "four_eyes_decision" {
			return nil, 0, &envelope.ActivityFourEyesMeta, false, false
		}
		return nil, 0, nil, false, false
	}

	// Case 2: FieldDiff array
	var parsed []models.FieldDiff
	if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil || len(parsed) == 0 {
		return nil, 0, nil, false, false
	}

	visible := make([]ActivityDiffPreview, 0, len(parsed))
	for _, d := range parsed {
		key := strings.ToLower(strings.TrimSpace(d.Field))
		if hideCosts && costSensitiveDiffFields[key] {
			redactedAny = true
			continue
		}
		label := strings.TrimSpace(d.Label)
		if label == "" {
			label = d.Field
		}
		visible = append(visible, ActivityDiffPreview{
			Field: d.Field,
			Label: label,
			Old:   d.Old,
			New:   d.New,
		})
	}
	if len(visible) == 0 {
		return nil, 0, nil, true, redactedAny
	}
	if len(visible) > MaxInlineDiffs {
		extra = len(visible) - MaxInlineDiffs
		visible = visible[:MaxInlineDiffs]
	}
	return visible, extra, nil, false, redactedAny
}
