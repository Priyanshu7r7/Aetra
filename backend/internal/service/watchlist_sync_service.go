package service

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"exim-backend/internal/compliance"
	"exim-backend/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	SourceOFAC = "us_ofac_sdn"
	SourceUK   = "uk_fcdo_sanctions"
	SourceUN   = "un_sc_consolidated"
	SourceEU   = "eu_fsf_sanctions"
	SourceCA   = "ca_sema_sanctions"
	SourceCH   = "ch_seco_sanctions"
	SourceAU   = "au_dfat_sanctions"
	SourceCSL  = "us_trade_csl"

	ofacSDNURL = "https://sanctionslistservice.ofac.treas.gov/api/PublicationPreview/exports/SDN.CSV"
	ofacALTURL = "https://sanctionslistservice.ofac.treas.gov/api/PublicationPreview/exports/ALT.CSV"
	ofacADDURL = "https://sanctionslistservice.ofac.treas.gov/api/PublicationPreview/exports/ADD.CSV"
	ukCSVURL   = "https://sanctionslist.fcdo.gov.uk/docs/UK-Sanctions-List.csv"
	unXMLURL   = "https://scsanctions.un.org/resources/xml/en/consolidated.xml"
	euCSVURL   = "https://webgate.ec.europa.eu/fsd/fsf/public/files/csvFullSanctionsList_1_1/content?token=dG9rZW4tMjAxNw"
)

var allWatchlistSources = []string{
	SourceOFAC, SourceUK, SourceUN, SourceEU, SourceCA, SourceCH, SourceAU, SourceCSL,
}

type watchlistCandidate struct {
	norm          string
	stripped      string
	distinctWords []string
	distinctSet   map[string]struct{}
	lastWord      string
}

type watchlistMemEntry struct {
	ID         string
	Source     string
	Schema     string
	Primary    string
	NormName   string
	RawAliases []string
	NormAlias  []string
	Candidates []watchlistCandidate
	Countries  []string
	Programs   []string
	RegNums    []string
	Remarks    string
}

type WatchlistSourceStatus struct {
	Source       string     `json:"source"`
	Label        string     `json:"label"`
	Count        int        `json:"count"`
	LastSyncedAt *time.Time `json:"last_synced_at,omitempty"`
	IsStale      bool       `json:"is_stale"`
}

type WatchlistHealth struct {
	TotalEntries   int                     `json:"total_entries"`
	OldestSyncedAt *time.Time              `json:"oldest_synced_at,omitempty"`
	LatestSyncedAt *time.Time              `json:"latest_synced_at,omitempty"`
	IsStale        bool                    `json:"is_stale"`
	StaleSources   []string                `json:"stale_sources,omitempty"`
	Sources        []WatchlistSourceStatus `json:"sources"`
}

var (
	reExtractIMO        = regexp.MustCompile(`(?i)\bIMO\)?\s*(?:(?:Identification|Ship)\s*)?(?:No\.?|Number|Numbe|#)?\s*[:.\-\x{2013}\x{2014}]?\s*(\d{7})\b`)
	reExtractIMOEU      = regexp.MustCompile(`(?i)\b(\d{7})\s*\(\s*imo\b`)
	reExtractIMOEUOther = regexp.MustCompile(`(?i)\b(\d{7})\s*\([^)]*\)\s*\(\s*imo\s*\)`)
	reExtractSWIFT      = regexp.MustCompile(`(?i)(?:^|[^A-Za-z])(?:SWIFT|BIC)\)?(?:\s*CODES?)?\s*(?:/\s*(?:SWIFT|BIC|BIN))?\s*[:#\-\x{2013}\x{2014}]?\s*([A-Z]{4}[A-Z]{2}[A-Z0-9]{2}(?:[A-Z0-9]{3})?)\b`)
	reExtractSWIFTList  = regexp.MustCompile(`(?i)(?:^|[^A-Za-z])(?:SWIFT|BIC)\s*CODES?\s*:\s*([^\n;]+)`)
	reBICToken          = regexp.MustCompile(`\b([A-Z]{4}[A-Z]{2}[A-Z0-9]{2}(?:[A-Z0-9]{3})?)\b`)
	reExtractSWIFTEU    = regexp.MustCompile(`(?i)\b([A-Z]{4}\s?[A-Z]{2}\s?[A-Z0-9]{2}(?:\s?[A-Z0-9]{3})?)\s*\(\s*swiftbic\b`)
	reExtractLEI        = regexp.MustCompile(`(?i)\b(?:LEI|Legal\s+Entity\s+Identifier)(?:\s*(?:Code|No\.?|Number))?\s*[:\-\x{2013}\x{2014}]?\s*([A-Z0-9]{18}\d{2})\b`)
	reExtractINN        = regexp.MustCompile(`(?i)\bINN(?:\s*/\s*TIN)?(?:\s*(?:No\.?|Number))?\s*[:\-\x{2013}\x{2014}]?\s*(\d{10}|\d{12})\b`)
	reExtractINNEU      = regexp.MustCompile(`(?i)\b(\d{10}|\d{12})\s*\([^)]*\)\s*(?:\([^)]*\)\s*)?\(\s*INN\b`)
	reExtractOGRN       = regexp.MustCompile(`(?i)\bOGRN(?:\s*(?:No\.?|Number))?\s*[:\-\x{2013}\x{2014}]?\s*(\d{13}|\d{15})\b`)
	reExtractOGRNEU     = regexp.MustCompile(`(?i)\b(\d{13}|\d{15})\s*\([^)]*\)\s*(?:\([^)]*\)\s*)?\([^)]*OGRN\b`)
	reExtractVAT        = regexp.MustCompile(`(?i)\bVAT(?:\s*(?:Code|No\.?|Number|ID))?\s*[:\-\x{2013}\x{2014}]?\s*([A-Z0-9][A-Z0-9\-]{6,18}[A-Z0-9])\b`)
	reExtractUSCC       = regexp.MustCompile(`(?i)\bUSCC\s+([A-Z0-9]{18})\b`)
)

func watchlistSourceLabel(src string) string {
	switch src {
	case SourceOFAC:
		return "US OFAC"
	case SourceUK:
		return "UK FCDO"
	case SourceUN:
		return "UN SC"
	case SourceEU:
		return "EU FSF"
	case SourceCA:
		return "CA SEMA"
	case SourceCH:
		return "CH SECO"
	case SourceAU:
		return "AU DFAT"
	case SourceCSL:
		return "US BIS / CSL"
	default:
		return src
	}
}

