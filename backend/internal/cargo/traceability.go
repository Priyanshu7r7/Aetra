package cargo

import (
	_ "embed"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"exim-backend/internal/models"

	"github.com/xuri/excelize/v2"
)

// TrackingTier enumerates the 3-tier EXIM commodity traceability model (Odoo/SAP/NetSuite).
const (
	TrackingTierNone   = "NONE"
	TrackingTierLot    = "LOT"
	TrackingTierSerial = "SERIAL"
)

// TraceabilityMode enumerates supported shipment identification workflows.
const (
	TraceModeNone     = "NONE"
	TraceModeRange    = "RANGE"
	TraceModeSingle   = "SINGLE"
	TraceModeManifest = "MANIFEST"
)

const (
	maxManifestBytes      = 5 << 20 // 5 MB bounded streaming guard
	maxManifestRows       = 50000
	maxStoredManifestRows = 5000
	maxRangeCount         = 1000000
	DefaultRowsPerSheet   = 40
)

// TraceabilityManifestRow represents one itemized identifier entry for SSOT annex sheets.
type TraceabilityManifestRow struct {
	Seq         int    `json:"seq"`
	ID          string `json:"id"`
	SecondaryID string `json:"secondary_id,omitempty"`
	Group       string `json:"group,omitempty"`
	Notes       string `json:"notes,omitempty"`
}

// TraceabilityContinuationPage represents one A4 Continuation Sheet (Page 2..N) matching UCP 600 / ISBP.
type TraceabilityContinuationPage struct {
	PageNumber    int                       `json:"page_number"`
	TotalPages    int                       `json:"total_pages"`
	DisplayPage   int                       `json:"display_page"`
	TotalDocPages int                       `json:"total_doc_pages"`
	SubTotalCount int                       `json:"subtotal_count"`
	IsLastPage    bool                      `json:"is_last_page"`
	Rows          []TraceabilityManifestRow `json:"rows"`
}

// ParsedManifestResult bundles summary metrics and compact itemized rows extracted in one streaming pass.
type ParsedManifestResult struct {
	Meta TraceabilityMeta          `json:"meta"`
	Rows []TraceabilityManifestRow `json:"rows,omitempty"`
}

// TraceabilityProfile defines HS-specific UI and PDF wording resolved in O(1).
type TraceabilityProfile struct {
	TrackingTier      string `json:"tracking_tier"`
	Label             string `json:"label"`
	DocumentLabel     string `json:"document_label"`
	SingularUnit      string `json:"singular_unit"`
	Placeholder       string `json:"placeholder"`
	SinglePlaceholder string `json:"single_placeholder"`
	RangeExample      string `json:"range_example"`
	AnnexHint         string `json:"annex_hint"`
	AnnexPrompt       string `json:"annex_prompt"`
	PreferAnnexSlot   string `json:"prefer_annex_slot"`
}

// TraceabilityMeta holds compact summary metrics derived cleanly via DSA helpers (no bloated raw tag arrays).
type TraceabilityMeta struct {
	Count           int64    `json:"count,omitempty"`
	FirstID         string   `json:"first_id,omitempty"`
	LastID          string   `json:"last_id,omitempty"`
	NormalizedRef   string   `json:"normalized_ref,omitempty"`
	OverlapMerged   bool     `json:"overlap_merged,omitempty"`
	DuplicateCount  int      `json:"duplicate_count,omitempty"`
	SampleDups      []string `json:"sample_dups,omitempty"`
	ManifestDocID   uint     `json:"manifest_doc_id,omitempty"`
	ManifestDocName string   `json:"manifest_doc_name,omitempty"`
	ManifestSlot    string   `json:"manifest_slot,omitempty"`
	AnnexAttached   bool     `json:"annex_attached,omitempty"`
	ParityStatus    string   `json:"parity_status,omitempty"` // "MATCHED", "MISMATCH", "UNSPECIFIED"
}

// TraceabilityResolution combines parsed range/manifest summary and invoice/packing-list clause.
type TraceabilityResolution struct {
	Mode          string           `json:"mode"`
	NormalizedRef string           `json:"normalized_ref"`
	Meta          TraceabilityMeta `json:"meta"`
	InvoiceClause string           `json:"invoice_clause"`
	PackingClause string           `json:"packing_clause"`
}

