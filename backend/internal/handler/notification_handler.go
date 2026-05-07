package handler

import (
	"exim-backend/internal/service"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

type NotificationHandler struct {
	service *service.NotificationService
}

func NewNotificationHandler(s *service.NotificationService) *NotificationHandler {
	return &NotificationHandler{service: s}
}

// GetNotifications returns a list of notifications for the current user.
func (h *NotificationHandler) GetNotifications(c *gin.Context) {
	userID := c.MustGet("userID").(uint)
	
	notifications, err := h.service.GetNotifications(userID, 50)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch notifications"})
		return
	}
	
	c.JSON(http.StatusOK, notifications)
}

// GetUnreadCount returns the count of unread notifications.
func (h *NotificationHandler) GetUnreadCount(c *gin.Context) {
	userID := c.MustGet("userID").(uint)
	
	count, err := h.service.GetUnreadCount(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch count"})
		return
	}
	
	c.JSON(http.StatusOK, gin.H{"count": count})
}

// MarkRead marks a single notification as read.
func (h *NotificationHandler) MarkRead(c *gin.Context) {
	userID := c.MustGet("userID").(uint)
	idStr := c.Param("id")
	id, _ := strconv.ParseUint(idStr, 10, 32)
	
	err := h.service.MarkRead(uint(id), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update notification"})
		return
	}
	
	c.JSON(http.StatusOK, gin.H{"message": "Marked as read"})
}

// MarkAllRead marks all notifications for the user as read.
func (h *NotificationHandler) MarkAllRead(c *gin.Context) {
	userID := c.MustGet("userID").(uint)
	
	err := h.service.MarkAllRead(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update notifications"})
		return
	}
	
	c.JSON(http.StatusOK, gin.H{"message": "All marked as read"})
}
