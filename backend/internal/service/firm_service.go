package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"exim-backend/internal/governance"
	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"exim-backend/internal/utils"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type FirmService struct {
	firmRepo  *repository.FirmRepository
	r2Service *R2Service
}

func NewFirmService(r *repository.FirmRepository, r2Service *R2Service) *FirmService {
	return &FirmService{firmRepo: r, r2Service: r2Service}
}

// GetProfile returns the firm profile for the given user.
func (s *FirmService) GetProfile(userID uint) (*models.FirmProfile, error) {
	return s.firmRepo.FindByUserID(userID)
}

// SaveProfile creates or updates the firm profile, preserving existing sector_licenses when omitted.
func (s *FirmService) SaveProfile(profile *models.FirmProfile) error {
	_, err := s.SaveProfileWithAudit(profile, profile.UserID, "")
	return err
}

// maskSensitiveTail masks an account/IBAN/SWIFT string so only the last 4 characters are shown.
func maskSensitiveTail(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "(empty)"
	}
	if len(trimmed) <= 4 {
		return "****"
	}
	return "****" + trimmed[len(trimmed)-4:]
}

func buildBankChangeMessage(oldP, newP *models.FirmProfile, actorID uint, actorIP string) string {
	var parts []string
	if oldP.BankAccountNo != newP.BankAccountNo {
		parts = append(parts, fmt.Sprintf("Account %s -> %s", maskSensitiveTail(oldP.BankAccountNo), maskSensitiveTail(newP.BankAccountNo)))
	}
	if oldP.BankSWIFT != newP.BankSWIFT {
		parts = append(parts, fmt.Sprintf("SWIFT %s -> %s", maskSensitiveTail(oldP.BankSWIFT), maskSensitiveTail(newP.BankSWIFT)))
	}
	if oldP.BankIBAN != newP.BankIBAN {
		parts = append(parts, fmt.Sprintf("IBAN %s -> %s", maskSensitiveTail(oldP.BankIBAN), maskSensitiveTail(newP.BankIBAN)))
	}
	meta := fmt.Sprintf("by user #%d", actorID)
	if strings.TrimSpace(actorIP) != "" {
		meta += " from " + strings.TrimSpace(actorIP)
	}
	return fmt.Sprintf("Firm bank details were updated (%s): %s. Review immediately if unexpected.", meta, strings.Join(parts, ", "))
}

// SaveProfileWithAudit atomically upserts the firm profile, snapshots previous bank details when
// account/SWIFT/IBAN changes, flags bank_changed_unacked, and notifies the Firm Owner with masked values only.
func (s *FirmService) SaveProfileWithAudit(profile *models.FirmProfile, actorID uint, actorIP string) (*models.FirmProfile, error) {
	saved, _, err := s.SaveProfileWithGovernance(profile, actorID, "", actorIP, "", nil)
	return saved, err
}

