package utils

import (
	"strings"
	"unicode"
)

// StandardsTrieNode represents a node in the HS Code Prefix Tree
type StandardsTrieNode struct {
	Children  map[rune]*StandardsTrieNode
	Standards []string
	Category  string
}

// StandardsTrie represents the Prefix Tree structure for deterministic O(k) standards lookup
type StandardsTrie struct {
	Root *StandardsTrieNode
}

var globalStandardsTrie *StandardsTrie

func init() {
	globalStandardsTrie = NewStandardsTrie()
	seedStandardsTrie(globalStandardsTrie)
}

// NewStandardsTrie initializes an empty Standards Trie
func NewStandardsTrie() *StandardsTrie {
	return &StandardsTrie{
		Root: &StandardsTrieNode{
			Children:  make(map[rune]*StandardsTrieNode),
			Standards: []string{"ISO 9001:2015 (Quality Management System)", "ISO/IEC 17050-1:2004 (Supplier's Declaration of Conformity)"},
			Category:  "General Commercial Goods",
		},
	}
}

// cleanHSCode strips whitespace, dots, and non-numeric characters for prefix lookup
func cleanHSCode(hs string) string {
	var sb strings.Builder
	for _, r := range hs {
		if unicode.IsDigit(r) {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// Insert inserts a standardized HS prefix and its associated international standards
func (t *StandardsTrie) Insert(hsPrefix string, category string, standards []string) {
	clean := cleanHSCode(hsPrefix)
	curr := t.Root
	for _, ch := range clean {
		if _, exists := curr.Children[ch]; !exists {
			curr.Children[ch] = &StandardsTrieNode{
				Children: make(map[rune]*StandardsTrieNode),
			}
		}
		curr = curr.Children[ch]
	}
	curr.Category = category
	curr.Standards = standards
}

// Lookup finds the most specific applicable international standards for a given HS code in O(k) time
func (t *StandardsTrie) Lookup(hsCode string) (string, []string) {
	clean := cleanHSCode(hsCode)
	if clean == "" {
		return t.Root.Category, t.Root.Standards
	}

	curr := t.Root
	bestCategory := curr.Category
	bestStandards := curr.Standards

	for _, ch := range clean {
		child, exists := curr.Children[ch]
		if !exists {
			break
		}
		curr = child
		if len(curr.Standards) > 0 {
			bestCategory = curr.Category
			bestStandards = curr.Standards
		}
	}

	return bestCategory, bestStandards
}

// LookupStandards matches the HS code against the global trie
func LookupStandards(hsCode string) (string, []string) {
	return globalStandardsTrie.Lookup(hsCode)
}

func seedStandardsTrie(t *StandardsTrie) {
	// 10 - Cereals
	t.Insert("10", "Agricultural Cereals & Grains", []string{
		"Codex Alimentarius CXS 199-1995 (General Standard for Cereals)",
		"ISO 24333:2009 (Cereals and Cereal Products - Sampling)",
		"ISO 9001:2015 (Quality Management System)",
	})
	// 1006 - Rice
	t.Insert("1006", "Rice Commodities", []string{
		"Codex Alimentarius CXS 198-1995 (Standard for Rice)",
		"ISO 7301:2021 (Rice - Specification)",
		"ISO 24333:2009 (Cereals and Cereal Products - Sampling)",
	})
	// 1001 - Wheat
	t.Insert("1001", "Wheat & Meslin", []string{
		"Codex Alimentarius CXS 199-1995 (Standard for Wheat and Durum Wheat)",
		"ISO 7970:2021 (Wheat - Specification)",
		"ISO 21415-1 (Wheat and Wheat Flour Gluten Content)",
	})
	// 0901 - Coffee
	t.Insert("0901", "Coffee & Derivatives", []string{
		"ISO 9116:2019 (Green Coffee - Guidelines on Methods of Specification)",
		"ISO 4072:1982 (Green Coffee in Bags - Sampling)",
		"Codex Alimentarius General Principles of Food Hygiene (CXC 1-1969)",
	})
	// 0902 - Tea
	t.Insert("0902", "Tea & Herbal Infusions", []string{
		"ISO 3720:2011 (Black Tea - Definition and Basic Requirements)",
		"ISO 11287:2011 (Green Tea - Definition and Basic Requirements)",
		"ISO 1839:1980 (Tea - Sampling)",
	})
	// 1701 - Sugar
	t.Insert("1701", "Cane or Beet Sugar", []string{
		"Codex Alimentarius CXS 212-1999 (Standard for Sugars)",
		"ICUMSA GS2-33 (Determination of the Polarisation of White Sugar)",
		"ISO 22000:2018 (Food Safety Management Systems)",
	})
	// 15 - Animal or Vegetable Fats and Oils
	t.Insert("15", "Edible Fats and Oils", []string{
		"Codex Alimentarius CXS 19-1981 (Standard for Edible Fats and Oils)",
		"Codex Alimentarius CXS 210-1999 (Named Vegetable Oils)",
		"ISO 5555:2001 (Animal and Vegetable Fats and Oils - Sampling)",
	})

	// 84 - Machinery and Mechanical Appliances
	t.Insert("84", "Industrial Machinery & Mechanical Equipment", []string{
		"ISO 12100:2010 (Safety of Machinery - General Principles for Design)",
		"IEC 60204-1:2016 (Safety of Machinery - Electrical Equipment of Machines)",
		"ISO 9001:2015 (Quality Management System)",
	})
	// 8415 - Air Conditioners
	t.Insert("8415", "Air Conditioning Machines", []string{
		"IEC 60335-2-40 (Household and Similar Electrical Appliances - Safety of Heat Pumps and Air Conditioners)",
		"ISO 5149-1:2014 (Refrigerating Systems and Heat Pumps - Safety and Environmental Requirements)",
		"ISO 16358 (Air-cooled Air Conditioners - Testing and Calculating for Seasonal Performance Factors)",
	})
	// 8418 - Refrigerators & Freezers
	t.Insert("8418", "Refrigerators, Freezers & Heat Pumps", []string{
		"IEC 60335-2-24 (Safety of Refrigerating Appliances, Ice-cream Appliances and Ice-makers)",
		"ISO 15502:2005 (Household Refrigerating Appliances - Characteristics and Test Methods)",
		"IEC 62552:2015 (Household Refrigerating Appliances - Characteristics and Test Methods)",
	})
	// 8413 - Pumps for Liquids
	t.Insert("8413", "Pumps for Liquids & Elevators", []string{
		"ISO 9906:2012 (Rotodynamic Pumps - Hydraulic Performance Acceptance Tests)",
		"ISO 5199:2002 (Technical Specifications for Centrifugal Pumps)",
		"IEC 60034-1:2022 (Rotating Electrical Machines - Rating and Performance)",
	})
	// 8471 - Automatic Data Processing Machines (Computers)
	t.Insert("8471", "Information Technology & Computing Equipment", []string{
		"IEC 62368-1:2018 (Audio/Video, Information and Communication Technology Equipment - Safety)",
		"CISPR 32:2015 (Electromagnetic Compatibility of Multimedia Equipment - Emission Requirements)",
		"IEC 61000-3-2 (Electromagnetic Compatibility - Limits for Harmonic Current Emissions)",
	})

	// 85 - Electrical Machinery and Equipment
	t.Insert("85", "Electrical Equipment & Components", []string{
		"IEC 60335-1:2020 (Household and Similar Electrical Appliances - Safety)",
		"IEC 61000-6-3 (Electromagnetic Compatibility - Generic Standards for Residential Environments)",
		"ISO 9001:2015 (Quality Management System)",
	})
	// 8504 - Transformers, Static Converters & Inductors
	t.Insert("8504", "Electrical Transformers, Converters & Power Supplies", []string{
		"IEC 61558-1:2017 (Safety of Transformers, Reactors, Power Supply Units and Combinations)",
		"IEC 62040-1:2017 (Uninterruptible Power Systems - Safety Requirements)",
		"IEEE 1547 (Interconnection and Interoperability of Distributed Energy Resources)",
	})
	// 8516 - Electric Water Heaters & Heating Equipment
	t.Insert("8516", "Electric Water Heaters & Space Heating Apparatus", []string{
		"IEC 60335-2-21 (Safety of Storage Water Heaters)",
		"IEC 60335-1:2020 (Household and Similar Electrical Appliances - Safety)",
		"IEC 62233:2005 (Measurement Methods for Electromagnetic Fields of Household Appliances)",
	})
	// 8517 - Telecommunications Equipment & Smartphones
	t.Insert("8517", "Telecommunications & Networking Equipment", []string{
		"IEC 62368-1:2018 (Information and Communication Technology Equipment - Safety)",
		"ETSI EN 301 489-1 (Electromagnetic Compatibility Standard for Radio Equipment)",
		"IEEE 802.11 / 802.3 (Telecommunications and Information Exchange Standards)",
	})

	// 8708 - Parts and Accessories of Motor Vehicles
	t.Insert("8708", "Automotive Parts & Assemblies", []string{
		"IATF 16949:2016 (Automotive Quality Management System Standard)",
		"ISO 26262 (Road Vehicles - Functional Safety)",
		"UN ECE Regulation 10 (Electromagnetic Compatibility of Road Vehicles)",
	})

	// 3004 - Medicaments (Pharmaceuticals)
	t.Insert("3004", "Pharmaceutical Products & Medicaments", []string{
		"WHO Good Manufacturing Practices (GMP) for Pharmaceutical Products",
		"ICH Q10 (Pharmaceutical Quality System)",
		"ISO 13485:2016 (Medical Devices - Quality Management Systems)",
	})

	// 39 - Plastics and Articles Thereof
	t.Insert("39", "Plastics and Polymer Products", []string{
		"ISO 1043 (Plastics - Symbols and Abbreviated Terms)",
		"ASTM D1238 (Standard Test Method for Melt Flow Rates of Thermoplastics)",
		"FDA 21 CFR 177 (Indirect Food Additives: Polymers)",
	})

	// 61 & 62 - Articles of Apparel and Clothing
	t.Insert("61", "Knitted or Crocheted Apparel", []string{
		"OEKO-TEX Standard 100 (Harmful Substances Testing for Textiles)",
		"ISO 13688:2013 (Protective Clothing - General Requirements)",
		"ASTM D5489 (Standard Guide for Care Symbols for Care Instructions on Textile Products)",
	})
	t.Insert("62", "Woven Apparel and Clothing", []string{
		"OEKO-TEX Standard 100 (Harmful Substances Testing for Textiles)",
		"ISO 13688:2013 (Protective Clothing - General Requirements)",
		"ASTM D5489 (Standard Guide for Care Symbols for Care Instructions on Textile Products)",
	})

	// 72 & 73 - Iron and Steel & Articles Thereof
	t.Insert("72", "Iron and Steel Commodities", []string{
		"ISO 630 (Structural Steels - Plates, Wide Flats, Bars, Sections and Profiles)",
		"ASTM A36 / A36M (Standard Specification for Carbon Structural Steel)",
		"EN 10025 (Hot Rolled Products of Structural Steels)",
	})
	t.Insert("73", "Articles of Iron or Steel", []string{
		"ISO 3183:2019 (Petroleum and Natural Gas Industries - Steel Pipe for Pipeline Transportation)",
		"ASTM A53 / A53M (Standard Specification for Pipe, Steel, Black and Hot-Dipped)",
		"EN 10210 (Hot Finished Structural Hollow Sections of Non-alloy and Fine Grain Steels)",
	})
}