type numericInterval struct {
	prefix   string
	padWidth int
	start    int64
	end      int64
}

// TraceabilityPDFColumns defines HS-tailored PDF Continuation Table column headings resolved in O(1).
type TraceabilityPDFColumns struct {
	Title        string `json:"title"`
	PrimaryCol   string `json:"primary_col"`
	SecondaryCol string `json:"secondary_col"`
	GroupCol     string `json:"group_col"`
	NotesCol     string `json:"notes_col"`
	UnitLabel    string `json:"unit_label"`
}

type hsCatalogEntry struct {
	Profile    TraceabilityProfile
	PDFColumns TraceabilityPDFColumns
}

//go:embed hs_traceability_catalog.json
var hsTraceabilityCatalogRaw []byte

var (
	hsChapterTable      [98]hsCatalogEntry
	hsChapterHasEntry   [98]bool
	hs4OverrideTable    map[string]hsCatalogEntry
	hs6OverrideTable    map[string]hsCatalogEntry
	hsDefaultEntry      hsCatalogEntry
	nonCountableUnitSet map[string]struct{}
)

func init() {
	type rawArchetype struct {
		TraceabilityProfile
		PDFColumns TraceabilityPDFColumns `json:"pdf_columns"`
	}
	var parsed struct {
		DefaultArchetype   string                  `json:"default_archetype"`
		NonCountableUnits  []string                `json:"non_countable_units"`
		Archetypes         map[string]rawArchetype `json:"archetypes"`
		HS6Overrides       map[string]string       `json:"hs6_overrides"`
		HS4Overrides       map[string]string       `json:"hs4_overrides"`
		Chapters           map[string]string       `json:"chapters"`
	}
	if err := json.Unmarshal(hsTraceabilityCatalogRaw, &parsed); err != nil {
		panic("failed to load embedded hs_traceability_catalog.json: " + err.Error())
	}

	resolveArch := func(key string) hsCatalogEntry {
		if a, ok := parsed.Archetypes[key]; ok {
			return hsCatalogEntry{Profile: a.TraceabilityProfile, PDFColumns: a.PDFColumns}
		}
		if d, ok := parsed.Archetypes[parsed.DefaultArchetype]; ok {
			return hsCatalogEntry{Profile: d.TraceabilityProfile, PDFColumns: d.PDFColumns}
		}
		return hsCatalogEntry{Profile: defaultTraceabilityProfile()}
	}

	hsDefaultEntry = resolveArch(parsed.DefaultArchetype)
	hs6OverrideTable = make(map[string]hsCatalogEntry, len(parsed.HS6Overrides))
	for k, archKey := range parsed.HS6Overrides {
		hs6OverrideTable[k] = resolveArch(archKey)
	}
	hs4OverrideTable = make(map[string]hsCatalogEntry, len(parsed.HS4Overrides))
	for k, archKey := range parsed.HS4Overrides {
		hs4OverrideTable[k] = resolveArch(archKey)
	}
	for chStr, archKey := range parsed.Chapters {
		n, err := strconv.Atoi(chStr)
		if err == nil && n >= 1 && n <= 97 {
			hsChapterTable[n] = resolveArch(archKey)
			hsChapterHasEntry[n] = true
		}
	}
	nonCountableUnitSet = make(map[string]struct{}, len(parsed.NonCountableUnits))
	for _, u := range parsed.NonCountableUnits {
		if norm := strings.ToLower(strings.TrimSpace(u)); norm != "" {
			nonCountableUnitSet[norm] = struct{}{}
		}
	}
}

func resolveCatalogEntryForHS(hsCode string) hsCatalogEntry {
	digits := extractAsciiDigits(hsCode)
	if len(digits) >= 6 {
		if entry, ok := hs6OverrideTable[digits[:6]]; ok {
			return entry
		}
	}
	if len(digits) >= 4 {
		if entry, ok := hs4OverrideTable[digits[:4]]; ok {
			return entry
		}
	}
	if len(digits) >= 2 {
		if chNum, err := strconv.Atoi(digits[:2]); err == nil && chNum >= 1 && chNum <= 97 && hsChapterHasEntry[chNum] {
			return hsChapterTable[chNum]
		}
	}
	return hsDefaultEntry
}