// SaveProfileWithGovernance saves the firm profile. When require_bank_change_approval is enabled
// and bank details change, the live verified bank account is preserved on firm_profiles and the
// proposed values are staged in pending_bank_snapshot_json with a Four-Eyes approval request.
func (s *FirmService) SaveProfileWithGovernance(profile *models.FirmProfile, actorID uint, actorRole, actorIP, userAgent string, govEngine *governance.Engine) (*models.FirmProfile, *uint, error) {
	if profile == nil {
		return nil, nil, errors.New("profile is required")
	}
	NormalizeFirmProfileForSave(profile)

	var saved models.FirmProfile
	var pendingApprovalID *uint
	err := s.firmRepo.GetDB().Transaction(func(tx *gorm.DB) error {
		var existing models.FirmProfile
		q := tx.Where("user_id = ?", profile.UserID)
		if tx.Dialector.Name() == "postgres" {
			q = q.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		findErr := q.First(&existing).Error
		hasExisting := findErr == nil
		if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
			return findErr
		}

		if hasExisting {
			if profile.SectorLicenses == nil && len(existing.SectorLicenses) > 0 {
				profile.SectorLicenses = existing.SectorLicenses
			}
			if profile.StuckDaysLimit <= 0 {
				profile.StuckDaysLimit = existing.StuckDaysLimit
			}
			if profile.IdleDaysLimit <= 0 {
				profile.IdleDaysLimit = existing.IdleDaysLimit
			}
			if profile.ExportDeclarationDaysLimit <= 0 {
				profile.ExportDeclarationDaysLimit = existing.ExportDeclarationDaysLimit
			}
			if profile.MarginDropAlertThreshold <= 0 {
				profile.MarginDropAlertThreshold = existing.MarginDropAlertThreshold
			}
		} else {
			if profile.StuckDaysLimit <= 0 {
				profile.StuckDaysLimit = 14
			}
			if profile.IdleDaysLimit <= 0 {
				profile.IdleDaysLimit = 5
			}
			if profile.ExportDeclarationDaysLimit <= 0 {
				profile.ExportDeclarationDaysLimit = 30
			}
			if profile.MarginDropAlertThreshold <= 0 {
				profile.MarginDropAlertThreshold = 2.0
			}
		}

		prevHadBank := hasExisting && (existing.BankAccountNo != "" || existing.BankSWIFT != "" || existing.BankIBAN != "")
		bankChanged := prevHadBank && (existing.BankAccountNo != profile.BankAccountNo ||
			existing.BankSWIFT != profile.BankSWIFT ||
			existing.BankIBAN != profile.BankIBAN)

		// Bank-change hold mode (Team 10 / Enterprise): keep live verified bank account intact on PDFs!
		holdPending := bankChanged && existing.RequireBankChangeApproval && govEngine != nil
		var proposedBankSnapshot governance.BankSnapshot
		if holdPending {
			proposedBankSnapshot = governance.BankSnapshot{
				BankName:        profile.BankName,
				BankBranch:      profile.BankBranch,
				BankAccountNo:   profile.BankAccountNo,
				BankSWIFT:       profile.BankSWIFT,
				BankIBAN:        profile.BankIBAN,
				ChangedAt:       time.Now().UTC().Format(time.RFC3339),
				ChangedByUserID: actorID,
				ChangedByIP:     strings.TrimSpace(actorIP),
			}
			// Keep old verified bank details live on firm_profiles until approved.
			profile.BankName = existing.BankName
			profile.BankBranch = existing.BankBranch
			profile.BankAccountNo = existing.BankAccountNo
			profile.BankSWIFT = existing.BankSWIFT
			profile.BankIBAN = existing.BankIBAN
		}

		if err := s.firmRepo.UpsertTx(tx, profile); err != nil {
			return err
		}

		if holdPending {
			proposedBytes, err := json.Marshal(proposedBankSnapshot)
			if err != nil {
				return err
			}
			// Replace any older pending bank change request so the latest proposed snapshot matches the DB hash.
			_, _ = governance.VoidPendingForEntityTx(tx, profile.UserID, models.ApprovalEntityBankChange, existing.ID, actorID, actorRole, "Superseded by newer bank change request")
			if err := tx.Model(&models.FirmProfile{}).
				Where("user_id = ?", profile.UserID).
				Update("pending_bank_snapshot_json", datatypes.JSON(proposedBytes)).Error; err != nil {
				return err
			}
			beforeMap := map[string]interface{}{
				"bank_name":       existing.BankName,
				"bank_branch":     existing.BankBranch,
				"bank_account_no": existing.BankAccountNo,
				"bank_swift":      existing.BankSWIFT,
				"bank_iban":       existing.BankIBAN,
			}
			afterMap := map[string]interface{}{
				"bank_name":       proposedBankSnapshot.BankName,
				"bank_branch":     proposedBankSnapshot.BankBranch,
				"bank_account_no": proposedBankSnapshot.BankAccountNo,
				"bank_swift":      proposedBankSnapshot.BankSWIFT,
				"bank_iban":       proposedBankSnapshot.BankIBAN,
			}
			payloadHash, err := governance.CanonicalJSONSHA256(proposedBytes)
			if err != nil {
				return err
			}
			role := strings.TrimSpace(actorRole)
			if role == "" {
				role = "firm_owner"
			}
			req, err := govEngine.SubmitTx(tx, governance.SubmitInput{
				FirmID:        profile.UserID,
				EntityType:    models.ApprovalEntityBankChange,
				EntityID:      existing.ID,
				Action:        "update_bank_details",
				MakerUserID:   actorID,
				MakerRole:     role,
				ProposedJSON:  datatypes.JSON(proposedBytes),
				Diff:          governance.BuildFieldDiff(beforeMap, afterMap),
				PayloadSHA256: payloadHash,
				Summary:       buildBankChangeMessage(&existing, &models.FirmProfile{BankAccountNo: proposedBankSnapshot.BankAccountNo, BankSWIFT: proposedBankSnapshot.BankSWIFT, BankIBAN: proposedBankSnapshot.BankIBAN}, actorID, actorIP),
				Reason:        "Firm bank details update awaiting Four-Eyes approval",
				SLAHours:      existing.ApprovalSLAHours,
				ClientIP:      actorIP,
				UserAgent:     userAgent,
			})
			if err != nil {
				return err
			}
			idCopy := req.ID
			pendingApprovalID = &idCopy
		} else if bankChanged {
			updates := map[string]interface{}{
				"bank_changed_unacked": true,
			}
			// Preserve the ORIGINAL pre-change bank snapshot across chained unacked edits
			// (Bank A -> Bank B -> Bank C keeps Bank A until Owner acknowledges).
			origEmpty := len(existing.PrevBankSnapshotJSON) == 0 || string(existing.PrevBankSnapshotJSON) == "{}" || string(existing.PrevBankSnapshotJSON) == "null"
			if !existing.BankChangedUnacked || origEmpty {
				snapshot, err := json.Marshal(map[string]interface{}{
					"bank_name":          existing.BankName,
					"bank_branch":        existing.BankBranch,
					"bank_account_no":    existing.BankAccountNo,
					"bank_swift":         existing.BankSWIFT,
					"bank_iban":          existing.BankIBAN,
					"changed_at":         time.Now().UTC().Format(time.RFC3339),
					"changed_by_user_id": actorID,
					"changed_by_ip":      strings.TrimSpace(actorIP),
				})
				if err != nil {
					return err
				}
				updates["prev_bank_snapshot_json"] = datatypes.JSON(snapshot)
			}
			if err := tx.Model(&models.FirmProfile{}).Where("user_id = ?", profile.UserID).Updates(updates).Error; err != nil {
				return err
			}

			notif := &models.Notification{
				UserID:   profile.UserID,
				FirmID:   profile.UserID,
				Type:     "bank_details_changed",
				Title:    "Bank Details Updated",
				Message:  buildBankChangeMessage(&existing, profile, actorID, actorIP),
				Severity: "warning",
			}
			if err := tx.Create(notif).Error; err != nil {
				return err
			}
		}

		return tx.Where("user_id = ?", profile.UserID).First(&saved).Error
	})
	if err != nil {
		return nil, nil, err
	}
	return &saved, pendingApprovalID, nil
}

