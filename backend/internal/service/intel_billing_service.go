package service

import (
	"errors"
	"fmt"
	"time"

	"exim-backend/internal/models"

	"gorm.io/gorm"
)

const (
	IntelUnlockTokenCost = 1

	TokenReasonIntelUnlock  = "product_intel_unlock"
	TokenReasonIntelRefresh = "product_intel_refresh"
	TokenReasonIntelRefund  = "product_intel_refund"
)

var (
	ErrInsufficientIntelTokens = errors.New("insufficient credits: unlocking Product Intelligence costs 1 token")
	ErrIntelNotUnlocked        = errors.New("Product Intelligence is not unlocked for this deal yet (1 token)")
)

// ReserveIntelToken atomically decrements screening_tokens_balance and appends a TokenTransaction row
// inside a single transaction so balances can never go negative or lose audit attribution.
func ReserveIntelToken(db *gorm.DB, firmID, actorUserID, productID uint, reason string) (int, error) {
	if db == nil || firmID == 0 {
		return 0, ErrInsufficientIntelTokens
	}
	if reason == "" {
		reason = TokenReasonIntelUnlock
	}
	var balanceAfter int
	err := db.Transaction(func(tx *gorm.DB) error {
		var fp models.FirmProfile
		if err := tx.Select("id", "screening_tokens_balance").Where("user_id = ?", firmID).First(&fp).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrInsufficientIntelTokens
			}
			return err
		}
		res := tx.Model(&models.FirmProfile{}).
			Where("id = ? AND screening_tokens_balance >= ?", fp.ID, IntelUnlockTokenCost).
			Update("screening_tokens_balance", gorm.Expr("screening_tokens_balance - ?", IntelUnlockTokenCost))
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrInsufficientIntelTokens
		}
		if err := tx.Select("screening_tokens_balance").First(&fp, fp.ID).Error; err != nil {
			return err
		}
		balanceAfter = fp.ScreeningTokensBalance
		var actorPtr *uint
		if actorUserID > 0 {
			uid := actorUserID
			actorPtr = &uid
		}
		return tx.Create(&models.TokenTransaction{
			FirmID:       firmID,
			Delta:        -IntelUnlockTokenCost,
			BalanceAfter: balanceAfter,
			Reason:       reason,
			PeriodKey:    time.Now().UTC().Format("2006-01"),
			ActorUserID:  actorPtr,
			Note:         fmt.Sprintf("Deal #%d Product Intelligence", productID),
		}).Error
	})
	if err != nil {
		return 0, err
	}
	return balanceAfter, nil
}

// RefundIntelToken atomically restores a reserved token and logs an append-only refund transaction.
func RefundIntelToken(db *gorm.DB, firmID, actorUserID, productID uint, note string) error {
	if db == nil || firmID == 0 {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var fp models.FirmProfile
		if err := tx.Select("id", "screening_tokens_balance").Where("user_id = ?", firmID).First(&fp).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.FirmProfile{}).
			Where("id = ?", fp.ID).
			Update("screening_tokens_balance", gorm.Expr("screening_tokens_balance + ?", IntelUnlockTokenCost)).Error; err != nil {
			return err
		}
		if err := tx.Select("screening_tokens_balance").First(&fp, fp.ID).Error; err != nil {
			return err
		}
		var actorPtr *uint
		if actorUserID > 0 {
			uid := actorUserID
			actorPtr = &uid
		}
		if note == "" {
			note = fmt.Sprintf("Auto-refund: Deal #%d intelligence scan failed", productID)
		}
		return tx.Create(&models.TokenTransaction{
			FirmID:       firmID,
			Delta:        IntelUnlockTokenCost,
			BalanceAfter: fp.ScreeningTokensBalance,
			Reason:       TokenReasonIntelRefund,
			PeriodKey:    time.Now().UTC().Format("2006-01"),
			ActorUserID:  actorPtr,
			Note:         note,
		}).Error
	})
}

// GetFirmIntelTokenBalance returns the firm's current shared credit balance.
func GetFirmIntelTokenBalance(db *gorm.DB, firmID uint) int {
	bal, _ := getFirmScreeningTokenBalance(db, firmID)
	return bal
}