// TraceabilityConfigForHS maps any 4/6/8/10-digit HS code (HS6 -> HS4 -> HS2 across all 97 chapters)
// to domain terminology and tracking tier in strict O(1) time from the embedded catalog.
func TraceabilityConfigForHS(hsCode string) TraceabilityProfile {
	return resolveCatalogEntryForHS(hsCode).Profile
}

// ResolveCatalogColumnsForHS returns domain-specific PDF Continuation Table headers in O(1) time.
func ResolveCatalogColumnsForHS(hsCode string) TraceabilityPDFColumns {
	return resolveCatalogEntryForHS(hsCode).PDFColumns
}

// IsCountableQuantityUnit returns false for weight/volume/length trade units (KG, MT, L, CBM, Meters)
// so 1-to-1 serial parity checks never false-alarm when serialized goods are invoiced by weight.
func IsCountableQuantityUnit(qtyUnit string) bool {
	u := strings.ToLower(strings.TrimSpace(qtyUnit))
	if u == "" {
		return true
	}
	if _, isWeightOrVol := nonCountableUnitSet[u]; isWeightOrVol {
		return false
	}
	return true
}

func defaultTraceabilityProfile() TraceabilityProfile {
	return TraceabilityProfile{
		TrackingTier:      TrackingTierNone,
		Label:             "Batch / Lot / Serial Identification",
		DocumentLabel:     "Batch / Serial Identification",
		SingularUnit:      "Units",
		Placeholder:       "e.g. BATCH-001 to BATCH-010",
		SinglePlaceholder: "e.g. BATCH-2026-01 or SN-001",
		RangeExample:      "BATCH-001 to BATCH-010",
		AnnexHint:         "Optional for general cargo — Shipping Marks & Container Seals are usually sufficient.",
		AnnexPrompt:       "Optionally attach a batch/serial CSV or PDF packing annex if requested by buyer.",
		PreferAnnexSlot:   "id_manifest",
	}
}

func extractAsciiDigits(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// ParseAndMergeRanges parses comma/semicolon/newline-separated serial or ear-tag ranges/literals,
// merges overlapping or adjacent intervals via O(K log K) sort + O(K) linear sweep,
// and deduplicates opaque tokens via O(1) HashSet lookup.
func ParseAndMergeRanges(raw string) (TraceabilityMeta, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return TraceabilityMeta{}, nil
	}

	rawSegments := splitSegments(trimmed)
	type groupKey struct {
		prefix   string
		padWidth int
	}

	groupOrder := make([]groupKey, 0, len(rawSegments))
	groups := make(map[groupKey][]numericInterval)
	seenGroups := make(map[groupKey]bool)

	opaqueOrder := make([]string, 0)
	seenOpaque := make(map[string]struct{})
	dupCount := 0

	for _, seg := range rawSegments {
		if seg == "" {
			continue
		}
		iv, isInterval, err := parseSegment(seg)
		if err != nil {
			return TraceabilityMeta{}, err
		}
		if isInterval {
			k := groupKey{prefix: iv.prefix, padWidth: iv.padWidth}
			if !seenGroups[k] {
				seenGroups[k] = true
				groupOrder = append(groupOrder, k)
			}
			groups[k] = append(groups[k], iv)
			continue
		}
		normLit := strings.ToUpper(seg)
		if _, exists := seenOpaque[normLit]; exists {
			dupCount++
			continue
		}
		seenOpaque[normLit] = struct{}{}
		opaqueOrder = append(opaqueOrder, seg)
	}

	var totalCount int64
	overlapMerged := false
	formattedParts := make([]string, 0, len(groupOrder)+len(opaqueOrder))
	firstID := ""
	lastID := ""

	for _, gk := range groupOrder {
		ivs := groups[gk]
		if len(ivs) > 1 {
			sort.Slice(ivs, func(i, j int) bool {
				if ivs[i].start != ivs[j].start {
					return ivs[i].start < ivs[j].start
				}
				return ivs[i].end < ivs[j].end
			})
		}

		merged := make([]numericInterval, 0, len(ivs))
		for _, cur := range ivs {
			if len(merged) == 0 {
				merged = append(merged, cur)
				continue
			}
			last := &merged[len(merged)-1]
			if cur.start <= last.end {
				overlapMerged = true
				if cur.end > last.end {
					last.end = cur.end
				}
			} else if cur.start == last.end+1 {
				overlapMerged = true
				last.end = cur.end
			} else {
				merged = append(merged, cur)
			}
		}

		for _, m := range merged {
			span := m.end - m.start + 1
			if totalCount+span > maxRangeCount {
				return TraceabilityMeta{}, fmt.Errorf("traceability range exceeds maximum supported batch size (%d)", maxRangeCount)
			}
			totalCount += span
			sStr := formatNumberToken(m.prefix, m.padWidth, m.start)
			eStr := formatNumberToken(m.prefix, m.padWidth, m.end)
			if firstID == "" {
				firstID = sStr
			}
			lastID = eStr
			if m.start == m.end {
				formattedParts = append(formattedParts, sStr)
			} else {
				formattedParts = append(formattedParts, fmt.Sprintf("%s to %s", sStr, eStr))
			}
		}
	}

	for _, lit := range opaqueOrder {
		totalCount++
		if firstID == "" {
			firstID = lit
		}
		lastID = lit
		formattedParts = append(formattedParts, lit)
	}

	return TraceabilityMeta{
		Count:          totalCount,
		FirstID:        firstID,
		LastID:         lastID,
		NormalizedRef:  strings.Join(formattedParts, ", "),
		OverlapMerged:  overlapMerged,
		DuplicateCount: dupCount,
	}, nil
}

