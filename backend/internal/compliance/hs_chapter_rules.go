package compliance

// seedStandardRules populates the Prefix Radix Trie across HS Chapters 01–97.
// Broad 2-digit chapter rules are used strictly where statutory universally;
// targeted 4/6-digit prefixes prevent false-positive blockers on unrelated goods.
func (t *CommodityTrie) seedStandardRules() {
	// ── Chapters 01–05: Live Animals, Meat, Fish, Dairy ─────────────────
	animalDocs := []DocumentRequirement{
		{
			SlotKey:       "health_cert",
			Name:          "Veterinary & Animal Health Certificate",
			Phase:         3,
			SourceType:    "upload",
			IsMandatory:   true,
			Statute:       "WOAH / Codex Alimentarius SPS Standards",
			Description:   "Official government veterinary certificate confirming animal health, inspection, and quarantine clearance",
			RiskIfOmitted: "Immediate port quarantine and cargo rejection under sanitary & phytosanitary (SPS) law",
		},
	}
	for _, ch := range []string{"01", "02", "03", "04", "05"} {
		t.Insert(ch, animalDocs)
	}

	// ── Chapters 06–14: Plant Products, Grains, Rice, Spices, Oilseeds ──
	agriDocs := []DocumentRequirement{
		{
			SlotKey:       "phytosanitary",
			Name:          "Phytosanitary Certificate / ePhyto",
			Phase:         3,
			SourceType:    "upload",
			IsMandatory:   true,
			Statute:       "IPPC International Plant Protection Convention",
			Description:   "Official plant health certificate issued by national plant protection organization",
			RiskIfOmitted: "Port detention, cargo destruction order, and port demurrage",
		},
		{
			SlotKey:       "fumigation_cert",
			Name:          "Fumigation / Pest Control Certificate",
			Phase:         3,
			SourceType:    "upload",
			IsMandatory:   true,
			Statute:       "ISPM 15 / NSPM 12 Standard",
			Description:   "Accredited pest treatment proof (e.g. Methyl Bromide / Phosphine) for agricultural cargo",
			RiskIfOmitted: "Container denied discharge at destination port; mandatory quarantine re-treatment",
		},
		{
			SlotKey:       "inspection_cert",
			Name:          "Pre-Shipment Quality & Weight Inspection Certificate",
			Phase:         3,
			SourceType:    "upload",
			IsMandatory:   false,
			Statute:       "WCO / GAFTA / FOSFA International Inspection Rules",
			Description:   "Independent surveyor certificate (SGS / Bureau Veritas) verifying grade and moisture",
			RiskIfOmitted: "Buyer quality claim disputes upon arrival",
		},
	}
	for _, ch := range []string{"06", "07", "08", "09", "10", "11", "12", "13", "14"} {
		t.Insert(ch, agriDocs)
	}

	// ── Chapters 15–24: Processed Food, Oils, Sugar, Beverages ──────────
	foodDocs := []DocumentRequirement{
		{
			SlotKey:       "health_cert",
			Name:          "Food Safety / Sanitary Health Certificate",
			Phase:         3,
			SourceType:    "upload",
			IsMandatory:   false, // Mandatory only when specific importer/destination requires via Country/NTM DB
			Statute:       "FAO/WHO Codex Alimentarius",
			Description:   "Sanitary clearance confirming processed food/beverage complies with destination food safety law",
			RiskIfOmitted: "Customs sampling hold by destination food safety agency",
		},
		{
			SlotKey:       "coa",
			Name:          "Certificate of Analysis (Food Grade / Batch Test)",
			Phase:         3,
			SourceType:    "upload",
			IsMandatory:   false,
			Statute:       "ISO/IEC 17025 Food Laboratory Testing",
			Description:   "Accredited batch quality/microbiological test report for processed food & edible oils",
			RiskIfOmitted: "Delays during destination port lab inspection",
		},
	}
	for _, ch := range []string{"15", "16", "17", "18", "19", "20", "21", "22"} {
		t.Insert(ch, foodDocs)
	}

	// ── Chapters 28–38: Chemicals & Allied Industries ───────────────────
	chemDocs := []DocumentRequirement{
		{
			SlotKey:       "msds",
			Name:          "MSDS / SDS (16-Section GHS Standard)",
			Phase:         6,
			SourceType:    "upload",
			IsMandatory:   true,
			Statute:       "UN GHS Purple Book / OSHA / REACH",
			Description:   "Safety Data Sheet detailing chemical composition, hazards, handling, and firefighting protocols",
			RiskIfOmitted: "Carrier refusal to load cargo; port hazardous materials hold",
		},
		{
			SlotKey:       "coa",
			Name:          "Certificate of Analysis (CoA)",
			Phase:         3,
			SourceType:    "upload",
			IsMandatory:   true,
			Statute:       "ISO/IEC 17025 Accredited Laboratory Standard",
			Description:   "Batch testing laboratory certificate confirming chemical purity, grade, and physical assay",
			RiskIfOmitted: "Customs sampling delay and bank documentary rejection",
		},
	}
	for _, ch := range []string{"28", "29", "30", "31", "32", "33", "34", "35", "36", "37", "38"} {
		t.Insert(ch, chemDocs)
	}

	// ── Targeted 4-Digit Precision: Pharmaceuticals (3002, 3003, 3004) ──
	pharmaDocs := []DocumentRequirement{
		{
			SlotKey:       "gmp_certificate",
			Name:          "Good Manufacturing Practice (GMP) Certificate",
			Phase:         3,
			SourceType:    "upload",
			IsMandatory:   true,
			Statute:       "WHO / PIC/S GMP Guidelines",
			Description:   "Regulatory proof of pharmaceutical manufacturing quality control",
			RiskIfOmitted: "Immediate confiscation by destination drug authority (e.g. FDA / EMA / CDSCO)",
		},
	}
	for _, prefix := range []string{"3002", "3003", "3004"} {
		t.Insert(prefix, pharmaDocs)
	}

	// ── Targeted 4-Digit Precision: Cosmetics & Toiletries (3303–3307) ──
	cosmeticDocs := []DocumentRequirement{
		{
			SlotKey:       "certificate_of_conformity",
			Name:          "Cosmetic Safety & Conformity Declaration",
			Phase:         6,
			SourceType:    "generated",
			DocType:       "CertificateOfConformity",
			IsMandatory:   false,
			Statute:       "ISO 22716 Cosmetic GMP / EU Reg 1223/2009",
			Description:   "Manufacturer conformity declaration affirming cosmetic formulation safety compliance",
			RiskIfOmitted: "Destination market surveillance hold",
		},
	}
	for _, prefix := range []string{"3303", "3304", "3305", "3307"} {
		t.Insert(prefix, cosmeticDocs)
	}

	// ── Chapters 44–49: Timber, Wood Products ───────────────────────────
	t.Insert("44", []DocumentRequirement{
		{
			SlotKey:       "phytosanitary",
			Name:          "Timber Phytosanitary / Plant Quarantine Certificate",
			Phase:         3,
			SourceType:    "upload",
			IsMandatory:   true,
			Statute:       "IPPC ISPM 15 / National Forestry Quarantine",
			Description:   "Official quarantine verification confirming raw wood/lumber is free of bark pests",
			RiskIfOmitted: "Quarantine detention or compulsory port fumigation",
		},
	})

	// ── Chapters 72–83: Iron, Steel & Base Metals ───────────────────────
	metalDocs := []DocumentRequirement{
		{
			SlotKey:       "mill_test_cert",
			Name:          "Mill Test Certificate (MTC)",
			Phase:         3,
			SourceType:    "upload",
			IsMandatory:   true,
			Statute:       "EN 10204 3.1 Metallurgical Standard",
			Description:   "Manufacturer certified physical, chemical, and mechanical yield test breakdown",
			RiskIfOmitted: "Buyer rejection of steel coils/billets and failure of banking documentary audit",
		},
	}
	for _, ch := range []string{"72", "73", "74", "75", "76", "78", "79", "80", "81", "82", "83"} {
		t.Insert(ch, metalDocs)
	}

	// ── Targeted 4-Digit Precision: Telecom / Radio / Wireless (8517, 8525, 8526) ──
	telecomDocs := []DocumentRequirement{
		{
			SlotKey:       "certificate_of_conformity",
			Name:          "Equipment EMC / RF Conformity Declaration",
			Phase:         6,
			SourceType:    "generated",
			DocType:       "CertificateOfConformity",
			IsMandatory:   false,
			Statute:       "ISO/IEC 17050-1 / CE RED / FCC Part 15",
			Description:   "Conformity declaration supporting radio/telecom type approval clearance",
			RiskIfOmitted: "Customs hold pending telecom regulator clearance",
		},
	}
	for _, prefix := range []string{"8517", "8525", "8526"} {
		t.Insert(prefix, telecomDocs)
	}

	// ── Targeted 6-Digit Precision: Lithium-ion Batteries (850760) ──────
	t.Insert("850760", []DocumentRequirement{
		{
			SlotKey:       "un383_test_summary",
			Name:          "UN 38.3 Lithium Battery Test Summary",
			Phase:         3,
			SourceType:    "upload",
			IsMandatory:   true,
			Statute:       "UN Manual of Tests and Criteria Part III (38.3)",
			Description:   "Mandatory safety summary confirming thermal, vibration, shock, and short circuit testing",
			RiskIfOmitted: "Grounding of shipment; carrier legally barred from loading",
		},
		{
			SlotKey:       "msds",
			Name:          "Material Safety Data Sheet (SDS / 16-Section GHS)",
			Phase:         6,
			SourceType:    "upload",
			IsMandatory:   true,
			Statute:       "UN GHS / OSHA 29 CFR / EU REACH",
			Description:   "16-section chemical safety sheet detailing battery composition and emergency response",
			RiskIfOmitted: "Port terminal or airline booking refusal",
		},
		{
			SlotKey:       "dangerous_goods_declaration",
			Name:          "Dangerous Goods Declaration",
			Phase:         6,
			SourceType:    "generated",
			DocType:       "DangerousGoodsDeclaration",
			IsMandatory:   true,
			Statute:       "IMDG Code / IATA DGR Class 9",
			Description:   "Certified shipper's declaration for lithium battery dangerous goods transport",
			RiskIfOmitted: "Carrier booking cancellation and safety violation fines",
		},
	})

	// ── Targeted 4-Digit Precision: Vehicles (8701–8705) ────────────────
	for _, prefix := range []string{"8701", "8702", "8703", "8704", "8705"} {
		t.Insert(prefix, []DocumentRequirement{
			{
				SlotKey:       "inspection_cert",
				Name:          "Pre-Shipment Vehicle Roadworthiness & Odometer Inspection",
				Phase:         3,
				SourceType:    "upload",
				IsMandatory:   false,
				Statute:       "Destination Vehicle Homologation / JEVIC / QISJ",
				Description:   "Independent roadworthiness and radiation/odometer certificate for vehicle imports",
				RiskIfOmitted: "Port entry refusal in regulated vehicle import markets",
			},
		})
	}

	// ── Targeted 4-Digit Precision: Medical Devices (9018–9022) ─────────
	medicalDocs := []DocumentRequirement{
		{
			SlotKey:       "certificate_of_conformity",
			Name:          "Medical Device Conformity & Quality Declaration (ISO 13485)",
			Phase:         6,
			SourceType:    "generated",
			DocType:       "CertificateOfConformity",
			IsMandatory:   false,
			Statute:       "ISO 13485 / EU MDR / FDA 21 CFR",
			Description:   "Conformity declaration referencing medical device registration and ISO 13485 quality system",
			RiskIfOmitted: "Quarantine hold by destination Ministry of Health",
		},
	}
	for _, prefix := range []string{"9018", "9019", "9021", "9022"} {
		t.Insert(prefix, medicalDocs)
	}
}
