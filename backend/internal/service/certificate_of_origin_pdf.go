package service

import (
	"fmt"

	"exim-backend/internal/models"

	"github.com/go-pdf/fpdf"
)

func renderCertificateOfOriginPDF(pdf *AetraPdf, data map[string]interface{}, firm *models.FirmProfile) {
	// Setup document font and margins
	pdf.SetFont("Arial", "", 9)
	pdf.SetMargins(18, 15, 18)

	// -- HEADER BAND --
	pdf.SetFillColor(15, 23, 42) // Dark Navy
	pdf.Rect(0, 0, 210, 26, "F")

	// Left 60%
	pdf.SetXY(18, 6)
	// Manual letter spacing for CERTIFICATE OF ORIGIN can be faked by adding spaces between letters
	// C E R T I F I C A T E   O F   O R I G I N
	title := "C E R T I F I C A T E   O F   O R I G I N"
	pdf.SetFont("Arial", "B", 14) // Slightly smaller size to fit spaces
	pdf.SetTextColor(255, 255, 255)
	pdf.CellFormat(110, 6, title, "", 2, "L", false, 0, "")
	
	pdf.SetFont("Arial", "", 10)
	pdf.CellFormat(110, 5, "Non-Preferential Certificate", "", 2, "L", false, 0, "")
	
	pdf.SetFont("Arial", "", 7)
	pdf.SetTextColor(200, 200, 200)
	pdf.CellFormat(110, 4, "Issued in accordance with ICC Publication 809e", "", 0, "L", false, 0, "")

	// Right 40%
	docNo := safeStr(data, "doc_number", "")
	pdf.SetXY(128, 6)
	pdf.SetFont("Arial", "", 7)
	pdf.SetTextColor(200, 200, 200)
	pdf.CellFormat(64, 4, "DOCUMENT NO.", "", 2, "R", false, 0, "")
	pdf.SetFont("Arial", "B", 12)
	pdf.SetTextColor(255, 255, 255)
	pdf.CellFormat(64, 5, docNo, "", 2, "R", false, 0, "")
	
	pdf.SetFont("Arial", "", 9)
	pdf.CellFormat(64, 5, "Date: "+safeStr(data, "date", "—"), "", 2, "R", false, 0, "")
	
	pdf.SetFont("Arial", "", 8)
	pdf.SetTextColor(200, 200, 200)
	pdf.CellFormat(64, 4, fmt.Sprintf("Page %d", pdf.PageNo()), "", 0, "R", false, 0, "")

	// -- TEAL ACCENT LINE --
	pdf.SetFillColor(20, 184, 166) // Teal
	pdf.Rect(0, 26, 210, 0.7, "F") // ~2pt height
	
	pdf.SetY(28)

	// -- IMPORTANT NOTICE BOX --
	pdf.SetFillColor(255, 243, 205) // Amber background
	pdf.SetDrawColor(255, 165, 0)   // Amber border
	pdf.SetLineWidth(0.2)
	
	noticeText := "DRAFT DOCUMENT — This Certificate of Origin must be taken to your local Chamber of Commerce or authorised trade body for official stamping and certification before it becomes legally valid. The document is not accepted by customs authorities without the official certification stamp."
	
	pdf.SetXY(18, 28)
	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "B", 8)
	pdf.MultiCell(174, 4, noticeText, "1", "L", true)

	pdf.Ln(2)

	// -- MAIN BODY GRID FRAMEWORK --
	pdf.SetDrawColor(100, 116, 139) // 1pt solid dark grey
	pdf.SetLineWidth(0.35)
	
	gridY := pdf.GetY()
	
	// Helper to draw a box header
	drawBoxHeader := func(x, y, w float64, label string) {
		pdf.SetXY(x, y+1)
		pdf.SetFont("Arial", "B", 7.5)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(w, 4, " "+label, "", 0, "L", false, 0, "")
	}

	// ROW 1 & 2 (Y=gridY to gridY+55)
	// Left: Box 1 (H=30), Box 3 (H=25). Right: Box 2 (H=15), Box 4 (H=40)
	
	// Box 1: Exporter
	pdf.Rect(18, gridY, 87, 30, "D")
	drawBoxHeader(18, gridY, 87, "1. EXPORTER (NAME, ADDRESS, COUNTRY)")
	pdf.SetXY(20, gridY+6)
	pdf.SetFont("Arial", "B", 10)
	pdf.SetTextColor(15, 23, 42)
	sellerName := safeStr(data, "seller_name", "")
	if sellerName == "" && firm != nil { sellerName = firm.CompanyName }
	pdf.MultiCell(83, 4.5, sellerName, "", "L", false)
	pdf.SetX(20)
	pdf.SetFont("Arial", "", 8.5)
	sellerAddr := safeStr(data, "seller_address", "")
	if sellerAddr == "" && firm != nil { sellerAddr = firm.CompanyAddress }
	pdf.MultiCell(83, 4, sellerAddr, "", "L", false)
	pdf.SetX(20)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.MultiCell(83, 4, safeStr(data, "seller_country", ""), "", "L", false)
	taxVal := safeStr(data, "seller_tax_slot1_value", "")
	if taxVal != "" {
		pdf.SetX(20)
		pdf.SetFont("Arial", "", 8)
		pdf.MultiCell(83, 4, safeStr(data, "seller_tax_slot1_label", "")+": "+taxVal, "", "L", false)
	}

	// Box 2: Reference Number
	pdf.Rect(105, gridY, 87, 15, "D")
	drawBoxHeader(105, gridY, 87, "2. REFERENCE NUMBER")
	pdf.SetXY(107, gridY+7)
	pdf.SetFont("Arial", "B", 11)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(83, 5, docNo, "", 0, "L", false, 0, "")

	// Box 3: Consignee
	pdf.Rect(18, gridY+30, 87, 25, "D")
	drawBoxHeader(18, gridY+30, 87, "3. CONSIGNEE (NAME, ADDRESS, COUNTRY)")
	pdf.SetXY(20, gridY+36)
	pdf.SetFont("Arial", "B", 10)
	pdf.SetTextColor(15, 23, 42)
	pdf.MultiCell(83, 4.5, safeStr(data, "buyer_name", ""), "", "L", false)
	pdf.SetX(20)
	pdf.SetFont("Arial", "", 8.5)
	pdf.MultiCell(83, 4, safeStr(data, "buyer_address", ""), "", "L", false)
	pdf.SetX(20)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.MultiCell(83, 4, safeStr(data, "buyer_country", ""), "", "L", false)

	// Box 4: Transport Details
	pdf.Rect(105, gridY+15, 87, 40, "D")
	drawBoxHeader(105, gridY+15, 87, "4. TRANSPORT DETAILS")
	pdf.SetXY(107, gridY+22)
	pdf.SetFont("Arial", "", 8)
	pdf.CellFormat(83, 4, "Means of transport and route:", "", 2, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 8.5)
	vessel := safeStr(data, "vessel_name", "")
	pol := safeStr(data, "port_of_loading", "")
	pod := safeStr(data, "port_of_destination", "")
	
	route := fmt.Sprintf("Ocean Freight to %s", pod)
	pdf.MultiCell(83, 4.5, route, "", "L", false)
	
	pdf.SetFont("Arial", "", 8)
	pdf.Ln(1)
	pdf.SetX(107)
	pdf.CellFormat(83, 4, fmt.Sprintf("Vessel: %s   Port of Loading: %s", vessel, pol), "", 2, "L", false, 0, "")
	
	pdf.SetXY(107, gridY+38)
	pdf.SetFont("Arial", "", 8)
	pdf.CellFormat(83, 4, "Country of destination:", "", 2, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 8.5)
	pdf.MultiCell(83, 4.5, safeStr(data, "buyer_country", ""), "", "L", false)

	// ROW 3 (Y=gridY+55 to gridY+140)
	// Left: Box 5 (H=85). Right: Box 6 (H=50), Box 7 (H=35)
	row3Y := gridY + 55

	// Box 5: Description of goods
	pdf.Rect(18, row3Y, 87, 85, "D")
	drawBoxHeader(18, row3Y, 87, "5. MARKS, NUMBERS, PACKAGES, DESCRIPTION OF GOODS")
	
	pdf.SetXY(20, row3Y+8)
	pdf.SetFont("Arial", "", 8)
	pdf.SetTextColor(15, 23, 42)
	marks := safeStr(data, "marks_and_numbers", "")
	if marks == "" { marks = "See Packing List" }
	pdf.MultiCell(83, 4, "Marks & Numbers: "+marks, "", "L", false)
	
	pdf.Ln(2)
	packages := safeStr(data, "number_of_packages", "")
	packagingType := safeStr(data, "packaging_details", "")
	if packages != "" {
		pdf.SetX(20)
		pdf.MultiCell(83, 4, "Packages: "+packages+" "+packagingType, "", "L", false)
		pdf.Ln(2)
	}
	
	pdf.SetX(20)
	pdf.SetFont("Arial", "B", 9)
	pdf.MultiCell(83, 4.5, safeStr(data, "product_name", ""), "", "L", false)
	
	grade := safeStr(data, "quality_grade", "")
	if grade != "" {
		pdf.SetX(20)
		pdf.SetFont("Arial", "I", 8.5)
		pdf.MultiCell(83, 4, grade, "", "L", false)
	}
	
	pdf.SetX(20)
	pdf.SetFont("Arial", "", 8)
	pdf.MultiCell(83, 4, "HS Code: "+safeStr(data, "hs_code", ""), "", "L", false)
	
	pdf.Ln(2)
	pdf.SetX(20)
	pdf.SetFont("Arial", "", 7.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.MultiCell(83, 3.5, "Technical Specifications: "+safeStr(data, "technical_specifications", ""), "", "L", false)
	
	pdf.SetXY(20, row3Y+76)
	pdf.SetFont("Arial", "B", 8)
	pdf.SetTextColor(15, 23, 42)
	originCountry := safeStr(data, "origin_country", "")
	pdf.CellFormat(83, 5, "Country of Origin: "+originCountry, "", 0, "L", false, 0, "")

	// Box 6: Gross weight
	pdf.Rect(105, row3Y, 87, 50, "D")
	drawBoxHeader(105, row3Y, 87, "6. GROSS WEIGHT OR OTHER QUANTITY")
	pdf.SetXY(107, row3Y+8)
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(83, 5, safeStr(data, "gross_weight", "")+" KG", "", 2, "L", false, 0, "")
	pdf.SetFont("Arial", "", 8.5)
	pdf.CellFormat(83, 5, safeStr(data, "estimated_qty", "")+" "+safeStr(data, "estimated_qty_unit", ""), "", 2, "L", false, 0, "")

	// Box 7: Invoice
	pdf.Rect(105, row3Y+50, 87, 35, "D")
	drawBoxHeader(105, row3Y+50, 87, "7. INVOICE")
	pdf.SetXY(107, row3Y+58)
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(15, 23, 42)
	invRef := safeStr(data, "invoice_reference", "")
	if invRef == "" { invRef = "Pending CI" }
	pdf.CellFormat(83, 5, "No. "+invRef, "", 2, "L", false, 0, "")
	pdf.SetFont("Arial", "", 8.5)
	pdf.CellFormat(83, 5, "Date: "+safeStr(data, "date", ""), "", 2, "L", false, 0, "")

	// ROW 4 (Y=gridY+140 to gridY+200)
	// Box 8 & Box 9
	row4Y := gridY + 140

	// Box 8: Declaration
	pdf.SetFillColor(241, 245, 249) // light grey for declaration
	pdf.Rect(18, row4Y, 87, 60, "DF")
	pdf.SetXY(20, row4Y+2)
	pdf.SetFont("Arial", "B", 8)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(83, 5, "8. DECLARATION BY THE EXPORTER", "", 2, "L", false, 0, "")
	
	pdf.SetFont("Arial", "", 8)
	destCountry := safeStr(data, "buyer_country", "")
	if originCountry == "" { originCountry = "the respective" }
	declText := fmt.Sprintf("The undersigned hereby declares that the above details and statements are correct, that all the goods were produced in %s and that they comply with the origin requirements specified for those goods in %s in respect of all other goods to which they relate.", originCountry, destCountry)
	
	pdf.SetXY(20, row4Y+10)
	pdf.MultiCell(83, 4.5, declText, "", "L", false)

	// Box 9: Certification
	pdf.Rect(105, row4Y, 87, 60, "D")
	pdf.SetXY(107, row4Y+2)
	pdf.SetFont("Arial", "B", 8)
	pdf.CellFormat(83, 5, "9. CERTIFICATION", "", 2, "L", false, 0, "")
	
	pdf.SetXY(107, row4Y+7)
	pdf.SetFont("Arial", "", 7.5)
	pdf.CellFormat(83, 4, "Place and date, signature and stamp of authorised signatory", "", 2, "L", false, 0, "")
	
	pdf.SetFont("Arial", "B", 8)
	city := safeStr(data, "seller_country", "")
	pdf.CellFormat(83, 4, fmt.Sprintf("%s, %s", city, safeStr(data, "date", "")), "", 2, "L", false, 0, "")
	
	// Add signature if available
	if firm != nil {
		if fileExists(firm.SignaturePath) {
			pdf.ImageOptions(firm.SignaturePath, 110, row4Y+16, 25, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
		}
		if fileExists(firm.CompanyStampPath) {
			pdf.ImageOptions(firm.CompanyStampPath, 107, row4Y+12, 30, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
		}
	}
	
	pdf.SetXY(107, row4Y+30)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.CellFormat(83, 4, safeStr(data, "signatory_name", ""), "", 2, "L", false, 0, "")
	pdf.SetFont("Arial", "", 7.5)
	pdf.CellFormat(83, 4, "Authorised Signatory", "", 2, "L", false, 0, "")
	
	// Dashed box for Chamber Stamp
	pdf.SetDrawColor(150, 150, 150)
	pdf.SetDashPattern([]float64{2, 2}, 0)
	pdf.Rect(138, row4Y+20, 50, 35, "D")
	pdf.SetDashPattern([]float64{}, 0) // reset
	
	pdf.SetXY(138, row4Y+30)
	pdf.SetFont("Arial", "B", 6)
	pdf.SetTextColor(150, 150, 150)
	pdf.CellFormat(50, 3, "CHAMBER OF COMMERCE", "", 2, "C", false, 0, "")
	pdf.CellFormat(50, 3, "OFFICIAL STAMP AND CERTIFICATION", "", 2, "C", false, 0, "")
	
	pdf.SetXY(138, row4Y+48)
	pdf.SetFont("Arial", "", 5)
	pdf.CellFormat(50, 3, "This space reserved for Chamber of Commerce certification stamp.", "", 2, "C", false, 0, "")

	// Bottom Footer Text
	pdf.SetY(280) // bottom of A4
	pdf.SetFont("Arial", "", 6.5)
	pdf.SetTextColor(150, 150, 150)
	pdf.CellFormat(174, 4, "This document is generated by Aetra Trade Management System", "", 0, "C", false, 0, "")
}
