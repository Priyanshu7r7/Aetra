package billing

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"exim-backend/internal/models"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrDuplicateTokenGrant is returned when an idempotent grant for (firm_id, reason, period_key) already exists.
	ErrDuplicateTokenGrant = errors.New("token grant already applied for this period")
	// ErrNegativeBalance is returned when a manual adjustment would drop screening_tokens_balance below zero.
	ErrNegativeBalance = errors.New("token adjustment would result in a negative balance")
)

// RecordTokenAdjustmentTx atomically updates firm_profiles.screening_tokens_balance and appends
// an immutable token_transactions entry inside tx. When periodKey is non-empty, duplicate
// (firm_id, reason, period_key) grants return ErrDuplicateTokenGrant without mutating balance.
func RecordTokenAdjustmentTx(
	tx *gorm.DB,
	firmID uint,
	delta int,
	reason string,
	periodKey string,
	actorUserID *uint,
	note string,
) (*models.TokenTransaction, error) {
	reason = strings.TrimSpace(reason)
	periodKey = strings.TrimSpace(periodKey)
	if firmID == 0 {
		return nil, errors.New("firm_id is required")
	}
	if reason == "" {
		return nil, errors.New("reason is required")
	}
	if delta == 0 {
		return nil, errors.New("delta must be non-zero")
	}

	if periodKey != "" {
		var existing int64
		if err := tx.Model(&models.TokenTransaction{}).
			Where("firm_id = ? AND reason = ? AND period_key = ?", firmID, reason, periodKey).
			Count(&existing).Error; err != nil {
			return nil, err
		}
		if existing > 0 {
			return nil, ErrDuplicateTokenGrant
		}
	}

	q := tx.Where("user_id = ?", firmID)
	if tx.Dialector.Name() == "postgres" {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var fp models.FirmProfile
	if err := q.First(&fp).Error; err != nil {
		return nil, fmt.Errorf("firm profile not found: %w", err)
	}

	newBalance := fp.ScreeningTokensBalance + delta
	if newBalance < 0 {
		return nil, ErrNegativeBalance
	}

	if err := tx.Model(&models.FirmProfile{}).
		Where("id = ?", fp.ID).
		Update("screening_tokens_balance", newBalance).Error; err != nil {
		return nil, err
	}

	entry := &models.TokenTransaction{
		FirmID:       firmID,
		Delta:        delta,
		BalanceAfter: newBalance,
		Reason:       reason,
		PeriodKey:    periodKey,
		ActorUserID:  actorUserID,
		Note:         strings.TrimSpace(note),
	}
	if err := tx.Create(entry).Error; err != nil {
		if strings.Contains(err.Error(), "uq_token_tx_firm_reason_period") || strings.Contains(err.Error(), "UNIQUE") || strings.Contains(err.Error(), "23505") {
			return nil, ErrDuplicateTokenGrant
		}
		return nil, err
	}
	return entry, nil
}

// AdjustFirmTokens performs a transactional token adjustment or idempotent monthly grant
// and logs an immutable admin_audit_events entry when invoked by super_admin.
func (s *SubscriptionService) AdjustFirmTokens(
	actorID uint,
	firmID uint,
	delta int,
	reason string,
	periodKey string,
	note string,
	clientIP string,
) (*models.TokenTransaction, error) {
	if strings.EqualFold(strings.TrimSpace(reason), "opening_balance") {
		return nil, errors.New("reason 'opening_balance' is reserved for system initialization")
	}
	var created *models.TokenTransaction
	err := s.db.Transaction(func(tx *gorm.DB) error {
		actor := actorID
		entry, err := RecordTokenAdjustmentTx(tx, firmID, delta, reason, periodKey, &actor, note)
		if err != nil {
			return err
		}
		created = entry

		beforeBytes, _ := json.Marshal(map[string]any{"balance": entry.BalanceAfter - delta})
		afterBytes, _ := json.Marshal(map[string]any{
			"balance":    entry.BalanceAfter,
			"delta":      delta,
			"reason":     entry.Reason,
			"period_key": entry.PeriodKey,
		})
		target := firmID
		return tx.Create(&models.AdminAuditEvent{
			ActorUserID:  actorID,
			TargetFirmID: &target,
			Action:       "token_adjustment",
			BeforeJSON:   datatypes.JSON(beforeBytes),
			AfterJSON:    datatypes.JSON(afterBytes),
			Reason:       strings.TrimSpace(note),
			ClientIP:     strings.TrimSpace(clientIP),
		}).Error
	})
	if err != nil {
		return nil, err
	}
	if s.resolver != nil {
		s.resolver.InvalidateFirm(firmID)
	}
	return created, nil
}

// GrantMonthlyTokens applies a strictly-once monthly screening token grant keyed by periodKey (e.g. "2026-12").
func (s *SubscriptionService) GrantMonthlyTokens(actorID, firmID uint, amount int, periodKey, note, clientIP string) (*models.TokenTransaction, error) {
	if strings.TrimSpace(periodKey) == "" {
		return nil, errors.New("period_key is required for monthly_grant")
	}
	return s.AdjustFirmTokens(actorID, firmID, amount, "monthly_grant", periodKey, note, clientIP)
}

// ListTokenTransactions returns the append-only token ledger for a firm (newest first).
func (s *SubscriptionService) ListTokenTransactions(firmID uint, limit int) ([]models.TokenTransaction, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var rows []models.TokenTransaction
	err := s.db.Where("firm_id = ?", firmID).
		Order("created_at DESC, id DESC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}
