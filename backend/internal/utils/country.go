package utils

import (
	"strings"
)

// NormalizeCountry ensures that the country string is converted to a 2-letter ISO code if it's a known full name.
func NormalizeCountry(input string) string {
	input = strings.TrimSpace(input)
	if input == "" {
		return ""
	}

	// If it's already a 2-letter code, just uppercase it
	if len(input) == 2 {
		return strings.ToUpper(input)
	}

	// Common normalizations
	switch strings.ToLower(input) {
	case "united states", "usa", "united states of america", "us":
		return "US"
	case "united kingdom", "uk", "great britain":
		return "GB"
	case "india":
		return "IN"
	case "united arab emirates", "uae":
		return "AE"
	case "china":
		return "CN"
	case "japan":
		return "JP"
	case "germany":
		return "DE"
	case "france":
		return "FR"
	case "canada":
		return "CA"
	case "australia":
		return "AU"
	case "brazil":
		return "BR"
	case "south africa":
		return "ZA"
	case "singapore":
		return "SG"
	case "malaysia":
		return "MY"
	case "indonesia":
		return "ID"
	case "thailand":
		return "TH"
	case "vietnam", "viet nam":
		return "VN"
	case "south korea", "korea":
		return "KR"
	case "italy":
		return "IT"
	case "spain":
		return "ES"
	case "netherlands":
		return "NL"
	case "switzerland":
		return "CH"
	case "sweden":
		return "SE"
	case "mexico":
		return "MX"
	case "russia":
		return "RU"
	case "turkey", "türkiye":
		return "TR"
	case "saudi arabia", "saudi arabia, kingdom of":
		return "SA"
	case "kenya":
		return "KE"
	case "tanzania", "tanzania, united republic of":
		return "TZ"
	case "uganda":
		return "UG"
	case "rwanda":
		return "RW"
	case "burundi":
		return "BI"
	case "chile":
		return "CL"
	case "nigeria":
		return "NG"
	case "egypt":
		return "EG"
	case "ghana":
		return "GH"
	case "kuwait", "kuwait, the state of":
		return "KW"
	case "qatar", "state of qatar":
		return "QA"
	case "bahrain", "bahrain, kingdom of":
		return "BH"
	case "oman", "sultanate of oman":
		return "OM"
	case "yemen":
		return "YE"
	case "european union", "eu":
		return "EU"
	case "new zealand":
		return "NZ"
	case "pakistan":
		return "PK"
	case "bangladesh":
		return "BD"
	case "philippines":
		return "PH"
	case "israel":
		return "IL"
	case "argentina":
		return "AR"
	case "colombia":
		return "CO"
	case "peru":
		return "PE"
	case "jordan":
		return "JO"
	}

	// If no match is found, just return the original input
	return input
}

// GetCountryName maps 2-letter ISO country codes to official English country names.
func GetCountryName(code string) string {
	countries := map[string]string{
		"IN": "India",
		"US": "United States of America",
		"GB": "United Kingdom",
		"AE": "United Arab Emirates",
		"SG": "Singapore",
		"DE": "Germany",
		"FR": "France",
		"CN": "China",
		"JP": "Japan",
		"AU": "Australia",
		"CA": "Canada",
		"BR": "Brazil",
		"QA": "Qatar",
		"SA": "Saudi Arabia",
		"KW": "Kuwait",
		"OM": "Oman",
		"BH": "Bahrain",
		"EG": "Egypt",
		"IQ": "Iraq",
		"DZ": "Algeria",
		"MA": "Morocco",
		"NG": "Nigeria",
		"KE": "Kenya",
		"UG": "Uganda",
		"TZ": "Tanzania",
		"ET": "Ethiopia",
		"GH": "Ghana",
		"CI": "Ivory Coast",
		"TR": "Turkey",
		"RU": "Russia",
		"ZA": "South Africa",
		"KR": "South Korea",
		"MX": "Mexico",
		"AR": "Argentina",
		"CO": "Colombia",
		"CL": "Chile",
		"ID": "Indonesia",
		"MY": "Malaysia",
		"VN": "Vietnam",
		"TH": "Thailand",
		"PH": "Philippines",
		"NZ": "New Zealand",
		"IT": "Italy",
		"ES": "Spain",
		"NL": "Netherlands",
		"BE": "Belgium",
		"PL": "Poland",
		"SE": "Sweden",
		"CH": "Switzerland",
		"AT": "Austria",
		"IE": "Ireland",
		"PT": "Portugal",
	}
	if name, ok := countries[strings.ToUpper(strings.TrimSpace(code))]; ok {
		return name
	}
	return code
}
