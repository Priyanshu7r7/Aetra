package governance

import (
	"testing"

	"exim-backend/internal/models"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestFindDirectManagerID_UsesManagerIDNotCreatedByID(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.User{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	owner := models.User{Name: "Owner", Email: "o@esc.test", Role: "firm_owner"}
	_ = db.Create(&owner).Error
	mgr := models.User{Name: "Mgr", Email: "m@esc.test", Role: "manager", FirmID: &owner.ID, CreatedByID: &owner.ID, ManagerID: &owner.ID}
	_ = db.Create(&mgr).Error
	// Created by Owner, explicitly reports to Mgr.
	emp := models.User{Name: "Emp", Email: "e@esc.test", Role: "employee", FirmID: &owner.ID, CreatedByID: &owner.ID, ManagerID: &mgr.ID}
	_ = db.Create(&emp).Error

	if got := findDirectManagerID(db, emp.ID); got != mgr.ID {
		t.Fatalf("expected SLA escalation manager_id=%d (not created_by_id=%d), got %d", mgr.ID, owner.ID, got)
	}
}