func normalizeSWIFTInput(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case ' ', '-', '\u2013', '\u2014':
			continue
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func extractIMOTokens(texts ...string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, t := range texts {
		if t == "" {
			continue
		}
		for _, re := range []*regexp.Regexp{reExtractIMO, reExtractIMOEU, reExtractIMOEUOther} {
			for _, m := range re.FindAllStringSubmatch(t, -1) {
				if len(m) == 2 && !seen[m[1]] {
					seen[m[1]] = true
					out = append(out, m[1])
				}
			}
		}
	}
	return out
}

func isValidSWIFTCode(c string) bool {
	if len(c) != 8 && len(c) != 11 {
		return false
	}
	// ISO 9362: positions 0..3 (bank code) and 4..5 (country code) MUST be ASCII uppercase letters.
	for i := 0; i < 6; i++ {
		if c[i] < 'A' || c[i] > 'Z' {
			return false
		}
	}
	_, ok := compliance.LookupCountry(c[4:6])
	return ok
}

func extractSWIFTTokens(texts ...string) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(code string) {
		c := normalizeSWIFTInput(code)
		if !isValidSWIFTCode(c) {
			return
		}
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
		if len(c) == 11 {
			base := c[:8]
			if !seen[base] {
				seen[base] = true
				out = append(out, base)
			}
		}
	}
	for _, t := range texts {
		if t == "" {
			continue
		}
		for _, re := range []*regexp.Regexp{reExtractSWIFT, reExtractSWIFTEU} {
			for _, m := range re.FindAllStringSubmatch(t, -1) {
				if len(m) == 2 {
					add(m[1])
				}
			}
		}
		for _, lm := range reExtractSWIFTList.FindAllStringSubmatch(t, -1) {
			if len(lm) == 2 {
				for _, bm := range reBICToken.FindAllStringSubmatch(lm[1], -1) {
					if len(bm) == 2 {
						add(bm[1])
					}
				}
			}
		}
	}
	return out
}

func extractCorpIDTokens(texts ...string) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(tok string) {
		n := normalizeIDToken(tok)
		if len(n) < 7 || seen[n] {
			return
		}
		seen[n] = true
		out = append(out, n)
	}
	for _, t := range texts {
		if t == "" {
			continue
		}
		for _, re := range []*regexp.Regexp{reExtractLEI, reExtractINN, reExtractINNEU, reExtractOGRN, reExtractOGRNEU, reExtractVAT, reExtractUSCC} {
			for _, m := range re.FindAllStringSubmatch(t, -1) {
				if len(m) == 2 {
					add(m[1])
				}
			}
		}
	}
	return out
}

type watchlistMemSnapshot struct {
	entries           []watchlistMemEntry
	exactIndex        map[string][]int
	regIDIndex        map[string][]int
	corpIDIndex       map[string][]int
	imoIndex          map[string][]int
	swiftIndex        map[string][]int
	tokenIndex        map[string][]int
	prefix3Index      map[string][]int
	perSourceSyncedAt map[string]time.Time
	perSourceCounts   map[string]int
	lastSynced        time.Time
}

// WatchlistSyncService syncs official government watchlists (US OFAC, UK FCDO, UN SC, EU FSF)
// into PostgreSQL and maintains an inverted-token + exact-hash/IMO/SWIFT in-memory index for sub-millisecond screening.
type WatchlistSyncService struct {
	db         *gorm.DB
	httpClient *http.Client
	notifier   *NotificationService

	mu       sync.RWMutex
	snapshot *watchlistMemSnapshot
	syncing  bool
	syncMu   sync.Mutex
}

// SetNotifier wires optional deduplicated owner alerts when any watchlist feed fails or goes >48h stale.
func (s *WatchlistSyncService) SetNotifier(n *NotificationService) {
	if s != nil {
		s.notifier = n
	}
}

func (s *WatchlistSyncService) notifyWatchlistAlert(source, message string) {
	if s == nil || s.notifier == nil || s.db == nil {
		return
	}
	if !s.db.Migrator().HasTable(&models.User{}) || !s.db.Migrator().HasTable(&models.Notification{}) {
		return
	}
	var admins []models.User
	if err := s.db.Where("role IN ?", []string{"super_admin", "firm_owner"}).Limit(20).Find(&admins).Error; err != nil {
		return
	}
	since := time.Now().Add(-24 * time.Hour)
	title := fmt.Sprintf("Watchlist Sync Issue: %s", watchlistSourceLabel(source))
	for _, u := range admins {
		var count int64
		s.db.Model(&models.Notification{}).
			Where("user_id = ? AND type = ? AND title = ? AND created_at >= ?", u.ID, "watchlist_sync_alert", title, since).
			Count(&count)
		if count > 0 {
			continue
		}
		firmID := u.ID
		if u.FirmID != nil && *u.FirmID > 0 {
			firmID = *u.FirmID
		}
		_ = s.notifier.CreateNotification(&models.Notification{
			UserID:   u.ID,
			FirmID:   firmID,
			Type:     "watchlist_sync_alert",
			Title:    title,
			Message:  message,
			Severity: "warning",
		}, 0)
	}
}

func NewWatchlistSyncService(db *gorm.DB) *WatchlistSyncService {
	return &WatchlistSyncService{
		db: db,
		httpClient: &http.Client{
			Timeout: 120 * time.Second,
		},
		snapshot: &watchlistMemSnapshot{},
	}
}

func (s *WatchlistSyncService) EntryCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.snapshot == nil {
		return 0
	}
	return len(s.snapshot.entries)
}

func (s *WatchlistSyncService) LastSyncedAt() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.snapshot == nil {
		return time.Time{}
	}
	return s.snapshot.lastSynced
}

var nonAlnumRe = regexp.MustCompile(`[^a-z0-9\s]+`)
var spaceRe = regexp.MustCompile(`\s+`)

// genericWatchlistTokens filters high-frequency legal, banking, trade, and maritime boilerplate
// so sharing only generic terms (e.g. "Bank", "Trading", "Global", "Tech", "MV") never creates false hits.
var genericWatchlistTokens = map[string]bool{
	"of": true, "the": true, "and": true, "for": true, "de": true, "la": true, "el": true, "al": true,
	"co": true, "company": true, "corp": true, "corporation": true, "inc": true, "incorporated": true,
	"ltd": true, "limited": true, "llc": true, "llp": true, "lp": true, "plc": true, "pjsc": true,
	"fze": true, "fzc": true, "fzco": true, "gmbh": true, "sa": true, "ag": true, "bv": true, "nv": true,
	"srl": true, "pte": true, "pvt": true, "bhd": true, "sdn": true,
	"bank": true, "banc": true, "banque": true, "trust": true, "capital": true, "financial": true,
	"finance": true, "investments": true, "investment": true, "trading": true, "trade": true,
	"global": true, "international": true, "intl": true, "world": true, "worldwide": true,
	"tech": true, "technology": true, "technologies": true, "systems": true, "solutions": true,
	"logistics": true, "shipping": true, "marine": true, "maritime": true, "freight": true, "cargo": true,
	"transport": true, "transportation": true, "export": true, "exporters": true, "exports": true,
	"import": true, "importers": true, "imports": true, "group": true, "holdings": true, "holding": true,
	"enterprises": true, "enterprise": true, "industries": true, "industry": true, "industrial": true,
	"commercial": true, "general": true, "united": true, "national": true, "central": true, "first": true,
	"islamic": true, "department": true, "dept": true, "services": true, "service": true,
	"ventures": true, "partners": true, "supply": true, "chain": true, "management": true,
	"lines": true, "line": true, "mv": true, "mt": true, "ss": true, "ms": true, "vessel": true, "ship": true,
}

