package service

import (
	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"fmt"
	"net/smtp"
	"os"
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

func (s *NotificationService) GetUnreadCount(userID uint) (int64, error) {
	return s.repo.UnreadCount(userID)
}

func (s *NotificationService) MarkRead(id uint, userID uint) error {
	return s.repo.MarkAsRead(id, userID)
}

func (s *NotificationService) MarkAllRead(userID uint) error {
	return s.repo.MarkAllAsRead(userID)
}

// CreateNotification checks for duplicates and creates a new notification.
func (s *NotificationService) CreateNotification(n *models.Notification, window time.Duration) error {
	if n.DealProductID != nil && window > 0 {
		exists, _ := s.repo.ExistsIdentical(n.Type, *n.DealProductID, window)
		if exists {
			return nil // Skip creation
		}
	}
	return s.repo.Create(n)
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

	subject := fmt.Sprintf("[Revoxim] Deal needs attention: %s", productName)
	body := fmt.Sprintf("Subject: %s\r\n"+
		"Content-Type: text/plain; charset=utf-8\r\n\r\n"+
		"%s\n\n%s\n\nLog in to Revoxim to take action.", subject, title, message)

	auth := smtp.PlainAuth("", user, pass, host)
	addr := fmt.Sprintf("%s:%s", host, port)

	err := smtp.SendMail(addr, auth, from, []string{userEmail}, []byte(body))
	if err != nil {
		fmt.Printf("Failed to send stuck phase email: %v\n", err)
	}
}
