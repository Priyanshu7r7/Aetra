package service

import (
	"testing"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/service/ledger"
)

func TestDealCommitmentsService_UrgencySnoozeAndAlerts(t *testing.T) {
	db := setupDealHealthTestDB(t)
	deal := seedBaseHealthyDeal(t, db, 2, "CLEAR", nil, 30000)

	var lead models.Lead
	if err := db.First(&lead, deal.LeadID).Error; err != nil {
		t.Fatalf("failed to load seeded lead: %v", err)
	}

	svc := NewDealCommitmentsService(db)
	actor := ledger.ActorContext{
		UserID:       1,
		FirmID:       lead.FirmID,
		Name:         "Exporter Ops",
		Role:         "firm_owner",
		SourceEngine: ledger.SourceUserUI,
	}

	now := time.Now().UTC()
	overdueItem, err := svc.CreateCommitment(deal.ID, lead.FirmID, "Call buyer on LC draft", now.Add(-25*time.Minute), 1, actor)
	if err != nil {
		t.Fatalf("CreateCommitment overdue failed: %v", err)
	}
	criticalItem, err := svc.CreateCommitment(deal.ID, lead.FirmID, "Verify SGS certificate", now.Add(30*time.Minute), 1, actor)
	if err != nil {
		t.Fatalf("CreateCommitment critical failed: %v", err)
	}
	if _, err := svc.CreateCommitment(deal.ID, lead.FirmID, "Confirm vessel booking", now.Add(6*time.Hour), 1, actor); err != nil {
		t.Fatalf("CreateCommitment due_soon failed: %v", err)
	}
	if _, err := svc.CreateCommitment(deal.ID, lead.FirmID, "Send balance invoice", now.Add(72*time.Hour), 1, actor); err != nil {
		t.Fatalf("CreateCommitment calm failed: %v", err)
	}

	alerts, err := svc.ListGlobalCommitmentAlerts(lead.FirmID, "firm_owner")
	if err != nil {
		t.Fatalf("ListGlobalCommitmentAlerts failed: %v", err)
	}
	if len(alerts) != 4 {
		t.Fatalf("expected 4 open alerts, got %d", len(alerts))
	}
	if alerts[0].UrgencyTier != UrgencyOverdue || alerts[1].UrgencyTier != UrgencyCritical || alerts[2].UrgencyTier != UrgencyDueSoon || alerts[3].UrgencyTier != UrgencyCalm {
		t.Fatalf("unexpected urgency ordering: %s, %s, %s, %s", alerts[0].UrgencyTier, alerts[1].UrgencyTier, alerts[2].UrgencyTier, alerts[3].UrgencyTier)
	}

	// Snooze the overdue item 2 hours forward and verify it becomes DUE_SOON instead of OVERDUE
	snoozed, err := svc.SnoozeCommitment(overdueItem.ID, lead.FirmID, now.Add(2*time.Hour), actor)
	if err != nil {
		t.Fatalf("SnoozeCommitment failed: %v", err)
	}
	tier, _ := ClassifyCommitmentUrgency(snoozed.DueAt, now)
	if tier != UrgencyDueSoon {
		t.Fatalf("expected snoozed commitment tier DUE_SOON, got %s", tier)
	}

	// Verify AppendCommitmentPendingActions prepends only urgent/due-soon (<=24h) commitments, leaving CALM (>24h) out
	pending := svc.AppendCommitmentPendingActions(lead.FirmID, "firm_owner", []map[string]interface{}{
		{"action_type": "no_activity", "message": "Idle deal"},
	})
	if len(pending) != 4 {
		t.Fatalf("expected 4 pending actions (3 due-within-24h commitments + 1 idle; 1 calm excluded), got %d", len(pending))
	}
	if pending[0]["commitment_id"] != criticalItem.ID || pending[0]["action_type"] != "commitment_critical" {
		t.Fatalf("expected critical commitment first after snoozing overdue item, got %+v", pending[0])
	}

	// Cross-firm access must be rejected cleanly
	if _, err := svc.ListGlobalCommitmentAlerts(9999, "firm_owner"); err != nil {
		t.Fatalf("unexpected error for empty firm: %v", err)
	}
	if _, err := svc.SnoozeCommitment(overdueItem.ID, 9999, now.Add(time.Hour), actor); err == nil {
		t.Fatalf("expected ownership failure on cross-firm snooze")
	}
}
