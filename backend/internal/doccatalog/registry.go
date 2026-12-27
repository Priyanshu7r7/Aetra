package doccatalog

import (
	"strings"
	"sync"
)

var (
	catalogList  []*DocumentDescriptor
	uploadList   []*DocumentDescriptor
	unifiedList  []*DocumentDescriptor
	aliasIndex   map[string]*DocumentDescriptor
	initOnce     sync.Once
)

func init() {
	initCatalog()
}

func initCatalog() {
	initOnce.Do(func() {
		catalogList = []*DocumentDescriptor{
			// -------------------------------------------------------------
			// Phase 1: Commercial Order & Contract (Scope: ORDER)
			// -------------------------------------------------------------
			{
				CanonicalType:     "Quotation",
				SlotKey:           "quotation",
				SourceType:        "generated",
				Aliases:           []string{"quotation", "quote", "price_quote"},
				Label:             "Export Price Quotation",
				Icon:              "file-text",
				Phase:             1,
				SortOrder:         10,
				BaselineVisible:   true,
				Desc:              "Formal preliminary offer specifying unit price, delivery terms (Incoterms 2020), and validity window.",
				Statute:           "CISG Art. 14 / Incoterms 2020",
				Scope:             ScopeOrder,
				NumberPrefix:      "QT",
				ComplianceGated:   false,
				CriticalFields:    []string{"product_name", "seller_name", "buyer_name", "target_price", "currency", "quantity", "origin_country"},
				RecommendedFields: []string{"specifications", "incoterm", "port_of_loading", "port_of_destination", "destination_country", "payment_method", "hs_code"},
			},
			{
				CanonicalType:      "ProformaInvoice",
				SlotKey:            "proforma_invoice",
				SourceType:         "generated",
				Aliases:            []string{"proforma_invoice", "proforma", "pi"},
				Label:              "Proforma Invoice",
				Icon:               "receipt",
				Phase:              1,
				SortOrder:          20,
				IsMandatoryDefault: true,
				BaselineVisible:    true,
				Desc:               "Binding commercial proforma required by buyer's bank to initiate Letter of Credit (LC) or wire advance.",
				Statute:            "UCP 600 / ICC 500 / Customs Valuation Agreement",
				Scope:              ScopeOrder,
				NumberPrefix:       "PI",
				ComplianceGated:    true,
				CriticalFields:     []string{"product_name", "seller_name", "seller_address", "buyer_name", "target_price", "currency", "incoterm", "payment_method", "origin_country"},
				RecommendedFields:  []string{"hs_code", "specifications", "port_of_loading", "port_of_destination", "destination_country", "iec_code", "quantity", "buyer_address"},
			},
			{
				CanonicalType:      "SalesContract",
				SlotKey:            "sales_contract",
				SourceType:         "generated",
				Aliases:            []string{"sales_contract", "spa", "spa_contract", "SPA", "contract"},
				Label:              "International Sales Contract (SPA)",
				Icon:               "scroll",
				Phase:              1,
				SortOrder:          30,
				IsMandatoryDefault: true,
				BaselineVisible:    true,
				Desc:               "Bilateral export agreement governing product specifications, title transfer, dispute arbitration, and warranties.",
				Statute:            "UN Convention on Contracts for International Sale of Goods (CISG)",
				Scope:              ScopeOrder,
				NumberPrefix:       "SC",
				ComplianceGated:    true,
				CriticalFields:     []string{"product_name", "seller_name", "seller_address", "buyer_name", "buyer_address", "target_price", "currency", "quantity", "incoterm", "payment_method"},
				RecommendedFields:  []string{"origin_country", "destination_country", "port_of_loading", "port_of_destination", "hs_code"},
			},
			{
				CanonicalType:     "LcComplianceReport",
				SlotKey:           "lc_compliance_report",
				SourceType:        "generated",
				Aliases:           []string{"lc_compliance_report", "lc_report", "lc_compliance"},
				Label:             "LC Discrepancy & Compliance Audit Report",
				Icon:              "shield-check",
				Phase:             2,
				SortOrder:         15,
				BaselineVisible:   true,
				Desc:              "Automated audit verification ensuring documentary credits adhere strictly to UCP 600 standards.",
				Statute:           "ICC UCP 600 / ISBP 745",
				Scope:             ScopeOrder,
				NumberPrefix:      "LCR",
				ComplianceGated:   false,
				ChannelFilter:     "lc",
				CriticalFields:    []string{"product_name", "seller_name", "buyer_name", "target_price", "currency", "payment_method"},
				RecommendedFields: []string{"lc_compliance_record", "destination_country", "port_of_destination"},
			},

			// -------------------------------------------------------------
			// Phase 3: Pre-Shipment Preparation & Transport (Scope: SHIPMENT)
			// -------------------------------------------------------------
			{
				CanonicalType:      "ShippingInstructions",
				SlotKey:            "shipping_instructions",
				SourceType:         "generated",
				Aliases:            []string{"shipping_instructions", "si"},
				Label:              "Shipping Instructions (SI)",
				Icon:               "send",
				Phase:              3,
				SortOrder:          80,
				IsMandatoryDefault: true,
				BaselineVisible:    true,
				Desc:               "Detailed booking dispatch instructions submitted to the freight forwarder or carrier for B/L issuance.",
				Statute:            "Hague-Visby Rules / FMC Regulations",
				Scope:              ScopeShipment,
				NumberPrefix:       "SI",
				ComplianceGated:    true,
				CriticalFields:     []string{"product_name", "seller_name", "seller_address", "buyer_name", "buyer_address", "notify_party_name", "notify_party_address", "incoterm", "port_of_loading", "port_of_destination", "container_type"},
				RecommendedFields:  []string{"destination_country", "also_notify_name", "also_notify_address", "vessel_name", "voyage_number", "container_number", "seal_no", "hs_code", "gross_weight", "net_weight", "weight_unit", "package_type", "total_packages", "shipping_marks", "cbm"},
			},
			{
				CanonicalType:     "SLI",
				SlotKey:           "sli",
				SourceType:        "generated",
				Aliases:           []string{"sli", "shippers_letter_of_instructions"},
				Label:             "Shipper's Letter of Instructions (SLI)",
				Icon:              "file-output",
				Phase:             3,
				SortOrder:         90,
				BaselineVisible:   false,
				Desc:              "Authoritative legal authorization appointing the forwarder as forwarding agent to transmit export data to customs.",
				Statute:           "15 CFR Part 30 (Foreign Trade Regulations) / NCBFAA Standard",
				Scope:             ScopeShipment,
				NumberPrefix:      "SLI",
				ComplianceGated:   true,
				CriticalFields:    []string{"product_name", "seller_name", "seller_address", "buyer_name", "buyer_address", "origin_country", "destination_country", "incoterm"},
				RecommendedFields: []string{"port_of_loading", "port_of_destination", "hs_code", "gross_weight", "net_weight", "bl_awb_number"},
			},
			{
				CanonicalType:     "SolasVgmDeclaration",
				SlotKey:           "solas_vgm_declaration",
				SourceType:        "generated",
				Aliases:           []string{"solas_vgm_declaration", "solas_vgm", "SolasVGM", "VgmDeclaration", "vgm"},
				Label:             "SOLAS Verified Gross Mass (VGM)",
				Icon:              "anchor",
				Phase:             3,
				SortOrder:         100,
				BaselineVisible:   false,
				Desc:              "Mandatory IMO maritime safety declaration certifying container tare and cargo gross mass prior to vessel loading.",
				Statute:           "IMO SOLAS Chapter VI Reg. 2 / MSC.1/Circ.1475",
				Scope:             ScopeShipment,
				NumberPrefix:      "VGM",
				ComplianceGated:   false,
				ChannelFilter:     "ocean",
				CriticalFields:    []string{"seller_name", "bl_awb_number", "gross_weight", "container_number"},
				RecommendedFields: []string{"vessel_name", "voyage_number", "port_of_loading", "port_of_destination", "seal_no"},
			},
			{
				CanonicalType:     "WarehouseRelease",
				SlotKey:           "warehouse_release",
				SourceType:        "generated",
				Aliases:           []string{"warehouse_release"},
				Label:             "Warehouse / Factory Gate Release Note",
				Icon:              "warehouse",
				Phase:             1,
				SortOrder:         40,
				BaselineVisible:   false,
				Desc:              "Official handover note proving cargo was placed at buyer's disposal at factory gate under EXW Incoterms.",
				Statute:           "Incoterms 2020 EXW Rule",
				Scope:             ScopeOrder,
				NumberPrefix:      "WHR",
				ComplianceGated:   false,
				CriticalFields:    []string{"product_name", "seller_name", "buyer_name", "quantity"},
				RecommendedFields: []string{"total_packages", "gross_weight"},
			},
			{
				CanonicalType:     "ShippingAdvice",
				SlotKey:           "notice_of_shipment",
				SourceType:        "generated",
				Aliases:           []string{"notice_of_shipment", "shipping_advice"},
				Label:             "Notice of Shipment / Shipping Advice",
				Icon:              "bell",
				Phase:             5,
				SortOrder:         35,
				BaselineVisible:   false,
				Desc:              "Immediate sailing notice enabling buyer to bind cargo insurance under CFR/CPT Incoterms 2020.",
				Statute:           "Incoterms 2020 (CFR / CPT Statutory Notice)",
				Scope:             ScopeShipment,
				NumberPrefix:      "SA",
				ComplianceGated:   false,
				CriticalFields:    []string{"product_name", "seller_name", "buyer_name", "bl_awb_number"},
				RecommendedFields: []string{"vessel_name", "voyage_number", "container_number"},
			},
			{
				CanonicalType:     "RexStatement",
				SlotKey:           "rex_statement",
				SourceType:        "generated",
				Aliases:           []string{"rex_statement"},
				Label:             "EU REX Statement on Origin",
				Icon:              "globe",
				Phase:             6,
				SortOrder:         25,
				BaselineVisible:   false,
				Desc:              "Registered Exporter origin self-certification statement for EU preferential tariff treatment.",
				Statute:           "EU Union Customs Code (REX System)",
				Scope:             ScopeShipment,
				NumberPrefix:      "REX",
				ComplianceGated:   false,
				CriticalFields:    []string{"product_name", "seller_name", "buyer_name", "origin_country"},
				RecommendedFields: []string{"hs_code"},
			},

			// -------------------------------------------------------------
			// Phase 6: Core Consignment Documents (Scope: SHIPMENT)
			// -------------------------------------------------------------
			{
				CanonicalType:      "CommercialInvoice",
				SlotKey:            "commercial_invoice",
				SourceType:         "generated",
				Aliases:            []string{"commercial_invoice", "ci", "invoice"},
				Label:              "Commercial Invoice",
				Icon:               "dollar-sign",
				Phase:              6,
				SortOrder:          10,
				IsMandatoryDefault: true,
				BaselineVisible:    true,
				Desc:               "Primary legal accounting document establishing transaction value for customs assessment, duty calculation, and banking draw.",
				Statute:            "WTO Customs Valuation Agreement / UNLK ISO 6422",
				Scope:              ScopeShipment,
				NumberPrefix:       "CI",
				ComplianceGated:    true,
				CriticalFields:     []string{"product_name", "seller_name", "seller_address", "buyer_name", "target_price", "currency", "quantity", "incoterm", "bl_awb_number"},
				RecommendedFields:  []string{"hs_code", "destination_country", "port_of_loading", "port_of_destination", "vessel_name", "voyage_number", "container_number", "notify_party_name", "notify_party_address", "also_notify_name", "also_notify_address", "origin_country", "gross_weight", "cbm", "container_type"},
			},
			{
				CanonicalType:      "PackingList",
				SlotKey:            "packing_list",
				SourceType:         "generated",
				Aliases:            []string{"packing_list", "pl"},
				Label:              "Packing List & Volumetric Manifest",
				Icon:               "package",
				Phase:              3,
				SortOrder:          70,
				IsMandatoryDefault: true,
				BaselineVisible:    true,
				Desc:               "Itemized breakdown of cargo packaging, container allocation, tare mass, net weights, gross mass, and cube dimensions.",
				Statute:            "UNLK / WCO Data Model 3.0",
				Scope:              ScopeShipment,
				NumberPrefix:       "PL",
				ComplianceGated:    false,
				CriticalFields:     []string{"product_name", "seller_name", "buyer_name", "quantity", "package_type", "gross_weight", "net_weight", "weight_unit"},
				RecommendedFields:  []string{"destination_country", "port_of_loading", "port_of_destination", "container_number", "seal_no", "vessel_name", "total_packages", "shipping_marks", "cbm", "bl_awb_number", "notify_party_name", "notify_party_address", "also_notify_name", "also_notify_address"},
			},
			{
				CanonicalType:     "WeightCertificate",
				SlotKey:           "weight_certificate",
				SourceType:        "generated",
				Aliases:           []string{"weight_certificate", "weight_measurement_certificate", "WeightMeasurementCertificate", "WeightList", "weight_list", "wmc"},
				Label:             "Weight & Measurement Certificate",
				Icon:              "scale",
				Phase:             6,
				SortOrder:         40,
				BaselineVisible:   false,
				Desc:              "Certified scale and volumetric report verifying container weight schedules, net weights, and UCP 600 weight affirmations.",
				Statute:           "UCP 600 Art. 14 / ISO 17020",
				Scope:             ScopeShipment,
				NumberPrefix:      "WMC",
				ComplianceGated:   false,
				CriticalFields:    []string{"seller_name", "buyer_name", "net_weight", "gross_weight", "weight_unit", "bl_awb_number"},
				RecommendedFields: []string{"destination_country", "port_of_destination", "container_number", "seal_no", "total_packages", "package_type", "vessel_name", "cbm"},
			},
			{
				CanonicalType:      "CertificateOfOrigin",
				SlotKey:            "certificate_of_origin",
				SourceType:         "generated",
				Aliases:            []string{"certificate_of_origin", "coo", "co"},
				Label:              "Certificate of Origin (Non-Preferential)",
				Icon:               "globe",
				Phase:              6,
				SortOrder:          20,
				IsMandatoryDefault: true,
				BaselineVisible:    true,
				Desc:               "Official declaration verifying that the goods were produced or manufactured in the named country of origin.",
				Statute:            "Kyoto Convention Annex K / ICC International Certificate of Origin Guidelines",
				Scope:              ScopeShipment,
				NumberPrefix:       "CO",
				ComplianceGated:    true,
				CriticalFields:     []string{"product_name", "seller_name", "seller_address", "buyer_name", "buyer_address", "origin_country", "destination_country", "quantity", "hs_code"},
				RecommendedFields:  []string{"vessel_name", "port_of_loading", "port_of_destination", "bl_awb_number"},
			},
			{
				CanonicalType:     "CertificateOfConformity",
				SlotKey:           "certificate_of_conformity",
				SourceType:        "generated",
				Aliases:           []string{"certificate_of_conformity", "coc", "CoC", "SDoC", "SupplierDeclarationOfConformity"},
				Label:             "Manufacturer's Certificate of Conformity (CoC)",
				Icon:              "award",
				Phase:             6,
				SortOrder:         45,
				BaselineVisible:   false,
				Desc:              "Technical certification proving physical compliance with international specifications, ISO standards, and quality tolerances.",
				Statute:           "ISO/IEC 17050-1 & 17050-2 (Supplier's Declaration of Conformity)",
				Scope:             ScopeShipment,
				NumberPrefix:      "COC",
				ComplianceGated:   false,
				CriticalFields:    []string{"product_name", "seller_name", "seller_address", "buyer_name", "quantity", "origin_country", "destination_country"},
				RecommendedFields: []string{"hs_code", "port_of_destination", "bl_awb_number", "container_number", "seal_no", "third_party_cert_no"},
			},
			{
				CanonicalType:     "WoodPackagingDeclaration",
				SlotKey:           "wood_packaging_declaration",
				SourceType:        "generated",
				Aliases:           []string{"wood_packaging_declaration", "ISPM15Declaration", "ispm15_declaration", "PackingDeclaration", "packing_declaration", "wpm"},
				Label:             "ISPM-15 Wood Packaging Declaration",
				Icon:              "box",
				Phase:             6,
				SortOrder:         30,
				BaselineVisible:   false,
				Desc:              "Biosecurity declaration certifying that dunnage and timber pallets meet IPPC heat-treatment / fumigation standards.",
				Statute:           "IPPC ISPM 15 / USDA APHIS 7 CFR 319.40",
				Scope:             ScopeShipment,
				NumberPrefix:      "WPM",
				ComplianceGated:   false,
				CriticalFields:    []string{"seller_name", "buyer_name", "bl_awb_number", "package_type"},
				RecommendedFields: []string{"destination_country", "port_of_destination", "container_number", "vessel_name"},
			},
			{
				CanonicalType:     "NonAsbestosDeclaration",
				SlotKey:           "non_asbestos_declaration",
				SourceType:        "generated",
				Aliases:           []string{"non_asbestos_declaration", "asbestos_free_declaration", "AsbestosFreeDeclaration", "nad"},
				Label:             "Non-Asbestos Declaration",
				Icon:              "shield-check",
				Phase:             6,
				SortOrder:         48,
				BaselineVisible:   false,
				Desc:              "Statutory declaration certifying zero (0.00%) asbestos or asbestos-containing materials (ACM) under Australian Customs Reg 4C & global standards.",
				Statute:           "Customs (Prohibited Imports) Regulations 1956 — Reg 4C / ABF CPQ",
				Scope:             ScopeShipment,
				NumberPrefix:      "NAD",
				ComplianceGated:   false,
				CriticalFields:    []string{"seller_name", "buyer_name", "bl_awb_number"},
				RecommendedFields: []string{"destination_country", "port_of_destination", "container_number", "seal_no", "vessel_name"},
			},
			{
				CanonicalType:     "BeneficiaryCertificate",
				SlotKey:           "beneficiary_certificate",
				SourceType:        "generated",
				Aliases:           []string{"beneficiary_certificate", "BeneficiaryStatement", "beneficiary_statement", "bnc"},
				Label:             "Beneficiary Certificate",
				Icon:              "check-circle",
				Phase:             7,
				SortOrder:         10,
				BaselineVisible:   false,
				Desc:              "Letter of Credit compliance certificate affirming execution of required shipping notices and dispatch of non-negotiable sets.",
				Statute:           "ICC UCP 600 Art. 14 / ISBP 745 Paragraph K",
				Scope:             ScopeShipment,
				NumberPrefix:      "BNC",
				ComplianceGated:   false,
				ChannelFilter:     "lc",
				CriticalFields:    []string{"seller_name", "buyer_name", "bl_awb_number"},
				RecommendedFields: []string{"destination_country", "vessel_name", "port_of_loading", "port_of_destination"},
			},
			{
				CanonicalType:     "NonDgDeclaration",
				SlotKey:           "non_dg_declaration",
				SourceType:        "generated",
				Aliases:           []string{"non_dg_declaration", "non_dg", "nondg"},
				Label:             "Non-Dangerous Goods Declaration",
				Icon:              "slash",
				Phase:             6,
				SortOrder:         50,
				BaselineVisible:   false,
				Desc:              "Affirmation that chemical or commodity cargo is non-hazardous and non-restricted under maritime IMDG and air IATA codes.",
				Statute:           "IMDG Code Special Provisions / IATA DGR",
				Scope:             ScopeShipment,
				NumberPrefix:      "ND",
				ComplianceGated:   false,
				ChannelFilter:     "non_haz",
				CriticalFields:    []string{"product_name", "seller_name", "buyer_name", "bl_awb_number"},
				RecommendedFields: []string{"destination_country", "port_of_destination", "hs_code", "container_number"},
			},
			{
				CanonicalType:     "DangerousGoodsDeclaration",
				SlotKey:           "dangerous_goods_declaration",
				SourceType:        "generated",
				Aliases:           []string{"dangerous_goods_declaration", "dangerous_goods_dec", "dg_declaration", "imdg_declaration"},
				Label:             "IMO Dangerous Goods Declaration",
				Icon:              "alert-triangle",
				Phase:             6,
				SortOrder:         50,
				BaselineVisible:   false,
				Desc:              "Hazardous cargo declaration certifying UN packing group, IMDG hazard classification, and 24-hour emergency contact.",
				Statute:           "IMO SOLAS Chapter VII / IMDG Code Chapter 5.4",
				Scope:             ScopeShipment,
				NumberPrefix:      "DG",
				ComplianceGated:   false,
				ChannelFilter:     "haz_ocean",
				CriticalFields:    []string{"product_name", "seller_name", "buyer_name", "bl_awb_number", "un_number", "imdg_class"},
				RecommendedFields: []string{"destination_country", "port_of_destination", "packing_group", "dg_emergency_contact", "container_number"},
			},
			{
				CanonicalType:     "ShippingBillDataSheet",
				SlotKey:           "shipping_bill_data_sheet",
				SourceType:        "generated",
				Aliases:           []string{"shipping_bill_data_sheet", "export_declaration", "shipping_bill_sheet"},
				Label:             "National Customs Export Declaration Data Sheet",
				Icon:              "file-check",
				Phase:             4,
				SortOrder:         30,
				BaselineVisible:   false,
				Desc:              "Pre-declaration customs data sheet summarizing commercial values, foreign exchange parameters, and regulatory licenses.",
				Statute:           "Customs Act 1962 / WCO Single Window",
				Scope:             ScopeShipment,
				NumberPrefix:      "SB",
				ComplianceGated:   true,
				CriticalFields:    []string{"product_name", "seller_name", "seller_address", "buyer_name", "target_price", "currency", "quantity", "origin_country", "destination_country"},
				RecommendedFields: []string{"hs_code", "bl_awb_number", "port_of_loading", "port_of_destination", "gross_weight", "net_weight"},
			},
			{
				CanonicalType:      "RodtepClaimSheet",
				SlotKey:            "rodtep_claim_sheet",
				SourceType:         "generated",
				Aliases:            []string{"rodtep_claim_sheet", "rodtep", "rodtep_claim"},
				Label:              "RoDTEP Incentive Claim Work Sheet",
				Icon:               "percent",
				Phase:              7,
				SortOrder:          50,
				BaselineVisible:    false,
				Desc:               "Remission of Duties and Taxes on Exported Products rebate calculation sheet filed with Indian customs.",
				Statute:            "FTP 2023 / Customs Notification No. 76/2021",
				Scope:              ScopeShipment,
				NumberPrefix:       "RD",
				ComplianceGated:    false,
				JurisdictionFilter: "IN",
				CriticalFields:     []string{"product_name", "seller_name", "target_price", "currency", "quantity", "hs_code"},
				RecommendedFields:  []string{"rodtep_rate", "bl_awb_number", "destination_country", "port_of_destination"},
			},

			// -------------------------------------------------------------
			// Phase 7: Financial Drafts & Negotiation (Scope: SHIPMENT)
			// -------------------------------------------------------------
			{
				CanonicalType:     "BillOfExchange",
				SlotKey:           "bill_of_exchange",
				SourceType:        "generated",
				Aliases:           []string{"bill_of_exchange", "boe", "draft"},
				Label:             "Bill of Exchange (Financial Draft)",
				Icon:              "credit-card",
				Phase:             7,
				SortOrder:         30,
				BaselineVisible:   true,
				ChannelFilter:     "non_tt",
				Desc:              "Negotiable financial instrument ordering the drawee bank or buyer to pay the consignment invoice value upon presentation.",
				Statute:           "Bills of Exchange Act 1882 / Geneva Convention / UCP 600",
				Scope:             ScopeShipment,
				NumberPrefix:      "BE",
				ComplianceGated:   false,
				CriticalFields:    []string{"seller_name", "seller_address", "buyer_name", "target_price", "currency", "payment_method", "bank_name"},
				RecommendedFields: []string{"bl_awb_number", "destination_country"},
			},
			{
				CanonicalType:      "BankCoverLetter",
				SlotKey:            "bank_cover_letter",
				SourceType:         "generated",
				Aliases:            []string{"bank_cover_letter", "cover_letter", "bcl"},
				Label:              "Bank Presentation Cover Letter",
				Icon:               "briefcase",
				Phase:              7,
				SortOrder:          20,
				IsMandatoryDefault: true,
				BaselineVisible:    true,
				ChannelFilter:      "non_tt",
				Desc:               "Official transmittal letter instructing the presenting bank to process document sets under collection (URC 522) or credit (UCP 600).",
				Statute:            "ICC URC 522 / ICC UCP 600",
				Scope:              ScopeShipment,
				NumberPrefix:       "BC",
				ComplianceGated:    false,
				CriticalFields:     []string{"seller_name", "seller_address", "buyer_name", "bank_name", "payment_method"},
				RecommendedFields:  []string{"bl_awb_number", "target_price", "currency", "destination_country", "port_of_destination"},
			},
		}

		uploadList = buildUploadDescriptors()
		unifiedList = make([]*DocumentDescriptor, 0, len(catalogList)+len(uploadList))
		unifiedList = append(unifiedList, catalogList...)
		unifiedList = append(unifiedList, uploadList...)

		aliasIndex = make(map[string]*DocumentDescriptor, len(unifiedList)*4)
		for _, desc := range unifiedList {
			aliasIndex[strings.ToLower(desc.CanonicalType)] = desc
			aliasIndex[strings.ToLower(desc.SlotKey)] = desc
			for _, alias := range desc.Aliases {
				aliasIndex[strings.ToLower(alias)] = desc
			}
		}
	})
}