func normalizeWatchlistText(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.Map(func(r rune) rune {
		if unicode.IsPunct(r) || unicode.IsSymbol(r) {
			return ' '
		}
		return r
	}, s)
	s = spaceRe.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

func normalizeIDToken(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func tokenizeWords(norm string) []string {
	parts := strings.Fields(norm)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if len(p) >= 2 {
			out = append(out, p)
		}
	}
	return out
}

func extractDistinctiveTokens(norm string) (distinct []string, distinctSet map[string]struct{}, lastWord string) {
	parts := tokenizeWords(norm)
	distinctSet = make(map[string]struct{}, len(parts))
	for _, p := range parts {
		if len(p) < 2 {
			continue
		}
		lastWord = p
		if len(p) >= 3 && !genericWatchlistTokens[p] {
			if _, seen := distinctSet[p]; !seen {
				distinctSet[p] = struct{}{}
				distinct = append(distinct, p)
			}
		}
	}
	return distinct, distinctSet, lastWord
}

func buildCandidateMeta(rawNorm string) watchlistCandidate {
	stripped := normalizeWatchlistText(stripCorporateSuffixes(rawNorm))
	basis := stripped
	if basis == "" {
		basis = rawNorm
	}
	dw, dset, lastW := extractDistinctiveTokens(basis)
	return watchlistCandidate{
		norm:          rawNorm,
		stripped:      stripped,
		distinctWords: dw,
		distinctSet:   dset,
		lastWord:      lastW,
	}
}

func appendUniqueIndex(idx map[string][]int, key string, entryIdx int) {
	if key == "" {
		return
	}
	list := idx[key]
	if len(list) > 0 && list[len(list)-1] == entryIdx {
		return
	}
	idx[key] = append(list, entryIdx)
}

// LoadFromDB hydrates the in-memory inverted-index snapshot from PostgreSQL using explicit column projection.
func (s *WatchlistSyncService) LoadFromDB() (int, error) {
	if s.db == nil {
		return 0, fmt.Errorf("db is nil")
	}
	var rows []models.WatchlistEntity
	if err := s.db.Select(
		"source", "external_id", "schema", "primary_name", "normalized_name",
		"aliases_json", "countries_json", "programs_json", "reg_numbers_json",
		"remarks", "synced_at",
	).Find(&rows).Error; err != nil {
		return 0, err
	}
	snap := &watchlistMemSnapshot{
		entries:           make([]watchlistMemEntry, 0, len(rows)),
		exactIndex:        make(map[string][]int, len(rows)*2),
		regIDIndex:        make(map[string][]int, len(rows)/2),
		corpIDIndex:       make(map[string][]int, len(rows)/3),
		imoIndex:          make(map[string][]int, 3000),
		swiftIndex:        make(map[string][]int, 500),
		tokenIndex:        make(map[string][]int, len(rows)*2),
		prefix3Index:      make(map[string][]int, len(rows)),
		perSourceSyncedAt: make(map[string]time.Time, 8),
		perSourceCounts:   make(map[string]int, 8),
	}
	for _, r := range rows {
		var aliases, countries, programs, regs []string
		_ = json.Unmarshal([]byte(r.AliasesJSON), &aliases)
		_ = json.Unmarshal([]byte(r.CountriesJSON), &countries)
		_ = json.Unmarshal([]byte(r.ProgramsJSON), &programs)
		_ = json.Unmarshal([]byte(r.RegNumbersJSON), &regs)

		normAliases := make([]string, 0, len(aliases))
		for _, a := range aliases {
			if n := normalizeWatchlistText(a); n != "" {
				normAliases = append(normAliases, n)
			}
		}
		normRegs := make([]string, 0, len(regs))
		for _, rg := range regs {
			if nr := normalizeIDToken(rg); nr != "" {
				normRegs = append(normRegs, nr)
			}
		}

		allNorms := make([]string, 0, 1+len(normAliases))
		if r.NormalizedName != "" {
			allNorms = append(allNorms, r.NormalizedName)
		}
		allNorms = append(allNorms, normAliases...)

		cands := make([]watchlistCandidate, 0, len(allNorms))
		entryIdx := len(snap.entries)

		for _, nr := range normRegs {
			if len(nr) >= 5 {
				appendUniqueIndex(snap.regIDIndex, nr, entryIdx)
			}
		}
		// Index exact IMO, SWIFT/BIC, and corporate IDs (LEI / INN / OGRN / VAT) across ALL schemas.
		for _, imo := range extractIMOTokens(r.Remarks, r.RegNumbersJSON) {
			appendUniqueIndex(snap.imoIndex, imo, entryIdx)
		}
		for _, sw := range extractSWIFTTokens(r.Remarks, r.RegNumbersJSON) {
			appendUniqueIndex(snap.swiftIndex, sw, entryIdx)
		}
		for _, cid := range extractCorpIDTokens(r.Remarks, r.RegNumbersJSON) {
			appendUniqueIndex(snap.corpIDIndex, cid, entryIdx)
		}
		for _, nm := range allNorms {
			c := buildCandidateMeta(nm)
			cands = append(cands, c)
			appendUniqueIndex(snap.exactIndex, c.norm, entryIdx)
			if c.stripped != "" {
				appendUniqueIndex(snap.exactIndex, c.stripped, entryIdx)
			}
			for _, dt := range c.distinctWords {
				appendUniqueIndex(snap.tokenIndex, dt, entryIdx)
				if len(dt) >= 3 {
					appendUniqueIndex(snap.prefix3Index, dt[:3], entryIdx)
				}
			}
		}

		snap.entries = append(snap.entries, watchlistMemEntry{
			ID:         fmt.Sprintf("%s:%s", r.Source, r.ExternalID),
			Source:     r.Source,
			Schema:     r.Schema,
			Primary:    r.PrimaryName,
			NormName:   r.NormalizedName,
			RawAliases: aliases,
			NormAlias:  normAliases,
			Candidates: cands,
			Countries:  countries,
			Programs:   programs,
			RegNums:    normRegs,
			Remarks:    r.Remarks,
		})
		snap.perSourceCounts[r.Source]++
		if r.SyncedAt.After(snap.perSourceSyncedAt[r.Source]) {
			snap.perSourceSyncedAt[r.Source] = r.SyncedAt
		}
		if r.SyncedAt.After(snap.lastSynced) {
			snap.lastSynced = r.SyncedAt
		}
	}

	s.mu.Lock()
	s.snapshot = snap
	s.mu.Unlock()
	return len(snap.entries), nil
}

// EnsureReady makes sure local government watchlists are loaded (and synced only if DB has never been populated).
func (s *WatchlistSyncService) EnsureReady() error {
	s.mu.RLock()
	loaded := s.snapshot != nil
	count := 0
	if loaded {
		count = len(s.snapshot.entries)
	}
	s.mu.RUnlock()

	if count > 0 || loaded {
		return nil
	}
	dbCount, err := s.LoadFromDB()
	if err != nil {
		return err
	}
	if dbCount > 0 {
		return nil
	}
	return s.SyncAll()
}

// GetSourceHealth reports per-source counts, sync timestamps, and staleness (>48h).
func (s *WatchlistSyncService) GetSourceHealth() WatchlistHealth {
	s.mu.RLock()
	snap := s.snapshot
	s.mu.RUnlock()

	known := allWatchlistSources
	staleCutoff := time.Now().Add(-48 * time.Hour)
	out := WatchlistHealth{
		Sources: make([]WatchlistSourceStatus, 0, len(known)),
	}
	if snap == nil {
		for _, src := range known {
			out.IsStale = true
			out.StaleSources = append(out.StaleSources, watchlistSourceLabel(src))
			out.Sources = append(out.Sources, WatchlistSourceStatus{Source: src, Label: watchlistSourceLabel(src), IsStale: true})
		}
		return out
	}

	out.TotalEntries = len(snap.entries)
	for _, src := range known {
		cnt := snap.perSourceCounts[src]
		ts := snap.perSourceSyncedAt[src]
		st := WatchlistSourceStatus{
			Source: src,
			Label:  watchlistSourceLabel(src),
			Count:  cnt,
		}
		if cnt == 0 || ts.IsZero() || ts.Before(staleCutoff) {
			st.IsStale = true
			out.IsStale = true
			out.StaleSources = append(out.StaleSources, st.Label)
		}
		if !ts.IsZero() {
			tCopy := ts
			st.LastSyncedAt = &tCopy
			if out.OldestSyncedAt == nil || ts.Before(*out.OldestSyncedAt) {
				out.OldestSyncedAt = &tCopy
			}
			if out.LatestSyncedAt == nil || ts.After(*out.LatestSyncedAt) {
				out.LatestSyncedAt = &tCopy
			}
		}
		out.Sources = append(out.Sources, st)
	}
	return out
}

func (s *WatchlistSyncService) staleSources(maxAge time.Duration) []string {
	s.mu.RLock()
	snap := s.snapshot
	s.mu.RUnlock()

	var stale []string
	allSources := allWatchlistSources
	for _, src := range allSources {
		if snap == nil || snap.perSourceCounts[src] == 0 {
			stale = append(stale, src)
			continue
		}
		ts := snap.perSourceSyncedAt[src]
		if ts.IsZero() || time.Since(ts) >= maxAge {
			stale = append(stale, src)
		}
	}
	return stale
}

// SyncAllIfStale checks EACH official source independently and only syncs missing/stale ones
// (fixes the bug where a fresh OFAC/UK/UN timestamp masked a 6-day-stale EU FSF feed).
func (s *WatchlistSyncService) SyncAllIfStale(maxAge time.Duration) error {
	if s.EntryCount() == 0 {
		_, _ = s.LoadFromDB()
	}

	stale := s.staleSources(maxAge)
	if len(stale) == 0 {
		return nil
	}
	log.Printf("[WatchlistSync] Refreshing stale/missing source(s): %v", stale)
	return s.syncSources(stale)
}

// SyncAll fetches US OFAC, UK FCDO, UN SC, and EU FSF lists and replaces entries atomically per source.
func (s *WatchlistSyncService) SyncAll() error {
	return s.syncSources(allWatchlistSources)
}

func (s *WatchlistSyncService) syncSources(sources []string) error {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	fetchers := map[string]func(time.Time) ([]models.WatchlistEntity, error){
		SourceOFAC: s.fetchAndParseOFAC,
		SourceUK:   s.fetchAndParseUK,
		SourceUN:   s.fetchAndParseUN,
		SourceEU:   s.fetchAndParseEU,
		SourceCA:   s.fetchAndParseCA,
		SourceCH:   s.fetchAndParseCH,
		SourceAU:   s.fetchAndParseAU,
		SourceCSL:  s.fetchAndParseCSL,
	}

	now := time.Now()
	successCount := 0
	var lastErr error

	for _, name := range sources {
		fn, ok := fetchers[name]
		if !ok {
			continue
		}
		list, err := fn(now)
		if err != nil {
			log.Printf("[WatchlistSync] %s sync failed: %v", name, err)
			s.notifyWatchlistAlert(name, fmt.Sprintf("Failed to sync %s: %v. Existing records were preserved.", watchlistSourceLabel(name), err))
			lastErr = err
			continue
		}
		if len(list) == 0 {
			log.Printf("[WatchlistSync] %s returned 0 records, skipping overwrite", name)
			s.notifyWatchlistAlert(name, fmt.Sprintf("%s returned 0 records. Existing records were preserved.", watchlistSourceLabel(name)))
			continue
		}
		if err := s.replaceSourceRows(name, list); err != nil {
			log.Printf("[WatchlistSync] %s DB save failed: %v", name, err)
			s.notifyWatchlistAlert(name, fmt.Sprintf("Could not save %s update: %v. Existing records were preserved.", watchlistSourceLabel(name), err))
			lastErr = err
			continue
		}
		log.Printf("[WatchlistSync] Synced %d entries from %s", len(list), name)
		successCount++
	}

	if _, err := s.LoadFromDB(); err != nil {
		return err
	}
	if successCount == 0 && s.EntryCount() == 0 && lastErr != nil {
		return fmt.Errorf("all official watchlist downloads failed: %w", lastErr)
	}
	return nil
}

const (
	watchlistMinRetentionRatio = 0.80 // Refuse to overwrite or emit DELISTED if download drops >20% of prior rows
	watchlistMaxEventsPerDiff  = 250  // Prevent flooding alerts if an upstream agency reformats external IDs
)

type watchlistDiffSummary struct {
	Added   []models.WatchlistEntity
	Removed []models.WatchlistEntity
}

func computeWatchlistDiff(prev, next []models.WatchlistEntity) (watchlistDiffSummary, error) {
	if len(prev) > 0 && float64(len(next)) < float64(len(prev))*watchlistMinRetentionRatio {
		return watchlistDiffSummary{}, fmt.Errorf("aborted overwrite: downloaded %d rows (< 80%% of existing %d rows)", len(next), len(prev))
	}
	// Do not emit massive event storms on initial bootstrap.
	if len(prev) == 0 {
		return watchlistDiffSummary{}, nil
	}

	prevByID := make(map[string]models.WatchlistEntity, len(prev))
	for _, r := range prev {
		prevByID[r.ExternalID] = r
	}
	nextByID := make(map[string]models.WatchlistEntity, len(next))
	for _, r := range next {
		nextByID[r.ExternalID] = r
	}

	var diff watchlistDiffSummary
	for id, row := range nextByID {
		if _, existed := prevByID[id]; !existed {
			diff.Added = append(diff.Added, row)
		}
	}
	for id, row := range prevByID {
		if _, stillPresent := nextByID[id]; !stillPresent {
			diff.Removed = append(diff.Removed, row)
		}
	}
	return diff, nil
}

func (s *WatchlistSyncService) replaceSourceRows(source string, rows []models.WatchlistEntity) error {
	if s.db == nil {
		return nil
	}
	var diff watchlistDiffSummary
	var emitEvents bool

	err := s.db.Transaction(func(tx *gorm.DB) error {
		var prev []models.WatchlistEntity
		if err := tx.Select("source", "external_id", "primary_name", "remarks", "countries_json").
			Where("source = ?", source).Find(&prev).Error; err != nil {
			return err
		}
		var diffErr error
		diff, diffErr = computeWatchlistDiff(prev, rows)
		if diffErr != nil {
			return fmt.Errorf("%s: %w", source, diffErr)
		}
		if len(prev) > 0 && (len(diff.Added) > 0 || len(diff.Removed) > 0) {
			emitEvents = (len(diff.Added) + len(diff.Removed)) <= watchlistMaxEventsPerDiff
			if !emitEvents {
				log.Printf("[WatchlistSync] %s diff too large (%d added, %d removed) — skipping event flood (likely ID schema shift)", source, len(diff.Added), len(diff.Removed))
			}
		}

		if err := tx.Where("source = ?", source).Delete(&models.WatchlistEntity{}).Error; err != nil {
			return err
		}
		return tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(rows, 500).Error
	})
	if err != nil {
		return err
	}

	// Emit real DESIGNATED / DELISTED audit events outside the main swap transaction
	if emitEvents && s.db.Migrator().HasTable(&models.OFACDelistingEvent{}) {
		now := time.Now().UTC()
		eventSource := "WATCHLIST_DIFF_" + strings.ToUpper(source)
		dateTag := now.Format("2006-01-02")
		// Refresh watchlist client once AFTER the DB swap commits so the brand-new
		// designated entity is actually visible in memory (and never reloaded per deal).
		freshWL := NewWatchlistSyncService(s.db)
		_, _ = freshWL.LoadFromDB()
		sharedOS := NewOpenSanctionsClient()
		sharedOS.SetLocalWatchlists(freshWL)
		record := func(action string, item models.WatchlistEntity) {
			docID := fmt.Sprintf("%s:%s:%s:%s", source, action, item.ExternalID, dateTag)
			if len(docID) > 100 {
				sum := sha256.Sum256([]byte(docID))
				docID = "diff:" + hex.EncodeToString(sum[:])[:32] + ":" + dateTag
			}
			var cnt int64
			s.db.Model(&models.OFACDelistingEvent{}).Where("source_document_id = ?", docID).Count(&cnt)
			if cnt > 0 {
				return
			}
			reason := strings.TrimSpace(item.Remarks)
			if reason == "" {
				reason = fmt.Sprintf("Detected via official %s snapshot diff (%s)", source, action)
			}
			ev := models.OFACDelistingEvent{
				Source:           eventSource,
				SourceDocumentID: docID,
				EntityName:       item.PrimaryName,
				ActionType:       action,
				ReasonText:       reason,
				PublishedAt:      now,
			}
			if err := s.db.Create(&ev).Error; err == nil && action == "DESIGNATED" {
				CheckActiveDealsAgainstSanctionWithClient(s.db, sharedOS, ev)
			}
		}
		for _, a := range diff.Added {
			record("DESIGNATED", a)
		}
		for _, r := range diff.Removed {
			record("DELISTED", r)
		}
		log.Printf("[WatchlistSync] %s diff recorded: +%d DESIGNATED, -%d DELISTED", source, len(diff.Added), len(diff.Removed))
	}
	return nil
}

func (s *WatchlistSyncService) fetchBytes(url string) ([]byte, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; RevoximCompliance/1.0)")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d fetching %s", resp.StatusCode, url)
	}
	return io.ReadAll(resp.Body)
}

