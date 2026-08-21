package service

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"exim-backend/internal/store"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

type AuthService struct {
	userRepo   *repository.UserRepository
	tokenStore store.TokenStore
	jwtSecret  []byte
}

func NewAuthService(r *repository.UserRepository, ts store.TokenStore, secret string) *AuthService {
	return &AuthService{
		userRepo:   r,
		tokenStore: ts,
		jwtSecret:  []byte(secret),
	}
}

// SignUp handles public registration.
// Firms become firm_owner, individuals become independent individual accounts.
func (s *AuthService) SignUp(name, email, password, accountType string) (*models.User, string, error) {
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, "", err
	}

	role := "firm_owner"
	if accountType == "individual" {
		role = "individual"
	}

	user := &models.User{
		Name:         name,
		Email:        email,
		PasswordHash: string(hashedPassword),
		Role:         role,
	}

	if err := s.userRepo.Create(user); err != nil {
		return nil, "", err
	}

	token, err := s.GenerateToken(user)
	return user, token, err
}

// Login authenticates any role and returns a JWT.
func (s *AuthService) Login(email, password string) (*models.User, string, error) {
	user, err := s.userRepo.FindByEmail(email)
	if err != nil {
		return nil, "", errors.New("invalid email or password")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, "", errors.New("invalid email or password")
	}

	token, err := s.GenerateToken(user)
	return user, token, err
}

// CreateSubUser creates a user one tier below the creator in the hierarchy.
// firm_owner → manager, manager → employee.
func (s *AuthService) CreateSubUser(creator *models.User, name, email, password string) (*models.User, error) {
	// Determine the allowed child role
	var childRole string
	var firmID *uint

	switch creator.Role {
	case "firm_owner":
		childRole = "manager"
		firmID = &creator.ID // Firm owner's own ID is the firm
	case "manager":
		childRole = "employee"
		firmID = creator.FirmID // Inherit the firm from manager
	default:
		return nil, errors.New("you are not allowed to create users")
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	user := &models.User{
		Name:         name,
		Email:        email,
		PasswordHash: string(hashedPassword),
		Role:         childRole,
		FirmID:       firmID,
		CreatedByID:  &creator.ID,
	}

	if err := s.userRepo.Create(user); err != nil {
		return nil, err
	}

	return user, nil
}

// GetUserByID returns a user by their ID.
func (s *AuthService) GetUserByID(id uint) (*models.User, error) {
	return s.userRepo.FindByID(id)
}

// GetTeam returns users created by the given user.
func (s *AuthService) GetTeam(creatorID uint) ([]models.User, error) {
	return s.userRepo.FindByCreatedBy(creatorID)
}

// GetAllPlatformTenants returns all firm_owner and individual users (for super_admin).
func (s *AuthService) GetAllPlatformTenants() ([]models.User, error) {
	return s.userRepo.FindPlatformTenants()
}

// GenerateToken creates a short-lived JWT (2 hours).
func (s *AuthService) GenerateToken(user *models.User) (string, error) {
	claims := jwt.MapClaims{
		"user_id": user.ID,
		"role":    user.Role,
		"exp":     time.Now().Add(time.Hour * 2).Unix(),
	}

	if user.FirmID != nil {
		claims["firm_id"] = *user.FirmID
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(s.jwtSecret)
}

// GenerateRefreshToken creates a secure random token and stores it.
func (s *AuthService) GenerateRefreshToken(userID uint) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := base64.URLEncoding.EncodeToString(b)
	
	// Valid for 30 days
	err := s.tokenStore.SaveRefreshToken(userID, token, time.Hour*24*30)
	return token, err
}

// ValidateRefreshToken checks if the refresh token is valid
func (s *AuthService) ValidateRefreshToken(userID uint, token string) (bool, error) {
	return s.tokenStore.ValidateRefreshToken(userID, token)
}

// RevokeRefreshToken deletes a specific refresh token
func (s *AuthService) RevokeRefreshToken(userID uint, token string) error {
	return s.tokenStore.RevokeRefreshToken(userID, token)
}

// RevokeAllUserTokens deletes all refresh tokens for a user (Global Sign-Out).
func (s *AuthService) RevokeAllUserTokens(userID uint) error {
	return s.tokenStore.RevokeAllUserTokens(userID)
}

// DeleteUser removes a user and their associated data (for super_admin hard purges).
func (s *AuthService) DeleteUser(id uint) error {
	// 1. Revoke all active sessions
	_ = s.RevokeAllUserTokens(id)
	
	// 2. Purge user data
	return s.userRepo.PurgeFirmData(id)
}

// UpdateUser updates a user's details.
func (s *AuthService) UpdateUser(id uint, name, email string) (*models.User, error) {
	user, err := s.userRepo.FindByID(id)
	if err != nil {
		return nil, err
	}
	user.Name = name
	user.Email = email
	if err := s.userRepo.Update(user); err != nil {
		return nil, err
	}
	return user, nil
}

// ChangePassword updates a user's password and instantly logs them out of all devices.
func (s *AuthService) ChangePassword(userID uint, oldPassword, newPassword string) error {
	user, err := s.userRepo.FindByID(userID)
	if err != nil {
		return errors.New("user not found")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(oldPassword)); err != nil {
		return errors.New("incorrect old password")
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	user.PasswordHash = string(hashedPassword)
	if err := s.userRepo.Update(user); err != nil {
		return err
	}

	// Security: Instantly revoke all active sessions across all devices
	return s.RevokeAllUserTokens(userID)
}
