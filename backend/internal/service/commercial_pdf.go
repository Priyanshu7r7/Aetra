package service

import (
	"fmt"
	"strings"

	"exim-backend/internal/models"

	"github.com/go-pdf/fpdf"
)

func renderCommercialInvoicePDF(pdf *RevoximPdf, data map[string]interface{}, firm *models.FirmProfile) {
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
	pdf.CellFormat(63, 6, "COMMERCIAL INVOICE", "", 2, "C", false, 0, "")

	// Right Zone (35%)
	docNo := safeStr(data, "doc_number", "")
	pdf.SetXY(140, 5)
	pdf.SetFont("Arial", "", 7)
	pdf.SetTextColor(200, 200, 200)
	pdf.CellFormat(52, 3, "INVOICE NO.", "", 2, "R", false, 0, "")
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

	pdf.SetY(26)

	// -- IMPORTANT REFERENCE BLOCK (UCP 600) --
	pdf.SetFillColor(255, 250, 220) // Very light yellow rgba(255,250,220,0.6) mapped to RGB
	pdf.SetDrawColor(226, 232, 240)

	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "", 8.5)

	lcNumber := safeStr(data, "lc_number", "")
	blNumber := safeStr(data, "bl_number", "")
	vessel := safeStr(data, "vessel_name", "")
	actualShipDate := safeStr(data, "actual_ship_date", "")

	boxWidth := 174.0
	pdf.CellFormat(boxWidth, 12, "", "1", 0, "", true, 0, "") // Draw background and border
	pdf.SetXY(18, 26)                                         // reset position to draw text

	// Row 1
	pdf.SetFont("Arial", "", 8)
	pdf.CellFormat(boxWidth/2, 6, " LC Reference Number (if applicable): ", "", 0, "L", false, 0, "")
	pdf.CellFormat(boxWidth/2, 6, " BL Number: ", "", 1, "L", false, 0, "")

	pdf.SetXY(18, 26) // reset X for values
	pdf.SetFont("Arial", "B", 8.5)
	pdf.CellFormat(boxWidth/2, 6, lcNumber, "", 0, "R", false, 0, "")
	pdf.CellFormat(boxWidth/2, 6, blNumber+" ", "", 1, "R", false, 0, "")

	// Row 2
	pdf.SetXY(18, 32)
	pdf.SetFont("Arial", "", 8)
	pdf.CellFormat(boxWidth/2, 6, " Vessel / Flight: ", "", 0, "L", false, 0, "")
	pdf.CellFormat(boxWidth/2, 6, " Actual Ship Date: ", "", 1, "L", false, 0, "")

	pdf.SetXY(18, 32)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.CellFormat(boxWidth/2, 6, vessel, "", 0, "R", false, 0, "")
	if actualShipDate != "" {
		// "22 May 2026" - User request. If raw date is there we can try to format, or assume it's pre-formatted.
		pdf.CellFormat(boxWidth/2, 6, actualShipDate+" ", "", 1, "R", false, 0, "")
	} else {
		pdf.CellFormat(boxWidth/2, 6, " ", "", 1, "R", false, 0, "")
	}

	if blNumber == "" {
		pdf.Ln(1)
		pdf.SetX(18)
		pdf.SetFont("Arial", "B", 8)
		pdf.SetTextColor(220, 38, 38) // Prominent red
		pdf.CellFormat(boxWidth, 4, " WARNING: Bill of Lading number is required for customs clearance and LC presentation.", "", 1, "C", false, 0, "")
		pdf.Ln(2)
	} else {
		pdf.Ln(3)
	}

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
	pdf.CellFormat(colW, 5, " BUYER / IMPORTER", "", 1, "L", true, 0, "")

	// Left Content (Seller)
	pdf.SetY(startY + 6)
	pdf.SetFont("Arial", "B", 10)
	pdf.SetTextColor(15, 23, 42)
	sellerName := safeStr(data, "seller_name", "")
	if sellerName == "" && firm != nil {
		sellerName = firm.CompanyName
	}
	pdf.MultiCell(colW, 4.5, sellerName, "", "L", false)

	pdf.SetFont("Arial", "", 8.5)
	sellerAddr := safeStr(data, "seller_address", "")
	if sellerAddr == "" && firm != nil {
		sellerAddr = firm.CompanyAddress
	}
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
	if bankName == "" && firm != nil {
		bankName = firm.BankName
	}
	if bankName != "" {
		pdf.MultiCell(colW, 4, bankName, "", "L", false)
	}
	swift := safeStr(data, "seller_bank_swift", "")
	if swift == "" && firm != nil {
		swift = firm.BankSWIFT
	}
	if swift != "" {
		pdf.SetFont("Arial", "B", 8.5)
		pdf.MultiCell(colW, 4, "SWIFT: "+swift, "", "L", false)
		pdf.SetFont("Arial", "", 8.5)
	}
	acc := safeStr(data, "seller_bank_account", "")
	if acc == "" && firm != nil {
		acc = firm.BankAccountNo
	}
	if acc != "" {
		pdf.MultiCell(colW, 4, "A/C: "+acc, "", "L", false)
	}

	leftY := pdf.GetY()

	// Right Content (Buyer)
	buyerName := safeStr(data, "buyer_name", "")
	pdf.SetXY(18+colW+gap, startY+6)
	pdf.SetFont("Arial", "B", 10)
	pdf.MultiCell(colW, 4.5, buyerName, "", "L", false)
	pdf.SetX(18 + colW + gap)
	pdf.SetFont("Arial", "", 8.5)
	pdf.MultiCell(colW, 4, safeStr(data, "buyer_address", ""), "", "L", false)
	pdf.SetX(18 + colW + gap)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.MultiCell(colW, 4, safeStr(data, "buyer_country", ""), "", "L", false)

	if contact := safeStr(data, "buyer_contact_name", ""); contact != "" {
		pdf.SetX(18 + colW + gap)
		pdf.SetFont("Arial", "", 8.5)
		pdf.MultiCell(colW, 4, "Attn: "+contact, "", "L", false)
	}
	if phone := safeStr(data, "buyer_phone", ""); phone != "" {
		pdf.SetX(18 + colW + gap)
		pdf.SetFont("Arial", "", 8.5)
		pdf.MultiCell(colW, 4, "Phone: "+phone, "", "L", false)
	}
	email := safeStr(data, "buyer_email", "")
	if email != "" {
		pdf.SetX(18 + colW + gap)
		pdf.SetFont("Arial", "", 8.5)
		pdf.MultiCell(colW, 4, "Email: "+email, "", "L", false)
	}
	if tax := safeStr(data, "buyer_tax_id", ""); tax != "" {
		label := safeStr(data, "buyer_tax_label", "Tax ID")
		pdf.SetX(18 + colW + gap)
		pdf.SetFont("Arial", "B", 8.5)
		pdf.MultiCell(colW, 4, label+": "+tax, "", "L", false)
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

	notifyPartyName := safeStr(data, "notify_party_name", "")
	notifyPartyAddr := safeStr(data, "notify_party_address", "")
	if notifyPartyName == "—" || notifyPartyName == buyerName {
		notifyPartyName = "Same as Buyer"
	}
	pdf.MultiCell(colW, 4, notifyPartyName, "", "L", false)
	if notifyPartyAddr != "—" && notifyPartyAddr != "" {
		pdf.SetX(18 + colW + gap)
		pdf.MultiCell(colW, 4, notifyPartyAddr, "", "L", false)
	}

	alsoNotifyName := safeStr(data, "also_notify_name", "")
	alsoNotifyAddr := safeStr(data, "also_notify_address", "")
	if alsoNotifyName != "" && alsoNotifyName != "—" && alsoNotifyName != "SAME AS NOTIFY PARTY" {
		pdf.Ln(1)
		pdf.SetX(18 + colW + gap)
		pdf.SetFont("Arial", "B", 7)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(colW, 4, "ALSO NOTIFY (CUSTOMS BROKER):", "", 1, "L", false, 0, "")
		pdf.SetX(18 + colW + gap)
		pdf.SetFont("Arial", "", 8.5)
		pdf.SetTextColor(15, 23, 42)
		pdf.MultiCell(colW, 4, alsoNotifyName, "", "L", false)
		if alsoNotifyAddr != "" && alsoNotifyAddr != "—" {
			pdf.SetX(18 + colW + gap)
			pdf.MultiCell(colW, 4, alsoNotifyAddr, "", "L", false)
		}
	}

	rightY := pdf.GetY()

	maxY := leftY
	if rightY > maxY {
		maxY = rightY
	}

	pdf.SetY(maxY + 4)

	// -- SHIPMENT DETAILS BLOCK --
	pdf.SetFillColor(241, 245, 249)
	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "B", 8)
	pdf.CellFormat(174, 6, " SHIPMENT DETAILS", "", 1, "L", true, 0, "")

	pdf.Ln(2)

	// Left column
	vesselVoyage := safeStr(data, "vessel_name", "") + " / " + safeStr(data, "voyage_number", "")
	if vesselVoyage == "— / —" {
		vesselVoyage = "—"
	}

	shipLeftW := 104.4
	pdf.SetX(18)
	pdf.SetFont("Arial", "", 7.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(shipLeftW*0.4, 4, "Vessel / Voyage", "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(shipLeftW*0.6, 4, vesselVoyage, "", 1, "R", false, 0, "")
	pdf.SetDrawColor(200, 200, 200)
	pdf.SetDashPattern([]float64{1, 1}, 0)
	pdf.Line(18, pdf.GetY(), 18+shipLeftW, pdf.GetY())
	pdf.SetDashPattern([]float64{}, 0)
	pdf.Ln(1)

	pdf.SetX(18)
	pdf.SetFont("Arial", "", 7.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(shipLeftW*0.4, 4, "Port of Loading", "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(shipLeftW*0.6, 4, safeStr(data, "port_of_loading", ""), "", 1, "R", false, 0, "")
	pdf.SetDrawColor(200, 200, 200)
	pdf.SetDashPattern([]float64{1, 1}, 0)
	pdf.Line(18, pdf.GetY(), 18+shipLeftW, pdf.GetY())
	pdf.SetDashPattern([]float64{}, 0)
	pdf.Ln(1)

	pdf.SetX(18)
	pdf.SetFont("Arial", "", 7.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(shipLeftW*0.4, 4, "Container No.", "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(shipLeftW*0.6, 4, safeStr(data, "container_number", ""), "", 1, "R", false, 0, "")
	pdf.SetDrawColor(200, 200, 200)
	pdf.SetDashPattern([]float64{1, 1}, 0)
	pdf.Line(18, pdf.GetY(), 18+shipLeftW, pdf.GetY())
	pdf.SetDashPattern([]float64{}, 0)
	pdf.Ln(1)

	// Right column
	shipRightW := 69.6
	pdf.SetY(maxY + 10)
	pdf.SetX(18 + shipLeftW + 5)
	pdf.SetFont("Arial", "", 7.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(shipRightW*0.4, 4, "BL / AWB No.", "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(shipRightW*0.6, 4, safeStr(data, "bl_awb_number", ""), "", 1, "R", false, 0, "")
	pdf.SetDrawColor(200, 200, 200)
	pdf.SetDashPattern([]float64{1, 1}, 0)
	pdf.Line(18+shipLeftW+5, pdf.GetY(), 18+shipLeftW+5+shipRightW, pdf.GetY())
	pdf.SetDashPattern([]float64{}, 0)
	pdf.Ln(1)

	pdf.SetX(18 + shipLeftW + 5)
	pdf.SetFont("Arial", "", 7.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(shipRightW*0.4, 4, "Port of Discharge", "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(shipRightW*0.6, 4, safeStr(data, "port_of_destination", ""), "", 1, "R", false, 0, "")
	pdf.SetDrawColor(200, 200, 200)
	pdf.SetDashPattern([]float64{1, 1}, 0)
	pdf.Line(18+shipLeftW+5, pdf.GetY(), 18+shipLeftW+5+shipRightW, pdf.GetY())
	pdf.SetDashPattern([]float64{}, 0)
	pdf.Ln(1)

	pdf.SetX(18 + shipLeftW + 5)
	pdf.SetFont("Arial", "", 7.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(shipRightW*0.4, 4, "Container Type", "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(shipRightW*0.6, 4, safeStr(data, "container_type", ""), "", 1, "R", false, 0, "")
	pdf.SetDrawColor(200, 200, 200)
	pdf.SetDashPattern([]float64{1, 1}, 0)
	pdf.Line(18+shipLeftW+5, pdf.GetY(), 18+shipLeftW+5+shipRightW, pdf.GetY())
	pdf.SetDashPattern([]float64{}, 0)
	pdf.Ln(6)

	// -- PRODUCT SPECIFICATIONS SECTION --
	pdf.SetFillColor(241, 245, 249)
	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "B", 8)
	pdf.CellFormat(174, 6, " PRODUCT DETAILS & SPECIFICATIONS", "", 1, "L", true, 0, "")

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
	packagingType := safeStr(data, "packaging_details", "")
	renderSpecRow("Packaging Type", packagingType, 18, leftW)
	originCountry := safeStr(data, "origin_country", "")
	renderSpecRow("Country of Origin", originCountry, 18, leftW)

	leftSpecY := pdf.GetY()

	// Right column (40%)
	rightW := 69.6
	pdf.SetY(specStartY)
	renderSpecRow("Grade/Quality", safeStr(data, "quality_grade", ""), 18+leftW+5, rightW-5)

	pdf.SetX(18 + leftW + 5)
	pdf.SetFont("Arial", "", 7.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(rightW-5, 4, "Technical Specifications", "", 1, "L", false, 0, "")
	pdf.SetX(18 + leftW + 5)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.MultiCell(rightW-5, 4, safeStr(data, "technical_specifications", ""), "", "L", false)
	pdf.Ln(1)

	marksAndNumbers := safeStr(data, "marks_and_numbers", "")
	if marksAndNumbers == "" {
		marksAndNumbers = "As per packing list"
	}

	pdf.SetX(18 + leftW + 5)
	pdf.SetFont("Arial", "", 7.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(rightW-5, 4, "Marks and Numbers", "", 1, "L", false, 0, "")
	pdf.SetX(18 + leftW + 5)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.MultiCell(rightW-5, 4, marksAndNumbers, "", "L", false)

	rightSpecY := pdf.GetY()

	maxSpecY := leftSpecY
	if rightSpecY > maxSpecY {
		maxSpecY = rightSpecY
	}

	pdf.SetY(maxSpecY + 2)
	pdf.SetDrawColor(226, 232, 240)
	pdf.Line(18, pdf.GetY(), 192, pdf.GetY())
	pdf.Ln(4)

	// -- PRODUCT LINE ITEMS TABLE --
	// Header
	pdf.SetFillColor(15, 23, 42)
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Arial", "B", 8)

	w1, w2, w3, w4, w5, w6, w7 := 8.7, 60.9, 17.4, 20.88, 13.92, 26.1, 26.1

	pdf.CellFormat(w1, 6, " #", "1", 0, "C", true, 0, "")
	pdf.CellFormat(w2, 6, " Description", "1", 0, "L", true, 0, "")
	pdf.CellFormat(w3, 6, " HS Code", "1", 0, "C", true, 0, "")
	pdf.CellFormat(w4, 6, " Quantity", "1", 0, "C", true, 0, "")
	pdf.CellFormat(w5, 6, " Unit", "1", 0, "C", true, 0, "")
	curr := safeStr(data, "currency", "USD")
	unitHeader := safeStr(data, "unit_header", "Unit Price")
	// Make sure only the first letter is capitalized for Commercial Invoice to match its styling
	if strings.HasPrefix(unitHeader, "RATE PER ") {
		unitHeader = "Rate per " + unitHeader[9:]
	}
	pdf.CellFormat(w6, 6, " " + unitHeader + " ("+curr+")", "1", 0, "R", true, 0, "")
	pdf.CellFormat(w7, 6, " Amount ("+curr+")", "1", 1, "R", true, 0, "")

	// Data Row
	pdf.SetFillColor(255, 255, 255)
	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "B", 9)

	desc := safeStr(data, "product_name", "")
	grade := safeStr(data, "quality_grade", "")

	rowH := 6.0
	if grade != "" {
		rowH = 10.0
	}

	y := pdf.GetY()

	pdf.CellFormat(w1, rowH, " 1", "1", 0, "C", true, 0, "")

	// Draw description manually
	pdf.SetXY(18+w1, y+1)
	pdf.CellFormat(w2, 4, " "+desc, "", 2, "L", false, 0, "")
	if grade != "" {
		pdf.SetFont("Arial", "I", 8)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(w2, 4, " "+grade, "", 0, "L", false, 0, "")
	}

	// Draw rest
	pdf.SetXY(18+w1+w2, y)
	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "", 9)
	pdf.CellFormat(w3, rowH, " "+safeStr(data, "hs_code", ""), "1", 0, "C", false, 0, "")
	pdf.CellFormat(w4, rowH, " "+safeStr(data, "estimated_qty", ""), "1", 0, "C", false, 0, "")
	pdf.CellFormat(w5, rowH, " "+safeStr(data, "estimated_qty_unit", ""), "1", 0, "C", false, 0, "")
	pdf.CellFormat(w6, rowH, safeStr(data, "unit_price", "")+" ", "1", 0, "R", false, 0, "")
	pdf.CellFormat(w7, rowH, safeStr(data, "total_value", "")+" ", "1", 1, "R", false, 0, "")

	// Totals
	pdf.SetFillColor(241, 245, 249)
	pdf.SetFont("Arial", "", 8.5)

	// Subtotal
	pdf.CellFormat(w1+w2+w3+w4+w5+w6, 6, "Subtotal: ", "1", 0, "R", true, 0, "")
	pdf.CellFormat(w7, 6, safeStr(data, "total_value", "")+" ", "1", 1, "R", true, 0, "")

	// Freight
	incoterm := safeStr(data, "incoterm", "")
	freightTxt := "As per separate freight invoice"
	freightVal := safeStr(data, "freight_cost", "")
	if freightVal != "" {
		freightTxt = freightVal
	} else if incoterm == "CIF" || incoterm == "CFR" || incoterm == "DDP" {
		freightTxt = "Included per " + incoterm
	} else if incoterm == "FOB" || incoterm == "EXW" || incoterm == "FCA" {
		freightTxt = "Freight Collect"
	}
	pdf.CellFormat(w1+w2+w3+w4+w5+w6, 6, "Freight: ", "1", 0, "R", true, 0, "")
	pdf.CellFormat(w7, 6, freightTxt+" ", "1", 1, "R", true, 0, "")

	// Insurance
	insTxt := "Not Applicable"
	insVal := safeStr(data, "insurance_cost", "")
	if insVal != "" {
		insTxt = insVal
	} else if incoterm == "CIF" || incoterm == "CIP" || incoterm == "DDP" {
		insTxt = "Included per " + incoterm
	}
	pdf.CellFormat(w1+w2+w3+w4+w5+w6, 6, "Insurance: ", "1", 0, "R", true, 0, "")
	pdf.CellFormat(w7, 6, insTxt+" ", "1", 1, "R", true, 0, "")

	// Grand Total
	pdf.SetFillColor(15, 23, 42)
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Arial", "B", 10)

	grandTotalTxt := fmt.Sprintf("TOTAL %s %s", curr, safeStr(data, "total_value", ""))
	words := safeStr(data, "total_amount_words", "")
	if words != "" {
		words = fmt.Sprintf("SAY %s %s ONLY", curr, strings.ToUpper(words))
	}

	pdf.CellFormat(w1+w2+w3+w4, 7, " "+grandTotalTxt, "1", 0, "L", true, 0, "")
	pdf.SetFont("Arial", "I", 8)
	pdf.CellFormat(w5+w6+w7, 7, words+" ", "1", 1, "R", true, 0, "")

	// Split TT (Advance Deducted + Net Balance Due)
	isSplitTT, _ := data["is_split_tt"].(bool)
	if !isSplitTT && safeStr(data, "is_split_tt", "") == "true" {
		isSplitTT = true
	}
	if isSplitTT {
		pdf.SetFillColor(254, 242, 242)
		pdf.SetTextColor(185, 28, 28)
		pdf.SetFont("Arial", "B", 8)
		depRef := safeStr(data, "deposit_ref", "")
		depPct := safeStr(data, "deposit_percent", "30%")
		depLabel := fmt.Sprintf("Less: Advance Payment Received (%s)", depPct)
		if depRef != "" {
			depLabel += fmt.Sprintf(" [UTR: %s]", depRef)
		}
		pdf.CellFormat(w1+w2+w3+w4+w5+w6, 6, depLabel+" ", "1", 0, "R", true, 0, "")
		pdf.CellFormat(w7, 6, "-"+safeStr(data, "deposit_amount_formatted", "")+" ", "1", 1, "R", true, 0, "")

		// Net Balance Due
		pdf.SetFillColor(240, 253, 244)
		pdf.SetTextColor(22, 101, 52)
		pdf.SetFont("Arial", "B", 8.5)
		balPct := safeStr(data, "balance_percent", "70%")
		pdf.CellFormat(w1+w2+w3+w4+w5+w6, 6, fmt.Sprintf("NET BALANCE PAYABLE AGAINST B/L COPY (%s): ", balPct), "1", 0, "R", true, 0, "")
		pdf.CellFormat(w7, 6, safeStr(data, "balance_amount_formatted", "")+" ", "1", 1, "R", true, 0, "")
	}

	// Weight rows
	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "B", 8)
	pdf.CellFormat(w1+w2+w3+w4+w5+w6, 5, "Total Gross Weight: ", "", 0, "R", false, 0, "")
	pdf.SetFont("Arial", "", 8)
	pdf.CellFormat(w7, 5, safeStr(data, "gross_weight_kg", "")+" kg ", "", 1, "R", false, 0, "")

	pdf.SetFont("Arial", "B", 8)
	pdf.CellFormat(w1+w2+w3+w4+w5+w6, 5, "Total Net Weight: ", "", 0, "R", false, 0, "")
	pdf.SetFont("Arial", "", 8)
	pdf.CellFormat(w7, 5, safeStr(data, "net_weight_kg", "")+" kg ", "", 1, "R", false, 0, "")

	pdf.SetFont("Arial", "B", 8)
	pdf.CellFormat(w1+w2+w3+w4+w5+w6, 5, "Total Packages: ", "", 0, "R", false, 0, "")
	pdf.SetFont("Arial", "", 8)
	packages := safeStr(data, "number_of_packages", "")
	if packages != "" {
		packages += " " + packagingType
	}
	pdf.CellFormat(w7, 5, packages+" ", "", 1, "R", false, 0, "")

	pdf.Ln(6)

	// -- STATUTORY DECLARATION --
	pdf.SetFillColor(241, 245, 249) // very light grey
	pdf.SetDrawColor(226, 232, 240) // thin border
	pdf.SetFont("Arial", "", 8)
	pdf.SetTextColor(15, 23, 42)

	if originCountry == "" {
		originCountry = "the respective"
	}
	declText := fmt.Sprintf("We hereby certify that this invoice is true and correct and that the contents and values declared are in accordance with the actual transaction. The goods described herein are of %s origin. This invoice is issued in accordance with the terms of the sale contract and Letter of Credit (where applicable) and complies with UCP 600 requirements for documentary credit presentation.", originCountry)

	pdf.SetX(18)
	pdf.MultiCell(174, 4.5, declText, "1", "L", true)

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
	pdf.CellFormat(174, 4, "This document is generated by Revoxim Trade Management System", "", 0, "C", false, 0, "")
}
