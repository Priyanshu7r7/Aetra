package service

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"exim-backend/internal/compliance"
	"exim-backend/internal/models"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type advisoryCacheEntry struct {
	items     []compliance.ComplianceAdvisory
	expiresAt time.Time
}

type inflightAdvisoryCall struct {
	wg    sync.WaitGroup
	items []compliance.ComplianceAdvisory
}

// AdvisoryEPingService provides zero-AI live WTO ePing SPS/TBT advisories with 24h DB/memory caching
// and keyed request coalescing. Advisories never hard-block workflow advancement.
type AdvisoryEPingService struct {
	db       *gorm.DB
	client   *EPingClient
	ttl      time.Duration
	cacheMu  sync.RWMutex
	memCache map[string]advisoryCacheEntry
	flightMu sync.Mutex
	inflight map[string]*inflightAdvisoryCall

	schemaOnce       sync.Once
	hasCacheTable    bool
	hasUpdatesTable  bool
}

var (
	sharedAdvisoryMu   sync.Mutex
	sharedAdvisoryByDB = make(map[*gorm.DB]*AdvisoryEPingService)
	sharedEPingOnce    sync.Once
	sharedEPingClient  *EPingClient
)

func getSharedEPingClient() *EPingClient {
	sharedEPingOnce.Do(func() {
		client := NewEPingClient()
		client.httpClient.Timeout = 15 * time.Second
		sharedEPingClient = client
		// Single non-blocking warmup of WTO HS7 taxonomy table per process
		go func() {
			_, _ = client.ResolveWTOHSIDs("1006")
		}()
	})
	return sharedEPingClient
}

// SharedAdvisoryEPingService returns a process-wide singleton per *gorm.DB so memory cache,
// single-flight coalescing, and WTO HS taxonomy persist cleanly across workspace requests.
func SharedAdvisoryEPingService(db *gorm.DB) *AdvisoryEPingService {
	sharedAdvisoryMu.Lock()
	defer sharedAdvisoryMu.Unlock()
	if svc, ok := sharedAdvisoryByDB[db]; ok && svc != nil {
		return svc
	}
	svc := NewAdvisoryEPingServiceWithClient(db, getSharedEPingClient())
	sharedAdvisoryByDB[db] = svc
	return svc
}

func NewAdvisoryEPingService(db *gorm.DB) *AdvisoryEPingService {
	client := NewEPingClient()
	client.httpClient.Timeout = 15 * time.Second
	return NewAdvisoryEPingServiceWithClient(db, client)
}

func NewAdvisoryEPingServiceWithClient(db *gorm.DB, client *EPingClient) *AdvisoryEPingService {
	if client == nil {
		client = NewEPingClient()
	}
	return &AdvisoryEPingService{
		db:       db,
		client:   client,
		ttl:      24 * time.Hour,
		memCache: make(map[string]advisoryCacheEntry, 128),
		inflight: make(map[string]*inflightAdvisoryCall),
	}
}

// GetAdvisoriesNonBlocking returns cached WTO SPS/TBT advisories in <2ms and caps cold live HTTP
// waits at maxWait (falling back to async background hydration when upstream WTO is slow).
func (s *AdvisoryEPingService) GetAdvisoriesNonBlocking(destISO, hsRaw string, maxWait time.Duration) []compliance.ComplianceAdvisory {
	items, _ := s.GetAdvisoriesNonBlockingWithStatus(destISO, hsRaw, maxWait)
	return items
}

