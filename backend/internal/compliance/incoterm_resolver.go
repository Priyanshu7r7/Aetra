package compliance

import (
	"fmt"
	"strings"
)

// IncotermResolver implements VectorResolver for all 11 Incoterms 2020 combined with TransportMode.
type IncotermResolver struct{}

func NewIncotermResolver() *IncotermResolver {
	return &IncotermResolver{}
}

func (r *IncotermResolver) Resolve(ctx *EvaluationContext) []DocumentRequirement {
	var docs []DocumentRequirement
	inco := strings.ToUpper(strings.TrimSpace(ctx.Incoterm))
	if inco == "" {
		inco = "FOB"
	}

	modeLower := strings.ToLower(strings.TrimSpace(ctx.TransportMode))
	isAir := strings.Contains(modeLower, "air")
	isRoadOrRail := strings.Contains(modeLower, "road") || strings.Contains(modeLower, "truck") || strings.Contains(modeLower, "rail")
	isOcean := !isAir && !isRoadOrRail

	// ── EXW: Factory Gate Handover (NEVER mandates Ocean B/L or Air Waybill) ──
	if inco == "EXW" {
		return []DocumentRequirement{
			{
				SlotKey:       "warehouse_release",
				Name:          "Warehouse / Factory Gate Release Note",
				Phase:         1,
				SourceType:    "generated",
				DocType:       "WarehouseRelease",
				IsMandatory:   true,
				Statute:       "Incoterms 2020 (EXW Rule)",
				Description:   "Official handover note confirming goods were placed at buyer's disposal at seller's premises",
				RiskIfOmitted: "Dispute over handover date and transfer of risk under EXW contract",
			},
			{
				SlotKey:       "proof_of_export",
				Name:          "Proof of Export Confirmation Copy",
				Phase:         7,
				SourceType:    "upload",
				IsMandatory:   false,
				Statute:       "National VAT / GST Zero-Rated Export Rule",
				Description:   "Copy of buyer carrier export proof preserving exporter zero-rated tax exemption",
				RiskIfOmitted: "Tax authority may reclassify EXW sale as taxable domestic supply",
			},
		}
	}

	// ── Transport Title / Consignment Document Adapted Strictly by TransportMode ──
	freightRemark := "(Freight Prepaid)"
	if inco == "FOB" || inco == "FCA" || inco == "FAS" {
		freightRemark = "(Freight Collect)"
	}

	if isAir {
		docs = append(docs,
			DocumentRequirement{
				SlotKey:       "bl_draft",
				Name:          "Air Waybill (AWB) Draft Verification",
				Phase:         5,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "Montreal Convention / IATA Resolution 600a",
				Description:   "Carrier/forwarder draft Air Waybill checked prior to issuance to prevent airport holds",
				RiskIfOmitted: "Discrepancies delay airport customs release and incur amendment fees",
			},
			DocumentRequirement{
				SlotKey:       "bill_of_lading",
				Name:          fmt.Sprintf("Master / House Air Waybill (AWB) %s", freightRemark),
				Phase:         5,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "Montreal Convention 1999 / IATA AWB Standard",
				Description:   fmt.Sprintf("Official air transport receipt issued upon airline departure %s", freightRemark),
				RiskIfOmitted: "Consignee cannot collect air cargo at destination airport",
			},
		)
	} else if isRoadOrRail {
		docs = append(docs,
			DocumentRequirement{
				SlotKey:       "bl_draft",
				Name:          "CMR / Rail Consignment Note Draft",
				Phase:         5,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "CMR Convention / COTIF CIM",
				Description:   "Draft overland/rail waybill checked prior to border dispatch",
				RiskIfOmitted: "Cross-border checkpoint delays and re-manifesting charges",
			},
			DocumentRequirement{
				SlotKey:       "bill_of_lading",
				Name:          fmt.Sprintf("Final CMR / Consignment Note %s", freightRemark),
				Phase:         5,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "CMR Convention / COTIF CIM",
				Description:   fmt.Sprintf("Executed international road/rail consignment waybill %s", freightRemark),
				RiskIfOmitted: "Destination warehouse cannot release overland delivery",
			},
		)
	} else {
		docs = append(docs,
			DocumentRequirement{
				SlotKey:       "bl_draft",
				Name:          "Bill of Lading Draft Verification",
				Phase:         5,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "Hague-Visby Rules / Rotterdam Rules",
				Description:   "Carrier draft Bill of Lading reviewed before final printing to prevent amendment fees",
				RiskIfOmitted: "Typographical discrepancies incur $150+ manifest amendment fees and bank rejection",
			},
			DocumentRequirement{
				SlotKey:       "bill_of_lading",
				Name:          fmt.Sprintf("Final Bill of Lading / e-BL %s", freightRemark),
				Phase:         5,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "COGSA / Hague-Visby / UNCITRAL MLETR",
				Description:   fmt.Sprintf("Official 3/3 negotiable title B/L or electronic e-BL marked %s", freightRemark),
				RiskIfOmitted: "Buyer cannot claim cargo from the shipping line at destination port",
			},
			DocumentRequirement{
				SlotKey:       "solas_vgm_declaration",
				Name:          "SOLAS Verified Gross Mass (VGM)",
				Phase:         3,
				SourceType:    "generated",
				DocType:       "SolasVgmDeclaration",
				IsMandatory:   false,
				Statute:       "IMO SOLAS Chapter VI Reg. 2",
				Description:   "Maritime safety declaration certifying container tare and cargo gross mass prior to loading",
				RiskIfOmitted: "Container barred from vessel loading under IMO 'No VGM, No Load' rule",
			},
			DocumentRequirement{
				SlotKey:       "vessel_certificate",
				Name:          "Vessel Eligibility / Carrier Certificate",
				Phase:         5,
				SourceType:    "upload",
				IsMandatory:   false,
				Statute:       "ICC UCP 600 / ISBP 745",
				Description:   "Carrier-stamped certificate confirming vessel seaworthiness, age, and class when required by LC",
				RiskIfOmitted: "LC bank discrepancy if Field 46A requires vessel certification",
			},
		)
	}

	// Universal Forwarder Shipping Instructions for all non-EXW shipments
	docs = append(docs, DocumentRequirement{
		SlotKey:       "shipping_instructions",
		Name:          "Shipping Instructions (SI)",
		Phase:         3,
		SourceType:    "generated",
		DocType:       "ShippingInstructions",
		IsMandatory:   true,
		Statute:       "Incoterms 2020 Carriage Obligation",
		Description:   "Dispatch and booking instructions submitted to freight forwarder or carrier",
		RiskIfOmitted: "Carrier cannot finalize waybill or misses port cut-off window",
	})

	// ── Incoterm-Specific Statutory Requirements (All remaining 10 Incoterms) ──
	switch inco {
	case "FOB", "FCA", "FAS":
		if isOcean {
			docs = append(docs, DocumentRequirement{
				SlotKey:       "mates_receipt",
				Name:          "Mate's Receipt / Wharfinger Loading Proof",
				Phase:         4,
				SourceType:    "upload",
				IsMandatory:   false,
				Statute:       "Seaport Terminal Port Trust Act",
				Description:   "Interim loading receipt issued by vessel chief officer alongside ship",
				RiskIfOmitted: "Carrier delays releasing final original Bills of Lading",
			})
		}

	case "CFR", "CPT":
		docs = append(docs, DocumentRequirement{
			SlotKey:       "notice_of_shipment",
			Name:          "Notice of Shipment / Shipping Advice",
			Phase:         5,
			SourceType:    "generated",
			DocType:       "ShippingAdvice",
			IsMandatory:   true,
			Statute:       "Incoterms 2020 (CFR / CPT Statutory Notice)",
			Description:   "Immediate sailing notice enabling buyer to bind cargo transit insurance",
			RiskIfOmitted: "Failure to notify buyer shifts marine transit loss liability back onto seller",
		})

	case "CIF":
		docs = append(docs, DocumentRequirement{
			SlotKey:       "insurance_cert",
			Name:          "Marine Cargo Insurance Policy (110% CIF Value)",
			Phase:         6,
			SourceType:    "upload",
			IsMandatory:   true,
			Statute:       "Incoterms 2020 CIF Rule (Institute Cargo Clauses C/A)",
			Description:   "Mandatory transit insurance covering 110% of CIF value in contract currency",
			RiskIfOmitted: "Contract breach and immediate LC dishonour under ICC UCP 600 Art. 28",
		})

	case "CIP":
		docs = append(docs, DocumentRequirement{
			SlotKey:       "insurance_cert",
			Name:          "All-Risks Transit Insurance Policy (110% CIP Value)",
			Phase:         6,
			SourceType:    "upload",
			IsMandatory:   true,
			Statute:       "Incoterms 2020 CIP Rule (Institute Cargo Clauses A All-Risks)",
			Description:   "Mandatory Institute Cargo Clauses (A) All-Risks coverage at 110% CIP value",
			RiskIfOmitted: "Breach of multimodal carriage insurance rule and LC bank rejection",
		})

	case "DAP", "DPU":
		docs = append(docs, DocumentRequirement{
			SlotKey:       "pod",
			Name:          "Proof of Delivery (POD / Named Place Handover)",
			Phase:         7,
			SourceType:    "upload",
			IsMandatory:   true,
			Statute:       fmt.Sprintf("Incoterms 2020 (%s Delivery Rule)", inco),
			Description:   "Signed delivery receipt proving cargo arrived at buyer's named destination place",
			RiskIfOmitted: "Dispute over seller delivery completion and delayed payment release",
		})

	case "DDP":
		docs = append(docs,
			DocumentRequirement{
				SlotKey:       "dest_customs_entry",
				Name:          "Destination Customs Clearance Entry Bill",
				Phase:         6,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "Incoterms 2020 DDP Rule",
				Description:   "Proof seller's destination customs broker cleared import customs",
				RiskIfOmitted: "Cargo held in customs bonded warehouse accruing demurrage",
			},
			DocumentRequirement{
				SlotKey:       "dest_duty_receipt",
				Name:          "Destination Import Duty & VAT Receipt",
				Phase:         6,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "Incoterms 2020 DDP Tax Obligation",
				Description:   "Official receipt confirming payment of destination import duties and VAT",
				RiskIfOmitted: "Buyer cannot legally take possession of goods",
			},
			DocumentRequirement{
				SlotKey:       "pod",
				Name:          "Proof of Delivery (POD / Doorstep Handover)",
				Phase:         7,
				SourceType:    "upload",
				IsMandatory:   true,
				Statute:       "Incoterms 2020 DDP Rule",
				Description:   "Signed warehouse delivery docket acknowledging receipt at buyer's door",
				RiskIfOmitted: "Inability to trigger final DDP contract settlement",
			},
		)
	}

	return docs
}
