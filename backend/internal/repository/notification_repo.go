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
	var notifications []models.Notification
	err := r.db.Where("user_id = ?", userID).
		Order("is_read ASC").
		Order("created_at DESC").
		Limit(limit).
		Find(&notifications).Error
	return notifications, err
}

// UnreadCount returns the number of unread notifications for a user.
func (r *NotificationRepository) UnreadCount(userID uint) (int64, error) {
	var count int64
	err := r.db.Model(&models.Notification{}).Where("user_id = ? AND is_read = ?", userID, false).Count(&count).Error
	return count, err
}

// MarkAsRead marks a single notification as read.
func (r *NotificationRepository) MarkAsRead(id uint, userID uint) error {
	return r.db.Model(&models.Notification{}).
		Where("id = ? AND user_id = ?", id, userID).
		Update("is_read", true).Error
}

// MarkAllAsRead marks all notifications for a user as read.
func (r *NotificationRepository) MarkAllAsRead(userID uint) error {
	return r.db.Model(&models.Notification{}).
		Where("user_id = ? AND is_read = ?", userID, false).
		Update("is_read", true).Error
}

// Create inserts a new notification.
func (r *NotificationRepository) Create(n *models.Notification) error {
	return r.db.Create(n).Error
}

// ExistsIdentical checks if an identical notification was created within the window.
func (r *NotificationRepository) ExistsIdentical(nType string, dealProductID uint, window time.Duration) (bool, error) {
	var count int64
	since := time.Now().Add(-window)
	err := r.db.Model(&models.Notification{}).
		Where("type = ? AND deal_product_id = ? AND created_at > ?", nType, dealProductID, since).
		Count(&count).Error
	return count > 0, err
}

func (r *NotificationRepository) GetDB() *gorm.DB {
	return r.db
}