func cleanOFACVal(v string) string {
	t := strings.TrimSpace(v)
	if t == "-0-" || t == "-0- " {
		return ""
	}
	return t
}

var imoRe = regexp.MustCompile(`(?i)\bIMO\s*:?\s*(\d{7})\b`)
var regRemarkRe = regexp.MustCompile(`(?i)(?:Registration\s*(?:ID|No|Number)|Tax\s*ID\s*(?:No)?|LEI|INN|OGRN)\s*:?\s*([A-Z0-9-]{5,30})`)

func extractRemarksIDs(remarks string) []string {
	out := []string{}
	for _, m := range imoRe.FindAllStringSubmatch(remarks, -1) {
		if len(m) > 1 {
			out = append(out, m[1])
		}
	}
	for _, m := range regRemarkRe.FindAllStringSubmatch(remarks, -1) {
		if len(m) > 1 {
			out = append(out, m[1])
		}
	}
	return out
}

func (s *WatchlistSyncService) fetchAndParseOFAC(now time.Time) ([]models.WatchlistEntity, error) {
	sdnBytes, err := s.fetchBytes(ofacSDNURL)
	if err != nil {
		return nil, err
	}
	altBytes, _ := s.fetchBytes(ofacALTURL)
	addBytes, _ := s.fetchBytes(ofacADDURL)

	aliasesByEnt := map[string][]string{}
	if len(altBytes) > 0 {
		r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(altBytes, []byte("\xef\xbb\xbf"))))
		r.FieldsPerRecord = -1
		r.LazyQuotes = true
		for {
			rec, err := r.Read()
			if err != nil {
				break
			}
			if len(rec) >= 4 {
				ent := cleanOFACVal(rec[0])
				alt := cleanOFACVal(rec[3])
				if ent != "" && alt != "" {
					aliasesByEnt[ent] = append(aliasesByEnt[ent], alt)
				}
			}
		}
	}

	countriesByEnt := map[string]map[string]bool{}
	if len(addBytes) > 0 {
		r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(addBytes, []byte("\xef\xbb\xbf"))))
		r.FieldsPerRecord = -1
		r.LazyQuotes = true
		for {
			rec, err := r.Read()
			if err != nil {
				break
			}
			if len(rec) >= 5 {
				ent := cleanOFACVal(rec[0])
				ctry := cleanOFACVal(rec[4])
				if ent != "" && ctry != "" {
					if countriesByEnt[ent] == nil {
						countriesByEnt[ent] = map[string]bool{}
					}
					if iso := strictCountryISO2(ctry); iso != "" {
						countriesByEnt[ent][iso] = true
					}
				}
			}
		}
	}

	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(sdnBytes, []byte("\xef\xbb\xbf"))))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true

	var out []models.WatchlistEntity
	for {
		rec, err := r.Read()
		if err != nil {
			break
		}
		if len(rec) < 4 {
			continue
		}
		entNum := cleanOFACVal(rec[0])
		name := cleanOFACVal(rec[1])
		if entNum == "" || name == "" {
			continue
		}
		rawType := strings.ToLower(cleanOFACVal(rec[2]))
		schema := "Company"
		if rawType == "individual" {
			schema = "Person"
		} else if rawType == "vessel" {
			schema = "Vessel"
		}

		programs := []string{}
		if p := cleanOFACVal(rec[3]); p != "" {
			for _, part := range strings.Split(p, ";") {
				if trimmed := strings.TrimSpace(part); trimmed != "" {
					programs = append(programs, trimmed)
				}
			}
		}
		remarks := ""
		if len(rec) >= 12 {
			remarks = cleanOFACVal(rec[11])
		}
		regNums := extractRemarksIDs(remarks)

		ctries := []string{}
		for c := range countriesByEnt[entNum] {
			ctries = append(ctries, c)
		}
		sort.Strings(ctries)

		aliases := aliasesByEnt[entNum]
		out = append(out, buildWatchlistModel(SourceOFAC, entNum, schema, name, aliases, ctries, programs, regNums, remarks, now))
	}
	return out, nil
}