// GetAdvisoriesNonBlockingWithStatus also reports whether a cold live WTO fetch is still warming
// in the background so the UI can show a syncing indicator and auto-refresh instead of a fake "0".
func (s *AdvisoryEPingService) GetAdvisoriesNonBlockingWithStatus(destISO, hsRaw string, maxWait time.Duration) ([]compliance.ComplianceAdvisory, bool) {
	if s == nil {
		return nil, false
	}
	dest := strings.ToUpper(strings.TrimSpace(destISO))
	if dest == "" {
		return nil, false
	}
	cleanHs := compliance.CleanHsCode(hsRaw)
	hsPrefix := cleanHs
	if len(hsPrefix) > 6 {
		hsPrefix = hsPrefix[:6]
	}
	cacheHsKey := "v3:" + hsPrefix
	key := dest + "|" + cacheHsKey

	s.cacheMu.RLock()
	if entry, ok := s.memCache[key]; ok && time.Now().Before(entry.expiresAt) {
		s.cacheMu.RUnlock()
		return entry.items, false
	}
	s.cacheMu.RUnlock()

	if cached, fresh, ok := s.readDBCacheSWR(dest, cacheHsKey, cleanHs); ok {
		if fresh {
			s.writeMemCache(key, cached, s.ttl)
			return cached, false
		}
		// Stale-while-revalidate: serve cached advisories immediately while refreshing async
		s.writeMemCache(key, cached, 5*time.Minute)
		go func() {
			s.refreshAdvisoryEntry(dest, cacheHsKey, hsPrefix, cleanHs, key)
		}()
		return cached, false
	}

	if maxWait <= 0 {
		maxWait = 900 * time.Millisecond
	}
	ch := make(chan []compliance.ComplianceAdvisory, 1)
	go func() {
		ch <- s.GetAdvisories(dest, hsRaw)
	}()

	timer := time.NewTimer(maxWait)
	defer timer.Stop()
	select {
	case res := <-ch:
		return res, false
	case <-timer.C:
		// Return fast local updates immediately while live WTO finishes warming DB cache in background
		return s.queryLocalComplianceUpdates(dest, cleanHs), true
	}
}

func (s *AdvisoryEPingService) initSchemaFlags() {
	s.schemaOnce.Do(func() {
		if s.db == nil {
			return
		}
		s.hasCacheTable = s.db.Migrator().HasTable(&models.WtoEpingCache{})
		s.hasUpdatesTable = s.db.Migrator().HasTable(&models.ComplianceUpdate{})
	})
}

func (s *AdvisoryEPingService) refreshAdvisoryEntry(dest, cacheHsKey, hsPrefix, cleanHs, key string) {
	items, liveOK := s.fetchAndNormalize(dest, hsPrefix, cleanHs)
	if liveOK {
		s.writeDBCache(dest, cacheHsKey, items)
		s.writeMemCache(key, items, s.ttl)
	}
}

// GetAdvisories returns non-blocking official WTO SPS/TBT notices for (destISO + cleanHs).
func (s *AdvisoryEPingService) GetAdvisories(destISO, hsRaw string) []compliance.ComplianceAdvisory {
	if s == nil {
		return nil
	}
	dest := strings.ToUpper(strings.TrimSpace(destISO))
	if dest == "" {
		return nil
	}
	cleanHs := compliance.CleanHsCode(hsRaw)
	hsPrefix := cleanHs
	if len(hsPrefix) > 6 {
		hsPrefix = hsPrefix[:6]
	}

	cacheHsKey := "v3:" + hsPrefix
	key := dest + "|" + cacheHsKey

	// 1. O(1) In-Memory TTL Cache
	s.cacheMu.RLock()
	if entry, ok := s.memCache[key]; ok && time.Now().Before(entry.expiresAt) {
		s.cacheMu.RUnlock()
		return entry.items
	}
	s.cacheMu.RUnlock()

	// 2. Request Coalescing across concurrent callers for the same (Country, HS)
	s.flightMu.Lock()
	if call, running := s.inflight[key]; running {
		s.flightMu.Unlock()
		call.wg.Wait()
		return call.items
	}
	call := &inflightAdvisoryCall{}
	call.wg.Add(1)
	s.inflight[key] = call
	s.flightMu.Unlock()

	defer func() {
		call.wg.Done()
		s.flightMu.Lock()
		delete(s.inflight, key)
		s.flightMu.Unlock()
	}()

	// 3. Check 24h DB cache first
	if cached, fresh, ok := s.readDBCacheSWR(dest, cacheHsKey, cleanHs); ok && fresh {
		s.writeMemCache(key, cached, s.ttl)
		call.items = cached
		return cached
	}

	// 4. Query Live WTO ePing + local approved ComplianceUpdate WTO rows (Zero AI)
	items, liveOK := s.fetchAndNormalize(dest, hsPrefix, cleanHs)
	if liveOK {
		s.writeDBCache(dest, cacheHsKey, items)
		s.writeMemCache(key, items, s.ttl)
	} else {
		// Transient live fetch error: keep short in-memory backoff only; never poison 24h DB cache
		s.writeMemCache(key, items, 2*time.Minute)
	}
	call.items = items
	return items
}

