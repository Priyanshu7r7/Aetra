package service

import (
	"errors"
	"exim-backend/internal/models"

	"gorm.io/gorm"
)

const (
	BillingTierIncluded       = "INCLUDED"
	BillingTierTokenCharged   = "TOKEN_CHARGED"
	BillingTierSystemMonitor  = "SYSTEM_MONITOR"
	BillingTierFailedNoCharge = "FAILED_NO_CHARGE"

	DefaultStarterScreeningTokens = 100
	ManualScanTokenCost           = 1
)

var ErrInsufficientScreeningTokens = errors.New("insufficient screening tokens: each buyer scan costs 1 token")

type LeadScreeningTokenPolicy struct {
	IsFirstScan        bool `json:"is_first_scan"`
	NextScanTokenCost  int  `json:"next_scan_token_cost"`
	ManualScansCount   int  `json:"manual_scans_count"`
	TokensBalance      int  `json:"tokens_balance"`
	TokensSpentOnLead  int  `json:"tokens_spent_on_lead"`
}

func getFirmScreeningTokenBalance(db *gorm.DB, firmID uint) (int, bool) {
	if firmID == 0 {
		return 0, false
	}
	var fp models.FirmProfile
	if err := db.Select("id, screening_tokens_balance").Where("user_id = ?", firmID).First(&fp).Error; err == nil {
		return fp.ScreeningTokensBalance, true
	}
	return 0, false
}

// GetLeadTokenPolicy returns token cost (1 token per manual scan, including the 1st check)
// and the firm's current screening token balance.
func GetLeadTokenPolicy(db *gorm.DB, firmID, leadID uint) LeadScreeningTokenPolicy {
	var priorValidScans int64
	db.Model(&models.SanctionsScreeningLog{}).
		Where(
			"lead_id = ? AND entity_type = 'BUYER' AND trigger_event = 'MANUAL' AND result IN ('CLEAR', 'POSSIBLE', 'MATCH') AND engine_mode <> 'LEGACY_SIMULATOR'",
			leadID,
		).
		Count(&priorValidScans)

	var spentSum int64
	db.Model(&models.SanctionsScreeningLog{}).
		Select("COALESCE(SUM(tokens_used), 0)").
		Where("lead_id = ?", leadID).
		Scan(&spentSum)

	balance, _ := getFirmScreeningTokenBalance(db, firmID)

	return LeadScreeningTokenPolicy{
		IsFirstScan:       priorValidScans == 0,
		NextScanTokenCost: ManualScanTokenCost,
		ManualScansCount:  int(priorValidScans),
		TokensBalance:     balance,
		TokensSpentOnLead: int(spentSum),
	}
}

// EnsureManualScreenTokenAllowance verifies a firm has enough tokens before invoking a paid re-scan (cost > 0).
func EnsureManualScreenTokenAllowance(db *gorm.DB, firmID, leadID uint) (LeadScreeningTokenPolicy, error) {
	policy := GetLeadTokenPolicy(db, firmID, leadID)
	if policy.NextScanTokenCost > 0 && policy.TokensBalance < policy.NextScanTokenCost {
		return policy, ErrInsufficientScreeningTokens
	}
	return policy, nil
}

// ReserveManualScreenToken atomically decrements screening_tokens_balance BEFORE calling
// external OpenSanctions so concurrent requests with balance == 1 cannot all fire paid API calls.
func ReserveManualScreenToken(db *gorm.DB, firmID, leadID uint) (LeadScreeningTokenPolicy, error) {
	policy := GetLeadTokenPolicy(db, firmID, leadID)
	cost := policy.NextScanTokenCost
	if cost <= 0 {
		return policy, nil
	}
	if firmID == 0 {
		return policy, ErrInsufficientScreeningTokens
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		var fp models.FirmProfile
		if findErr := tx.Select("id").Where("user_id = ?", firmID).First(&fp).Error; findErr != nil {
			if errors.Is(findErr, gorm.ErrRecordNotFound) {
				return ErrInsufficientScreeningTokens
			}
			return findErr
		}
		res := tx.Model(&models.FirmProfile{}).
			Where("id = ? AND screening_tokens_balance >= ?", fp.ID, cost).
			Update("screening_tokens_balance", gorm.Expr("screening_tokens_balance - ?", cost))
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrInsufficientScreeningTokens
		}
		return nil
	})
	if err != nil {
		return policy, err
	}
	policy.TokensBalance -= cost
	return policy, nil
}

