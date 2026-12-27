package service

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

type countryKybSpec struct {
	TaxLabel       string
	RegLabel       string
	TaxPlaceholder string
	RegPlaceholder string
	RegistryName   string
	RegistryURL    string
	AppendOrgQuery bool
	Pattern        *regexp.Regexp
	ValidNote      string
	InvalidNote    string
}

var (
	reUaeTrn      = regexp.MustCompile(`^100\d{12}$`)
	reSaudiVat    = regexp.MustCompile(`^3\d{13}3$`)
	reIndiaGstin  = regexp.MustCompile(`^\d{2}[A-Z]{5}\d{4}[A-Z][1-9A-Z]Z[0-9A-Z]$`)
	reUsEin       = regexp.MustCompile(`^\d{2}-?\d{7}$`)
	reGbVatOrEori = regexp.MustCompile(`^(GB)?(\d{9}|\d{12}|\d{15}|GD\d{3}|HA\d{3})$`)
	reSgUen       = regexp.MustCompile(`^(\d{8,9}[A-Z]|[TS]\d{2}[A-Z]{2}\d{4}[A-Z])$`)
	reAuAbn       = regexp.MustCompile(`^\d{11}$`)
	reCaBn        = regexp.MustCompile(`^\d{9}(RT\d{4}|RC\d{4}|RM\d{4})?$`)
	reNzGst       = regexp.MustCompile(`^\d{8,9}$|^\d{13}$`)
	reChUid       = regexp.MustCompile(`^CHE-?\d{3}\.?\d{3}\.?\d{3}(MWST|TVA|IVA)?$`)
	reNoOrg       = regexp.MustCompile(`^(NO)?\d{9}(MVA)?$`)
	reCnUscc      = regexp.MustCompile(`^[0-9A-HJ-NPQRTUWXY]{2}\d{6}[0-9A-HJ-NPQRTUWXY]{10}$`)
	reHkBrn       = regexp.MustCompile(`^\d{8}$`)
	reJpCorp      = regexp.MustCompile(`^T?\d{13}$`)
	reKrBrn       = regexp.MustCompile(`^\d{3}-?\d{2}-?\d{5}$`)
	reBrCnpj      = regexp.MustCompile(`^\d{2}\.?\d{3}\.?\d{3}/?\d{4}-?\d{2}$|^\d{14}$`)
	reMxRfc       = regexp.MustCompile(`^[A-ZÑ&]{3,4}\d{6}[A-Z0-9]{3}$`)
	reZaVat       = regexp.MustCompile(`^4\d{9}$|^\d{10}$`)
	reTrVkn       = regexp.MustCompile(`^\d{10}$`)
	reKePin       = regexp.MustCompile(`^[AP]\d{9}[A-Z]$`)
	reThTin       = regexp.MustCompile(`^\d{13}$`)
	reIdNpwp      = regexp.MustCompile(`^\d{15,16}$`)
	reVnMst       = regexp.MustCompile(`^\d{10}(-?\d{3})?$`)
	rePhTin       = regexp.MustCompile(`^\d{3}-?\d{3}-?\d{3}(-?\d{3,5})?$`)
	reBdBin       = regexp.MustCompile(`^\d{9}(-\d{4})?$|^\d{13}$`)
	reNgTin       = regexp.MustCompile(`^\d{8,12}(-\d{4})?$`)
	reEgTrn       = regexp.MustCompile(`^\d{9}$`)
	reArCuit      = regexp.MustCompile(`^\d{2}-?\d{8}-?\d$`)
	rePeRuc       = regexp.MustCompile(`^(10|15|17|20)\d{9}$`)
	reCoNit       = regexp.MustCompile(`^\d{9,10}(-\d)?$`)
	reClRut       = regexp.MustCompile(`^\d{7,8}-?[\dK]$`)
	reMaIce       = regexp.MustCompile(`^\d{15}$`)
)

