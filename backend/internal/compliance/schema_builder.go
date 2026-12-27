package compliance

import (
	_ "embed"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
)

//go:embed global_permit_catalog.json
var globalPermitCatalogRaw []byte

//go:embed country_authorities.json
var countryAuthoritiesRaw []byte

// SchemaFieldDef describes a single dynamic property emitted by SchemaBuilder, including ownership scope.
type SchemaFieldDef struct {
	Key                 string   `json:"key,omitempty"`
	SemanticSlot        string   `json:"semantic_slot,omitempty"`
	SourceLicenseKey    string   `json:"source_license_key,omitempty"`
	Type                string   `json:"type"`
	Label               string   `json:"label"`
	Placeholder         string   `json:"placeholder,omitempty"`
	Required            bool     `json:"required,omitempty"`
	Scope               string   `json:"scope,omitempty"` // "commodity" | "exporter" | "importer" | "deal_cert"
	FirmDefaultEligible bool     `json:"firm_default_eligible,omitempty"`
	Options             []string `json:"options,omitempty"`
}

// PropertyDef preserves backward compatibility for callers referencing PropertyDef.
type PropertyDef = SchemaFieldDef

type ftaEntry struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Placeholder string `json:"placeholder"`
}

type scopeBucketKey struct {
	scope  string
	bucket string
}

type ftaPairKey struct {
	origin     string
	dest       string
	originBloc string
	destBloc   string
}

// SchemaBuilder resolves 195+ country regulatory schemas and HS commodity specs in O(1) time.
type SchemaBuilder struct {
	countryLookup      map[string]CountryProfile
	countryAuthorities map[string]map[string]string
	chapterBuckets     [98]string
	originCountryIdx   map[scopeBucketKey][]SchemaFieldDef
	originBlocIdx      map[scopeBucketKey][]SchemaFieldDef
	originGlobalIdx    map[string][]SchemaFieldDef
	destCountryIdx     map[scopeBucketKey][]SchemaFieldDef
	destBlocIdx        map[scopeBucketKey][]SchemaFieldDef
	destGlobalIdx      map[string][]SchemaFieldDef
	ftaExactPairs      map[ftaPairKey]ftaEntry
	ftaIntraBlocs      map[string]ftaEntry
}

var (
	sharedSBOnce sync.Once
	sharedSB     *SchemaBuilder
)

// SharedSchemaBuilder returns a singleton O(1) SchemaBuilder so services avoid rebuilding indices repeatedly.
func SharedSchemaBuilder() *SchemaBuilder {
	sharedSBOnce.Do(func() {
		sharedSB = NewSchemaBuilder()
	})
	return sharedSB
}

// NewSchemaBuilder initializes all O(1) lookup indices from country_master.go and global_permit_catalog.json.
func NewSchemaBuilder() *SchemaBuilder {
	sb := &SchemaBuilder{
		countryLookup:      make(map[string]CountryProfile, 450),
		countryAuthorities: make(map[string]map[string]string, 70),
		originCountryIdx:   make(map[scopeBucketKey][]SchemaFieldDef, 32),
		originBlocIdx:      make(map[scopeBucketKey][]SchemaFieldDef, 16),
		originGlobalIdx:    make(map[string][]SchemaFieldDef, 24),
		destCountryIdx:     make(map[scopeBucketKey][]SchemaFieldDef, 32),
		destBlocIdx:        make(map[scopeBucketKey][]SchemaFieldDef, 16),
		destGlobalIdx:      make(map[string][]SchemaFieldDef, 8),
		ftaExactPairs:      make(map[ftaPairKey]ftaEntry, 16),
		ftaIntraBlocs:      make(map[string]ftaEntry, 16),
	}
	sb.loadIndices()
	return sb
}

type rawCatalogRule struct {
	Codes   []string       `json:"codes"`
	Blocs   []string       `json:"blocs"`
	Buckets []string       `json:"buckets"`
	Field   SchemaFieldDef `json:"field"`
}