func (s *WatchlistSyncService) fetchAndParseUK(now time.Time) ([]models.WatchlistEntity, error) {
	raw, err := s.fetchBytes(ukCSVURL)
	if err != nil {
		return nil, err
	}
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	// UK CSV starts with "Report Date: ..." on line 1 before CSV header
	if idx := bytes.IndexByte(raw, '\n'); idx > 0 && bytes.HasPrefix(raw, []byte("Report Date:")) {
		raw = raw[idx+1:]
	}

	r := csv.NewReader(bytes.NewReader(raw))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	header, err := r.Read()
	if err != nil {
		return nil, err
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.TrimSpace(h)] = i
	}
	get := func(rec []string, key string) string {
		if idx, ok := col[key]; ok && idx < len(rec) {
			return strings.TrimSpace(rec[idx])
		}
		return ""
	}

	type ukAgg struct {
		uid      string
		schema   string
		primary  string
		aliases  map[string]bool
		ctries   map[string]bool
		programs map[string]bool
		regs     map[string]bool
		remarks  string
	}
	byUID := map[string]*ukAgg{}

	for {
		rec, err := r.Read()
		if err != nil {
			break
		}
		uid := get(rec, "Unique ID")
		if uid == "" {
			continue
		}
		agg := byUID[uid]
		if agg == nil {
			dt := strings.ToLower(get(rec, "Designation Type"))
			schema := "Company"
			if dt == "individual" {
				schema = "Person"
			} else if dt == "ship" {
				schema = "Vessel"
			}
			agg = &ukAgg{
				uid:      uid,
				schema:   schema,
				aliases:  map[string]bool{},
				ctries:   map[string]bool{},
				programs: map[string]bool{},
				regs:     map[string]bool{},
				remarks:  get(rec, "Other Information"),
			}
			byUID[uid] = agg
		}

		parts := []string{}
		for _, k := range []string{"Name 1", "Name 2", "Name 3", "Name 4", "Name 5", "Name 6"} {
			if v := get(rec, k); v != "" {
				parts = append(parts, v)
			}
		}
		fullName := strings.Join(parts, " ")
		nameType := strings.ToLower(get(rec, "Name type"))
		if fullName != "" {
			if nameType == "primary name" && agg.primary == "" {
				agg.primary = fullName
			} else {
				agg.aliases[fullName] = true
			}
		}
		if reg := get(rec, "Regime Name"); reg != "" {
			agg.programs[reg] = true
		}
		for _, ck := range []string{"Address Country", "Nationality(/ies)"} {
			if c := get(rec, ck); c != "" {
				for _, p := range strings.Split(c, ",") {
					if iso := strictCountryISO2(p); iso != "" {
						agg.ctries[iso] = true
					}
				}
			}
		}
		for _, rk := range []string{"Business registration number (s)", "IMO number", "National Identifier number"} {
			if rv := get(rec, rk); rv != "" {
				agg.regs[rv] = true
			}
		}
	}

	out := make([]models.WatchlistEntity, 0, len(byUID))
	for _, a := range byUID {
		if a.primary == "" {
			for k := range a.aliases {
				a.primary = k
				delete(a.aliases, k)
				break
			}
		}
		if a.primary == "" {
			continue
		}
		out = append(out, buildWatchlistModel(
			SourceUK, a.uid, a.schema, a.primary,
			mapKeys(a.aliases), mapKeys(a.ctries), mapKeys(a.programs), mapKeys(a.regs), a.remarks, now,
		))
	}
	return out, nil
}