var euCountryVatNames = map[string]string{
	"AT": "Austria UID (VAT)",
	"BE": "Belgium TVA / BTW (VAT)",
	"BG": "Bulgaria VAT / EIK",
	"HR": "Croatia OIB / VAT",
	"CY": "Cyprus VAT",
	"CZ": "Czech DIČ / VAT",
	"DK": "Denmark CVR / VAT",
	"EE": "Estonia KMKR / VAT",
	"FI": "Finland ALV / Y-tunnus",
	"FR": "France TVA / VAT",
	"DE": "Germany USt-IdNr (VAT)",
	"GR": "Greece AFM / VAT",
	"HU": "Hungary Adószám / VAT",
	"IE": "Ireland VAT No",
	"IT": "Italy Partita IVA",
	"LV": "Latvia PVN / VAT",
	"LT": "Lithuania PVM / VAT",
	"LU": "Luxembourg TVA / VAT",
	"MT": "Malta VAT No",
	"NL": "Netherlands BTW-id (VAT)",
	"PL": "Poland NIP / VAT",
	"PT": "Portugal NIF / VAT",
	"RO": "Romania CUI / VAT",
	"SK": "Slovakia IČ DPH / VAT",
	"SI": "Slovenia DDV / VAT",
	"ES": "Spain NIF / CIF (VAT)",
	"SE": "Sweden Moms / VAT",
}