type rawFTAPairRule struct {
	Origin      string `json:"origin"`
	OriginBloc  string `json:"origin_bloc"`
	Dest        string `json:"dest"`
	DestBloc    string `json:"dest_bloc"`
	Key         string `json:"key"`
	Label       string `json:"label"`
	Placeholder string `json:"placeholder"`
}

func (sb *SchemaBuilder) loadIndices() {
	var catalog struct {
		CountryAliases     map[string]string   `json:"country_aliases"`
		ChapterBuckets     map[string]string   `json:"chapter_buckets"`
		OriginCountryRules []rawCatalogRule    `json:"origin_country_rules"`
		OriginBlocRules    []rawCatalogRule    `json:"origin_bloc_rules"`
		OriginGlobalRules  []rawCatalogRule    `json:"origin_global_rules"`
		DestCountryRules   []rawCatalogRule    `json:"dest_country_rules"`
		DestBlocRules      []rawCatalogRule    `json:"dest_bloc_rules"`
		DestGlobalRules    []rawCatalogRule    `json:"dest_global_rules"`
		FTAPairs           []rawFTAPairRule    `json:"fta_pairs"`
		FTAIntraBlocs      map[string]ftaEntry `json:"fta_intra_blocs"`
	}
	if err := json.Unmarshal(globalPermitCatalogRaw, &catalog); err != nil {
		panic("failed to load global_permit_catalog.json: " + err.Error())
	}

	// 1. Index all 195+ countries by ISO2 and normalized full name in O(1)
	for iso, prof := range AllCountryProfiles() {
		upISO := strings.ToUpper(strings.TrimSpace(iso))
		sb.countryLookup[upISO] = prof
		if name := strings.ToUpper(strings.TrimSpace(prof.Name)); name != "" {
			sb.countryLookup[name] = prof
		}
	}
	// Pseudo-bloc entry for generic "EU"
	sb.countryLookup["EU"] = CountryProfile{ISO2: "EU", Name: "European Union", Bloc: "EU27"}
	for alias, iso := range catalog.CountryAliases {
		upAlias := strings.ToUpper(strings.TrimSpace(alias))
		if prof, ok := sb.countryLookup[strings.ToUpper(strings.TrimSpace(iso))]; ok {
			sb.countryLookup[upAlias] = prof
		}
	}

	// 2. Build [98]string O(1) chapter bucket lookup
	for i := 1; i <= 97; i++ {
		sb.chapterBuckets[i] = "GENERAL"
	}
	for chStr, bucket := range catalog.ChapterBuckets {
		if n, err := strconv.Atoi(chStr); err == nil && n >= 1 && n <= 97 {
			sb.chapterBuckets[n] = bucket
		}
	}

	indexCountryRules := func(rules []rawCatalogRule, dst map[scopeBucketKey][]SchemaFieldDef) {
		for _, r := range rules {
			for _, c := range r.Codes {
				for _, b := range r.Buckets {
					k := scopeBucketKey{scope: c, bucket: b}
					dst[k] = append(dst[k], r.Field)
				}
			}
		}
	}
	indexBlocRules := func(rules []rawCatalogRule, dst map[scopeBucketKey][]SchemaFieldDef) {
		for _, r := range rules {
			for _, bl := range r.Blocs {
				for _, b := range r.Buckets {
					k := scopeBucketKey{scope: bl, bucket: b}
					dst[k] = append(dst[k], r.Field)
				}
			}
		}
	}
	indexGlobalRules := func(rules []rawCatalogRule, dst map[string][]SchemaFieldDef) {
		for _, r := range rules {
			for _, b := range r.Buckets {
				dst[b] = append(dst[b], r.Field)
			}
		}
	}

	indexCountryRules(catalog.OriginCountryRules, sb.originCountryIdx)
	indexBlocRules(catalog.OriginBlocRules, sb.originBlocIdx)
	indexGlobalRules(catalog.OriginGlobalRules, sb.originGlobalIdx)
	indexCountryRules(catalog.DestCountryRules, sb.destCountryIdx)
	indexBlocRules(catalog.DestBlocRules, sb.destBlocIdx)
	indexGlobalRules(catalog.DestGlobalRules, sb.destGlobalIdx)

	for _, p := range catalog.FTAPairs {
		k := ftaPairKey{
			origin:     p.Origin,
			dest:       p.Dest,
			originBloc: p.OriginBloc,
			destBloc:   p.DestBloc,
		}
		sb.ftaExactPairs[k] = ftaEntry{Key: p.Key, Label: p.Label, Placeholder: p.Placeholder}
	}
	for bloc, entry := range catalog.FTAIntraBlocs {
		sb.ftaIntraBlocs[bloc] = entry
	}
	if err := json.Unmarshal(countryAuthoritiesRaw, &sb.countryAuthorities); err != nil {
		panic("failed to load country_authorities.json: " + err.Error())
	}
}

