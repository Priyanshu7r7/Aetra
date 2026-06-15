package service

import (
	"fmt"

	"exim-backend/internal/models"

	"github.com/go-pdf/fpdf"
)

func renderShippingInstructionsPDF(pdf *AetraPdf, data map[string]interface{}, firm *models.FirmProfile) {
	// Setup document font and margins
	pdf.SetFont("Arial", "", 9)
	pdf.SetMargins(18, 15, 18)

	// -- HEADER BAND --
	pdf.SetFillColor(10, 77, 77) // Dark Teal #0a4d4d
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
	pdf.SetXY(55, 7)
	pdf.SetFont("Arial", "B", 15)
	pdf.SetTextColor(255, 255, 255)
	pdf.CellFormat(100, 6, "SHIPPING INSTRUCTIONS", "", 2, "C", false, 0, "")

	// Right Zone (35%)
	docNo := safeStr(data, "doc_number", "")
	pdf.SetXY(140, 5)
	pdf.SetFont("Arial", "", 7)
	pdf.SetTextColor(200, 200, 200)
	pdf.CellFormat(52, 3, "DOCUMENT NO.", "", 2, "R", false, 0, "")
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

	// -- CRITICAL NOTICE BOX --
	pdf.SetFillColor(255, 243, 205) // Amber background approx rgba(255,165,0,0.12)
	pdf.SetDrawColor(255, 165, 0)   // Amber border
	pdf.SetLineWidth(0.5)           // ~1.5pt border
	
	noticeText := "IMPORTANT: These Shipping Instructions are issued to the Freight Forwarder only. Do NOT forward this document to the shipping line. Your freight forwarder will contact the shipping line to arrange the Bill of Lading based on these instructions. The Bill of Lading is issued by the shipping line, not by the exporter."
	
	pdf.SetXY(18, 25)
	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.MultiCell(174, 5, noticeText, "1", "L", true)
	
	pdf.SetLineWidth(0.2) // reset border

	pdf.Ln(4)

	// -- PARTIES TABLE (3 COLUMNS) --
	colW := 174.0 / 3.0
	
	startY := pdf.GetY()
	
	// Headings
	pdf.SetFillColor(248, 250, 252)
	pdf.SetDrawColor(226, 232, 240)
	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "B", 7)
	pdf.CellFormat(colW, 5, " SHIPPER", "1", 0, "L", true, 0, "")
	pdf.CellFormat(colW, 5, " CONSIGNEE", "1", 0, "L", true, 0, "")
	pdf.CellFormat(colW, 5, " NOTIFY PARTY", "1", 1, "L", true, 0, "")

	contentStartY := pdf.GetY()
	
	// Left Content (Shipper)
	pdf.SetXY(18, contentStartY+1)
	pdf.SetFont("Arial", "B", 10)
	sellerName := safeStr(data, "seller_name", "")
	if sellerName == "" && firm != nil { sellerName = firm.CompanyName }
	pdf.MultiCell(colW-2, 4.5, sellerName, "", "L", false)
	
	pdf.SetX(18)
	pdf.SetFont("Arial", "", 8.5)
	sellerAddr := safeStr(data, "seller_address", "")
	if sellerAddr == "" && firm != nil { sellerAddr = firm.CompanyAddress }
	pdf.MultiCell(colW-2, 4, sellerAddr, "", "L", false)
	
	pdf.Ln(1)
	sellerTaxLabel := safeStr(data, "seller_tax_slot1_label", "")
	sellerTaxVal := safeStr(data, "seller_tax_slot1_value", "")
	if sellerTaxLabel != "" && sellerTaxVal != "" {
		pdf.SetX(18)
		pdf.MultiCell(colW-2, 4, fmt.Sprintf("%s: %s", sellerTaxLabel, sellerTaxVal), "", "L", false)
	}
	
	phone := safeStr(data, "seller_phone", "")
	if phone != "" {
		pdf.SetX(18)
		pdf.MultiCell(colW-2, 4, "Tel: "+phone, "", "L", false)
	}
	
	email := safeStr(data, "seller_email", "")
	if email != "" {
		pdf.SetX(18)
		pdf.MultiCell(colW-2, 4, email, "", "L", false)
	}

	leftY := pdf.GetY()

	// Middle Content (Consignee)
	buyerName := safeStr(data, "buyer_name", "")
	pdf.SetXY(18 + colW, contentStartY+1)
	pdf.SetFont("Arial", "B", 10)
	pdf.MultiCell(colW-2, 4.5, buyerName, "", "L", false)
	pdf.SetX(18 + colW)
	pdf.SetFont("Arial", "", 8.5)
	pdf.MultiCell(colW-2, 4, safeStr(data, "buyer_address", ""), "", "L", false)
	pdf.SetX(18 + colW)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.MultiCell(colW-2, 4, safeStr(data, "buyer_country", ""), "", "L", false)
	
	buyerEmail := safeStr(data, "buyer_email", "")
	if buyerEmail != "" {
		pdf.SetX(18 + colW)
		pdf.SetFont("Arial", "", 8.5)
		pdf.MultiCell(colW-2, 4, buyerEmail, "", "L", false)
	}
	
	midY := pdf.GetY()
	
	// Right Content (Notify Party)
	pdf.SetXY(18 + colW*2, contentStartY+1)
	
	notifyPartyName := safeStr(data, "notify_party_name", "")
	notifyPartyAddr := safeStr(data, "notify_party_address", "")
	if notifyPartyName == "—" || notifyPartyName == buyerName {
		pdf.SetFont("Arial", "B", 10)
		pdf.MultiCell(colW-2, 4.5, buyerName, "", "L", false)
		pdf.SetX(18 + colW*2)
		pdf.SetFont("Arial", "", 8.5)
		pdf.MultiCell(colW-2, 4, safeStr(data, "buyer_address", ""), "", "L", false)
		pdf.SetX(18 + colW*2)
		pdf.SetFont("Arial", "B", 8.5)
		pdf.MultiCell(colW-2, 4, safeStr(data, "buyer_country", ""), "", "L", false)
		if buyerEmail != "" {
			pdf.SetX(18 + colW*2)
			pdf.SetFont("Arial", "", 8.5)
			pdf.MultiCell(colW-2, 4, buyerEmail, "", "L", false)
		}
	} else {
		pdf.SetFont("Arial", "B", 10)
		pdf.MultiCell(colW-2, 4.5, notifyPartyName, "", "L", false)
		if notifyPartyAddr != "—" {
			pdf.SetX(18 + colW*2)
			pdf.SetFont("Arial", "", 8.5)
			pdf.MultiCell(colW-2, 4, notifyPartyAddr, "", "L", false)
		}
	}

	rightY := pdf.GetY()
	
	maxY := leftY
	if midY > maxY { maxY = midY }
	if rightY > maxY { maxY = rightY }
	
	// Draw borders for the 3 columns
	pdf.Line(18, startY, 18, maxY+2)
	pdf.Line(18+colW, startY, 18+colW, maxY+2)
	pdf.Line(18+colW*2, startY, 18+colW*2, maxY+2)
	pdf.Line(192, startY, 192, maxY+2)
	pdf.Line(18, maxY+2, 192, maxY+2)
	
	pdf.SetY(maxY + 6)

	// -- SHIPMENT DETAILS TABLE (2x4 Grid) --
	pdf.SetDrawColor(226, 232, 240)
	pdf.SetFillColor(248, 250, 252)
	cellW := 174.0 / 4.0
	
	// Row 1
	pdf.SetTextColor(100, 116, 139)
	pdf.SetFont("Arial", "", 7)
	pdf.CellFormat(cellW, 4, " PORT OF LOADING", "LRT", 0, "L", true, 0, "")
	pdf.CellFormat(cellW, 4, " PORT OF DISCHARGE", "LRT", 0, "L", true, 0, "")
	pdf.CellFormat(cellW, 4, " FREIGHT TERMS", "LRT", 0, "L", true, 0, "")
	pdf.CellFormat(cellW, 4, " REQUESTED ETD", "LRT", 1, "L", true, 0, "")

	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "B", 8.5)
	
	pol := safeStr(data, "port_of_loading", "")
	pod := safeStr(data, "port_of_destination", "")
	incoterm := safeStr(data, "incoterm", "")
	
	freightTerms := "Freight Collect"
	if incoterm == "CIF" || incoterm == "CFR" || incoterm == "DDP" || incoterm == "CIP" || incoterm == "CPT" {
		freightTerms = "Freight Prepaid"
	}
	
	etd := safeStr(data, "vessel_etd", "")
	if etd == "" { etd = "As soon as possible" }
	
	pdf.CellFormat(cellW, 5, " "+pol, "LRB", 0, "L", true, 0, "")
	pdf.CellFormat(cellW, 5, " "+pod, "LRB", 0, "L", true, 0, "")
	pdf.CellFormat(cellW, 5, " "+freightTerms, "LRB", 0, "L", true, 0, "")
	pdf.CellFormat(cellW, 5, " "+etd, "LRB", 1, "L", true, 0, "")

	// Row 2
	pdf.SetTextColor(100, 116, 139)
	pdf.SetFont("Arial", "", 7)
	pdf.CellFormat(cellW, 4, " INCOTERM", "LRT", 0, "L", true, 0, "")
	pdf.CellFormat(cellW, 4, " CONTAINER TYPE REQ.", "LRT", 0, "L", true, 0, "")
	pdf.CellFormat(cellW, 4, " BL TYPE", "LRT", 0, "L", true, 0, "")
	pdf.CellFormat(cellW, 4, " COURIER BL TO", "LRT", 1, "L", true, 0, "")

	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "B", 8.5)
	
	incotermText := fmt.Sprintf("%s %s", incoterm, pol)
	
	containerType := safeStr(data, "container_type", "")
	if containerType == "" { containerType = "20' Dry Standard" }
	
	blType := safeStr(data, "bl_type", "")
	if blType == "" { blType = "Original 3/3" }
	
	pdf.CellFormat(cellW, 5, " "+incotermText, "LRB", 0, "L", true, 0, "")
	pdf.CellFormat(cellW, 5, " "+containerType, "LRB", 0, "L", true, 0, "")
	pdf.CellFormat(cellW, 5, " "+blType, "LRB", 0, "L", true, 0, "")
	// Truncate address if needed
	addrSnippet := sellerAddr
	if len(addrSnippet) > 25 { addrSnippet = addrSnippet[:25] + "..." }
	pdf.CellFormat(cellW, 5, " "+addrSnippet, "LRB", 1, "L", true, 0, "")

	pdf.Ln(6)

	// -- CARGO DETAILS SECTION --
	pdf.SetFillColor(226, 232, 240) // Grey bg
	pdf.SetTextColor(10, 77, 77)    // Dark teal
	pdf.SetFont("Arial", "B", 8)
	pdf.CellFormat(174, 6, " CARGO DETAILS", "", 1, "L", true, 0, "")
	
	pdf.Ln(2)
	
	specStartY := pdf.GetY()
	
	// Left column (55%)
	leftW := 174.0 * 0.55
	
	pdf.SetXY(18, specStartY)
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(15, 23, 42)
	productName := safeStr(data, "product_name", "")
	pdf.MultiCell(leftW-5, 4, productName, "", "L", false)
	
	pdf.SetX(18)
	pdf.SetFont("Arial", "", 8.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(leftW-5, 5, "HS Code: "+safeStr(data, "hs_code", ""), "", 1, "L", false, 0, "")
	
	packagingType := safeStr(data, "packaging_details", "")
	packages := safeStr(data, "number_of_packages", "")
	if packages == "" { packages = "1" }
	pdf.SetX(18)
	pdf.CellFormat(leftW-5, 5, "Package Count: "+packages+" "+packagingType, "", 1, "L", false, 0, "")
	
	pdf.SetX(18)
	pdf.CellFormat(leftW-5, 5, "Gross Weight: "+safeStr(data, "gross_weight_kg", "")+" KG", "", 1, "L", false, 0, "")
	
	pdf.SetX(18)
	pdf.CellFormat(leftW-5, 5, "Net Weight: "+safeStr(data, "net_weight_kg", "")+" KG", "", 1, "L", false, 0, "")
	
	dim := safeStr(data, "dimensions_cm", "")
	if dim != "" {
		pdf.SetX(18)
		pdf.CellFormat(leftW-5, 5, "Dimensions: "+dim, "", 1, "L", false, 0, "")
	}
	
	pdf.Ln(1)
	pdf.SetX(18)
	pdf.SetFont("Arial", "B", 8)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(leftW-5, 5, "Non-Dangerous Goods — IMDG Not Applicable", "", 1, "L", false, 0, "")
	
	leftSpecY := pdf.GetY()

	// Right column (45%)
	rightW := 174.0 * 0.45
	pdf.SetXY(18+leftW, specStartY)
	
	pdf.SetFont("Arial", "", 7.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(rightW, 4, "Grade / Quality Standard", "", 1, "L", false, 0, "")
	
	grade := safeStr(data, "quality_grade", "")
	pdf.SetX(18+leftW)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.MultiCell(rightW, 4, grade, "", "L", false)
	
	pdf.Ln(2)
	pdf.SetX(18+leftW)
	pdf.SetFont("Arial", "", 7.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(rightW, 4, "Technical Specifications", "", 1, "L", false, 0, "")
	
	pdf.SetX(18+leftW)
	pdf.SetFont("Arial", "I", 8)
	pdf.SetTextColor(71, 85, 105)
	pdf.MultiCell(rightW, 4, safeStr(data, "technical_specifications", ""), "", "L", false)
	
	rightSpecY := pdf.GetY()
	
	maxSpecY := leftSpecY
	if rightSpecY > maxSpecY { maxSpecY = rightSpecY }
	
	pdf.SetY(maxSpecY + 4)

	// -- FREIGHT FORWARDER INSTRUCTIONS TABLE --
	pdf.SetFillColor(10, 77, 77) // Dark teal
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(174, 6, " INSTRUCTIONS TO FREIGHT FORWARDER", "", 1, "L", true, 0, "")
	
	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "", 9)
	
	marks := safeStr(data, "marks_and_numbers", "")
	if marks == "" { marks = "As per shipper's instructions on packages" }
	
	qty := safeStr(data, "estimated_qty", "")
	unit := safeStr(data, "estimated_qty_unit", "")
	hs := safeStr(data, "hs_code", "")
	
	instructions := []string{
		fmt.Sprintf("Collect cargo from the shipper's address as above on or before %s.", etd),
		fmt.Sprintf("Stuff cargo into %s container(s) and apply seal number as directed by shipper.", containerType),
		fmt.Sprintf("Book space on a vessel from %s to %s on or before %s.", pol, pod, etd),
		fmt.Sprintf("Prepare Bills of Lading as per the shipper and consignee details above. Issue %s Bills of Lading.", blType),
		fmt.Sprintf("Mark all packages as follows: %s.", marks),
		fmt.Sprintf("Describe goods on the Bill of Lading as: \"%s, %s, %s %s, %s\".", productName, grade, qty, unit, hs),
		fmt.Sprintf("Freight terms on BL: %s.", freightTerms),
		"Send BL draft to shipper's email for approval before finalising. Do not issue final BL without shipper confirmation.",
		"Courier original Bills of Lading to shipper's address as stated above once vessel has departed.",
		"Provide Arrival Notice to consignee at least 5 days before vessel arrival at port of discharge.",
	}
	
	pdf.SetFillColor(255, 255, 255)
	for i, text := range instructions {
		pdf.SetX(18)
		pdf.SetFont("Arial", "B", 9)
		pdf.CellFormat(8, 6, fmt.Sprintf("%d.", i+1), "B", 0, "R", false, 0, "")
		
		pdf.SetFont("Arial", "", 9)
		// We use MultiCell for text, but we need to draw the bottom border.
		// A trick is to use CellFormat for the text if it fits, else MultiCell.
		// Since these might be long, we'll just use a loop.
		// Actually, standard MultiCell without border, then draw line.
		
		currY := pdf.GetY()
		pdf.SetXY(26, currY+1)
		pdf.MultiCell(166, 4, text, "", "L", false)
		newY := pdf.GetY()
		
		pdf.SetDrawColor(226, 232, 240)
		pdf.Line(18, newY+1, 192, newY+1)
		pdf.SetY(newY + 1)
	}

	pdf.Ln(8)

	// -- SIGNATURE BLOCK --
	sigY := pdf.GetY()
	
	// Left (Authorised by Shipper)
	pdf.SetDrawColor(150, 150, 150)
	pdf.Line(18, sigY, 78, sigY)
	pdf.SetXY(18, sigY+1)
	pdf.SetFont("Arial", "", 7.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(60, 4, "Authorised by Shipper", "", 1, "L", false, 0, "")
	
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

	// Bottom Footer Text
	pdf.SetY(280) // bottom of A4
	pdf.SetFont("Arial", "", 6.5)
	pdf.SetTextColor(150, 150, 150)
	pdf.CellFormat(174, 4, "This document is generated by Aetra Trade Management System", "", 0, "C", false, 0, "")
}