// RefundManualScreenToken restores a previously reserved token when screening errors out.
func RefundManualScreenToken(db *gorm.DB, firmID uint, cost int) error {
	if firmID == 0 || cost <= 0 {
		return nil
	}
	return db.Model(&models.FirmProfile{}).
		Where("user_id = ?", firmID).
		Update("screening_tokens_balance", gorm.Expr("screening_tokens_balance + ?", cost)).Error
}

// SettleReservedManualScreenToken stamps billing metadata on a screening log after ReserveManualScreenToken
// and refunds the reserved token if the external provider returned ERROR.
func SettleReservedManualScreenToken(db *gorm.DB, firmID uint, reservedCost int, buyerLogID uint, buyerResult string) (int, string, error) {
	if buyerResult == "ERROR" || buyerLogID == 0 {
		if refundErr := RefundManualScreenToken(db, firmID, reservedCost); refundErr != nil {
			return 0, BillingTierFailedNoCharge, refundErr
		}
		if buyerLogID != 0 {
			_ = db.Model(&models.SanctionsScreeningLog{}).Where("id = ?", buyerLogID).Updates(map[string]interface{}{
				"tokens_used":  0,
				"billing_tier": BillingTierFailedNoCharge,
			}).Error
		}
		return 0, BillingTierFailedNoCharge, nil
	}

	if reservedCost <= 0 {
		_ = db.Model(&models.SanctionsScreeningLog{}).Where("id = ?", buyerLogID).Updates(map[string]interface{}{
			"tokens_used":  0,
			"billing_tier": BillingTierIncluded,
		}).Error
		return 0, BillingTierIncluded, nil
	}

	if err := db.Model(&models.SanctionsScreeningLog{}).Where("id = ?", buyerLogID).Updates(map[string]interface{}{
		"tokens_used":  reservedCost,
		"billing_tier": BillingTierTokenCharged,
	}).Error; err != nil {
		return 0, BillingTierTokenCharged, err
	}
	return reservedCost, BillingTierTokenCharged, nil
}

// FinalizeManualLeadScreenBilling stamps tokens_used + billing_tier on the new BUYER/PERSON logs
// and atomically deducts 1 token only when the scan is a non-error manual scan.
func FinalizeManualLeadScreenBilling(
	db *gorm.DB,
	firmID uint,
	policyBefore LeadScreeningTokenPolicy,
	buyerLogID uint,
	buyerResult string,
) (tokensUsed int, billingTier string, err error) {
	if buyerResult == "ERROR" || buyerLogID == 0 {
		if buyerLogID != 0 {
			_ = db.Model(&models.SanctionsScreeningLog{}).Where("id = ?", buyerLogID).Updates(map[string]interface{}{
				"tokens_used":  0,
				"billing_tier": BillingTierFailedNoCharge,
			}).Error
		}
		return 0, BillingTierFailedNoCharge, nil
	}

	if policyBefore.NextScanTokenCost == 0 {
		_ = db.Model(&models.SanctionsScreeningLog{}).Where("id = ?", buyerLogID).Updates(map[string]interface{}{
			"tokens_used":  0,
			"billing_tier": BillingTierIncluded,
		}).Error
		return 0, BillingTierIncluded, nil
	}

	err = db.Transaction(func(tx *gorm.DB) error {
		if firmID == 0 {
			return ErrInsufficientScreeningTokens
		}
		var fp models.FirmProfile
		if findErr := tx.Where("user_id = ?", firmID).First(&fp).Error; findErr != nil {
			if errors.Is(findErr, gorm.ErrRecordNotFound) {
				return ErrInsufficientScreeningTokens
			}
			return findErr
		}
		res := tx.Model(&models.FirmProfile{}).
			Where("id = ? AND screening_tokens_balance >= ?", fp.ID, policyBefore.NextScanTokenCost).
			Update("screening_tokens_balance", gorm.Expr("screening_tokens_balance - ?", policyBefore.NextScanTokenCost))
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrInsufficientScreeningTokens
		}
		return tx.Model(&models.SanctionsScreeningLog{}).Where("id = ?", buyerLogID).Updates(map[string]interface{}{
			"tokens_used":  policyBefore.NextScanTokenCost,
			"billing_tier": BillingTierTokenCharged,
		}).Error
	})
	if err != nil {
		return 0, BillingTierIncluded, err
	}
	return policyBefore.NextScanTokenCost, BillingTierTokenCharged, nil
}