func splitSegments(raw string) []string {
	return strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	})
}

func parseSegment(seg string) (numericInterval, bool, error) {
	s := strings.TrimSpace(seg)
	leftStr, rightStr, hasRange := splitRangePair(s)
	if !hasRange {
		pfx, digits, ok := splitTrailingDigits(s)
		if !ok {
			return numericInterval{}, false, nil
		}
		val, err := strconv.ParseInt(digits, 10, 64)
		if err != nil {
			return numericInterval{}, false, nil
		}
		return numericInterval{prefix: pfx, padWidth: len(digits), start: val, end: val}, true, nil
	}

	pfx1, d1, ok1 := splitTrailingDigits(leftStr)
	pfx2, d2, ok2 := splitTrailingDigits(rightStr)
	if !ok1 || !ok2 {
		return numericInterval{}, false, fmt.Errorf("invalid traceability range %q: endpoints must end with numeric sequence", seg)
	}

	// Support shorthand end like "IN-MH-0001 to 0200" when pfx2 is empty
	if pfx2 == "" && pfx1 != "" {
		pfx2 = pfx1
	}
	if !strings.EqualFold(pfx1, pfx2) {
		return numericInterval{}, false, fmt.Errorf("mismatched prefixes in range %q (%q vs %q)", seg, pfx1, pfx2)
	}

	v1, err1 := strconv.ParseInt(d1, 10, 64)
	v2, err2 := strconv.ParseInt(d2, 10, 64)
	if err1 != nil || err2 != nil {
		return numericInterval{}, false, fmt.Errorf("invalid numeric bounds in range %q", seg)
	}
	if v2 < v1 {
		return numericInterval{}, false, fmt.Errorf("range end (%d) cannot be smaller than range start (%d) in %q", v2, v1, seg)
	}
	if (v2 - v1 + 1) > maxRangeCount {
		return numericInterval{}, false, fmt.Errorf("range %q spans more than %d items", seg, maxRangeCount)
	}

	pad := len(d1)
	if len(d2) > pad {
		pad = len(d2)
	}
	return numericInterval{
		prefix:   pfx1,
		padWidth: pad,
		start:    v1,
		end:      v2,
	}, true, nil
}

func splitRangePair(seg string) (string, string, bool) {
	lower := strings.ToLower(seg)
	for _, sep := range []string{" to ", "..", " — ", " – "} {
		if idx := strings.Index(lower, sep); idx > 0 {
			left := strings.TrimSpace(seg[:idx])
			right := strings.TrimSpace(seg[idx+len(sep):])
			if left != "" && right != "" {
				return left, right, true
			}
		}
	}
	// Handle hyphenated range: either "A - B" or "9001-9050" or "IN-001-IN-200"
	if idx := strings.Index(seg, " - "); idx > 0 {
		left := strings.TrimSpace(seg[:idx])
		right := strings.TrimSpace(seg[idx+3:])
		if left != "" && right != "" {
			return left, right, true
		}
	}
	// Split at single '-' only if left ends with digit and right contains digits (e.g., "IN-001-0200" or "9001-9050")
	for i := 1; i < len(seg)-1; i++ {
		if seg[i] == '-' && unicode.IsDigit(rune(seg[i-1])) {
			left := strings.TrimSpace(seg[:i])
			right := strings.TrimSpace(seg[i+1:])
			if left != "" && right != "" {
				_, _, okL := splitTrailingDigits(left)
				_, _, okR := splitTrailingDigits(right)
				if okL && okR {
					return left, right, true
				}
			}
		}
	}
	return "", "", false
}

