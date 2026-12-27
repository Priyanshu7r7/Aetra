package compliance

import (
	"fmt"
	"strings"
)

// JurisdictionResolver evaluates Vector 2: 195-country Origin Export Customs + Destination Import & Trade Bloc rules.
type JurisdictionResolver struct {
	destinationRules map[string][]DocumentRequirement
}

// NewJurisdictionResolver initializes O(1) jurisdiction rules over the 195-country master registry.
func NewJurisdictionResolver() *JurisdictionResolver {
	r := &JurisdictionResolver{
		destinationRules: make(map[string][]DocumentRequirement, 32),
	}
	r.seedDestinations()
	return r
}

func (r *JurisdictionResolver) Resolve(ctx *EvaluationContext) []DocumentRequirement {
	var docs []DocumentRequirement

	// 1. Dispatch Country Export Declaration (Strictly 1 Export Declaration slot per physical exit border)
	dispatch := strings.ToUpper(strings.TrimSpace(ctx.EffectiveDispatchCountry()))
	if dispatch != "" {
		docs = append(docs, r.resolveOrigin(dispatch, ctx)...)
	}

	// 1b. Origin-Country Preferential / REX Certification (tied to manufacturing Origin, not transit port)
	origin := strings.ToUpper(strings.TrimSpace(ctx.OriginCountry))
	if origin != "" {
		if originProf, ok := LookupCountry(origin); ok && originProf.Bloc == "EU27" {
			docs = append(docs, DocumentRequirement{
				SlotKey:       "rex_statement",
				Name:          "REX Statement on Origin",
				Phase:         6,
				SourceType:    "generated",
				DocType:       "RexStatement",
				IsMandatory:   false,
				Statute:       "EU Registered Exporter System (REX)",
				Description:   "Origin self-certification statement supporting preferential FTA tariff claims",
				RiskIfOmitted: "Buyer denied preferential tariff treatment under EU FTAs",
			})
		}
	}

	// 2. Destination Country & Regional Trade Bloc Rules
	dest := strings.ToUpper(strings.TrimSpace(ctx.DestinationCountry))
	if dest != "" {
		docs = append(docs, r.resolveDestination(dest, ctx)...)
	}

	return docs
}

