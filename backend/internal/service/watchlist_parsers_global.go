package service

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"exim-backend/internal/compliance"
	"exim-backend/internal/models"

	"github.com/xuri/excelize/v2"
)

const (
	caSEMAURL     = "https://www.international.gc.ca/world-monde/assets/office_docs/international_relations-relations_internationales/sanctions/sema-lmes.xml"
	chSECOURL     = "https://www.sesam.search.admin.ch/sesam-search-web/pages/downloadXmlGesamtliste.xhtml?action=downloadXmlGesamtlisteAction&lang=en"
	auDFATURL     = "https://www.dfat.gov.au/sites/default/files/Australian_Sanctions_Consolidated_List.xlsx"
	usTradeCSLURL = "https://data.trade.gov/downloadable_consolidated_screening_list/v1/consolidated.json"
)

var reNumericRefPrefix = regexp.MustCompile(`^(\d+)`)

var sanctionsCountryAliases = map[string]string{
	"myanmar (burma)":                           "MM",
	"burma":                                     "MM",
	"dprk":                                      "KP",
	"democratic people's republic of korea":     "KP",
	"iran (islamic republic of)":                "IR",
	"iran, islamic republic of":                 "IR",
	"syrian arab republic":                      "SY",
	"russian federation":                        "RU",
	"russia":                                    "RU",
	"belarus":                                   "BY",
	"venezuela (bolivarian republic of)":        "VE",
	"congo (democratic republic)":               "CD",
	"democratic republic of the congo":          "CD",
	"congo, democratic republic of the":         "CD",
	"palestine":                                 "PS",
	"state of palestine":                        "PS",
	"occupied palestinian territories":          "PS",
	"people's republic of china":                "CN",
	"china":                                     "CN",
	"hong kong":                                 "HK",
	"hong kong sar":                             "HK",
	"moldova (republic of)":                     "MD",
	"republic of moldova":                       "MD",
	"korea, republic of":                        "KR",
	"south korea":                               "KR",
	"north korea":                               "KP",
	"united states of america":                  "US",
	"usa":                                       "US",
	"uk":                                        "GB",
	"uae":                                       "AE",
	"turkey":                                    "TR",
	"türkiye":                                   "TR",
}

// strictCountryISO2 returns a lowercase ISO-2 country code ONLY for real countries
// (prevents street fragments, postal codes, or thematic sanctions titles polluting countries_json).
func strictCountryISO2(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if code, ok := sanctionsCountryAliases[strings.ToLower(s)]; ok {
		return strings.ToLower(code)
	}
	cand := strings.ToUpper(normalizeCountryISO2(s))
	if len(cand) != 2 || cand[0] < 'A' || cand[0] > 'Z' || cand[1] < 'A' || cand[1] > 'Z' {
		return ""
	}
	if cand == "PS" || cand == "XK" {
		return strings.ToLower(cand)
	}
	if _, ok := compliance.LookupCountry(cand); !ok {
		return ""
	}
	return strings.ToLower(cand)
}

// ── 1. Canada SEMA (Global Affairs Canada XML) ───────────────────────────────

type caSEMADoc struct {
	Records []caSEMARecord `xml:"record"`
}

type caSEMARecord struct {
	Country       string `xml:"Country-Pays"`
	LastName      string `xml:"LastName-NomDeFamille"`
	GivenName     string `xml:"GivenName-Prenom"`
	EntityOrShip  string `xml:"EntityOrShip-EntiteOuNavire"`
	Aliases       string `xml:"Aliases-Alias"`
	DOBOrBuild    string `xml:"DateOfBirthOrShipBuildDate-DateDeNaissanceOuDateDeConstructionDuNavire"`
	TitleOrType   string `xml:"TitleOrShipType-TitreOuTypeDeNavire"`
	ShipIMO       string `xml:"ShipIMONumber-NumeroOMIDuNavire"`
	Schedule      string `xml:"Schedule-Annexe"`
	Item          string `xml:"Item-NumeroDarticle"`
	DateOfListing string `xml:"DateOfListing-DateDinscription"`
}

