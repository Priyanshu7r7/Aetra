package utils

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	horizontalSpaceRe = regexp.MustCompile(`[ \t\x{00A0}]+`)
	allSpaceRe        = regexp.MustCompile(`\s+`)
	parenCodeRe       = regexp.MustCompile(`\(([A-Za-z]{2}[A-Za-z0-9]{3,4})\)`)
	strictUpperPortRe = regexp.MustCompile(`^[A-Z]{2}[A-Z2-9]{3}$`)
	alnumDigitPortRe  = regexp.MustCompile(`^[A-Za-z]{2}[A-Za-z0-9]{2,4}$`)
)

// preserveLowercaseWords stays lowercase mid-title to protect metric units and short connectors.
var preserveLowercaseWords = map[string]struct{}{
	"kg": {}, "g": {}, "mg": {}, "mt": {}, "lb": {}, "lbs": {}, "oz": {},
	"ml": {}, "cm": {}, "mm": {}, "km": {}, "gsm": {}, "pcs": {}, "pkt": {}, "ltr": {},
	"of": {}, "and": {}, "in": {}, "for": {}, "with": {}, "to": {}, "per": {},
	"at": {}, "by": {}, "or": {}, "the": {}, "a": {}, "an": {}, "from": {},
	"on": {}, "vs": {}, "ex": {},
}

// entitySuffixMap standardizes legal entity suffixes and port/trade abbreviations on lowercase matches.
var entitySuffixMap = map[string]string{
	"llc": "LLC", "llp": "LLP", "fze": "FZE", "fzc": "FZC", "fzco": "FZCO",
	"pjsc": "PJSC", "dmcc": "DMCC", "gmbh": "GmbH", "pvt": "Pvt", "ltd": "Ltd",
	"inc": "Inc", "plc": "PLC", "corp": "Corp",
}

var portUpperAbbrMap = map[string]string{
	"usa": "USA", "uae": "UAE", "uk": "UK", "eu": "EU", "jnpt": "JNPT",
}

func wordHasUpper(word string) bool {
	for _, r := range word {
		if unicode.IsUpper(r) {
			return true
		}
	}
	return false
}

func startsWithDigit(word string) bool {
	for _, r := range word {
		return unicode.IsDigit(r)
	}
	return false
}

func capitalizeFirstAlpha(word string) string {
	if word == "" || wordHasUpper(word) || startsWithDigit(word) {
		return word
	}
	runes := []rune(word)
	for i, r := range runes {
		if unicode.IsLetter(r) {
			runes[i] = unicode.ToUpper(r)
			return string(runes)
		}
	}
	return word
}

// CleanWhitespaceMultiline collapses horizontal whitespace per line while preserving intentional newlines.
func CleanWhitespaceMultiline(s string) string {
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	start := 0
	for start < len(lines) && strings.TrimSpace(lines[start]) == "" {
		start++
	}
	end := len(lines) - 1
	for end >= start && strings.TrimSpace(lines[end]) == "" {
		end--
	}
	if start > end {
		return ""
	}
	out := make([]string, 0, end-start+1)
	for i := start; i <= end; i++ {
		cleaned := strings.TrimSpace(horizontalSpaceRe.ReplaceAllString(lines[i], " "))
		out = append(out, cleaned)
	}
	return strings.Join(out, "\n")
}

// CleanSingleLine collapses all whitespace runs (including newlines) into single spaces and trims ends.
func CleanSingleLine(s string) string {
	return strings.TrimSpace(allSpaceRe.ReplaceAllString(strings.ReplaceAll(s, "\u00A0", " "), " "))
}

// NormalizeSmartTitle capitalizes the first letter of lowercase words while preserving acronyms,
// mixed-case brand/chemical terms (iPhone, pH, mRNA, ICUMSA), and mid-string metric units (kg, cm, mm).
func NormalizeSmartTitle(s string) string {
	clean := CleanSingleLine(s)
	if clean == "" {
		return ""
	}
	words := strings.Split(clean, " ")
	for i, w := range words {
		if w == "" || wordHasUpper(w) || startsWithDigit(w) {
			continue
		}
		if i > 0 {
			if _, keepLower := preserveLowercaseWords[w]; keepLower {
				continue
			}
		}
		words[i] = capitalizeFirstAlpha(w)
	}
	return strings.Join(words, " ")
}

func normalizeSuffixToken(word string, dict map[string]string) string {
	runes := []rune(word)
	left := 0
	right := len(runes)
	for left < right && !unicode.IsLetter(runes[left]) && !unicode.IsDigit(runes[left]) {
		left++
	}
	for right > left && !unicode.IsLetter(runes[right-1]) && !unicode.IsDigit(runes[right-1]) {
		right--
	}
	if left >= right {
		return word
	}
	coreLower := strings.ToLower(string(runes[left:right]))
	if replacement, ok := dict[coreLower]; ok {
		return string(runes[:left]) + replacement + string(runes[right:])
	}
	return word
}

