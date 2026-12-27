package service

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"exim-backend/internal/models"

	"github.com/go-pdf/fpdf"
)

func renderBillOfExchangePDF(pdf *RevoximPdf, data map[string]interface{}, firm *models.FirmProfile) {
	// Setup document font and margins
	pdf.SetFont("Arial", "", 9)
	pdf.SetMargins(18, 15, 18)

	// -- TOP HEADER (Outside Frame) --
	docNo := safeStr(data, "doc_number", "")

	pdf.SetY(20)
	pdf.SetFont("Arial", "", 8)
	pdf.SetTextColor(150, 150, 150)
	pdf.CellFormat(174, 4, "No. "+docNo, "", 2, "C", false, 0, "")

	logoH := 12.0
	logoY := pdf.GetY() + 2
	if firm != nil && fileExists(firm.CompanyLogoPath) {
		// Just centre it manually: (210 - logoW) / 2 = 85. We don't have exactly the aspect ratio, but we'll let it scale.
		// Actually fpdf.ImageOptions can center it if we use ImageOptions properly, but we'll just draw it centered.
		pdf.ImageOptions(firm.CompanyLogoPath, 85, logoY, 0, logoH, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
		pdf.SetY(logoY + logoH + 6)
	} else {
		pdf.SetY(logoY + 6)
	}

	frameY := pdf.GetY()

	// -- FORMAL FRAME FRAMEWORK --
	frameH := 200.0 // Arbitrary height for the frame, enough for BoE

	// Outer border (2pt dark navy)
	pdf.SetDrawColor(15, 23, 42)
	pdf.SetLineWidth(0.7) // ~2pt
	pdf.Rect(18, frameY, 174, frameH, "D")

	// Inner border (0.5pt dark navy, inset 4mm)
	pdf.SetLineWidth(0.18) // ~0.5pt
	pdf.Rect(22, frameY+4, 166, frameH-8, "D")

	// Reset line width
	pdf.SetLineWidth(0.2)

	// -- TITLE BLOCK --
	pdf.SetXY(26, frameY+12)
	title := "B I L L   O F   E X C H A N G E"
	pdf.SetFont("Arial", "B", 16)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(158, 8, title, "", 2, "C", false, 0, "")

	pdf.SetFont("Arial", "", 8)
	pdf.SetTextColor(100, 116, 139)
	lcRef := safeStr(data, "lc_number", "")
	subTitle := "Drawn under Sales Contract"
	if lcRef != "" {
		subTitle = "Drawn under Letter of Credit LC No. " + lcRef
	}
	pdf.CellFormat(158, 4, subTitle, "", 2, "C", false, 0, "")

	pdf.Ln(6)

	// -- REFERENCE TABLE --
	refY := pdf.GetY()
	pdf.SetFillColor(241, 245, 249) // light grey
	pdf.SetDrawColor(226, 232, 240)

	cellW := 158.0 / 3.0

	pdf.SetXY(26, refY)
	pdf.SetFont("Arial", "B", 7.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(cellW, 4, " Bill No.", "1", 0, "L", true, 0, "")
	pdf.CellFormat(cellW, 4, " Date", "1", 0, "L", true, 0, "")
	pdf.CellFormat(cellW, 4, " Amount", "1", 1, "L", true, 0, "")

	pdf.SetX(26)
	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(cellW, 6, " "+docNo, "1", 0, "L", false, 0, "")
	pdf.CellFormat(cellW, 6, " "+safeStr(data, "date", ""), "1", 0, "L", false, 0, "")

	curr := safeStr(data, "currency", "USD")
	amtStr := safeStr(data, "amount", "")
	if amtStr == "" {
		amtStr = safeStr(data, "total_value_amount", "")
	}
	if amtStr == "" {
		amtStr = safeStr(data, "total_value", "")
		if strings.HasPrefix(amtStr, curr) {
			amtStr = strings.TrimSpace(strings.TrimPrefix(amtStr, curr))
		}
	}
	pdf.SetFont("Arial", "B", 11)
	pdf.CellFormat(cellW, 6, " "+curr+" "+amtStr, "1", 1, "L", false, 0, "")

	pdf.Ln(10)

	// -- TENOR & AMOUNT STATEMENT --
	tenor := safeStr(data, "tenor", "At Sight")
	if strings.ToLower(tenor) == "at sight" {
		tenor = "AT SIGHT"
	} else {
		tenor = strings.ToUpper(fmt.Sprintf("AT %s SIGHT", tenor))
		tenor = strings.ReplaceAll(tenor, "AT AT", "AT") // Just in case
	}

	bankName := safeStr(data, "seller_bank_name", "")
	if bankName == "" && firm != nil {
		bankName = firm.BankName
	}
	if bankName == "" {
		bankName = "_____________________"
	}

	pdf.SetX(26)
	pdf.SetFont("Arial", "B", 14)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(158, 6, tenor, "", 2, "C", false, 0, "")

	pdf.SetFont("Arial", "B", 12)
	pdf.CellFormat(158, 6, "PAY TO THE ORDER OF "+strings.ToUpper(bankName), "", 2, "C", false, 0, "")

	pdf.Ln(4)

	// Amount Box
	boxY := pdf.GetY()
	pdf.SetFillColor(240, 248, 255) // light blue
	pdf.SetDrawColor(15, 23, 42)
	pdf.Rect(36, boxY, 138, 16, "DF")

	pdf.SetXY(36, boxY+2)
	pdf.SetFont("Arial", "B", 11)
	pdf.CellFormat(138, 6, "THE SUM OF "+curr+" "+amtStr, "", 2, "C", false, 0, "")

	words := safeStr(data, "amount_words", "")
	if words == "" {
		words = safeStr(data, "total_amount_words", "")
	}
	if words == "" {
		valStr := strings.ReplaceAll(amtStr, ",", "")
		f, err := strconv.ParseFloat(valStr, 64)
		if err == nil {
			words = numberToWords(int64(math.Round(f)))
		}
	}

	pdf.SetFont("Arial", "I", 11)
	pdf.CellFormat(138, 6, "SAY: "+curr+" "+strings.ToUpper(words)+" ONLY", "", 2, "C", false, 0, "")

	pdf.Ln(12)

	// -- DRAWEE & PAYABLE AT BLOCKS --
	blockY := pdf.GetY()

	// Drawee (Left)
	pdf.SetXY(26, blockY)
	pdf.SetFont("Arial", "B", 7)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(70, 4, "DRAWEE (BUYER / APPLICANT)", "", 2, "L", false, 0, "")

	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(70, 4, "TO:", "", 2, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 10)
	pdf.MultiCell(70, 4.5, safeStr(data, "buyer_name", ""), "", "L", false)
	pdf.SetFont("Arial", "", 9)
	pdf.MultiCell(70, 4.5, safeStr(data, "buyer_address", ""), "", "L", false)
	boeCountry := safeStr(data, "buyer_country", "")
	if boeCountry == "" || boeCountry == "—" {
		boeCountry = safeStr(data, "destination_country", "")
	}
	pdf.MultiCell(70, 4.5, boeCountry, "", "L", false)

	leftEnd := pdf.GetY()

	// Payable At (Right)
	pdf.SetXY(110, blockY)
	pdf.SetFont("Arial", "B", 7)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(70, 4, "PAYABLE AT:", "", 2, "L", false, 0, "")

	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "B", 9)
	pdf.MultiCell(70, 4.5, bankName, "", "L", false)

	bankBranch := safeStr(data, "seller_bank_branch", "")
	if bankBranch == "" && firm != nil {
		bankBranch = firm.BankBranch
	}
	pdf.SetFont("Arial", "", 8.5)
	if bankBranch != "" {
		pdf.MultiCell(70, 4, bankBranch, "", "L", false)
	}

	swift := safeStr(data, "seller_bank_swift", "")
	if swift == "" && firm != nil {
		swift = firm.BankSWIFT
	}
	if swift != "" {
		pdf.SetFont("Arial", "B", 8.5)
		pdf.MultiCell(70, 4, "SWIFT: "+swift, "", "L", false)
	}

	rightEnd := pdf.GetY()

	maxY := leftEnd
	if rightEnd > maxY {
		maxY = rightEnd
	}

	pdf.SetY(maxY + 8)

	// -- BL REFERENCE --
	pdf.SetX(26)
	pdf.SetFont("Arial", "", 8.5)
	pdf.SetTextColor(71, 85, 105)
	blRef := safeStr(data, "bl_number", "")
	if blRef != "" {
		prod := safeStr(data, "product_name", "")
		blDate := safeStr(data, "bl_date", "")
		pdf.MultiCell(158, 4.5, fmt.Sprintf("This Bill of Exchange is drawn against shipment of %s as per Bill of Lading No. %s dated %s.", prod, blRef, blDate), "", "L", false)
	} else {
		pdf.MultiCell(158, 4.5, "Bill of Lading details to be completed prior to presentation.", "", "L", false)
	}

	// -- SIGNATURES & ACCEPTANCE --
	sigY := frameY + frameH - 45

	// Drawer (Left)
	pdf.SetDrawColor(15, 23, 42)
	pdf.SetLineWidth(0.2)
	pdf.Line(30, sigY, 90, sigY)

	pdf.SetXY(30, sigY+1)
	pdf.SetFont("Arial", "", 7)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(60, 4, "For and on behalf of", "", 2, "L", false, 0, "")

	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(15, 23, 42)
	sellerName := safeStr(data, "seller_name", "")
	if sellerName == "" && firm != nil {
		sellerName = firm.CompanyName
	}
	pdf.CellFormat(60, 4, sellerName, "", 2, "L", false, 0, "")

	pdf.SetFont("Arial", "", 8)
	pdf.CellFormat(60, 4, "Authorised Signatory", "", 2, "L", false, 0, "")

	if firm != nil {
		if fileExists(firm.SignaturePath) {
			pdf.ImageOptions(firm.SignaturePath, 35, sigY-15, 25, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
		}
		if fileExists(firm.CompanyStampPath) {
			pdf.ImageOptions(firm.CompanyStampPath, 70, sigY-20, 25, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
		}
	}

	// Drawee Acceptance (Right)
	pdf.SetDrawColor(150, 150, 150)
	pdf.SetDashPattern([]float64{2, 2}, 0)
	pdf.Line(120, sigY, 180, sigY)
	pdf.SetDashPattern([]float64{}, 0) // reset

	pdf.SetXY(120, sigY+1)
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(60, 4, "Accepted", "", 2, "L", false, 0, "")

	pdf.Ln(3)
	pdf.SetX(120)
	pdf.SetFont("Arial", "", 8)
	pdf.CellFormat(60, 4, "Signature of Drawee: ______________________", "", 2, "L", false, 0, "")
	pdf.CellFormat(60, 4, "Date of Acceptance:  ______________________", "", 2, "L", false, 0, "")

	pdf.SetX(120)
	pdf.SetFont("Arial", "", 7.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.MultiCell(60, 3.5, "The drawee's signature and date in this box constitutes unconditional acceptance of this bill of exchange.", "", "L", false)

	// -- FOOTER --
	pdf.SetY(frameY + frameH + 4)
	pdf.SetFont("Arial", "", 6.5)
	pdf.SetTextColor(150, 150, 150)
	pdf.CellFormat(174, 4, "This document is a negotiable financial instrument. Handle with care.", "", 0, "C", false, 0, "")
}

// Simple number to words converter
func numberToWords(n int64) string {
	if n == 0 {
		return "Zero"
	}

	var words []string

	if n < 0 {
		words = append(words, "Minus")
		n = -n
	}

	units := []string{"", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten", "Eleven", "Twelve", "Thirteen", "Fourteen", "Fifteen", "Sixteen", "Seventeen", "Eighteen", "Nineteen"}
	tens := []string{"", "", "Twenty", "Thirty", "Forty", "Fifty", "Sixty", "Seventy", "Eighty", "Ninety"}
	scales := []string{"", "Thousand", "Million", "Billion"}

	var parts []string

	for i := 0; n > 0; i++ {
		if n%1000 != 0 {
			var part string
			h := (n % 1000) / 100
			t := n % 100

			if h > 0 {
				part += units[h] + " Hundred"
				if t > 0 {
					part += " and "
				}
			}

			if t > 0 {
				if t < 20 {
					part += units[t]
				} else {
					part += tens[t/10]
					if t%10 > 0 {
						part += " " + units[t%10]
					}
				}
			}

			if scales[i] != "" {
				part += " " + scales[i]
			}

			parts = append([]string{part}, parts...)
		}
		n /= 1000
	}

	words = append(words, strings.Join(parts, ", "))
	return strings.Join(words, " ")
}
