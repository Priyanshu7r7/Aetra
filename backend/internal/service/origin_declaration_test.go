package service

import (
	"testing"

	"exim-backend/internal/models"
	"exim-backend/internal/service/ledger"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestOriginDeclaration_UpsertValidateAuditAndStaleDetection(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.LeadProduct{}, &models.OriginDeclaration{}, &models.DealActivity{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	svc := NewProductIntelligenceService(db, nil, nil, nil, nil)
	prod := models.LeadProduct{ID: 7, HsCode: "100630", PipelineStage: 3}
	if err := db.Create(&prod).Error; err != nil {
		t.Fatalf("seed product: %v", err)
	}
	actor := ledger.ActorContext{UserID: 42, Name: "Exporter Test", Role: "firm_owner"}

	// Invalid basis rejected
	if _, err := svc.UpsertOriginDeclaration(OriginDeclarationInput{
		Product: prod, FirmID: 1, Origin: "IN", Dest: "AE", QualificationBasis: "magic", Actor: actor,
	}); err == nil {
		t.Fatal("expected invalid qualification_basis error")
	}

	// Out-of-range non_originating_pct rejected
	badPct := 140.0
	if _, err := svc.UpsertOriginDeclaration(OriginDeclarationInput{
		Product: prod, FirmID: 1, Origin: "IN", Dest: "AE",
		QualificationBasis: models.OriginBasisSubstantialTransform, NonOriginatingPct: &badPct, Actor: actor,
	}); err == nil {
		t.Fatal("expected >100% non_originating_pct error")
	}

	// Save substantial_transformation
	pct := 22.5
	saved, err := svc.UpsertOriginDeclaration(OriginDeclarationInput{
		Product: prod, FirmID: 1, Origin: "IN", Dest: "AE", FTAName: "India-UAE CEPA",
		QualificationBasis: models.OriginBasisSubstantialTransform, NonOriginatingPct: &pct,
		CTCMet: true, DirectTransportMet: true, Notes: "Batch #42", Actor: actor,
	})
	if err != nil {
		t.Fatalf("upsert failed: %v", err)
	}
	if saved.DeclarationSHA256 == "" || saved.NonOriginatingPct == nil || *saved.NonOriginatingPct != 22.5 || !saved.CTCMet {
		t.Fatalf("unexpected saved declaration: %+v", saved)
	}

	// Switching to wholly_obtained clears non_originating_pct and ctc_met cleanly
	updated, err := svc.UpsertOriginDeclaration(OriginDeclarationInput{
		Product: prod, FirmID: 1, Origin: "IN", Dest: "AE",
		QualificationBasis: models.OriginBasisWhollyObtained, NonOriginatingPct: &pct, CTCMet: true, Actor: actor,
	})
	if err != nil {
		t.Fatalf("update failed: %v", err)
	}
	if updated.NonOriginatingPct != nil || updated.CTCMet {
		t.Fatalf("expected non_originating_pct & ctc_met cleared on wholly_obtained, got %+v", updated)
	}

	// Fresh read matches route/HS including country aliases (IND == IN, UAE == AE)
	fresh, err := svc.GetOriginDeclaration(7, "IND", "UAE", "1006.30")
	if err != nil || !fresh.Found || fresh.IsStale {
		t.Fatalf("expected fresh non-stale declaration across aliases, got %+v err=%v", fresh, err)
	}

	// Changing HS or route marks declaration stale honestly
	stale, err := svc.GetOriginDeclaration(7, "IN", "GB", "1006309000")
	if err != nil || !stale.Found || !stale.IsStale || stale.StaleReason == "" {
		t.Fatalf("expected stale flag when dest/HS changed, got %+v err=%v", stale, err)
	}

	// Multi-byte UTF-8 notes truncation must preserve valid UTF-8
	longEmojiNotes := ""
	for i := 0; i < 1050; i++ {
		longEmojiNotes += "₹"
	}
	u8, err := svc.UpsertOriginDeclaration(OriginDeclarationInput{
		Product: prod, FirmID: 1, Origin: "IN", Dest: "AE",
		QualificationBasis: models.OriginBasisWhollyObtained, Notes: longEmojiNotes, Actor: actor,
	})
	if err != nil {
		t.Fatalf("utf8 notes save failed: %v", err)
	}
	if len([]rune(u8.Notes)) != 1000 {
		t.Fatalf("expected 1000 runes truncated cleanly, got %d runes", len([]rune(u8.Notes)))
	}

	// Audit ledger entries recorded (3 total: create + wholly_obtained update + utf8 update)
	var auditCount int64
	db.Model(&models.DealActivity{}).Where("product_id = ? AND activity_type = ?", 7, "Origin Self-Declaration").Count(&auditCount)
	if auditCount != 3 {
		t.Fatalf("expected 3 Origin Self-Declaration audit events, got %d", auditCount)
	}

	// Product with no declaration yet, but certificate_of_origin in custom_doc_slots -> CooInGuide=true
	p2 := models.LeadProduct{
		ID:                 9,
		LeadID:             2,
		ProductName:        "Rice",
		HsCode:             "100630",
		OriginCountry:      "IN",
		DestinationCountry: "AE",
		CustomDocSlots:     []byte(`["certificate_of_origin"]`),
	}
	if err := db.Create(&p2).Error; err != nil {
		t.Fatalf("seed p2 failed: %v", err)
	}
	respP2, err := svc.GetOriginDeclaration(9, "IN", "AE", "100630")
	if err != nil {
		t.Fatalf("GetOriginDeclaration p2 failed: %v", err)
	}
	if respP2.Found || !respP2.CooInGuide {
		t.Fatalf("expected Found=false and CooInGuide=true from custom_doc_slots, got %+v", respP2)
	}
}