func (s *WatchlistSyncService) fetchAndParseCA(now time.Time) ([]models.WatchlistEntity, error) {
	raw, err := s.fetchBytes(caSEMAURL)
	if err != nil {
		return nil, err
	}
	return parseCASEMAXML(raw, now)
}

func parseCASEMAXML(raw []byte, now time.Time) ([]models.WatchlistEntity, error) {
	var doc caSEMADoc
	if err := xml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse CA SEMA XML: %w", err)
	}

	out := make([]models.WatchlistEntity, 0, len(doc.Records))
	seenIDs := make(map[string]bool, len(doc.Records))

	for idx, rec := range doc.Records {
		countryRaw := strings.TrimSpace(rec.Country)
		countryEN := countryRaw
		if slash := strings.Index(countryRaw, "/"); slash > 0 {
			countryEN = strings.TrimSpace(countryRaw[:slash])
		}

		entityOrShip := strings.TrimSpace(rec.EntityOrShip)
		given := strings.TrimSpace(rec.GivenName)
		last := strings.TrimSpace(rec.LastName)
		shipIMO := reNonDigits.ReplaceAllString(strings.TrimSpace(rec.ShipIMO), "")
		shipType := strings.TrimSpace(rec.TitleOrType)

		var primary, schema string
		if entityOrShip != "" {
			primary = entityOrShip
			typeLow := strings.ToLower(shipType)
			if len(shipIMO) == 7 || strings.Contains(typeLow, "vessel") || strings.Contains(typeLow, "ship") || strings.Contains(typeLow, "tanker") || strings.Contains(typeLow, "cargo") {
				schema = "Vessel"
			} else {
				schema = "Company"
			}
		} else {
			parts := make([]string, 0, 2)
			if given != "" {
				parts = append(parts, given)
			}
			if last != "" {
				parts = append(parts, last)
			}
			primary = strings.Join(parts, " ")
			schema = "Person"
		}
		if primary == "" {
			continue
		}

		// Stable unique ID from (Country, Schedule, Item)
		extID := fmt.Sprintf("%s|%s|%s", strings.ToLower(countryEN), strings.TrimSpace(rec.Schedule), strings.TrimSpace(rec.Item))
		if extID == "||" {
			extID = fmt.Sprintf("ca-row-%d", idx+1)
		}
		if len(extID) > 100 {
			sum := sha256.Sum256([]byte(extID))
			extID = "ca:" + hex.EncodeToString(sum[:])[:32]
		}
		if seenIDs[extID] {
			extID = fmt.Sprintf("%s#%d", extID, idx+1)
		}
		seenIDs[extID] = true

		aliases := make([]string, 0)
		if rawAl := strings.TrimSpace(rec.Aliases); rawAl != "" {
			for _, part := range strings.Split(rawAl, ";") {
				if al := strings.TrimSpace(part); al != "" && !strings.EqualFold(al, primary) {
					aliases = append(aliases, al)
				}
			}
		}

		countries := make([]string, 0, 1)
		if iso := strictCountryISO2(countryEN); iso != "" {
			countries = append(countries, iso)
		}

		programs := make([]string, 0, 1)
		if prog := strings.TrimSpace(countryEN); prog != "" {
			if sched := strings.TrimSpace(rec.Schedule); sched != "" {
				programs = append(programs, fmt.Sprintf("SEMA-%s (%s)", prog, sched))
			} else {
				programs = append(programs, "SEMA-"+prog)
			}
		}

		regNums := make([]string, 0, 2)
		if len(shipIMO) == 7 {
			regNums = append(regNums, "IMO "+shipIMO)
		}
		remarksParts := make([]string, 0, 3)
		if shipType != "" {
			remarksParts = append(remarksParts, shipType)
		}
		if dob := strings.TrimSpace(rec.DOBOrBuild); dob != "" {
			remarksParts = append(remarksParts, "DOB/Build: "+dob)
		}
		if dl := strings.TrimSpace(rec.DateOfListing); dl != "" {
			remarksParts = append(remarksParts, "Listed: "+dl)
		}
		remarks := strings.Join(remarksParts, "; ")
		regNums = append(regNums, extractRemarksIDs(remarks)...)

		out = append(out, buildWatchlistModel(SourceCA, extID, schema, primary, aliases, countries, programs, regNums, remarks, now))
	}

	return out, nil
}

