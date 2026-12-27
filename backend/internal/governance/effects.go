package governance

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"exim-backend/internal/models"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// BankSnapshot holds firm bank coordinates used for revert and pending-approval holds.
type BankSnapshot struct {
	BankName        string `json:"bank_name"`
	BankBranch      string `json:"bank_branch"`
	BankAccountNo   string `json:"bank_account_no"`
	BankSWIFT       string `json:"bank_swift"`
	BankIBAN        string `json:"bank_iban"`
	ChangedAt       string `json:"changed_at,omitempty"`
	ChangedByUserID uint   `json:"changed_by_user_id,omitempty"`
	ChangedByIP     string `json:"changed_by_ip,omitempty"`
}

// ComputeLivePayloadHash recomputes the authoritative SHA-256 hash of the live DB record
// so Engine.Decide can abort with ErrStalePayload (TOCTOU guard) if even 1 byte changed.
func ComputeLivePayloadHash(db *gorm.DB, req *models.ApprovalRequest) (string, error) {
	if db == nil || req == nil {
		return "", nil
	}
	switch req.EntityType {
	case models.ApprovalEntityGeneratedDoc:
		var doc models.GeneratedDocument
		if err := db.Select("id, status, doc_data").Where("id = ? AND deleted_at IS NULL", req.EntityID).First(&doc).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return "DELETED", nil
			}
			return "", err
		}
		return CanonicalJSONSHA256(doc.DocData)

	case models.ApprovalEntityProductDoc:
		var pd models.ProductDocument
		if err := db.Select("id, file_sha256, file_path").Where("id = ?", req.EntityID).First(&pd).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return "DELETED", nil
			}
			return "", err
		}
		if strings.TrimSpace(pd.FileSHA256) != "" {
			return strings.TrimSpace(pd.FileSHA256), nil
		}
		return "", nil

	case models.ApprovalEntityBankChange:
		var fp models.FirmProfile
		if err := db.Select("id, pending_bank_snapshot_json").Where("user_id = ?", req.FirmID).First(&fp).Error; err != nil {
			return "", err
		}
		if len(fp.PendingBankSnapshotJSON) == 0 || string(fp.PendingBankSnapshotJSON) == "{}" {
			return "CLEARED", nil
		}
		return CanonicalJSONSHA256([]byte(fp.PendingBankSnapshotJSON))

	default:
		return "", nil
	}
}

// ApplyApprovedDomainEffect applies the real business mutation inside Engine.Decide's transaction.
func ApplyApprovedDomainEffect(tx *gorm.DB, req *models.ApprovalRequest, actor ActorMeta) error {
	now := time.Now().UTC()
	switch req.EntityType {
	case models.ApprovalEntityGeneratedDoc:
		res := tx.Model(&models.GeneratedDocument{}).
			Where("id = ? AND LOWER(status) = 'draft' AND deleted_at IS NULL", req.EntityID).
			Updates(map[string]interface{}{
				"status":          "finalized",
				"finalized_at":    &now,
				"approval_status": "approved",
				"updated_at":      now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrStalePayload
		}
		return nil

	case models.ApprovalEntityProductDoc:
		actorID := actor.UserID
		res := tx.Model(&models.ProductDocument{}).
			Where("id = ?", req.EntityID).
			Updates(map[string]interface{}{
				"is_verified":         true,
				"verified_at":         &now,
				"verified_by_user_id": &actorID,
				"updated_at":          now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrStalePayload
		}
		return nil

	case models.ApprovalEntityBankChange:
		var fp models.FirmProfile
		if err := lockForUpdate(tx).Where("user_id = ?", req.FirmID).First(&fp).Error; err != nil {
			return err
		}
		var proposed BankSnapshot
		if err := json.Unmarshal(req.ProposedJSON, &proposed); err != nil {
			return fmt.Errorf("invalid pending bank snapshot: %w", err)
		}
		prevBytes, err := json.Marshal(BankSnapshot{
			BankName:        fp.BankName,
			BankBranch:      fp.BankBranch,
			BankAccountNo:   fp.BankAccountNo,
			BankSWIFT:       fp.BankSWIFT,
			BankIBAN:        fp.BankIBAN,
			ChangedAt:       now.Format(time.RFC3339),
			ChangedByUserID: req.MakerUserID,
		})
		if err != nil {
			return err
		}
		if err := tx.Model(&models.FirmProfile{}).
			Where("user_id = ?", req.FirmID).
			Updates(map[string]interface{}{
				"bank_name":                  proposed.BankName,
				"bank_branch":                proposed.BankBranch,
				"bank_account_no":            proposed.BankAccountNo,
				"bank_swift":                 proposed.BankSWIFT,
				"bank_iban":                  proposed.BankIBAN,
				"prev_bank_snapshot_json":    datatypes.JSON(prevBytes),
				"pending_bank_snapshot_json": datatypes.JSON([]byte(`{}`)),
				"bank_changed_unacked":       false,
				"updated_at":                 now,
			}).Error; err != nil {
			return err
		}
		_ = tx.Create(&models.Notification{
			UserID:   req.FirmID,
			FirmID:   req.FirmID,
			Type:     "bank_change_approved",
			Title:    "Bank Change Approved & Applied",
			Message:  fmt.Sprintf("Approved by user #%d. Active account updated to %s / SWIFT %s.", actor.UserID, MaskBankValue(proposed.BankAccountNo), MaskBankValue(proposed.BankSWIFT)),
			Severity: "info",
		}).Error
		return nil

	case models.ApprovalEntitySanctionsOverride:
		var payload struct {
			ScreeningLogID uint   `json:"screening_log_id"`
			Decision       string `json:"decision"`
			Reason         string `json:"reason"`
		}
		if err := json.Unmarshal(req.ProposedJSON, &payload); err != nil {
			return fmt.Errorf("invalid sanctions override payload: %w", err)
		}
		dec := strings.ToUpper(strings.TrimSpace(payload.Decision))
		if dec != "FALSE_POSITIVE" && dec != "CONFIRMED_MATCH" {
			return fmt.Errorf("invalid sanctions override decision: %q", payload.Decision)
		}
		reason := strings.TrimSpace(payload.Reason)
		if reason == "" {
			return ErrReasonRequired
		}
		if payload.ScreeningLogID == 0 {
			payload.ScreeningLogID = req.EntityID
		}
		var logEntry models.SanctionsScreeningLog
		if err := tx.First(&logEntry, payload.ScreeningLogID).Error; err != nil {
			return ErrStalePayload
		}
		var dupCnt int64
		if err := tx.Model(&models.SanctionsOverride{}).Where("screening_log_id = ?", logEntry.ID).Count(&dupCnt).Error; err != nil {
			return err
		}
		if dupCnt > 0 {
			return ErrPendingDuplicate
		}
		ov := models.SanctionsOverride{
			ScreeningLogID: logEntry.ID,
			DealID:         logEntry.DealID,
			LeadID:         logEntry.LeadID,
			Decision:       dec,
			Reason:         reason,
			OverrideBy:     actor.UserID,
			OverrideAt:     now,
		}
		return tx.Create(&ov).Error

	default:
		return nil
	}
}