func splitTrailingDigits(tok string) (prefix string, digits string, ok bool) {
	tok = strings.TrimSpace(tok)
	if tok == "" {
		return "", "", false
	}
	i := len(tok)
	for i > 0 && tok[i-1] >= '0' && tok[i-1] <= '9' {
		i--
	}
	if i == len(tok) || (len(tok)-i) > 18 {
		return tok, "", false
	}
	return tok[:i], tok[i:], true
}

func formatNumberToken(prefix string, padWidth int, val int64) string {
	return fmt.Sprintf("%s%0*d", prefix, padWidth, val)
}

// ParseIdentifierManifest streams a CSV/TSV identification schedule in O(N) time and bounded memory,
// detecting duplicates in O(1) average lookup via a pre-sized HashSet.
func ParseIdentifierManifest(r io.Reader, expectedQty float64) (TraceabilityMeta, error) {
	res, err := ParseIdentifierManifestStream(r, "manifest.csv", expectedQty)
	if err != nil {
		return TraceabilityMeta{}, err
	}
	return res.Meta, nil
}

// ParseIdentifierManifestStream streams CSV, TSV, or XLSX files through a single O(N) HashSet pipeline,
// extracting both summary metadata and structured rows for SSOT Continuation Sheets.
func ParseIdentifierManifestStream(r io.Reader, fileName string, expectedQty float64) (ParsedManifestResult, error) {
	if r == nil {
		return ParsedManifestResult{}, errors.New("empty manifest reader")
	}

	ext := strings.ToLower(filepath.Ext(fileName))
	capHint := 256
	if expectedQty > 1 && expectedQty < float64(maxManifestRows) {
		capHint = int(expectedQty)
	}
	acc := &manifestAccumulator{
		seen:    make(map[string]struct{}, capHint),
		idCol:   -1,
		secCol:  -1,
		grpCol:  -1,
		noteCol: -1,
		rows:    make([]TraceabilityManifestRow, 0, minInt(capHint, maxStoredManifestRows)),
	}

	if ext == ".xlsx" {
		xf, err := excelize.OpenReader(io.LimitReader(r, maxManifestBytes))
		if err != nil {
			return ParsedManifestResult{}, fmt.Errorf("failed reading XLSX manifest: %w", err)
		}
		defer xf.Close()
		sheets := xf.GetSheetList()
		if len(sheets) == 0 {
			return ParsedManifestResult{}, errors.New("XLSX manifest contains no sheets")
		}
		rowsIter, err := xf.Rows(sheets[0])
		if err != nil {
			return ParsedManifestResult{}, fmt.Errorf("failed streaming XLSX rows: %w", err)
		}
		defer rowsIter.Close()
		for rowsIter.Next() {
			if acc.rawRowIdx >= maxManifestRows {
				break
			}
			rec, err := rowsIter.Columns()
			if err != nil {
				return ParsedManifestResult{}, fmt.Errorf("failed parsing XLSX row %d: %w", acc.rawRowIdx+1, err)
			}
			acc.consumeRow(rec)
		}
	} else {
		cr := csv.NewReader(io.LimitReader(r, maxManifestBytes))
		cr.FieldsPerRecord = -1
		cr.TrimLeadingSpace = true
		if ext == ".tsv" {
			cr.Comma = '\t'
		}
		for {
			rec, err := cr.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				return ParsedManifestResult{}, fmt.Errorf("failed parsing CSV manifest at row %d: %w", acc.rawRowIdx+1, err)
			}
			if acc.rawRowIdx >= maxManifestRows {
				break
			}
			acc.consumeRow(rec)
		}
	}

	summaryRef := ""
	if acc.firstID != "" && acc.lastID != "" {
		if acc.firstID == acc.lastID {
			summaryRef = acc.firstID
		} else {
			summaryRef = fmt.Sprintf("%s to %s", acc.firstID, acc.lastID)
		}
	}

	return ParsedManifestResult{
		Meta: TraceabilityMeta{
			Count:          acc.uniqCount,
			FirstID:        acc.firstID,
			LastID:         acc.lastID,
			NormalizedRef:  summaryRef,
			DuplicateCount: acc.dupCount,
			SampleDups:     acc.sampleDups,
			ParityStatus:   computeParityStatus(acc.uniqCount, expectedQty),
		},
		Rows: acc.rows,
	}, nil
}