// ResolveCountryProfile normalizes a full country name, alias, or ISO-2 code into a 195-country CountryProfile in O(1).
func (sb *SchemaBuilder) ResolveCountryProfile(c string) (CountryProfile, bool) {
	clean := strings.ToUpper(strings.TrimSpace(c))
	if clean == "" {
		return CountryProfile{}, false
	}
	if prof, ok := sb.countryLookup[clean]; ok {
		return prof, true
	}
	if len(clean) == 2 {
		return CountryProfile{ISO2: clean, Bloc: "REST"}, true
	}
	return CountryProfile{ISO2: clean, Bloc: "REST"}, false
}

// NormalizeCountry maps full country names, aliases, or ISO-2 strings to uppercase ISO-2 codes.
func (sb *SchemaBuilder) NormalizeCountry(c string) string {
	if prof, ok := sb.ResolveCountryProfile(c); ok && prof.ISO2 != "" {
		return prof.ISO2
	}
	return strings.ToUpper(strings.TrimSpace(c))
}

func (sb *SchemaBuilder) bucketForHS(cleanHs string) string {
	if len(cleanHs) < 2 {
		return "GENERAL"
	}
	if ch, err := strconv.Atoi(cleanHs[:2]); err == nil && ch >= 1 && ch <= 97 {
		return sb.chapterBuckets[ch]
	}
	return "GENERAL"
}

// BuildSchema dynamically builds the 4-block JSON Schema using 195-country Country -> Bloc -> Global resolution.
func (sb *SchemaBuilder) BuildSchema(hsCode, origin, dest string) map[string]interface{} {
	return sb.BuildSchemaWithDispatch(hsCode, origin, "", dest)
}