// ── 2. Switzerland SECO (SESAM Streaming XML Parser) ─────────────────────────
// Excludes de-listed targets (max de-listed date >= max listed/re-listed date)
// so historical de-listed companies never trigger false positive blocks.

type secoTargetXML struct {
	SSID          string `xml:"ssid,attr"`
	SanctionsSet  string `xml:"sanctions-set-id"`
	Individual    *secoEntityBody `xml:"individual"`
	Entity        *secoEntityBody `xml:"entity"`
	Object        *secoObjectBody `xml:"object"`
	Modifications []struct {
		Type          string `xml:"modification-type,attr"`
		EffectiveDate string `xml:"effective-date,attr"`
		EnactmentDate string `xml:"enactment-date,attr"`
	} `xml:"modification"`
}

type secoEntityBody struct {
	Identities    []secoIdentity `xml:"identity"`
	Justification string         `xml:"justification"`
	OtherInfo     []string       `xml:"other-information"`
}

type secoObjectBody struct {
	ObjectType    string         `xml:"object-type,attr"`
	Identities    []secoIdentity `xml:"identity"`
	Justification string         `xml:"justification"`
	OtherInfo     []string       `xml:"other-information"`
}

type secoIdentity struct {
	Main          bool              `xml:"main,attr"`
	Names         []secoName        `xml:"name"`
	Addresses     []secoAddress     `xml:"address"`
	Citizenships  []secoCitizen     `xml:"citizenship"`
	Nationalities []secoNationality `xml:"nationality"`
	PlaceOfBirth  []secoAddress     `xml:"place-of-birth"`
	Documents     []secoIDDoc       `xml:"identifying-document"`
	OtherInfo     []string          `xml:"other-information"`
}

type secoName struct {
	Type  string         `xml:"name-type,attr"`
	Lang  string         `xml:"lang,attr"`
	Parts []secoNamePart `xml:"name-part"`
}

type secoNamePart struct {
	Order    int      `xml:"order,attr"`
	Type     string   `xml:"name-part-type,attr"`
	Value    string   `xml:"value"`
	Variants []string `xml:"spelling-variant"`
}

type secoAddress struct {
	PlaceID string `xml:"place-id,attr"`
	Country struct {
		ISO  string `xml:"iso-code,attr"`
		Name string `xml:",chardata"`
	} `xml:"country"`
}

type secoCitizen struct {
	PlaceID string `xml:"place-id,attr"`
	Country struct {
		ISO  string `xml:"iso-code,attr"`
		Name string `xml:",chardata"`
	} `xml:"country"`
}

type secoNationality struct {
	PlaceID string `xml:"place-id,attr"`
	Country struct {
		ISO  string `xml:"iso-code,attr"`
		Name string `xml:",chardata"`
	} `xml:"country"`
}

type secoIDDoc struct {
	Type    string `xml:"document-type,attr"`
	Number  string `xml:"number"`
	Country struct {
		ISO string `xml:"iso-code,attr"`
	} `xml:"country"`
}

func (s *WatchlistSyncService) fetchAndParseCH(now time.Time) ([]models.WatchlistEntity, error) {
	raw, err := s.fetchBytes(chSECOURL)
	if err != nil {
		return nil, err
	}
	return parseCHSECOXML(bytes.NewReader(raw), now)
}