func (r *JurisdictionResolver) resolveOrigin(dispatch string, ctx *EvaluationContext) []DocumentRequirement {
	var docs []DocumentRequirement
	profile, hasProfile := LookupCountry(dispatch)
	manufacturingOrigin := strings.ToUpper(strings.TrimSpace(ctx.OriginCountry))
	if manufacturingOrigin == "" {
		manufacturingOrigin = dispatch
	}

	// India (IN) Special Dispatch Requirements
	if dispatch == "IN" {
		inDocs := []DocumentRequirement{
			{
				SlotKey:       "shipping_bill_data_sheet",
				Name:          "Shipping Bill Data Sheet (ICEGATE CHA Instructions)",
				Phase:         4,
				SourceType:    "generated",
				DocType:       "ShippingBillDataSheet",
				IsMandatory:   false,
				Statute:       "Customs Act 1962 Section 50 / ICEGATE Electronic Filing",
				Description:   "Data preparation schedule for licensed CHA to file the Shipping Bill on ICEGATE",
				RiskIfOmitted: "CHA misfiling on ICEGATE causing customs query and terminal delays",
			},
			{
				SlotKey:       "shipping_bill",
				Name:          "ICEGATE Shipping Bill (Let Export Order)",
				Phase:         4,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "Customs Act 1962 (Section 50/51 LEO)",
				Description:   "Indian Customs electronic export declaration granting clearance for departure",
				RiskIfOmitted: "Container cannot enter port terminal; shipping line barred from loading",
			},
			{
				SlotKey:       "eway_bill",
				Name:          "e-Way Bill (Domestic Port Transit)",
				Phase:         4,
				SourceType:    "upload",
				IsMandatory:   false,
				Statute:       "CGST Rule 138",
				Description:   "Electronic transit permit for domestic container movement to loading seaport",
				RiskIfOmitted: "Vehicle impoundment at domestic state checkpoints",
			},
			{
				SlotKey:       "gst_tax_invoice",
				Name:          "GST Export Tax Invoice (LUT Zero-Rated)",
				Phase:         6,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "IGST Act 2017 Section 16",
				Description:   "Export tax invoice citing Letter of Undertaking for zero-rated IGST compliance",
				RiskIfOmitted: "Denial of zero-rated GST status and audit penalties",
			},
			{
				SlotKey:       "ebrc",
				Name:          "eBRC / EDPMS Forex Realization",
				Phase:         7,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "DGFT / RBI EDPMS",
				Description:   "Electronic Bank Realization Certificate confirming inward foreign exchange realization",
				RiskIfOmitted: "Exporter caution-listing by Reserve Bank of India",
			},
		}
		// RoDTEP strictly requires BOTH Indian customs dispatch AND Indian manufacturing origin.
		if manufacturingOrigin == "IN" {
			inDocs = append(inDocs, DocumentRequirement{
				SlotKey:       "rodtep_claim_sheet",
				Name:          "RoDTEP / Drawback Incentive Claim Sheet",
				Phase:         7,
				SourceType:    "generated",
				DocType:       "RodtepClaimSheet",
				IsMandatory:   false,
				Statute:       "FTP Remission Scheme",
				Description:   "Government export remission duty drawback computation schedule",
				RiskIfOmitted: "Forfeiture of export duty remission incentives",
			})
		}
		return inDocs
	}

	// United States (US) Dispatch — 15 CFR Part 30 threshold ($2,500 USD)
	if dispatch == "US" {
		aesRequired := ctx.DealValueUSD == 0 || ctx.DealValueUSD > 2500.0
		if ctx.IsSample && ctx.DealValueUSD > 0 && ctx.DealValueUSD <= 2500.0 {
			aesRequired = false
		}
		docs = append(docs,
			DocumentRequirement{
				SlotKey:       "sli",
				Name:          "Shipper's Letter of Instruction (SLI)",
				Phase:         3,
				SourceType:    "generated",
				DocType:       "SLI",
				IsMandatory:   true,
				Statute:       "NCBFAA US Forwarding Standard",
				Description:   "Formal authorization empowering freight forwarder to file export declarations",
				RiskIfOmitted: "Freight forwarder cannot submit AES export filing",
			},
		)
		if aesRequired {
			docs = append(docs, DocumentRequirement{
				SlotKey:       "aes_itn",
				Name:          "AES Direct ITN Confirmation Proof",
				Phase:         4,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "15 CFR Part 30 (Foreign Trade Regulations)",
				Description:   "US Census Bureau / CBP Internal Transaction Number proof for shipments > $2,500",
				RiskIfOmitted: "Civil penalties under Title 13 U.S.C.; carrier loading ban",
			})
		}
		return docs
	}

	// China (CN) Dispatch
	if dispatch == "CN" {
		return []DocumentRequirement{
			{
				SlotKey:       "china_customs_declaration",
				Name:          "China Customs Export Declaration",
				Phase:         4,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "GACC Single Window Decree",
				Description:   "China E-Port Single Window official electronic customs release permit",
				RiskIfOmitted: "Customs detention and immediate port gate lock",
			},
			{
				SlotKey:       "vat_export_rebate_invoice",
				Name:          "VAT Export Rebate Dedicated Invoice",
				Phase:         6,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "STA Export Tax Refund Rule",
				Description:   "Special VAT rebate invoice required to claim export VAT refund",
				RiskIfOmitted: "Loss of export VAT tax refund",
			},
		}
	}

	// UAE (AE) Dispatch
	if dispatch == "AE" {
		return []DocumentRequirement{
			{
				SlotKey:       "mirsal_export_bill",
				Name:          "Dubai Trade Mirsal II Export Bill",
				Phase:         4,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "Dubai Customs Clearance Regulation",
				Description:   "Electronic customs declaration issued via Mirsal II system",
				RiskIfOmitted: "Terminal gate rejection at UAE ports",
			},
			{
				SlotKey:       "customs_exit_certificate",
				Name:          "Federal Tax Authority Customs Exit Certificate",
				Phase:         4,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "UAE VAT Law (Cabinet Decision No. 52/2017)",
				Description:   "Proof of cargo exit required to substantiate 0% export VAT rate",
				RiskIfOmitted: "5% standard VAT assessment penalty",
			},
		}
	}

	// EU27 Dispatch (Export Accompanying Document)
	if hasProfile && profile.Bloc == "EU27" {
		return []DocumentRequirement{
			{
				SlotKey:       "ead_mrn",
				Name:          "Export Accompanying Document (EAD / MRN)",
				Phase:         4,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "EU Union Customs Code (UCC) Article 226",
				Description:   "Movement Reference Number electronic release from national ATLAS / DELTA system",
				RiskIfOmitted: "Container denied exit at EU external border",
			},
		}
	}

	// All other named or remaining ISO-3166 origins get strictly ONE localized customs export declaration slot
	if hasProfile && profile.OriginSlot != "" {
		return []DocumentRequirement{
			{
				SlotKey:       profile.OriginSlot,
				Name:          profile.OriginDocName,
				Phase:         4,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       profile.OriginStatute,
				Description:   fmt.Sprintf("Official electronic export customs declaration for %s", profile.Name),
				RiskIfOmitted: "Vessel cannot be loaded; national customs border gate rejection",
			},
		}
	}

	countryLabel := dispatch
	if hasProfile {
		countryLabel = profile.Name
	}
	return []DocumentRequirement{
		{
			SlotKey:       "customs_export_bill",
			Name:          fmt.Sprintf("National Customs Export Declaration (%s)", countryLabel),
			Phase:         4,
			SourceType:    "upload",
			IsMandatory:   true,
			Statute:       "WCO Revised Kyoto Convention (RKC) / ASYCUDA Standard",
			Description:   fmt.Sprintf("Official export customs clearance / Single Administrative Document for %s", countryLabel),
			RiskIfOmitted: "Vessel cannot be loaded; customs border gate rejection",
		},
	}
}