// NormalizeEntityTitle applies SmartTitle plus legal entity suffixes (llc -> LLC, pvt -> Pvt, gmbh -> GmbH).
func NormalizeEntityTitle(s string) string {
	titled := NormalizeSmartTitle(s)
	if titled == "" {
		return ""
	}
	words := strings.Split(titled, " ")
	for i, w := range words {
		words[i] = normalizeSuffixToken(w, entitySuffixMap)
	}
	return strings.Join(words, " ")
}

var sentenceAbbrevSet = map[string]struct{}{
	"e.g.": {}, "i.e.": {}, "etc.": {}, "vs.": {}, "approx.": {},
	"min.": {}, "max.": {}, "no.": {}, "nos.": {}, "ref.": {},
	"fig.": {}, "dept.": {}, "govt.": {}, "inc.": {}, "ltd.": {}, "pvt.": {},
}

func isSentenceEndToken(token string) bool {
	if token == "" {
		return false
	}
	last := token[len(token)-1]
	if last != '.' && last != '!' && last != '?' {
		return false
	}
	if last == '.' {
		lower := strings.ToLower(strings.TrimLeft(token, `"'([`))
		if _, abbr := sentenceAbbrevSet[lower]; abbr {
			return false
		}
		// Skip multi-dot abbreviations like "u.s." or single-letter initials like "a."
		dots := strings.Count(lower, ".")
		core := strings.TrimSuffix(lower, ".")
		if dots > 1 || len([]rune(core)) <= 1 {
			return false
		}
	}
	return true
}

// NormalizeSentence capitalizes the first alphabetic rune of each non-empty line and post-period
// sentence starts (if all-lowercase and not digit-prefixed/mixed-case) while preserving newlines,
// abbreviations (e.g., etc.), units, and internal acronyms.
func NormalizeSentence(s string) string {
	clean := CleanWhitespaceMultiline(s)
	if clean == "" {
		return ""
	}
	lines := strings.Split(clean, "\n")
	for i, line := range lines {
		if line == "" {
			continue
		}
		words := strings.Split(line, " ")
		startNext := true
		for j, w := range words {
			if w == "" {
				continue
			}
			if startNext {
				words[j] = capitalizeFirstAlpha(w)
			}
			startNext = isSentenceEndToken(w)
		}
		lines[i] = strings.Join(words, " ")
	}
	return strings.Join(lines, "\n")
}

// NormalizeCodeUpper normalizes regulatory/shipping codes and multiline shipping marks to UTF-8 uppercase
// while preserving line breaks.
func NormalizeCodeUpper(s string) string {
	clean := CleanWhitespaceMultiline(s)
	if clean == "" {
		return ""
	}
	return strings.ToUpper(clean)
}

// NormalizeCompactCode removes all whitespace and uppercases strict identifier strings (SWIFT, IBAN, IEC, GSTIN, BL, ContainerNo).
func NormalizeCompactCode(s string) string {
	if s == "" {
		return ""
	}
	return strings.ToUpper(allSpaceRe.ReplaceAllString(strings.ReplaceAll(s, "\u00A0", ""), ""))
}

// NormalizePortNameOrCode uppercases explicit UN/LOCODE tokens (e.g. "USLAX", "houston (ushou)" -> "Houston (USHOU)",
// "innsa1" -> "INNSA1") while Smart-Title-casing plain city/port names ("delhi" -> "Delhi", "australia" -> "Australia")
// so plain 5-letter cities never false-trigger country UN/LOCODE detection.
func NormalizePortNameOrCode(s string) string {
	clean := CleanSingleLine(s)
	if clean == "" {
		return ""
	}
	if strictUpperPortRe.MatchString(clean) || (alnumDigitPortRe.MatchString(clean) && strings.ContainsAny(clean[2:], "0123456789")) {
		return strings.ToUpper(clean)
	}
	titled := NormalizeSmartTitle(clean)
	words := strings.Split(titled, " ")
	for i, w := range words {
		words[i] = normalizeSuffixToken(w, portUpperAbbrMap)
	}
	joined := strings.Join(words, " ")
	return parenCodeRe.ReplaceAllStringFunc(joined, func(match string) string {
		return strings.ToUpper(match)
	})
}

// NormalizeEmail trims spaces and lowercases email addresses.
func NormalizeEmail(s string) string {
	return strings.ToLower(strings.TrimSpace(allSpaceRe.ReplaceAllString(s, "")))
}

// CleanHSCodeDigits removes dots, dashes, and whitespace from HS codes.
func CleanHSCodeDigits(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