func secoTargetIsActive(t *secoTargetXML) bool {
	var maxDelisted, maxListed string
	hasDelisted := false
	for _, m := range t.Modifications {
		dt := strings.TrimSpace(m.EffectiveDate)
		if dt == "" {
			dt = strings.TrimSpace(m.EnactmentDate)
		}
		switch strings.ToLower(strings.TrimSpace(m.Type)) {
		case "de-listed":
			hasDelisted = true
			if dt > maxDelisted {
				maxDelisted = dt
			}
		case "listed", "re-listed":
			if dt > maxListed {
				maxListed = dt
			}
		}
	}
	if !hasDelisted {
		return true
	}
	return maxListed > maxDelisted
}

func buildSECOName(n secoName) string {
	// Keep name parts ordered naturally: for whole-name return directly;
	// for person names assemble given-name + father-name + family-name.
	var whole, given, middle, family string
	var others []string
	for _, p := range n.Parts {
		v := strings.TrimSpace(p.Value)
		if v == "" {
			continue
		}
		switch p.Type {
		case "whole-name":
			whole = v
		case "given-name":
			given = v
		case "father-name", "middle-name":
			middle = v
		case "family-name":
			family = v
		default:
			others = append(others, v)
		}
	}
	if whole != "" {
		return whole
	}
	parts := make([]string, 0, 4)
	if given != "" {
		parts = append(parts, given)
	}
	if middle != "" {
		parts = append(parts, middle)
	}
	if family != "" {
		parts = append(parts, family)
	}
	parts = append(parts, others...)
	return strings.TrimSpace(strings.Join(parts, " "))
}

