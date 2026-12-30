package service

import (
	"encoding/json"
	"testing"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"exim-backend/internal/service/ledger"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestParseActivityDiffPayload_CostRedactionAndFourEyes(t *testing.T) {
	// 1. Mixed diff: employee with hideCosts=true sees only non-cost field and redactedAny=true.
	mixed := `[{"field":"gross_weight","label":"Gross Weight","old":"0","new":"450"},{"field":"estimated_unit_cost","label":"Unit Cost","old":"10","new":"12"}]`
	empDiffs, _, _, allCostOnly, redactedAny := parseActivityDiffPayload(mixed, true)
	if allCostOnly || !redactedAny || len(empDiffs) != 1 || empDiffs[0].Field != "gross_weight" {
		t.Fatalf("expected only gross_weight with redactedAny=true for restricted employee, got diffs=%+v allCostOnly=%v redactedAny=%v", empDiffs, allCostOnly, redactedAny)
	}

	// Owner sees both fields.
	ownerDiffs, _, _, allCostOnly, redactedAny := parseActivityDiffPayload(mixed, false)
	if allCostOnly || redactedAny || len(ownerDiffs) != 2 {
		t.Fatalf("expected 2 diffs and redactedAny=false for owner, got %+v redactedAny=%v", ownerDiffs, redactedAny)
	}

	// 2. Cost-only edit is flagged allCostOnly=true for restricted employee.
	costOnly := `[{"field":"estimated_unit_cost","label":"Unit Cost","old":"10","new":"15"}]`
	_, _, _, allCostOnly, redactedAny = parseActivityDiffPayload(costOnly, true)
	if !allCostOnly || !redactedAny {
		t.Fatalf("expected cost-only diff to be hidden with redactedAny=true from restricted employee")
	}

	// 3. MaxInlineDiffs cap computes extra count.
	many := `[{"field":"a","label":"A","old":"1","new":"2"},{"field":"b","label":"B","old":"1","new":"2"},{"field":"c","label":"C","old":"1","new":"2"},{"field":"d","label":"D","old":"1","new":"2"}]`
	capped, extra, _, _, _ := parseActivityDiffPayload(many, false)
	if len(capped) != MaxInlineDiffs || extra != 1 {
		t.Fatalf("expected %d capped + 1 extra, got %d + %d", MaxInlineDiffs, len(capped), extra)
	}

	// 4. Four-Eyes metadata object parses Maker + Checker cleanly.
	feJSON := `{"kind":"four_eyes_decision","approval_id":9,"entity_type":"generated_doc","decision":"APPROVED","maker_user_id":34,"maker_name":"golu","maker_role":"employee","checker_name":"jane","checker_role":"manager"}`
	diffs, _, fe, allCost, _ := parseActivityDiffPayload(feJSON, true)
	if allCost || len(diffs) != 0 || fe == nil {
		t.Fatalf("expected Four-Eyes meta parsed, got fe=%+v diffs=%+v", fe, diffs)
	}
	if fe.MakerName != "golu" || fe.MakerRole != "employee" || fe.CheckerName != "jane" || fe.CheckerRole != "manager" || fe.Decision != "APPROVED" {
		t.Fatalf("unexpected Four-Eyes meta: %+v", fe)
	}
	if !models.IsImmutableClass(models.EventClassGovernanceApproval) {
		t.Fatalf("expected GOVERNANCE_APPROVAL to be immutable")
	}
}

func TestActorTracking_RealUserAttribution(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(
		&models.User{},
		&models.Lead{},
		&models.LeadProduct{},
		&models.ProductDocument{},
		&models.ProductStageHistory{},
		&models.DealActivity{},
		&models.DealCosts{},
		&models.LcComplianceRecord{},
		&models.Shipment{},
		&models.ShipmentLineItem{},
		&models.FirmDealCounter{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	owner := models.User{Name: "Boss", Email: "boss@test.local", Role: "firm_owner"}
	if err := db.Create(&owner).Error; err != nil {
		t.Fatalf("create owner: %v", err)
	}
	mgr := models.User{Name: "Jane", Email: "jane@test.local", Role: "manager", FirmID: &owner.ID}
	if err := db.Create(&mgr).Error; err != nil {
		t.Fatalf("create manager: %v", err)
	}
	lead := models.Lead{FirmID: owner.ID, UserID: mgr.ID, ContactName: "Buyer X", OrganizationName: "Org X"}
	if err := db.Create(&lead).Error; err != nil {
		t.Fatalf("create lead: %v", err)
	}
	deal := models.LeadProduct{
		LeadID: lead.ID, FirmID: owner.ID, OwnerUserID: &mgr.ID,
		ProductName: "Basmati Rice", PipelineStage: 1, PaymentMethod: "TT", GrossWeight: 100,
	}
	if err := db.Create(&deal).Error; err != nil {
		t.Fatalf("create deal: %v", err)
	}

	leadRepo := repository.NewLeadRepository(db)
	svc := NewProductService(leadRepo, repository.NewFirmRepository(db), nil, nil, repository.NewShipmentRepository(db), nil, NewDealHealthService(leadRepo))

	// 1. Field revision via UpdateLeadProduct (including newly added GrossWeight diff field)
	gross := 450.0
	_, err = svc.UpdateLeadProduct(deal.ID, models.UpdateProductInput{
		GrossWeight:     gross,
		UpdatedByUserID: mgr.ID,
		UpdatedBy:       mgr.Name,
		UpdatedByRole:   mgr.Role,
		UpdatedByIP:     "10.0.0.9",
		RawKeys:         map[string]bool{"gross_weight": true},
	})
	if err != nil {
		t.Fatalf("UpdateLeadProduct: %v", err)
	}

	// 2. Stage transition via UpdateProductStageWithActor
	actor := ledger.ActorContext{UserID: mgr.ID, FirmID: owner.ID, Name: mgr.Name, Role: mgr.Role, ClientIP: "10.0.0.9", SourceEngine: ledger.SourceUserUI}
	if err := svc.UpdateProductStageWithActor(deal.ID, 2, actor); err != nil {
		t.Fatalf("UpdateProductStageWithActor: %v", err)
	}

	// 3. Payment method change via UpdatePaymentMethodWithActor
	if err := svc.UpdatePaymentMethodWithActor(deal.ID, "Letter of Credit", actor); err != nil {
		t.Fatalf("UpdatePaymentMethodWithActor: %v", err)
	}

	var acts []models.DealActivity
	if err := db.Where("product_id = ?", deal.ID).Order("id ASC").Find(&acts).Error; err != nil {
		t.Fatalf("fetch activities: %v", err)
	}
	if len(acts) != 3 {
		t.Fatalf("expected 3 deal_activities rows (field, stage, payment method), got %d: %+v", len(acts), acts)
	}
	for _, a := range acts {
		if a.ActorUserID != mgr.ID || a.ActorName != "Jane" || a.ActorRole != "manager" {
			t.Fatalf("expected real actor Jane (manager, id=%d), got id=%d name=%q role=%q (type=%s)", mgr.ID, a.ActorUserID, a.ActorName, a.ActorRole, a.ActivityType)
		}
	}
	// Verify GrossWeight diff was actually recorded in Field Revision diff_json.
	var diffs []models.FieldDiff
	if err := json.Unmarshal([]byte(acts[0].DiffJSON), &diffs); err != nil || len(diffs) != 1 || diffs[0].Field != "gross_weight" || diffs[0].New != "450" {
		t.Fatalf("expected gross_weight diff 100->450, got %s", acts[0].DiffJSON)
	}
}
