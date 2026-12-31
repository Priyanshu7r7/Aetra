package service

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"exim-backend/internal/billing"
	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"exim-backend/internal/store"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/datatypes"
	"gorm.io/gorm"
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
	if strings.EqualFold(strings.TrimSpace(accountType), "individual") {
		role = "individual"
	}

	user := &models.User{
		Name:         name,
		Email:        email,
		PasswordHash: string(hashedPassword),
		Role:         role,
	}

	err = s.userRepo.GetDB().Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(user).Error; err != nil {
			return err
		}
		profile := &models.FirmProfile{
			UserID:                 user.ID,
			ScreeningTokensBalance: DefaultStarterScreeningTokens,
			SectorLicenses:         datatypes.JSON([]byte(`{}`)),
			DealVisibilityMode:     "open",
			HideCostsFromEmployees: false,
			PrevBankSnapshotJSON:   datatypes.JSON([]byte(`{}`)),
			BankChangedUnacked:     false,
		}
		if err := tx.Create(profile).Error; err != nil {
			return err
		}
		planCode := "team_5"
		if role == "individual" {
			planCode = "individual"
		}
		var plan models.Plan
		if err := tx.Where("code = ?", planCode).First(&plan).Error; err != nil {
			return err
		}
		trialEnd := time.Now().UTC().Add(14 * 24 * time.Hour)
		if err := tx.Create(&models.FirmSubscription{
			FirmID:               user.ID,
			PlanID:               plan.ID,
			Status:               billing.StatusTrial,
			BillingCycle:         "monthly",
			FeatureOverridesJSON: datatypes.JSON([]byte(`{}`)),
			TrialEndsAt:          &trialEnd,
			CurrentPeriodEnd:     &trialEnd,
		}).Error; err != nil {
			return err
		}
		return tx.Create(&models.TokenTransaction{
			FirmID:       user.ID,
			Delta:        DefaultStarterScreeningTokens,
			BalanceAfter: DefaultStarterScreeningTokens,
			Reason:       "opening_balance",
			PeriodKey:    "signup",
			Note:         "Starter screening token grant on signup",
		}).Error
	})
	if err != nil {
		return nil, "", err
	}

	token, err := s.GenerateToken(user)
	return user, token, err
}

// BuyerSignUp handles registration for buyers from a deal share link.
func (s *AuthService) BuyerSignUp(name, email, password, companyName, country string) (*models.User, string, error) {
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, "", err
	}

	user := &models.User{
		Name:         name,
		Email:        email,
		PasswordHash: string(hashedPassword),
		Role:         "buyer",
		CompanyName:  companyName,
		Country:      country,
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

// CreateSubUser creates a user one tier below the creator in the hierarchy
// inside an atomic seat-cap lock (SELECT ... FOR UPDATE on firm_subscriptions).
// firm_owner → manager, manager → employee.
func (s *AuthService) CreateSubUser(creator *models.User, name, email, password string) (*models.User, error) {
	return s.CreateSubUserWithManager(creator, name, email, password, nil)
}

// CreateSubUserWithManager atomically creates a sub-user inside the seat-lock transaction with
// an optional explicit reporting manager. When a firm_owner selects a same-firm manager, the new
// user is inserted directly as role='employee' reporting to that manager (zero two-step drift).
func (s *AuthService) CreateSubUserWithManager(creator *models.User, name, email, password string, managerID *uint) (*models.User, error) {
	if creator == nil || creator.ID == 0 || creator.DeletedAt.Valid {
		return nil, errors.New("creator account is inactive")
	}
	var childRole string
	var firmID uint

	switch creator.Role {
	case "firm_owner":
		childRole = "manager"
		firmID = creator.ID // Firm owner's own ID is the firm
	case "manager":
		childRole = "employee"
		if creator.FirmID == nil || *creator.FirmID == 0 {
			return nil, errors.New("manager is not assigned to a firm")
		}
		firmID = *creator.FirmID
	case "individual":
		return nil, errors.New("upgrade to Team 5 or higher to add team members")
	default:
		return nil, errors.New("you are not allowed to create users")
	}

	// Pre-hash password outside DB lock so bcrypt CPU time never holds row/advisory locks.
	if managerID != nil && *managerID > 0 && *managerID != creator.ID && creator.Role != "firm_owner" {
		return nil, errors.New("only firm owners can assign a custom reporting manager at creation")
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	firmIDCopy := firmID
	mgrIDCopy := creator.ID
	user := &models.User{
		Name:         name,
		Email:        email,
		PasswordHash: string(hashedPassword),
		Role:         childRole,
		FirmID:       &firmIDCopy,
		CreatedByID:  &creator.ID,
		ManagerID:    &mgrIDCopy,
	}

	// Validate reporting manager and insert user atomically under both seat lock and firm org lock
	// so concurrent manager offboarding can never leave a dangling manager_id.
	if err := billing.WithSeatLock(s.userRepo.GetDB(), firmID, func(tx *gorm.DB) error {
		if managerID != nil && *managerID > 0 && *managerID != creator.ID {
			if err := AcquireFirmOrgLock(tx, firmID); err != nil {
				return err
			}
			orgMap, err := LoadFirmOrgMap(tx, firmID)
			if err != nil {
				return err
			}
			mgrNode, ok := orgMap[*managerID]
			if !ok {
				return ErrOrgManagerNotFound
			}
			isSameFirmMgr := mgrNode.Role == "manager" && mgrNode.FirmID != nil && *mgrNode.FirmID == firmID
			isFirmOwner := mgrNode.ID == firmID && (mgrNode.Role == "firm_owner" || mgrNode.Role == "individual")
			if !isSameFirmMgr && !isFirmOwner {
				return ErrOrgInvalidMgrRole
			}
			resolved := mgrNode.ID
			user.ManagerID = &resolved
			if isSameFirmMgr {
				user.Role = "employee"
			}
		}
		return tx.Create(user).Error
	}); err != nil {
		return nil, err
	}

	return user, nil
}

// GetUserByID returns a user by their ID.
func (s *AuthService) GetUserByID(id uint) (*models.User, error) {
	return s.userRepo.FindByID(id)
}

// GetTeam returns active direct reports (for managers) or all active firm members (for firm owners),
// driven strictly by explicit manager_id rather than immutable created_by_id.
func (s *AuthService) GetTeam(actorID uint) ([]models.User, error) {
	actor, err := s.userRepo.FindByID(actorID)
	if err == nil && actor != nil && actor.Role == "firm_owner" {
		return s.userRepo.FindActiveByFirm(actorID)
	}
	return s.userRepo.FindByManager(actorID)
}

// GetAllPlatformTenants returns all firm_owner and individual users (for super_admin).
func (s *AuthService) GetAllPlatformTenants() ([]models.User, error) {
	return s.userRepo.FindPlatformTenants()
}

// GetBuyers returns all users with the buyer role.
func (s *AuthService) GetBuyers() ([]models.User, error) {
	var buyers []models.User
	err := s.userRepo.GetDB().Where("role = ?", "buyer").Find(&buyers).Error
	return buyers, err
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
