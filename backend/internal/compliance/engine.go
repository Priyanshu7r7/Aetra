package compliance

import (
	"regexp"
	"sort"
	"strings"

	"exim-backend/internal/doccatalog"
	"gorm.io/gorm"
)

var nonDigitRegex = regexp.MustCompile(`[^0-9]`)

// DeterministicEngine orchestrates all verified static + DB NTM compliance vectors into one Single Source of Truth.
type DeterministicEngine struct {
	commodityResolver    *CommodityResolver
	jurisdictionResolver *JurisdictionResolver
	paymentResolver      *PaymentResolver
	incotermResolver     *IncotermResolver
	ntmDbResolver        *NtmDbResolver
	universalDocs        []DocumentRequirement
}

// NewDeterministicEngine initializes the engine without DB NTM resolver (pure in-memory static vectors).
func NewDeterministicEngine() *DeterministicEngine {
	return NewDeterministicEngineWithDB(nil)
}

// NewDeterministicEngineWithDB initializes the full zero-AI engine including PostgreSQL NTM / ProductArchetype lookup.
func NewDeterministicEngineWithDB(db *gorm.DB) *DeterministicEngine {
	var ntmResolver *NtmDbResolver
	if db != nil {
		ntmResolver = NewNtmDbResolver(db)
	}
	return &DeterministicEngine{
		commodityResolver:    NewCommodityResolver(),
		jurisdictionResolver: NewJurisdictionResolver(),
		paymentResolver:      NewPaymentResolver(),
		incotermResolver:     NewIncotermResolver(),
		ntmDbResolver:        ntmResolver,
		universalDocs: []DocumentRequirement{
			{
				SlotKey:       "quotation",
				Name:          "Export Price Quotation",
				Phase:         1,
				SourceType:    "generated",
				DocType:       "Quotation",
				IsMandatory:   false,
				Tier:          "optional",
				Statute:       "CISG Art. 14 / Incoterms 2020",
				Description:   "Preliminary price offer specifying unit price, validity window, and delivery terms",
				RiskIfOmitted: "No formal pre-contract offer trail",
			},
			{
				SlotKey:       "proforma_invoice",
				Name:          "Proforma Invoice",
				Phase:         1,
				SourceType:    "generated",
				DocType:       "ProformaInvoice",
				IsMandatory:   true,
				Tier:          "mandatory",
				Statute:       "UN CISG Art. 14 / UCP 600",
				Description:   "Binding preliminary commercial invoice specifying price, quantity, and payment terms",
				RiskIfOmitted: "Buyer cannot open Letter of Credit or apply for foreign exchange import permit",
			},
			{
				SlotKey:       "sales_contract",
				Name:          "International Sales Contract (SPA)",
				Phase:         1,
				SourceType:    "generated",
				DocType:       "SalesContract",
				IsMandatory:   true,
				Tier:          "mandatory",
				Statute:       "UN CISG Art. 23 / ICC Model Contract",
				Description:   "Legally enforceable international export agreement defining obligations and arbitration",
				RiskIfOmitted: "Loss of binding commercial terms and arbitration recourse",
			},
			{
				SlotKey:       "packing_list",
				Name:          "Packing List & Volumetric Manifest",
				Phase:         3,
				SourceType:    "generated",
				DocType:       "PackingList",
				IsMandatory:   true,
				Tier:          "mandatory",
				Statute:       "IMO SOLAS Chapter VI / WCO Reporting Standard",
				Description:   "Detailed cargo packaging breakdown specifying net weight, gross weight, and volume",
				RiskIfOmitted: "Cargo rejected at container terminal and subjected to physical customs strip-down",
			},
			{
				SlotKey:       "commercial_invoice",
				Name:          "Commercial Invoice",
				Phase:         6,
				SourceType:    "generated",
				DocType:       "CommercialInvoice",
				IsMandatory:   true,
				Tier:          "mandatory",
				Statute:       "WCO Revised Kyoto Convention / UNLK ISO 6422",
				Description:   "Legal accounting document establishing shipment value, customs duty liability, and payment draw",
				RiskIfOmitted: "Immediate customs impoundment; inability to remit foreign exchange",
			},
			{
				SlotKey:       "certificate_of_origin",
				Name:          "Certificate of Origin (Non-Preferential)",
				Phase:         6,
				SourceType:    "generated",
				DocType:       "CertificateOfOrigin",
				IsMandatory:   true,
				Tier:          "mandatory",
				Statute:       "Kyoto Convention Annex K / ICC CoO Guidelines",
				Description:   "Chamber of Commerce certified proof of origin country for customs tariff assessment",
				RiskIfOmitted: "Importer hit with maximum MFN/anti-dumping duty rates or import denial",
			},
		},
	}
}

// CleanHsCode strips all non-numeric characters (dots, spaces, dashes).
func CleanHsCode(hs string) string {
	return nonDigitRegex.ReplaceAllString(hs, "")
}

