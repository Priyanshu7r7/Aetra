package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"exim-backend/internal/authz"
	"exim-backend/internal/models"
	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
)

func TestActivityFeed_PaginationIsolationAndValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, _ := setupPhase2DB(t)
	_ = db.AutoMigrate(&models.DealActivity{})

	owner := models.User{Name: "Owner", Email: "o@af.test", Role: "firm_owner"}
	db.Create(&owner)
	empA := models.User{Name: "Alice", Email: "a@af.test", Role: "employee", FirmID: &owner.ID}
	empB := models.User{Name: "Bob", Email: "b@af.test", Role: "employee", FirmID: &owner.ID}
	db.Create(&empA)
	db.Create(&empB)

	leadA := models.Lead{FirmID: owner.ID, UserID: empA.ID, ContactName: "Buyer A", OrganizationName: "Org A"}
	leadB := models.Lead{FirmID: owner.ID, UserID: empB.ID, ContactName: "Buyer B", OrganizationName: "Org B"}
	db.Create(&leadA)
	db.Create(&leadB)

	dealA := models.LeadProduct{LeadID: leadA.ID, FirmID: owner.ID, OwnerUserID: &empA.ID, DealNumber: 1, ProductName: "Rice", PipelineStage: 1}
	dealB := models.LeadProduct{LeadID: leadB.ID, FirmID: owner.ID, OwnerUserID: &empB.ID, DealNumber: 2, ProductName: "Steel", PipelineStage: 2}
	db.Create(&dealA)
	db.Create(&dealB)

	t0 := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	db.Create(&models.DealActivity{
		ProductID: dealA.ID, SeqNo: 1, EventClass: models.EventClassSystemDiff, ActivityType: "Field Revision",
		ActorUserID: empA.ID, ActorName: "Alice", ActorRole: "employee", Summary: "Alice updated 2 regulated deal fields (Gross Weight, Unit Cost)",
		DiffJSON:   `[{"field":"gross_weight","label":"Gross Weight","old":"0","new":"450"},{"field":"estimated_unit_cost","label":"Unit Cost","old":"10","new":"12"}]`,
		Status:     "ACTIVE", RecordedAt: t0.Add(1 * time.Minute),
	})
	db.Create(&models.DealActivity{
		ProductID: dealA.ID, SeqNo: 2, EventClass: models.EventClassSystemDiff, ActivityType: "Field Revision",
		ActorUserID: empA.ID, ActorName: "Alice", ActorRole: "employee", Summary: "Updated cost only",
		DiffJSON:   `[{"field":"estimated_unit_cost","label":"Unit Cost","old":"12","new":"15"}]`,
		Status:     "ACTIVE", RecordedAt: t0.Add(2 * time.Minute),
	})
	db.Create(&models.DealActivity{
		ProductID: dealB.ID, SeqNo: 1, EventClass: "GOVERNANCE_APPROVAL", ActivityType: "approval_approved",
		ActorUserID: owner.ID, ActorName: "Owner", ActorRole: "firm_owner", Summary: "Approval approved",
		DiffJSON:   `{"kind":"four_eyes_decision","approval_id":77,"entity_type":"generated_doc","decision":"APPROVED","maker_user_id":` + `3` + `,"maker_name":"Bob","maker_role":"employee","checker_name":"Owner","checker_role":"firm_owner"}`,
		Status:     "ACTIVE", RecordedAt: t0.Add(3 * time.Minute),
	})
	// Automatic background events MUST NEVER leak into the human Recent Team Activity feed.
	db.Create(&models.DealActivity{
		ProductID: dealA.ID, SeqNo: 3, EventClass: models.EventClassComplianceAudit, ActivityType: "Sanctions Screening",
		SourceEngine: "SANCTIONS_ENGINE", ActorUserID: 0, ActorName: "System Engine", ActorRole: "system",
		Summary: "Auto screening CLEAR -> POSSIBLE", Status: "ACTIVE", RecordedAt: t0.Add(4 * time.Minute),
	})
	db.Create(&models.DealActivity{
		ProductID: dealA.ID, SeqNo: 4, EventClass: models.EventClassComplianceAudit, ActivityType: "Sanctions Screening",
		SourceEngine: "SANCTIONS_ENGINE", ActorUserID: owner.ID, ActorName: "Owner", ActorRole: "firm_owner",
		Summary: "Engine-sourced event with user ID must still be blocked", Status: "ACTIVE", RecordedAt: t0.Add(5 * time.Minute),
	})
	db.Create(&models.DealActivity{
		ProductID: dealA.ID, SeqNo: 5, EventClass: models.EventClassSystemDiff, ActivityType: "Field Revision",
		SourceEngine: "PRODUCT_ENGINE", ActorUserID: owner.ID, ActorName: "Authorized User", ActorRole: "firm_owner",
		Summary: "Legacy placeholder actor must be blocked", Status: "ACTIVE", RecordedAt: t0.Add(6 * time.Minute),
	})
	// Manual human-initiated screening MUST appear cleanly.
	db.Create(&models.DealActivity{
		ProductID: dealA.ID, SeqNo: 6, EventClass: models.EventClassComplianceAudit, ActivityType: "Manual Screening",
		SourceEngine: "USER_UI", ActorUserID: empA.ID, ActorName: "Alice", ActorRole: "employee",
		Summary: "Alice manually screened BANK, VESSEL (CLEAR)", Status: "ACTIVE", RecordedAt: t0.Add(7 * time.Minute),
	})

	h := NewActivityFeedHandler(db)
	makeRouter := func(scope authz.AccessScope) *gin.Engine {
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("access_scope", scope)
			c.Set("user_id", scope.UserID)
			c.Set("firm_id", scope.FirmID)
			c.Set("role", scope.Role)
			c.Next()
		})
		r.GET("/api/analytics/activity", h.GetRecentActivity)
		return r
	}

	// 1. Owner paginates limit=1 first to prove page-1 Actors includes Alice from older pages too.
	ownerScope := authz.AccessScope{FirmID: owner.ID, UserID: owner.ID, Role: "firm_owner", Mode: authz.VisibilityTeamPrivate, Unrestricted: true, HideCosts: false}
	rOwner := makeRouter(ownerScope)

	wCheck := httptest.NewRecorder()
	rOwner.ServeHTTP(wCheck, httptest.NewRequest(http.MethodGet, "/api/analytics/activity?limit=1", nil))
	var pCheck service.ActivityFeedPage
	_ = json.Unmarshal(wCheck.Body.Bytes(), &pCheck)
	if len(pCheck.Items) != 1 || len(pCheck.Actors) != 2 {
		t.Fatalf("expected limit=1 page to still return both distinct actors (Alice and Owner), got items=%d actors=%+v", len(pCheck.Items), pCheck.Actors)
	}

	// Owner paginates limit=2 -> gets 2 rows + next_cursor, then page 2 -> 1 row, zero duplicates.
	w1 := httptest.NewRecorder()
	rOwner.ServeHTTP(w1, httptest.NewRequest(http.MethodGet, "/api/analytics/activity?limit=2", nil))
	if w1.Code != http.StatusOK {
		t.Fatalf("page 1 expected 200, got %d: %s", w1.Code, w1.Body.String())
	}
	var p1 service.ActivityFeedPage
	if err := json.Unmarshal(w1.Body.Bytes(), &p1); err != nil {
		t.Fatalf("decode p1: %v", err)
	}
	if len(p1.Items) != 2 || !p1.HasMore || p1.NextCursor == nil {
		t.Fatalf("expected 2 items + has_more + cursor, got %+v", p1)
	}
	if p1.Items[0].ActivityType != "Manual Screening" || p1.Items[0].ActorName != "Alice" {
		t.Fatalf("expected newest row to be Manual Screening by Alice, got %+v", p1.Items[0])
	}
	if p1.Items[1].FourEyes == nil || p1.Items[1].FourEyes.CheckerName != "Owner" {
		t.Fatalf("expected second newest row to carry Four-Eyes metadata, got %+v", p1.Items[1])
	}
	// Page 1 actors must include ALL scoped actors (Owner + Alice), even though Alice's rows are only on page 2.
	if len(p1.Actors) != 2 {
		t.Fatalf("expected 2 distinct actors on page 1 (Alice and Owner), got %+v", p1.Actors)
	}

	q2 := "/api/analytics/activity?limit=2&before_ts=" + p1.NextCursor.BeforeTS + "&before_id=" + itoaUint(p1.NextCursor.BeforeID)
	w2 := httptest.NewRecorder()
	rOwner.ServeHTTP(w2, httptest.NewRequest(http.MethodGet, q2, nil))
	if w2.Code != http.StatusOK {
		t.Fatalf("page 2 expected 200, got %d: %s", w2.Code, w2.Body.String())
	}
	var p2 service.ActivityFeedPage
	_ = json.Unmarshal(w2.Body.Bytes(), &p2)
	if len(p2.Items) != 2 || p2.HasMore {
		t.Fatalf("expected 2 items on page 2 with has_more=false, got %+v", p2)
	}
	for _, it := range append(append([]service.ActivityFeedItem{}, p1.Items...), p2.Items...) {
		if it.ActivityType == "Sanctions Screening" || it.ActorName == "System Engine" || it.ActorName == "Authorized User" {
			t.Fatalf("auto/placeholder row leaked into human activity feed: %+v", it)
		}
	}
	for _, it := range p2.Items {
		if it.ID == p1.Items[0].ID || it.ID == p1.Items[1].ID {
			t.Fatalf("duplicate item across keyset pages!")
		}
	}

	// 2. Restricted employee (team_private + HideCosts=true) sees only dealA Manual Screening + non-cost edit, blocked from Bob.
	empScope := authz.AccessScope{FirmID: owner.ID, UserID: empA.ID, Role: "employee", Mode: authz.VisibilityTeamPrivate, AllowedUserIDs: []uint{empA.ID}, HideCosts: true}
	rEmp := makeRouter(empScope)

	wEmp := httptest.NewRecorder()
	rEmp.ServeHTTP(wEmp, httptest.NewRequest(http.MethodGet, "/api/analytics/activity", nil))
	var pEmp service.ActivityFeedPage
	_ = json.Unmarshal(wEmp.Body.Bytes(), &pEmp)
	if len(pEmp.Items) != 2 || pEmp.Items[0].ActivityType != "Manual Screening" || pEmp.Items[1].ProductID != dealA.ID || len(pEmp.Items[1].Diffs) != 1 || pEmp.Items[1].Diffs[0].Field != "gross_weight" {
		t.Fatalf("expected Manual Screening + dealA gross_weight diff for restricted employee, got %+v", pEmp.Items)
	}
	if pEmp.Items[1].Summary != "Alice updated Gross Weight" {
		t.Fatalf("expected redacted summary without 'Unit Cost', got %q", pEmp.Items[1].Summary)
	}

	wCross := httptest.NewRecorder()
	rEmp.ServeHTTP(wCross, httptest.NewRequest(http.MethodGet, "/api/analytics/activity?actor_user_id="+itoaUint(empB.ID), nil))
	if wCross.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-team actor_user_id, got %d", wCross.Code)
	}

	// 3. Invalid filters fail closed with 400.
	for _, badURL := range []string{
		"/api/analytics/activity?category=evil",
		"/api/analytics/activity?before_ts=not-a-ts&before_id=1",
		"/api/analytics/activity?before_id=1",
	} {
		wb := httptest.NewRecorder()
		rOwner.ServeHTTP(wb, httptest.NewRequest(http.MethodGet, badURL, nil))
		if wb.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for %s, got %d", badURL, wb.Code)
		}
	}
}

func itoaUint(v uint) string {
	b, _ := json.Marshal(v)
	return string(b)
}
