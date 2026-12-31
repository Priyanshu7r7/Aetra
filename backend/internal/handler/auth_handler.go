package handler

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"exim-backend/internal/authz"
	"exim-backend/internal/billing"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
)

type AuthHandler struct {
	authService     *service.AuthService
	authzResolver   *authz.Resolver
	billingResolver *billing.Resolver
}

func NewAuthHandler(s *service.AuthService) *AuthHandler {
	return &AuthHandler{authService: s}
}

// SetAuthzResolver attaches the shared authz.Resolver so team mutations invalidate cached scopes immediately.
func (h *AuthHandler) SetAuthzResolver(r *authz.Resolver) {
	h.authzResolver = r
}

// SetBillingResolver attaches the shared billing.Resolver so seat counts invalidate immediately.
func (h *AuthHandler) SetBillingResolver(r *billing.Resolver) {
	h.billingResolver = r
}

// AuthService exposes the underlying AuthService for session revocation in sibling handlers.
func (h *AuthHandler) AuthService() *service.AuthService {
	return h.authService
}

// SignUp handles public registration. Creates firm_owner accounts.
func (h *AuthHandler) SignUp(c *gin.Context) {
	var input struct {
		Name     string `json:"name" binding:"required"`
		Email    string `json:"email" binding:"required,email"`
		Password string `json:"password" binding:"required,min=6"`
		Type     string `json:"type"`
	}

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	user, token, err := h.authService.SignUp(input.Name, input.Email, input.Password, input.Type)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate") || strings.Contains(err.Error(), "uni_users_email") || strings.Contains(err.Error(), "23505") {
			c.JSON(http.StatusConflict, gin.H{"error": "An account with this email already exists"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	refreshToken, err := h.authService.GenerateRefreshToken(user.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate refresh token"})
		return
	}

	// Set HTTP-Only Cookie for Refresh Token
	c.SetCookie("refresh_token", refreshToken, 3600*24*30, "/", "", false, true)

	c.JSON(http.StatusCreated, gin.H{
		"user":  user,
		"token": token,
	})
}

// BuyerSignup handles public registration for buyers.
func (h *AuthHandler) BuyerSignup(c *gin.Context) {
	var input struct {
		Name        string `json:"name" binding:"required"`
		Email       string `json:"email" binding:"required,email"`
		Password    string `json:"password" binding:"required,min=6"`
		CompanyName string `json:"company_name" binding:"required"`
		Country     string `json:"country" binding:"required"`
	}

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	user, token, err := h.authService.BuyerSignUp(input.Name, input.Email, input.Password, input.CompanyName, input.Country)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate") || strings.Contains(err.Error(), "uni_users_email") || strings.Contains(err.Error(), "23505") {
			c.JSON(http.StatusConflict, gin.H{"error": "An account with this email already exists"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	refreshToken, err := h.authService.GenerateRefreshToken(user.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate refresh token"})
		return
	}

	c.SetCookie("refresh_token", refreshToken, 3600*24*30, "/", "", false, true)

	c.JSON(http.StatusCreated, gin.H{
		"user":  user,
		"token": token,
	})
}

// Login authenticates any role.
func (h *AuthHandler) Login(c *gin.Context) {
	var input struct {
		Email    string `json:"email" binding:"required,email"`
		Password string `json:"password" binding:"required"`
	}

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	user, token, err := h.authService.Login(input.Email, input.Password)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		return
	}

	refreshToken, err := h.authService.GenerateRefreshToken(user.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate refresh token"})
		return
	}

	// Set HTTP-Only Cookie for Refresh Token (Valid 30 days)
	// For production over HTTPS, set secure=true instead of false
	c.SetCookie("refresh_token", refreshToken, 3600*24*30, "/", "", false, true)

	c.JSON(http.StatusOK, gin.H{
		"user":  user,
		"token": token,
	})
}

// Refresh issues a new access token if the refresh token is valid
func (h *AuthHandler) Refresh(c *gin.Context) {
	refreshToken, err := c.Cookie("refresh_token")
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "refresh token missing"})
		return
	}

	// Extract user ID from JSON body or from the previously expired JWT?
	// It's safer to require the frontend to pass the user ID they want to refresh for,
	// or decode the expired JWT. For simplicity, we can decode the expired token from Authorization header.
	// But actually, we can just require the userID in the JSON body.
	var input struct {
		UserID uint `json:"user_id" binding:"required"`
	}

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "user_id is required"})
		return
	}

	isValid, err := h.authService.ValidateRefreshToken(input.UserID, refreshToken)
	if err != nil || !isValid {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid refresh token"})
		return
	}

	// Get user from DB to generate new token
	user, err := h.authService.GetUserByID(input.UserID)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found"})
		return
	}

	newToken, err := h.authService.GenerateToken(user)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate token"})
		return
	}

	// Rotate refresh token for security (optional but best practice)
	h.authService.RevokeRefreshToken(input.UserID, refreshToken)
	newRefreshToken, _ := h.authService.GenerateRefreshToken(input.UserID)
	c.SetCookie("refresh_token", newRefreshToken, 3600*24*30, "/", "", false, true)

	c.JSON(http.StatusOK, gin.H{
		"token": newToken,
	})
}

// Logout revokes the current refresh token and clears the cookie
func (h *AuthHandler) Logout(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	refreshToken, err := c.Cookie("refresh_token")
	if err == nil {
		h.authService.RevokeRefreshToken(userID.(uint), refreshToken)
	}

	// Clear cookie
	c.SetCookie("refresh_token", "", -1, "/", "", false, true)
	c.JSON(http.StatusOK, gin.H{"message": "logged out successfully"})
}