type unConsolidatedXML struct {
	Individuals struct {
		Items []unIndividualXML `xml:"INDIVIDUAL"`
	} `xml:"INDIVIDUALS"`
	Entities struct {
		Items []unEntityXML `xml:"ENTITY"`
	} `xml:"ENTITIES"`
}

type unIndividualXML struct {
	DataID      string `xml:"DATAID"`
	FirstName   string `xml:"FIRST_NAME"`
	SecondName  string `xml:"SECOND_NAME"`
	ThirdName   string `xml:"THIRD_NAME"`
	FourthName  string `xml:"FOURTH_NAME"`
	ListType    string `xml:"UN_LIST_TYPE"`
	Reference   string `xml:"REFERENCE_NUMBER"`
	Comments    string `xml:"COMMENTS1"`
	Nationality struct {
		Values []string `xml:"VALUE"`
	} `xml:"NATIONALITY"`
	Aliases []struct {
		AliasName string `xml:"ALIAS_NAME"`
	} `xml:"INDIVIDUAL_ALIAS"`
	Addresses []struct {
		Country string `xml:"COUNTRY"`
	} `xml:"INDIVIDUAL_ADDRESS"`
}

type unEntityXML struct {
	DataID    string `xml:"DATAID"`
	FirstName string `xml:"FIRST_NAME"`
	ListType  string `xml:"UN_LIST_TYPE"`
	Reference string `xml:"REFERENCE_NUMBER"`
	Comments  string `xml:"COMMENTS1"`
	Aliases   []struct {
		AliasName string `xml:"ALIAS_NAME"`
	} `xml:"ENTITY_ALIAS"`
	Addresses []struct {
		Country string `xml:"COUNTRY"`
	} `xml:"ENTITY_ADDRESS"`
}

func (s *WatchlistSyncService) fetchAndParseUN(now time.Time) ([]models.WatchlistEntity, error) {
	raw, err := s.fetchBytes(unXMLURL)
	if err != nil {
		return nil, err
	}
	var doc unConsolidatedXML
	if err := xml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}

	out := make([]models.WatchlistEntity, 0, len(doc.Individuals.Items)+len(doc.Entities.Items))
	for _, ind := range doc.Individuals.Items {
		nameParts := []string{}
		for _, p := range []string{ind.FirstName, ind.SecondName, ind.ThirdName, ind.FourthName} {
			if t := strings.TrimSpace(p); t != "" {
				nameParts = append(nameParts, t)
			}
		}
		primary := strings.Join(nameParts, " ")
		if ind.DataID == "" || primary == "" {
			continue
		}
		aliases := []string{}
		for _, a := range ind.Aliases {
			if t := strings.TrimSpace(a.AliasName); t != "" {
				aliases = append(aliases, t)
			}
		}
		ctryMap := map[string]bool{}
		for _, n := range ind.Nationality.Values {
			if iso := strictCountryISO2(n); iso != "" {
				ctryMap[iso] = true
			}
		}
		for _, addr := range ind.Addresses {
			if iso := strictCountryISO2(addr.Country); iso != "" {
				ctryMap[iso] = true
			}
		}
		progs := []string{}
		if p := strings.TrimSpace(ind.ListType); p != "" {
			progs = append(progs, p)
		}
		out = append(out, buildWatchlistModel(SourceUN, ind.DataID, "Person", primary, aliases, mapKeys(ctryMap), progs, extractRemarksIDs(ind.Comments), ind.Comments, now))
	}

	for _, ent := range doc.Entities.Items {
		primary := strings.TrimSpace(ent.FirstName)
		if ent.DataID == "" || primary == "" {
			continue
		}
		aliases := []string{}
		for _, a := range ent.Aliases {
			if t := strings.TrimSpace(a.AliasName); t != "" {
				aliases = append(aliases, t)
			}
		}
		ctryMap := map[string]bool{}
		for _, addr := range ent.Addresses {
			if iso := strictCountryISO2(addr.Country); iso != "" {
				ctryMap[iso] = true
			}
		}
		progs := []string{}
		if p := strings.TrimSpace(ent.ListType); p != "" {
			progs = append(progs, p)
		}
		out = append(out, buildWatchlistModel(SourceUN, ent.DataID, "Company", primary, aliases, mapKeys(ctryMap), progs, extractRemarksIDs(ent.Comments), ent.Comments, now))
	}
	return out, nil
}

