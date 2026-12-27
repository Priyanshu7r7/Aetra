package service

import (
	"strings"
)

// ituMIDToCountry maps official ITU Maritime Identification Digits (first 3 digits
// of a 9-digit vessel MMSI) to the vessel's registered flag state.
// Reference: ITU Table of Maritime Identification Digits (MID).
// Note: ships can spoof MMSI or reflag, so a non-shadow flag means "Standard Registry
// (not shadow-fleet list)", never "Guaranteed Safe".
var ituMIDToCountry = map[string]string{
	// Shadow-fleet / high-risk flag registries
	"511": "Palau",
	"613": "Cameroon",
	"626": "Gabon",
	"674": "Tanzania",
	"677": "Tanzania",
	"631": "Equatorial Guinea",
	"667": "Sierra Leone",
	"671": "Togo",
	"616": "Comoros",
	"620": "Comoros",
	"312": "Belize",
	"341": "Saint Kitts and Nevis",

	// Major global shipping & trading flag registries
	"201": "Albania", "205": "Belgium", "207": "Bulgaria", "209": "Cyprus", "210": "Cyprus",
	"211": "Germany", "212": "Cyprus", "215": "Malta", "218": "Germany", "219": "Denmark",
	"220": "Denmark", "224": "Spain", "225": "Spain", "226": "France", "227": "France",
	"228": "France", "229": "Malta", "230": "Finland", "231": "Faroe Islands",
	"232": "United Kingdom", "233": "United Kingdom", "234": "United Kingdom", "235": "United Kingdom",
	"236": "Gibraltar", "237": "Greece", "238": "Croatia", "239": "Greece", "240": "Greece",
	"241": "Greece", "242": "Morocco", "244": "Netherlands", "245": "Netherlands", "246": "Netherlands",
	"247": "Italy", "248": "Malta", "249": "Malta", "250": "Ireland", "255": "Madeira (Portugal)",
	"256": "Malta", "257": "Norway", "258": "Norway", "259": "Norway", "261": "Poland",
	"263": "Portugal", "264": "Romania", "265": "Sweden", "266": "Sweden", "269": "Switzerland",
	"271": "Turkey", "272": "Ukraine", "273": "Russia", "276": "Estonia", "277": "Lithuania",
	"278": "Slovenia",
	"303": "United States", "304": "Antigua and Barbuda", "305": "Antigua and Barbuda",
	"306": "Netherlands Antilles", "308": "Bahamas", "309": "Bahamas", "310": "Bermuda",
	"311": "Bahamas", "314": "Barbados", "316": "Canada", "319": "Cayman Islands",
	"323": "Cuba", "325": "Dominica", "338": "United States", "339": "Jamaica",
	"345": "Mexico", "351": "Panama", "352": "Panama", "353": "Panama", "354": "Panama",
	"355": "Panama", "356": "Panama", "357": "Panama", "358": "Puerto Rico",
	"366": "United States", "367": "United States", "368": "United States", "369": "United States",
	"370": "Panama", "371": "Panama", "372": "Panama", "373": "Panama", "374": "Panama",
	"375": "Saint Vincent and the Grenadines", "376": "Saint Vincent and the Grenadines",
	"377": "Saint Vincent and the Grenadines", "378": "British Virgin Islands",
	"403": "Saudi Arabia", "405": "Bangladesh", "408": "Bahrain", "412": "China", "413": "China",
	"414": "China", "416": "Taiwan", "417": "Sri Lanka", "419": "India", "422": "Iran",
	"428": "Israel", "431": "Japan", "432": "Japan", "438": "Jordan", "440": "South Korea",
	"441": "South Korea", "445": "North Korea", "447": "Kuwait", "450": "Lebanon",
	"455": "Maldives", "461": "Oman", "463": "Pakistan", "466": "Qatar", "468": "Syria", "470": "United Arab Emirates",
	"471": "United Arab Emirates", "472": "Tajikistan", "473": "Yemen", "475": "Yemen", "477": "Hong Kong",
	"503": "Australia", "506": "Myanmar", "512": "New Zealand", "518": "Cook Islands", "525": "Indonesia",
	"533": "Malaysia", "538": "Marshall Islands", "548": "Philippines", "563": "Singapore",
	"564": "Singapore", "565": "Singapore", "566": "Singapore", "567": "Thailand",
	"574": "Vietnam", "576": "Vanuatu", "577": "Vanuatu",
	"601": "South Africa", "603": "Angola", "622": "Egypt", "625": "Eritrea",
	"630": "Guinea-Bissau", "634": "Kenya", "636": "Liberia", "637": "Liberia",
	"642": "Libya", "645": "Mauritius", "657": "Nigeria", "662": "Sudan", "664": "Seychelles",
	"669": "Somalia", "670": "South Sudan", "679": "Zimbabwe",
	"701": "Argentina", "710": "Brazil", "725": "Chile", "730": "Colombia",
	"735": "Ecuador", "760": "Peru", "770": "Uruguay", "775": "Venezuela",
}

// LookupFlagByMMSI resolves a vessel's flag country from the first 3 digits (MID)
// of a standard 9-digit MMSI. Returns ("", false) for empty/non-standard MMSIs.
func LookupFlagByMMSI(mmsi string) (string, bool) {
	digits := reNonDigits.ReplaceAllString(strings.TrimSpace(mmsi), "")
	// Ship station MMSIs are 9 digits starting with 2..7 (MID occupies digits 0..2).
	if len(digits) != 9 || digits[0] < '2' || digits[0] > '7' {
		return "", false
	}
	flag, ok := ituMIDToCountry[digits[:3]]
	return flag, ok
}

// IsShadowFleetFlag returns true if the flag state is on the high-risk shadow-fleet list.
func IsShadowFleetFlag(flag string) bool {
	if flag == "" {
		return false
	}
	return SHADOW_FLEET_FLAGS[flag]
}