func parseCHSECOXML(r io.Reader, now time.Time) ([]models.WatchlistEntity, error) {
	dec := xml.NewDecoder(r)
	setToProgram := make(map[string]string)
	placeToISO := make(map[string]string)
	type pendingSECO struct {
		model     models.WatchlistEntity
		ctrySet   map[string]bool
		placeIDs  []string
		progSetID string
	}
	pending := make([]pendingSECO, 0, 9500)

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("stream CH SECO XML: %w", err)
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "place":
			// Top-level <place ssid="..."><country iso-code="BY">Belarus</country></place>
			var pl struct {
				SSID    string `xml:"ssid,attr"`
				Country struct {
					ISO  string `xml:"iso-code,attr"`
					Name string `xml:",chardata"`
				} `xml:"country"`
			}
			if err := dec.DecodeElement(&pl, &se); err != nil {
				continue
			}
			if pl.SSID == "" {
				continue
			}
			iso := strings.ToLower(strings.TrimSpace(pl.Country.ISO))
			if len(iso) != 2 || iso == "00" {
				if norm := normalizeCountryISO2(pl.Country.Name); norm != "" {
					iso = strings.ToLower(norm)
				}
			}
			if len(iso) == 2 && iso != "00" {
				placeToISO[pl.SSID] = iso
			}

		case "sanctions-program":
			var prog struct {
				Keys []struct {
					Lang string `xml:"lang,attr"`
					Val  string `xml:",chardata"`
				} `xml:"program-key"`
				Sets []struct {
					SSID string `xml:"ssid,attr"`
				} `xml:"sanctions-set"`
			}
			if err := dec.DecodeElement(&prog, &se); err != nil {
				continue
			}
			var label string
			for _, k := range prog.Keys {
				if k.Lang == "eng" && strings.TrimSpace(k.Val) != "" {
					label = strings.TrimSpace(k.Val)
					break
				}
			}
			if label == "" && len(prog.Keys) > 0 {
				label = strings.TrimSpace(prog.Keys[0].Val)
			}
			for _, ss := range prog.Sets {
				if ss.SSID != "" && label != "" {
					setToProgram[ss.SSID] = label
				}
			}

		case "target":
			var t secoTargetXML
			if err := dec.DecodeElement(&t, &se); err != nil {
				continue
			}
			if t.SSID == "" || !secoTargetIsActive(&t) {
				continue
			}

			var schema string
			var identities []secoIdentity
			var justification string
			var extraInfo []string

			switch {
			case t.Individual != nil:
				schema = "Person"
				identities = t.Individual.Identities
				justification = t.Individual.Justification
				extraInfo = t.Individual.OtherInfo
			case t.Entity != nil:
				schema = "Company"
				identities = t.Entity.Identities
				justification = t.Entity.Justification
				extraInfo = t.Entity.OtherInfo
			case t.Object != nil:
				if strings.EqualFold(t.Object.ObjectType, "vessel") {
					schema = "Vessel"
				} else {
					schema = "Company"
				}
				identities = t.Object.Identities
				justification = t.Object.Justification
				extraInfo = t.Object.OtherInfo
			default:
				continue
			}

			var primary string
			aliasSet := make(map[string]bool)
			ctrySet := make(map[string]bool)
			placeIDs := make([]string, 0, 2)
			regSet := make(map[string]bool)
			remarksParts := make([]string, 0, 4)

			if j := strings.TrimSpace(justification); j != "" {
				remarksParts = append(remarksParts, j)
			}
			for _, oi := range extraInfo {
				if s := strings.TrimSpace(oi); s != "" {
					remarksParts = append(remarksParts, s)
				}
			}

			for _, idn := range identities {
				for _, nm := range idn.Names {
					full := buildSECOName(nm)
					if full != "" {
						if nm.Type == "primary-name" && (primary == "" || (idn.Main && nm.Lang == "eng")) {
							if primary != "" && !strings.EqualFold(primary, full) {
								aliasSet[primary] = true
							}
							primary = full
						} else if !strings.EqualFold(full, primary) {
							aliasSet[full] = true
						}
					}
					for _, p := range nm.Parts {
						for _, v := range p.Variants {
							if vt := strings.TrimSpace(v); vt != "" && len(vt) >= 3 && !strings.EqualFold(vt, primary) {
								aliasSet[vt] = true
							}
						}
					}
				}
				for _, addr := range idn.Addresses {
					iso := strings.ToLower(strings.TrimSpace(addr.Country.ISO))
					if len(iso) == 2 && iso != "00" {
						ctrySet[iso] = true
					}
					if addr.PlaceID != "" {
						placeIDs = append(placeIDs, addr.PlaceID)
					}
				}
				for _, pob := range idn.PlaceOfBirth {
					iso := strings.ToLower(strings.TrimSpace(pob.Country.ISO))
					if len(iso) == 2 && iso != "00" {
						ctrySet[iso] = true
					}
					if pob.PlaceID != "" {
						placeIDs = append(placeIDs, pob.PlaceID)
					}
				}
				for _, cit := range idn.Citizenships {
					iso := strings.ToLower(strings.TrimSpace(cit.Country.ISO))
					if len(iso) == 2 && iso != "00" {
						ctrySet[iso] = true
					}
					if cit.PlaceID != "" {
						placeIDs = append(placeIDs, cit.PlaceID)
					}
				}
				for _, nat := range idn.Nationalities {
					iso := strings.ToLower(strings.TrimSpace(nat.Country.ISO))
					if len(iso) == 2 && iso != "00" {
						ctrySet[iso] = true
					}
					if nat.PlaceID != "" {
						placeIDs = append(placeIDs, nat.PlaceID)
					}
				}
				for _, doc := range idn.Documents {
					num := strings.TrimSpace(doc.Number)
					if num != "" {
						if strings.Contains(strings.ToLower(doc.Type), "imo") {
							regSet["IMO "+num] = true
						} else if strings.Contains(strings.ToLower(doc.Type), "swift") || strings.Contains(strings.ToLower(doc.Type), "bic") {
							regSet["SWIFT "+num] = true
						} else {
							regSet[num] = true
						}
					}
				}
				for _, oi := range idn.OtherInfo {
					if s := strings.TrimSpace(oi); s != "" {
						remarksParts = append(remarksParts, s)
					}
				}
			}

			if primary == "" {
				continue
			}
			delete(aliasSet, primary)
			programs := make([]string, 0, 1)
			if p := setToProgram[strings.TrimSpace(t.SanctionsSet)]; p != "" {
				programs = append(programs, p)
			}
			remarks := strings.Join(remarksParts, "\n")
			for _, idTok := range extractRemarksIDs(remarks) {
				regSet[idTok] = true
			}

			pending = append(pending, pendingSECO{
				model:     buildWatchlistModel(SourceCH, t.SSID, schema, primary, mapKeys(aliasSet), mapKeys(ctrySet), programs, mapKeys(regSet), remarks, now),
				ctrySet:   ctrySet,
				placeIDs:  placeIDs,
				progSetID: strings.TrimSpace(t.SanctionsSet),
			})
		}
	}

	out := make([]models.WatchlistEntity, 0, len(pending))
	for _, p := range pending {
		for _, pid := range p.placeIDs {
			if iso := placeToISO[pid]; iso != "" {
				p.ctrySet[iso] = true
			}
		}
		if len(p.ctrySet) > 0 {
			if cb, err := json.Marshal(mapKeys(p.ctrySet)); err == nil {
				p.model.CountriesJSON = string(cb)
			}
		}
		if p.model.ProgramsJSON == "[]" && p.progSetID != "" {
			if label := setToProgram[p.progSetID]; label != "" {
				if pb, err := json.Marshal([]string{label}); err == nil {
					p.model.ProgramsJSON = string(pb)
				}
			}
		}
		out = append(out, p.model)
	}
	return out, nil
}

