package utils

import (
	"strings"
)

// RegulatoryRegime defines whether standard SDoC is sufficient or third-party is mandatory
type RegulatoryRegime string

const (
	RegimeStandardSDoC        RegulatoryRegime = "STANDARD_SDOC"
	RegimeMandatoryThirdParty RegulatoryRegime = "MANDATORY_THIRD_PARTY"
)

// RegulatoryRule holds the compliance policy for a destination country
type RegulatoryRule struct {
	CountryCode        string           `json:"country_code"`
	CountryName        string           `json:"country_name"`
	Regime             RegulatoryRegime `json:"regime"`
	ProgramName        string           `json:"program_name"`
	AlertMessage       string           `json:"alert_message"`
	MandatoryBody      string           `json:"mandatory_body"`
	RequiresLicenseRef bool             `json:"requires_license_ref"`
}

// regulatoryMatrix is the single source of truth (SSOT) mapping destination countries to import conformity schemes.
var regulatoryMatrix = map[string]RegulatoryRule{
	// =========================================================================
	// 1. MIDDLE EAST & ARAB LEAGUE (GCC & MENA)
	// =========================================================================
	"SA": {
		CountryCode:        "SA",
		CountryName:        "Saudi Arabia",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "SABER / SASO Certification",
		AlertMessage:       "Saudi Customs mandates a SABER Shipment Certificate of Conformity (SCoC) via SASO-approved certification bodies for customs release.",
		MandatoryBody:      "SASO / SABER Approved Body (e.g. Intertek, SGS, TUV)",
		RequiresLicenseRef: true,
	},
	"AE": {
		CountryCode:        "AE",
		CountryName:        "United Arab Emirates",
		Regime:             RegimeStandardSDoC,
		ProgramName:        "MoIAT / ECAS (Emirates Conformity Assessment Scheme)",
		AlertMessage:       "Mandatory MoIAT/ECAS Certificate of Conformity for regulated electrical, chemical, cosmetic & automotive products; general food & commodities accept ISO/IEC 17050-1 SDoC under Dubai Municipality (FIRS) / ADAFSA.",
		MandatoryBody:      "MoIAT / Approved Conformity Assessment Body (e.g. SGS, Intertek, RINA)",
		RequiresLicenseRef: true,
	},
	"KW": {
		CountryCode:        "KW",
		CountryName:        "Kuwait",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "KUCAS (Kuwait Conformity Assurance Scheme)",
		AlertMessage:       "Public Authority for Industry (PAI) mandates a Technical Inspection Report (TIR) from an approved body.",
		MandatoryBody:      "PAI Approved Inspection Agency",
		RequiresLicenseRef: true,
	},
	"QA": {
		CountryCode:        "QA",
		CountryName:        "Qatar",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "QGOS Mandatory Conformity Scheme",
		AlertMessage:       "Qatar General Organization for Standardization mandates an approved CoC from authorized inspection partners.",
		MandatoryBody:      "QGOS Accredited Body",
		RequiresLicenseRef: true,
	},
	"OM": {
		CountryCode:        "OM",
		CountryName:        "Oman",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "DGSM / GSO Conformity Scheme",
		AlertMessage:       "Oman Directorate General for Specifications and Measurements mandates conformity certificates under GSO technical regulations.",
		MandatoryBody:      "DGSM Designated Inspection Body",
		RequiresLicenseRef: true,
	},
	"BH": {
		CountryCode:        "BH",
		CountryName:        "Bahrain",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "BTMD / GSO Conformity Verification",
		AlertMessage:       "Bahrain Testing and Metrology Directorate requires conformity verification under GSO regulations for regulated imports.",
		MandatoryBody:      "BTMD Accredited Inspection Body",
		RequiresLicenseRef: true,
	},
	"EG": {
		CountryCode:        "EG",
		CountryName:        "Egypt",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "GOEIC Pre-Shipment Inspection (Decree 43/2016)",
		AlertMessage:       "Egyptian General Organization for Export and Import Control (GOEIC) requires factory registration and inspection certificates for clearance.",
		MandatoryBody:      "GOEIC Accredited Body (TUV, SGS, BV)",
		RequiresLicenseRef: true,
	},
	"IQ": {
		CountryCode:        "IQ",
		CountryName:        "Iraq",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "COSQC / ICIGI Mandatory Pre-Inspection",
		AlertMessage:       "Central Organization for Standardization and Quality Control (COSQC) mandates a Pre-Inspection, Testing & Certification (ICIGI) Certificate of Conformity.",
		MandatoryBody:      "COSQC Authorized Agency (Bureau Veritas, Intertek, TUV)",
		RequiresLicenseRef: true,
	},
	"DZ": {
		CountryCode:        "DZ",
		CountryName:        "Algeria",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "Certificat de Contrôle de Qualité (CACQE)",
		AlertMessage:       "Algerian Ministry of Commerce mandates a Certificate of Quality Control issued by an accredited inspection body.",
		MandatoryBody:      "Accredited Inspection Agency",
		RequiresLicenseRef: true,
	},
	"MA": {
		CountryCode:        "MA",
		CountryName:        "Morocco",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "MICEVN Verification of Conformity (Law 24-09)",
		AlertMessage:       "Ministry of Industry and Trade mandates a Verification of Conformity (VoC) certificate issued by authorized inspection bodies.",
		MandatoryBody:      "Authorized VoC Body (Applus+, Bureau Veritas, TUV Rheinland)",
		RequiresLicenseRef: true,
	},
	"TN": {
		CountryCode:        "TN",
		CountryName:        "Tunisia",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "DGD Technical Inspection Certificate",
		AlertMessage:       "Tunisian Customs (DGD) mandates technical inspection and quality conformity certificates for regulated consumer imports.",
		MandatoryBody:      "Accredited Inspection Body",
		RequiresLicenseRef: true,
	},
	"LY": {
		CountryCode:        "LY",
		CountryName:        "Libya",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "Central Bank of Libya Pre-Shipment Inspection",
		AlertMessage:       "Central Bank of Libya requires a Pre-Shipment Certificate of Inspection for all commercial Letter of Credit payments.",
		MandatoryBody:      "Central Bank Accredited Inspection Body",
		RequiresLicenseRef: true,
	},
	"LB": {
		CountryCode:        "LB",
		CountryName:        "Lebanon",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "LIBNOR Conformity Assessment Scheme",
		AlertMessage:       "Lebanese Standards Institution (LIBNOR) mandates conformity certificates for regulated industrial and food imports.",
		MandatoryBody:      "LIBNOR Recognized Testing Body",
		RequiresLicenseRef: true,
	},
	"JO": {
		CountryCode:        "JO",
		CountryName:        "Jordan",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "JSMO Verification of Conformity",
		AlertMessage:       "Jordan Standards and Metrology Organization (JSMO) mandates pre-shipment verification and conformity certificates.",
		MandatoryBody:      "JSMO Approved Inspection Agency",
		RequiresLicenseRef: true,
	},
	"YE": {
		CountryCode:        "YE",
		CountryName:        "Yemen",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "YSMO Pre-Shipment Verification",
		AlertMessage:       "Yemen Standardization, Metrology and Quality Control Organization mandates conformity inspection for commercial consignments.",
		MandatoryBody:      "YSMO Accredited Agency",
		RequiresLicenseRef: true,
	},
	"SD": {
		CountryCode:        "SD",
		CountryName:        "Sudan",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "SSMO Pre-Shipment Inspection",
		AlertMessage:       "Sudanese Standards and Metrology Organization mandates an official Certificate of Inspection prior to customs clearance.",
		MandatoryBody:      "SSMO Authorized Agency",
		RequiresLicenseRef: true,
	},

	// =========================================================================
	// 2. SUB-SAHARAN AFRICA (PVoC & CBCA PROGRAMS)
	// =========================================================================
	"NG": {
		CountryCode:        "NG",
		CountryName:        "Nigeria",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "SONCAP (Standards Organisation of Nigeria Conformity Assessment)",
		AlertMessage:       "Nigeria Customs Service mandates a SONCAP Certificate (SC) issued by approved inspection agencies prior to import clearance.",
		MandatoryBody:      "SONCAP Authorized Body (SGS, Intertek, Cotecna, CCIC)",
		RequiresLicenseRef: true,
	},
	"KE": {
		CountryCode:        "KE",
		CountryName:        "Kenya",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "KEBS PVoC (Pre-Export Verification of Conformity)",
		AlertMessage:       "Kenya Bureau of Standards (KEBS) mandates a Certificate of Conformity (CoC) under the PVoC program for all regulated goods.",
		MandatoryBody:      "KEBS PVoC Agent (SGS, Bureau Veritas, Intertek)",
		RequiresLicenseRef: true,
	},
	"UG": {
		CountryCode:        "UG",
		CountryName:        "Uganda",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "UNBS PVoC",
		AlertMessage:       "Uganda National Bureau of Standards (UNBS) mandates a PVoC Certificate of Conformity prior to shipment arrival.",
		MandatoryBody:      "UNBS PVoC Agent",
		RequiresLicenseRef: true,
	},
	"TZ": {
		CountryCode:        "TZ",
		CountryName:        "Tanzania",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "TBS PVoC",
		AlertMessage:       "Tanzania Bureau of Standards (TBS) requires a Pre-Shipment Verification of Conformity (PVoC) certificate.",
		MandatoryBody:      "TBS PVoC Agent",
		RequiresLicenseRef: true,
	},
	"ET": {
		CountryCode:        "ET",
		CountryName:        "Ethiopia",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "ECAE Mandatory Pre-Shipment Inspection",
		AlertMessage:       "Ministry of Trade and Industry / Ethiopian Conformity Assessment Enterprise requires mandatory pre-shipment inspection certificates.",
		MandatoryBody:      "ECAE Authorized Body (Intertek, SGS, BV)",
		RequiresLicenseRef: true,
	},
	"GH": {
		CountryCode:        "GH",
		CountryName:        "Ghana",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "GSA EasyPass / PVoC",
		AlertMessage:       "Ghana Standards Authority (GSA) mandates an EasyPass Certificate of Conformity for regulated imports.",
		MandatoryBody:      "GSA Designated Body (Bureau Veritas, Intertek)",
		RequiresLicenseRef: true,
	},
	"CI": {
		CountryCode:        "CI",
		CountryName:        "Ivory Coast",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "VOC (Vérification de la Conformité)",
		AlertMessage:       "Ministry of Commerce mandates a Certificate of Conformity (VoC) for regulated consignments exceeding threshold.",
		MandatoryBody:      "Cote d'Ivoire Authorized Body (SGS, BV, Cotecna, Intertek)",
		RequiresLicenseRef: true,
	},
	"CM": {
		CountryCode:        "CM",
		CountryName:        "Cameroon",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "PECAE (Pre-Shipment Conformity Assessment)",
		AlertMessage:       "Agence des Normes et de la Qualité (ANOR) mandates a PECAE Certificate of Conformity prior to customs release.",
		MandatoryBody:      "ANOR Authorized Agency (Intertek, SGS)",
		RequiresLicenseRef: true,
	},
	"GA": {
		CountryCode:        "GA",
		CountryName:        "Gabon",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "PROGEC (Programme Gabonais d'Evaluation de la Conformité)",
		AlertMessage:       "AGANOR mandates a PROGEC Certificate of Conformity for all regulated imports.",
		MandatoryBody:      "AGANOR Appointed Agency (Intertek, SGS)",
		RequiresLicenseRef: true,
	},
	"SS": {
		CountryCode:        "SS",
		CountryName:        "South Sudan",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "SSBS PVoC",
		AlertMessage:       "South Sudan National Bureau of Standards mandates a PVoC Certificate of Conformity.",
		MandatoryBody:      "SSBS Authorized Inspection Body",
		RequiresLicenseRef: true,
	},
	"ZW": {
		CountryCode:        "ZW",
		CountryName:        "Zimbabwe",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "CBCA (Consignment Based Conformity Assessment)",
		AlertMessage:       "Ministry of Industry and Commerce mandates a CBCA Certificate of Conformity issued by Bureau Veritas prior to shipment.",
		MandatoryBody:      "Bureau Veritas / Authorized CBCA Partner",
		RequiresLicenseRef: true,
	},
	"BW": {
		CountryCode:        "BW",
		CountryName:        "Botswana",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "BOBS SIIR (Standards Import Inspection Regulations)",
		AlertMessage:       "Botswana Bureau of Standards (BOBS) mandates conformity verification for prescribed products.",
		MandatoryBody:      "BOBS Designated Inspection Body",
		RequiresLicenseRef: true,
	},
	"ZM": {
		CountryCode:        "ZM",
		CountryName:        "Zambia",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "ZABS Import Quality Monitoring",
		AlertMessage:       "Zambia Bureau of Standards (ZABS) mandates pre-export conformity inspection for regulated goods.",
		MandatoryBody:      "ZABS Appointed Inspection Agency",
		RequiresLicenseRef: true,
	},
	"RW": {
		CountryCode:        "RW",
		CountryName:        "Rwanda",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "RSB PVoC",
		AlertMessage:       "Rwanda Standards Board mandates a Pre-Export Verification of Conformity Certificate for regulated commodities.",
		MandatoryBody:      "RSB Designated Agency",
		RequiresLicenseRef: true,
	},
	"BI": {
		CountryCode:        "BI",
		CountryName:        "Burundi",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "BBN Pre-Shipment Verification",
		AlertMessage:       "Bureau Burundais de Normalisation (BBN) requires conformity assessment on import consignments.",
		MandatoryBody:      "BBN Authorized Body",
		RequiresLicenseRef: true,
	},
	"CD": {
		CountryCode:        "CD",
		CountryName:        "DR Congo",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "OCC (Office Congolais de Contrôle) PVoC",
		AlertMessage:       "Office Congolais de Contrôle mandates a Certificate of Verification (Attestation de Vérification) prior to import.",
		MandatoryBody:      "OCC Appointed Inspection Agency (Bivac/BV)",
		RequiresLicenseRef: true,
	},
	"CG": {
		CountryCode:        "CG",
		CountryName:        "Republic of the Congo",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "OCC Import Conformity Scheme",
		AlertMessage:       "Congolese customs requires pre-shipment inspection verification for commercial imports.",
		MandatoryBody:      "Accredited Inspection Agency",
		RequiresLicenseRef: true,
	},
	"AO": {
		CountryCode:        "AO",
		CountryName:        "Angola",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "IANORQ / ARC Pre-Shipment Inspection",
		AlertMessage:       "Instituto Angolano de Normalização e Qualidade mandates quality inspection certificates for commercial cargo.",
		MandatoryBody:      "Accredited Inspection Agency",
		RequiresLicenseRef: true,
	},
	"MZ": {
		CountryCode:        "MZ",
		CountryName:        "Mozambique",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "INNOQ Pre-Shipment Inspection",
		AlertMessage:       "Instituto Nacional de Normalização e Qualidade requires mandatory quality inspection on regulated consignments.",
		MandatoryBody:      "INNOQ Appointed Inspection Agency (Intertek)",
		RequiresLicenseRef: true,
	},
	"SN": {
		CountryCode:        "SN",
		CountryName:        "Senegal",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "PVA (Programme de Vérification des Importations)",
		AlertMessage:       "Direction du Commerce Extérieur mandates inspection certificates under the import verification program.",
		MandatoryBody:      "Authorized Inspection Agency (Cotecna)",
		RequiresLicenseRef: true,
	},

	// =========================================================================
	// 3. ASIA-PACIFIC REGULATED REGIMES
	// =========================================================================
	"CN": {
		CountryCode:        "CN",
		CountryName:        "China",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "CCC (China Compulsory Certification)",
		AlertMessage:       "China Customs mandates CCC certification for regulated electrical, automotive, and safety categories.",
		MandatoryBody:      "CNCA Designated Certification Body",
		RequiresLicenseRef: true,
	},
	"IN": {
		CountryCode:        "IN",
		CountryName:        "India",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "BIS / QCO (Bureau of Indian Standards)",
		AlertMessage:       "Items under Quality Control Orders (QCO) require mandatory BIS license/registration (ISI Mark / CRS) before customs clearance.",
		MandatoryBody:      "Bureau of Indian Standards (BIS)",
		RequiresLicenseRef: true,
	},
	"ID": {
		CountryCode:        "ID",
		CountryName:        "Indonesia",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "SNI (Standar Nasional Indonesia) / BPOM",
		AlertMessage:       "Ministry of Trade mandates SNI mark certification from accredited LSPro bodies for regulated goods.",
		MandatoryBody:      "BSN / LSPro Accredited Certification Body",
		RequiresLicenseRef: true,
	},
	"PH": {
		CountryCode:        "PH",
		CountryName:        "Philippines",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "DTI-BPS (Bureau of Philippine Standards) PS / ICC",
		AlertMessage:       "Department of Trade and Industry mandates PS License or Import Commodity Clearance (ICC) for regulated products.",
		MandatoryBody:      "DTI-BPS Accredited Inspection Agency",
		RequiresLicenseRef: true,
	},
	"MY": {
		CountryCode:        "MY",
		CountryName:        "Malaysia",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "SIRIM QAS Mandatory Certification",
		AlertMessage:       "Royal Malaysian Customs mandates SIRIM Certificate of Approval (CoA) for regulated electrical, iron, steel, and consumer goods.",
		MandatoryBody:      "SIRIM QAS International",
		RequiresLicenseRef: true,
	},
	"VN": {
		CountryCode:        "VN",
		CountryName:        "Vietnam",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "CR Mark / STAMEQ Mandatory Inspection",
		AlertMessage:       "Directorate for Standards, Metrology and Quality mandates state quality inspection and CR mark certification for regulated goods.",
		MandatoryBody:      "STAMEQ Designated Certification Organization",
		RequiresLicenseRef: true,
	},
	"TH": {
		CountryCode:        "TH",
		CountryName:        "Thailand",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "TISI (Thai Industrial Standards Institute)",
		AlertMessage:       "Thai Customs mandates TISI license and mark for 140+ regulated consumer, electrical, and building product standards.",
		MandatoryBody:      "Thai Industrial Standards Institute (TISI)",
		RequiresLicenseRef: true,
	},
	"JP": {
		CountryCode:        "JP",
		CountryName:        "Japan",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "PSE / PSC / JIS Mandatory Schemes",
		AlertMessage:       "METI mandates PSE Diamond mark (third-party registered body) for Category A electrical goods; Circle mark SDoC for Category B.",
		MandatoryBody:      "METI Registered Conformity Assessment Body",
		RequiresLicenseRef: true,
	},
	"KR": {
		CountryCode:        "KR",
		CountryName:        "South Korea",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "KC (Korea Certification)",
		AlertMessage:       "Korean Agency for Technology and Standards mandates KC Safety Certification via accredited testing laboratories.",
		MandatoryBody:      "KATS Accredited Certification Body (KTL, KTC, KCL)",
		RequiresLicenseRef: true,
	},
	"TW": {
		CountryCode:        "TW",
		CountryName:        "Taiwan",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "BSMI Mandatory Certification",
		AlertMessage:       "Bureau of Standards, Metrology and Inspection mandates RPC or Type Approval for regulated electrical and mechanical goods.",
		MandatoryBody:      "BSMI Recognized Inspection Body",
		RequiresLicenseRef: true,
	},
	"PK": {
		CountryCode:        "PK",
		CountryName:        "Pakistan",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "PSQCA Mandatory Certification",
		AlertMessage:       "Pakistan Standards and Quality Control Authority mandates certification for items on the compulsory import certification list.",
		MandatoryBody:      "PSQCA Accredited Inspection Body",
		RequiresLicenseRef: true,
	},
	"BD": {
		CountryCode:        "BD",
		CountryName:        "Bangladesh",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "BSTI Mandatory Quality Certification",
		AlertMessage:       "Bangladesh Standards and Testing Institution mandates clearance certificate for 200+ regulated import items.",
		MandatoryBody:      "BSTI Recognized Testing Laboratory",
		RequiresLicenseRef: true,
	},

	// =========================================================================
	// 4. EURASIA & CIS (EURASIAN ECONOMIC UNION - EAEU)
	// =========================================================================
	"RU": {
		CountryCode:        "RU",
		CountryName:        "Russia",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "EAC (Eurasian Conformity) / GOST-R TR CU",
		AlertMessage:       "Russian Federal Customs Service mandates EAC Certificate or Declaration under Technical Regulations of the Customs Union.",
		MandatoryBody:      "EAEU Accredited Certification Body",
		RequiresLicenseRef: true,
	},
	"BY": {
		CountryCode:        "BY",
		CountryName:        "Belarus",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "EAC / BellST Conformity",
		AlertMessage:       "Belarus State Committee for Standardization mandates EAC certificate for goods covered under EAEU technical regulations.",
		MandatoryBody:      "EAEU Accredited Certification Body",
		RequiresLicenseRef: true,
	},
	"KZ": {
		CountryCode:        "KZ",
		CountryName:        "Kazakhstan",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "EAC / KazStandard Conformity",
		AlertMessage:       "Kazakhstan Customs mandates EAC Certificate of Conformity for regulated consignments.",
		MandatoryBody:      "KazStandard / EAEU Accredited Body",
		RequiresLicenseRef: true,
	},
	"AM": {
		CountryCode:        "AM",
		CountryName:        "Armenia",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "EAC Conformity Scheme",
		AlertMessage:       "Armenian Customs mandates EAC conformity verification under unified EAEU technical regulations.",
		MandatoryBody:      "EAEU Accredited Body",
		RequiresLicenseRef: true,
	},
	"KG": {
		CountryCode:        "KG",
		CountryName:        "Kyrgyzstan",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "EAC Conformity Scheme",
		AlertMessage:       "Kyrgyz Republic mandates EAC certificate under EAEU technical regulations.",
		MandatoryBody:      "EAEU Accredited Body",
		RequiresLicenseRef: true,
	},
	"UZ": {
		CountryCode:        "UZ",
		CountryName:        "Uzbekistan",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "UzStandard Mandatory Conformity",
		AlertMessage:       "Uzbek Agency for Technical Regulation mandates national Certificate of Conformity on mandatory product lists.",
		MandatoryBody:      "UzStandard Accredited Agency",
		RequiresLicenseRef: true,
	},
	"AZ": {
		CountryCode:        "AZ",
		CountryName:        "Azerbaijan",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "AZS National Certification",
		AlertMessage:       "State Committee for Standardization mandates AZS conformity certificate for imported goods.",
		MandatoryBody:      "AZS Accredited Body",
		RequiresLicenseRef: true,
	},

	// =========================================================================
	// 5. LATIN AMERICA
	// =========================================================================
	"MX": {
		CountryCode:        "MX",
		CountryName:        "Mexico",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "NOM (Normas Oficiales Mexicanas)",
		AlertMessage:       "Mexico Customs mandates Certificate of Compliance with applicable NOM standards issued by accredited Organismo de Certificación.",
		MandatoryBody:      "EMA Accredited Certification Body (NYCE, ANCE)",
		RequiresLicenseRef: true,
	},
	"BR": {
		CountryCode:        "BR",
		CountryName:        "Brazil",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "INMETRO Mandatory Certification",
		AlertMessage:       "Receita Federal mandates INMETRO certificate issued by accredited Organismo de Certificação Designado (OCD).",
		MandatoryBody:      "INMETRO Accredited Body",
		RequiresLicenseRef: true,
	},
	"AR": {
		CountryCode:        "AR",
		CountryName:        "Argentina",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "IRAM / S-Mark Safety Certification",
		AlertMessage:       "Secretaría de Comercio mandates S-Mark safety certification for electrical, steel, toy, and personal protection imports.",
		MandatoryBody:      "OAA Accredited Certification Body (IRAM, TUV)",
		RequiresLicenseRef: true,
	},
	"CO": {
		CountryCode:        "CO",
		CountryName:        "Colombia",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "RETIE / SIC Technical Regulations",
		AlertMessage:       "Superintendencia de Industria y Comercio mandates RETIE certificate for electrical goods and technical certificates for regulated lines.",
		MandatoryBody:      "ONAC Accredited Certification Body",
		RequiresLicenseRef: true,
	},
	"CL": {
		CountryCode:        "CL",
		CountryName:        "Chile",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "SEC Mandatory Certification",
		AlertMessage:       "Superintendencia de Electricidad y Combustibles mandates SEC QR certification for electrical and fuel-operated products.",
		MandatoryBody:      "SEC Authorized Certification Body",
		RequiresLicenseRef: true,
	},
	"PE": {
		CountryCode:        "PE",
		CountryName:        "Peru",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "INACAL / DIGESA Mandatory Quality Verification",
		AlertMessage:       "SUNAT Customs mandates technical sanitary registration (DIGESA/DIGEMID) or INACAL conformity for regulated commodities.",
		MandatoryBody:      "INACAL Accredited Organization",
		RequiresLicenseRef: true,
	},
	"EC": {
		CountryCode:        "EC",
		CountryName:        "Ecuador",
		Regime:             RegimeMandatoryThirdParty,
		ProgramName:        "INEN Pre-Shipment Conformity",
		AlertMessage:       "Servicio Ecuatoriano de Normalización (INEN) mandates Certificate of Conformity (1b/1a) prior to import clearance.",
		MandatoryBody:      "SAE Accredited Inspection Agency",
		RequiresLicenseRef: true,
	},

	// =========================================================================
	// 6. OPEN & HYBRID TRADE REGIMES (G7 / EU / WESTERN FLOWS)
	// =========================================================================
	"US": {
		CountryCode:        "US",
		CountryName:        "United States",
		Regime:             RegimeStandardSDoC,
		ProgramName:        "ISO/IEC 17050-1 SDoC / FCC & FDA Regulatory Alignment",
		AlertMessage:       "US Customs (CBP) accepts Manufacturer SDoC under ISO/IEC 17050-1 for general trade; FCC Part 15 SDoC accepted for digital apparatus; FDA FSVP records required for food.",
		MandatoryBody:      "In-House Quality Assurance / Manufacturer",
		RequiresLicenseRef: false,
	},
	"CA": {
		CountryCode:        "CA",
		CountryName:        "Canada",
		Regime:             RegimeStandardSDoC,
		ProgramName:        "ISO/IEC 17050-1 SDoC / ISED & Health Canada Alignment",
		AlertMessage:       "CBSA accepts Manufacturer's SDoC for general commercial trade; ISED compliance declaration for radio/IT equipment.",
		MandatoryBody:      "In-House Quality Assurance / Manufacturer",
		RequiresLicenseRef: false,
	},
	"GB": {
		CountryCode:        "GB",
		CountryName:        "United Kingdom",
		Regime:             RegimeStandardSDoC,
		ProgramName:        "UKCA / ISO/IEC 17050-1 SDoC",
		AlertMessage:       "UK Customs accepts Manufacturer UKCA Declaration of Conformity for low-risk goods; UK Approved Body mandatory for Annex IV high-risk products.",
		MandatoryBody:      "In-House Quality Assurance / Manufacturer",
		RequiresLicenseRef: false,
	},
	"DE": {
		CountryCode:        "DE",
		CountryName:        "Germany",
		Regime:             RegimeStandardSDoC,
		ProgramName:        "CE Marking / ISO/IEC 17050-1 EU SDoC",
		AlertMessage:       "EU Customs accepts Manufacturer EU Declaration of Conformity (CE) for low-risk goods under applicable directives; Notified Body required for Annex IV high risk.",
		MandatoryBody:      "In-House Quality Assurance / Manufacturer",
		RequiresLicenseRef: false,
	},
	"FR": {
		CountryCode:        "FR",
		CountryName:        "France",
		Regime:             RegimeStandardSDoC,
		ProgramName:        "CE Marking / ISO/IEC 17050-1 EU SDoC",
		AlertMessage:       "EU Customs accepts Manufacturer EU Declaration of Conformity (CE) for general commercial goods.",
		MandatoryBody:      "In-House Quality Assurance / Manufacturer",
		RequiresLicenseRef: false,
	},
	"IT": {
		CountryCode:        "IT",
		CountryName:        "Italy",
		Regime:             RegimeStandardSDoC,
		ProgramName:        "CE Marking / ISO/IEC 17050-1 EU SDoC",
		AlertMessage:       "EU Customs accepts Manufacturer EU Declaration of Conformity (CE) for general commercial goods.",
		MandatoryBody:      "In-House Quality Assurance / Manufacturer",
		RequiresLicenseRef: false,
	},
	"NL": {
		CountryCode:        "NL",
		CountryName:        "Netherlands",
		Regime:             RegimeStandardSDoC,
		ProgramName:        "CE Marking / ISO/IEC 17050-1 EU SDoC",
		AlertMessage:       "EU Customs accepts Manufacturer EU Declaration of Conformity (CE) for general commercial goods.",
		MandatoryBody:      "In-House Quality Assurance / Manufacturer",
		RequiresLicenseRef: false,
	},
	"ES": {
		CountryCode:        "ES",
		CountryName:        "Spain",
		Regime:             RegimeStandardSDoC,
		ProgramName:        "CE Marking / ISO/IEC 17050-1 EU SDoC",
		AlertMessage:       "EU Customs accepts Manufacturer EU Declaration of Conformity (CE) for general commercial goods.",
		MandatoryBody:      "In-House Quality Assurance / Manufacturer",
		RequiresLicenseRef: false,
	},
	"AU": {
		CountryCode:        "AU",
		CountryName:        "Australia",
		Regime:             RegimeStandardSDoC,
		ProgramName:        "RCM / ISO/IEC 17050-1 SDoC",
		AlertMessage:       "Australian Border Force accepts Manufacturer SDoC with RCM mark for Level 1/2 consumer and electrical goods.",
		MandatoryBody:      "In-House Quality Assurance / Manufacturer",
		RequiresLicenseRef: false,
	},
	"NZ": {
		CountryCode:        "NZ",
		CountryName:        "New Zealand",
		Regime:             RegimeStandardSDoC,
		ProgramName:        "RCM / ISO/IEC 17050-1 SDoC",
		AlertMessage:       "New Zealand Customs accepts Manufacturer SDoC for general commercial trade under RSM / WorkSafe rules.",
		MandatoryBody:      "In-House Quality Assurance / Manufacturer",
		RequiresLicenseRef: false,
	},
	"SG": {
		CountryCode:        "SG",
		CountryName:        "Singapore",
		Regime:             RegimeStandardSDoC,
		ProgramName:        "Enterprise Singapore / ISO 17050-1 SDoC",
		AlertMessage:       "Singapore Customs accepts Manufacturer SDoC for general trade; Safety Mark required for Controlled Goods.",
		MandatoryBody:      "In-House Quality Assurance / Manufacturer",
		RequiresLicenseRef: false,
	},
	"HK": {
		CountryCode:        "HK",
		CountryName:        "Hong Kong",
		Regime:             RegimeStandardSDoC,
		ProgramName:        "EMSD / ISO 17050-1 SDoC",
		AlertMessage:       "Hong Kong Customs accepts Manufacturer SDoC for standard commercial consignments.",
		MandatoryBody:      "In-House Quality Assurance / Manufacturer",
		RequiresLicenseRef: false,
	},
}

