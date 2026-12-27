package service

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"exim-backend/internal/models"

	"github.com/glebarez/sqlite"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

func TestPhase3_ParseCASEMAXML(t *testing.T) {
	sample := `<?xml version="1.0" encoding="UTF-8"?>
<data-set>
  <record>
    <Country-Pays>Belarus / Bélarus</Country-Pays>
    <LastName-NomDeFamille>Ivanov</LastName-NomDeFamille>
    <GivenName-Prenom>Viktor</GivenName-Prenom>
    <Schedule-Annexe>1, Part 1</Schedule-Annexe>
    <Item-NumeroDarticle>1</Item-NumeroDarticle>
    <DateOfListing-DateDinscription>2021-06-17</DateOfListing-DateDinscription>
  </record>
  <record>
    <Country-Pays>Russia / Russie</Country-Pays>
    <EntityOrShip-EntiteOuNavire>Test Bank OJSC</EntityOrShip-EntiteOuNavire>
    <Aliases-Alias>AO Test Bank; Test Bank Ltd</Aliases-Alias>
    <Schedule-Annexe>1, Part 2</Schedule-Annexe>
    <Item-NumeroDarticle>42</Item-NumeroDarticle>
  </record>
  <record>
    <Country-Pays>Russia / Russie</Country-Pays>
    <EntityOrShip-EntiteOuNavire>MV Shadow Runner</EntityOrShip-EntiteOuNavire>
    <TitleOrShipType-TitreOuTypeDeNavire>Crude Oil Tanker</TitleOrShipType-TitreOuTypeDeNavire>
    <ShipIMONumber-NumeroOMIDuNavire>7612448</ShipIMONumber-NumeroOMIDuNavire>
    <Schedule-Annexe>1.1</Schedule-Annexe>
    <Item-NumeroDarticle>9</Item-NumeroDarticle>
  </record>
  <record>
    <Country-Pays>Hamas Terrorist Attacks / Attaques terroristes du Hamas</Country-Pays>
    <EntityOrShip-EntiteOuNavire>Thematic Test Entity</EntityOrShip-EntiteOuNavire>
    <Schedule-Annexe>1, Part 2</Schedule-Annexe>
    <Item-NumeroDarticle>1</Item-NumeroDarticle>
  </record>
  <record>
    <Country-Pays>Myanmar (Burma) / Myanmar (Birmanie)</Country-Pays>
    <EntityOrShip-EntiteOuNavire>Burma Test Entity</EntityOrShip-EntiteOuNavire>
    <Schedule-Annexe>1, Part 2</Schedule-Annexe>
    <Item-NumeroDarticle>2</Item-NumeroDarticle>
  </record>
</data-set>`

	rows, err := parseCASEMAXML([]byte(sample), time.Now())
	if err != nil {
		t.Fatalf("parseCASEMAXML: %v", err)
	}
	if len(rows) != 5 {
		t.Fatalf("expected 5 CA SEMA rows, got %d", len(rows))
	}
	if rows[0].Schema != "Person" || rows[0].PrimaryName != "Viktor Ivanov" || !strings.Contains(rows[0].CountriesJSON, `"by"`) {
		t.Fatalf("unexpected person row: %+v", rows[0])
	}
	if rows[1].Schema != "Company" || !strings.Contains(rows[1].AliasesJSON, "AO Test Bank") {
		t.Fatalf("unexpected company row: %+v", rows[1])
	}
	if rows[2].Schema != "Vessel" || !strings.Contains(rows[2].RegNumbersJSON, "IMO 7612448") {
		t.Fatalf("unexpected vessel row: %+v", rows[2])
	}
	if rows[3].CountriesJSON != "[]" {
		t.Fatalf("expected thematic CA regime to have empty countries_json, got %s", rows[3].CountriesJSON)
	}
	if rows[4].CountriesJSON != `["mm"]` {
		t.Fatalf("expected Myanmar (Burma) to normalize to [\"mm\"], got %s", rows[4].CountriesJSON)
	}
}