// ── 3. Australia DFAT (Consolidated List XLSX) ───────────────────────────────

func (s *WatchlistSyncService) fetchAndParseAU(now time.Time) ([]models.WatchlistEntity, error) {
	raw, err := s.fetchBytes(auDFATURL)
	if err != nil {
		return nil, err
	}
	return parseAUDFATXLSX(raw, now)
}

func parseAUDFATXLSX(raw []byte, now time.Time) ([]models.WatchlistEntity, error) {
	f, err := excelize.OpenReader(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("open AU DFAT XLSX: %w", err)
	}
	defer func() { _ = f.Close() }()

	sheetName := "Consolidated List"
	idx, err := f.GetSheetIndex(sheetName)
	if err != nil || idx < 0 {
		list := f.GetSheetList()
		if len(list) == 0 {
			return nil, fmt.Errorf("AU DFAT XLSX has no sheets")
		}
		sheetName = list[0]
	}

	rows, err := f.Rows(sheetName)
	if err != nil {
		return nil, fmt.Errorf("stream AU DFAT sheet %s: %w", sheetName, err)
	}
	defer func() { _ = rows.Close() }()

	if !rows.Next() {
		return nil, fmt.Errorf("AU DFAT XLSX is empty")
	}
	header, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("read AU DFAT header: %w", err)
	}
	col := make(map[string]int, len(header))
	for i, h := range header {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	get := func(rec []string, key string) string {
		if i, ok := col[key]; ok && i < len(rec) {
			return strings.TrimSpace(rec[i])
		}
		return ""
	}

	type auAgg struct {
		id       string
		schema   string
		primary  string
		aliases  map[string]bool
		ctries   map[string]bool
		programs map[string]bool
		regs     map[string]bool
		remarks  string
	}
	byID := make(map[string]*auAgg, 6000)

	for rows.Next() {
		rec, err := rows.Columns()
		if err != nil {
			continue
		}
		ref := get(rec, "reference")
		name := get(rec, "name of individual or entity")
		if ref == "" || name == "" {
			continue
		}
		baseID := ref
		if m := reNumericRefPrefix.FindStringSubmatch(ref); len(m) == 2 {
			baseID = m[1]
		}

		agg := byID[baseID]
		if agg == nil {
			tp := strings.ToLower(get(rec, "type"))
			schema := "Company"
			switch tp {
			case "individual":
				schema = "Person"
			case "vessel":
				schema = "Vessel"
			}
			agg = &auAgg{
				id:       baseID,
				schema:   schema,
				aliases:  map[string]bool{},
				ctries:   map[string]bool{},
				programs: map[string]bool{},
				regs:     map[string]bool{},
			}
			byID[baseID] = agg
		}

		nameType := strings.ToLower(get(rec, "name type"))
		if nameType == "primary name" || agg.primary == "" {
			if nameType == "primary name" && agg.primary != "" && !strings.EqualFold(agg.primary, name) {
				agg.aliases[agg.primary] = true
			}
			agg.primary = name
		} else if !strings.EqualFold(agg.primary, name) {
			agg.aliases[name] = true
		}

		if cit := get(rec, "citizenship"); cit != "" {
			for _, part := range strings.FieldsFunc(cit, func(r rune) bool { return r == ',' || r == ';' || r == '/' }) {
				if iso := strictCountryISO2(part); iso != "" {
					agg.ctries[iso] = true
				}
			}
		}
		if addr := get(rec, "address"); addr != "" {
			// Extract ONLY verified ISO-2 countries from address clauses (never street/postal text).
			for _, seg := range strings.FieldsFunc(addr, func(r rune) bool { return r == ',' || r == ';' || r == '\n' || r == '.' }) {
				cand := strings.TrimSpace(seg)
				if cand != "" && len(cand) >= 4 && len(cand) <= 45 {
					if iso := strictCountryISO2(cand); iso != "" {
						agg.ctries[iso] = true
					}
				}
			}
		}
		if comm := get(rec, "committees"); comm != "" {
			agg.programs[comm] = true
		}
		if imo := reNonDigits.ReplaceAllString(get(rec, "imo number"), ""); len(imo) == 7 {
			agg.regs["IMO "+imo] = true
		}
		if info := get(rec, "additional information"); info != "" && agg.remarks == "" {
			agg.remarks = info
			for _, tok := range extractRemarksIDs(info) {
				agg.regs[tok] = true
			}
		}
	}

	out := make([]models.WatchlistEntity, 0, len(byID))
	for _, a := range byID {
		if a.primary == "" {
			continue
		}
		delete(a.aliases, a.primary)
		out = append(out, buildWatchlistModel(SourceAU, a.id, a.schema, a.primary, mapKeys(a.aliases), mapKeys(a.ctries), mapKeys(a.programs), mapKeys(a.regs), a.remarks, now))
	}
	return out, nil
}