type manifestAccumulator struct {
	seen       map[string]struct{}
	rawRowIdx  int
	idCol      int
	secCol     int
	grpCol     int
	noteCol    int
	firstID    string
	lastID     string
	uniqCount  int64
	dupCount   int
	sampleDups []string
	rows       []TraceabilityManifestRow
}

func (a *manifestAccumulator) consumeRow(rec []string) {
	a.rawRowIdx++
	if isEmptyRow(rec) {
		return
	}
	if a.idCol == -1 {
		if cols, isHeader := detectManifestColumns(rec); isHeader {
			a.idCol, a.secCol, a.grpCol, a.noteCol = cols.id, cols.sec, cols.grp, cols.note
			return
		}
		a.idCol = guessIDColumn(rec)
		a.assignFallbackSecondaryCols(len(rec))
	}
	if a.idCol < 0 || a.idCol >= len(rec) {
		return
	}
	rawVal := strings.TrimSpace(rec[a.idCol])
	if rawVal == "" {
		return
	}
	normKey := strings.ToUpper(rawVal)
	if _, exists := a.seen[normKey]; exists {
		a.dupCount++
		if len(a.sampleDups) < 5 {
			a.sampleDups = append(a.sampleDups, rawVal)
		}
		return
	}
	a.seen[normKey] = struct{}{}
	a.uniqCount++
	if a.firstID == "" {
		a.firstID = rawVal
	}
	a.lastID = rawVal

	if len(a.rows) < maxStoredManifestRows {
		row := TraceabilityManifestRow{
			Seq: int(a.uniqCount),
			ID:  rawVal,
		}
		if a.secCol >= 0 && a.secCol < len(rec) {
			row.SecondaryID = strings.TrimSpace(rec[a.secCol])
		}
		if a.grpCol >= 0 && a.grpCol < len(rec) {
			row.Group = strings.TrimSpace(rec[a.grpCol])
		}
		if a.noteCol >= 0 && a.noteCol < len(rec) {
			row.Notes = strings.TrimSpace(rec[a.noteCol])
		}
		a.rows = append(a.rows, row)
	}
}

type manifestColMap struct{ id, sec, grp, note int }

func (a *manifestAccumulator) assignFallbackSecondaryCols(colCount int) {
	// If no header row: col0 might be SrNo and col1 ID; if col2+ exist capture group/notes cleanly
	if a.idCol == 0 && colCount >= 2 {
		a.grpCol = 1
	} else if a.idCol == 1 && colCount >= 3 {
		a.grpCol = 2
	}
}

func detectManifestColumns(rec []string) (manifestColMap, bool) {
	cols := manifestColMap{id: -1, sec: -1, grp: -1, note: -1}
	primaryKWs := []string{"ear tag", "ear_tag", "serial", "imei", "tag no", "tag_no", "tag id", "tag_id", "batch", "lot", "heat"}
	secondaryKWs := []string{"microchip", "rfid", "mac", "icc", "chip"}
	groupKWs := []string{"pen", "container", "crate", "carton", "breed", "species", "box", "pallet"}
	noteKWs := []string{"age", "sex", "gender", "weight", "grade", "note", "remark", "status"}

	for idx, col := range rec {
		low := strings.ToLower(strings.TrimSpace(col))
		if low == "" {
			continue
		}
		if cols.id == -1 {
			for _, kw := range primaryKWs {
				if strings.Contains(low, kw) {
					cols.id = idx
					break
				}
			}
			if cols.id == -1 && (low == "id" || low == "code" || low == "tag") {
				cols.id = idx
			}
			if cols.id == idx {
				continue
			}
		}
		if cols.sec == -1 {
			for _, kw := range secondaryKWs {
				if strings.Contains(low, kw) {
					cols.sec = idx
					break
				}
			}
			if cols.sec == idx {
				continue
			}
		}
		if cols.grp == -1 {
			for _, kw := range groupKWs {
				if strings.Contains(low, kw) {
					cols.grp = idx
					break
				}
			}
			if cols.grp == idx {
				continue
			}
		}
		if cols.note == -1 {
			for _, kw := range noteKWs {
				if strings.Contains(low, kw) {
					cols.note = idx
					break
				}
			}
		}
	}

	// If header only had microchip/rfid without ear tag, promote secondary to primary ID
	if cols.id == -1 && cols.sec != -1 {
		cols.id = cols.sec
		cols.sec = -1
	}
	return cols, cols.id != -1
}