// Evaluate runs all deterministic statutory vectors in O(K + M + N) time with strict deduplication.
func (e *DeterministicEngine) Evaluate(ctx *EvaluationContext) *ComplianceMatrix {
	if ctx == nil {
		ctx = &EvaluationContext{}
	}

	if ctx.CleanHs == "" && ctx.HsCode != "" {
		ctx.CleanHs = CleanHsCode(ctx.HsCode)
	}

	var allDocs []DocumentRequirement

	// 1. Universal Core Commercial Docs
	allDocs = append(allDocs, e.universalDocs...)

	// 2. Vector 1: Commodity Trie & Destination ESG Mandates (O(K))
	if commodityDocs := e.commodityResolver.Resolve(ctx); len(commodityDocs) > 0 {
		allDocs = append(allDocs, commodityDocs...)
	}

	// 3. Vector 2: 195-Country Origin Export Customs + Destination / Bloc Rules (O(1))
	if jurisdictionDocs := e.jurisdictionResolver.Resolve(ctx); len(jurisdictionDocs) > 0 {
		allDocs = append(allDocs, jurisdictionDocs...)
	}

	// 4. Vector 3: Payment Method & Banking Protocols (O(1))
	if paymentDocs := e.paymentResolver.Resolve(ctx); len(paymentDocs) > 0 {
		allDocs = append(allDocs, paymentDocs...)
	}

	// 5. Vector 4: All 11 Incoterms x TransportMode (O(1))
	if incotermDocs := e.incotermResolver.Resolve(ctx); len(incotermDocs) > 0 {
		allDocs = append(allDocs, incotermDocs...)
	}

	// 6. Vector 5: Verified PostgreSQL ProductArchetype / UNCTAD NTM Rules (O(1) cached)
	if e.ntmDbResolver != nil {
		if ntmDocs := e.ntmDbResolver.Resolve(ctx); len(ntmDocs) > 0 {
			allDocs = append(allDocs, ntmDocs...)
		}
	}

	// 7. Wood Packaging Flag Handling (only prompt ISPM-15 when timber packaging used, if not already mandated by AU/NZ)
	if ctx.HasWoodPackaging != nil && *ctx.HasWoodPackaging {
		allDocs = append(allDocs, DocumentRequirement{
			SlotKey:       "wood_packaging_declaration",
			Name:          "ISPM-15 Wood Packaging Declaration",
			Phase:         6,
			SourceType:    "generated",
			DocType:       "WoodPackagingDeclaration",
			IsMandatory:   true,
			Statute:       "IPPC ISPM 15",
			Description:   "Biosecurity declaration certifying solid timber pallets/dunnage are heat-treated and stamped",
			RiskIfOmitted: "Port quarantine order requiring expensive container unloading or re-export",
		})
	}

	// 8. Statutory Hazard Classification (SOLAS VII / IMDG 5.4 / IATA DGR)
	isAir := strings.Contains(strings.ToLower(ctx.TransportMode), "air")
	if ctx.IsHazardous {
		if isAir {
			allDocs = append(allDocs,
				DocumentRequirement{
					SlotKey:       "iata_dangerous_goods_dec",
					Name:          "IATA Dangerous Goods Declaration (Air DGR)",
					Phase:         6,
					SourceType:    "upload",
					IsMandatory:   true,
					Statute:       "IATA DGR Section 8 / ICAO Annex 18",
					Description:   "Certified Shipper's Declaration for hazardous air freight by certified DG specialist",
					RiskIfOmitted: "Immediate airline acceptance refusal and civil aviation penalties",
				},
				DocumentRequirement{
					SlotKey:       "msds",
					Name:          "MSDS / Safety Data Sheet",
					Phase:         6,
					SourceType:    "upload",
					IsMandatory:   true,
					Statute:       "UN GHS Rev. 9 / REACH",
					Description:   "16-section chemical safety data sheet for hazardous cargo transport",
					RiskIfOmitted: "Air carrier booking cancellation",
				},
			)
		} else {
			allDocs = append(allDocs,
				DocumentRequirement{
					SlotKey:       "dangerous_goods_declaration",
					Name:          "Dangerous Goods Declaration (IMO MDGF)",
					Phase:         6,
					SourceType:    "generated",
					DocType:       "DangerousGoodsDeclaration",
					IsMandatory:   true,
					Statute:       "SOLAS Ch. VII / IMDG Code Ch. 5.4",
					Description:   "Mandatory declaration certifying UN number, packing group, hazard class, and emergency contact",
					RiskIfOmitted: "Immediate port refusal and vessel loading ban",
				},
				DocumentRequirement{
					SlotKey:       "msds",
					Name:          "MSDS / Safety Data Sheet",
					Phase:         6,
					SourceType:    "upload",
					IsMandatory:   true,
					Statute:       "UN GHS Rev. 9 / REACH",
					Description:   "16-section chemical safety data sheet for hazardous cargo transport",
					RiskIfOmitted: "Shipping line rejects hazardous cargo manifest",
				},
			)
		}
	} else if strings.ToUpper(strings.TrimSpace(ctx.Incoterm)) != "EXW" {
		allDocs = append(allDocs, DocumentRequirement{
			SlotKey:       "non_dg_declaration",
			Name:          "Non-Dangerous Goods Declaration",
			Phase:         6,
			SourceType:    "generated",
			DocType:       "NonDgDeclaration",
			IsMandatory:   false,
			Statute:       "IMDG Special Provisions / IATA DGR",
			Description:   "Statement affirming cargo is non-hazardous and safe for general stowage",
			RiskIfOmitted: "Carrier may hold cargo pending safety verification",
		})
	}

	// 9. Buyer / User On-Demand Custom Optional Slots
	for _, rawSlot := range ctx.CustomSlots {
		canon := doccatalog.ResolveCanonicalSlot(rawSlot)
		if desc := doccatalog.Resolve(canon); desc != nil {
			allDocs = append(allDocs, DocumentRequirement{
				SlotKey:       desc.SlotKey,
				Name:          desc.Label,
				Phase:         desc.Phase,
				SourceType:    desc.SourceType,
				DocType:       canonicalTypeForDesc(desc),
				IsMandatory:   false,
				Tier:          "optional",
				Statute:       desc.Statute,
				Description:   desc.Desc,
				SourceOrigin:  "BUYER_CUSTOM",
			})
		}
	}

	// 10. O(N) Deduplication & Mutual Exclusion Guards
	seen := make(map[string]int, len(allDocs))
	var uniqueDocs []DocumentRequirement

	for _, doc := range allDocs {
		slot := doccatalog.ResolveCanonicalSlot(doc.SlotKey)
		doc.SlotKey = slot
		if desc := doccatalog.Resolve(slot); desc != nil {
			doc.Phase = desc.Phase
			if desc.SourceType != "" {
				doc.SourceType = desc.SourceType
			}
			if desc.CanonicalType != "" && desc.SourceType == "generated" {
				doc.DocType = desc.CanonicalType
			}
		}

		// Strict hazard & transport mutual exclusivity
		if !ctx.IsHazardous && (slot == "dangerous_goods_declaration" || slot == "iata_dangerous_goods_dec") {
			continue
		}
		if ctx.IsHazardous && slot == "non_dg_declaration" {
			continue
		}
		if ctx.IsHazardous && isAir && slot == "dangerous_goods_declaration" {
			continue
		}
		if ctx.IsHazardous && !isAir && slot == "iata_dangerous_goods_dec" {
			continue
		}
		if isAir && (slot == "solas_vgm_declaration" || slot == "vessel_certificate") {
			continue
		}

		if doc.Tier == "" {
			if doc.IsMandatory {
				doc.Tier = "mandatory"
			} else {
				doc.Tier = "optional"
			}
		}

		if idx, exists := seen[slot]; exists {
			if doc.IsMandatory {
				uniqueDocs[idx].IsMandatory = true
				uniqueDocs[idx].Tier = "mandatory"
			}
			if doc.Statute != "" && uniqueDocs[idx].Statute == "" {
				uniqueDocs[idx].Statute = doc.Statute
			}
			if doc.Description != "" && uniqueDocs[idx].Description == "" {
				uniqueDocs[idx].Description = doc.Description
			}
			if doc.RiskIfOmitted != "" && uniqueDocs[idx].RiskIfOmitted == "" {
				uniqueDocs[idx].RiskIfOmitted = doc.RiskIfOmitted
			}
			continue
		}
		seen[slot] = len(uniqueDocs)
		uniqueDocs = append(uniqueDocs, doc)
	}

	// 11. Stable Sort by Phase -> Mandatory First -> Name
	sort.SliceStable(uniqueDocs, func(i, j int) bool {
		if uniqueDocs[i].Phase != uniqueDocs[j].Phase {
			return uniqueDocs[i].Phase < uniqueDocs[j].Phase
		}
		if uniqueDocs[i].IsMandatory != uniqueDocs[j].IsMandatory {
			return uniqueDocs[i].IsMandatory && !uniqueDocs[j].IsMandatory
		}
		return uniqueDocs[i].Name < uniqueDocs[j].Name
	})

	return &ComplianceMatrix{
		DealID:             ctx.DealID,
		HsCode:             ctx.HsCode,
		OriginCountry:      ctx.OriginCountry,
		DestinationCountry: ctx.DestinationCountry,
		PaymentMethod:      ctx.PaymentMethod,
		Incoterm:           ctx.Incoterm,
		Checklist:          uniqueDocs,
	}
}