// Resolve looks up a generated or upload descriptor by canonical key, slot key, or alias in O(1) time.
func Resolve(key string) *DocumentDescriptor {
	initCatalog()
	clean := strings.ToLower(strings.TrimSpace(key))
	return aliasIndex[clean]
}

// ResolveCanonicalSlot returns the normalized canonical slot_key for any slot alias in O(1) time.
func ResolveCanonicalSlot(key string) string {
	clean := strings.ToLower(strings.TrimSpace(key))
	if desc := Resolve(clean); desc != nil {
		return desc.SlotKey
	}
	return clean
}

// GetAll returns all 24 registered generated document descriptors in ordered phase sequence.
func GetAll() []*DocumentDescriptor {
	initCatalog()
	out := make([]*DocumentDescriptor, len(catalogList))
	copy(out, catalogList)
	return out
}

// GetAllUnified returns all registered descriptors (both generated documents and upload slots).
func GetAllUnified() []*DocumentDescriptor {
	initCatalog()
	out := make([]*DocumentDescriptor, len(unifiedList))
	copy(out, unifiedList)
	return out
}

// GetAllUploads returns only upload slot descriptors.
func GetAllUploads() []*DocumentDescriptor {
	initCatalog()
	out := make([]*DocumentDescriptor, len(uploadList))
	copy(out, uploadList)
	return out
}