func (r *JurisdictionResolver) resolveDestination(dest string, ctx *EvaluationContext) []DocumentRequirement {
	var docs []DocumentRequirement
	profile, hasProfile := LookupCountry(dest)

	isAir := strings.Contains(strings.ToLower(ctx.TransportMode), "air")
	isOcean := !isAir && !strings.Contains(strings.ToLower(ctx.TransportMode), "road") && !strings.Contains(strings.ToLower(ctx.TransportMode), "rail") && !strings.Contains(strings.ToLower(ctx.TransportMode), "truck")

	// Direct destination rules
	if destDocs, ok := r.destinationRules[dest]; ok {
		for _, d := range destDocs {
			// US CBP ISF 10+2 applies STRICTLY to Ocean cargo arriving at US ports (not Air freight)
			if d.SlotKey == "isf_10_2" && !isOcean {
				continue
			}
			// ABF Reg 4C Non-Asbestos applies strictly to manufactured/mineral/industrial cargo (HS 25-97), not agricultural crops/foods (HS 01-24)
			if d.SlotKey == "non_asbestos_declaration" && len(ctx.CleanHs) >= 2 && ctx.CleanHs[:2] <= "24" {
				d.IsMandatory = false
				d.Tier = "optional"
			}
			// If Wood Packaging explicitly marked false (e.g. plastic pallets), keep packing declaration required for AU/NZ (to declare exemption)
			if d.SlotKey == "wood_packaging_declaration" && ctx.HasWoodPackaging != nil && !*ctx.HasWoodPackaging {
				d.Name = d.Name + " (Non-Wood Exemption)"
			}
			docs = append(docs, d)
		}
	}

	// Regional Trade Bloc Inheritance (EU27 & East Africa PVoC)
	if hasProfile {
		switch profile.Bloc {
		case "EU27":
			if dest != "EU" {
				if euDocs, ok := r.destinationRules["EU"]; ok {
					docs = append(docs, euDocs...)
				}
			}
		case "EAC_PVOC":
			// Kenya (KE), Tanzania (TZ), Uganda (UG), Rwanda (RW), Burundi (BI) require Pre-Export Verification of Conformity (PVoC)
			docs = append(docs, DocumentRequirement{
				SlotKey:       "inspection_cert",
				Name:          fmt.Sprintf("%s PVoC Conformity & Inspection Certificate", profile.Name),
				Phase:         3,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "EAC Pre-Export Verification of Conformity (KEBS / TBS / UNBS)",
				Description:   "Pre-export verification certificate (SGS / Intertek / BV) confirming national product standards compliance prior to shipping",
				RiskIfOmitted: "15% destination customs penalty surcharge and mandatory port quarantine re-inspection",
			})
		}
	}

	return docs
}