// ExpandRangeToManifestRows expands a sequential range or single ID into numbered SSOT rows up to limit.
func ExpandRangeToManifestRows(raw string, limit int) ([]TraceabilityManifestRow, error) {
	if limit <= 0 || limit > maxStoredManifestRows {
		limit = maxStoredManifestRows
	}
	meta, err := ParseAndMergeRanges(raw)
	if err != nil || meta.Count == 0 {
		return nil, err
	}
	segments := splitSegments(meta.NormalizedRef)
	rows := make([]TraceabilityManifestRow, 0, minInt(int(meta.Count), limit))
	seq := 0
	for _, seg := range segments {
		iv, isInterval, err := parseSegment(seg)
		if err != nil {
			continue
		}
		if !isInterval {
			seq++
			rows = append(rows, TraceabilityManifestRow{Seq: seq, ID: strings.TrimSpace(seg)})
			if len(rows) >= limit {
				break
			}
			continue
		}
		for v := iv.start; v <= iv.end; v++ {
			seq++
			rows = append(rows, TraceabilityManifestRow{
				Seq: seq,
				ID:  formatNumberToken(iv.prefix, iv.padWidth, v),
			})
			if len(rows) >= limit {
				return rows, nil
			}
		}
	}
	return rows, nil
}

// BuildContinuationPages slices itemized rows cleanly into A4 Continuation Sheets (Page 2..N) in O(N) time.
func BuildContinuationPages(rows []TraceabilityManifestRow, rowsPerPage int) []TraceabilityContinuationPage {
	if len(rows) == 0 {
		return nil
	}
	if rowsPerPage <= 0 {
		rowsPerPage = DefaultRowsPerSheet
	}
	totalAnnexPages := (len(rows) + rowsPerPage - 1) / rowsPerPage
	totalDocPages := 1 + totalAnnexPages
	pages := make([]TraceabilityContinuationPage, 0, totalAnnexPages)
	for p := 0; p < totalAnnexPages; p++ {
		start := p * rowsPerPage
		end := start + rowsPerPage
		if end > len(rows) {
			end = len(rows)
		}
		pages = append(pages, TraceabilityContinuationPage{
			PageNumber:    p + 1,
			TotalPages:    totalAnnexPages,
			DisplayPage:   p + 2,
			TotalDocPages: totalDocPages,
			SubTotalCount: end - start,
			IsLastPage:    p == totalAnnexPages-1,
			Rows:          rows[start:end],
		})
	}
	return pages
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func isEmptyRow(rec []string) bool {
	for _, c := range rec {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

func guessIDColumn(rec []string) int {
	if len(rec) == 1 {
		return 0
	}
	// If column 0 is a simple 1..9999 row index and column 1 looks like an identifier, pick column 1.
	c0 := strings.TrimSpace(rec[0])
	c1 := strings.TrimSpace(rec[1])
	if _, err := strconv.Atoi(c0); err == nil && len(c0) <= 4 && c1 != "" {
		return 1
	}
	return 0
}

func computeParityStatus(count int64, expectedQty float64) string {
	if expectedQty <= 0 || count <= 0 {
		return "UNSPECIFIED"
	}
	expectedInt := int64(expectedQty + 0.5)
	if count == expectedInt {
		return "MATCHED"
	}
	return "MISMATCH"
}

// ResolveShipmentTraceability normalizes a shipment's traceability fields and generates
// deterministic Commercial Invoice & Packing List clauses without duplicating logic across services.
func ResolveShipmentTraceability(shipment *models.Shipment, product *models.LeadProduct) TraceabilityResolution {
	hs := ""
	fallbackRef := ""
	if product != nil {
		hs = product.HsCode
		if len(product.CategoryData) > 0 {
			var catMap map[string]interface{}
			if err := json.Unmarshal(product.CategoryData, &catMap); err == nil {
				if legacy, ok := catMap["microchip_or_tag_id"].(string); ok {
					fallbackRef = strings.TrimSpace(legacy)
				}
			}
		}
	}
	profile := TraceabilityConfigForHS(hs)

	if shipment == nil {
		if fallbackRef == "" {
			return TraceabilityResolution{Mode: TraceModeNone}
		}
		meta, err := ParseAndMergeRanges(fallbackRef)
		if err != nil {
			return TraceabilityResolution{Mode: TraceModeSingle, NormalizedRef: fallbackRef}
		}
		ref := meta.NormalizedRef
		if ref == "" {
			ref = fallbackRef
		}
		clause := fmt.Sprintf("%s: %s", profile.DocumentLabel, ref)
		return TraceabilityResolution{
			Mode:          TraceModeSingle,
			NormalizedRef: ref,
			Meta:          meta,
			InvoiceClause: clause,
			PackingClause: clause,
		}
	}

	mode := strings.ToUpper(strings.TrimSpace(shipment.TraceabilityMode))
	ref := strings.TrimSpace(shipment.TraceabilityRef)
	var meta TraceabilityMeta
	if len(shipment.TraceabilityMeta) > 0 {
		_ = json.Unmarshal(shipment.TraceabilityMeta, &meta)
	}

	if mode == "" || mode == TraceModeNone {
		if ref == "" && !meta.AnnexAttached && fallbackRef != "" {
			ref = fallbackRef
			mode = TraceModeSingle
		} else if ref != "" {
			mode = TraceModeRange
		} else if meta.AnnexAttached {
			mode = TraceModeManifest
		} else {
			return TraceabilityResolution{Mode: TraceModeNone}
		}
	}

	if mode == TraceModeRange && ref != "" {
		if parsed, err := ParseAndMergeRanges(ref); err == nil && parsed.Count > 0 {
			parsed.AnnexAttached = meta.AnnexAttached
			parsed.ManifestDocID = meta.ManifestDocID
			parsed.ManifestDocName = meta.ManifestDocName
			parsed.ManifestSlot = meta.ManifestSlot
			// Only enforce 1-to-1 quantity parity on serialized goods sold in discrete counts (never MT/KG weight deals)
			qtyUnit := ""
			if product != nil {
				qtyUnit = product.EstimatedQtyUnit
			}
			if profile.TrackingTier == TrackingTierSerial && IsCountableQuantityUnit(qtyUnit) {
				parsed.ParityStatus = computeParityStatus(parsed.Count, shipment.ShipmentQty)
			} else {
				parsed.ParityStatus = "UNSPECIFIED"
			}
			meta = parsed
			if parsed.NormalizedRef != "" {
				ref = parsed.NormalizedRef
			}
		}
	}

	countSuffix := ""
	if meta.Count > 0 && profile.TrackingTier == TrackingTierSerial {
		countSuffix = fmt.Sprintf(" (%d %s)", meta.Count, profile.SingularUnit)
	}

	var clause string
	switch mode {
	case TraceModeManifest:
		if ref != "" {
			clause = fmt.Sprintf("%s: %s%s — As per Attached Schedule", profile.DocumentLabel, ref, countSuffix)
		} else if meta.ManifestDocName != "" {
			clause = fmt.Sprintf("%s: As per Attached Annex Schedule (%s)", profile.DocumentLabel, meta.ManifestDocName)
		} else {
			clause = fmt.Sprintf("%s: As per Attached Annex Schedule", profile.DocumentLabel)
		}
	case TraceModeSingle:
		if ref != "" {
			clause = fmt.Sprintf("%s: %s", profile.DocumentLabel, ref)
		}
	default: // TraceModeRange
		if ref != "" {
			if meta.AnnexAttached {
				clause = fmt.Sprintf("%s: %s%s — As per Attached Annex Schedule", profile.DocumentLabel, ref, countSuffix)
			} else {
				clause = fmt.Sprintf("%s: %s%s", profile.DocumentLabel, ref, countSuffix)
			}
		}
	}

	return TraceabilityResolution{
		Mode:          mode,
		NormalizedRef: ref,
		Meta:          meta,
		InvoiceClause: clause,
		PackingClause: clause,
	}
}
