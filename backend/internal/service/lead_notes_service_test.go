package service

import (
	"errors"
	"testing"

	"exim-backend/internal/models"
	"exim-backend/internal/service/ledger"
)

func TestLeadNotesService_LifecycleIsolationAndPinOrdering(t *testing.T) {
	db := setupLedgerTestDB(t)
	if err := db.AutoMigrate(&models.LeadNoteEntry{}); err != nil {
		t.Fatalf("automigrate LeadNoteEntry failed: %v", err)
	}

	user, lead, _, otherFirmLead, _ := seedLedgerFixture(t, db)
	svc := NewLeadNotesService(db)
	actor := ledger.ActorContext{UserID: user.ID, FirmID: lead.FirmID, Name: "Aarav Mehta", Role: "firm_owner"}

	// Create normal note first, then pinned note — ListNotes must surface pinned note first.
	n1, err := svc.CreateNote(lead.ID, lead.FirmID, "PREFERENCE", "Prefers WhatsApp updates before 2 PM.", false, actor)
	if err != nil {
		t.Fatalf("CreateNote normal failed: %v", err)
	}
	n2, err := svc.CreateNote(lead.ID, lead.FirmID, "PAYMENT_RISK", "Delayed balance wire by 5 days — hold BL until cleared.", true, actor)
	if err != nil {
		t.Fatalf("CreateNote pinned failed: %v", err)
	}

	notes, err := svc.ListNotes(lead.ID, lead.FirmID, "firm_owner")
	if err != nil {
		t.Fatalf("ListNotes failed: %v", err)
	}
	if len(notes) != 2 || notes[0].ID != n2.ID || notes[1].ID != n1.ID {
		t.Fatalf("expected pinned note %d first, got %+v", n2.ID, notes)
	}
	if notes[0].AuthorName != "Aarav Mehta" || notes[0].Category != models.LeadNoteCategoryPaymentRisk {
		t.Fatalf("expected author & category preserved, got %+v", notes[0])
	}

	// Optimistic locking detects stale version on concurrent edit.
	updated, err := svc.UpdateNote(n1.ID, lead.FirmID, "firm_owner", "INSPECTION", "Always requires SGS certificate.", &[]bool{true}[0], n1.Version)
	if err != nil {
		t.Fatalf("UpdateNote failed: %v", err)
	}
	if updated.Version != 2 || !updated.IsPinned || updated.Category != models.LeadNoteCategoryInspection {
		t.Fatalf("unexpected updated note: %+v", updated)
	}
	if _, err := svc.UpdateNote(n1.ID, lead.FirmID, "firm_owner", "", "Stale edit", nil, 1); !errors.Is(err, ledger.ErrVersionConflict) {
		t.Fatalf("expected ErrVersionConflict, got %v", err)
	}

	// Cross-tenant and buyer-role isolation must fail closed.
	if _, err := svc.ListNotes(lead.ID, lead.FirmID, "buyer"); !errors.Is(err, ledger.ErrForbiddenBuyer) {
		t.Fatalf("expected ErrForbiddenBuyer, got %v", err)
	}
	if _, err := svc.ListNotes(otherFirmLead.ID, lead.FirmID, "firm_owner"); err == nil {
		t.Fatalf("expected cross-tenant rejection for lead %d", otherFirmLead.ID)
	}
	if err := svc.DeleteNote(n2.ID, otherFirmLead.FirmID, "firm_owner"); err == nil {
		t.Fatalf("expected cross-tenant delete rejection")
	}

	if err := svc.DeleteNote(n2.ID, lead.FirmID, "firm_owner"); err != nil {
		t.Fatalf("DeleteNote failed: %v", err)
	}
	afterDel, _ := svc.ListNotes(lead.ID, lead.FirmID, "firm_owner")
	if len(afterDel) != 1 {
		t.Fatalf("expected 1 note left after delete, got %d", len(afterDel))
	}
}