func (r *JurisdictionResolver) seedDestinations() {
	r.destinationRules["SA"] = []DocumentRequirement{
		{
			SlotKey:       "saber_coc",
			Name:          "SABER / SASO Certificate of Conformity",
			Phase:         3,
			SourceType:    "upload",
			IsMandatory:   true,
			Statute:       "Saudi Standards, Metrology and Quality Organization (SASO)",
			Description:   "Product & Shipment Conformity Certificates registered on Saudi SABER electronic portal",
			RiskIfOmitted: "Customs confiscation and import clearance refusal at Saudi ports",
		},
	}

	r.destinationRules["EG"] = []DocumentRequirement{
		{
			SlotKey:       "nafeza_acid",
			Name:          "Egypt NAFEZA ACID 19-Digit Pre-Entry",
			Phase:         3,
			SourceType:    "upload",
			IsMandatory:   true,
			Statute:       "Egyptian Customs Decree 38/2021 (CargoX ACI)",
			Description:   "19-digit Advance Cargo Information number verified 48 hours prior to vessel loading",
			RiskIfOmitted: "Vessel legally barred from berthing; container returned at shipper's expense",
		},
	}

	r.destinationRules["US"] = []DocumentRequirement{
		{
			SlotKey:       "isf_10_2",
			Name:          "US CBP ISF 10+2 Ocean Security Filing",
			Phase:         4,
			SourceType:    "upload",
			IsMandatory:   true,
			Statute:       "19 CFR Part 149 (SAFE Port Act)",
			Description:   "Importer Security Filing electronically lodged 24 hours prior to ocean vessel loading",
			RiskIfOmitted: "$5,000 fine per late filing; intensive cargo hold at US port",
		},
	}

	r.destinationRules["AU"] = []DocumentRequirement{
		{
			SlotKey:       "wood_packaging_declaration",
			Name:          "DAFF Biosecurity Packing Declaration",
			Phase:         6,
			SourceType:    "generated",
			DocType:       "WoodPackagingDeclaration",
			IsMandatory:   true,
			Statute:       "Australian Biosecurity Act 2015 / DAFF BICON",
			Description:   "Mandatory packing declaration certifying ISPM-15 timber compliance or non-wood exemption",
			RiskIfOmitted: "Container quarantine hold at Australian ports or mandatory re-export",
		},
		{
			SlotKey:       "non_asbestos_declaration",
			Name:          "Non-Asbestos Declaration (ABF Reg 4C)",
			Phase:         6,
			SourceType:    "generated",
			DocType:       "NonAsbestosDeclaration",
			IsMandatory:   true,
			Statute:       "Customs (Prohibited Imports) Regulations 1956 — Reg 4C",
			Description:   "Mandatory statutory declaration certifying 0.00% asbestos content for Australian border clearance",
			RiskIfOmitted: "Immediate Australian Border Force detention and mandatory laboratory testing fees",
		},
	}

	r.destinationRules["NZ"] = []DocumentRequirement{
		{
			SlotKey:       "wood_packaging_declaration",
			Name:          "MPI Quarantine Packing Declaration",
			Phase:         6,
			SourceType:    "generated",
			DocType:       "WoodPackagingDeclaration",
			IsMandatory:   true,
			Statute:       "New Zealand Biosecurity Act 1993 / MPI IHS",
			Description:   "Mandatory quarantine packing declaration certifying ISPM-15 or non-wood packaging",
			RiskIfOmitted: "Container held at Auckland/Tauranga with biosecurity inspection fees",
		},
		{
			SlotKey:       "non_asbestos_declaration",
			Name:          "Non-Asbestos Declaration",
			Phase:         6,
			SourceType:    "generated",
			DocType:       "NonAsbestosDeclaration",
			IsMandatory:   false,
			Statute:       "NZ EPA / Customs Import Prohibition",
			Description:   "Recommended asbestos-free statutory warranty for New Zealand customs clearance",
			RiskIfOmitted: "Customs risk profiling inspection hold",
		},
	}

	r.destinationRules["NG"] = []DocumentRequirement{
		{
			SlotKey:       "nigeria_form_m",
			Name:          "Central Bank of Nigeria Form M & SONCAP",
			Phase:         2,
			SourceType:    "upload",
			IsMandatory:   true,
			Statute:       "Central Bank of Nigeria Foreign Exchange Manual",
			Description:   "Mandatory import form registered via Nigeria Single Window with SONCAP",
			RiskIfOmitted: "Cargo refused entry; bank blocked from remitting foreign exchange",
		},
	}

	r.destinationRules["AE"] = []DocumentRequirement{
		{
			SlotKey:       "uae_import_permit",
			Name:          "UAE MOCCAE / Customs Import Permit",
			Phase:         3,
			SourceType:    "upload",
			IsMandatory:   true,
			Statute:       "UAE MOCCAE / Dubai Customs Regulation",
			Description:   "Advance import clearance permit registered via Dubai Trade or Ministry window",
			RiskIfOmitted: "Cargo hold at UAE port terminal and port demurrage",
		},
	}

	r.destinationRules["EU"] = []DocumentRequirement{
		{
			SlotKey:       "eu_ics2_ens",
			Name:          "EU ICS2 Entry Summary Declaration (ENS)",
			Phase:         4,
			SourceType:    "upload",
			IsMandatory:   true,
			Statute:       "EU UCC Article 127 / ICS2 Release 3",
			Description:   "Advance cargo safety & security declaration lodged prior to EU border arrival",
			RiskIfOmitted: "'Do Not Load' (DNL) refusal by EU customs authorities",
		},
	}
}