// ── 4. US Trade Consolidated Screening List (BIS Entity List, DPL, UVL, MEU, SSI, ITAR, CMIC) ──
// Skips Treasury SDN rows to avoid duplicating us_ofac_sdn while keeping Non-SDN CMIC / NS-MBS.

type usCSLResponse struct {
	Results []usCSLRecord `json:"results"`
}

type usCSLRecord struct {
	ID                   string   `json:"id"`
	EntityNumber         string   `json:"entity_number"`
	Source               string   `json:"source"`
	Type                 string   `json:"type"`
	Name                 string   `json:"name"`
	AltNames             []string `json:"alt_names"`
	Programs             []string `json:"programs"`
	Remarks              string   `json:"remarks"`
	SourceInformationURL string   `json:"source_information_url"`
	Nationalities        []string `json:"nationalities"`
	Citizenships         []string `json:"citizenships"`
	Addresses            []struct {
		Country string `json:"country"`
	} `json:"addresses"`
	IDs []struct {
		Type    string `json:"type"`
		Number  string `json:"number"`
		Country string `json:"country"`
	} `json:"ids"`
}

var cslNoiseIDTypeKeywords = []string{
	"secondary sanctions", "executive order", "website", "email", "target type",
	"issuer name", "equity ticker", "listing date", "divestment date", "effective date",
	"additional sanctions", "gender", "title", "phone", "fax",
}

func isCSLUsefulIDType(idType string) bool {
	low := strings.ToLower(strings.TrimSpace(idType))
	if low == "" {
		return false
	}
	for _, noise := range cslNoiseIDTypeKeywords {
		if strings.Contains(low, noise) {
			return false
		}
	}
	return true
}

func (s *WatchlistSyncService) fetchAndParseCSL(now time.Time) ([]models.WatchlistEntity, error) {
	raw, err := s.fetchBytes(usTradeCSLURL)
	if err != nil {
		return nil, err
	}
	return parseUSTradeCSLJSON(raw, now)
}