func (s *WatchlistSyncService) fetchAndParseEU(now time.Time) ([]models.WatchlistEntity, error) {
	raw, err := s.fetchBytes(euCSVURL)
	if err != nil {
		return nil, err
	}
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	r := csv.NewReader(bytes.NewReader(raw))
	r.Comma = ';'
	r.FieldsPerRecord = -1
	r.LazyQuotes = true

	header, err := r.Read()
	if err != nil {
		return nil, err
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.TrimSpace(h)] = i
	}
	get := func(rec []string, key string) string {
		if idx, ok := col[key]; ok && idx < len(rec) {
			return strings.TrimSpace(rec[idx])
		}
		return ""
	}

	type euAgg struct {
		id       string
		schema   string
		primary  string
		aliases  map[string]bool
		ctries   map[string]bool
		programs map[string]bool
		regs     map[string]bool
		remarks  string
	}
	byID := map[string]*euAgg{}

	for {
		rec, err := r.Read()
		if err != nil {
			break
		}
		lid := get(rec, "Entity_LogicalId")
		if lid == "" {
			continue
		}
		agg := byID[lid]
		if agg == nil {
			cls := strings.ToUpper(get(rec, "Entity_SubjectType_ClassificationCode"))
			schema := "Company"
			if cls == "P" {
				schema = "Person"
			}
			agg = &euAgg{
				id:       lid,
				schema:   schema,
				aliases:  map[string]bool{},
				ctries:   map[string]bool{},
				programs: map[string]bool{},
				regs:     map[string]bool{},
				remarks:  get(rec, "Entity_Remark"),
			}
			byID[lid] = agg
		}

		whole := get(rec, "NameAlias_WholeName")
		if whole != "" {
			if agg.primary == "" {
				agg.primary = whole
			} else if !strings.EqualFold(agg.primary, whole) {
				agg.aliases[whole] = true
			}
		}
		if prog := get(rec, "Entity_Regulation_Programme"); prog != "" {
			agg.programs[prog] = true
		}
		for _, ck := range []string{"Address_CountryIso2Code", "Citizenship_CountryIso2Code", "Identification_CountryIso2Code"} {
			if iso := strictCountryISO2(get(rec, ck)); iso != "" {
				agg.ctries[iso] = true
			}
		}
		if idNum := get(rec, "Identification_Number"); idNum != "" {
			agg.regs[idNum] = true
		}
	}

	out := make([]models.WatchlistEntity, 0, len(byID))
	for _, a := range byID {
		if a.primary == "" {
			continue
		}
		out = append(out, buildWatchlistModel(
			SourceEU, a.id, a.schema, a.primary,
			mapKeys(a.aliases), mapKeys(a.ctries), mapKeys(a.programs), mapKeys(a.regs), a.remarks, now,
		))
	}
	return out, nil
}