var detailedCountrySpecs = map[string]countryKybSpec{
	"AE": {
		TaxLabel:       "UAE TRN (Tax No)",
		RegLabel:       "DED / Freezone License No",
		TaxPlaceholder: "e.g. 100234567800003",
		RegPlaceholder: "e.g. CN-1234567",
		RegistryName:   "UAE National Economic Register (NER)",
		RegistryURL:    "https://ner.economy.ae/",
		Pattern:        reUaeTrn,
		ValidNote:      "Valid 15-digit UAE TRN format (100...)",
		InvalidNote:    "UAE TRN must be 15 digits starting with 100 (or enter DED License No)",
	},
	"SA": {
		TaxLabel:       "Saudi ZATCA VAT No",
		RegLabel:       "Commercial Register (CR No)",
		TaxPlaceholder: "e.g. 300000000000003",
		RegPlaceholder: "e.g. 1010123456",
		RegistryName:   "Saudi ZATCA Taxpayer Lookup",
		RegistryURL:    "https://zatca.gov.sa/en/eServices/Pages/TaxpayerLookup.aspx",
		Pattern:        reSaudiVat,
		ValidNote:      "Valid 15-digit Saudi VAT format",
		InvalidNote:    "Saudi VAT must be 15 digits starting and ending with 3",
	},
	"IN": {
		TaxLabel:       "India GSTIN",
		RegLabel:       "CIN / Udyam Reg No",
		TaxPlaceholder: "e.g. 27AAPFU0939F1ZV",
		RegPlaceholder: "e.g. U12345MH2020PTC123456",
		RegistryName:   "GST Taxpayer Registry",
		RegistryURL:    "https://services.gst.gov.in/services/searchtp",
		Pattern:        reIndiaGstin,
		ValidNote:      "Valid 15-character India GSTIN format",
		InvalidNote:    "Expected 15-character India GSTIN (e.g. 27AAPFU0939F1ZV)",
	},
	"US": {
		TaxLabel:       "US EIN / Tax ID",
		RegLabel:       "State Entity / DUNS No",
		TaxPlaceholder: "e.g. 12-3456789",
		RegPlaceholder: "e.g. DE-1234567",
		RegistryName:   "OpenCorporates US Search",
		Pattern:        reUsEin,
		ValidNote:      "Valid 9-digit US EIN format (XX-XXXXXXX)",
		InvalidNote:    "US EIN should be 9 digits (e.g. 12-3456789)",
	},
	"GB": {
		TaxLabel:       "UK VAT / EORI No",
		RegLabel:       "Companies House No",
		TaxPlaceholder: "e.g. GB123456789",
		RegPlaceholder: "e.g. 01234567",
		RegistryName:   "UK Companies House",
		RegistryURL:    "https://find-and-update.company-information.service.gov.uk/search",
		AppendOrgQuery: true,
		Pattern:        reGbVatOrEori,
		ValidNote:      "Valid UK VAT / EORI format",
		InvalidNote:    "Expected UK VAT (9/12 digits) or EORI (GB + 12/15 digits)",
	},
	"SG": {
		TaxLabel:       "Singapore GST / UEN",
		RegLabel:       "ACRA UEN No",
		TaxPlaceholder: "e.g. 201234567A",
		RegPlaceholder: "e.g. 201234567A",
		RegistryName:   "Singapore UEN / ACRA Registry",
		RegistryURL:    "https://www.uen.gov.sg/",
		Pattern:        reSgUen,
		ValidNote:      "Valid Singapore UEN / GST format",
		InvalidNote:    "Expected Singapore UEN (9-10 alphanumeric characters)",
	},
	"AU": {
		TaxLabel:       "Australia ABN / GST",
		RegLabel:       "ACN / ASIC Reg No",
		TaxPlaceholder: "e.g. 51824753556",
		RegPlaceholder: "e.g. 004085616",
		RegistryName:   "Australian Business Register (ABR)",
		RegistryURL:    "https://abr.business.gov.au/",
		Pattern:        reAuAbn,
		ValidNote:      "Valid 11-digit Australian ABN format",
		InvalidNote:    "Australian ABN must be 11 digits (e.g. 51824753556)",
	},
	"CA": {
		TaxLabel:       "Canada BN / GST",
		RegLabel:       "Corporation / Registry No",
		TaxPlaceholder: "e.g. 123456789RT0001",
		RegPlaceholder: "e.g. 1234567-8",
		RegistryName:   "Corporations Canada Registry",
		RegistryURL:    "https://ised-isde.canada.ca/cc/lgcy/fdrlCrpSrch.html",
		Pattern:        reCaBn,
		ValidNote:      "Valid 9-digit Canada Business Number / GST format",
		InvalidNote:    "Expected 9-digit Canada BN (e.g. 123456789 or 123456789RT0001)",
	},
	"NZ": {
		TaxLabel:       "New Zealand GST / NZBN",
		RegLabel:       "Companies Office / NZBN No",
		TaxPlaceholder: "e.g. 9429000000000",
		RegPlaceholder: "e.g. 1234567",
		RegistryName:   "NZ Companies Register",
		RegistryURL:    "https://companies-register.companiesoffice.govt.nz/search/",
		Pattern:        reNzGst,
		ValidNote:      "Valid New Zealand GST / NZBN format",
		InvalidNote:    "Expected 8-9 digit NZ GST or 13-digit NZBN",
	},
	"CH": {
		TaxLabel:       "Switzerland UID / VAT",
		RegLabel:       "Commercial Register (UID)",
		TaxPlaceholder: "e.g. CHE-123.456.789",
		RegPlaceholder: "e.g. CHE-123.456.789",
		RegistryName:   "Swiss Zefix Registry",
		RegistryURL:    "https://www.zefix.ch/en/search/entity/welcome",
		Pattern:        reChUid,
		ValidNote:      "Valid Swiss UID / VAT format",
		InvalidNote:    "Expected Swiss UID starting with CHE (e.g. CHE-123.456.789)",
	},
	"NO": {
		TaxLabel:       "Norway MVA / Org No",
		RegLabel:       "Brønnøysund Org No",
		TaxPlaceholder: "e.g. 987654321MVA",
		RegPlaceholder: "e.g. 987654321",
		RegistryName:   "Norway Brønnøysund Register",
		RegistryURL:    "https://w2.brreg.no/enhet/sok/",
		Pattern:        reNoOrg,
		ValidNote:      "Valid 9-digit Norway Org / MVA format",
		InvalidNote:    "Expected 9-digit Norwegian Org/MVA number",
	},
	"CN": {
		TaxLabel:       "China USCC (Tax ID)",
		RegLabel:       "Business License No",
		TaxPlaceholder: "e.g. 91310000770928365A",
		RegPlaceholder: "e.g. 91310000770928365A",
		Pattern:        reCnUscc,
		ValidNote:      "Valid 18-character China USCC format",
		InvalidNote:    "Expected 18-character Unified Social Credit Code (USCC)",
	},
	"HK": {
		TaxLabel:       "Hong Kong BRN",
		RegLabel:       "Companies Registry (CR No)",
		TaxPlaceholder: "e.g. 12345678",
		RegPlaceholder: "e.g. 2345678",
		Pattern:        reHkBrn,
		ValidNote:      "Valid 8-digit Hong Kong BRN format",
		InvalidNote:    "Expected 8-digit Hong Kong Business Registration Number",
	},
	"JP": {
		TaxLabel:       "Japan Corporate / JCT No",
		RegLabel:       "Houjin Bangou (13-digit)",
		TaxPlaceholder: "e.g. T1234567890123",
		RegPlaceholder: "e.g. 1234567890123",
		RegistryName:   "Japan NTA Corporate Search",
		RegistryURL:    "https://www.houjin-bangou.nta.go.jp/en/",
		Pattern:        reJpCorp,
		ValidNote:      "Valid 13-digit Japan Corporate / JCT number",
		InvalidNote:    "Expected 13 digits (or T + 13 digits for JCT Invoice)",
	},
	"KR": {
		TaxLabel:       "South Korea BRN",
		RegLabel:       "Corporate Reg No",
		TaxPlaceholder: "e.g. 123-45-67890",
		RegPlaceholder: "e.g. 110111-1234567",
		Pattern:        reKrBrn,
		ValidNote:      "Valid 10-digit South Korea BRN format",
		InvalidNote:    "Expected 10-digit South Korea BRN (e.g. 123-45-67890)",
	},
	"BR": {
		TaxLabel:       "Brazil CNPJ",
		RegLabel:       "State Reg (IE) / NIRE",
		TaxPlaceholder: "e.g. 12.345.678/0001-95",
		RegPlaceholder: "e.g. 123.456.789.012",
		Pattern:        reBrCnpj,
		ValidNote:      "Valid 14-digit Brazil CNPJ format",
		InvalidNote:    "Expected 14-digit Brazil CNPJ (XX.XXX.XXX/XXXX-XX)",
	},
	"MX": {
		TaxLabel:       "Mexico RFC",
		RegLabel:       "Public Registry Folio",
		TaxPlaceholder: "e.g. ABC123456T12",
		RegPlaceholder: "e.g. FME-123456",
		Pattern:        reMxRfc,
		ValidNote:      "Valid Mexico RFC format",
		InvalidNote:    "Expected 12-13 character Mexico RFC (e.g. ABC123456T12)",
	},
	"ZA": {
		TaxLabel:       "South Africa VAT / Tax No",
		RegLabel:       "CIPC Enterprise No",
		TaxPlaceholder: "e.g. 4123456789",
		RegPlaceholder: "e.g. 2020/123456/07",
		Pattern:        reZaVat,
		ValidNote:      "Valid 10-digit South Africa VAT / Tax No",
		InvalidNote:    "Expected 10-digit South Africa VAT/Tax number",
	},
	"TR": {
		TaxLabel:       "Turkey VKN (Tax ID)",
		RegLabel:       "MERSIS / Trade Reg No",
		TaxPlaceholder: "e.g. 1234567890",
		RegPlaceholder: "e.g. 0123456789000019",
		Pattern:        reTrVkn,
		ValidNote:      "Valid 10-digit Turkey VKN format",
		InvalidNote:    "Expected 10-digit Turkey Corporate Tax ID (VKN)",
	},
	"KE": {
		TaxLabel:       "Kenya KRA PIN",
		RegLabel:       "BRS Company Reg No",
		TaxPlaceholder: "e.g. P051234567Z",
		RegPlaceholder: "e.g. PVT-ABC1234",
		Pattern:        reKePin,
		ValidNote:      "Valid 11-character Kenya KRA PIN format",
		InvalidNote:    "Expected 11-char Kenya KRA PIN (e.g. P051234567Z)",
	},
	"TH": {
		TaxLabel:       "Thailand TIN (Tax ID)",
		RegLabel:       "DBD Reg No",
		TaxPlaceholder: "e.g. 0105556123456",
		RegPlaceholder: "e.g. 0105556123456",
		Pattern:        reThTin,
		ValidNote:      "Valid 13-digit Thailand Tax ID",
		InvalidNote:    "Expected 13-digit Thailand Taxpayer ID",
	},
	"ID": {
		TaxLabel:       "Indonesia NPWP",
		RegLabel:       "NIB / AHU Reg No",
		TaxPlaceholder: "e.g. 0123456789012000",
		RegPlaceholder: "e.g. 1234567890123",
		Pattern:        reIdNpwp,
		ValidNote:      "Valid 15-16 digit Indonesia NPWP",
		InvalidNote:    "Expected 15-16 digit Indonesia NPWP",
	},
	"VN": {
		TaxLabel:       "Vietnam MST (Tax Code)",
		RegLabel:       "Enterprise Reg No",
		TaxPlaceholder: "e.g. 0101234567",
		RegPlaceholder: "e.g. 0101234567",
		Pattern:        reVnMst,
		ValidNote:      "Valid Vietnam MST tax code format",
		InvalidNote:    "Expected 10 or 13 digit Vietnam MST tax code",
	},
	"PH": {
		TaxLabel:       "Philippines TIN",
		RegLabel:       "SEC / DTI Reg No",
		TaxPlaceholder: "e.g. 123-456-789-000",
		RegPlaceholder: "e.g. CS202012345",
		Pattern:        rePhTin,
		ValidNote:      "Valid Philippines TIN format",
		InvalidNote:    "Expected 9-12 digit Philippines TIN",
	},
	"BD": {
		TaxLabel:       "Bangladesh BIN (VAT ID)",
		RegLabel:       "RJSC Incorporation No",
		TaxPlaceholder: "e.g. 001234567-0101",
		RegPlaceholder: "e.g. C-123456",
		Pattern:        reBdBin,
		ValidNote:      "Valid Bangladesh BIN format",
		InvalidNote:    "Expected 9 or 13 digit Bangladesh BIN",
	},
	"NG": {
		TaxLabel:       "Nigeria FIRS TIN",
		RegLabel:       "CAC RC Number",
		TaxPlaceholder: "e.g. 12345678-0001",
		RegPlaceholder: "e.g. RC123456",
		Pattern:        reNgTin,
		ValidNote:      "Valid Nigeria TIN format",
		InvalidNote:    "Expected 8-12 digit Nigeria TIN",
	},
	"EG": {
		TaxLabel:       "Egypt Tax Reg No (TRN)",
		RegLabel:       "Commercial Register No",
		TaxPlaceholder: "e.g. 123456789",
		RegPlaceholder: "e.g. 12345",
		Pattern:        reEgTrn,
		ValidNote:      "Valid 9-digit Egypt TRN format",
		InvalidNote:    "Expected 9-digit Egypt Tax Registration Number",
	},
	"AR": {
		TaxLabel:       "Argentina CUIT",
		RegLabel:       "IGJ / Registry No",
		TaxPlaceholder: "e.g. 30-71234567-9",
		RegPlaceholder: "e.g. 1234567",
		Pattern:        reArCuit,
		ValidNote:      "Valid 11-digit Argentina CUIT format",
		InvalidNote:    "Expected 11-digit Argentina CUIT (XX-XXXXXXXX-X)",
	},
	"PE": {
		TaxLabel:       "Peru RUC",
		RegLabel:       "SUNARP Partida No",
		TaxPlaceholder: "e.g. 20123456789",
		RegPlaceholder: "e.g. 12345678",
		Pattern:        rePeRuc,
		ValidNote:      "Valid 11-digit Peru RUC format",
		InvalidNote:    "Expected 11-digit Peru RUC starting with 10/15/17/20",
	},
	"CO": {
		TaxLabel:       "Colombia NIT",
		RegLabel:       "RUES Chamber Reg No",
		TaxPlaceholder: "e.g. 900123456-7",
		RegPlaceholder: "e.g. 01234567",
		Pattern:        reCoNit,
		ValidNote:      "Valid Colombia NIT format",
		InvalidNote:    "Expected 9-10 digit Colombia NIT",
	},
	"CL": {
		TaxLabel:       "Chile RUT",
		RegLabel:       "Registry Folio",
		TaxPlaceholder: "e.g. 76123456-K",
		RegPlaceholder: "e.g. 12345",
		Pattern:        reClRut,
		ValidNote:      "Valid Chile RUT format",
		InvalidNote:    "Expected Chile RUT (e.g. 76123456-K)",
	},
	"MA": {
		TaxLabel:       "Morocco ICE (Tax ID)",
		RegLabel:       "RC Number",
		TaxPlaceholder: "e.g. 001234567000089",
		RegPlaceholder: "e.g. RC-123456",
		Pattern:        reMaIce,
		ValidNote:      "Valid 15-digit Morocco ICE format",
		InvalidNote:    "Expected 15-digit Morocco ICE number",
	},
}