func TestPhase3_ParseCHSECOXML_SkipsDelistedAndKeepsRelisted(t *testing.T) {
	sample := `<?xml version="1.0" encoding="UTF-8"?>
<swiss-sanctions-list list-type="whole-list" date="2026-12-12">
  <sanctions-program ssid="20">
    <program-key lang="eng">Belarus</program-key>
    <sanctions-set ssid="4387"/>
  </sanctions-program>
  <target ssid="100">
    <sanctions-set-id>4387</sanctions-set-id>
    <entity>
      <identity main="true">
        <name name-type="primary-name" lang="eng">
          <name-part order="1" name-part-type="whole-name"><value>Old Cleared Co</value></name-part>
        </name>
      </identity>
    </entity>
    <modification modification-type="listed" effective-date="2012-01-01"/>
    <modification modification-type="de-listed" effective-date="2014-01-01"/>
  </target>
  <target ssid="200">
    <sanctions-set-id>4387</sanctions-set-id>
    <entity>
      <identity main="true">
        <name name-type="primary-name" lang="eng">
          <name-part order="1" name-part-type="whole-name"><value>Relisted Bank</value></name-part>
        </name>
        <address place-id="999"/>
      </identity>
      <other-information>SWIFT codes: SCERIRTHKSH (Kish Island branch), SCTSAEA1 (Dubai branch), SCERIRTH (Tehran branch)</other-information>
    </entity>
    <modification modification-type="de-listed" effective-date="2015-01-01"/>
    <modification modification-type="re-listed" effective-date="2024-06-01"/>
  </target>
  <target ssid="300">
    <sanctions-set-id>4387</sanctions-set-id>
    <object object-type="vessel">
      <identity main="true">
        <name name-type="primary-name" lang="eng">
          <name-part order="1" name-part-type="whole-name"><value>SECO Tanker</value></name-part>
        </name>
      </identity>
      <other-information>International Maritime Organization (IMO) Number: 1790183; IMO Numbe: 9009085</other-information>
    </object>
    <modification modification-type="listed" effective-date="2025-01-01"/>
  </target>
  <place ssid="999"><country iso-code="IR">Iran</country></place>
</swiss-sanctions-list>`

	rows, err := parseCHSECOXML(strings.NewReader(sample), time.Now())
	if err != nil {
		t.Fatalf("parseCHSECOXML: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 active CH SECO rows (de-listed skipped), got %d: %+v", len(rows), rows)
	}
	if rows[0].ExternalID != "200" || rows[0].PrimaryName != "Relisted Bank" || !strings.Contains(rows[0].ProgramsJSON, "Belarus") || !strings.Contains(rows[0].CountriesJSON, `"ir"`) {
		t.Fatalf("unexpected relisted entity (expected resolved place-id country 'ir'): %+v", rows[0])
	}
	sw := extractSWIFTTokens(rows[0].Remarks, rows[0].RegNumbersJSON)
	swMap := map[string]bool{}
	for _, s := range sw {
		swMap[s] = true
	}
	for _, want := range []string{"SCERIRTHKSH", "SCERIRTH", "SCTSAEA1"} {
		if !swMap[want] {
			t.Fatalf("expected SECO multi-SWIFT %s extracted, got %v", want, sw)
		}
	}
	if rows[1].Schema != "Vessel" {
		t.Fatalf("expected Vessel schema, got %+v", rows[1])
	}
	gotIMOs := extractIMOTokens(rows[1].Remarks, rows[1].RegNumbersJSON)
	if len(gotIMOs) != 2 || gotIMOs[0] != "1790183" || gotIMOs[1] != "9009085" {
		t.Fatalf("expected SECO IMOs [1790183 9009085], got %v", gotIMOs)
	}
}

func TestPhase3_ParseAUDFATXLSX(t *testing.T) {
	f := excelize.NewFile()
	sheet := "Consolidated List"
	f.SetSheetName("Sheet1", sheet)
	data := [][]interface{}{
		{"Reference", "Name of Individual or Entity", "Type", "Name Type", "Citizenship", "Address", "Additional Information", "IMO Number", "Committees"},
		{"2", "Jane Example", "Individual", "Primary Name", "Iran", "Tehran, Iran", "Sample remark", "", "Iran"},
		{"2a", "J. Example", "Individual", "Alias", "Iran", "", "", "", "Iran"},
		{"2831", "Invest Capital Bank", "Entity", "Primary Name", "", "100/1, Dostoevskogo Street, Ufa 450077, Bashkhortostan Republic, Russia", "Bank Identifier Code (BIC): INAKRU41; IMO Identification Number: 6016988", "", "Russia"},
		{"8227", "ANDAMAN SKIES", "Vessel", "Primary Name", "", "", "International Maritime Organization (IMO) Ship No.5344160", "9288693", "Russia"},
	}
	for i, row := range data {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		_ = f.SetSheetRow(sheet, cell, &row)
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatalf("write xlsx: %v", err)
	}

	rows, err := parseAUDFATXLSX(buf.Bytes(), time.Now())
	if err != nil {
		t.Fatalf("parseAUDFATXLSX: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("expected 3 grouped AU DFAT entities, got %d", len(rows))
	}
	byID := map[string]models.WatchlistEntity{}
	for _, r := range rows {
		byID[r.ExternalID] = r
	}
	if p := byID["2"]; p.Schema != "Person" || p.PrimaryName != "Jane Example" || !strings.Contains(p.AliasesJSON, "J. Example") || !strings.Contains(p.CountriesJSON, `"ir"`) {
		t.Fatalf("unexpected AU person: %+v", p)
	}
	if b := byID["2831"]; b.Schema != "Company" || b.CountriesJSON != `["ru"]` {
		t.Fatalf("expected clean AU countries_json [\"ru\"] (no street fragments), got %s", b.CountriesJSON)
	} else {
		if sw := extractSWIFTTokens(b.Remarks, b.RegNumbersJSON); len(sw) != 1 || sw[0] != "INAKRU41" {
			t.Fatalf("expected AU BIC INAKRU41 extracted, got %v", sw)
		}
		if im := extractIMOTokens(b.Remarks, b.RegNumbersJSON); len(im) != 1 || im[0] != "6016988" {
			t.Fatalf("expected AU IMO Identification Number 6016988 extracted, got %v", im)
		}
	}
	if v := byID["8227"]; v.Schema != "Vessel" || !strings.Contains(v.RegNumbersJSON, "IMO 9288693") {
		t.Fatalf("unexpected AU vessel: %+v", v)
	} else if im := extractIMOTokens(v.Remarks, v.RegNumbersJSON); len(im) != 2 {
		t.Fatalf("expected both 9288693 and 5344160 extracted, got %v", im)
	}
}

func TestPhase3_GetSourceHealthReportsAll7Regimes(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:p3health?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.WatchlistEntity{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	now := time.Now()
	for _, src := range allWatchlistSources {
		_ = db.Create(&models.WatchlistEntity{
			Source: src, ExternalID: "1", Schema: "Company", PrimaryName: "Test " + src, NormalizedName: "test", SyncedAt: now,
		}).Error
	}
	svc := NewWatchlistSyncService(db)
	if _, err := svc.LoadFromDB(); err != nil {
		t.Fatalf("LoadFromDB: %v", err)
	}
	h := svc.GetSourceHealth()
	if len(h.Sources) != 8 || h.TotalEntries != 8 || h.IsStale {
		t.Fatalf("expected 8 fresh regimes, got %+v", h)
	}
}