func (s *AdvisoryEPingService) readDBCacheSWR(dest, cacheHsKey, cleanHs string) ([]compliance.ComplianceAdvisory, bool, bool) {
	s.initSchemaFlags()
	if !s.hasCacheTable {
		return nil, false, false
	}
	var rec models.WtoEpingCache
	if err := s.db.Where("country_iso = ? AND hs_prefix = ?", dest, cacheHsKey).
		Order("fetched_at desc").First(&rec).Error; err != nil {
		return nil, false, false
	}
	isFresh := !rec.FetchedAt.IsZero() && time.Since(rec.FetchedAt) <= s.ttl
	var items []compliance.ComplianceAdvisory
	if len(rec.PayloadJSON) > 0 {
		if err := json.Unmarshal(rec.PayloadJSON, &items); err == nil {
			filtered := make([]compliance.ComplianceAdvisory, 0, len(items))
			seen := make(map[string]bool, len(items))
			for _, it := range items {
				if hsTextMatchesTarget(cleanHs, it.HsCodeText) {
					key := canonicalAdvisoryKey(it.DocumentSymbol, it.ID)
					if key != "" && seen[key] {
						continue
					}
					if key != "" {
						seen[key] = true
					}
					it.NoticeURL = resolveWtoNoticeURL(it.NoticeURL, it.DocumentSymbol)
					filtered = append(filtered, it)
				}
			}
			sortAdvisoriesNewestFirst(filtered)
			return filtered, isFresh, true
		}
	}
	return nil, isFresh, true
}

func (s *AdvisoryEPingService) writeDBCache(dest, hsPrefix string, items []compliance.ComplianceAdvisory) {
	s.initSchemaFlags()
	if !s.hasCacheTable {
		return
	}
	payload, _ := json.Marshal(items)
	rec := models.WtoEpingCache{
		CountryISO:  dest,
		HsPrefix:    hsPrefix,
		PayloadJSON: datatypes.JSON(payload),
		FetchedAt:   time.Now(),
	}
	_ = s.db.Where("country_iso = ? AND hs_prefix = ?", dest, hsPrefix).
		Assign(rec).FirstOrCreate(&rec).Error
}

func (s *AdvisoryEPingService) writeMemCache(key string, items []compliance.ComplianceAdvisory, ttl time.Duration) {
	if ttl <= 0 {
		ttl = s.ttl
	}
	s.cacheMu.Lock()
	s.memCache[key] = advisoryCacheEntry{
		items:     items,
		expiresAt: time.Now().Add(ttl),
	}
	s.cacheMu.Unlock()
}

