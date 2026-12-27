package compliance

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	"exim-backend/internal/doccatalog"
	"exim-backend/internal/models"

	"gorm.io/gorm"
)

type cachedNTMResult struct {
	docs      []DocumentRequirement
	expiresAt time.Time
}

// NtmDbResolver evaluates Vector 5: Admin-approved PostgreSQL ProductArchetype & UNCTAD TRAINS NTM rules.
// Uses an 8->6->4->2 digit HS prefix ladder with a read-through RWMutex cache (O(1) on cache hit).
// Never includes unapproved/AI-pending rules in Tier-1 mandatory blockers (zero false positives).
type NtmDbResolver struct {
	db    *gorm.DB
	mu    sync.RWMutex
	cache map[string]cachedNTMResult
	ttl   time.Duration
}

func NewNtmDbResolver(db *gorm.DB) *NtmDbResolver {
	return &NtmDbResolver{
		db:    db,
		cache: make(map[string]cachedNTMResult, 256),
		ttl:   15 * time.Minute,
	}
}

func (r *NtmDbResolver) Resolve(ctx *EvaluationContext) []DocumentRequirement {
	if r == nil || r.db == nil || ctx == nil || len(ctx.CleanHs) < 2 {
		return nil
	}

	dest := strings.ToUpper(strings.TrimSpace(ctx.DestinationCountry))
	cacheKey := dest + "|" + ctx.CleanHs

	r.mu.RLock()
	if hit, ok := r.cache[cacheKey]; ok && time.Now().Before(hit.expiresAt) {
		r.mu.RUnlock()
		return hit.docs
	}
	r.mu.RUnlock()

	docs := r.queryLadder(ctx.CleanHs, dest)

	r.mu.Lock()
	r.cache[cacheKey] = cachedNTMResult{
		docs:      docs,
		expiresAt: time.Now().Add(r.ttl),
	}
	r.mu.Unlock()

	return docs
}

// Invalidate clears the in-memory NTM cache (called after CLI seeding or admin rule updates).
func (r *NtmDbResolver) Invalidate() {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.cache = make(map[string]cachedNTMResult, 256)
	r.mu.Unlock()
}

func (r *NtmDbResolver) queryLadder(cleanHs, dest string) []DocumentRequirement {
	// Gracefully return nil on minimal SQLite test DBs without product_archetypes table
	if !r.db.Migrator().HasTable(&models.ProductArchetype{}) {
		return nil
	}

	maxLen := len(cleanHs)
	if maxLen > 8 {
		maxLen = 8
	}
	if maxLen%2 != 0 {
		maxLen--
	}

	var prefixes []string
	for l := maxLen; l >= 2; l -= 2 {
		prefixes = append(prefixes, cleanHs[:l])
	}
	if len(prefixes) == 0 {
		return nil
	}

	// Single query fetches strictly verified & attributed destination/global archetypes across the HS ladder
	var matches []models.ProductArchetype
	destCandidates := []string{dest, ""}
	if err := r.db.
		Where("hs_code_prefix IN ? AND destination_country IN ? AND review_status = ? AND COALESCE(source_authority, '') <> ''",
			prefixes, destCandidates, "approved").
		Find(&matches).Error; err != nil || len(matches) == 0 {
		return nil
	}

	// Pick the most specific match (longest prefix, destination override preferred over global)
	best := matches[0]
	bestScore := len(best.HsCodePrefix)*2 + boolScore(best.DestinationCountry != "")
	for _, m := range matches[1:] {
		score := len(m.HsCodePrefix)*2 + boolScore(m.DestinationCountry != "")
		if score > bestScore {
			best = m
			bestScore = score
		}
	}

	var rawSlots []string
	if len(best.RequiredDocuments) > 0 {
		_ = json.Unmarshal(best.RequiredDocuments, &rawSlots)
	}
	if len(rawSlots) == 0 {
		return nil
	}

	auth := best.SourceAuthority
	if auth == "" {
		auth = "Approved Trade Rulebook"
	}

	var docs []DocumentRequirement
	for _, raw := range rawSlots {
		slot := doccatalog.ResolveCanonicalSlot(raw)
		desc := doccatalog.Resolve(slot)
		if desc == nil {
			continue // Strictly ignore unmapped/hallucinated identifiers — zero orphan slots
		}

		// Do not elevate universal baseline documents here unless specifically mapped in catalog
		docs = append(docs, DocumentRequirement{
			SlotKey:       desc.SlotKey,
			Name:          desc.Label,
			Phase:         desc.Phase,
			SourceType:    desc.SourceType,
			DocType:       canonicalTypeForDesc(desc),
			IsMandatory:   true,
			Tier:          "mandatory",
			Statute:       auth,
			Description:   desc.Desc,
			RiskIfOmitted: best.SpecialWarning,
			SourceOrigin:  "NTM_DB",
		})
	}

	return docs
}

func boolScore(b bool) int {
	if b {
		return 1
	}
	return 0
}

func canonicalTypeForDesc(desc *doccatalog.DocumentDescriptor) string {
	if desc.SourceType == "generated" {
		return desc.CanonicalType
	}
	return ""
}
