package utils

import (
	"fmt"
	"math"
	"strings"
)

var (
	ones  = []string{"", "ONE", "TWO", "THREE", "FOUR", "FIVE", "SIX", "SEVEN", "EIGHT", "NINE"}
	teens = []string{"TEN", "ELEVEN", "TWELVE", "THIRTEEN", "FOURTEEN", "FIFTEEN", "SIXTEEN", "SEVENTEEN", "EIGHTEEN", "NINETEEN"}
	tens  = []string{"", "", "TWENTY", "THIRTY", "FORTY", "FIFTY", "SIXTY", "SEVENTY", "EIGHTY", "NINETY"}
)

// FloatToWords converts a float amount to English words for common trade currencies.
func FloatToWords(amount float64, currency string) string {
	if amount == 0 {
		return "ZERO"
	}

	integerPart := int64(amount)
	fractionalPart := int64(math.Round((amount - float64(integerPart)) * 100))

	currencyName := "DOLLARS"
	subunitName := "CENTS"

	switch strings.ToUpper(currency) {
	case "INR":
		currencyName = "RUPEES"
		subunitName = "PAISE"
	case "EUR":
		currencyName = "EUROS"
		subunitName = "CENTS"
	case "GBP":
		currencyName = "POUNDS"
		subunitName = "PENCE"
	case "AED":
		currencyName = "DIRHAMS"
		subunitName = "FILS"
	}

	words := convertIntegerToWords(integerPart)
	result := fmt.Sprintf("%s %s", words, currencyName)

	if fractionalPart > 0 {
		fractionWords := convertIntegerToWords(fractionalPart)
		result += fmt.Sprintf(" AND %s %s", fractionWords, subunitName)
	}

	return "SAY: " + result + " ONLY"
}

func convertIntegerToWords(n int64) string {
	if n == 0 {
		return ""
	}

	if n < 10 {
		return ones[n]
	}

	if n < 20 {
		return teens[n-10]
	}

	if n < 100 {
		res := tens[n/10]
		if n%10 != 0 {
			res += " " + ones[n%10]
		}
		return res
	}

	if n < 1000 {
		res := ones[n/100] + " HUNDRED"
		if n%100 != 0 {
			res += " AND " + convertIntegerToWords(n%100)
		}
		return res
	}

	if n < 1000000 {
		return convertIntegerToWords(n/1000) + " THOUSAND " + convertIntegerToWords(n%1000)
	}

	if n < 1000000000 {
		return convertIntegerToWords(n/1000000) + " MILLION " + convertIntegerToWords(n%1000000)
	}

	return "AMOUNT TOO LARGE"
}
