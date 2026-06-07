package service

import (
	"fmt"
	"strings"

	"exim-backend/internal/models"

	"github.com/go-pdf/fpdf"
)

func renderSalesContractPDF(pdf *fpdf.Fpdf, data map[string]interface{}, firm *models.FirmProfile) {
	// Enable auto page break for multi-page document
	pdf.SetAutoPageBreak(true, 20)
	pdf.SetFont("Arial", "", 9.5)
	pdf.SetMargins(20, 20, 20)

	// -- LETTERHEAD --
	pdf.SetXY(20, 20)
	if firm != nil && fileExists(firm.CompanyLogoPath) {
		pdf.ImageOptions(firm.CompanyLogoPath, 20, 20, 0, 14, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
		pdf.SetXY(20, 38)
	}
	
	pdf.SetFont("Arial", "B", 18)
	pdf.SetTextColor(15, 23, 42) // Dark Navy
	sellerName := safeStr(data, "seller_name", "")
	if sellerName == "" && firm != nil {
		sellerName = firm.CompanyName
	}
	pdf.CellFormat(85, 6, strings.ToUpper(sellerName), "", 1, "L", false, 0, "")

	// Centre Header
	pdf.SetXY(80, 20)
	pdf.SetFont("Arial", "B", 20)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(60, 8, "SALES CONTRACT", "", 1, "C", false, 0, "")
	pdf.SetX(80)
	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(71, 85, 105) // slate-600
	pdf.CellFormat(60, 4, "International Commercial Agreement", "", 1, "C", false, 0, "")

	// Right Header
	pdf.SetXY(140, 20)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetTextColor(15, 23, 42)
	docNo := safeStr(data, "doc_number", "")
	pdf.CellFormat(50, 4, "Contract No: "+docNo, "", 2, "R", false, 0, "")
	pdf.CellFormat(50, 4, "Date: "+safeStr(data, "date", ""), "", 1, "R", false, 0, "")

	// Border below letterhead
	y := pdf.GetY()
	if y < 45 {
		y = 45
	}
	pdf.SetY(y + 4)
	pdf.SetDrawColor(15, 23, 42)
	pdf.SetLineWidth(0.6)
	pdf.Line(20, pdf.GetY(), 190, pdf.GetY())
	pdf.SetLineWidth(0.2) // reset

	pdf.Ln(6)

	// -- PREAMBLE --
	pdf.SetFont("Arial", "", 9.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.MultiCell(170, 5, fmt.Sprintf("This Sales Contract (the \"Contract\") is entered into on %s by and between:", safeStr(data, "contract_date", "")), "", "L", false)
	pdf.Ln(4)

	// -- PARTIES GRID --
	startY := pdf.GetY()
	colW := 80.0

	// Seller Box
	pdf.SetFillColor(248, 250, 252) // slate-50
	pdf.SetDrawColor(203, 213, 225) // slate-300
	pdf.Rect(20, startY, colW, 35, "FD")
	
	pdf.SetXY(24, startY+4)
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(colW-8, 4, "THE SELLER", "", 1, "L", false, 0, "")
	
	pdf.SetX(24)
	pdf.SetFont("Arial", "B", 10)
	pdf.SetTextColor(15, 23, 42)
	pdf.MultiCell(colW-8, 5, sellerName, "", "L", false)
	
	pdf.SetX(24)
	pdf.SetFont("Arial", "", 8.5)
	pdf.SetTextColor(51, 65, 85)
	sellerAddr := safeStr(data, "seller_address", "")
	if sellerAddr == "" && firm != nil { sellerAddr = firm.CompanyAddress }
	pdf.MultiCell(colW-8, 4, sellerAddr, "", "L", false)
	
	pdf.SetX(24)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.MultiCell(colW-8, 4, safeStr(data, "seller_country", ""), "", "L", false)
	
	sellerY := pdf.GetY()

	// Buyer Box
	pdf.Rect(110, startY, colW, 35, "FD")
	
	pdf.SetXY(114, startY+4)
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(colW-8, 4, "THE BUYER", "", 1, "L", false, 0, "")
	
	pdf.SetX(114)
	pdf.SetFont("Arial", "B", 10)
	pdf.SetTextColor(15, 23, 42)
	pdf.MultiCell(colW-8, 5, safeStr(data, "buyer_name", ""), "", "L", false)
	
	pdf.SetX(114)
	pdf.SetFont("Arial", "", 8.5)
	pdf.SetTextColor(51, 65, 85)
	pdf.MultiCell(colW-8, 4, safeStr(data, "buyer_address", ""), "", "L", false)
	
	pdf.SetX(114)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.MultiCell(colW-8, 4, safeStr(data, "buyer_country", ""), "", "L", false)
	
	buyerY := pdf.GetY()
	
	maxY := sellerY
	if buyerY > maxY { maxY = buyerY }
	if maxY < startY + 35 { maxY = startY + 35 }
	
	pdf.SetY(maxY + 6)
	
	pdf.SetFont("Arial", "I", 9.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.MultiCell(170, 5, "WHEREAS the Seller agrees to sell and the Buyer agrees to buy the goods described herein subject to the terms and conditions set out below:", "", "L", false)
	pdf.Ln(6)

	// -- ARTICLE HELPER --
	renderHeader := func(title string) {
		pdf.SetFont("Arial", "B", 10.5)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(170, 6, title, "B", 1, "L", false, 0, "")
		pdf.Ln(2)
	}

	// -- ARTICLE 1: GOODS --
	renderHeader("ARTICLE 1 — GOODS AND SPECIFICATIONS")
	
	pdf.SetFillColor(241, 245, 249) // slate-100
	pdf.SetDrawColor(203, 213, 225) // slate-300
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(60, 7, " Product", "1", 0, "L", true, 0, "")
	pdf.CellFormat(80, 7, " Quality / Specs", "1", 0, "L", true, 0, "")
	pdf.CellFormat(30, 7, " Origin", "1", 1, "C", true, 0, "")
	
	pdf.SetFont("Arial", "", 9)
	y = pdf.GetY()
	
	prod := safeStr(data, "product_name", "")
	specs := safeStr(data, "technical_specifications", safeStr(data, "specifications", "As per standard export quality."))
	origin := safeStr(data, "origin_country", "")
	
	descLines := pdf.SplitLines([]byte(specs), 78)
	rowH := 10.0 + float64(len(descLines))*4.5
	if rowH < 15.0 { rowH = 15.0 }
	
	pdf.Rect(20, y, 60, rowH, "D")
	pdf.Rect(80, y, 80, rowH, "D")
	pdf.Rect(160, y, 30, rowH, "D")
	
	pdf.SetXY(21, y+2)
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(58, 4.5, prod, "", 2, "L", false, 0, "")
	pdf.SetFont("Arial", "", 8)
	pdf.SetTextColor(71, 85, 105)
	if hs := safeStr(data, "hs_code", ""); hs != "" {
		pdf.CellFormat(58, 4, "HS Code: "+hs, "", 1, "L", false, 0, "")
	}
	
	pdf.SetXY(81, y+2)
	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(15, 23, 42)
	pdf.MultiCell(78, 4.5, specs, "", "L", false)
	
	pdf.SetXY(160, y+2)
	pdf.CellFormat(30, 4.5, origin, "", 0, "C", false, 0, "")
	
	pdf.SetY(y + rowH + 2)
	pdf.SetFont("Arial", "", 9.5)
	pdf.MultiCell(170, 5, "Packaging: "+safeStr(data, "packaging_details", "Standard export packaging."), "", "L", false)
	pdf.Ln(4)

	// -- ARTICLE 2: QUANTITY AND PRICE --
	renderHeader("ARTICLE 2 — QUANTITY AND PRICE")
	
	pdf.SetFillColor(241, 245, 249)
	pdf.SetDrawColor(203, 213, 225)
	pdf.SetFont("Arial", "B", 9)
	curr := safeStr(data, "currency", "USD")
	pdf.CellFormat(50, 7, " Quantity", "1", 0, "C", true, 0, "")
	pdf.CellFormat(60, 7, " Unit Price ("+curr+")", "1", 0, "R", true, 0, "")
	pdf.CellFormat(60, 7, " Total Amount ("+curr+")", "1", 1, "R", true, 0, "")
	
	pdf.SetFont("Arial", "", 9.5)
	qty := safeStr(data, "quantity_with_unit", safeStr(data, "quantity", ""))
	uPrice := safeStr(data, "unit_price", "")
	total := safeStr(data, "total_value", safeStr(data, "total_contract_value", ""))
	
	pdf.CellFormat(50, 8, qty, "1", 0, "C", false, 0, "")
	pdf.CellFormat(60, 8, uPrice, "1", 0, "R", false, 0, "")
	pdf.SetFont("Arial", "B", 9.5)
	pdf.CellFormat(60, 8, total, "1", 1, "R", false, 0, "")
	
	pdf.Ln(2)
	pdf.SetFont("Arial", "", 9.5)
	incoterm := safeStr(data, "incoterm", "")
	pol := safeStr(data, "port_of_loading", "")
	pdf.MultiCell(170, 5, fmt.Sprintf("The agreed total contract value is exactly %s %s. Price is on %s %s basis.", curr, total, incoterm, pol), "", "L", false)
	pdf.Ln(4)

	// -- ARTICLE 3: PAYMENT TERMS --
	renderHeader("ARTICLE 3 — PAYMENT TERMS")
	payTerm := safeStr(data, "payment_terms", safeStr(data, "payment_method", "Telegraphic Transfer"))
	pdf.SetFont("Arial", "", 9.5)
	pdf.MultiCell(170, 5, fmt.Sprintf("Payment shall be made via %s. The Buyer agrees to remit funds to the Seller's designated bank account as detailed below:", payTerm), "", "L", false)
	pdf.Ln(2)
	
	bankY := pdf.GetY()
	pdf.SetFillColor(248, 250, 252)
	pdf.Rect(20, bankY, 170, 30, "FD")
	
	pdf.SetXY(24, bankY+2)
	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(40, 5, "Bank Name:", "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(120, 5, safeStr(data, "seller_bank_name", safeStr(data, "bank_name", "")), "", 1, "L", false, 0, "")
	
	if branch := safeStr(data, "bank_branch", ""); branch != "" {
		pdf.SetX(24)
		pdf.SetFont("Arial", "", 9)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(40, 5, "Branch:", "", 0, "L", false, 0, "")
		pdf.SetFont("Arial", "B", 9)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(120, 5, branch, "", 1, "L", false, 0, "")
	}
	
	pdf.SetX(24)
	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(40, 5, "Account Number:", "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(120, 5, safeStr(data, "bank_account_no", ""), "", 1, "L", false, 0, "")
	
	pdf.SetX(24)
	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(40, 5, "SWIFT / BIC:", "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(120, 5, safeStr(data, "bank_swift", safeStr(data, "seller_bank_swift", "")), "", 1, "L", false, 0, "")
	
	if iban := safeStr(data, "bank_iban", ""); iban != "" {
		pdf.SetX(24)
		pdf.SetFont("Arial", "", 9)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(40, 5, "IBAN:", "", 0, "L", false, 0, "")
		pdf.SetFont("Arial", "B", 9)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(120, 5, iban, "", 1, "L", false, 0, "")
	}
	
	pdf.SetY(pdf.GetY() + 6)

	// -- ARTICLE 4: SHIPMENT AND DELIVERY --
	renderHeader("ARTICLE 4 — SHIPMENT AND DELIVERY")
	
	renderList := func(label, value string) {
		pdf.SetFont("Arial", "B", 9.5)
		pdf.CellFormat(50, 5, "\x95  "+label+":", "", 0, "L", false, 0, "")
		pdf.SetFont("Arial", "", 9.5)
		pdf.CellFormat(120, 5, value, "", 1, "L", false, 0, "")
	}
	
	renderList("Incoterm", strings.ToUpper(incoterm)+" (Incoterms 2020)")
	renderList("Port of Loading", pol)
	renderList("Port of Destination", safeStr(data, "port_of_destination", safeStr(data, "port_of_discharge", "")))
	renderList("Latest Shipment Date", safeStr(data, "latest_shipment_date", safeStr(data, "vessel_etd", "TBA")))
	renderList("Partial Shipments", "Not Allowed unless agreed in writing.")
	renderList("Transhipment", "Not Allowed unless agreed in writing.")
	pdf.Ln(4)

	// -- ARTICLE 5: DOCUMENTS REQUIRED --
	renderHeader("ARTICLE 5 — DOCUMENTS REQUIRED")
	pdf.SetFont("Arial", "", 9.5)
	pdf.MultiCell(170, 5, "The Seller shall provide the following documents to the Buyer or the Buyer's negotiating bank:", "", "L", false)
	pdf.CellFormat(170, 5, "  \x95  Commercial Invoice (3 originals)", "", 1, "L", false, 0, "")
	pdf.CellFormat(170, 5, "  \x95  Full Set of Clean On Board Ocean Bills of Lading (3/3 originals)", "", 1, "L", false, 0, "")
	pdf.CellFormat(170, 5, "  \x95  Packing List (3 originals)", "", 1, "L", false, 0, "")
	pdf.CellFormat(170, 5, "  \x95  Certificate of Origin (1 original)", "", 1, "L", false, 0, "")
	pdf.Ln(4)

	// -- ARTICLE 6: FORCE MAJEURE --
	renderHeader("ARTICLE 6 — FORCE MAJEURE")
	pdf.SetFont("Arial", "", 9.5)
	pdf.MultiCell(170, 5, "Neither party shall be liable for any failure or delay in performing its obligations under this Contract where such failure or delay results from any cause beyond the reasonable control of that party including but not limited to acts of God, war, terrorism, civil unrest, government action, labour disputes, fire, flood, epidemic, or port closures. The affected party shall notify the other party within 7 business days of the occurrence of such event.", "", "L", false)
	pdf.Ln(4)

	// -- ARTICLE 7: GOVERNING LAW & DISPUTE RESOLUTION --
	renderHeader("ARTICLE 7 — GOVERNING LAW & DISPUTE RESOLUTION")
	pdf.SetFont("Arial", "", 9.5)
	
	govLaw := safeStr(data, "governing_law", "English Law and the United Nations Convention on Contracts for the International Sale of Goods (CISG)")
	arbInst := safeStr(data, "arbitration_institution", "Singapore International Arbitration Centre (SIAC)")
	arbCity := safeStr(data, "arbitration_city", safeStr(data, "governing_law_place", "Singapore"))
	
	pdf.MultiCell(170, 5, fmt.Sprintf("This Contract shall be governed by and construed in accordance with %s. Any dispute arising out of this contract shall be finally settled by arbitration at %s in the city of %s.", govLaw, arbInst, arbCity), "", "L", false)
	pdf.Ln(4)

	// -- SIGNATURES --
	// Ensure we don't break mid-signature
	if pdf.GetY() > 210 {
		pdf.AddPage()
	} else {
		pdf.Ln(10)
	}

	sigY := pdf.GetY()
	
	// Seller Signature Block
	pdf.SetXY(20, sigY)
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(80, 5, "FOR AND ON BEHALF OF SELLER", "", 1, "L", false, 0, "")
	
	if firm != nil {
		if fileExists(firm.CompanyStampPath) {
			pdf.ImageOptions(firm.CompanyStampPath, 20, sigY+10, 25, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
		}
		if fileExists(firm.SignaturePath) {
			pdf.ImageOptions(firm.SignaturePath, 35, sigY+12, 30, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
		}
	}
	
	pdf.SetDrawColor(15, 23, 42)
	pdf.Line(20, sigY+35, 90, sigY+35)
	
	pdf.SetXY(20, sigY+36)
	pdf.SetFont("Arial", "B", 9.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(80, 5, safeStr(data, "signatory_name", "Authorized Signatory"), "", 1, "L", false, 0, "")
	pdf.SetFont("Arial", "", 8.5)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(80, 4, sellerName, "", 1, "L", false, 0, "")

	// Buyer Signature Block
	pdf.SetXY(110, sigY)
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(80, 5, "FOR AND ON BEHALF OF BUYER", "", 1, "L", false, 0, "")
	
	pdf.SetXY(110, sigY+20)
	pdf.SetFont("Arial", "I", 8)
	pdf.SetTextColor(203, 213, 225)
	pdf.CellFormat(80, 5, "[ Buyer's Stamp & Signature ]", "", 1, "C", false, 0, "")
	
	pdf.SetDrawColor(15, 23, 42)
	pdf.Line(110, sigY+35, 180, sigY+35)
	
	pdf.SetXY(110, sigY+36)
	pdf.SetFont("Arial", "B", 9.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(80, 5, "Authorized Signatory", "", 1, "L", false, 0, "")
	pdf.SetFont("Arial", "", 8.5)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(80, 4, safeStr(data, "buyer_name", ""), "", 1, "L", false, 0, "")
}