func mapKeys(m map[string]bool) []string {
	if len(m) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(m))
	for k := range m {
		if strings.TrimSpace(k) != "" {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func buildWatchlistModel(source, extID, schema, primary string, aliases, countries, programs, regs []string, remarks string, syncedAt time.Time) models.WatchlistEntity {
	ab, _ := json.Marshal(aliases)
	cb, _ := json.Marshal(countries)
	pb, _ := json.Marshal(programs)
	rb, _ := json.Marshal(regs)
	return models.WatchlistEntity{
		Source:         source,
		ExternalID:     extID,
		Schema:         schema,
		PrimaryName:    primary,
		NormalizedName: normalizeWatchlistText(primary),
		AliasesJSON:    string(ab),
		CountriesJSON:  string(cb),
		ProgramsJSON:   string(pb),
		RegNumbersJSON: string(rb),
		Remarks:        remarks,
		SyncedAt:       syncedAt,
	}
}

func schemaCompatible(querySchema, entrySchema string) bool {
	if querySchema == "Person" {
		return entrySchema == "Person"
	}
	if querySchema == "Company" || querySchema == "Organization" {
		return entrySchema != "Person"
	}
	return true
}

func scoreEntryAgainstQuery(e watchlistMemEntry, schema string, qNorm, qStripped string, qDistinct []string, qLast string, qTokens []string, isIDMatch bool) float64 {
	if isIDMatch {
		return 0.98
	}

	bestScore := 0.0
	isPerson := schema == "Person"

	for _, cand := range e.Candidates {
		if cand.norm == qNorm || (qStripped != "" && cand.stripped == qStripped) {
			return 1.0
		}
		if len(qDistinct) == 0 {
			// If query consists purely of stopwords (e.g. "Global Tech"), require exact match only.
			continue
		}

		// Surname guard for Person queries prevents first-name-only false positives (e.g. "John Doe" vs "John Ioannides").
		if isPerson {
			if qLast == "" || cand.lastWord == "" {
				continue
			}
			surnameMatched := false
			if _, ok := cand.distinctSet[qLast]; ok {
				surnameMatched = true
			} else if jaroWinkler(qLast, cand.lastWord) >= 0.85 {
				surnameMatched = true
			}
			if !surnameMatched {
				continue
			}
		} else {
			// Company / Bank / Vessel / Notify Party: must share >= 1 distinctive token, or single-token fuzzy typo >= 0.90.
			sharedDistinct := 0
			for _, qt := range qDistinct {
				if _, ok := cand.distinctSet[qt]; ok {
					sharedDistinct++
				}
			}
			if sharedDistinct == 0 {
				if len(qDistinct) == 1 && len(cand.distinctWords) == 1 {
					if djw := jaroWinkler(qDistinct[0], cand.distinctWords[0]); djw >= 0.90 && djw > bestScore {
						bestScore = djw
					}
				}
				continue
			}
		}

		// Score blended similarity using distinctive tokens when comparing organizations/parties,
		// preventing shared boilerplate ("Bank of", "Trading Co") from inflating the score.
		qCmp := strings.Join(qDistinct, " ")
		cCmp := strings.Join(cand.distinctWords, " ")
		if qCmp == "" || cCmp == "" {
			continue
		}

		jw := jaroWinkler(qCmp, cCmp)
		if isPerson {
			if fullJW := jaroWinkler(qNorm, cand.norm); fullJW > jw {
				jw = fullJW
			}
		}

		// Jaccard over distinctive tokens
		common := 0
		for _, qt := range qDistinct {
			if _, ok := cand.distinctSet[qt]; ok {
				common++
			}
		}
		union := len(qDistinct) + len(cand.distinctWords) - common
		jaccard := 0.0
		if union > 0 {
			jaccard = float64(common) / float64(union)
		}

		blended := (0.60 * jw) + (0.40 * jaccard)
		if blended > bestScore {
			bestScore = blended
		}
	}
	_ = qTokens
	return bestScore
}

// SearchWatchlists matches query name + identifiers against the in-memory official government lists.
func (s *WatchlistSyncService) SearchWatchlists(name string, schema string, country string, taxNumber string, regNumber string) ([]OSMatchResult, error) {
	return s.SearchWatchlistsWithExactIDs(name, schema, country, taxNumber, regNumber, "", "")
}

// SearchWatchlistsWithExactIDs performs O(1) deterministic IMO (7-digit) and SWIFT/BIC (8/11-char)
// matching across ALL schemas first (catching renamed ships/banks including EU/UN non-Vessel rows),
// then merges standard fuzzy name/tax/reg matches.
func (s *WatchlistSyncService) SearchWatchlistsWithExactIDs(name string, schema string, country string, taxNumber string, regNumber string, exactIMO string, exactSWIFT string) ([]OSMatchResult, error) {
	if err := s.EnsureReady(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	snap := s.snapshot
	s.mu.RUnlock()
	if snap == nil || len(snap.entries) == 0 {
		return []OSMatchResult{}, nil
	}

	results := make([]OSMatchResult, 0, 10)
	emitted := make(map[string]bool)

	// 0. Exact deterministic IMO / SWIFT-BIC match across ALL schemas (ignores fuzzy name & schema label!)
	imoDigits := reNonDigits.ReplaceAllString(strings.TrimSpace(exactIMO), "")
	if len(imoDigits) == 7 {
		for _, idx := range snap.imoIndex[imoDigits] {
			e := snap.entries[idx]
			if emitted[e.ID] {
				continue
			}
			emitted[e.ID] = true
			results = append(results, OSMatchResult{
				ID:       e.ID,
				Caption:  e.Primary,
				Schema:   e.Schema,
				Score:    1.0,
				Match:    true,
				Datasets: []string{e.Source},
				Properties: OSResultProperties{
					Name:    []string{e.Primary},
					Alias:   append([]string{"IMO " + imoDigits}, e.RawAliases...),
					Country: e.Countries,
					Topics:  []string{"sanction"},
					Program: e.Programs,
				},
			})
		}
	}

	swiftClean := normalizeSWIFTInput(exactSWIFT)
	if isValidSWIFTCode(swiftClean) {
		keys := []string{swiftClean}
		if len(swiftClean) == 11 {
			keys = append(keys, swiftClean[:8])
		}
		for _, k := range keys {
			for _, idx := range snap.swiftIndex[k] {
				e := snap.entries[idx]
				if emitted[e.ID] {
					continue
				}
				emitted[e.ID] = true
				results = append(results, OSMatchResult{
					ID:       e.ID,
					Caption:  e.Primary,
					Schema:   e.Schema,
					Score:    1.0,
					Match:    true,
					Datasets: []string{e.Source},
					Properties: OSResultProperties{
						Name:    []string{e.Primary},
						Alias:   append([]string{"SWIFT " + swiftClean}, e.RawAliases...),
						Country: e.Countries,
						Topics:  []string{"sanction"},
						Program: e.Programs,
					},
				})
			}
		}
	}

	// 0b. Exact deterministic corporate ID match (LEI / INN / OGRN / VAT) — catches renamed companies across hubs.
	for _, rawTok := range []string{taxNumber, regNumber} {
		tok := normalizeIDToken(rawTok)
		if len(tok) < 7 {
			continue
		}
		for _, idx := range snap.corpIDIndex[tok] {
			e := snap.entries[idx]
			if emitted[e.ID] || !schemaCompatible(schema, e.Schema) {
				continue
			}
			emitted[e.ID] = true
			results = append(results, OSMatchResult{
				ID:       e.ID,
				Caption:  e.Primary,
				Schema:   e.Schema,
				Score:    1.0,
				Match:    true,
				Datasets: []string{e.Source},
				Properties: OSResultProperties{
					Name:    []string{e.Primary},
					Alias:   append([]string{"ID " + tok}, e.RawAliases...),
					Country: e.Countries,
					Topics:  []string{"sanction"},
					Program: e.Programs,
				},
			})
		}
	}

	qNorm := normalizeWatchlistText(name)
	qStripped := normalizeWatchlistText(stripCorporateSuffixes(name))
	qTokens := tokenizeWords(qNorm)
	if len(qNorm) < 3 {
		return results, nil
	}

	basis := qStripped
	if basis == "" {
		basis = qNorm
	}
	qDistinct, _, qLast := extractDistinctiveTokens(basis)
	taxTok := normalizeIDToken(taxNumber)
	regTok := normalizeIDToken(regNumber)

	candidateSet := make(map[int]bool, 64)
	idMatchedSet := make(map[int]bool, 4)

	// 1. O(1) exact ID lookup
	for _, tok := range []string{taxTok, regTok} {
		if len(tok) >= 5 {
			for _, idx := range snap.regIDIndex[tok] {
				candidateSet[idx] = true
				idMatchedSet[idx] = true
			}
		}
	}

	// 2. O(1) exact name / stripped name lookup
	for _, exactKey := range []string{qNorm, qStripped} {
		if exactKey != "" {
			for _, idx := range snap.exactIndex[exactKey] {
				candidateSet[idx] = true
			}
		}
	}

	// 3. Inverted distinctive-token lookup (+ O(1) 3-char prefix fallback only when exact token has 0 hits for single distinctive word)
	tokenHits := 0
	for _, dt := range qDistinct {
		for _, idx := range snap.tokenIndex[dt] {
			candidateSet[idx] = true
			tokenHits++
		}
	}
	if tokenHits == 0 && len(qDistinct) == 1 && len(qDistinct[0]) >= 3 {
		for _, idx := range snap.prefix3Index[qDistinct[0][:3]] {
			candidateSet[idx] = true
		}
	}

	for idx := range candidateSet {
		e := snap.entries[idx]
		if emitted[e.ID] || !schemaCompatible(schema, e.Schema) {
			continue
		}

		score := scoreEntryAgainstQuery(e, schema, qNorm, qStripped, qDistinct, qLast, qTokens, idMatchedSet[idx])
		if score >= 0.78 {
			emitted[e.ID] = true
			results = append(results, OSMatchResult{
				ID:       e.ID,
				Caption:  e.Primary,
				Schema:   e.Schema,
				Score:    score,
				Match:    score >= 0.88,
				Datasets: []string{e.Source},
				Properties: OSResultProperties{
					Name:    []string{e.Primary},
					Alias:   e.RawAliases,
					Country: e.Countries,
					Topics:  []string{"sanction"},
					Program: e.Programs,
				},
			})
		}
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].Score > results[j].Score
	})
	if len(results) > 10 {
		results = results[:10]
	}
	return results, nil
}
