package service

import (
	"fmt"

	"exim-backend/internal/models"

	"github.com/go-pdf/fpdf"
)

func renderDangerousGoodsDeclarationPDF(pdf *RevoximPdf, data map[string]interface{}, firm *models.FirmProfile) {
	pdf.SetFont("Arial", "", 9)
	pdf.SetMargins(15, 12, 15)

	// -- HEADER --
	pdf.SetFont("Arial", "B", 13)
	pdf.SetTextColor(185, 28, 28) // Deep Red
	pdf.CellFormat(120, 6, "MULTIMODAL DANGEROUS GOODS FORM", "", 0, "L", false, 0, "")

	pdf.SetFont("Arial", "B", 8)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(60, 4, fmt.Sprintf("Doc Ref: %s", safeStr(data, "doc_number", "PENDING")), "", 1, "R", false, 0, "")

	pdf.SetFont("Arial", "", 6.5)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(120, 4, "Complies with SOLAS 74 Ch. VII Reg 4, MARPOL 73/78 Annex III Reg 4, IMDG Code Ch. 5.4 (FAL Form 7)", "", 0, "L", false, 0, "")
	pdf.CellFormat(60, 4, fmt.Sprintf("Date: %s", safeStr(data, "date", "—")), "", 1, "R", false, 0, "")
	pdf.Ln(3)

	pdf.SetLineWidth(0.3)
	pdf.SetDrawColor(51, 65, 85)

	// Helper for cell boxes
	drawBox := func(x, y, w, h float64, label, value string, isBold bool) {
		pdf.Rect(x, y, w, h, "D")
		pdf.SetXY(x+1, y+1)
		pdf.SetFont("Arial", "B", 5.5)
		pdf.SetTextColor(71, 85, 105)
		pdf.CellFormat(w-2, 3, label, "", 2, "L", false, 0, "")

		if isBold {
			pdf.SetFont("Arial", "B", 7.5)
			pdf.SetTextColor(15, 23, 42)
		} else {
			pdf.SetFont("Arial", "", 7)
			pdf.SetTextColor(15, 23, 42)
		}
		pdf.MultiCell(w-2, 3.2, value, "", "L", false)
	}

	startY := pdf.GetY()

	// Row 1: Shipper (Left 90mm) | Reference / Forwarder (Right 90mm)
	shipperVal := fmt.Sprintf("%s\n%s\nTel/Email: %s",
		safeStr(data, "shipper_name", "[Shipper Name]"),
		safeStr(data, "shipper_address", "[Shipper Address]"),
		safeStr(data, "shipper_contact", "—"),
	)
	drawBox(15, startY, 90, 24, "1. SHIPPER / CONSIGNOR", shipperVal, false)

	drawBox(105, startY, 90, 12, "3. PAGE 1 OF 1  |  4. SHIPPER'S REFERENCE NUMBER", safeStr(data, "doc_number", "PENDING"), true)
	fwdVal := fmt.Sprintf("%s (Forwarder: %s)", safeStr(data, "booking_number", "PENDING"), safeStr(data, "forwarder_name", "TBC"))
	drawBox(105, startY+12, 90, 12, "5. FREIGHT FORWARDER'S REFERENCE / BOOKING NO", fwdVal, false)

	// Row 2: Consignee (Left 90mm) | Emergency Banner & Carrier Notice (Right 90mm)
	r2Y := startY + 24
	consigneeVal := fmt.Sprintf("%s\n%s", safeStr(data, "consignee_name", "[Consignee Name]"), safeStr(data, "consignee_address", "[Consignee Address]"))
	drawBox(15, r2Y, 90, 22, "6. CONSIGNEE", consigneeVal, false)

	emVal := fmt.Sprintf("This shipment is accepted for transport per IMDG Code and ICAO/IATA.\n🚨 24/7 EMERGENCY CONTACT: %s", safeStr(data, "dg_emergency_contact", "MANDATORY ON FILE"))
	drawBox(105, r2Y, 90, 22, "7. CARRIER  |  8. REGULATORY & EMERGENCY RESPONSE", emVal, true)

	// Row 3: Routing (4 columns x 45mm)
	r3Y := r2Y + 22
	drawBox(15, r3Y, 45, 11, "10. VESSEL & VOYAGE", safeStr(data, "vessel_voyage", "TBC"), true)
	drawBox(60, r3Y, 45, 11, "11. PORT OF LOADING (POL)", safeStr(data, "port_of_loading", "—"), true)
	drawBox(105, r3Y, 45, 11, "12. PORT OF DISCHARGE (POD)", safeStr(data, "port_of_discharge", "—"), true)
	drawBox(150, r3Y, 45, 11, "13. FINAL DESTINATION", safeStr(data, "port_of_discharge", "—"), true)

	// Row 4: Container Identification (4 columns: 50, 45, 45, 40)
	r4Y := r3Y + 11
	cVal := fmt.Sprintf("%s (Type: %s)", safeStr(data, "container_number", "TBC"), safeStr(data, "container_type", "20' Dry"))
	drawBox(15, r4Y, 50, 11, "14. CONTAINER NUMBER(S)", cVal, true)
	drawBox(65, r4Y, 45, 11, "SEAL NUMBER(S)", safeStr(data, "seal_no", "TBC"), true)
	drawBox(110, r4Y, 40, 11, "TARE WEIGHT (KG)", safeStr(data, "tare_weight", "—"), false)
	drawBox(150, r4Y, 40, 11, "MARINE POLLUTANT", safeStr(data, "marine_pollutant", "NO"), true)

	// Row 5: Box 15 Statutory Dangerous Goods Particulars
	r5Y := r4Y + 11
	pdf.Rect(15, r5Y, 180, 52, "D")
	pdf.SetXY(16, r5Y+1)
	pdf.SetFont("Arial", "B", 6)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(178, 3, "15. NUMBER & KIND OF PACKAGES; PROPER SHIPPING NAME; UN NUMBER; CLASS; PACKING GROUP", "", 2, "L", false, 0, "")

	// Statutory IMDG Highlight Box
	pdf.SetFillColor(254, 242, 242)
	pdf.Rect(17, r5Y+5, 176, 12, "FD")
	pdf.SetXY(19, r5Y+6)
	pdf.SetFont("Arial", "B", 8)
	pdf.SetTextColor(153, 27, 27) // Red bold
	imdgStr := safeStr(data, "statutory_imdg_string", fmt.Sprintf("UN %s, %s, CLASS %s, PG %s", safeStr(data, "un_number", ""), safeStr(data, "dg_proper_shipping_name", ""), safeStr(data, "imdg_class", ""), safeStr(data, "packing_group", "")))
	pdf.CellFormat(172, 4, imdgStr, "", 2, "L", false, 0, "")

	pdf.SetFont("Arial", "", 6.5)
	pdf.SetTextColor(127, 29, 29)
	subLine := fmt.Sprintf("PSN: %s  |  Class: %s  |  Packing Group: %s  |  Flashpoint: %s",
		safeStr(data, "dg_proper_shipping_name", "—"),
		safeStr(data, "imdg_class", "—"),
		safeStr(data, "packing_group", "—"),
		safeStr(data, "flash_point", "N/A"),
	)
	pdf.CellFormat(172, 3.5, subLine, "", 1, "L", false, 0, "")

	// Mini Items Grid Table inside Box 15
	tblY := r5Y + 19
	pdf.SetXY(17, tblY)
	pdf.SetFillColor(248, 250, 252)
	pdf.SetFont("Arial", "B", 6)
	pdf.SetTextColor(51, 65, 85)
	pdf.CellFormat(36, 4, "PACKAGE COUNT & TYPE", "B", 0, "L", true, 0, "")
	pdf.CellFormat(70, 4, "DESCRIPTION OF GOODS", "B", 0, "L", true, 0, "")
	pdf.CellFormat(25, 4, "GROSS MASS", "B", 0, "R", true, 0, "")
	pdf.CellFormat(25, 4, "NET DG MASS", "B", 0, "R", true, 0, "")
	pdf.CellFormat(20, 4, "VOLUME", "B", 1, "R", true, 0, "")

	pdf.SetXY(17, tblY+4)
	pdf.SetFont("Arial", "B", 7)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(36, 4.5, safeStr(data, "packages_display", "50 Packages"), "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "", 7)
	pdf.CellFormat(70, 4.5, safeStr(data, "dg_proper_shipping_name", "Regulated Cargo"), "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 7)
	pdf.CellFormat(25, 4.5, safeStr(data, "gross_weight", "—"), "", 0, "R", false, 0, "")
	pdf.SetTextColor(185, 28, 28)
	pdf.CellFormat(25, 4.5, safeStr(data, "net_dg_quantity", "—"), "", 0, "R", false, 0, "")
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(20, 4.5, safeStr(data, "cbm", "—"), "", 1, "R", false, 0, "")

	pdf.SetXY(17, tblY+11)
	pdf.SetFont("Arial", "I", 6)
	pdf.SetTextColor(71, 85, 105)
	pdf.MultiCell(174, 3, "Special Handling: Stow per IMDG Code General Segregation Requirements. Keep away from heat and living quarters. Ensure 24/7 Emergency response telephone is operational.", "", "L", false)

	// Row 6: Box 20 Container Packing Certificate & Box 22 Shipper's Declaration (90mm each)
	r6Y := r5Y + 52
	boxH := 44.0

	// Box 20 CPC
	pdf.Rect(15, r6Y, 90, boxH, "D")
	pdf.SetXY(16, r6Y+1)
	pdf.SetFont("Arial", "B", 5.5)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(88, 3, "20. CONTAINER PACKING CERTIFICATE (IMDG CODE 5.4.2)", "", 2, "L", false, 0, "")
	pdf.SetFont("Arial", "", 5.5)
	pdf.SetTextColor(51, 65, 85)
	cpcClause := safeStr(data, "box20_cpc_clause", "I hereby declare that the goods described above have been packed/loaded into the container identified in Box 14 in accordance with applicable provisions of IMDG Code Chapter 5.4.2.")
	pdf.MultiCell(88, 2.7, cpcClause, "", "L", false)

	pdf.SetXY(16, r6Y+23)
	pdf.SetFont("Arial", "", 6)
	pdf.CellFormat(88, 3, fmt.Sprintf("Packing Company: %s", safeStr(data, "shipper_name", "[Firm Name]")), "", 2, "L", false, 0, "")
	pdf.CellFormat(88, 3, fmt.Sprintf("Place & Date: %s, %s", safeStr(data, "port_of_loading", "—"), safeStr(data, "date", "—")), "", 2, "L", false, 0, "")

	if firm != nil && fileExists(firm.SignaturePath) {
		pdf.ImageOptions(firm.SignaturePath, 17, r6Y+30, 28, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
	}
	pdf.SetXY(16, r6Y+39)
	pdf.SetFont("Arial", "B", 6)
	pdf.CellFormat(88, 3, "Authorized Container Packer", "", 1, "L", false, 0, "")

	// Box 22 Shipper's Declaration
	pdf.Rect(105, r6Y, 90, boxH, "D")
	pdf.SetXY(106, r6Y+1)
	pdf.SetFont("Arial", "B", 5.5)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(88, 3, "22. SHIPPER'S DECLARATION (SOLAS 74 / IMDG CHAPTER 5.4)", "", 2, "L", false, 0, "")
	pdf.SetFont("Arial", "", 5.5)
	pdf.SetTextColor(51, 65, 85)
	shipClause := safeStr(data, "box22_shippers_declaration", "I hereby declare that the contents of this consignment are fully and accurately described above by proper shipping name(s), and are classified, packaged, marked and labeled/placarded in all respects in proper condition for transport.")
	pdf.MultiCell(88, 2.7, shipClause, "", "L", false)

	pdf.SetXY(106, r6Y+23)
	pdf.SetFont("Arial", "", 6)
	pdf.CellFormat(88, 3, fmt.Sprintf("Signatory: Authorized Representative"), "", 2, "L", false, 0, "")
	pdf.CellFormat(88, 3, fmt.Sprintf("For & On Behalf Of: %s", safeStr(data, "shipper_name", "[Firm Name]")), "", 2, "L", false, 0, "")

	if firm != nil {
		if fileExists(firm.SignaturePath) {
			pdf.ImageOptions(firm.SignaturePath, 107, r6Y+30, 28, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
		}
		if fileExists(firm.CompanyStampPath) {
			pdf.ImageOptions(firm.CompanyStampPath, 155, r6Y+28, 22, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
		}
	}
	pdf.SetXY(106, r6Y+39)
	pdf.SetFont("Arial", "B", 6)
	pdf.CellFormat(88, 3, "Authorized Signatory", "", 1, "L", false, 0, "")

	// Bottom Footer
	pdf.SetXY(15, r6Y+boxH+2)
	pdf.SetFont("Arial", "", 5.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(120, 3, "IMO Dangerous Goods Form (FAL Form 7) — Generated by Revoxim Enterprise", "", 0, "L", false, 0, "")
	pdf.CellFormat(60, 3, fmt.Sprintf("Ref: %s", safeStr(data, "doc_number", "PENDING")), "", 1, "R", false, 0, "")
}
