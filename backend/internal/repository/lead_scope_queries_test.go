package repository

import (
	"testing"
	"time"

	"exim-backend/internal/authz"
	"exim-backend/internal/models"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupScopeRepoDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(
		&models.User{},
		&models.FirmProfile{},
		&models.Lead{},
		&models.LeadProduct{},
		&models.ProductDocument{},
		&models.DealActivity{},
		&models.ProductStageHistory{},
		&models.DealCosts{},
		&models.PlatformHistory{},
		&models.SCO{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

func TestLeadScopeQueries_SharedLeadIsolationAndCostRedaction(t *testing.T) {
	db := setupScopeRepoDB(t)
	repo := NewLeadRepository(db)
	now := time.Now().UTC()

	owner := models.User{Name: "Owner", Email: "o@t.com", Role: "firm_owner", PasswordHash: "x"}
	if err := db.Create(&owner).Error; err != nil {
		t.Fatalf("create owner: %v", err)
	}
	f1 := owner.ID
	if err := db.Create(&models.FirmProfile{
		UserID:                 f1,
		DealVisibilityMode:     authz.VisibilityTeamPrivate,
		HideCostsFromEmployees: true,
	}).Error; err != nil {
		t.Fatalf("create firm profile: %v", err)
	}
	empA := models.User{Name: "A", Email: "a@t.com", Role: "employee", FirmID: &f1, CreatedByID: &f1, PasswordHash: "x"}
	empB := models.User{Name: "B", Email: "b@t.com", Role: "employee", FirmID: &f1, CreatedByID: &f1, PasswordHash: "x"}
	if err := db.Create(&empA).Error; err != nil {
		t.Fatalf("create empA: %v", err)
	}
	if err := db.Create(&empB).Error; err != nil {
		t.Fatalf("create empB: %v", err)
	}

	sharedLead := models.Lead{FirmID: f1, UserID: empA.ID, ContactName: "Shared Buyer", MobileNo: "1", CurrentPlatform: "Email"}
	otherLead := models.Lead{FirmID: f1, UserID: empB.ID, ContactName: "Other Buyer", MobileNo: "2", CurrentPlatform: "Email"}
	if err := db.Create(&sharedLead).Error; err != nil {
		t.Fatalf("create sharedLead: %v", err)
	}
	if err := db.Create(&otherLead).Error; err != nil {
		t.Fatalf("create otherLead: %v", err)
	}

	dealA := models.LeadProduct{LeadID: sharedLead.ID, DealNumber: 1, OwnerUserID: &empA.ID, ProductName: "Rice A", EstimatedUnitCost: 10, TargetPrice: 15, EstimatedQty: 100}
	dealB := models.LeadProduct{LeadID: sharedLead.ID, DealNumber: 2, OwnerUserID: &empB.ID, ProductName: "Wheat B", EstimatedUnitCost: 20, TargetPrice: 30, EstimatedQty: 50}
	dealBDeleted := models.LeadProduct{LeadID: sharedLead.ID, DealNumber: 3, OwnerUserID: &empB.ID, ProductName: "Deleted B"}
	dealADeleted := models.LeadProduct{LeadID: sharedLead.ID, DealNumber: 4, OwnerUserID: &empA.ID, ProductName: "Deleted A"}
	for _, d := range []*models.LeadProduct{&dealA, &dealB, &dealBDeleted, &dealADeleted} {
		if err := db.Create(d).Error; err != nil {
			t.Fatalf("create deal %s: %v", d.ProductName, err)
		}
	}
	_ = db.Create(&models.DealCosts{ProductID: dealA.ID, CostOfGoods: 1000}).Error
	_ = db.Create(&models.ProductDocument{ProductID: dealA.ID, FileName: "bl.pdf", FilePath: "x", Stage: 5}).Error
	_ = db.Create(&models.DealActivity{ProductID: dealA.ID, SeqNo: 1, ActivityType: "CALL", Summary: "call", RecordedAt: now}).Error
	_ = db.Delete(&dealBDeleted).Error
	_ = db.Delete(&dealADeleted).Error
	_ = db.Delete(&otherLead).Error

	res := authz.NewResolver(db)
	sEmpA, err := res.Resolve(f1, empA.ID, "employee")
	if err != nil {
		t.Fatalf("resolve empA: %v", err)
	}
	sEmpB, err := res.Resolve(f1, empB.ID, "employee")
	if err != nil {
		t.Fatalf("resolve empB: %v", err)
	}
	sOwner, err := res.Resolve(f1, owner.ID, "firm_owner")
	if err != nil {
		t.Fatalf("resolve owner: %v", err)
	}

	// 1. FindAllScoped: empB sees sharedLead with ONLY dealB (no dealA leak!)
	leadsB, err := repo.FindAllScoped(sEmpB)
	if err != nil {
		t.Fatalf("FindAllScoped empB: %v", err)
	}
	if len(leadsB) != 1 || leadsB[0].ID != sharedLead.ID {
		t.Fatalf("expected only sharedLead for empB, got %+v", leadsB)
	}
	if len(leadsB[0].Products) != 1 || leadsB[0].Products[0].ID != dealB.ID {
		t.Fatalf("expected only dealB in sharedLead.Products for empB, got %+v", leadsB[0].Products)
	}

	// 2. FindAllScoped: empA has HideCosts=true -> Costs MUST NOT preload, Documents MUST preload
	leadsA, err := repo.FindAllScoped(sEmpA)
	if err != nil {
		t.Fatalf("FindAllScoped empA: %v", err)
	}
	if len(leadsA) != 1 || len(leadsA[0].Products) != 1 || leadsA[0].Products[0].ID != dealA.ID {
		t.Fatalf("expected only dealA for empA, got %+v", leadsA)
	}
	if leadsA[0].Products[0].Costs.ID != 0 {
		t.Fatalf("expected costs withheld for empA, got %+v", leadsA[0].Products[0].Costs)
	}
	if len(leadsA[0].Products[0].Documents) != 1 {
		t.Fatalf("expected document preloaded for empA, got %d", len(leadsA[0].Products[0].Documents))
	}

	// 3. FindAllForContactsScoped + FindAllMinimalScoped
	contactsB, err := repo.FindAllForContactsScoped(sEmpB)
	if err != nil || len(contactsB) != 1 || len(contactsB[0].Products) != 1 || contactsB[0].Products[0].ID != dealB.ID {
		t.Fatalf("FindAllForContactsScoped empB failed: %+v err=%v", contactsB, err)
	}
	minB, err := repo.FindAllMinimalScoped(sEmpB)
	if err != nil || len(minB) != 1 || minB[0].ID != sharedLead.ID {
		t.Fatalf("FindAllMinimalScoped empB failed: %+v err=%v", minB, err)
	}

	// 4. FindByIDScoped: owner sees both active deals AND costs
	leadOwner, err := repo.FindByIDScoped(sOwner, sharedLead.ID)
	if err != nil {
		t.Fatalf("FindByIDScoped owner: %v", err)
	}
	if len(leadOwner.Products) != 2 {
		t.Fatalf("expected 2 active deals for owner, got %d", len(leadOwner.Products))
	}
	foundCost := false
	for _, p := range leadOwner.Products {
		if p.ID == dealA.ID && p.Costs.CostOfGoods == 1000 {
			foundCost = true
		}
	}
	if !foundCost {
		t.Fatalf("expected owner to receive Costs for dealA")
	}

	// 5. ResolveDealRefScoped
	if _, err := repo.ResolveDealRefScoped(sEmpA, dealB.PublicID); err == nil {
		t.Fatalf("empA must not resolve dealB")
	}
	if ref, err := repo.ResolveDealRefScoped(sEmpA, dealA.PublicID); err != nil || ref.DealID != dealA.ID {
		t.Fatalf("empA resolve dealA failed: %+v err=%v", ref, err)
	}

	// 6. ListLeadDealsPageScoped: empA sees AllCount=1, ArchivedCount=1 (NOT dealB / dealBDeleted)
	pageA, err := repo.ListLeadDealsPageScoped(sEmpA, sharedLead.ID, "all", "", 1, 8)
	if err != nil {
		t.Fatalf("ListLeadDealsPageScoped empA: %v", err)
	}
	if pageA.AllCount != 1 || pageA.ArchivedCount != 1 || len(pageA.Items) != 1 || pageA.Items[0].ID != dealA.ID {
		t.Fatalf("unexpected pageA: %+v", pageA)
	}

	// 7. FindAllDeletedScoped + GetArchiveItemsScoped
	delA, err := repo.FindAllDeletedScoped(sEmpA)
	if err != nil || len(delA) != 0 {
		t.Fatalf("empA must not see empB deleted lead: %+v err=%v", delA, err)
	}
	delOwner, err := repo.FindAllDeletedScoped(sOwner)
	if err != nil || len(delOwner) != 1 || delOwner[0].ID != otherLead.ID {
		t.Fatalf("owner expected otherLead deleted: %+v err=%v", delOwner, err)
	}
	archA, err := repo.GetArchiveItemsScoped(sEmpA)
	if err != nil || len(archA) != 1 || archA[0].ID != dealADeleted.ID {
		t.Fatalf("empA archive expected only dealADeleted: %+v err=%v", archA, err)
	}
	archOwner, err := repo.GetArchiveItemsScoped(sOwner)
	if err != nil || len(archOwner) != 3 {
		t.Fatalf("owner archive expected 3 items (otherLead + 2 deleted deals), got %+v err=%v", archOwner, err)
	}
}
