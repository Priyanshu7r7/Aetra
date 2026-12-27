package handler

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"exim-backend/internal/middleware"
	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestArchiveAudit_EmployeeRequiresReasonNotifiesOwnersAndBlocksPermanentDelete(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.User{}, &models.Lead{}, &models.LeadProduct{}, &models.Notification{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	owner := models.User{Name: "Owner User", Email: "owner@test.com", Role: "firm_owner", PasswordHash: "x"}
	_ = db.Create(&owner).Error
	fid := owner.ID
	mgr := models.User{Name: "Manager User", Email: "mgr@test.com", Role: "manager", FirmID: &fid, PasswordHash: "x"}
	emp := models.User{Name: "Emp User", Email: "emp@test.com", Role: "employee", FirmID: &fid, PasswordHash: "x"}
	_ = db.Create(&mgr).Error
	_ = db.Create(&emp).Error

	lead := models.Lead{FirmID: fid, UserID: owner.ID, ContactName: "Fake Spam Buyer", Status: "potential", MobileNo: "000", CurrentPlatform: "Email"}
	_ = db.Create(&lead).Error

	leadRepo := repository.NewLeadRepository(db)
	leadSvc := service.NewLeadService(leadRepo, nil, nil, nil, nil, nil, nil, nil, nil)
	h := NewLeadHandler(leadSvc)

	// 1. Employee bulk-delete WITHOUT reason -> 400
	wNoReason := httptest.NewRecorder()
	cNoReason, _ := gin.CreateTestContext(wNoReason)
	cNoReason.Request, _ = http.NewRequest("POST", "/api/leads/bulk-delete", bytes.NewReader([]byte(`{"ids":[`+strconv.Itoa(int(lead.ID))+`]}`)))
	cNoReason.Request.Header.Set("Content-Type", "application/json")
	cNoReason.Set("user_id", emp.ID)
	cNoReason.Set("firm_id", fid)
	cNoReason.Set("role", "employee")
	h.BulkDelete(cNoReason)
	if wNoReason.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when employee omits reason, got %d (%s)", wNoReason.Code, wNoReason.Body.String())
	}

	// 2. Employee bulk-delete WITH reason -> 200, writes metadata, notifies owner & manager (NOT employee)
	wOK := httptest.NewRecorder()
	cOK, _ := gin.CreateTestContext(wOK)
	cOK.Request, _ = http.NewRequest("POST", "/api/leads/bulk-delete", bytes.NewReader([]byte(`{"ids":[`+strconv.Itoa(int(lead.ID))+`],"reason":"Fake spam inquiry"}`)))
	cOK.Request.Header.Set("Content-Type", "application/json")
	cOK.Set("user_id", emp.ID)
	cOK.Set("firm_id", fid)
	cOK.Set("role", "employee")
	h.BulkDelete(cOK)
	if wOK.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", wOK.Code, wOK.Body.String())
	}

	items, err := leadRepo.GetArchiveItems(fid)
	if err != nil || len(items) != 1 {
		t.Fatalf("expected 1 archive item, got %d err=%v", len(items), err)
	}
	if items[0].DeletedByName != "Emp User" || items[0].DeleteReason != "Fake spam inquiry" {
		t.Fatalf("unexpected archive metadata: %+v", items[0])
	}

	var notifs []models.Notification
	db.Where("type = 'item_archived'").Find(&notifs)
	if len(notifs) != 2 {
		t.Fatalf("expected 2 notifications (owner + manager), got %d", len(notifs))
	}
	for _, n := range notifs {
		if n.UserID == emp.ID {
			t.Fatalf("actor should not notify themselves")
		}
	}

	// 3. Permanent delete route guard blocks manager & employee (403)
	r := gin.New()
	r.DELETE("/api/leads/:id/permanent", func(c *gin.Context) {
		c.Set("role", c.GetHeader("X-Test-Role"))
		c.Next()
	}, middleware.RequireRole("firm_owner", "individual", "super_admin"), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	for _, role := range []string{"manager", "employee"} {
		req := httptest.NewRequest("DELETE", "/api/leads/1/permanent", nil)
		req.Header.Set("X-Test-Role", role)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for %s on permanent delete, got %d", role, w.Code)
		}
	}

	// 4. Restore clears audit fields
	if err := leadRepo.Restore(fid, lead.ID); err != nil {
		t.Fatalf("restore failed: %v", err)
	}
	var restored models.Lead
	db.First(&restored, lead.ID)
	if restored.DeletedByName != "" || restored.DeleteReason != "" || restored.DeletedByUserID != nil {
		t.Fatalf("expected cleared archive metadata after restore, got %+v", restored)
	}
}
