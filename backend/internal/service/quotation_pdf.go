package service

import (
	"fmt"

	"exim-backend/internal/models"

	"github.com/go-pdf/fpdf"
)

func renderQuotationPDF(pdf *fpdf.Fpdf, data map[string]interface{}, firm *models.FirmProfile) {
	// Setup document font and margins
	pdf.SetFont("Arial", "", 9)
	pdf.SetMargins(20, 20, 20)

	// Fetch Data early
	sellerName := safeStr(data, "seller_name", "")
	if sellerName == "" && firm != nil { sellerName = firm.CompanyName }
	
	sellerAddr := safeStr(data, "seller_address", "")
	if sellerAddr == "" && firm != nil { sellerAddr = firm.CompanyAddress }

	docNo := safeStr(data, "doc_number", "")
	dateStr := safeStr(data, "date", "")
	validUntil := safeStr(data, "valid_until", "30 Days")

	buyerName := safeStr(data, "buyer_name", "")
	buyerAddr := safeStr(data, "buyer_address", "")
	buyerCountry := safeStr(data, "buyer_country", "")

	// Accent Color: Navy Blue #1e3a8a -> RGB(30, 58, 138)
	r, g, b := 30, 58, 138

	// -- LETTERHEAD --
	pdf.SetY(20)
	
	// Right Side: QUOTATION Title and Details Table
	pdf.SetXY(110, 20)
	pdf.SetFont("Arial", "B", 24)
	pdf.SetTextColor(r, g, b)
	pdf.CellFormat(80, 10, "QUOTATION", "", 2, "R", false, 0, "")
	
	// Details table under QUOTATION
	pdf.SetFont("Arial", "B", 8)
	pdf.SetTextColor(100, 116, 139)
	pdf.SetXY(130, 32)
	pdf.CellFormat(25, 4, "Quote No:", "", 0, "R", false, 0, "")
	pdf.SetFont("Arial", "B", 8)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(35, 4, docNo, "", 1, "R", false, 0, "")
	
	pdf.SetX(130)
	pdf.SetFont("Arial", "B", 8)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(25, 4, "Date:", "", 0, "R", false, 0, "")
	pdf.SetFont("Arial", "", 8)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(35, 4, dateStr, "", 1, "R", false, 0, "")
	
	pdf.SetX(130)
	pdf.SetFont("Arial", "B", 8)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(25, 4, "Validity:", "", 0, "R", false, 0, "")
	pdf.SetFont("Arial", "B", 8)
	pdf.SetTextColor(185, 28, 28) // Red
	pdf.CellFormat(35, 4, validUntil, "", 1, "R", false, 0, "")

	// Left Side: Logo and Company Info
	pdf.SetXY(20, 20)
	if firm != nil && fileExists(firm.CompanyLogoPath) {
		pdf.ImageOptions(firm.CompanyLogoPath, 20, 20, 0, 14, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
		pdf.SetXY(20, 38)
	}
	
	pdf.SetFont("Arial", "B", 14)
	pdf.SetTextColor(15, 23, 42)
	pdf.MultiCell(100, 6, sellerName, "", "L", false)
	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(71, 85, 105)
	pdf.MultiCell(100, 4, sellerAddr, "", "L", false)
	
	// Draw horizontal line for letterhead bottom
	yTop := pdf.GetY()
	if yTop < 50 { yTop = 50 } // ensure it's below the right side table
	pdf.SetY(yTop + 5)
	pdf.SetDrawColor(r, g, b)
	pdf.SetLineWidth(0.8)
	pdf.Line(20, pdf.GetY(), 190, pdf.GetY())
	pdf.Ln(8)

	// -- BILL TO SECTION --
	billToY := pdf.GetY()
	pdf.SetFillColor(248, 250, 252)
	pdf.Rect(20, billToY, 170, 25, "F")
	// Left accent border
	pdf.SetFillColor(r, g, b)
	pdf.Rect(20, billToY, 1.5, 25, "F")
	
	pdf.SetXY(25, billToY + 3)
	pdf.SetFont("Arial", "B", 8)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(160, 4, "QUOTATION FOR:", "", 2, "L", false, 0, "")
	
	pdf.SetFont("Arial", "B", 11)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(160, 5, buyerName, "", 2, "L", false, 0, "")
	
	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(51, 65, 85)
	pdf.MultiCell(160, 4, buyerAddr, "", "L", false)
	
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(160, 4, buyerCountry, "", 1, "L", false, 0, "")
	
	// Ensure we move below the box
	pdf.SetY(billToY + 30)

	// -- CONTEXT TEXT --
	rfqQty := safeStr(data, "rfq_quantity", "")
	if rfqQty != "" {
		pdf.SetFont("Arial", "I", 9)
		pdf.SetTextColor(71, 85, 105)
		contextStr := fmt.Sprintf("Thank you for your inquiry. We are pleased to submit the following quotation for your consideration regarding your request for %s %s of %s.", rfqQty, safeStr(data, "rfq_unit", ""), safeStr(data, "rfq_quality", ""))
		pdf.MultiCell(170, 5, contextStr, "", "L", false)
		pdf.Ln(6)
	}

	// -- PRICING TABLE --
	// Columns: PRODUCT DESCRIPTION (40%), HS CODE (15%), QTY (15%), UNIT PRICE (15%), TOTAL (15%)
	w1, w2, w3, w4, w5 := 68.0, 25.5, 25.5, 25.5, 25.5
	
	pdf.SetFillColor(r, g, b)
	pdf.SetTextColor(255, 255, 255)
	pdf.SetDrawColor(203, 213, 225)
	pdf.SetLineWidth(0.2)
	pdf.SetFont("Arial", "B", 8)
	
	curr := safeStr(data, "currency", "USD")
	
	pdf.SetX(20)
	pdf.CellFormat(w1, 7, " PRODUCT DESCRIPTION", "1", 0, "L", true, 0, "")
	pdf.CellFormat(w2, 7, " HS CODE", "1", 0, "C", true, 0, "")
	pdf.CellFormat(w3, 7, " QTY", "1", 0, "R", true, 0, "")
	pdf.CellFormat(w4, 7, " UNIT PRICE ("+curr+")", "1", 0, "R", true, 0, "")
	pdf.CellFormat(w5, 7, " TOTAL ("+curr+")", "1", 1, "R", true, 0, "")
	
	// Table Row
	rowStartY := pdf.GetY()
	
	// Cell 1: Product Description
	pdf.SetXY(20, rowStartY)
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(15, 23, 42)
	pdf.MultiCell(w1-2, 5, safeStr(data, "product_name", ""), "", "L", false)
	pdf.SetX(20)
	pdf.SetFont("Arial", "", 8)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(w1-2, 4, "Origin: "+safeStr(data, "origin_country", ""), "", 2, "L", false, 0, "")
	pdf.CellFormat(w1-2, 4, "Quality: "+safeStr(data, "quality_grade", ""), "", 2, "L", false, 0, "")
	
	rowEndY := pdf.GetY()
	rowH := rowEndY - rowStartY + 2 // padding
	
	// Draw borders for the row
	pdf.Rect(20, rowStartY, w1, rowH, "D")
	pdf.Rect(20+w1, rowStartY, w2, rowH, "D")
	pdf.Rect(20+w1+w2, rowStartY, w3, rowH, "D")
	pdf.Rect(20+w1+w2+w3, rowStartY, w4, rowH, "D")
	pdf.Rect(20+w1+w2+w3+w4, rowStartY, w5, rowH, "D")
	
	// Cell 2: HS Code
	pdf.SetXY(20+w1, rowStartY+2)
	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(w2, 5, safeStr(data, "hs_code", ""), "", 0, "C", false, 0, "")
	
	// Cell 3: Qty
	pdf.SetXY(20+w1+w2, rowStartY+2)
	qtyStr := fmt.Sprintf("%s %s", safeStr(data, "estimated_qty", ""), safeStr(data, "estimated_qty_unit", ""))
	pdf.CellFormat(w3-2, 5, qtyStr, "", 0, "R", false, 0, "")
	
	// Cell 4: Unit Price
	pdf.SetXY(20+w1+w2+w3, rowStartY+2)
	pdf.SetFont("Arial", "", 9)
	pdf.CellFormat(w4-2, 5, safeStr(data, "unit_price", ""), "", 0, "R", false, 0, "")
	
	// Cell 5: Total
	pdf.SetXY(20+w1+w2+w3+w4, rowStartY+2)
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(w5-2, 5, safeStr(data, "total_value", ""), "", 0, "R", false, 0, "")
	
	pdf.SetY(rowStartY + rowH)
	
	// Footer Row (Total Due)
	pdf.SetFillColor(241, 245, 249)
	pdf.SetX(20 + w1 + w2 + w3)
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(w4, 8, " TOTAL DUE:", "1", 0, "R", true, 0, "")
	pdf.SetFont("Arial", "B", 10)
	pdf.SetTextColor(r, g, b)
	pdf.CellFormat(w5, 8, curr+" "+safeStr(data, "total_value", ""), "1", 1, "R", true, 0, "")

	pdf.Ln(8)

	// -- COMMERCIAL TERMS --
	pdf.SetFont("Arial", "B", 10)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(170, 6, "COMMERCIAL TERMS", "B", 1, "L", false, 0, "")
	pdf.Ln(4)
	
	termY := pdf.GetY()
	
	// Left column: Terms
	pdf.SetXY(20, termY)
	pdf.SetFont("Arial", "B", 8)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(30, 5, "Incoterm:", "B", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(50, 5, fmt.Sprintf("%s %s", safeStr(data, "incoterm", ""), safeStr(data, "port_of_loading", "")), "B", 1, "L", false, 0, "")
	
	pdf.SetX(20)
	pdf.SetFont("Arial", "B", 8)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(30, 5, "Payment Terms:", "B", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(50, 5, safeStr(data, "payment_terms", ""), "B", 1, "L", false, 0, "")
	
	pdf.SetX(20)
	pdf.SetFont("Arial", "B", 8)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(30, 5, "Delivery Time:", "B", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(50, 5, safeStr(data, "vessel_etd", ""), "B", 1, "L", false, 0, "")
	
	// Right column: Special Conditions
	pdf.SetXY(110, termY)
	pdf.SetFont("Arial", "B", 8)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(80, 5, "Special Conditions / Notes:", "", 2, "L", false, 0, "")
	
	pdf.SetFont("Arial", "", 8)
	pdf.SetTextColor(71, 85, 105)
	
	defCond := fmt.Sprintf("1. Price is basis %s %s.\n2. Payment terms as stated above.\n3. Quantity tolerance of +/- 5%% at seller's option.\n4. This price is subject to final confirmation upon receipt of your formal purchase order.", safeStr(data, "incoterm", ""), safeStr(data, "port_of_loading", ""))
	cond := safeStr(data, "special_conditions", defCond)
	pdf.MultiCell(80, 4, cond, "", "L", false)

	// -- SIGN-OFF BLOCK --
	pdf.Ln(25)
	// Right aligned sign off
	sigStartY := pdf.GetY()
	
	pdf.SetXY(130, sigStartY)
	pdf.SetFont("Arial", "I", 9)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(60, 4, "For and on behalf of,", "", 2, "L", false, 0, "")
	
	pdf.SetFont("Arial", "B", 10)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(60, 6, sellerName, "", 2, "L", false, 0, "")
	
	sigY := pdf.GetY()
	
	if firm != nil {
		if fileExists(firm.SignaturePath) {
			pdf.ImageOptions(firm.SignaturePath, 130, sigY+2, 40, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
		}
		if fileExists(firm.CompanyStampPath) {
			pdf.ImageOptions(firm.CompanyStampPath, 150, sigY-5, 30, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
		}
	}
	
	pdf.SetXY(130, sigY+20)
	pdf.SetDrawColor(15, 23, 42)
	pdf.SetLineWidth(0.3)
	pdf.Line(130, pdf.GetY(), 190, pdf.GetY())
	
	pdf.SetY(pdf.GetY()+2)
	pdf.SetFont("Arial", "B", 8)
	pdf.CellFormat(60, 4, "Authorized Signatory", "", 1, "L", false, 0, "")

	// Bottom Footer Text
	pdf.SetY(280) // bottom of A4
	pdf.SetFont("Arial", "", 6.5)
	pdf.SetTextColor(150, 150, 150)
	pdf.CellFormat(170, 4, "This document is generated by Aetra Trade Management System", "", 0, "C", false, 0, "")
}