func (s *AdvisoryEPingService) fetchAndNormalize(dest, hsPrefix, cleanHs string) ([]compliance.ComplianceAdvisory, bool) {
	profile, hasProfile := compliance.LookupCountry(dest)
	countryName := dest
	wtoMember := dest
	if hasProfile {
		countryName = profile.Name
		if profile.WTOEPingMember != "" {
			wtoMember = profile.WTOEPingMember
		} else {
			wtoMember = profile.Name
		}
	}

	out := s.queryLocalComplianceUpdates(dest, cleanHs)
	seenSymbols := make(map[string]bool, len(out))
	for _, existing := range out {
		if k := canonicalAdvisoryKey(existing.DocumentSymbol, existing.ID); k != "" {
			seenSymbols[k] = true
		}
	}

	// Query Live WTO ePing API safely (fail-open if offline/unreachable).
	// Pass canonical ISO-2 dest (or U918 for EU27) so resolveEPingCountryID never rejects
	// long WTO display labels like "Saudi Arabia, Kingdom of" or "Korea, Republic of".
	epingCountry := dest
	if strings.EqualFold(wtoMember, "European Union") || isEU27ISO2(dest) {
		epingCountry = "U918"
	}
	liveOK := true
	if s.client != nil {
		res, err := s.client.SearchNotifications(EPingSearchParams{
			Country:  epingCountry,
			HSCode:   cleanHs,
			PageSize: 12,
		})
		if err != nil || res == nil {
			liveOK = false
		} else {
			for _, item := range res.Items {
				hsTxt := normalizeItemHsText(item)
				combinedHs := combineItemHsSources(item)
				if !hsTextMatchesTarget(cleanHs, combinedHs) {
					continue
				}
				sym := strings.TrimSpace(item.DocumentSymbol)
				id := sym
				if id == "" {
					id = strings.TrimSpace(item.ID)
				}
				key := canonicalAdvisoryKey(sym, id)
				if key == "" || seenSymbols[key] {
					continue
				}
				seenSymbols[key] = true
				out = append(out, compliance.ComplianceAdvisory{
					ID:             id,
					DocumentSymbol: sym,
					Title:          item.TitlePlain,
					Summary:        truncateText(item.DescriptionPlain, 220),
					Area:           defaultArea(item.Area),
					CountryISO:     dest,
					CountryName:    countryName,
					HsCodeText:     hsTxt,
					NoticeURL:      resolveWtoNoticeURL(item.LinkToNotification, sym),
					PublishedDate:  strings.TrimSpace(item.DistributionDate),
					Source:         "WTO_EPING",
				})
			}
		}
	}

	sortAdvisoriesNewestFirst(out)
	if len(out) > 6 {
		out = out[:6]
	}

	return out, liveOK
}

func (s *AdvisoryEPingService) queryLocalComplianceUpdates(dest, cleanHs string) []compliance.ComplianceAdvisory {
	s.initSchemaFlags()
	if !s.hasUpdatesTable {
		return nil
	}
	profile, hasProfile := compliance.LookupCountry(dest)
	countryName := dest
	if hasProfile {
		countryName = profile.Name
	}

	var updates []models.ComplianceUpdate
	_ = s.db.Where("destination_country = ? AND source = ?", dest, "WTO_EPING").
		Order("id desc").Limit(20).Find(&updates).Error

	var out []compliance.ComplianceAdvisory
	seenSymbols := make(map[string]bool)
	for _, u := range updates {
		var payload map[string]interface{}
		_ = json.Unmarshal(u.ProposedRuleJSON, &payload)
		sym, _ := payload["document_symbol"].(string)
		title, _ := payload["title"].(string)
		desc, _ := payload["description"].(string)
		area, _ := payload["area"].(string)
		link, _ := payload["link_to_wto_doc"].(string)
		pubDate, _ := payload["distribution_date"].(string)
		hsTxt, _ := payload["hs_code"].(string)
		if len(cleanHs) >= 2 {
			prefixMatched := u.HSCodePrefix != "" && u.HSCodePrefix != "GENERAL" && hsTextMatchesTarget(cleanHs, u.HSCodePrefix)
			payloadMatched := hsTxt != "" && hsTextMatchesTarget(cleanHs, hsTxt)
			if !prefixMatched && !payloadMatched {
				continue
			}
		}
		if title == "" {
			continue
		}
		sym = strings.TrimSpace(sym)
		id := sym
		if id == "" {
			id = fmt.Sprintf("wto-local-%d", u.ID)
		}
		key := canonicalAdvisoryKey(sym, id)
		if seenSymbols[key] {
			continue
		}
		seenSymbols[key] = true
		out = append(out, compliance.ComplianceAdvisory{
			ID:             id,
			DocumentSymbol: sym,
			Title:          title,
			Summary:        truncateText(desc, 220),
			Area:           defaultArea(area),
			CountryISO:     dest,
			CountryName:    countryName,
			HsCodeText:     hsTxt,
			NoticeURL:      resolveWtoNoticeURL(link, sym),
			PublishedDate:  strings.TrimSpace(pubDate),
			Source:         "WTO_EPING",
		})
	}
	sortAdvisoriesNewestFirst(out)
	return out
}

func combineItemHsSources(item EPingNotificationItem) string {
	var parts []string
	if strings.TrimSpace(item.HsCodeText) != "" {
		parts = append(parts, item.HsCodeText)
	}
	for _, h := range item.HsCodes {
		if strings.TrimSpace(h.Code) != "" {
			parts = append(parts, h.Code)
		}
	}
	return strings.Join(parts, ", ")
}

