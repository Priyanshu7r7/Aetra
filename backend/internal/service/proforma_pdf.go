package service

import (
	"strings"

	"exim-backend/internal/models"

	"github.com/go-pdf/fpdf"
)

func renderProformaInvoicePDF(pdf *fpdf.Fpdf, data map[string]interface{}, firm *models.FirmProfile) {
	// Setup document font and margins
	pdf.SetFont("Arial", "", 9.5)
	pdf.SetMargins(20, 20, 20)

	// A4 is 210 x 297 mm
	// Margins are 20, 20
	// Usable width = 170

	// Header: Letterhead
	pdf.SetXY(20, 20)
	if firm != nil && fileExists(firm.CompanyLogoPath) {
		pdf.ImageOptions(firm.CompanyLogoPath, 20, 20, 0, 14, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
		pdf.SetXY(20, 38)
	}
	
	pdf.SetFont("Arial", "B", 16)
	pdf.SetTextColor(15, 23, 42) // Dark Navy
	sellerName := safeStr(data, "seller_name", "")
	if sellerName == "" && firm != nil {
		sellerName = firm.CompanyName
	}
	pdf.CellFormat(85, 6, strings.ToUpper(sellerName), "", 1, "L", false, 0, "")
	
	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(71, 85, 105) // slate-600
	sellerAddr := safeStr(data, "seller_address", "")
	if sellerAddr == "" && firm != nil {
		sellerAddr = firm.CompanyAddress
	}
	pdf.MultiCell(85, 4, sellerAddr, "", "L", false)

	// Header: Right Side
	pdf.SetXY(110, 20)
	pdf.SetFont("Arial", "B", 20)
	pdf.SetTextColor(30, 58, 138) // blue-900 (#1e3a8a)
	pdf.CellFormat(80, 8, "PROFORMA INVOICE", "", 1, "R", false, 0, "")

	pdf.SetXY(110, 32)
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(100, 116, 139) // slate-500
	pdf.CellFormat(25, 5, "PI No:", "", 0, "R", false, 0, "")
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(15, 23, 42)
	docNo := safeStr(data, "doc_number", "")
	pdf.CellFormat(55, 5, docNo, "", 1, "R", false, 0, "")

	pdf.SetX(110)
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(25, 5, "Date:", "", 0, "R", false, 0, "")
	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(55, 5, safeStr(data, "date", ""), "", 1, "R", false, 0, "")

	pdf.SetX(110)
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(25, 5, "Validity:", "", 0, "R", false, 0, "")
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(185, 28, 28) // red-700 (#b91c1c)
	pdf.CellFormat(55, 5, safeStr(data, "validity", "30 Days"), "", 1, "R", false, 0, "")

	// Border below letterhead
	y := pdf.GetY()
	if y < 45 {
		y = 45
	}
	pdf.SetY(y + 2)
	pdf.SetDrawColor(30, 58, 138)
	pdf.SetLineWidth(0.8)
	pdf.Line(20, pdf.GetY(), 190, pdf.GetY())
	pdf.SetLineWidth(0.2) // reset

	pdf.Ln(6)

	// Parties Grid
	startY := pdf.GetY()

	// Exporter / Seller Box
	pdf.SetDrawColor(30, 58, 138)
	pdf.SetLineWidth(0.8)
	pdf.Line(20, startY, 100, startY)
	pdf.SetLineWidth(0.2)
	pdf.SetDrawColor(226, 232, 240)
	
	pdf.SetFillColor(248, 250, 252) // slate-50
	pdf.Rect(20, startY, 80, 35, "F")
	
	pdf.SetXY(25, startY+4)
	pdf.SetFont("Arial", "B", 10)
	pdf.SetTextColor(30, 58, 138)
	pdf.CellFormat(70, 5, "EXPORTER / SELLER", "", 1, "L", false, 0, "")
	
	pdf.SetX(25)
	pdf.SetFont("Arial", "B", 11)
	pdf.SetTextColor(15, 23, 42)
	pdf.MultiCell(70, 5, sellerName, "", "L", false)
	
	pdf.SetX(25)
	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(51, 65, 85)
	pdf.MultiCell(70, 4, sellerAddr, "", "L", false)

	pdf.Ln(1)
	pdf.SetX(25)
	pdf.SetFont("Arial", "", 8.5)
	pdf.SetTextColor(71, 85, 105)
	if tax1 := safeStr(data, "seller_tax_slot1_value", ""); tax1 != "" {
		pdf.CellFormat(70, 4, safeStr(data, "seller_tax_slot1_label", "")+": "+tax1, "", 1, "L", false, 0, "")
	}
	pdf.SetX(25)
	if tax2 := safeStr(data, "seller_tax_slot2_value", ""); tax2 != "" {
		pdf.CellFormat(70, 4, safeStr(data, "seller_tax_slot2_label", "")+": "+tax2, "", 1, "L", false, 0, "")
	}
	
	sellerY := pdf.GetY()

	// Importer / Buyer Box
	pdf.SetDrawColor(30, 58, 138)
	pdf.SetLineWidth(0.8)
	pdf.Line(110, startY, 190, startY)
	pdf.SetLineWidth(0.2)
	
	pdf.SetFillColor(248, 250, 252)
	pdf.Rect(110, startY, 80, 35, "F")
	
	pdf.SetXY(115, startY+4)
	pdf.SetFont("Arial", "B", 10)
	pdf.SetTextColor(30, 58, 138)
	pdf.CellFormat(70, 5, "IMPORTER / BUYER", "", 1, "L", false, 0, "")
	
	pdf.SetX(115)
	pdf.SetFont("Arial", "B", 11)
	pdf.SetTextColor(15, 23, 42)
	pdf.MultiCell(70, 5, safeStr(data, "buyer_name", ""), "", "L", false)
	
	pdf.SetX(115)
	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(51, 65, 85)
	pdf.MultiCell(70, 4, safeStr(data, "buyer_address", ""), "", "L", false)
	
	pdf.SetX(115)
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(15, 23, 42)
	pdf.MultiCell(70, 5, safeStr(data, "buyer_country", ""), "", "L", false)
	
	buyerY := pdf.GetY()
	
	maxY := sellerY
	if buyerY > maxY { maxY = buyerY }
	if maxY < startY + 35 { maxY = startY + 35 }
	
	pdf.SetY(maxY + 6)

	// Product / Pricing Table
	pdf.SetFillColor(30, 58, 138) // #1e3a8a
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Arial", "B", 9)
	pdf.SetDrawColor(203, 213, 225) // slate-300
	
	w1, w2, w3, w4, w5 := 68.0, 20.0, 20.0, 25.0, 37.0
	curr := safeStr(data, "currency", "USD")
	
	pdf.CellFormat(w1, 7, " PRODUCT DESCRIPTION", "1", 0, "L", true, 0, "")
	pdf.CellFormat(w2, 7, " HS CODE", "1", 0, "C", true, 0, "")
	pdf.CellFormat(w3, 7, " QTY", "1", 0, "R", true, 0, "")
	pdf.CellFormat(w4, 7, " UNIT PRICE ("+curr+")", "1", 0, "R", true, 0, "")
	pdf.CellFormat(w5, 7, " TOTAL AMOUNT ("+curr+")", "1", 1, "R", true, 0, "")

	// Data Row
	pdf.SetFillColor(255, 255, 255)
	pdf.SetTextColor(15, 23, 42)
	
	y = pdf.GetY()
	
	// Cell heights calculation
	desc := safeStr(data, "product_name", "")
	origin := safeStr(data, "origin_country", "")
	quality := safeStr(data, "quality_grade", "")
	tech := safeStr(data, "technical_specifications", "")
	
	// Pre-calculate description cell height
	pdf.SetFont("Arial", "", 8.5)
	descLines := pdf.SplitLines([]byte(tech), w1-2)
	rowH := 12.0 + float64(len(descLines))*4.0
	if quality != "" { rowH += 4.0 }
	if rowH < 15.0 { rowH = 15.0 }
	
	// Draw borders
	pdf.Rect(20, y, w1, rowH, "D")
	pdf.Rect(20+w1, y, w2, rowH, "D")
	pdf.Rect(20+w1+w2, y, w3, rowH, "D")
	pdf.Rect(20+w1+w2+w3, y, w4, rowH, "D")
	pdf.Rect(20+w1+w2+w3+w4, y, w5, rowH, "D")
	
	// Product Description
	pdf.SetXY(21, y+2)
	pdf.SetFont("Arial", "B", 10.5)
	pdf.CellFormat(w1-2, 5, desc, "", 2, "L", false, 0, "")
	pdf.SetFont("Arial", "", 8.5)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(w1-2, 4, "Origin: "+origin, "", 2, "L", false, 0, "")
	if quality != "" {
		pdf.CellFormat(w1-2, 4, "Quality: "+quality, "", 2, "L", false, 0, "")
	}
	if tech != "" {
		pdf.SetXY(21, pdf.GetY()+1)
		pdf.MultiCell(w1-2, 4, tech, "", "L", false)
	}

	// Columns
	pdf.SetXY(20+w1, y+2)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(w2, 5, safeStr(data, "hs_code", ""), "", 0, "C", false, 0, "")
	
	pdf.SetXY(20+w1+w2, y+2)
	pdf.CellFormat(w3-2, 5, safeStr(data, "quantity_with_unit", ""), "", 0, "R", false, 0, "")
	
	pdf.SetXY(20+w1+w2+w3, y+2)
	pdf.SetFont("Arial", "", 9.5)
	pdf.CellFormat(w4-2, 5, safeStr(data, "unit_price", ""), "", 0, "R", false, 0, "")
	
	pdf.SetXY(20+w1+w2+w3+w4, y+2)
	pdf.SetFont("Arial", "B", 9.5)
	pdf.CellFormat(w5-2, 5, safeStr(data, "total_value", ""), "", 0, "R", false, 0, "")

	pdf.SetY(y + rowH)

	// Footer / Totals
	pdf.SetFillColor(241, 245, 249) // slate-100
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(w1+w2+w3, 8, "", "", 0, "C", false, 0, "")
	pdf.CellFormat(w4, 8, "TOTAL PAYABLE: ", "1", 0, "R", true, 0, "")
	
	pdf.SetTextColor(30, 58, 138)
	pdf.SetFont("Arial", "B", 11)
	pdf.CellFormat(w5, 8, curr+" "+safeStr(data, "total_value", ""), "1", 1, "R", true, 0, "")
	
	if words := safeStr(data, "total_amount_words", ""); words != "" {
		pdf.SetTextColor(71, 85, 105)
		pdf.SetFont("Arial", "I", 8)
		pdf.CellFormat(w1+w2+w3, 5, "", "", 0, "C", false, 0, "")
		pdf.CellFormat(w4+w5, 5, "Amount in words: "+words, "", 1, "R", false, 0, "")
	}

	pdf.Ln(6)

	// Commercial Terms & Bank Details Grid
	termY := pdf.GetY()
	
	// Left: Commercial Terms
	pdf.SetFont("Arial", "B", 10)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(80, 5, "COMMERCIAL TERMS", "B", 1, "L", false, 0, "")
	pdf.Ln(2)
	
	renderTermRow := func(label, value string, x, w float64) {
		pdf.SetX(x)
		pdf.SetFont("Arial", "B", 8.5)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(w*0.4, 5, label, "B", 0, "L", false, 0, "")
		
		pdf.SetFont("Arial", "B", 8.5)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(w*0.6, 5, value, "B", 1, "L", false, 0, "")
	}
	
	incoterm := safeStr(data, "incoterm", "") + " " + safeStr(data, "port_of_loading", "")
	renderTermRow("Incoterm:", incoterm, 20, 80)
	renderTermRow("Payment Method:", safeStr(data, "payment_method", ""), 20, 80)
	renderTermRow("Port of Loading:", safeStr(data, "port_of_loading", ""), 20, 80)
	renderTermRow("Port of Discharge:", safeStr(data, "port_of_destination", ""), 20, 80)
	
	leftY := pdf.GetY()

	// Right: Bank Details
	pdf.SetXY(110, termY)
	pdf.SetFont("Arial", "B", 10)
	pdf.SetTextColor(30, 58, 138)
	pdf.CellFormat(80, 5, "PAYMENT INSTRUCTIONS (VIA WIRE TRANSFER)", "B", 1, "L", false, 0, "")
	pdf.Ln(2)
	
	pdf.SetXY(110, pdf.GetY())
	pdf.SetFillColor(248, 250, 252)
	pdf.SetDrawColor(203, 213, 225)
	
	boxY := pdf.GetY()
	pdf.Rect(110, boxY, 80, 28, "FD")
	
	renderBankRow := func(label, value string, x, w, y float64) {
		pdf.SetXY(x, y)
		pdf.SetFont("Arial", "", 8.5)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(w*0.35, 5, label, "", 0, "L", false, 0, "")
		
		pdf.SetFont("Arial", "B", 8.5)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(w*0.65, 5, value, "", 1, "L", false, 0, "")
	}
	
	renderBankRow("Bank Name:", safeStr(data, "bank_name", ""), 112, 76, boxY+1)
	renderBankRow("Account No:", safeStr(data, "bank_account_no", ""), 112, 76, boxY+6)
	renderBankRow("SWIFT / BIC:", safeStr(data, "seller_bank_swift", ""), 112, 76, boxY+11)
	renderBankRow("IBAN:", safeStr(data, "bank_iban", ""), 112, 76, boxY+16)
	renderBankRow("Branch:", safeStr(data, "bank_branch", ""), 112, 76, boxY+21)
	
	rightY := boxY + 28

	maxY = leftY
	if rightY > maxY { maxY = rightY }
	
	pdf.SetY(maxY + 10)

	// Sign-off Block
	sigY := pdf.GetY()
	
	// Left: Declaration
	pdf.SetFont("Arial", "I", 8)
	pdf.SetTextColor(100, 116, 139)
	declaration := "This Proforma Invoice is issued in good faith as an estimate of the transaction. All values are subject to revision until the Final Commercial Invoice is issued post-shipment."
	pdf.MultiCell(80, 4, declaration, "", "L", false)
	
	// Right: Signature
	pdf.SetXY(130, sigY)
	pdf.SetFont("Arial", "I", 8.5)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(60, 4, "For and on behalf of,", "", 1, "L", false, 0, "")
	
	pdf.SetX(130)
	pdf.SetFont("Arial", "B", 11)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(60, 5, sellerName, "", 1, "L", false, 0, "")
	
	// Draw signature/stamp
	sigEndY := pdf.GetY() + 18
	if firm != nil {
		if fileExists(firm.CompanyStampPath) {
			pdf.ImageOptions(firm.CompanyStampPath, 130, pdf.GetY()+2, 25, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
		}
		if fileExists(firm.SignaturePath) {
			pdf.ImageOptions(firm.SignaturePath, 140, pdf.GetY()+3, 30, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
		}
	}
	
	pdf.SetXY(130, sigEndY)
	pdf.SetDrawColor(15, 23, 42)
	pdf.Line(130, sigEndY, 190, sigEndY)
	pdf.SetXY(130, sigEndY+1)
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(60, 4, "Authorized Signatory", "", 1, "L", false, 0, "")
}
