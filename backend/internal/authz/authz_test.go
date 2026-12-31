package authz

import (
	"slices"
	"testing"
	"time"

	"exim-backend/internal/models"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupAuthzTestDB(t *testing.T) *gorm.DB {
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
		&models.GeneratedDocument{},
		&models.Shipment{},
		&models.DealActivity{},
		&models.DealNoteEntry{},
		&models.LeadNoteEntry{},
		&models.DealCommitment{},
		&models.LeadKybDocument{},
		&models.SanctionsScreeningLog{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	// SQLite AutoMigrate creates a single-column UNIQUE index on shipments.firm_id
	// because only FirmID carries the uniqueIndex tag; mirror live Postgres composite index.
	_ = db.Exec("DROP INDEX IF EXISTS idx_shipments_firm_bl").Error
	if err := db.Exec("CREATE UNIQUE INDEX idx_shipments_firm_bl ON shipments (firm_id, bl_number)").Error; err != nil {
		t.Fatalf("recreate composite shipment index: %v", err)
	}
	return db
}

func uPtr(v uint) *uint { return &v }

func TestResolver_HierarchyCycleSafetyCacheAndModes(t *testing.T) {
	db := setupAuthzTestDB(t)

	owner1 := models.User{Name: "Owner 1", Email: "o1@t.com", Role: "firm_owner", PasswordHash: "x"}
	owner2 := models.User{Name: "Owner 2", Email: "o2@t.com", Role: "firm_owner", PasswordHash: "x"}
	_ = db.Create(&owner1).Error
	_ = db.Create(&owner2).Error

	f1, f2 := owner1.ID, owner2.ID
	_ = db.Create(&models.FirmProfile{UserID: f1, CompanyName: "Firm 1", DealVisibilityMode: VisibilityTeamPrivate, HideCostsFromEmployees: true}).Error
	_ = db.Create(&models.FirmProfile{UserID: f2, CompanyName: "Firm 2", DealVisibilityMode: VisibilityOpen, HideCostsFromEmployees: false}).Error

	mgrA := models.User{Name: "Mgr A", Email: "ma@t.com", Role: "manager", FirmID: &f1, CreatedByID: &f1, ManagerID: &f1, PasswordHash: "x"}
	mgrB := models.User{Name: "Mgr B", Email: "mb@t.com", Role: "manager", FirmID: &f1, CreatedByID: &f1, ManagerID: &f1, PasswordHash: "x"}
	_ = db.Create(&mgrA).Error
	_ = db.Create(&mgrB).Error

	empA1 := models.User{Name: "Emp A1", Email: "ea1@t.com", Role: "employee", FirmID: &f1, CreatedByID: &mgrA.ID, ManagerID: &mgrA.ID, PasswordHash: "x"}
	empA2 := models.User{Name: "Emp A2", Email: "ea2@t.com", Role: "employee", FirmID: &f1, CreatedByID: &empA1.ID, ManagerID: &empA1.ID, PasswordHash: "x"} // 2nd-level child
	empB1 := models.User{Name: "Emp B1", Email: "eb1@t.com", Role: "employee", FirmID: &f1, CreatedByID: &mgrB.ID, ManagerID: &mgrB.ID, PasswordHash: "x"}
	_ = db.Create(&empA1).Error
	_ = db.Create(&empA2).Error
	_ = db.Create(&empB1).Error

	// Inject corrupted cycle: mgrA.manager_id = empA2.ID -> BFS MUST terminate cleanly!
	_ = db.Model(&models.User{}).Where("id = ?", mgrA.ID).Update("manager_id", empA2.ID).Error
	// Stray buyer row referencing mgrA must never enter mgrA's AllowedUserIDs.
	strayBuyer := models.User{Name: "Stray Buyer", Email: "sb@t.com", Role: "buyer", FirmID: &f1, CreatedByID: &mgrA.ID, PasswordHash: "x"}
	_ = db.Create(&strayBuyer).Error

	res := NewResolver(db)

	// 1. Owner sees entire firm & costs
	sOwner, err := res.Resolve(f1, owner1.ID, "firm_owner")
	if err != nil || !sOwner.Unrestricted || !sOwner.CanViewCosts() || !sOwner.CanAccessUser(empB1.ID) {
		t.Fatalf("unexpected owner scope: %+v err=%v", sOwner, err)
	}

	// 2. Manager A sees self + empA1 + empA2 (multi-level BFS, cycle-safe), NOT mgrB/empB1
	sMgrA, err := res.Resolve(f1, mgrA.ID, "manager")
	if err != nil {
		t.Fatalf("resolve mgrA: %v", err)
	}
	wantMgrA := []uint{mgrA.ID, empA1.ID, empA2.ID}
	slices.Sort(wantMgrA)
	if !slices.Equal(sMgrA.AllowedUserIDs, wantMgrA) {
		t.Fatalf("mgrA allowed=%v want=%v", sMgrA.AllowedUserIDs, wantMgrA)
	}
	if sMgrA.CanAccessUser(empB1.ID) || sMgrA.CanAccessUser(mgrB.ID) || !sMgrA.CanViewCosts() {
		t.Fatalf("mgrA leaked sibling or wrongly lost costs: %+v", sMgrA)
	}

	// 3. Employee A1 sees ONLY self and loses cost access when hide_costs_from_employees = true
	sEmpA1, err := res.Resolve(f1, empA1.ID, "employee")
	if err != nil {
		t.Fatalf("resolve empA1: %v", err)
	}
	if !slices.Equal(sEmpA1.AllowedUserIDs, []uint{empA1.ID}) || sEmpA1.CanViewCosts() || sEmpA1.CanAccessUser(empA2.ID) {
		t.Fatalf("unexpected empA1 scope: %+v", sEmpA1)
	}

	// 4. Policy flip cached until InvalidateFirm
	_ = db.Model(&models.FirmProfile{}).Where("user_id = ?", f1).Update("deal_visibility_mode", VisibilityOpen).Error
	sStillCached, _ := res.Resolve(f1, empA1.ID, "employee")
	if sStillCached.Unrestricted {
		t.Fatalf("expected cached restricted scope before InvalidateFirm")
	}
	res.InvalidateFirm(f1)
	sAfterInv, _ := res.Resolve(f1, empA1.ID, "employee")
	if !sAfterInv.Unrestricted {
		t.Fatalf("expected open scope after InvalidateFirm, got %+v", sAfterInv)
	}

	// 5. Buyer & empty identity fail closed
	sBuyer, _ := res.Resolve(f1, 99, "buyer")
	if !sBuyer.IsDenied() || sBuyer.CanAccessUser(empA1.ID) {
		t.Fatalf("buyer must fail closed: %+v", sBuyer)
	}
	if _, err := res.Resolve(0, empA1.ID, "employee"); err == nil {
		t.Fatalf("missing firmID must return error")
	}
	emptyScope := NewRestrictedScope(f1, empA1.ID, "employee", VisibilityTeamPrivate, true, nil)
	if !emptyScope.IsDenied() || emptyScope.CanViewCosts() {
		t.Fatalf("empty restricted scope must be denied")
	}
	// Unknown non-empty mode must fail closed to team_private.
	if got := normalizeMode("unexpected_mode"); got != VisibilityTeamPrivate {
		t.Fatalf("unknown mode got %q want %q", got, VisibilityTeamPrivate)
	}

	// Soft-deleted manager must fail closed (IsDenied == true) in BOTH open and team_private modes.
	_ = db.Delete(&mgrB).Error
	res.InvalidateFirm(f1)
	sDeletedMgrOpen, err := res.Resolve(f1, mgrB.ID, "manager")
	if err != nil || !sDeletedMgrOpen.IsDenied() || sDeletedMgrOpen.CanAccessUser(mgrB.ID) {
		t.Fatalf("soft-deleted manager in open mode must be denied, got %+v err=%v", sDeletedMgrOpen, err)
	}
	_ = db.Model(&models.FirmProfile{}).Where("user_id = ?", f1).Update("deal_visibility_mode", VisibilityTeamPrivate).Error
	res.InvalidateFirm(f1)
	sDeletedMgrPriv, err := res.Resolve(f1, mgrB.ID, "manager")
	if err != nil || !sDeletedMgrPriv.IsDenied() || sDeletedMgrPriv.CanAccessUser(mgrB.ID) {
		t.Fatalf("soft-deleted manager in team_private mode must be denied, got %+v err=%v", sDeletedMgrPriv, err)
	}
	// Stale JWT with wrong role must fail closed immediately.
	sRoleMismatch, err := res.Resolve(f1, empA1.ID, "manager")
	if err != nil || !sRoleMismatch.IsDenied() {
		t.Fatalf("role-mismatched JWT must be denied, got %+v err=%v", sRoleMismatch, err)
	}
	// super_admin with missing userID, non-admin account, or soft-deleted admin must fail closed.
	if _, err := res.Resolve(0, 0, "super_admin"); err == nil {
		t.Fatalf("super_admin with userID=0 must return error")
	}
	sFakeAdmin, err := res.Resolve(0, owner1.ID, "super_admin")
	if err != nil || !sFakeAdmin.IsDenied() || sFakeAdmin.IsSuperAdmin {
		t.Fatalf("non-admin claiming super_admin must be denied, got %+v err=%v", sFakeAdmin, err)
	}
	admin := models.User{Name: "Admin", Email: "admin@t.com", Role: "super_admin", PasswordHash: "x"}
	_ = db.Create(&admin).Error
	sRealAdmin, err := res.Resolve(0, admin.ID, "super_admin")
	if err != nil || !sRealAdmin.IsSuperAdmin || sRealAdmin.IsDenied() {
		t.Fatalf("active super_admin must succeed, got %+v err=%v", sRealAdmin, err)
	}
	_ = db.Delete(&admin).Error
	sDelAdmin, err := res.Resolve(0, admin.ID, "super_admin")
	if err != nil || !sDelAdmin.IsDenied() || sDelAdmin.IsSuperAdmin {
		t.Fatalf("soft-deleted super_admin must be denied, got %+v err=%v", sDelAdmin, err)
	}

	// InvalidateFirm bumps firmGen; cache entry must not survive invalidation.
	genBefore := res.firmGen[f1]
	res.InvalidateFirm(f1)
	if res.firmGen[f1] <= genBefore {
		t.Fatalf("expected firmGen increment on InvalidateFirm")
	}
	globBefore := res.globalGen
	res.InvalidateAll()
	if res.globalGen <= globBefore {
		t.Fatalf("expected globalGen increment on InvalidateAll")
	}
}

func TestResourceChecksAndSharedLeadScope(t *testing.T) {
	db := setupAuthzTestDB(t)
	now := time.Now().UTC()

	owner1 := models.User{Name: "O1", Email: "o1@t.com", Role: "firm_owner", PasswordHash: "x"}
	owner2 := models.User{Name: "O2", Email: "o2@t.com", Role: "firm_owner", PasswordHash: "x"}
	_ = db.Create(&owner1).Error
	_ = db.Create(&owner2).Error
	f1, f2 := owner1.ID, owner2.ID
	_ = db.Create(&models.FirmProfile{UserID: f1, DealVisibilityMode: VisibilityTeamPrivate}).Error

	mgrA := models.User{Name: "MA", Email: "ma@t.com", Role: "manager", FirmID: &f1, CreatedByID: &f1, ManagerID: &f1, PasswordHash: "x"}
	mgrB := models.User{Name: "MB", Email: "mb@t.com", Role: "manager", FirmID: &f1, CreatedByID: &f1, ManagerID: &f1, PasswordHash: "x"}
	_ = db.Create(&mgrA).Error
	_ = db.Create(&mgrB).Error
	empA1 := models.User{Name: "EA1", Email: "ea1@t.com", Role: "employee", FirmID: &f1, CreatedByID: &mgrA.ID, ManagerID: &mgrA.ID, PasswordHash: "x"}
	empB1 := models.User{Name: "EB1", Email: "eb1@t.com", Role: "employee", FirmID: &f1, CreatedByID: &mgrB.ID, ManagerID: &mgrB.ID, PasswordHash: "x"}
	_ = db.Create(&empA1).Error
	_ = db.Create(&empB1).Error

	// Shared lead owned by empA1, containing deal1 (empA1) and deal2 (reassigned to empB1!)
	sharedLead := models.Lead{FirmID: f1, UserID: empA1.ID, ContactName: "Shared Buyer", MobileNo: "1", CurrentPlatform: "Email"}
	_ = db.Create(&sharedLead).Error
	deal1 := models.LeadProduct{LeadID: sharedLead.ID, DealNumber: 1, OwnerUserID: uPtr(empA1.ID), ProductName: "Deal A1"}
	deal2 := models.LeadProduct{LeadID: sharedLead.ID, DealNumber: 2, OwnerUserID: uPtr(empB1.ID), ProductName: "Deal B1"}
	_ = db.Create(&deal1).Error
	_ = db.Create(&deal2).Error

	doc1 := models.ProductDocument{ProductID: deal1.ID, FileName: "bl.pdf", FilePath: "x", Stage: 5}
	doc2 := models.ProductDocument{ProductID: deal2.ID, FileName: "bl2.pdf", FilePath: "x", Stage: 5}
	_ = db.Create(&doc1).Error
	_ = db.Create(&doc2).Error

	gen1 := models.GeneratedDocument{ProductID: deal1.ID, DocType: "SPA", DocNumber: "SPA-1", DocData: "{}"}
	gen2 := models.GeneratedDocument{ProductID: deal2.ID, DocType: "SPA", DocNumber: "SPA-2", DocData: "{}"}
	_ = db.Create(&gen1).Error
	_ = db.Create(&gen2).Error

	ship1 := models.Shipment{FirmID: f1, ProductID: uPtr(deal1.ID), BlNumber: "BL1", CreatedAt: now}
	ship2 := models.Shipment{FirmID: f1, ProductID: uPtr(deal2.ID), BlNumber: "BL2", CreatedAt: now}
	if err := db.Create(&ship1).Error; err != nil {
		t.Fatalf("create ship1: %v", err)
	}
	if err := db.Create(&ship2).Error; err != nil {
		t.Fatalf("create ship2: %v", err)
	}

	act1 := models.DealActivity{ProductID: deal1.ID, SeqNo: 1, ActivityType: "CALL", Summary: "a", RecordedAt: now}
	note1 := models.DealNoteEntry{ProductID: deal1.ID, FirmID: f1, Body: "n1"}
	bNote := models.LeadNoteEntry{LeadID: sharedLead.ID, FirmID: f1, Body: "bn1"}
	comm1 := models.DealCommitment{ProductID: deal1.ID, FirmID: f1, Title: "Follow up", DueAt: now}
	kyb1 := models.LeadKybDocument{LeadID: sharedLead.ID, FirmID: f1, DocType: "TAX", FilePath: "x"}
	log2 := models.SanctionsScreeningLog{DealID: uPtr(deal2.ID), LeadID: uPtr(sharedLead.ID), EntityName: "X", EntityType: "BANK", Result: "CLEAR", ScreenedAt: now}
	for _, rec := range []any{&act1, &note1, &bNote, &comm1, &kyb1, &log2} {
		if err := db.Create(rec).Error; err != nil {
			t.Fatalf("create fixture %T: %v", rec, err)
		}
	}

	res := NewResolver(db)
	sEmpA1, _ := res.Resolve(f1, empA1.ID, "employee")
	sEmpB1, _ := res.Resolve(f1, empB1.ID, "employee")
	sMgrA, _ := res.Resolve(f1, mgrA.ID, "manager")
	sOwner2, _ := res.Resolve(f2, owner2.ID, "firm_owner")

	// Shared-lead: empB1 owns deal2 so MUST see sharedLead header, yet ONLY deal2!
	var visibleLeads []models.Lead
	if err := ApplySharedLeadScope(db.Table("leads l"), sEmpB1, "l").Find(&visibleLeads).Error; err != nil || len(visibleLeads) != 1 {
		t.Fatalf("expected empB1 to see sharedLead once, got %d err=%v", len(visibleLeads), err)
	}
	var visibleDealsB []models.LeadProduct
	if err := ApplyDealScope(db.Table("lead_products lp").Joins("JOIN leads l ON l.id = lp.lead_id"), sEmpB1, "l", "lp").Find(&visibleDealsB).Error; err != nil || len(visibleDealsB) != 1 || visibleDealsB[0].ID != deal2.ID {
		t.Fatalf("expected empB1 to see ONLY deal2, got %+v err=%v", visibleDealsB, err)
	}

	// Resource-level checks
	assertAccess := func(name string, ok bool, err error, want bool) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s unexpected err: %v", name, err)
		}
		if ok != want {
			t.Fatalf("%s got %v want %v", name, ok, want)
		}
	}

	ok, err := CanAccessDocument(db, sEmpA1, doc1.ID)
	assertAccess("empA1 doc1", ok, err, true)
	ok, err = CanAccessDocument(db, sEmpA1, doc2.ID)
	assertAccess("empA1 doc2", ok, err, false)

	ok, err = CanAccessGeneratedDoc(db, sEmpA1, gen1.ID)
	assertAccess("empA1 gen1", ok, err, true)
	ok, err = CanAccessGeneratedDoc(db, sEmpA1, gen2.ID)
	assertAccess("empA1 gen2", ok, err, false)

	ok, err = CanAccessShipment(db, sEmpA1, ship1.ID)
	assertAccess("empA1 ship1", ok, err, true)
	ok, err = CanAccessShipment(db, sEmpA1, ship2.ID)
	assertAccess("empA1 ship2", ok, err, false)

	ok, err = CanAccessActivity(db, sEmpA1, act1.ID)
	assertAccess("empA1 act1", ok, err, true)
	ok, err = CanAccessActivity(db, sEmpB1, act1.ID)
	assertAccess("empB1 act1", ok, err, false)

	ok, err = CanAccessNote(db, sEmpA1, note1.ID)
	assertAccess("empA1 note1", ok, err, true)
	ok, err = CanAccessNote(db, sEmpB1, note1.ID)
	assertAccess("empB1 note1", ok, err, false)

	ok, err = CanAccessBuyerNote(db, sEmpB1, bNote.ID)
	assertAccess("empB1 shared buyer note", ok, err, true)
	ok, err = CanAccessBuyerNote(db, sOwner2, bNote.ID)
	assertAccess("firm2 buyer note", ok, err, false)

	ok, err = CanAccessCommitment(db, sEmpA1, comm1.ID)
	assertAccess("empA1 comm1", ok, err, true)
	ok, err = CanAccessCommitment(db, sEmpB1, comm1.ID)
	assertAccess("empB1 comm1", ok, err, false)

	ok, err = CanAccessKybDoc(db, sEmpB1, kyb1.ID)
	assertAccess("empB1 shared kyb", ok, err, true)
	ok, err = CanAccessKybDoc(db, sOwner2, kyb1.ID)
	assertAccess("firm2 kyb", ok, err, false)

	ok, err = CanAccessScreeningLog(db, sEmpA1, log2.ID)
	assertAccess("empA1 log2", ok, err, false)
	ok, err = CanAccessScreeningLog(db, sEmpB1, log2.ID)
	assertAccess("empB1 log2", ok, err, true)

	// Reassign target checks: mgrA can reassign to empA1, NOT empB1, NOT firm2 owner!
	ok, err = CanReassignTarget(db, sMgrA, empA1.ID)
	assertAccess("mgrA reassign empA1", ok, err, true)
	ok, err = CanReassignTarget(db, sMgrA, empB1.ID)
	assertAccess("mgrA reassign empB1", ok, err, false)
	ok, err = CanReassignTarget(db, sMgrA, owner2.ID)
	assertAccess("mgrA reassign owner2", ok, err, false)
	ok, err = CanReassignTarget(db, sEmpA1, empA1.ID)
	assertAccess("empA1 cannot reassign", ok, err, false)

	// Reassign target must reject buyer accounts even if firm_id happens to match.
	buyerSameFirm := models.User{Name: "Buyer", Email: "buyer@t.com", Role: "buyer", FirmID: &f1, PasswordHash: "x"}
	if err := db.Create(&buyerSameFirm).Error; err != nil {
		t.Fatalf("create buyer: %v", err)
	}
	sOwner1, _ := res.Resolve(f1, owner1.ID, "firm_owner")
	ok, err = CanReassignTarget(db, sOwner1, buyerSameFirm.ID)
	assertAccess("owner cannot reassign to buyer", ok, err, false)

	// Corrupt cross-firm shipment -> deal link must be blocked in restricted mode.
	leadFirm2 := models.Lead{FirmID: f2, UserID: owner2.ID, ContactName: "F2 Buyer", MobileNo: "2", CurrentPlatform: "Email"}
	if err := db.Create(&leadFirm2).Error; err != nil {
		t.Fatalf("create leadFirm2: %v", err)
	}
	dealFirm2 := models.LeadProduct{LeadID: leadFirm2.ID, DealNumber: 1, OwnerUserID: uPtr(empA1.ID), ProductName: "Corrupt Cross-Firm"}
	if err := db.Create(&dealFirm2).Error; err != nil {
		t.Fatalf("create dealFirm2: %v", err)
	}
	corruptShip := models.Shipment{FirmID: f1, ProductID: uPtr(dealFirm2.ID), BlNumber: "BL-CORRUPT", CreatedAt: now}
	if err := db.Create(&corruptShip).Error; err != nil {
		t.Fatalf("create corruptShip: %v", err)
	}
	ok, err = CanAccessShipment(db, sEmpA1, corruptShip.ID)
	assertAccess("empA1 corrupt cross-firm shipment", ok, err, false)
}