// SaveUploadedFile optimizes an uploaded image and streams it to Cloudflare R2.
func (s *FirmService) SaveUploadedFile(userID uint, fileType string, reader io.Reader, originalName string) (string, error) {
	// 1. Optimize image (Resize to 800px max, compress to JPEG)
	optimizedBuf, err := utils.OptimizeImage(reader, originalName, 800)
	if err != nil {
		return "", fmt.Errorf("failed to optimize image: %w", err)
	}

	// 2. Generate unique R2 key
	ext := filepath.Ext(originalName)
	if ext == "" {
		ext = ".jpg" // default to jpg if unknown since we encode to jpeg usually
	}

	var r2Key string
	if fileType == "logo" {
		r2Key = fmt.Sprintf("logos/%d_logo%s", userID, ext)
	} else {
		r2Key = fmt.Sprintf("firm/%d/%s_%d%s", userID, fileType, time.Now().Unix(), ext)
	}

	// 3. Upload to R2
	publicURL, err := s.r2Service.UploadFile(r2Key, optimizedBuf, "image/jpeg")
	if err != nil {
		return "", fmt.Errorf("failed to upload to R2: %w", err)
	}

	// 4. Update the path in the database
	column := "company_stamp_path"
	if fileType == "signature" {
		column = "signature_path"
	} else if fileType == "logo" {
		column = "company_logo_path"
	}

	if err := s.firmRepo.UpdateFilePath(userID, column, publicURL); err != nil {
		return "", fmt.Errorf("failed to update file path: %w", err)
	}

	return publicURL, nil
}