// BuildSchemaWithDispatch builds the 4-block JSON Schema with collision-free re-exporter (dispatch_*) permits
// whenever physical DispatchCountry differs from manufacturing OriginCountry.
func (sb *SchemaBuilder) BuildSchemaWithDispatch(hsCode, origin, dispatch, dest string) map[string]interface{} {
	cleanHs := CleanHsCode(hsCode)
	originProf, hasOrigin := sb.ResolveCountryProfile(origin)
	destProf, hasDest := sb.ResolveCountryProfile(dest)

	dispatchProf := originProf
	hasDispatch := hasOrigin
	if strings.TrimSpace(dispatch) != "" {
		dispatchProf, hasDispatch = sb.ResolveCountryProfile(dispatch)
	}
	bucket := sb.bucketForHS(cleanHs)

	properties := make(map[string]interface{})

	// ── BLOCK 1: Commodity Physical Specs (HS Chapter) ──
	sb.applyCommodityBlock(cleanHs, properties)

	// ── BLOCK 2a: Origin Exporter Licenses (Country -> Bloc -> UNCTAD Global, slot-deduplicated & localized) ──
	if hasOrigin {
		for _, f := range sb.collectOriginFields(originProf, bucket) {
			putProperty(properties, f.Key, f)
		}
	}

	// ── BLOCK 2b: Re-Exporter / Dispatch Licenses (namespaced with dispatch_<key> when Dispatch != Origin) ──
	isReexport := hasDispatch && dispatchProf.ISO2 != "" && (!hasOrigin || dispatchProf.ISO2 != originProf.ISO2)
	if isReexport {
		for _, f := range sb.collectOriginFields(dispatchProf, bucket) {
			origKey := f.Key
			f.Key = "dispatch_" + origKey
			f.SourceLicenseKey = origKey
			f.Label = "Re-Exporter · " + f.Label + " (" + dispatchProf.ISO2 + ")"
			if f.SemanticSlot != "" {
				f.SemanticSlot = "dispatch_" + f.SemanticSlot
			}
			putProperty(properties, f.Key, f)
		}
	}

	// ── BLOCK 3: Destination Importer & Customs Regime (Country -> Bloc -> UNCTAD Global + EU EUDR/CBAM & AU BMSB) ──
	if hasDest {
		for _, f := range sb.collectScopedFields(
			destProf.ISO2, destProf.Bloc, bucket,
			sb.destCountryIdx, sb.destBlocIdx, sb.destGlobalIdx,
		) {
			putProperty(properties, f.Key, f)
		}
		sb.applySpecialChapterMandates(destProf, cleanHs, properties)
	}

	// ── BLOCK 4: Bilateral / Multilateral FTA & Religious Rules (Strictly Manufacturing Origin -> Destination) ──
	normOrigin := originProf.ISO2
	normDest := destProf.ISO2
	sb.applyBilateralBlock(normOrigin, originProf.Bloc, normDest, destProf.Bloc, cleanHs, properties)

	return map[string]interface{}{
		"type":       "object",
		"properties": properties,
		"_meta": map[string]interface{}{
			"effective_origin":   normOrigin,
			"effective_dispatch": dispatchProf.ISO2,
			"effective_dest":     normDest,
			"is_reexport":        isReexport,
		},
	}
}

func putProperty(props map[string]interface{}, key string, def SchemaFieldDef) {
	m := map[string]interface{}{
		"type":  def.Type,
		"label": def.Label,
	}
	if def.Placeholder != "" {
		m["placeholder"] = def.Placeholder
	}
	if def.Scope != "" {
		m["scope"] = def.Scope
	}
	if def.FirmDefaultEligible {
		m["firm_default_eligible"] = true
	}
	if def.SemanticSlot != "" {
		m["semantic_slot"] = def.SemanticSlot
	}
	if def.SourceLicenseKey != "" {
		m["source_license_key"] = def.SourceLicenseKey
	}
	if len(def.Options) > 0 {
		m["options"] = def.Options
	}
	props[key] = m
}

var originSlotDomain = map[string]string{
	"origin_food_authority":      "food",
	"origin_livestock_authority": "vet",
	"origin_pharma_authority":    "pharma",
	"origin_chemical_authority":  "chemical",
	"origin_polymer_authority":   "polymer",
	"origin_leather_authority":   "leather",
	"origin_forestry_authority":  "forestry",
	"origin_paper_authority":     "paper",
	"origin_textiles_authority":  "textiles",
	"origin_ceramics_authority":  "ceramics",
	"origin_precious_authority":  "precious",
	"origin_minerals_authority":  "minerals",
	"origin_metals_authority":    "metals",
	"origin_oem_authority":       "oem",
	"origin_defense_authority":   "defense",
	"origin_general_authority":   "general",
}

var allSectorCatalogBuckets = []string{
	"LIVE_ANIMAL", "MEAT", "SEAFOOD", "FOOD_AGRI",
	"PHARMA", "MEDICAL_PRECISION", "CHEMICALS",
	"POLYMER_RUBBER", "HIDES_LEATHER", "WOOD_TIMBER", "PAPER_PULP",
	"TEXTILES_APPAREL", "CERAMICS_GLASS", "PRECIOUS_GEMS",
	"MINERALS_FUEL", "METALS", "MACHINERY_TECH", "VEHICLES",
	"ARMS_DEFENSE", "CONSUMER_ART",
}

