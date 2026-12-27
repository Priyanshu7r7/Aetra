package service

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"exim-backend/internal/models"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func buildTestRITAZip(t *testing.T, dir, xmlBody string) string {
	t.Helper()
	p := filepath.Join(dir, "RITA_NomencDroit.zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatalf("create zip: %v", err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("RITA_NomencDroit_CHP10.xml")
	if err != nil {
		t.Fatalf("create entry: %v", err)
	}
	if _, err := w.Write([]byte(xmlBody)); err != nil {
		t.Fatalf("write entry: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip writer: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close file: %v", err)
	}
	return p
}

func TestEUTaricSync_VersionedMergeNeverDeletesAndBlocksBadArchive(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	if err := db.AutoMigrate(&models.EUTaricLine{}, &models.EUTaricStaging{}, &models.EUTaricSyncRun{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	dir := t.TempDir()
	syncSvc := NewEUTaricSyncService(db)
	provider := newEUTaricDBProvider(db)

	v1XML := `<?xml version="1.0" encoding="UTF-8"?><table>
		<caracteristiques><dateMaj>01/12/2026</dateMaj></caracteristiques>
		<contenu>
			<ligne>
				<code>1006302110</code>
				<description>Rice|long grain</description>
				<mesuresTec>
					<mesureTec><codGeo>1011</codGeo><droitDouane><codMesa>TNE</codMesa><unite>EUR</unite><taux>175</taux></droitDouane><taxeTva><unite>%</unite><taux>20</taux></taxeTva></mesureTec>
				</mesuresTec>
			</ligne>
			<ligne>
				<code>6109100010</code>
				<description>T-shirts</description>
				<mesuresTec>
					<mesureTec><codGeo>1011</codGeo><droitDouane><unite>%</unite><taux>12</taux></droitDouane><taxeTva><unite>%</unite><taux>20</taux></taxeTva></mesureTec>
					<mesureTec><codGeo>RU</codGeo><droitDouane><unite>%</unite><taux>35</taux></droitDouane></mesureTec>
				</mesuresTec>
			</ligne>
		</contenu>
	</table>`

	// 1. Import v1
	ins1, ret1, _, dt1, err := syncSvc.ImportZipFile(buildTestRITAZip(t, dir, v1XML), "fr-2026-12", 2)
	if err != nil {
		t.Fatalf("v1 import failed: %v", err)
	}
	if ins1 != 3 || ret1 != 0 || dt1 != "01/12/2026" {
		t.Fatalf("unexpected v1 stats: ins=%d ret=%d date=%s", ins1, ret1, dt1)
	}

	// 2. Import v2 where 6109100010 MFN changed 12% -> 10% (old 12% MUST be kept with valid_to != nil!)
	v2XML := strings.Replace(v1XML, "<taux>12</taux>", "<taux>10</taux>", 1)
	ins2, ret2, _, _, err := syncSvc.ImportZipFile(buildTestRITAZip(t, dir, v2XML), "fr-2027-01", 2)
	if err != nil {
		t.Fatalf("v2 import failed: %v", err)
	}
	if ins2 != 1 || ret2 != 1 {
		t.Fatalf("expected 1 inserted & 1 retired on single rate change, got ins=%d ret=%d", ins2, ret2)
	}

	var all6109 []models.EUTaricLine
	db.Where("taric_code = ? AND origin_geo = ?", "6109100010", "1011").Order("id ASC").Find(&all6109)
	if len(all6109) != 2 || all6109[0].ValidTo == nil || all6109[1].ValidTo != nil {
		t.Fatalf("expected old 12%% retired (NOT deleted) and new 10%% active, got %+v", all6109)
	}

	// 3. Corrupt / truncated archive must abort and keep active rows intact
	tinyXML := `<?xml version="1.0"?><table><contenu><ligne><code>1006302110</code></ligne></contenu></table>`
	if _, _, _, _, err := syncSvc.ImportZipFile(buildTestRITAZip(t, dir, tinyXML), "fr-bad", 2); err == nil {
		t.Fatal("expected sanity check to reject tiny/broken archive")
	}

	// 4. Provider lookup checks
	qRice, ok := provider.Lookup("IN", "DE", "100630")
	if !ok || qRice.MFNRate != nil || qRice.DutyKind != DutyKindSpecific || qRice.RawMFNText != "EUR 175 / TNE" {
		t.Fatalf("expected specific EU rice duty EUR 175 / TNE without fake 0%%, got %+v", qRice)
	}
	if strings.Contains(strings.Join(qRice.Footnotes, " "), "France standard import VAT") {
		t.Fatalf("France VAT must NOT leak onto Germany (DE) lookup: %v", qRice.Footnotes)
	}

	qFR, ok := provider.Lookup("IN", "FR", "610910")
	if !ok || qFR.MFNRate == nil || *qFR.MFNRate != 10.0 || !strings.Contains(strings.Join(qFR.Footnotes, " "), "France standard import VAT noted in RITA schedule: 20.0%") {
		t.Fatalf("expected FR 10.0%% active rate + France 20%% VAT note, got %+v", qFR)
	}

	qRU, ok := provider.Lookup("RU", "DE", "610910")
	if !ok || qRU.MFNRate == nil || *qRU.MFNRate != 35.0 {
		t.Fatalf("expected RU origin-specific EU duty 35%%, got %+v", qRU)
	}

	// 5. CRITICAL REGRESSION: RU/BY-only code (no 1011 MFN) MUST NEVER leak onto India (IN)
	ruOnly := models.EUTaricLine{
		TaricCode:       "0713101000",
		OriginGeo:       "RU",
		MeasureType:     "ADDITIONAL",
		DutyExpr:        "50.0%",
		DutyKind:        DutyKindAdValorem,
		DutyRatePercent: floatPtr(50.0),
		SourceTag:       "fr-2026-12",
		ValidFrom:       all6109[1].ValidFrom,
	}
	if err := db.Create(&ruOnly).Error; err != nil {
		t.Fatalf("seed RU-only row: %v", err)
	}
	if qLeak, found := provider.Lookup("IN", "DE", "0713101000"); found {
		t.Fatalf("CRITICAL LEAK: RU-only 50%% duty leaked onto IN->DE: %+v", qLeak)
	}
	if qRUBean, found := provider.Lookup("RU", "DE", "0713101000"); !found || qRUBean.MFNRate == nil || *qRUBean.MFNRate != 50.0 {
		t.Fatalf("expected RU->DE to still match RU-only 50%% duty, got %+v found=%v", qRUBean, found)
	}

	// 6. Malformed XML chapter must fail the sync cleanly (no silent partial drop)
	if _, _, _, _, err := syncSvc.ImportZipFile(buildTestRITAZip(t, dir, "<broken><xml"), "fr-corrupt", 1); err == nil {
		t.Fatal("expected malformed XML chapter to fail sync")
	}
}

func floatPtr(v float64) *float64 { return &v }
