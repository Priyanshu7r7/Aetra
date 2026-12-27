package compliance

import "strings"

// CountryProfile holds O(1)-indexed ISO-3166 metadata, trade bloc membership, WTO ePing mapping,
// and single-window origin customs configuration for every sovereign state.
type CountryProfile struct {
	ISO2           string
	Name           string
	WTOEPingMember string // WTO ePing notifyingMembers query label when known
	Bloc           string // EU27 | GCC | EAC_PVOC | ECOWAS | ASEAN | MERCOSUR | ANZ | USMCA | EFTA | REST
	OriginSlot     string // Single Phase 4 export customs slot (empty = fallback to default localized national declaration)
	OriginDocName  string
	OriginStatute  string
}

var countryMasterMap = buildCountryMasterMap()

// LookupCountry returns the O(1) CountryProfile for an ISO-2 code.
func LookupCountry(iso2 string) (CountryProfile, bool) {
	clean := strings.ToUpper(strings.TrimSpace(iso2))
	p, ok := countryMasterMap[clean]
	return p, ok
}

// AllCountryProfiles returns all registered ISO-3166 country profiles.
func AllCountryProfiles() map[string]CountryProfile {
	return countryMasterMap
}

func buildCountryMasterMap() map[string]CountryProfile {
	m := make(map[string]CountryProfile, 200)

	// 195+ UN/ISO-3166 sovereign countries
	baseCountries := []struct{ iso, name, bloc, wto string }{
		{"AF", "Afghanistan", "REST", "Afghanistan"},
		{"AL", "Albania", "EFTA", "Albania"},
		{"DZ", "Algeria", "REST", "Algeria"},
		{"AD", "Andorra", "REST", ""},
		{"AO", "Angola", "SADC", "Angola"},
		{"AG", "Antigua and Barbuda", "CARICOM", "Antigua and Barbuda"},
		{"AR", "Argentina", "MERCOSUR", "Argentina"},
		{"AM", "Armenia", "EAEU", "Armenia"},
		{"AU", "Australia", "ANZ", "Australia"},
		{"AT", "Austria", "EU27", "European Union"},
		{"AZ", "Azerbaijan", "REST", ""},
		{"BS", "Bahamas", "CARICOM", ""},
		{"BH", "Bahrain", "GCC", "Bahrain, Kingdom of"},
		{"BD", "Bangladesh", "SAARC", "Bangladesh"},
		{"BB", "Barbados", "CARICOM", "Barbados"},
		{"BY", "Belarus", "EAEU", ""},
		{"BE", "Belgium", "EU27", "European Union"},
		{"BZ", "Belize", "CARICOM", "Belize"},
		{"BJ", "Benin", "ECOWAS", "Benin"},
		{"BT", "Bhutan", "SAARC", ""},
		{"BO", "Bolivia", "MERCOSUR", "Bolivia, Plurinational State of"},
		{"BA", "Bosnia and Herzegovina", "REST", ""},
		{"BW", "Botswana", "SADC", "Botswana"},
		{"BR", "Brazil", "MERCOSUR", "Brazil"},
		{"BN", "Brunei", "ASEAN", "Brunei Darussalam"},
		{"BG", "Bulgaria", "EU27", "European Union"},
		{"BF", "Burkina Faso", "ECOWAS", "Burkina Faso"},
		{"BI", "Burundi", "EAC_PVOC", "Burundi"},
		{"CV", "Cabo Verde", "ECOWAS", "Cabo Verde"},
		{"KH", "Cambodia", "ASEAN", "Cambodia"},
		{"CM", "Cameroon", "CEMAC", "Cameroon"},
		{"CA", "Canada", "USMCA", "Canada"},
		{"CF", "Central African Republic", "CEMAC", "Central African Republic"},
		{"TD", "Chad", "CEMAC", "Chad"},
		{"CL", "Chile", "LATAM", "Chile"},
		{"CN", "China", "APAC", "China"},
		{"CO", "Colombia", "LATAM", "Colombia"},
		{"KM", "Comoros", "COMESA", "Comoros"},
		{"CG", "Congo", "CEMAC", "Congo"},
		{"CD", "Congo (DRC)", "SADC", "Democratic Republic of the Congo"},
		{"CR", "Costa Rica", "LATAM", "Costa Rica"},
		{"CI", "Cote d'Ivoire", "ECOWAS", "Côte d'Ivoire"},
		{"HR", "Croatia", "EU27", "European Union"},
		{"CU", "Cuba", "LATAM", "Cuba"},
		{"CY", "Cyprus", "EU27", "European Union"},
		{"CZ", "Czechia", "EU27", "European Union"},
		{"DK", "Denmark", "EU27", "European Union"},
		{"DJ", "Djibouti", "COMESA", "Djibouti"},
		{"DM", "Dominica", "CARICOM", "Dominica"},
		{"DO", "Dominican Republic", "LATAM", "Dominican Republic"},
		{"EC", "Ecuador", "LATAM", "Ecuador"},
		{"EG", "Egypt", "MENA", "Egypt"},
		{"SV", "El Salvador", "LATAM", "El Salvador"},
		{"GQ", "Equatorial Guinea", "CEMAC", ""},
		{"ER", "Eritrea", "COMESA", ""},
		{"EE", "Estonia", "EU27", "European Union"},
		{"SZ", "Eswatini", "SADC", "Eswatini"},
		{"ET", "Ethiopia", "COMESA", ""},
		{"FJ", "Fiji", "OCEANIA", "Fiji"},
		{"FI", "Finland", "EU27", "European Union"},
		{"FR", "France", "EU27", "European Union"},
		{"GA", "Gabon", "CEMAC", "Gabon"},
		{"GM", "Gambia", "ECOWAS", "The Gambia"},
		{"GE", "Georgia", "REST", "Georgia"},
		{"DE", "Germany", "EU27", "European Union"},
		{"GH", "Ghana", "ECOWAS", "Ghana"},
		{"GR", "Greece", "EU27", "European Union"},
		{"GD", "Grenada", "CARICOM", "Grenada"},
		{"GT", "Guatemala", "LATAM", "Guatemala"},
		{"GN", "Guinea", "ECOWAS", "Guinea"},
		{"GW", "Guinea-Bissau", "ECOWAS", "Guinea-Bissau"},
		{"GY", "Guyana", "CARICOM", "Guyana"},
		{"HT", "Haiti", "CARICOM", "Haiti"},
		{"HN", "Honduras", "LATAM", "Honduras"},
		{"HU", "Hungary", "EU27", "European Union"},
		{"IS", "Iceland", "EFTA", "Iceland"},
		{"IN", "India", "SAARC", "India"},
		{"ID", "Indonesia", "ASEAN", "Indonesia"},
		{"IR", "Iran", "REST", ""},
		{"IQ", "Iraq", "MENA", ""},
		{"IE", "Ireland", "EU27", "European Union"},
		{"IL", "Israel", "MENA", "Israel"},
		{"IT", "Italy", "EU27", "European Union"},
		{"JM", "Jamaica", "CARICOM", "Jamaica"},
		{"JP", "Japan", "APAC", "Japan"},
		{"JO", "Jordan", "MENA", "Jordan"},
		{"KZ", "Kazakhstan", "EAEU", "Kazakhstan"},
		{"KE", "Kenya", "EAC_PVOC", "Kenya"},
		{"KI", "Kiribati", "OCEANIA", ""},
		{"KP", "North Korea", "REST", ""},
		{"KR", "South Korea", "APAC", "Korea, Republic of"},
		{"KW", "Kuwait", "GCC", "Kuwait, the State of"},
		{"KG", "Kyrgyzstan", "EAEU", "Kyrgyz Republic"},
		{"LA", "Laos", "ASEAN", "Lao People's Democratic Republic"},
		{"LV", "Latvia", "EU27", "European Union"},
		{"LB", "Lebanon", "MENA", ""},
		{"LS", "Lesotho", "SADC", "Lesotho"},
		{"LR", "Liberia", "ECOWAS", "Liberia"},
		{"LY", "Libya", "MENA", ""},
		{"LI", "Liechtenstein", "EFTA", "Liechtenstein"},
		{"LT", "Lithuania", "EU27", "European Union"},
		{"LU", "Luxembourg", "EU27", "European Union"},
		{"MG", "Madagascar", "SADC", "Madagascar"},
		{"MW", "Malawi", "SADC", "Malawi"},
		{"MY", "Malaysia", "ASEAN", "Malaysia"},
		{"MV", "Maldives", "SAARC", "Maldives"},
		{"ML", "Mali", "ECOWAS", "Mali"},
		{"MT", "Malta", "EU27", "European Union"},
		{"MH", "Marshall Islands", "OCEANIA", ""},
		{"MR", "Mauritania", "REST", "Mauritania"},
		{"MU", "Mauritius", "SADC", "Mauritius"},
		{"MX", "Mexico", "USMCA", "Mexico"},
		{"FM", "Micronesia", "OCEANIA", ""},
		{"MD", "Moldova", "REST", "Moldova, Republic of"},
		{"MC", "Monaco", "REST", ""},
		{"MN", "Mongolia", "APAC", "Mongolia"},
		{"ME", "Montenegro", "REST", "Montenegro"},
		{"MA", "Morocco", "MENA", "Morocco"},
		{"MZ", "Mozambique", "SADC", "Mozambique"},
		{"MM", "Myanmar", "ASEAN", "Myanmar"},
		{"NA", "Namibia", "SADC", "Namibia"},
		{"NR", "Nauru", "OCEANIA", ""},
		{"NP", "Nepal", "SAARC", "Nepal"},
		{"NL", "Netherlands", "EU27", "European Union"},
		{"NZ", "New Zealand", "ANZ", "New Zealand"},
		{"NI", "Nicaragua", "LATAM", "Nicaragua"},
		{"NE", "Niger", "ECOWAS", "Niger"},
		{"NG", "Nigeria", "ECOWAS", "Nigeria"},
		{"MK", "North Macedonia", "REST", "North Macedonia"},
		{"NO", "Norway", "EFTA", "Norway"},
		{"OM", "Oman", "GCC", "Oman"},
		{"PK", "Pakistan", "SAARC", "Pakistan"},
		{"PW", "Palau", "OCEANIA", ""},
		{"PS", "Palestine", "MENA", ""},
		{"PA", "Panama", "LATAM", "Panama"},
		{"PG", "Papua New Guinea", "OCEANIA", "Papua New Guinea"},
		{"PY", "Paraguay", "MERCOSUR", "Paraguay"},
		{"PE", "Peru", "LATAM", "Peru"},
		{"PH", "Philippines", "ASEAN", "Philippines"},
		{"PL", "Poland", "EU27", "European Union"},
		{"PT", "Portugal", "EU27", "European Union"},
		{"QA", "Qatar", "GCC", "Qatar"},
		{"RO", "Romania", "EU27", "European Union"},
		{"RU", "Russia", "EAEU", "Russian Federation"},
		{"RW", "Rwanda", "EAC_PVOC", "Rwanda"},
		{"KN", "Saint Kitts and Nevis", "CARICOM", "Saint Kitts and Nevis"},
		{"LC", "Saint Lucia", "CARICOM", "Saint Lucia"},
		{"VC", "Saint Vincent and the Grenadines", "CARICOM", "Saint Vincent and the Grenadines"},
		{"WS", "Samoa", "OCEANIA", "Samoa"},
		{"SM", "San Marino", "REST", ""},
		{"ST", "Sao Tome and Principe", "REST", ""},
		{"SA", "Saudi Arabia", "GCC", "Saudi Arabia, Kingdom of"},
		{"SN", "Senegal", "ECOWAS", "Senegal"},
		{"RS", "Serbia", "REST", ""},
		{"SC", "Seychelles", "SADC", "Seychelles"},
		{"SL", "Sierra Leone", "ECOWAS", "Sierra Leone"},
		{"SG", "Singapore", "ASEAN", "Singapore"},
		{"SK", "Slovakia", "EU27", "European Union"},
		{"SI", "Slovenia", "EU27", "European Union"},
		{"SB", "Solomon Islands", "OCEANIA", "Solomon Islands"},
		{"SO", "Somalia", "EAC", ""},
		{"ZA", "South Africa", "SADC", "South Africa"},
		{"SS", "South Sudan", "EAC", ""},
		{"ES", "Spain", "EU27", "European Union"},
		{"LK", "Sri Lanka", "SAARC", "Sri Lanka"},
		{"SD", "Sudan", "COMESA", ""},
		{"SR", "Suriname", "CARICOM", "Suriname"},
		{"SE", "Sweden", "EU27", "European Union"},
		{"CH", "Switzerland", "EFTA", "Switzerland"},
		{"SY", "Syria", "MENA", ""},
		{"TJ", "Tajikistan", "REST", "Tajikistan"},
		{"TZ", "Tanzania", "EAC_PVOC", "Tanzania"},
		{"TH", "Thailand", "ASEAN", "Thailand"},
		{"TL", "Timor-Leste", "ASEAN", "Timor-Leste"},
		{"TG", "Togo", "ECOWAS", "Togo"},
		{"TO", "Tonga", "OCEANIA", "Tonga"},
		{"TT", "Trinidad and Tobago", "CARICOM", "Trinidad and Tobago"},
		{"TN", "Tunisia", "MENA", "Tunisia"},
		{"TR", "Turkey", "CUSTOMS_UNION", "Türkiye"},
		{"TM", "Turkmenistan", "REST", ""},
		{"TV", "Tuvalu", "OCEANIA", ""},
		{"UG", "Uganda", "EAC_PVOC", "Uganda"},
		{"UA", "Ukraine", "REST", "Ukraine"},
		{"AE", "United Arab Emirates", "GCC", "United Arab Emirates"},
		{"GB", "United Kingdom", "UK", "United Kingdom"},
		{"US", "United States", "USMCA", "United States of America"},
		{"UY", "Uruguay", "MERCOSUR", "Uruguay"},
		{"UZ", "Uzbekistan", "REST", ""},
		{"VU", "Vanuatu", "OCEANIA", "Vanuatu"},
		{"VA", "Vatican City", "REST", ""},
		{"VE", "Venezuela", "LATAM", "Venezuela, Bolivarian Republic of"},
		{"VN", "Vietnam", "ASEAN", "Viet Nam"},
		{"YE", "Yemen", "MENA", "Yemen"},
		{"ZM", "Zambia", "SADC", "Zambia"},
		{"ZW", "Zimbabwe", "SADC", "Zimbabwe"},
		// Special / Regional Aliases
		{"EU", "European Union", "EU27", "European Union"},
		{"HK", "Hong Kong", "APAC", "Hong Kong, China"},
		{"TW", "Taiwan", "APAC", "Chinese Taipei"},
	}

	for _, c := range baseCountries {
		m[c.iso] = CountryProfile{
			ISO2:           c.iso,
			Name:           c.name,
			WTOEPingMember: c.wto,
			Bloc:           c.bloc,
		}
	}

	// Single-Window Origin Customs Declarations (Top Trading Economies)
	originOverrides := map[string]struct{ slot, name, statute string }{
		"IN": {"shipping_bill", "ICEGATE Shipping Bill (Let Export Order)", "Customs Act 1962 (Section 50/51 LEO)"},
		"US": {"aes_itn", "AES Direct ITN Confirmation Proof", "15 CFR Part 30 (Foreign Trade Regulations)"},
		"GB": {"cds_export_declaration", "CDS Export Declaration (S-MRN)", "UK HMRC Customs Declaration Service"},
		"CN": {"china_customs_declaration", "China Customs Export Declaration", "GACC Single Window Decree"},
		"AE": {"mirsal_export_bill", "Dubai Trade Mirsal II Export Bill", "Dubai Customs Clearance Regulation"},
		"EG": {"nafeza_export_release", "NAFEZA Customs Export Release Permit", "Egyptian Customs Law 207/2020"},
		"JP": {"naccs_export_permit", "NACCS Export Permit", "Japan Customs Act Article 67"},
		"KR": {"unipass_export_certificate", "UNI-PASS Export Certificate", "Korea Customs Service Act Article 241"},
		"AU": {"ics_edn", "ICS Export Declaration Number (EDN)", "Australian Customs Act 1901 Section 113"},
		"CA": {"cers_export_declaration", "CERS Export Declaration", "CBSA Reporting Regulation"},
		"SG": {"customs_export_bill", "Singapore TradeNet Export Permit", "Singapore Customs Act"},
		"BR": {"customs_export_bill", "Brazil Portal Único DU-E Export Declaration", "Receita Federal / SISCOMEX"},
		"VN": {"customs_export_bill", "Vietnam VNACCS / VCIS Export Declaration", "General Department of Vietnam Customs"},
		"TH": {"customs_export_bill", "Thailand NSW e-Customs Export Declaration", "Thai Customs Act B.E. 2560"},
		"MY": {"customs_export_bill", "Malaysia Customs Form K2 Export Declaration", "Royal Malaysian Customs Act 1967"},
		"ID": {"customs_export_bill", "Indonesia PEB Export Customs Declaration (INSW)", "Indonesian Customs Law 17/2006"},
		"TR": {"customs_export_bill", "Türkiye BİLGE Export Customs Declaration", "Turkish Customs Law No. 4458"},
		"SA": {"customs_export_bill", "Saudi ZATCA FASAH Export Declaration", "GCC Common Customs Law"},
		"MX": {"customs_export_bill", "Mexico Pedimento de Exportación (VUCEM / SAAI)", "Mexican Customs Law Art. 36"},
		"ZA": {"customs_export_bill", "South Africa SARS EDI Export Customs Bill (SAD 500)", "SA Customs and Excise Act 91/1964"},
		"KE": {"customs_export_bill", "Kenya KENTRADE / Simba Export Declaration", "EACCMA Customs Management Act"},
		"NG": {"customs_export_bill", "Nigeria Single Window Export Declaration (SGD / NXP)", "Nigeria Customs Service Act"},
	}

	for iso, p := range m {
		if ov, ok := originOverrides[iso]; ok {
			p.OriginSlot = ov.slot
			p.OriginDocName = ov.name
			p.OriginStatute = ov.statute
		} else if p.Bloc == "EU27" {
			p.OriginSlot = "ead_mrn"
			p.OriginDocName = "Export Accompanying Document (EAD / MRN)"
			p.OriginStatute = "EU Union Customs Code (UCC) Article 226"
		}
		m[iso] = p
	}

	return m
}
