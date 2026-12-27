package compliance

import "strings"

// TrieNode represents a prefix node in the hierarchical HS code tree.
type TrieNode struct {
	children map[byte]*TrieNode
	rules    []DocumentRequirement
}

// CommodityTrie provides O(K) prefix matching with hierarchical rule inheritance (K <= 10 digits).
type CommodityTrie struct {
	root *TrieNode
}

// NewCommodityTrie initializes and seeds the trie with WCO HS Chapters 01–97 & targeted subheadings.
func NewCommodityTrie() *CommodityTrie {
	t := &CommodityTrie{root: &TrieNode{children: make(map[byte]*TrieNode)}}
	t.seedStandardRules()
	return t
}

// Insert adds compliance requirements for an exact HS code prefix.
func (t *CommodityTrie) Insert(prefix string, docs []DocumentRequirement) {
	curr := t.root
	for i := 0; i < len(prefix); i++ {
		ch := prefix[i]
		if _, exists := curr.children[ch]; !exists {
			curr.children[ch] = &TrieNode{children: make(map[byte]*TrieNode)}
		}
		curr = curr.children[ch]
	}
	curr.rules = append(curr.rules, docs...)
}

// Search traverses the trie collecting inherited rules in O(K) time where K <= 10.
func (t *CommodityTrie) Search(cleanHs string) []DocumentRequirement {
	var inherited []DocumentRequirement
	curr := t.root

	for i := 0; i < len(cleanHs); i++ {
		ch := cleanHs[i]
		next, exists := curr.children[ch]
		if !exists {
			break
		}
		curr = next
		if len(curr.rules) > 0 {
			inherited = append(inherited, curr.rules...)
		}
	}
	return inherited
}

// CommodityResolver implements VectorResolver for Commodity & Destination ESG Mandates.
type CommodityResolver struct {
	trie *CommodityTrie
}

func NewCommodityResolver() *CommodityResolver {
	return &CommodityResolver{
		trie: NewCommodityTrie(),
	}
}

func (r *CommodityResolver) Resolve(ctx *EvaluationContext) []DocumentRequirement {
	if ctx.CleanHs == "" {
		return nil
	}

	docs := r.trie.Search(ctx.CleanHs)

	// Small non-commercial samples (< $100) waive heavy bulk quarantine barriers automatically unless biohazard.
	if ctx.IsSample && ctx.DealValueUSD > 0 && ctx.DealValueUSD < 100 {
		for i := range docs {
			if docs[i].SlotKey == "fumigation_cert" || docs[i].SlotKey == "inspection_cert" {
				docs[i].IsMandatory = false
			}
		}
	}

	dest := strings.ToUpper(strings.TrimSpace(ctx.DestinationCountry))
	profile, hasProfile := LookupCountry(dest)
	isEU := dest == "EU" || (hasProfile && profile.Bloc == "EU27")

	if len(ctx.CleanHs) >= 2 {
		ch := ctx.CleanHs[:2]

		// EU CBAM Mandate: Iron/Steel/Aluminium (72-83) + Inorganic Chemicals/Fertilizers (28, 31)
		if isEU && ((ch >= "72" && ch <= "83") || ch == "28" || ch == "31") {
			docs = append(docs, DocumentRequirement{
				SlotKey:       "eu_cbam_report",
				Name:          "EU CBAM Carbon Emissions Report",
				Phase:         3,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "EU Regulation 2023/956 (CBAM)",
				Description:   "Accredited direct and indirect greenhouse gas emissions report for EU customs entry",
				RiskIfOmitted: "Container hold and carbon penalty tariffs at EU port of entry",
			})
		}

		// EU EUDR Deforestation Mandate: Coffee (0901), Soybeans (1201), Palm Oil (1511), Cocoa (18), Rubber (40), Wood (44)
		h4 := ""
		if len(ctx.CleanHs) >= 4 {
			h4 = ctx.CleanHs[:4]
		}
		if isEU && (h4 == "0901" || h4 == "1201" || h4 == "1511" || ch == "18" || ch == "40" || ch == "44") {
			docs = append(docs, DocumentRequirement{
				SlotKey:       "eudr_due_diligence",
				Name:          "EUDR Deforestation Polygon Due Diligence (DDS)",
				Phase:         3,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "EU Deforestation Regulation (EUDR 2023/1115)",
				Description:   "Due Diligence Statement with GPS polygons proving zero deforestation post Dec 31, 2020",
				RiskIfOmitted: "Cargo seizure and commercial bans in the European Union",
			})
		}

		// Australia Strict Biosecurity (DAFF): Chapters 06–14 + 44
		if dest == "AU" && ((ch >= "06" && ch <= "14") || ch == "44") {
			docs = append(docs, DocumentRequirement{
				SlotKey:       "daff_biosecurity_permit",
				Name:          "Australian DAFF Import Permit & BICON Assessment",
				Phase:         3,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "Biosecurity Act 2015 (Australia)",
				Description:   "Pre-arrival biosecurity clearance for agricultural/biological imports into Australia",
				RiskIfOmitted: "Vessel redirection or mandatory offshore re-export at shipper's expense",
			})
		}

		// GCC & ASEAN Halal Mandate (Slaughtered meat 02, dairy/eggs/honey 04, edible oils/foods 15-16/19-21 — NOT live animals 01xx or seafood 03)
		if RequiresHalalCompliance(ctx.CleanHs, dest) {
			docs = append(docs, DocumentRequirement{
				SlotKey:       "halal_cert",
				Name:          "Halal Slaughter & Compliance Certificate",
				Phase:         3,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "GSO 2055-1 / SMIIC 1 / JAKIM / BPJPH Standard",
				Description:   "Accredited Halal certification verifying compliant sourcing and zero cross-contamination",
				RiskIfOmitted: "Port detention, import denial, and mandatory destruction/re-export",
			})
		}
	}

	return docs
}

// RequiresHalalCompliance reports whether GCC/ASEAN Halal certification applies to a commodity-destination pair.
// Live animals (HS Chapter 01: horses, cattle, swine, sheep/goats, poultry) are un-slaughtered and require veterinary
// health certificates and import permits rather than a Halal slaughter certificate; seafood (Chapter 03) is likewise excluded.
func RequiresHalalCompliance(cleanHs, dest string) bool {
	if len(cleanHs) < 2 {
		return false
	}
	normDest := strings.ToUpper(strings.TrimSpace(dest))
	profile, hasProfile := LookupCountry(normDest)
	isHalalDest := (hasProfile && profile.Bloc == "GCC") || normDest == "MY" || normDest == "ID" || normDest == "BN"
	if !isHalalDest {
		return false
	}
	ch := cleanHs[:2]
	return ch == "02" || ch == "04" || ch == "15" || ch == "16" || ch == "19" || ch == "20" || ch == "21"
}