// GetRegulatoryRequirement performs an O(1) lookup for destination country compliance rules.
func GetRegulatoryRequirement(destinationCountry string) RegulatoryRule {
	dest := strings.ToUpper(strings.TrimSpace(destinationCountry))
	if rule, exists := regulatoryMatrix[dest]; exists {
		return rule
	}

	// Dynamic fallback for any unlisted EU country (BE, PL, AT, SE, DK, FI, IE, PT, GR, RO, CZ, HU)
	if IsEUCountry(dest) {
		return RegulatoryRule{
			CountryCode:        dest,
			CountryName:        GetCountryName(dest),
			Regime:             RegimeStandardSDoC,
			ProgramName:        "CE Marking / ISO/IEC 17050-1 EU SDoC",
			AlertMessage:       "EU Customs accepts Manufacturer EU Declaration of Conformity (CE) for low-risk goods under Union Customs Code.",
			MandatoryBody:      "In-House Quality Assurance / Manufacturer",
			RequiresLicenseRef: false,
		}
	}

	// Default open trade fallback
	countryName := GetCountryName(dest)
	if countryName == "" {
		countryName = dest
	}

	return RegulatoryRule{
		CountryCode:        dest,
		CountryName:        countryName,
		Regime:             RegimeStandardSDoC,
		ProgramName:        "ISO/IEC 17050-1 Standard Supplier's Declaration",
		AlertMessage:       "Standard Supplier's Declaration of Conformity is universally accepted for general commercial trade and bank L/C presentation under WTO TBT rules.",
		MandatoryBody:      "In-House Quality Assurance / Manufacturer",
		RequiresLicenseRef: false,
	}
}

// IsEUCountry checks if country code belongs to the European Union
func IsEUCountry(countryCode string) bool {
	euCodes := map[string]bool{
		"AT": true, "BE": true, "BG": true, "HR": true, "CY": true, "CZ": true,
		"DK": true, "EE": true, "FI": true, "FR": true, "DE": true, "GR": true,
		"HU": true, "IE": true, "IT": true, "LV": true, "LT": true, "LU": true,
		"MT": true, "NL": true, "PL": true, "PT": true, "RO": true, "SK": true,
		"SI": true, "ES": true, "SE": true,
	}
	return euCodes[countryCode]
}