func (sb *SchemaBuilder) localizeOriginField(prof CountryProfile, f SchemaFieldDef) SchemaFieldDef {
	domain := originSlotDomain[f.SemanticSlot]
	if domain == "" {
		return f
	}
	authMap := sb.countryAuthorities[prof.ISO2]
	if custom := strings.TrimSpace(authMap[domain]); custom != "" {
		f.Label = custom
		return f
	}
	if strings.HasPrefix(f.Key, "origin_") {
		suffix := strings.TrimPrefix(f.Label, "Exporter ")
		if gen := strings.TrimSpace(authMap["general"]); gen != "" {
			if idx := strings.Index(gen, " "); idx > 0 {
				// Use national commerce/standards prefix before broad suffix, preserving domain clarity
				prefix := gen
				if slashIdx := strings.Index(gen, " Sector "); slashIdx > 0 {
					prefix = gen[:slashIdx]
				} else if mfgIdx := strings.Index(gen, " Manufacturing "); mfgIdx > 0 {
					prefix = gen[:mfgIdx]
				} else if indIdx := strings.Index(gen, " Industrial "); indIdx > 0 {
					prefix = gen[:indIdx]
				} else if expIdx := strings.Index(gen, " Export "); expIdx > 0 {
					prefix = gen[:expIdx]
				}
				f.Label = prefix + " — " + suffix
				return f
			}
		}
		if prof.Name != "" {
			f.Label = prof.Name + " " + suffix
		}
	}
	return f
}

func (sb *SchemaBuilder) collectOriginFields(prof CountryProfile, bucket string) []SchemaFieldDef {
	raw := sb.collectScopedFields(prof.ISO2, prof.Bloc, bucket, sb.originCountryIdx, sb.originBlocIdx, sb.originGlobalIdx)
	out := make([]SchemaFieldDef, len(raw))
	for i, f := range raw {
		out[i] = sb.localizeOriginField(prof, f)
	}
	return out
}

// GetSectorLicenseCatalog returns every standing exporter sector license across all 97 HS chapters,
// localized cleanly for the given country using the exact same rules as BuildSchema (SSOT).
func (sb *SchemaBuilder) GetSectorLicenseCatalog(countryCode string) []SchemaFieldDef {
	prof, ok := sb.ResolveCountryProfile(countryCode)
	if !ok {
		prof = CountryProfile{ISO2: strings.ToUpper(strings.TrimSpace(countryCode)), Bloc: "REST"}
	}
	seenKeys := make(map[string]struct{}, 20)
	catalog := make([]SchemaFieldDef, 0, 18)
	for _, bucket := range allSectorCatalogBuckets {
		for _, f := range sb.collectOriginFields(prof, bucket) {
			if !f.FirmDefaultEligible {
				continue
			}
			if _, exists := seenKeys[f.Key]; exists {
				continue
			}
			seenKeys[f.Key] = struct{}{}
			catalog = append(catalog, f)
		}
	}
	return catalog
}

func (sb *SchemaBuilder) collectScopedFields(
	iso, bloc, bucket string,
	countryIdx, blocIdx map[scopeBucketKey][]SchemaFieldDef,
	globalIdx map[string][]SchemaFieldDef,
) []SchemaFieldDef {
	out := make([]SchemaFieldDef, 0, 6)
	filledSlots := make(map[string]struct{}, 6)
	addList := func(fields []SchemaFieldDef) {
		for _, f := range fields {
			if f.SemanticSlot != "" {
				if _, exists := filledSlots[f.SemanticSlot]; exists {
					continue
				}
				filledSlots[f.SemanticSlot] = struct{}{}
			}
			out = append(out, f)
		}
	}

	// Highest specificity: Exact Country + Exact Bucket, then Country + Wildcard "*"
	addList(countryIdx[scopeBucketKey{scope: iso, bucket: bucket}])
	addList(countryIdx[scopeBucketKey{scope: iso, bucket: "*"}])

	// Next specificity: Regional Trade Bloc + Bucket, then Bloc + Wildcard "*"
	if bloc != "" && bloc != "REST" {
		addList(blocIdx[scopeBucketKey{scope: bloc, bucket: bucket}])
		addList(blocIdx[scopeBucketKey{scope: bloc, bucket: "*"}])
	}

	// Universal UNCTAD MAST baseline: guarantees 0 blank countries out of 195+
	addList(globalIdx[bucket])
	return out
}

