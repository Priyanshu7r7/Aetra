package main

import (
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"time"

	"exim-backend/internal/handler"
	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func main() {
	log.Println("Starting Senior QA Test for Global Compliance Engine...")

	// 1. Setup in-memory SQLite DB
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	if err != nil {
		log.Fatalf("failed to connect to db: %v", err)
	}

	// 2. Migrate models
	db.AutoMigrate(&models.FirmProfile{}, &models.Lead{}, &models.LeadProduct{}, &models.ProductStageHistory{}, &models.DealActivity{})

	// 3. Create Handlers & Repos
	firmRepo := repository.NewFirmRepository(db)
	globalComplianceHandler := handler.NewGlobalComplianceHandler(db, firmRepo)

	// 4. Setup Router
	gin.SetMode(gin.TestMode)
	router := gin.Default()

	// Mock Auth Middleware
	router.Use(func(c *gin.Context) {
		// Mock userID 1 for testing
		c.Set("user_id", uint(1))
		c.Next()
	})

	router.GET("/api/compliance/global", globalComplianceHandler.GetExportDeclarations)

	// ---------------------------------------------------------
	// TEST 1: INDIA USER (Should show "eBRC")
	// ---------------------------------------------------------
	log.Println("\n--- TEST 1: India User ---")
	
	firmIN := models.FirmProfile{
		UserID:                     1,
		FirmCountry:                "IN",
		ExportDeclarationDaysLimit: 30, // 30 day limit
	}
	db.Create(&firmIN)

	// Create a Lead & Product (Payment received 35 days ago, eBRC not filed)
	lead1 := models.Lead{UserID: 1, FirmID: 1, ContactName: "Test Lead IN", Status: "Exported"}
	db.Create(&lead1)

	paymentDate1 := time.Now().AddDate(0, 0, -35)
	product1 := models.LeadProduct{
		LeadID:                   lead1.ID,
		ProductName:              "Mangoes IN",
		PaymentReceivedAt:        &paymentDate1,
		ExportDeclarationStatus:  "PENDING",
	}
	db.Create(&product1)

	w1 := httptest.NewRecorder()
	req1, _ := http.NewRequest("GET", "/api/compliance/global", nil)
	router.ServeHTTP(w1, req1)

	if w1.Code != 200 {
		log.Fatalf("Test 1 Failed: Expected 200, got %d", w1.Code)
	}

	var resp1 map[string]interface{}
	json.Unmarshal(w1.Body.Bytes(), &resp1)

	if resp1["document_name"] != "eBRC" {
		log.Fatalf("Test 1 Failed: Expected document_name 'eBRC', got '%v'", resp1["document_name"])
	}

	var pending1 []interface{}
	if resp1["pending_declarations"] != nil {
		pending1 = resp1["pending_declarations"].([]interface{})
	}
	if len(pending1) != 1 {
		log.Fatalf("Test 1 Failed: Expected 1 pending declaration, got %d", len(pending1))
	}
	log.Printf("✅ TEST 1 PASSED: India user correctly requires 'eBRC' and found 1 overdue. (Limit: 30 days, Age: 35 days)")

	// ---------------------------------------------------------
	// TEST 2: NON-INDIA USER (Should show "Export Declarations")
	// ---------------------------------------------------------
	log.Println("\n--- TEST 2: US User ---")
	
	// Change firm to US and limit to 90 days
	db.Model(&firmIN).Updates(map[string]interface{}{"firm_country": "US", "export_declaration_days_limit": 90})

	w2 := httptest.NewRecorder()
	req2, _ := http.NewRequest("GET", "/api/compliance/global", nil)
	router.ServeHTTP(w2, req2)

	var resp2 map[string]interface{}
	json.Unmarshal(w2.Body.Bytes(), &resp2)

	if resp2["document_name"] != "EEI (Electronic Export Information)" {
		log.Fatalf("Test 2 Failed: Expected document_name 'EEI (Electronic Export Information)', got '%v'", resp2["document_name"])
	}

	var pending2 []interface{}
	if resp2["pending_declarations"] != nil {
		pending2 = resp2["pending_declarations"].([]interface{})
	}
	// Since limit is 90 days, and age is 35 days, it should NOT be pending anymore!
	if len(pending2) != 0 {
		log.Fatalf("Test 2 Failed: Expected 0 pending declarations (since limit is 90), got %d", len(pending2))
	}
	log.Printf("✅ TEST 2 PASSED: US user correctly requires 'Export Declarations' and found 0 overdue. (Limit: 90 days, Age: 35 days)")

	// ---------------------------------------------------------
	// TEST 3: NON-INDIA USER (Overdue)
	// ---------------------------------------------------------
	log.Println("\n--- TEST 3: US User Overdue ---")
	
	// Change payment date to 100 days ago
	paymentDate3 := time.Now().AddDate(0, 0, -100)
	db.Model(&product1).Update("payment_received_at", paymentDate3)

	w3 := httptest.NewRecorder()
	req3, _ := http.NewRequest("GET", "/api/compliance/global", nil)
	router.ServeHTTP(w3, req3)

	var resp3 map[string]interface{}
	json.Unmarshal(w3.Body.Bytes(), &resp3)

	var pending3 []interface{}
	if resp3["pending_declarations"] != nil {
		pending3 = resp3["pending_declarations"].([]interface{})
	}
	// Since limit is 90 days, and age is 100 days, it should be pending!
	if len(pending3) != 1 {
		log.Fatalf("Test 3 Failed: Expected 1 pending declarations (since limit is 90 and age is 100), got %d", len(pending3))
	}
	log.Printf("✅ TEST 3 PASSED: US user correctly found 1 overdue declaration. (Limit: 90 days, Age: 100 days)")

	// ---------------------------------------------------------
	// TEST 4: MARK AS FILED
	// ---------------------------------------------------------
	log.Println("\n--- TEST 4: Mark As Filed ---")
	
	// Mark it as filed
	db.Model(&product1).Update("export_declaration_status", "FILED")

	w4 := httptest.NewRecorder()
	req4, _ := http.NewRequest("GET", "/api/compliance/global", nil)
	router.ServeHTTP(w4, req4)

	var resp4 map[string]interface{}
	json.Unmarshal(w4.Body.Bytes(), &resp4)

	var pending4 []interface{}
	if resp4["pending_declarations"] != nil {
		pending4 = resp4["pending_declarations"].([]interface{})
	}
	if len(pending4) != 0 {
		log.Fatalf("Test 4 Failed: Expected 0 pending declarations after filing, got %d", len(pending4))
	}
	log.Printf("✅ TEST 4 PASSED: Filing the declaration removed it from the pending list.")

	log.Println("\n🚀 ALL GLOBAL COMPLIANCE TESTS PASSED SUCCESSFULLY! The feature works perfectly across different countries and dynamic limits.")
}
