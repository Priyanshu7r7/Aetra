package repository

import (
	"exim-backend/internal/models"
	"time"

	"gorm.io/gorm"
)

type NotificationRepository struct {
	db *gorm.DB
}

func NewNotificationRepository(db *gorm.DB) *NotificationRepository {
	return &NotificationRepository{db: db}
}

// ListForUser returns notifications for a user, sorted by unread first, then date.
func (r *NotificationRepository) ListForUser(userID uint, limit int) ([]models.Notification, error) {
	return r.ListForUserScoped(userID, 0, limit)
}

// ListForUserScoped returns notifications strictly belonging to (userID, firmID), filtering out
// deleted or cross-firm deals, and batch-hydrating any missing LeadID on remaining rows.
func (r *NotificationRepository) ListForUserScoped(userID uint, firmID uint, limit int) ([]models.Notification, error) {
	var notifications []models.Notification
	q := r.scopedBaseQuery(userID, firmID)
	err := q.Order("is_read ASC").
		Order("created_at DESC").
		Limit(limit).
		Find(&notifications).Error
	if err != nil || len(notifications) == 0 {
		return notifications, err
	}

	missingDealIDs := make([]uint, 0)
	seenDeals := make(map[uint]bool)
	for _, n := range notifications {
		if n.LeadID == nil && n.DealProductID != nil && *n.DealProductID > 0 && !seenDeals[*n.DealProductID] {
			seenDeals[*n.DealProductID] = true
			missingDealIDs = append(missingDealIDs, *n.DealProductID)
		}
	}
	if len(missingDealIDs) > 0 {
		type dealLeadRow struct {
			ID     uint `gorm:"column:id"`
			LeadID uint `gorm:"column:lead_id"`
		}
		var rows []dealLeadRow
		if lookupErr := r.db.Unscoped().Table("lead_products").
			Select("id, lead_id").
			Where("id IN ?", missingDealIDs).
			Find(&rows).Error; lookupErr == nil && len(rows) > 0 {
			dealToLead := make(map[uint]uint, len(rows))
			for _, row := range rows {
				if row.LeadID > 0 {
					dealToLead[row.ID] = row.LeadID
				}
			}
			for i := range notifications {
				if notifications[i].LeadID == nil && notifications[i].DealProductID != nil {
					if lid, ok := dealToLead[*notifications[i].DealProductID]; ok && lid > 0 {
						leadIDCopy := lid
						notifications[i].LeadID = &leadIDCopy
					}
				}
			}
		}
	}

	return notifications, nil
}

func (r *NotificationRepository) scopedBaseQuery(userID uint, firmID uint) *gorm.DB {
	q := r.db.Model(&models.Notification{}).Where("notifications.user_id = ?", userID)
	if firmID > 0 {
		q = q.Where("notifications.firm_id = ?", firmID)
	}
	q = q.Where(
		`(notifications.deal_product_id IS NULL OR EXISTS (
			SELECT 1 FROM lead_products lp
			JOIN leads l ON l.id = lp.lead_id
			WHERE lp.id = notifications.deal_product_id
			  AND lp.deleted_at IS NULL
			  AND l.deleted_at IS NULL
			  AND (? = 0 OR l.firm_id = ?)
		))`,
		firmID, firmID,
	)
	return q
}

// UnreadCount returns the number of unread notifications for a user.
func (r *NotificationRepository) UnreadCount(userID uint) (int64, error) {
	return r.UnreadCountScoped(userID, 0)
}

// UnreadCountScoped returns the number of unread actionable notifications for (userID, firmID).
func (r *NotificationRepository) UnreadCountScoped(userID uint, firmID uint) (int64, error) {
	var count int64
	err := r.scopedBaseQuery(userID, firmID).Where("notifications.is_read = ?", false).Count(&count).Error
	return count, err
}

// MarkAsRead marks a single notification as read.
func (r *NotificationRepository) MarkAsRead(id uint, userID uint) error {
	return r.MarkAsReadScoped(id, userID, 0)
}

// MarkAsReadScoped marks a single notification as read within the user's firm scope.
func (r *NotificationRepository) MarkAsReadScoped(id uint, userID uint, firmID uint) error {
	q := r.db.Model(&models.Notification{}).Where("id = ? AND user_id = ?", id, userID)
	if firmID > 0 {
		q = q.Where("firm_id = ?", firmID)
	}
	return q.Update("is_read", true).Error
}

// MarkAllAsRead marks all notifications for a user as read.
func (r *NotificationRepository) MarkAllAsRead(userID uint) error {
	return r.MarkAllAsReadScoped(userID, 0)
}

// MarkAllAsReadScoped marks all notifications for (userID, firmID) as read.
func (r *NotificationRepository) MarkAllAsReadScoped(userID uint, firmID uint) error {
	q := r.db.Model(&models.Notification{}).Where("user_id = ? AND is_read = ?", userID, false)
	if firmID > 0 {
		q = q.Where("firm_id = ?", firmID)
	}
	return q.Update("is_read", true).Error
}

// Create inserts a new notification.
func (r *NotificationRepository) Create(n *models.Notification) error {
	return r.db.Create(n).Error
}

// ExistsIdentical checks if an identical notification was created within the window.
func (r *NotificationRepository) ExistsIdentical(nType string, dealProductID uint, window time.Duration) (bool, error) {
	return r.ExistsIdenticalScoped(nType, dealProductID, 0, "", window)
}

// ExistsIdenticalScoped checks duplicates per (type, deal_product_id, user_id[, title]) inside window
// so two different expiring documents or two different assigned users never suppress each other.
func (r *NotificationRepository) ExistsIdenticalScoped(nType string, dealProductID uint, userID uint, title string, window time.Duration) (bool, error) {
	var count int64
	since := time.Now().Add(-window)
	q := r.db.Model(&models.Notification{}).
		Where("type = ? AND deal_product_id = ? AND created_at > ?", nType, dealProductID, since)
	if userID > 0 {
		q = q.Where("user_id = ?", userID)
	}
	if title != "" {
		q = q.Where("title = ?", title)
	}
	err := q.Count(&count).Error
	return count > 0, err
}

func (r *NotificationRepository) GetDB() *gorm.DB {
	return r.db
}