// globalCountryTaxLabels gives every UN/ISO-3166 country its local official buyer Tax ID label.
var globalCountryTaxLabels = map[string]string{
	"AF": "Afghanistan TIN",
	"AL": "Albania NUIS / NIPT",
	"DZ": "Algeria NIF",
	"AD": "Andorra NRT",
	"AO": "Angola NIF",
	"AG": "Antigua & Barbuda TIN",
	"AM": "Armenia TIN",
	"AZ": "Azerbaijan VÖEN",
	"BS": "Bahamas TIN",
	"BH": "Bahrain VAT TRN",
	"BB": "Barbados TIN",
	"BY": "Belarus UNP",
	"BZ": "Belize TIN",
	"BJ": "Benin IFU",
	"BT": "Bhutan TIN",
	"BO": "Bolivia NIT",
	"BA": "Bosnia JIB / PIB",
	"BW": "Botswana TIN",
	"BN": "Brunei Business Reg No",
	"BF": "Burkina Faso IFU",
	"BI": "Burundi NIF",
	"KH": "Cambodia TIN / VAT",
	"CM": "Cameroon NIU",
	"CV": "Cabo Verde NIF",
	"CF": "CAR NIF",
	"TD": "Chad NIF",
	"KM": "Comoros NIF",
	"CD": "DR Congo Id. Nat. / NIF",
	"CG": "Congo NIU",
	"CR": "Costa Rica Cédula Jurídica",
	"CI": "Côte d'Ivoire NCC",
	"CU": "Cuba NIT",
	"DJ": "Djibouti NIF",
	"DM": "Dominica TIN",
	"DO": "Dominican Rep. RNC",
	"EC": "Ecuador RUC",
	"SV": "El Salvador NIT / NRC",
	"GQ": "Equatorial Guinea NIF",
	"ER": "Eritrea TIN",
	"SZ": "Eswatini TIN",
	"ET": "Ethiopia TIN",
	"FJ": "Fiji TIN",
	"GA": "Gabon NIF",
	"GM": "Gambia TIN",
	"GE": "Georgia TIN",
	"GH": "Ghana TIN",
	"GD": "Grenada TIN",
	"GT": "Guatemala NIT",
	"GN": "Guinea NIF",
	"GW": "Guinea-Bissau NIF",
	"GY": "Guyana TIN",
	"HT": "Haiti NIF",
	"HN": "Honduras RTN",
	"IS": "Iceland Kennitala / VSK",
	"IR": "Iran National Company ID",
	"IQ": "Iraq TIN",
	"IL": "Israel VAT / HP No",
	"JM": "Jamaica TRN",
	"JO": "Jordan TIN",
	"KZ": "Kazakhstan BIN / IIN",
	"KI": "Kiribati TIN",
	"KP": "North Korea BRN",
	"KW": "Kuwait Tax / Civil ID",
	"KG": "Kyrgyzstan TIN (INN)",
	"LA": "Laos TIN",
	"LB": "Lebanon TIN / MoF",
	"LS": "Lesotho TIN",
	"LR": "Liberia TIN",
	"LY": "Libya TIN",
	"LI": "Liechtenstein UID / VAT",
	"MG": "Madagascar NIF",
	"MW": "Malawi TIN",
	"MY": "Malaysia TIN / SST",
	"MV": "Maldives TIN",
	"ML": "Mali NIF",
	"MH": "Marshall Islands TIN",
	"MR": "Mauritania NIF",
	"MU": "Mauritius TAN / BRN",
	"FM": "Micronesia TIN",
	"MD": "Moldova IDNO",
	"MC": "Monaco TVA (VAT)",
	"MN": "Mongolia TIN",
	"ME": "Montenegro PIB",
	"MZ": "Mozambique NUIT",
	"MM": "Myanmar TIN",
	"NA": "Namibia TIN",
	"NR": "Nauru TIN",
	"NP": "Nepal PAN / VAT",
	"NI": "Nicaragua RUC",
	"NE": "Niger NIF",
	"MK": "North Macedonia EDB",
	"OM": "Oman VAT TRN / TIN",
	"PK": "Pakistan NTN / STRN",
	"PW": "Palau TIN",
	"PA": "Panama RUC",
	"PG": "Papua New Guinea TIN",
	"PY": "Paraguay RUC",
	"QA": "Qatar TIN",
	"RU": "Russia INN / OGRN",
	"RW": "Rwanda TIN",
	"KN": "St. Kitts & Nevis TIN",
	"LC": "St. Lucia TIN",
	"VC": "St. Vincent TIN",
	"WS": "Samoa TIN",
	"SM": "San Marino COE",
	"ST": "São Tomé NIF",
	"SN": "Senegal NINEA",
	"RS": "Serbia PIB",
	"SC": "Seychelles TIN",
	"SL": "Sierra Leone TIN",
	"SB": "Solomon Islands TIN",
	"SO": "Somalia TIN",
	"SS": "South Sudan TIN",
	"LK": "Sri Lanka TIN / VAT",
	"SD": "Sudan TIN",
	"SR": "Suriname TIN",
	"SY": "Syria TIN",
	"TW": "Taiwan Tax ID (UBN)",
	"TJ": "Tajikistan TIN (INN)",
	"TZ": "Tanzania TIN",
	"TL": "Timor-Leste TIN",
	"TG": "Togo NIF",
	"TO": "Tonga TIN",
	"TT": "Trinidad & Tobago BIR",
	"TN": "Tunisia Matricule Fiscal",
	"TM": "Turkmenistan TIN",
	"TV": "Tuvalu TIN",
	"UG": "Uganda TIN",
	"UA": "Ukraine EDRPOU / VAT",
	"UY": "Uruguay RUT",
	"UZ": "Uzbekistan TIN (INN)",
	"VU": "Vanuatu TIN",
	"VA": "Vatican City TIN",
	"VE": "Venezuela RIF",
	"YE": "Yemen TIN",
	"ZM": "Zambia TPIN",
	"ZW": "Zimbabwe TIN",
}

