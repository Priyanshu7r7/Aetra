package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"exim-backend/internal/models"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupTestDB(t *testing.T) *gorm.DB {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}
	db.AutoMigrate(&models.SanctionsScreeningLog{}, &models.OwnershipTraversalLog{})
	return db
}

func TestTraverseOwnership(t *testing.T) {
	// Enable OFAC 50 traversal
	os.Setenv("OFAC_50_TRAVERSAL_ENABLED", "true")
	defer os.Unsetenv("OFAC_50_TRAVERSAL_ENABLED")

	// Create mock OpenSanctions server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/entities/shell-company" {
			// A shell company owned 60% by a sanctioned owner
			resp := OSEntityResponse{
				ID:     "shell-company",
				Schema: "Company",
			}
			resp.Properties.Ownership = []OSOwnershipLink{
				{
					Schema: "Ownership",
				},
			}
			resp.Properties.Ownership[0].Properties.Owner = []string{"sanctioned-owner"}
			resp.Properties.Ownership[0].Properties.Percentage = []string{"60%"}
			json.NewEncoder(w).Encode(resp)
			return
		} else if r.URL.Path == "/entities/sanctioned-owner" {
			// A sanctioned owner
			resp := OSEntityResponse{
				ID:     "sanctioned-owner",
				Schema: "LegalEntity",
			}
			resp.Properties.Name = []string{"Bad Guy LLC"}
			resp.Properties.Topics = []string{"sanction"}
			json.NewEncoder(w).Encode(resp)
			return
		} else if r.URL.Path == "/entities/clean-company" {
			// A clean company
			resp := OSEntityResponse{
				ID:     "clean-company",
				Schema: "Company",
			}
			json.NewEncoder(w).Encode(resp)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	// Initialize Sanctions Client pointing to mock server
	client := NewOpenSanctionsClient()
	client.BaseURL = server.URL
	
	db := setupTestDB(t)

	t.Run("Match with >=50% ownership by sanctioned entity", func(t *testing.T) {
		logEntry := models.SanctionsScreeningLog{
			EntityName: "Shell Company",
			EntityType: "BUYER",
			Result:     "CLEAR",
		}
		db.Create(&logEntry)

		TraverseOwnershipAsync(client, "shell-company", logEntry.ID, db)

		// Async means we should probably just run TraverseOwnership synchronously for testing or wait
		// Let's sleep a little bit since the test is small and TraverseOwnershipAsync doesn't actually launch a goroutine inside itself, 
		// it is meant to be called as a goroutine, but we call it synchronously here!
		
		var updated models.SanctionsScreeningLog
		db.First(&updated, logEntry.ID)
		
		if updated.OFAC50Status == nil || *updated.OFAC50Status != "OFAC50_MATCH" {
			t.Errorf("Expected status OFAC50_MATCH, got %v", updated.OFAC50Status)
		}
		if *updated.OFAC50OwnerName != "Bad Guy LLC" {
			t.Errorf("Expected owner Bad Guy LLC, got %v", *updated.OFAC50OwnerName)
		}
		if *updated.OFAC50OwnershipPct != 60.0 {
			t.Errorf("Expected pct 60.0, got %v", *updated.OFAC50OwnershipPct)
		}

		var traversalLogs []models.OwnershipTraversalLog
		db.Find(&traversalLogs)
		if len(traversalLogs) != 1 {
			t.Errorf("Expected 1 traversal log, got %d", len(traversalLogs))
		}
	})

	t.Run("Clean entity", func(t *testing.T) {
		logEntry := models.SanctionsScreeningLog{
			EntityName: "Clean Company",
			EntityType: "BUYER",
			Result:     "CLEAR",
		}
		db.Create(&logEntry)

		TraverseOwnershipAsync(client, "clean-company", logEntry.ID, db)

		var updated models.SanctionsScreeningLog
		db.First(&updated, logEntry.ID)
		
		if updated.OFAC50Status == nil || *updated.OFAC50Status != "CLEAR" {
			t.Errorf("Expected status CLEAR, got %v", updated.OFAC50Status)
		}
	})
}
