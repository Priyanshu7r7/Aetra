package service

import (
	"testing"

	"exim-backend/internal/models"
)

func TestSyncLeadAndDealsFromBuyerScreening(t *testing.T) {
	db := setupDealHealthTestDB(t)
	deal := seedBaseHealthyDeal(t, db, 1, "UNSCREENED", nil, 30000)

	var lead models.Lead
	if err := db.First(&lead, deal.LeadID).Error; err != nil {
		t.Fatalf("failed loading seeded lead: %v", err)
	}
	lead.Status = "potential"
	db.Save(&lead)

	// 1. Saving CLEAR buyer log + SyncLeadAndDealsFromBuyerScreening promotes lead -> verified and updates deals
	_, err := SaveScreeningResult(db, ScreeningResult{
		EntityName: lead.OrganizationName,
		EntityType: "BUYER",
		Result:     "CLEAR",
	}, nil, &lead.ID, nil, "MANUAL")
	if err != nil {
		t.Fatalf("SaveScreeningResult failed: %v", err)
	}
	if err := SyncLeadAndDealsFromBuyerScreening(db, lead.ID); err != nil {
		t.Fatalf("SyncLeadAndDealsFromBuyerScreening failed: %v", err)
	}

	db.First(&lead, lead.ID)
	db.First(&deal, deal.ID)
	if lead.Status != "verified" || lead.SanctionsStatus != "CLEAR" {
		t.Errorf("expected lead status='verified' sanctions_status='CLEAR', got status=%q sanctions=%q", lead.Status, lead.SanctionsStatus)
	}
	if deal.OverallComplianceStatus != "CLEAR" {
		t.Errorf("expected deal overall_compliance_status='CLEAR', got %q", deal.OverallComplianceStatus)
	}

	// 2. Manual scam flag must NEVER be overwritten by a CLEAR screening sync
	db.Model(&models.Lead{}).Where("id = ?", lead.ID).Updates(map[string]interface{}{
		"status":      "scam",
		"scam_reason": "Fake MT103 proof",
	})
	if err := SyncLeadAndDealsFromBuyerScreening(db, lead.ID); err != nil {
		t.Fatalf("SyncLeadAndDealsFromBuyerScreening (scam guard) failed: %v", err)
	}
	db.First(&lead, lead.ID)
	if lead.Status != "scam" {
		t.Errorf("expected manual scam status preserved, got %q", lead.Status)
	}
}