func openCorporatesSearchURL(orgName string) string {
	trimmed := strings.TrimSpace(orgName)
	if trimmed == "" {
		return "https://opencorporates.com/"
	}
	return "https://opencorporates.com/companies?q=" + url.QueryEscape(trimmed)
}

func resolveCountryKybSpec(iso, orgName string) countryKybSpec {
	code := strings.ToUpper(strings.TrimSpace(iso))

	if spec, ok := detailedCountrySpecs[code]; ok {
		if spec.RegistryURL == "" {
			if spec.RegistryName == "" {
				spec.RegistryName = "OpenCorporates Global Registry"
			}
			spec.RegistryURL = openCorporatesSearchURL(orgName)
		} else if spec.AppendOrgQuery && strings.TrimSpace(orgName) != "" {
			spec.RegistryURL += "?q=" + url.QueryEscape(strings.TrimSpace(orgName))
		}
		return spec
	}

	if vatLabel, isEU := euCountryVatNames[code]; isEU {
		examplePrefix := code
		if code == "GR" {
			examplePrefix = "EL"
		}
		euPattern := regexp.MustCompile(fmt.Sprintf(`^%s[A-Z0-9]{8,15}$`, examplePrefix))
		if code == "GR" {
			euPattern = regexp.MustCompile(`^(EL|GR)[A-Z0-9]{8,15}$`)
		}
		return countryKybSpec{
			TaxLabel:       vatLabel,
			RegLabel:       "Commercial Register No",
			TaxPlaceholder: fmt.Sprintf("e.g. %s123456789", examplePrefix),
			RegPlaceholder: "e.g. Reg / Trade No",
			RegistryName:   "EU VIES VAT / EORI Validator",
			RegistryURL:    "https://ec.europa.eu/taxation_customs/vies/#/vat-validation",
			Pattern:        euPattern,
			ValidNote:      fmt.Sprintf("Valid EU VAT / EORI format (%s)", examplePrefix),
			InvalidNote:    fmt.Sprintf("Expected EU VAT / EORI starting with %s (e.g. %s123456789)", examplePrefix, examplePrefix),
		}
	}

	taxLabel := "Importer Tax / VAT / TIN"
	if lbl, ok := globalCountryTaxLabels[code]; ok {
		taxLabel = lbl
	}
	return countryKybSpec{
		TaxLabel:       taxLabel,
		RegLabel:       "Company Registration / Trade License",
		TaxPlaceholder: fmt.Sprintf("Enter %s", taxLabel),
		RegPlaceholder: "e.g. Registration / License No",
		RegistryName:   "OpenCorporates Global Registry",
		RegistryURL:    openCorporatesSearchURL(orgName),
	}
}