// GetMe returns the current authenticated user's profile.
func (h *AuthHandler) GetMe(c *gin.Context) {
	userID, ok := extractAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	user, err := h.authService.GetUserByID(userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}
	c.JSON(http.StatusOK, user)
}

// CreateUser creates a sub-user (firm_owner→manager, manager→employee).
func (h *AuthHandler) CreateUser(c *gin.Context) {
	var input struct {
		Name      string `json:"name" binding:"required"`
		Email     string `json:"email" binding:"required,email"`
		Password  string `json:"password" binding:"required,min=6"`
		ManagerID *uint  `json:"manager_id"`
	}

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	creatorID, ok := extractAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	creator, err := h.authService.GetUserByID(creatorID)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "creator not found"})
		return
	}

	user, err := h.authService.CreateSubUserWithManager(creator, input.Name, input.Email, input.Password, input.ManagerID)
	if err != nil {
		switch {
		case errors.Is(err, billing.ErrSeatLimitReached):
			c.JSON(http.StatusPaymentRequired, gin.H{"error": err.Error(), "code": "SEAT_LIMIT_REACHED"})
		case errors.Is(err, billing.ErrSubscriptionReadOnly):
			c.JSON(http.StatusPaymentRequired, gin.H{"error": err.Error(), "code": "SUBSCRIPTION_READ_ONLY"})
		case errors.Is(err, service.ErrOrgManagerNotFound), errors.Is(err, service.ErrOrgInvalidMgrRole):
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		default:
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		}
		return
	}
	targetFirmID := creator.ID
	if creator.FirmID != nil && *creator.FirmID > 0 {
		targetFirmID = *creator.FirmID
	}
	if h.authzResolver != nil {
		h.authzResolver.InvalidateFirm(targetFirmID)
	}
	if h.billingResolver != nil {
		h.billingResolver.InvalidateFirm(targetFirmID)
	}

	c.JSON(http.StatusCreated, user)
}

// GetMyTeam returns users created by the authenticated user.
func (h *AuthHandler) GetMyTeam(c *gin.Context) {
	creatorID, _ := c.Get("user_id")
	users, err := h.authService.GetTeam(creatorID.(uint))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, users)
}

// GetAllPlatformTenants returns all firm_owner and individual users (super_admin only).
func (h *AuthHandler) GetAllPlatformTenants(c *gin.Context) {
	users, err := h.authService.GetAllPlatformTenants()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, users)
}

// DeleteUser removes a user account (super_admin only or cascading deletions).
func (h *AuthHandler) DeleteUser(c *gin.Context) {
	idStr := c.Param("id")
	// Convert string to uint (simplified for this context)
	var id uint
	if _, err := fmt.Sscanf(idStr, "%d", &id); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user id"})
		return
	}

	if err := h.authService.DeleteUser(id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if h.authzResolver != nil {
		h.authzResolver.InvalidateAll()
	}

	c.JSON(http.StatusOK, gin.H{"message": "user deleted successfully"})
}

// UpdateUser updates a user's details (for super_admin).
func (h *AuthHandler) UpdateUser(c *gin.Context) {
	idStr := c.Param("id")
	var id uint
	if _, err := fmt.Sscanf(idStr, "%d", &id); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user id"})
		return
	}

	var input struct {
		Name  string `json:"name" binding:"required"`
		Email string `json:"email" binding:"required,email"`
	}

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updatedUser, err := h.authService.UpdateUser(id, input.Name, input.Email)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if h.authzResolver != nil {
		h.authzResolver.InvalidateAll()
	}

	c.JSON(http.StatusOK, updatedUser)
}

// ChangePassword allows an authenticated user to change their password
func (h *AuthHandler) ChangePassword(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	var input struct {
		OldPassword string `json:"old_password" binding:"required"`
		NewPassword string `json:"new_password" binding:"required,min=6"`
	}

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.authService.ChangePassword(userID.(uint), input.OldPassword, input.NewPassword); err != nil {
		// Differentiate between bad password and other errors for UX
		if err.Error() == "incorrect old password" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	c.SetCookie("refresh_token", "", -1, "/", "", false, true)
	c.JSON(http.StatusOK, gin.H{"message": "password updated successfully. please log in again"})
}

// GetBuyers returns all registered buyers.
func (h *AuthHandler) GetBuyers(c *gin.Context) {
	buyers, err := h.authService.GetBuyers()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, buyers)
}

// ExportBuyersExcel exports buyers to an Excel file.
func (h *AuthHandler) ExportBuyersExcel(c *gin.Context) {
	buyers, err := h.authService.GetBuyers()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	f := excelize.NewFile()
	sheet := "Sheet1"

	// Headers
	f.SetCellValue(sheet, "A1", "ID")
	f.SetCellValue(sheet, "B1", "Name")
	f.SetCellValue(sheet, "C1", "Email")
	f.SetCellValue(sheet, "D1", "Company")
	f.SetCellValue(sheet, "E1", "Country")
	f.SetCellValue(sheet, "F1", "Registered At")

	// Data
	for i, b := range buyers {
		row := i + 2
		f.SetCellValue(sheet, "A"+strconv.Itoa(row), b.ID)
		f.SetCellValue(sheet, "B"+strconv.Itoa(row), b.Name)
		f.SetCellValue(sheet, "C"+strconv.Itoa(row), b.Email)
		f.SetCellValue(sheet, "D"+strconv.Itoa(row), b.CompanyName)
		f.SetCellValue(sheet, "E"+strconv.Itoa(row), b.Country)
		f.SetCellValue(sheet, "F"+strconv.Itoa(row), b.CreatedAt.Format("2006-01-02 15:04:05"))
	}

	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Disposition", "attachment; filename=buyers.xlsx")

	if err := f.Write(c.Writer); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate Excel file"})
	}
}
