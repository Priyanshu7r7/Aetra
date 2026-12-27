package governance

import (
	"fmt"
	"log"
	"sync"
	"time"

	"exim-backend/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// EscalationWorker periodically sweeps overdue PENDING approval requests using
// Postgres FOR UPDATE SKIP LOCKED so multi-replica deployments never double-notify.
// It NEVER auto-approves requests.
type EscalationWorker struct {
	db       *gorm.DB
	interval time.Duration
	stopCh   chan struct{}
	wg       sync.WaitGroup
	once     sync.Once
}

func NewEscalationWorker(db *gorm.DB, interval time.Duration) *EscalationWorker {
	if interval <= 0 {
		interval = 5 * time.Minute
	}
	return &EscalationWorker{
		db:       db,
		interval: interval,
		stopCh:   make(chan struct{}),
	}
}

func (w *EscalationWorker) Start() {
	if w == nil || w.db == nil {
		return
	}
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		log.Printf("[Governance] Escalation worker started (interval=%s)", w.interval)
		ticker := time.NewTicker(w.interval)
		defer ticker.Stop()
		for {
			select {
			case <-w.stopCh:
				log.Println("[Governance] Escalation worker stopped")
				return
			case <-ticker.C:
				if _, err := w.RunOnce(time.Now().UTC(), 50); err != nil {
					log.Printf("[Governance] Escalation sweep warning: %v", err)
				}
			}
		}
	}()
}

func (w *EscalationWorker) Stop() {
	if w == nil {
		return
	}
	w.once.Do(func() { close(w.stopCh) })
	w.wg.Wait()
}

// RunOnce processes up to batchSize due PENDING requests inside a single SKIP LOCKED tx.
// Returns the number of requests escalated.
func (w *EscalationWorker) RunOnce(now time.Time, batchSize int) (int, error) {
	if w == nil || w.db == nil {
		return 0, nil
	}
	if batchSize <= 0 || batchSize > 200 {
		batchSize = 50
	}

	escalated := 0
	err := w.db.Transaction(func(tx *gorm.DB) error {
		var due []models.ApprovalRequest
		q := tx.Where("status = ? AND next_escalation_at IS NOT NULL AND next_escalation_at <= ?",
			models.ApprovalStatusPending, now).
			Order("next_escalation_at ASC").
			Limit(batchSize)
		if tx.Dialector.Name() == "postgres" {
			q = q.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"})
		}
		if err := q.Find(&due).Error; err != nil {
			return err
		}
		if len(due) == 0 {
			return nil
		}

		for i := range due {
			req := &due[i]
			nextLevel := req.EscalationLevel + 1
			var nextAt *time.Time
			var targetUserID uint
			var severity, title, reason string

			switch nextLevel {
			case 1:
				// Level 1: notify assigned checker (or delegate) + ancestor manager if available.
				t := now.Add(4 * time.Hour)
				nextAt = &t
				if req.AssignedCheckerID != nil && *req.AssignedCheckerID > 0 {
					var activeCnt int64
					_ = tx.Table("users").Where("id = ? AND deleted_at IS NULL", *req.AssignedCheckerID).Count(&activeCnt).Error
					if activeCnt > 0 {
						targetUserID = *req.AssignedCheckerID
					} else {
						targetUserID = req.FirmID
					}
				} else {
					targetUserID = req.FirmID
				}
				severity = "warning"
				title = "Escalation L1: Approval Waiting"
				reason = fmt.Sprintf("Level 1 SLA escalation for pending %s (#%d)", req.EntityType, req.EntityID)
				// Also notify ancestor manager of maker if distinct.
				if mgrID := findDirectManagerID(tx, req.MakerUserID); mgrID > 0 && mgrID != targetUserID {
					_ = tx.Create(&models.Notification{
						UserID:   mgrID,
						FirmID:   req.FirmID,
						Type:     "approval_escalated",
						Title:    title,
						Message:  reason + ": " + req.Summary,
						LeadID:   req.LeadID,
						Severity: severity,
					}).Error
				}
			case 2:
				// Level 2: escalate critically to Firm Owner.
				t := now.Add(6 * time.Hour)
				nextAt = &t
				targetUserID = req.FirmID
				severity = "critical"
				title = "Escalation L2: Approval Overdue"
				reason = fmt.Sprintf("Level 2 critical escalation for pending %s (#%d)", req.EntityType, req.EntityID)
			default:
				// Level 3+: final overdue alert to Firm Owner; stops further spam, NEVER auto-approves.
				nextAt = nil
				targetUserID = req.FirmID
				severity = "critical"
				title = "OVERDUE: Approval Requires Owner Action"
				reason = fmt.Sprintf("Level 3 overdue badge set for pending %s (#%d)", req.EntityType, req.EntityID)
			}

			if err := tx.Model(&models.ApprovalRequest{}).
				Where("id = ? AND status = ?", req.ID, models.ApprovalStatusPending).
				Updates(map[string]interface{}{
					"escalation_level":   nextLevel,
					"next_escalation_at": nextAt,
					"updated_at":         now,
				}).Error; err != nil {
				return err
			}

			_ = tx.Create(&models.ApprovalEvent{
				RequestID: req.ID,
				FirmID:    req.FirmID,
				EventType: "ESCALATED",
				ActorRole: "system",
				Reason:    reason,
			}).Error

			if targetUserID > 0 {
				_ = tx.Create(&models.Notification{
					UserID:   targetUserID,
					FirmID:   req.FirmID,
					Type:     "approval_escalated",
					Title:    title,
					Message:  reason + ": " + req.Summary,
					LeadID:   req.LeadID,
					Severity: severity,
				}).Error
			}
			escalated++
		}
		return nil
	})
	return escalated, err
}

func findDirectManagerID(db *gorm.DB, userID uint) uint {
	var row struct {
		CreatedByID *uint `gorm:"column:created_by_id"`
	}
	if err := db.Table("users").Select("created_by_id").Where("id = ? AND deleted_at IS NULL", userID).Limit(1).Take(&row).Error; err != nil {
		return 0
	}
	if row.CreatedByID == nil {
		return 0
	}
	return *row.CreatedByID
}
