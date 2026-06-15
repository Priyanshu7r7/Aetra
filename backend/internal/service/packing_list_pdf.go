package service

import (
	"fmt"

	"exim-backend/internal/models"

	"github.com/go-pdf/fpdf"
)

func renderPackingListPDF(pdf *AetraPdf, data map[string]interface{}, firm *models.FirmProfile) {
	// Setup document font and margins
	pdf.SetFont("Arial", "", 9)
	pdf.SetMargins(18, 15, 18)

	// -- HEADER BAND --
	pdf.SetFillColor(15, 23, 42) // Dark Navy
	pdf.Rect(0, 0, 210, 22, "F")

	// Left Zone (35%)
	if firm != nil && fileExists(firm.CompanyLogoPath) {
		pdf.ImageOptions(firm.CompanyLogoPath, 18, 3, 0, 16, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
	} else if firm != nil {
		pdf.SetXY(18, 8)
		pdf.SetFont("Arial", "BI", 14)
		pdf.SetTextColor(255, 255, 255)
		pdf.CellFormat(73.5-18, 6, firm.CompanyName, "", 0, "L", false, 0, "")
	}

	// Centre Zone (30%)
	pdf.SetXY(73.5, 7)
	pdf.SetFont("Arial", "B", 15)
	pdf.SetTextColor(255, 255, 255)
	pdf.CellFormat(63, 6, "PACKING LIST", "", 2, "C", false, 0, "")

	// Right Zone (35%)
	docNo := safeStr(data, "doc_number", "")
	pdf.SetXY(140, 5)
	pdf.SetFont("Arial", "", 7)
	pdf.SetTextColor(200, 200, 200)
	pdf.CellFormat(52, 3, "PACKING LIST NO.", "", 2, "R", false, 0, "")
	pdf.SetFont("Arial", "B", 10)
	pdf.SetTextColor(255, 255, 255)
	pdf.CellFormat(52, 4, docNo, "", 2, "R", false, 0, "")
	
	pdf.SetFont("Arial", "", 7)
	pdf.SetTextColor(200, 200, 200)
	pdf.CellFormat(52, 3, "DATE", "", 2, "R", false, 0, "")
	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(255, 255, 255)
	pdf.CellFormat(52, 4, safeStr(data, "date", "—"), "", 2, "R", false, 0, "")
	
	pdf.SetFont("Arial", "", 7)
	pdf.SetTextColor(200, 200, 200)
	pdf.CellFormat(52, 3, "PAGE", "", 2, "R", false, 0, "")
	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(255, 255, 255)
	pdf.CellFormat(52, 4, fmt.Sprintf("%d", pdf.PageNo()), "", 0, "R", false, 0, "")

	// -- TEAL ACCENT LINE --
	pdf.SetFillColor(20, 184, 166) // Teal
	pdf.Rect(0, 22, 210, 0.7, "F") // ~2pt height
	
	pdf.SetY(24)

	// -- REFERENCE ROW --
	pdf.SetFillColor(241, 245, 249) // Light grey
	pdf.Rect(0, 24, 210, 8, "F")
	pdf.SetXY(18, 24)
	pdf.SetFont("Arial", "", 8)
	pdf.SetTextColor(100, 116, 139) // Grey
	pdf.CellFormat(87, 8, "Packing List Reference: " + docNo, "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 8)
	pdf.SetTextColor(15, 23, 42) // Dark
	ciRef := safeStr(data, "invoice_reference", "")
	if ciRef == "" { ciRef = "Pending CI" }
	pdf.CellFormat(87, 8, "Commercial Invoice Ref: " + ciRef, "", 1, "R", false, 0, "")

	pdf.SetY(35)

	// -- PARTIES TABLE --
	colW := 84.5
	gap := 5.0
	
	startY := pdf.GetY()
	
	// Headings
	pdf.SetFillColor(248, 250, 252)
	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "B", 7)
	pdf.CellFormat(colW, 5, " SELLER / EXPORTER", "", 0, "L", true, 0, "")
	pdf.CellFormat(gap, 5, "", "", 0, "C", false, 0, "")
	pdf.CellFormat(colW, 5, " BUYER / CONSIGNEE", "", 1, "L", true, 0, "")

	// Left Content (Seller)
	pdf.SetY(startY + 6)
	pdf.SetFont("Arial", "B", 10)
	pdf.SetTextColor(15, 23, 42)
	sellerName := safeStr(data, "seller_name", "")
	if sellerName == "" && firm != nil { sellerName = firm.CompanyName }
	pdf.MultiCell(colW, 4.5, sellerName, "", "L", false)
	
	pdf.SetFont("Arial", "", 8.5)
	sellerAddr := safeStr(data, "seller_address", "")
	if sellerAddr == "" && firm != nil { sellerAddr = firm.CompanyAddress }
	pdf.MultiCell(colW, 4, sellerAddr, "", "L", false)
	
	pdf.Ln(1)
	sellerTaxLabel := safeStr(data, "seller_tax_slot1_label", "")
	sellerTaxVal := safeStr(data, "seller_tax_slot1_value", "")
	if sellerTaxLabel != "" && sellerTaxVal != "" {
		pdf.MultiCell(colW, 4, fmt.Sprintf("%s: %s", sellerTaxLabel, sellerTaxVal), "", "L", false)
	}
	
	gstin := safeStr(data, "seller_tax_slot2_value", "")
	if safeStr(data, "seller_tax_slot2_label", "") == "GSTIN" && gstin != "" {
		pdf.MultiCell(colW, 4, fmt.Sprintf("GSTIN: %s", gstin), "", "L", false)
	}

	pdf.Ln(1)
	bankName := safeStr(data, "seller_bank_name", "")
	if bankName == "" && firm != nil { bankName = firm.BankName }
	if bankName != "" {
		pdf.MultiCell(colW, 4, bankName, "", "L", false)
	}
	swift := safeStr(data, "seller_bank_swift", "")
	if swift == "" && firm != nil { swift = firm.BankSWIFT }
	if swift != "" {
		pdf.SetFont("Arial", "B", 8.5)
		pdf.MultiCell(colW, 4, "SWIFT: " + swift, "", "L", false)
		pdf.SetFont("Arial", "", 8.5)
	}
	acc := safeStr(data, "seller_bank_account", "")
	if acc == "" && firm != nil { acc = firm.BankAccountNo }
	if acc != "" {
		pdf.MultiCell(colW, 4, "A/C: " + acc, "", "L", false)
	}

	leftY := pdf.GetY()

	// Right Content (Buyer/Consignee)
	buyerName := safeStr(data, "buyer_name", "")
	pdf.SetXY(18 + colW + gap, startY + 6)
	pdf.SetFont("Arial", "B", 10)
	pdf.MultiCell(colW, 4.5, buyerName, "", "L", false)
	pdf.SetX(18 + colW + gap)
	pdf.SetFont("Arial", "", 8.5)
	pdf.MultiCell(colW, 4, safeStr(data, "buyer_address", ""), "", "L", false)
	pdf.SetX(18 + colW + gap)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.MultiCell(colW, 4, safeStr(data, "buyer_country", ""), "", "L", false)
	
	email := safeStr(data, "buyer_email", "")
	if email != "" {
		pdf.SetX(18 + colW + gap)
		pdf.SetFont("Arial", "", 8.5)
		pdf.MultiCell(colW, 4, email, "", "L", false)
	}
	
	// CONSIGNEE AND NOTIFY PARTY
	pdf.Ln(2)
	pdf.SetX(18 + colW + gap)
	pdf.SetFont("Arial", "B", 7)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(colW, 4, "CONSIGNEE (if different from buyer):", "", 1, "L", false, 0, "")
	pdf.SetX(18 + colW + gap)
	pdf.SetFont("Arial", "", 8.5)
	pdf.SetTextColor(15, 23, 42)
	
	consignee := safeStr(data, "consignee_name", "")
	if consignee == "" || consignee == buyerName {
		consignee = "Same as Buyer"
	}
	pdf.MultiCell(colW, 4, consignee, "", "L", false)
	
	pdf.Ln(1)
	pdf.SetX(18 + colW + gap)
	pdf.SetFont("Arial", "B", 7)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(colW, 4, "NOTIFY PARTY:", "", 1, "L", false, 0, "")
	pdf.SetX(18 + colW + gap)
	pdf.SetFont("Arial", "", 8.5)
	pdf.SetTextColor(15, 23, 42)
	
	notifyParty := safeStr(data, "notify_party", "")
	if notifyParty == "" || notifyParty == buyerName {
		notifyParty = "Same as Buyer"
	}
	pdf.MultiCell(colW, 4, notifyParty, "", "L", false)

	rightY := pdf.GetY()
	
	maxY := leftY
	if rightY > maxY { maxY = rightY }
	
	pdf.SetY(maxY + 4)

	// -- SHIPPING REFERENCES ROW --
	pdf.SetDrawColor(226, 232, 240)
	pdf.SetFillColor(248, 250, 252)
	cellW := 174.0 / 4.0
	
	pdf.SetTextColor(100, 116, 139)
	pdf.SetFont("Arial", "", 7)
	pdf.CellFormat(cellW, 4, " BL NUMBER", "LRT", 0, "L", true, 0, "")
	pdf.CellFormat(cellW, 4, " VESSEL / VOYAGE", "LRT", 0, "L", true, 0, "")
	pdf.CellFormat(cellW, 4, " PORT OF LOADING", "LRT", 0, "L", true, 0, "")
	pdf.CellFormat(cellW, 4, " PORT OF DESTINATION", "LRT", 1, "L", true, 0, "")

	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "B", 8.5)
	blNumber := safeStr(data, "bl_awb_number", "")
	if blNumber == "" { blNumber = "To be updated" }
	vessel := safeStr(data, "vessel_name", "")
	if vessel == "" { vessel = "TBC" }
	
	pdf.CellFormat(cellW, 5, " "+blNumber, "LRB", 0, "L", true, 0, "")
	pdf.CellFormat(cellW, 5, " "+vessel, "LRB", 0, "L", true, 0, "")
	pdf.CellFormat(cellW, 5, " "+safeStr(data, "port_of_loading", ""), "LRB", 0, "L", true, 0, "")
	pdf.CellFormat(cellW, 5, " "+safeStr(data, "port_of_destination", ""), "LRB", 1, "L", true, 0, "")

	// -- CONTAINER AND SEAL INFORMATION BLOCK --
	pdf.SetDrawColor(226, 232, 240)
	pdf.SetFillColor(241, 245, 249) // very light grey background
	containerY := pdf.GetY()
	pdf.Rect(18, containerY, 174, 18, "FD") // approximate height
	
	pdf.SetXY(18, containerY+2)
	pdf.SetTextColor(100, 116, 139)
	pdf.SetFont("Arial", "B", 7)
	pdf.CellFormat(87, 4, " Container Number(s):", "", 0, "L", false, 0, "")
	pdf.CellFormat(87, 4, " Seal Number(s):", "", 1, "L", false, 0, "")
	
	pdf.SetX(18)
	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "", 8.5)
	pdf.CellFormat(87, 5, " "+safeStr(data, "container_no", ""), "", 0, "L", false, 0, "")
	pdf.CellFormat(87, 5, " "+safeStr(data, "seal_no", ""), "", 1, "L", false, 0, "")
	
	pdf.SetX(18)
	pdf.SetTextColor(100, 116, 139)
	pdf.SetFont("Arial", "B", 7)
	pdf.CellFormat(87, 4, " Container Type:", "", 0, "L", false, 0, "")
	pdf.CellFormat(87, 4, " Stuffing Location:", "", 1, "L", false, 0, "")
	
	pdf.SetX(18)
	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "", 8.5)
	containerType := safeStr(data, "container_type", "")
	if containerType == "" { containerType = "20' Dry" }
	stuffingLoc := safeStr(data, "stuffing_location", "")
	if stuffingLoc == "" { stuffingLoc = "Shipper's Premises" }
	pdf.CellFormat(87, 5, " "+containerType, "", 0, "L", false, 0, "")
	pdf.CellFormat(87, 5, " "+stuffingLoc, "", 1, "L", false, 0, "")
	
	pdf.Ln(4)

	// -- CARGO SPECIFICATIONS SECTION --
	pdf.SetFillColor(241, 245, 249)
	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "B", 8)
	pdf.CellFormat(174, 6, " CARGO SPECIFICATIONS", "", 1, "L", true, 0, "")
	
	pdf.Ln(2)
	
	specStartY := pdf.GetY()
	
	// Left column (60%)
	leftW := 104.4
	renderSpecRow := func(label, value string, x, w float64) {
		pdf.SetX(x)
		pdf.SetFont("Arial", "", 7.5)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(w*0.4, 4, label, "", 0, "L", false, 0, "")
		
		pdf.SetFont("Arial", "B", 8.5)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(w*0.6, 4, value, "", 1, "R", false, 0, "")
		
		// Dotted line
		pdf.SetDrawColor(200, 200, 200)
		pdf.SetDashPattern([]float64{1, 1}, 0)
		pdf.Line(x, pdf.GetY(), x+w, pdf.GetY())
		pdf.SetDashPattern([]float64{}, 0)
		pdf.Ln(1)
	}

	renderSpecRow("Product Name", safeStr(data, "product_name", ""), 18, leftW)
	renderSpecRow("HS Code", safeStr(data, "hs_code", ""), 18, leftW)
	renderSpecRow("Category", safeStr(data, "product_category", ""), 18, leftW)
	
	leftSpecY := pdf.GetY()

	// Right column (40%)
	rightW := 69.6
	pdf.SetY(specStartY)
	renderSpecRow("Grade/Quality", safeStr(data, "quality_grade", ""), 18+leftW+5, rightW-5)
	
	pdf.SetX(18+leftW+5)
	pdf.SetFont("Arial", "", 7.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(rightW-5, 4, "Technical Specifications", "", 1, "L", false, 0, "")
	pdf.SetX(18+leftW+5)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.MultiCell(rightW-5, 4, safeStr(data, "technical_specifications", ""), "", "L", false)
	pdf.Ln(1)
	
	packagingType := safeStr(data, "packaging_details", "")
	
	pdf.SetX(18+leftW+5)
	pdf.SetFont("Arial", "", 7.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(rightW-5, 4, "Packaging Type", "", 1, "L", false, 0, "")
	pdf.SetX(18+leftW+5)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.MultiCell(rightW-5, 4, packagingType, "", "L", false)
	
	rightSpecY := pdf.GetY()
	
	maxSpecY := leftSpecY
	if rightSpecY > maxSpecY { maxSpecY = rightSpecY }
	
	pdf.SetY(maxSpecY + 2)
	pdf.SetDrawColor(226, 232, 240)
	pdf.Line(18, pdf.GetY(), 192, pdf.GetY())
	pdf.Ln(4)

	// -- PACKING DETAILS TABLE --
	// Header
	pdf.SetFillColor(15, 23, 42)
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Arial", "B", 8)
	
	w1, w2, w3, w4, w5, w6, w7 := 54.0, 20.0, 20.0, 20.0, 20.0, 20.0, 20.0
	
	pdf.CellFormat(w1, 6, " Description", "1", 0, "L", true, 0, "")
	pdf.CellFormat(w2, 6, " Package Type", "1", 0, "C", true, 0, "")
	pdf.CellFormat(w3, 6, " No. Packages", "1", 0, "C", true, 0, "")
	pdf.CellFormat(w4, 6, " Gross Weight", "1", 0, "R", true, 0, "")
	pdf.CellFormat(w5, 6, " Net Weight", "1", 0, "R", true, 0, "")
	pdf.CellFormat(w6, 6, " Dimensions", "1", 0, "R", true, 0, "")
	pdf.CellFormat(w7, 6, " CBM", "1", 1, "R", true, 0, "")

	// Data Row
	pdf.SetFillColor(255, 255, 255)
	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "B", 9)
	
	desc := safeStr(data, "product_name", "")
	grade := safeStr(data, "quality_grade", "")
	specsRaw := safeStr(data, "technical_specifications", "")
	specsSnippet := specsRaw
	if len(specsSnippet) > 60 {
		specsSnippet = specsSnippet[:60] + "..."
	}
	
	rowH := 6.0
	if grade != "" { rowH += 4.0 }
	if specsSnippet != "" { rowH += 4.0 }
	
	y := pdf.GetY()
	
	packages := safeStr(data, "total_packages", "")
	
	// Draw description manually
	pdf.SetXY(18, y+1)
	pdf.CellFormat(w1, 4, " "+desc, "", 2, "L", false, 0, "")
	if grade != "" {
		pdf.SetFont("Arial", "I", 8)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(w1, 4, " "+grade, "", 2, "L", false, 0, "")
	}
	if specsSnippet != "" {
		pdf.SetFont("Arial", "", 7.5)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(w1, 4, " Specifications: "+specsSnippet, "", 0, "L", false, 0, "")
	}
	
	// Draw rest
	pdf.SetXY(18+w1, y)
	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "", 9)
	pdf.CellFormat(w2, rowH, " "+safeStr(data, "package_type", ""), "1", 0, "C", false, 0, "")
	pdf.CellFormat(w3, rowH, " "+packages, "1", 0, "C", false, 0, "")
	pdf.CellFormat(w4, rowH, safeStr(data, "gross_weight", "")+" ", "1", 0, "R", false, 0, "")
	pdf.CellFormat(w5, rowH, safeStr(data, "net_weight", "")+" ", "1", 0, "R", false, 0, "")
	
	dim := safeStr(data, "dimensions_cm", "")
	if dim == "" || dim == "—" { dim = "—" }
	pdf.CellFormat(w6, rowH, dim+" ", "1", 0, "R", false, 0, "")
	pdf.CellFormat(w7, rowH, safeStr(data, "cbm", "")+" ", "1", 1, "R", false, 0, "")

	// -- SUMMARY TOTALS ROW --
	pdf.SetFillColor(15, 23, 42)
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Arial", "B", 8)
	
	cbm := safeStr(data, "cbm", "")
	
	summaryTxt := fmt.Sprintf("TOTAL PACKAGES: %s  |  TOTAL GROSS WEIGHT: %s  |  TOTAL NET WEIGHT: %s",
		safeStr(data, "total_packages", ""), safeStr(data, "gross_weight", ""), safeStr(data, "net_weight", ""))
	
	if cbm != "—" {
		summaryTxt += fmt.Sprintf("  |  TOTAL CBM: %s", cbm)
	}
		
	pdf.CellFormat(174, 7, "  "+summaryTxt, "1", 1, "C", true, 0, "")

	pdf.Ln(6)

	// -- SHIPPING MARKS & NUMBERS --
	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "B", 8)
	pdf.CellFormat(174, 5, " SHIPPING MARKS & NUMBERS", "", 1, "L", false, 0, "")
	
	pdf.SetFillColor(255, 255, 255)
	pdf.SetDrawColor(226, 232, 240)
	pdf.SetFont("Arial", "", 9)
	shippingMarks := safeStr(data, "shipping_marks", "")
	if shippingMarks == "—" { shippingMarks = "As per cartons" }
	pdf.SetX(18)
	pdf.MultiCell(174, 6, shippingMarks, "1", "L", true)

	pdf.Ln(4)

	// -- CERTIFICATION ROW --
	pdf.SetFillColor(240, 248, 255) // Light blue
	pdf.SetDrawColor(226, 232, 240) // thin border
	pdf.SetFont("Arial", "", 8)
	pdf.SetTextColor(15, 23, 42)
	
	certText := "We certify that the above packing details are true and correct and that the goods are packed and labelled in accordance with international shipping standards and the requirements of the Letter of Credit where applicable."
	
	pdf.SetX(18)
	pdf.MultiCell(174, 4.5, certText, "1", "L", true)

	pdf.Ln(10)

	// -- SIGNATURE BLOCK --
	sigY := pdf.GetY()
	
	// Left (Authorised Signatory)
	pdf.SetDrawColor(150, 150, 150)
	pdf.Line(18, sigY, 78, sigY)
	pdf.SetXY(18, sigY+1)
	pdf.SetFont("Arial", "", 7.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(60, 4, "Authorised Signatory", "", 1, "L", false, 0, "")
	
	pdf.SetX(18)
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(60, 4, safeStr(data, "signatory_name", ""), "", 1, "L", false, 0, "")
	
	pdf.SetX(18)
	pdf.SetFont("Arial", "", 8.5)
	pdf.CellFormat(60, 4, sellerName, "", 1, "L", false, 0, "")

	if firm != nil {
		if fileExists(firm.SignaturePath) {
			pdf.ImageOptions(firm.SignaturePath, 25, sigY-15, 30, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
		}
		if fileExists(firm.CompanyStampPath) {
			pdf.ImageOptions(firm.CompanyStampPath, 15, sigY-20, 35, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
		}
	}

	// Right (For and on behalf of)
	pdf.SetXY(132, sigY+1)
	pdf.SetFont("Arial", "", 7.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(60, 4, "For and on behalf of", "", 1, "R", false, 0, "")
	
	pdf.SetX(132)
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(60, 4, sellerName, "", 1, "R", false, 0, "")
	
	pdf.SetX(132)
	pdf.SetFont("Arial", "", 8.5)
	pdf.CellFormat(60, 4, "Date: "+safeStr(data, "date", ""), "", 1, "R", false, 0, "")

	// Bottom Footer Text
	pdf.SetY(280) // bottom of A4
	pdf.SetFont("Arial", "", 6.5)
	pdf.SetTextColor(150, 150, 150)
	pdf.CellFormat(174, 4, "This document is generated by Aetra Trade Management System", "", 0, "C", false, 0, "")
}