func parseUSTradeCSLJSON(raw []byte, now time.Time) ([]models.WatchlistEntity, error) {
	var doc usCSLResponse
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse US Trade CSL JSON: %w", err)
	}

	out := make([]models.WatchlistEntity, 0, 7500)
	seenIDs := make(map[string]bool, 7500)

	for idx, rec := range doc.Results {
		src := strings.TrimSpace(rec.Source)
		// Skip Treasury SDN (already loaded via us_ofac_sdn), but KEEP Non-SDN CMIC & NS-MBS.
		if strings.Contains(src, "SDN") && !strings.Contains(src, "Non-SDN") {
			continue
		}
		primary := strings.TrimSpace(rec.Name)
		if primary == "" {
			continue
		}

		extID := strings.TrimSpace(rec.ID)
		if extID == "" {
			extID = fmt.Sprintf("csl-%d", idx+1)
		}
		if len(extID) > 100 {
			sum := sha256.Sum256([]byte(extID))
			extID = "csl:" + hex.EncodeToString(sum[:])[:32]
		}
		if seenIDs[extID] {
			extID = fmt.Sprintf("%s#%d", extID, idx+1)
		}
		seenIDs[extID] = true

		schema := "Company"
		switch strings.ToLower(strings.TrimSpace(rec.Type)) {
		case "individual":
			schema = "Person"
		case "vessel":
			schema = "Vessel"
		}

		aliasSet := make(map[string]bool)
		for _, a := range rec.AltNames {
			if t := strings.TrimSpace(a); t != "" && !strings.EqualFold(t, primary) {
				aliasSet[t] = true
			}
		}

		ctrySet := make(map[string]bool)
		for _, addr := range rec.Addresses {
			if iso := strictCountryISO2(addr.Country); iso != "" {
				ctrySet[iso] = true
			}
		}
		for _, nat := range rec.Nationalities {
			if iso := strictCountryISO2(nat); iso != "" {
				ctrySet[iso] = true
			}
		}
		for _, cit := range rec.Citizenships {
			if iso := strictCountryISO2(cit); iso != "" {
				ctrySet[iso] = true
			}
		}

		progSet := make(map[string]bool)
		if src != "" {
			progSet[src] = true
		}
		for _, p := range rec.Programs {
			if t := strings.TrimSpace(p); t != "" {
				progSet[t] = true
			}
		}

		regSet := make(map[string]bool)
		for _, idObj := range rec.IDs {
			num := strings.TrimSpace(idObj.Number)
			if num == "" || !isCSLUsefulIDType(idObj.Type) {
				continue
			}
			tLow := strings.ToLower(idObj.Type)
			switch {
			case strings.Contains(tLow, "swift") || strings.Contains(tLow, "bic"):
				regSet["SWIFT "+num] = true
			case strings.Contains(tLow, "imo"):
				regSet["IMO "+num] = true
			case strings.Contains(tLow, "lei"):
				regSet["LEI "+num] = true
			case strings.Contains(tLow, "inn"):
				regSet["INN "+num] = true
			case strings.Contains(tLow, "ogrn"):
				regSet["OGRN "+num] = true
			case strings.Contains(tLow, "uscc") || strings.Contains(tLow, "unified social credit"):
				regSet["USCC "+num] = true
			default:
				regSet[num] = true
			}
			if iso := strictCountryISO2(idObj.Country); iso != "" {
				ctrySet[iso] = true
			}
		}

		remarks := strings.TrimSpace(rec.Remarks)
		if remarks == "" && src != "" {
			remarks = src
		}
		for _, idTok := range extractRemarksIDs(remarks) {
			regSet[idTok] = true
		}

		out = append(out, buildWatchlistModel(SourceCSL, extID, schema, primary, mapKeys(aliasSet), mapKeys(ctrySet), mapKeys(progSet), mapKeys(regSet), remarks, now))
	}

	return out, nil
}