func (sb *SchemaBuilder) applySpecialChapterMandates(dest CountryProfile, cleanHs string, props map[string]interface{}) {
	if len(cleanHs) < 2 {
		return
	}
	ch := cleanHs[:2]
	if dest.Bloc == "EU27" {
		// EU CBAM also covers Inorganic Chemicals (28) & Fertilizers (31)
		if ch == "28" || ch == "31" {
			putProperty(props, "cbam_account_id", SchemaFieldDef{
				Type:        "string",
				Label:       "EU CBAM Declarant Account ID",
				Placeholder: "Authorized CBAM Declarant No.",
				Scope:       "importer",
			})
		}
		// EU EUDR Deforestation commodities
		if ch == "09" || ch == "12" || ch == "15" || ch == "18" || ch == "40" || ch == "44" {
			putProperty(props, "eudr_reference_no", SchemaFieldDef{
				Type:        "string",
				Label:       "EUDR Due Diligence Reference No.",
				Placeholder: "TRACES EUDR Due Diligence Statement ID",
				Scope:       "deal_cert",
			})
		}
	}
	if dest.ISO2 == "AU" && ((ch >= "06" && ch <= "14") || ch == "44") {
		putProperty(props, "offshore_treatment_date", SchemaFieldDef{
			Type:  "date",
			Label: "Offshore Treatment Date",
			Scope: "deal_cert",
		})
	}
}

func (sb *SchemaBuilder) applyCommodityBlock(cleanHs string, props map[string]interface{}) {
	if len(cleanHs) < 2 {
		putProperty(props, "country_of_manufacture", SchemaFieldDef{
			Type:  "string",
			Label: "Country of Manufacture",
			Scope: "commodity",
		})
		return
	}

	ch := cleanHs[:2]
	switch {
	case ch == "01":
		putProperty(props, "animal_breed", SchemaFieldDef{Type: "string", Label: "Breed / Species", Scope: "commodity"})
		putProperty(props, "age_months", SchemaFieldDef{Type: "number", Label: "Age (Months)", Scope: "commodity"})
	case ch == "02":
		putProperty(props, "meat_cut_spec", SchemaFieldDef{Type: "string", Label: "Meat Cut / Carcass Spec", Scope: "commodity"})
		putProperty(props, "storage_temperature_c", SchemaFieldDef{Type: "number", Label: "Storage Temp (°C)", Scope: "commodity"})
	case ch >= "06" && ch <= "14":
		putProperty(props, "crop_year", SchemaFieldDef{Type: "string", Label: "Crop / Harvest Year", Scope: "commodity"})
		putProperty(props, "moisture_pct", SchemaFieldDef{Type: "number", Label: "Moisture Content (%)", Scope: "commodity"})
		putProperty(props, "grade_spec", SchemaFieldDef{Type: "string", Label: "Grade / Purity Spec", Scope: "commodity"})
	case ch == "15":
		putProperty(props, "free_fatty_acids_pct", SchemaFieldDef{Type: "number", Label: "Free Fatty Acids (FFA %)", Scope: "commodity"})
		putProperty(props, "moisture_pct", SchemaFieldDef{Type: "number", Label: "Moisture & Impurities (%)", Scope: "commodity"})
		putProperty(props, "shelf_life_months", SchemaFieldDef{Type: "number", Label: "Shelf Life (Months)", Scope: "commodity"})
	case ch == "30":
		putProperty(props, "pharmacopeia_standard", SchemaFieldDef{Type: "string", Label: "Pharmacopeia Standard (USP/BP/EP)", Scope: "commodity"})
		putProperty(props, "batch_expiry_date", SchemaFieldDef{Type: "date", Label: "Batch Expiration Date", Scope: "commodity"})
	case ch >= "28" && ch <= "38":
		putProperty(props, "cas_number", SchemaFieldDef{Type: "string", Label: "CAS Registry Number", Scope: "commodity"})
		putProperty(props, "purity_pct", SchemaFieldDef{Type: "number", Label: "Chemical Purity (%)", Scope: "commodity"})
	case ch >= "72" && ch <= "83":
		putProperty(props, "steel_grade", SchemaFieldDef{Type: "string", Label: "Mill Grade / Standard Spec", Scope: "commodity"})
		putProperty(props, "heat_number", SchemaFieldDef{Type: "string", Label: "Heat / Melt Number", Scope: "commodity"})
	case ch == "84" || ch == "85":
		putProperty(props, "voltage", SchemaFieldDef{Type: "string", Label: "Operating Voltage", Scope: "commodity"})
		putProperty(props, "contains_lithium", SchemaFieldDef{Type: "boolean", Label: "Contains Lithium Batteries?", Scope: "commodity"})
	default:
		putProperty(props, "country_of_manufacture", SchemaFieldDef{Type: "string", Label: "Country of Manufacture", Scope: "commodity"})
	}
}

