package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"exim-backend/internal/authz"
	"exim-backend/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestScopedRouteGuards_BlocksBypassRoutesInTeamPrivateAndAllowsOpen(t *testing.T) {
	gin.SetMode(gin.TestMode)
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
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	_ = db.Exec("DROP INDEX IF EXISTS idx_shipments_firm_bl").Error
	if err := db.Exec("CREATE UNIQUE INDEX idx_shipments_firm_bl ON shipments (firm_id, bl_number)").Error; err != nil {
		t.Fatalf("recreate composite shipment index: %v", err)
	}

	now := time.Now().UTC()
	owner := models.User{Name: "Owner", Email: "o@t.com", Role: "firm_owner", PasswordHash: "x"}
	_ = db.Create(&owner).Error
	f1 := owner.ID
	_ = db.Create(&models.FirmProfile{UserID: f1, DealVisibilityMode: authz.VisibilityTeamPrivate}).Error
	empA := models.User{Name: "A", Email: "a@t.com", Role: "employee", FirmID: &f1, CreatedByID: &f1, PasswordHash: "x"}
	empB := models.User{Name: "B", Email: "b@t.com", Role: "employee", FirmID: &f1, CreatedByID: &f1, PasswordHash: "x"}
	_ = db.Create(&empA).Error
	_ = db.Create(&empB).Error

	sharedLead := models.Lead{FirmID: f1, UserID: empA.ID, ContactName: "Shared", MobileNo: "1", CurrentPlatform: "Email"}
	_ = db.Create(&sharedLead).Error
	dealA := models.LeadProduct{LeadID: sharedLead.ID, DealNumber: 1, OwnerUserID: &empA.ID, ProductName: "Deal A"}
	dealB := models.LeadProduct{LeadID: sharedLead.ID, DealNumber: 2, OwnerUserID: &empB.ID, ProductName: "Deal B"}
	_ = db.Create(&dealA).Error
	_ = db.Create(&dealB).Error

	docB := models.ProductDocument{ProductID: dealB.ID, FileName: "b.pdf", FilePath: "x", Stage: 5}
	genB := models.GeneratedDocument{ProductID: dealB.ID, DocType: "SPA", DocNumber: "SPA-B", DocData: "{}"}
	shipB := models.Shipment{FirmID: f1, ProductID: &dealB.ID, BlNumber: "BL-B", CreatedAt: now}
	actB := models.DealActivity{ProductID: dealB.ID, SeqNo: 1, ActivityType: "CALL", Summary: "b", RecordedAt: now}
	noteB := models.DealNoteEntry{ProductID: dealB.ID, FirmID: f1, Body: "nb"}
	commB := models.DealCommitment{ProductID: dealB.ID, FirmID: f1, Title: "cb", DueAt: now}
	bNote := models.LeadNoteEntry{LeadID: sharedLead.ID, FirmID: f1, Body: "shared-bn"}
	kyb := models.LeadKybDocument{LeadID: sharedLead.ID, FirmID: f1, DocType: "TAX", FilePath: "x"}
	for _, r := range []any{&docB, &genB, &shipB, &actB, &noteB, &commB, &bNote, &kyb} {
		if err := db.Create(r).Error; err != nil {
			t.Fatalf("seed %T: %v", r, err)
		}
	}

	resolver := authz.NewResolver(db)
	buildRouter := func(uid uint) *gin.Engine {
		r := gin.New()
		okHandler := func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) }
		r.Use(func(c *gin.Context) {
			c.Set("user_id", uid)
			c.Set("firm_id", f1)
			c.Set("role", "employee")
			c.Next()
		}, AccessScopeMiddleware(resolver), RequireEntityOwnership(db))
		r.GET("/api/products/:id/intelligence", okHandler)
		r.POST("/api/compliance/products/:id/mark-payment", okHandler)
		r.GET("/api/compliance/deal/:dealId/status", okHandler)
		r.GET("/api/compliance/lead/:leadId/kyb", okHandler)
		r.GET("/api/leads/products/generated/:docId/pdf", okHandler)
		r.POST("/api/leads/documents/:id/verify", okHandler)
		r.GET("/api/leads/activities/:id/evidence", okHandler)
		r.PATCH("/api/leads/notes/:noteId", okHandler)
		r.PATCH("/api/leads/buyer-notes/:noteId", okHandler)
		r.PATCH("/api/leads/commitments/:commitmentId", okHandler)
		r.GET("/api/compliance/lead/kyb/documents/:docId/download", okHandler)
		r.GET("/api/shipments/deal/:product_id", okHandler)
		r.GET("/api/shipments/:id", okHandler)
		r.POST("/api/leads/products/:id/copy-shipment-to/:targetId", okHandler)
		r.GET("/api/leads/:id/products/:productId/spa-clauses", okHandler)
		return r
	}

	rEmpA := buildRouter(empA.ID)
	req := func(r *gin.Engine, method, path string) int {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, path, nil))
		return w.Code
	}

	// team_private: empA is BLOCKED from every bypass route targeting dealB or its children
	blocked := [][2]string{
		{"GET", fmt.Sprintf("/api/products/%d/intelligence", dealB.ID)},
		{"GET", fmt.Sprintf("/api/products/%s/intelligence", dealB.PublicID)},
		{"POST", fmt.Sprintf("/api/compliance/products/%d/mark-payment", dealB.ID)},
		{"GET", fmt.Sprintf("/api/compliance/deal/%d/status", dealB.ID)},
		{"GET", fmt.Sprintf("/api/leads/products/generated/%d/pdf", genB.ID)},
		{"POST", fmt.Sprintf("/api/leads/documents/%d/verify", docB.ID)},
		{"GET", fmt.Sprintf("/api/leads/activities/%d/evidence", actB.ID)},
		{"PATCH", fmt.Sprintf("/api/leads/notes/%d", noteB.ID)},
		{"PATCH", fmt.Sprintf("/api/leads/commitments/%d", commB.ID)},
		{"GET", fmt.Sprintf("/api/shipments/deal/%d", dealB.ID)},
		{"GET", fmt.Sprintf("/api/shipments/%s", shipB.PublicID)},
		{"POST", fmt.Sprintf("/api/leads/products/%d/copy-shipment-to/%d", dealA.ID, dealB.ID)},
		{"GET", fmt.Sprintf("/api/leads/%d/products/%d/spa-clauses", sharedLead.ID, dealB.ID)},
	}
	for _, tc := range blocked {
		if code := req(rEmpA, tc[0], tc[1]); code != http.StatusNotFound {
			t.Fatalf("team_private: %s %s expected 404, got %d", tc[0], tc[1], code)
		}
	}

	// team_private: empA CAN access own dealA & shared lead header/buyer-note/KYB
	allowed := [][2]string{
		{"GET", fmt.Sprintf("/api/products/%d/intelligence", dealA.ID)},
		{"GET", fmt.Sprintf("/api/compliance/lead/%d/kyb", sharedLead.ID)},
		{"PATCH", fmt.Sprintf("/api/leads/buyer-notes/%d", bNote.ID)},
		{"GET", fmt.Sprintf("/api/compliance/lead/kyb/documents/%d/download", kyb.ID)},
		{"GET", fmt.Sprintf("/api/leads/%d/products/%d/spa-clauses", sharedLead.ID, dealA.ID)},
	}
	for _, tc := range allowed {
		if code := req(rEmpA, tc[0], tc[1]); code != http.StatusOK {
			t.Fatalf("team_private: %s %s expected 200, got %d", tc[0], tc[1], code)
		}
	}

	// open mode: empA CAN access dealB and its children (zero breaking change for existing firms)
	_ = db.Model(&models.FirmProfile{}).Where("user_id = ?", f1).Update("deal_visibility_mode", authz.VisibilityOpen).Error
	resolver.InvalidateFirm(f1)
	if code := req(rEmpA, "GET", fmt.Sprintf("/api/products/%d/intelligence", dealB.ID)); code != http.StatusOK {
		t.Fatalf("open mode: expected 200, got %d", code)
	}
	if code := req(rEmpA, "GET", fmt.Sprintf("/api/shipments/%s", shipB.PublicID)); code != http.StatusOK {
		t.Fatalf("open mode shipment: expected 200, got %d", code)
	}
}
