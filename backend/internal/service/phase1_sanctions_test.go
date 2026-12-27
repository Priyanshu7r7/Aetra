package service

import (
	"strings"
	"testing"

	"exim-backend/internal/models"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestLookupFlagByMMSI(t *testing.T) {
	cases := []struct {
		mmsi       string
		wantFlag   string
		wantOK     bool
		wantShadow bool
	}{
		{"511100123", "Palau", true, true},
		{"613456789", "Cameroon", true, true},
		{"626999111", "Gabon", true, true},
		{"677123456", "Tanzania", true, true},
		{"370123456", "Panama", true, false},
		{"419000111", "India", true, false},
		{"470111222", "United Arab Emirates", true, false},
		{"468111222", "Syria", true, false},
		{"506111222", "Myanmar", true, false},
		{"662111222", "Sudan", true, false},
		{"679111222", "Zimbabwe", true, false},
		{"473111222", "Yemen", true, false},
		{"", "", false, false},
		{"12345", "", false, false},
	}
	for _, tc := range cases {
		flag, ok := LookupFlagByMMSI(tc.mmsi)
		if ok != tc.wantOK || flag != tc.wantFlag {
			t.Errorf("LookupFlagByMMSI(%q) = (%q, %v), want (%q, %v)", tc.mmsi, flag, ok, tc.wantFlag, tc.wantOK)
		}
		if IsShadowFleetFlag(flag) != tc.wantShadow {
			t.Errorf("IsShadowFleetFlag(%q) = %v, want %v", flag, IsShadowFleetFlag(flag), tc.wantShadow)
		}
	}
}

func TestDetectRedFlags_Phase1Hardening(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.LeadProduct{}, &models.Shipment{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	// 1. RF002 must fire on "TT Advance" AND "LC" (not just exact "TT")
	for _, method := range []string{"TT Advance", "LC", "DP", "TT"} {
		prod := models.LeadProduct{
			DestinationCountry: "AE",
			PaymentMethod:      method,
			BankSwift:          "BMRIIRTHXXX", // IR in positions [4:6]
		}
		flags := DetectRedFlags(db, prod, models.Lead{})
		found := false
		for _, f := range flags {
			if f.PatternCode == "RF002" && f.Severity == "HIGH" {
				found = true
			}
		}
		if !found {
			t.Errorf("expected RF002 HIGH for PaymentMethod=%q with IR SWIFT", method)
		}
	}

	// 2. RF001 word-boundary safety: "air" / "Peru" / "first" / "St. Petersburg, FL" MUST NOT trigger, "Tehran" MUST trigger
	cleanProd := models.LeadProduct{
		DestinationCountry: "AE",
		NotifyPartyAddress: "First Air Cargo Terminal, Peru Logistics Zone, St. Petersburg, FL, USA",
	}
	for _, f := range DetectRedFlags(db, cleanProd, models.Lead{}) {
		if f.PatternCode == "RF001" {
			t.Fatalf("RF001 false positive on %q: %+v", cleanProd.NotifyPartyAddress, f)
		}
	}
	tehranProd := models.LeadProduct{
		DestinationCountry: "United Arab Emirates", // Full name must normalize to AE!
		NotifyPartyAddress: "PO Box 12, Tehran Industrial Park",
	}
	gotRF001 := false
	for _, f := range DetectRedFlags(db, tehranProd, models.Lead{}) {
		if f.PatternCode == "RF001" && strings.Contains(f.Explanation, "Tehran") {
			gotRF001 = true
		}
	}
	if !gotRF001 {
		t.Fatal("expected RF001 to flag 'Tehran' notify address on UAE hub route")
	}

	// 3. RF004 must inspect shipment #2 (even on reefer/bulk) and detect Palau MMSI 511
	p := models.LeadProduct{
		DestinationCountry:    "AE",
		TransportMode:         "SEA",
		ContainerType:         "40RF", // Previously missed!
		VesselSanctionsStatus: "CLEAR",
	}
	if err := db.Create(&p).Error; err != nil {
		t.Fatalf("create product: %v", err)
	}
	pid := p.ID
	_ = db.Create(&models.Shipment{PublicID: "SH-1", FirmID: 1, BlNumber: "BL-1", ProductID: &pid, VesselName: "MSC Clean", VesselMmsi: "370123456", TransportMode: "OCEAN"}).Error
	_ = db.Create(&models.Shipment{PublicID: "SH-2", FirmID: 2, BlNumber: "BL-2", ProductID: &pid, VesselName: "Shadow Star", VesselMmsi: "511100999", TransportMode: "OCEAN"}).Error

	rf := DetectRedFlags(db, p, models.Lead{})
	gotShadow := false
	for _, f := range rf {
		if f.PatternCode == "RF004" && f.Severity == "HIGH" && strings.Contains(f.PatternName, "Palau") && strings.Contains(f.Explanation, "Shadow Star") {
			gotShadow = true
		}
	}
	if !gotShadow {
		t.Fatalf("expected HIGH RF004 for shipment #2 Palau MMSI 511100999, got %+v", rf)
	}

	// 4. RF001 must also catch sanctioned city in SHIPMENT NotifyPartyAddress / AlsoNotifyAddress
	shNotifyProd := models.LeadProduct{DealNumber: 2, DestinationCountry: "AE", TransportMode: "SEA"}
	if err := db.Create(&shNotifyProd).Error; err != nil {
		t.Fatalf("create product: %v", err)
	}
	shPid := shNotifyProd.ID
	_ = db.Create(&models.Shipment{PublicID: "SH-3", FirmID: 3, BlNumber: "BL-3", ProductID: &shPid, AlsoNotifyAddress: "Suite 4, Moscow Trade Center", TransportMode: "OCEAN"}).Error
	gotShipRF001 := false
	for _, f := range DetectRedFlags(db, shNotifyProd, models.Lead{}) {
		if f.PatternCode == "RF001" && strings.Contains(f.Explanation, "Moscow") {
			gotShipRF001 = true
		}
	}
	if !gotShipRF001 {
		t.Fatal("expected RF001 to catch 'Moscow' inside shipment AlsoNotifyAddress")
	}
}

func TestCheckActiveDealsAgainstSanction_NoFalsePositiveOnShortISO(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.Lead{}, &models.LeadProduct{}, &models.Notification{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	lead := models.Lead{UserID: 1, FirmID: 1, OrganizationName: "Buyer Co"}
	_ = db.Create(&lead).Error
	_ = db.Create(&models.LeadProduct{LeadID: lead.ID, DealNumber: 1, ProductName: "Rice", DestinationCountry: "IN", PipelineStage: 2}).Error
	_ = db.Create(&models.LeadProduct{LeadID: lead.ID, DealNumber: 2, ProductName: "Wine", DestinationCountry: "IT", PipelineStage: 2}).Error

	// Lowercase English words "in" and "it" inside remarks MUST NOT trigger critical alerts for IN / IT deals!
	CheckActiveDealsAgainstSanction(db, models.OFACDelistingEvent{
		Source:           "WATCHLIST_DIFF_EU_FSF_SANCTIONS",
		SourceDocumentID: "eu-test-1",
		EntityName:       "ACME Holdings",
		ActionType:       "DESIGNATED",
		ReasonText:       "Designated for involvement in procurement and it services.",
	})
	var notifs []models.Notification
	db.Find(&notifs)
	if len(notifs) != 0 {
		t.Fatalf("expected 0 false-positive alerts for IN/IT deals on lowercase 'in'/'it', got %+v", notifs)
	}
}

func TestComputeWatchlistDiff_SafetyAndEvents(t *testing.T) {
	prev := []models.WatchlistEntity{
		{Source: SourceOFAC, ExternalID: "1", PrimaryName: "Alpha"},
		{Source: SourceOFAC, ExternalID: "2", PrimaryName: "Beta"},
		{Source: SourceOFAC, ExternalID: "3", PrimaryName: "Gamma"},
		{Source: SourceOFAC, ExternalID: "4", PrimaryName: "Delta"},
		{Source: SourceOFAC, ExternalID: "5", PrimaryName: "Epsilon"},
	}

	// Truncated download (3/5 = 60% < 80%) MUST abort to avoid fake mass delistings
	if _, err := computeWatchlistDiff(prev, prev[:3]); err == nil {
		t.Fatal("expected error when downloaded row count drops below 80% threshold")
	}

	// Healthy update (removed #5, added #6 -> 5/5 = 100%)
	next := []models.WatchlistEntity{
		{Source: SourceOFAC, ExternalID: "1", PrimaryName: "Alpha"},
		{Source: SourceOFAC, ExternalID: "2", PrimaryName: "Beta"},
		{Source: SourceOFAC, ExternalID: "3", PrimaryName: "Gamma"},
		{Source: SourceOFAC, ExternalID: "4", PrimaryName: "Delta"},
		{Source: SourceOFAC, ExternalID: "6", PrimaryName: "Zeta"},
	}
	diff, err := computeWatchlistDiff(prev, next)
	if err != nil {
		t.Fatalf("unexpected diff error: %v", err)
	}
	if len(diff.Added) != 1 || diff.Added[0].ExternalID != "6" {
		t.Fatalf("expected Added=[6], got %+v", diff.Added)
	}
	if len(diff.Removed) != 1 || diff.Removed[0].ExternalID != "5" {
		t.Fatalf("expected Removed=[5], got %+v", diff.Removed)
	}

	// Initial bootstrap (prev empty) MUST return empty diff (no event storm)
	bootDiff, err := computeWatchlistDiff(nil, next)
	if err != nil || len(bootDiff.Added) != 0 || len(bootDiff.Removed) != 0 {
		t.Fatalf("expected empty bootstrap diff, got %+v err=%v", bootDiff, err)
	}
}

func TestReplaceSourceRows_EndToEndGuardAndEvents(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.WatchlistEntity{}, &models.OFACDelistingEvent{}, &models.LeadProduct{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	svc := NewWatchlistSyncService(db)

	seed := []models.WatchlistEntity{
		{Source: SourceEU, ExternalID: "EU-1", PrimaryName: "One", NormalizedName: "one"},
		{Source: SourceEU, ExternalID: "EU-2", PrimaryName: "Two", NormalizedName: "two"},
		{Source: SourceEU, ExternalID: "EU-3", PrimaryName: "Three", NormalizedName: "three"},
		{Source: SourceEU, ExternalID: "EU-4", PrimaryName: "Four", NormalizedName: "four"},
		{Source: SourceEU, ExternalID: "EU-5", PrimaryName: "Five", NormalizedName: "five"},
	}
	// Initial seed writes 5 rows and 0 events
	if err := svc.replaceSourceRows(SourceEU, seed); err != nil {
		t.Fatalf("seed replaceSourceRows: %v", err)
	}
	var evCount int64
	db.Model(&models.OFACDelistingEvent{}).Count(&evCount)
	if evCount != 0 {
		t.Fatalf("expected 0 events on initial bootstrap, got %d", evCount)
	}

	// Truncated payload (2/5 = 40% < 80%) MUST abort and keep all 5 rows untouched
	if err := svc.replaceSourceRows(SourceEU, seed[:2]); err == nil {
		t.Fatal("expected error on truncated EU payload")
	}
	var kept int64
	db.Model(&models.WatchlistEntity{}).Where("source = ?", SourceEU).Count(&kept)
	if kept != 5 {
		t.Fatalf("expected 5 existing EU rows preserved after abort, got %d", kept)
	}

	// Healthy update with >100-char ExternalID (tests SHA-256 varchar(100) safety!)
	longID := strings.Repeat("X", 120)
	next := append(seed[:4], models.WatchlistEntity{
		Source: SourceEU, ExternalID: longID, PrimaryName: "New Sanctioned Co", NormalizedName: "new sanctioned co",
	})
	if err := svc.replaceSourceRows(SourceEU, next); err != nil {
		t.Fatalf("healthy replaceSourceRows failed: %v", err)
	}
	var events []models.OFACDelistingEvent
	if err := db.Find(&events).Error; err != nil {
		t.Fatalf("query events: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 events (+1 DESIGNATED, -1 DELISTED), got %d: %+v", len(events), events)
	}
	for _, ev := range events {
		if len(ev.SourceDocumentID) > 100 {
			t.Fatalf("SourceDocumentID exceeded varchar(100): len=%d (%q)", len(ev.SourceDocumentID), ev.SourceDocumentID)
		}
	}
}
