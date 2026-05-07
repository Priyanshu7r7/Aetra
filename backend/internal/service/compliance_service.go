package service

import (
	"strings"
)

type ComplianceRule struct {
	OriginCountry      string   `json:"origin_country"`
	DestinationCountry string   `json:"destination_country"`
	RequiredVaultSlots []string `json:"required_vault_slots"`
	AdvisoryNotes      []string `json:"advisory_notes"`
	SpecialNote        string   `json:"special_note"`
}

type ComplianceResult struct {
	Rule    *ComplianceRule `json:"rule"`
	Message string          `json:"message"`
}

type ComplianceService struct {
	rules []ComplianceRule
}

func NewComplianceService() *ComplianceService {
	s := &ComplianceService{
		rules: make([]ComplianceRule, 0),
	}
	s.loadRules() // Pre-load in-memory rules
	return s
}

func (s *ComplianceService) loadRules() {
	s.rules = []ComplianceRule{
		{
			OriginCountry:      "ANY",
			DestinationCountry: "KE",
			RequiredVaultSlots: []string{"inspection_cert"},
			AdvisoryNotes: []string{
				"Pre-export Verification of Conformity (PVoC) certificate is mandatory for all regulated products imported into Kenya. It must be obtained from an accredited inspection agency — SGS, Bureau Veritas, or Intertek — at your loading port before the vessel departs.",
				"The PVoC must be applied for at least 2 weeks before your planned shipment date to avoid delays.",
			},
			SpecialNote: "Without PVoC, Kenya Bureau of Standards (KEBS) will detain your goods at Mombasa port. Destination Inspection is slower and costs significantly more than origin inspection.",
		},
		{
			OriginCountry:      "ANY",
			DestinationCountry: "NG",
			RequiredVaultSlots: []string{"inspection_cert", "coo"},
			AdvisoryNotes: []string{
				"Form M (Import Approval) must be opened by your Nigerian buyer at a Nigerian bank before your goods leave the origin country. Goods shipped without Form M cannot be cleared at Nigerian customs.",
				"NAFDAC registration certificate is mandatory for all food, drug, and cosmetic products.",
				"Standards Organisation of Nigeria (SON) certification required for regulated industrial goods.",
				"Combined Certificate of Value and Origin is required.",
			},
			SpecialNote: "Form M is the importer's responsibility but you must confirm it is in place before shipping. Goods stranded at Lagos or Apapa port accumulate daily demurrage costs.",
		},
		{
			OriginCountry:      "ANY",
			DestinationCountry: "US",
			RequiredVaultSlots: []string{"commercial_invoice", "packing_list", "bill_of_lading", "coo"},
			AdvisoryNotes: []string{
				"ISF (Importer Security Filing) must be submitted to US Customs and Border Protection at least 24 hours before the vessel departs from the last foreign port. This is the importer's responsibility — confirm with your buyer.",
				"FDA Prior Notice mandatory for all food, drug, device, and cosmetic imports — must be filed before arrival.",
				"Commercial Invoice must include: seller name and address, buyer name and address, detailed goods description, quantity and units, declared value in USD, and country of origin.",
				"For shipments originating from the USA: AES Electronic Export Information filing is required for shipments over USD 2,500.",
			},
			SpecialNote: "US CBP can detain any shipment for examination at any time. Ensure all documents are perfectly consistent with each other — any discrepancy triggers examination.",
		},
		{
			OriginCountry:      "ANY",
			DestinationCountry: "CN",
			RequiredVaultSlots: []string{"commercial_invoice", "packing_list", "bill_of_lading", "coo"},
			AdvisoryNotes: []string{
				"Food and agricultural products: GACC (General Administration of Customs China) registration of the overseas manufacturer is mandatory. Registration can take 3 to 6 months — confirm your buyer has this in place.",
				"China Inspection and Quarantine (CIQ) inspection is required at the destination for many product categories.",
				"HS codes must align with the Chinese Harmonized Tariff Schedule — the 6-digit international code is the same but confirm with your freight forwarder.",
				"Import licence required for certain restricted goods — buyer must confirm before you accept the order.",
			},
			SpecialNote: "Goods arriving in China without GACC registration for applicable food categories will be refused entry. Do not ship food products without confirming GACC status with your buyer.",
		},
		{
			OriginCountry:      "ANY",
			DestinationCountry: "SA",
			RequiredVaultSlots: []string{"commercial_invoice", "coo", "inspection_cert"},
			AdvisoryNotes: []string{
				"Certificate of Origin must be attested first by the Chamber of Commerce in your country and then by the Saudi Arabian Embassy or Consulate. Allow 5 to 10 business days for this process.",
				"Commercial Invoice must be attested by the Chamber of Commerce.",
				"SABER (Saudi Product Safety Program) registration required for all consumer products — confirm with your buyer.",
				"Halal certificate mandatory for all food and consumable products.",
			},
			SpecialNote: "Embassy attestation requires documents in Arabic or with certified Arabic translation. Use an official translation service — unofficial translations are rejected.",
		},
		{
			OriginCountry:      "ANY",
			DestinationCountry: "AE",
			RequiredVaultSlots: []string{"commercial_invoice", "coo"},
			AdvisoryNotes: []string{
				"Certificate of Origin must be attested by the Chamber of Commerce in the exporting country. Many UAE importers also request notarisation.",
				"ESMA (Emirates Authority for Standardization and Metrology) registration required for regulated consumer products.",
				"Dubai Customs operates through the Dubai Trade online portal. Your freight forwarder must be registered on this platform.",
			},
			SpecialNote: "Some product categories require a No Objection Certificate from relevant UAE ministries. Confirm with your buyer what approvals are needed before shipping.",
		},
		{
			OriginCountry:      "IN",
			DestinationCountry: "ANY",
			RequiredVaultSlots: []string{}, // empty array
			AdvisoryNotes: []string{
				"Shipping Bill must be filed on the ICEGATE customs portal by your licensed Customs House Agent (CHA) before goods can leave India.",
				"e-Way Bill required for movement of goods from your premises to the port if the consignment value exceeds INR 50,000.",
				"FSSAI registration mandatory for food products exported from India.",
				"APEDA registration required for agricultural and processed food exports from India. Products must comply with destination country MRL (Maximum Residue Level) standards.",
			},
			SpecialNote: "", // Empty
		},
	}

	// Add EU rules
	euDestinations := []string{"DE", "FR", "IT", "ES", "NL", "BE", "PL", "SE", "DK", "FI", "AT", "PT", "IE", "HR", "CZ", "SK", "HU", "RO", "BG", "EE", "LV", "LT", "SI", "CY", "LU", "MT", "GR"}
	
	for _, euCode := range euDestinations {
		euRule := ComplianceRule{
			OriginCountry:      "ANY",
			DestinationCountry: euCode,
			RequiredVaultSlots: []string{"commercial_invoice", "coo", "packing_list"},
			AdvisoryNotes: []string{
				"EUR.1 Movement Certificate is required if claiming preferential tariff rates under a trade agreement between the EU and your country. Obtain this from your Chamber of Commerce.",
				"The EU importer files the import declaration with the customs authority using the SAD (Single Administrative Document).",
				"REACH compliance documentation required for chemical products.",
				"CE marking is mandatory for electrical equipment, machinery, and many other regulated product categories imported into the EU.",
			},
			SpecialNote: "",
		}
		s.rules = append(s.rules, euRule)
	}
}