func normalizeItemHsText(item EPingNotificationItem) string {
	if len(item.HsCodes) > 0 {
		seen := make(map[string]bool, len(item.HsCodes))
		parts := make([]string, 0, len(item.HsCodes))
		for _, h := range item.HsCodes {
			code := compliance.CleanHsCode(h.Code)
			if code != "" && !seen[code] {
				seen[code] = true
				parts = append(parts, code)
			}
		}
		if len(parts) > 0 {
			return strings.Join(parts, ", ")
		}
	}
	return strings.TrimSpace(item.HsCodeText)
}

// hsTextMatchesTarget ensures an upstream WTO notice strictly matches the deal's tariff code
// at Chapter (2-digit), Heading (4-digit), or exact Subheading (6-digit) granularity — preventing both
// cross-chapter leakage (HS 24 Tobacco on HS 1006 Rice) and sibling 6-digit leakage (843131 on 843149).
func hsTextMatchesTarget(targetCleanHS, itemHsText string) bool {
	if len(targetCleanHS) < 2 {
		return true
	}
	rawTokens := strings.FieldsFunc(itemHsText, func(r rune) bool {
		return r == ',' || r == ';' || r == '/' || r == ' ' || r == '\t' || r == '\n'
	})
	if len(rawTokens) == 0 {
		return false
	}
	target2 := targetCleanHS[:2]
	target4 := ""
	if len(targetCleanHS) >= 4 {
		target4 = targetCleanHS[:4]
	}
	target6 := ""
	if len(targetCleanHS) >= 6 {
		target6 = targetCleanHS[:6]
	}
	for _, raw := range rawTokens {
		tok := compliance.CleanHsCode(raw)
		if len(tok) < 2 {
			continue
		}
		switch {
		case len(tok) >= 6:
			if target6 != "" {
				if tok[:6] == target6 {
					return true
				}
			} else if target4 != "" && tok[:4] == target4 {
				return true
			}
		case len(tok) >= 4:
			if target4 != "" && tok[:4] == target4 {
				return true
			}
		default: // 2-digit chapter tag
			if tok[:2] == target2 {
				return true
			}
		}
	}
	return false
}

func resolveWtoNoticeURL(rawLink, documentSymbol string) string {
	link := strings.TrimSpace(rawLink)
	sym := strings.TrimSpace(documentSymbol)
	lower := strings.ToLower(link)
	isLegacyDirectDoc := strings.Contains(lower, "imrd/directdoc.asp") ||
		strings.HasSuffix(lower, ".doc") ||
		strings.HasSuffix(lower, ".docx")
	if sym != "" && (link == "" || isLegacyDirectDoc) {
		return "https://eping.wto.org/en/Search/Index?documentSymbol=" + url.QueryEscape(sym)
	}
	return link
}

func defaultArea(area string) string {
	clean := strings.ToUpper(strings.TrimSpace(area))
	if clean == "" {
		return "SPS/TBT"
	}
	return clean
}

func truncateText(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return strings.TrimSpace(s[:max]) + "…"
}

func canonicalAdvisoryKey(sym, id string) string {
	if s := strings.ToUpper(strings.TrimSpace(sym)); s != "" {
		return s
	}
	return strings.ToUpper(strings.TrimSpace(id))
}

var advisoryDateLayouts = []string{
	time.RFC3339,
	"2006-01-02T15:04:05",
	"2006-01-02",
	"02 Jan 2006",
	"2 Jan 2006",
}

func parseAdvisoryDate(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range advisoryDateLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func sortAdvisoriesNewestFirst(items []compliance.ComplianceAdvisory) {
	sort.SliceStable(items, func(i, j int) bool {
		ti, oki := parseAdvisoryDate(items[i].PublishedDate)
		tj, okj := parseAdvisoryDate(items[j].PublishedDate)
		if oki != okj {
			return oki
		}
		if oki && !ti.Equal(tj) {
			return ti.After(tj)
		}
		return strings.ToUpper(strings.TrimSpace(items[i].DocumentSymbol)) >
			strings.ToUpper(strings.TrimSpace(items[j].DocumentSymbol))
	})
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
