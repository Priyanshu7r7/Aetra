package service

import (
	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"fmt"
	"net/smtp"
	"os"
	"strings"
	"time"
)

type NotificationService struct {
	repo *repository.NotificationRepository
}

func NewNotificationService(repo *repository.NotificationRepository) *NotificationService {
	return &NotificationService{repo: repo}
}

func (s *NotificationService) GetNotifications(userID uint, limit int) ([]models.Notification, error) {
	return s.repo.ListForUser(userID, limit)
}

func (s *NotificationService) GetNotificationsForFirm(userID uint, firmID uint, limit int) ([]models.Notification, error) {
	return s.repo.ListForUserScoped(userID, firmID, limit)
}

func (s *NotificationService) GetUnreadCount(userID uint) (int64, error) {
	return s.repo.UnreadCount(userID)
}

func (s *NotificationService) GetUnreadCountForFirm(userID uint, firmID uint) (int64, error) {
	return s.repo.UnreadCountScoped(userID, firmID)
}

func (s *NotificationService) MarkRead(id uint, userID uint) error {
	return s.repo.MarkAsRead(id, userID)
}

func (s *NotificationService) MarkReadForFirm(id uint, userID uint, firmID uint) error {
	return s.repo.MarkAsReadScoped(id, userID, firmID)
}

func (s *NotificationService) MarkAllRead(userID uint) error {
	return s.repo.MarkAllAsRead(userID)
}

func (s *NotificationService) MarkAllReadForFirm(userID uint, firmID uint) error {
	return s.repo.MarkAllAsReadScoped(userID, firmID)
}

// CreateNotification checks for duplicates and creates a new notification.
func (s *NotificationService) CreateNotification(n *models.Notification, window time.Duration) error {
	_, err := s.CreateNotificationWithStatus(n, window)
	return err
}

// CreateNotificationWithStatus inserts a notification unless an identical one already exists
// within window, returning created=true strictly when a new row was persisted.
// Scopes dedupe by user_id (all types) and exact title for doc_expiry so multiple expiring
// certificates on the same deal or multiple assigned teammates never suppress each other.
func (s *NotificationService) CreateNotificationWithStatus(n *models.Notification, window time.Duration) (bool, error) {
	if n.DealProductID != nil && window > 0 {
		dedupeTitle := ""
		if n.Type == "doc_expiry" {
			dedupeTitle = n.Title
		}
		exists, _ := s.repo.ExistsIdenticalScoped(n.Type, *n.DealProductID, n.UserID, dedupeTitle, window)
		if exists {
			return false, nil
		}
	}
	if err := s.repo.Create(n); err != nil {
		return false, err
	}
	return true, nil
}

func sanitizeEmailHeader(v string) string {
	v = strings.ReplaceAll(v, "\r", " ")
	v = strings.ReplaceAll(v, "\n", " ")
	return strings.TrimSpace(v)
}

// SendStuckPhaseEmail sends an email alert to the user.
func (s *NotificationService) SendStuckPhaseEmail(userEmail string, productName string, title string, message string) {
	host := os.Getenv("SMTP_HOST")
	port := os.Getenv("SMTP_PORT")
	user := os.Getenv("SMTP_USER")
	pass := os.Getenv("SMTP_PASS")
	from := os.Getenv("SMTP_FROM")

	if host == "" || port == "" || user == "" || pass == "" || from == "" {
		return // Skip silently if vars are missing
	}

	safeFrom := sanitizeEmailHeader(from)
	safeTo := sanitizeEmailHeader(userEmail)
	subject := sanitizeEmailHeader(fmt.Sprintf("[Revoxim] Deal needs attention: %s", productName))
	body := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\n"+
		"Content-Type: text/plain; charset=utf-8\r\n\r\n"+
		"%s\n\n%s\n\nLog in to Revoxim to take action.", safeFrom, safeTo, subject, title, message)

	auth := smtp.PlainAuth("", user, pass, host)
	addr := fmt.Sprintf("%s:%s", host, port)

	err := smtp.SendMail(addr, auth, safeFrom, []string{safeTo}, []byte(body))
	if err != nil {
		fmt.Printf("Failed to send stuck phase email: %v\n", err)
	}
}