func (s *ComplianceService) GetComplianceRule(origin, destination string) ComplianceResult {
	if origin == "" || destination == "" {
		return ComplianceResult{
			Rule:    nil,
			Message: "Origin or destination country is missing.",
		}
	}

	origin = strings.ToUpper(origin)
	destination = strings.ToUpper(destination)

	// 1. Exact Origin + Exact Destination
	for _, rule := range s.rules {
		if rule.OriginCountry == origin && rule.DestinationCountry == destination {
			return ComplianceResult{Rule: &rule, Message: ""}
		}
	}

	// 2. ANY Origin + Exact Destination
	for _, rule := range s.rules {
		if rule.OriginCountry == "ANY" && rule.DestinationCountry == destination {
			return ComplianceResult{Rule: &rule, Message: ""}
		}
	}

	// 3. Exact Origin + ANY Destination
	for _, rule := range s.rules {
		if rule.OriginCountry == origin && rule.DestinationCountry == "ANY" {
			return ComplianceResult{Rule: &rule, Message: ""}
		}
	}

	// 4. Fallback (No match)
	return ComplianceResult{
		Rule: &ComplianceRule{
			OriginCountry:      origin,
			DestinationCountry: destination,
			RequiredVaultSlots: []string{},
			AdvisoryNotes:      []string{},
			SpecialNote:        "",
		},
		Message: "No specific compliance rules found for this trade lane in the Aetra database. Consult your licensed freight forwarder for destination country requirements.",
	}
}