// GetByScope filters descriptors by Scope (ORDER or SHIPMENT)
func GetByScope(scope DocumentScope) []*DocumentDescriptor {
	initCatalog()
	var result []*DocumentDescriptor
	for _, d := range catalogList {
		if d.Scope == scope {
			result = append(result, d)
		}
	}
	return result
}

// IsShipmentScoped returns true if the document type is bound to a specific consignment
func IsShipmentScoped(key string) bool {
	desc := Resolve(key)
	if desc != nil {
		return desc.Scope == ScopeShipment
	}
	return false
}

// ResolveNumberPrefix determines the document prefix, including dynamic country variations
func ResolveNumberPrefix(docType, countryCode string) string {
	desc := Resolve(docType)
	if desc == nil {
		return "DOC"
	}

	prefix := desc.NumberPrefix
	countryClean := strings.ToUpper(strings.TrimSpace(countryCode))

	// Dynamic customs declaration prefix
	if desc.CanonicalType == "ShippingBillDataSheet" {
		switch countryClean {
		case "US":
			return "EEI"
		case "GB":
			return "CDS"
		case "AE":
			return "MIR"
		case "CN":
			return "ED"
		case "AU":
			return "EDN"
		case "IN":
			return "SB"
		case "DE", "FR", "IT", "NL", "ES", "BE", "PL", "AT", "SE", "DK", "FI", "IE", "PT", "GR", "RO", "CZ", "HU", "BG", "HR", "CY", "EE", "LV", "LT", "LU", "MT", "SK", "SI":
			return "EAD"
		default:
			return "SAD"
		}
	}

	return prefix
}

// ResolveTitle returns human-readable formatted document title
func ResolveTitle(docType string) string {
	desc := Resolve(docType)
	if desc != nil {
		return strings.ToUpper(desc.Label)
	}
	return strings.ToUpper(docType)
}