func (sb *SchemaBuilder) applyBilateralBlock(origin, originBloc, dest, destBloc, cleanHs string, props map[string]interface{}) {
	if RequiresHalalCompliance(cleanHs, dest) {
		putProperty(props, "halal_cert_number", SchemaFieldDef{
			Type:        "string",
			Label:       "Halal Certificate Number",
			Placeholder: "Consignment Halal Certificate Ref",
			Scope:       "deal_cert",
		})
		putProperty(props, "halal_cert_body", SchemaFieldDef{
			Type:        "string",
			Label:       "Accredited Halal Certifying Body",
			Placeholder: "e.g. MUI / JAKIM / EIAC / ESMA Accredited Body",
			Scope:       "deal_cert",
		})
	}

	if origin == "" || dest == "" {
		return
	}

	// Exact bilateral FTA pair lookup in O(1)
	if entry, ok := sb.lookupFTAPair(origin, originBloc, dest, destBloc); ok {
		putProperty(props, entry.Key, SchemaFieldDef{
			Type:        "string",
			Label:       entry.Label,
			Placeholder: entry.Placeholder,
			Scope:       "deal_cert",
		})
		return
	}

	// Intra-bloc FTA treaty lookup (EU27, USMCA, ASEAN, GCC, MERCOSUR, EFTA, EAEU, SAARC, SADC, EAC)
	if originBloc != "" && originBloc != "REST" && originBloc == destBloc {
		if entry, ok := sb.ftaIntraBlocs[originBloc]; ok {
			putProperty(props, entry.Key, SchemaFieldDef{
				Type:        "string",
				Label:       entry.Label,
				Placeholder: entry.Placeholder,
				Scope:       "deal_cert",
			})
		}
	}
}

func (sb *SchemaBuilder) lookupFTAPair(origin, originBloc, dest, destBloc string) (ftaEntry, bool) {
	candidates := []ftaPairKey{
		{origin: origin, dest: dest},
		{origin: origin, dest: "*", destBloc: destBloc},
		{originBloc: originBloc, dest: dest},
		{originBloc: originBloc, destBloc: destBloc},
	}
	for _, k := range candidates {
		if entry, ok := sb.ftaExactPairs[k]; ok {
			return entry, true
		}
	}
	return ftaEntry{}, false
}
