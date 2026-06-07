package service

import (
	"fmt"
	"strings"

	"exim-backend/internal/models"

	"github.com/go-pdf/fpdf"
)

func renderNonDgDeclarationPDF(pdf *fpdf.Fpdf, data map[string]interface{}, firm *models.FirmProfile) {
	// Setup document font and margins
	pdf.SetFont("Times", "", 11)
	pdf.SetMargins(25, 25, 25)

	// -- HEADER BAND (LETTERHEAD) --
	sellerName := safeStr(data, "shipper_name", safeStr(data, "exporter_name", ""))
	if sellerName == "" && firm != nil { sellerName = firm.CompanyName }
	
	sellerAddr := safeStr(data, "shipper_address", safeStr(data, "exporter_address", ""))
	if sellerAddr == "" && firm != nil { sellerAddr = firm.CompanyAddress }

	// Try to draw logo if available
	if firm != nil && fileExists(firm.CompanyLogoPath) {
		pdf.ImageOptions(firm.CompanyLogoPath, 25, 20, 0, 15, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
		pdf.Ln(20)
	}

	pdf.SetFont("Times", "B", 14)
	pdf.CellFormat(0, 6, strings.ToUpper(sellerName), "", 1, "L", false, 0, "")
	pdf.SetFont("Times", "", 10)
	pdf.MultiCell(0, 5, sellerAddr, "", "L", false)
	
	// Draw horizontal line for letterhead
	pdf.Ln(3)
	pdf.SetLineWidth(0.5)
	pdf.Line(25, pdf.GetY(), 185, pdf.GetY())
	pdf.Ln(10)

	// -- TO / DATE ROW --
	pdf.SetFont("Times", "B", 11)
	pdf.CellFormat(90, 5, "To:", "", 0, "L", false, 0, "")
	
	pdf.SetFont("Times", "B", 11)
	pdf.CellFormat(30, 5, "Date:", "", 0, "R", false, 0, "")
	pdf.SetFont("Times", "", 11)
	pdf.CellFormat(40, 5, safeStr(data, "date", ""), "", 1, "R", false, 0, "")

	// Forwarder/Buyer details
	forwarder := safeStr(data, "forwarder_name", "")
	if forwarder == "" { forwarder = safeStr(data, "buyer_name", "To Whom It May Concern") }
	
	pdf.SetFont("Times", "", 11)
	pdf.CellFormat(90, 5, forwarder, "", 0, "L", false, 0, "")
	
	docNo := safeStr(data, "doc_number", "")
	pdf.SetFont("Times", "B", 11)
	pdf.CellFormat(30, 5, "Ref No:", "", 0, "R", false, 0, "")
	pdf.SetFont("Times", "", 11)
	pdf.CellFormat(40, 5, docNo, "", 1, "R", false, 0, "")

	pdf.CellFormat(90, 5, safeStr(data, "buyer_address", ""), "", 1, "L", false, 0, "")
	
	pdf.Ln(10)

	// -- SUBJECT --
	pdf.SetFont("Times", "BU", 12)
	pdf.CellFormat(0, 6, "SUBJECT: NON-DANGEROUS GOODS DECLARATION", "", 1, "C", false, 0, "")
	pdf.Ln(8)

	// -- BODY TEXT 1 --
	pdf.SetFont("Times", "", 11)
	body1 := "This is to certify that the articles/substances in the shipment detailed below are fully and accurately described by their proper shipping names. We hereby declare that these goods are NOT classified as dangerous or hazardous under the current editions of the International Maritime Dangerous Goods (IMDG) Code, the IATA Dangerous Goods Regulations (DGR), or the ICAO Technical Instructions."
	pdf.MultiCell(0, 6, body1, "", "J", false)
	pdf.Ln(8)

	// -- SHIPMENT DETAILS TABLE --
	pdf.SetFont("Times", "B", 10.5)
	
	renderRow := func(label, value string) {
		pdf.SetFont("Times", "B", 10.5)
		pdf.CellFormat(60, 7, label, "B", 0, "L", false, 0, "")
		pdf.SetFont("Times", "", 10.5)
		pdf.CellFormat(100, 7, value, "B", 1, "L", false, 0, "")
	}

	commodity := safeStr(data, "commodity", safeStr(data, "product_name", ""))
	renderRow("Commodity Description:", commodity)
	
	renderRow("HS Code:", safeStr(data, "hs_code", ""))
	
	qtyWeight := fmt.Sprintf("%s Packages, Gross: %s KG", safeStr(data, "number_of_packages", "—"), safeStr(data, "gross_weight_kg", safeStr(data, "gross_weight", "—")))
	renderRow("Quantity & Weight:", qtyWeight)
	
	contSeal := fmt.Sprintf("%s / %s", safeStr(data, "container_no", "TBC"), safeStr(data, "seal_no", "TBC"))
	renderRow("Container / Seal No:", contSeal)
	
	renderRow("Vessel / Flight No:", safeStr(data, "vessel_flight_no", "TBC"))
	
	route := fmt.Sprintf("%s to %s", safeStr(data, "port_of_loading", ""), safeStr(data, "port_of_discharge", safeStr(data, "port_of_destination", "")))
	renderRow("Port of Loading to Discharge:", route)
	
	blNo := safeStr(data, "bl_number", "")
	if blNo != "" {
		renderRow("BL / AWB Number:", blNo)
	}

	pdf.Ln(8)

	// -- BODY TEXT 2 --
	body2 := "Furthermore, the goods are in proper condition for transportation and are not restricted for sea or air carriage. We accept full responsibility for any consequences, liabilities, or expenses resulting from any misstatement or omission in this declaration and agree to indemnify the carrier against all claims arising from this shipment."
	pdf.SetFont("Times", "", 11)
	pdf.MultiCell(0, 6, body2, "", "J", false)
	pdf.Ln(15)

	// -- SIGNATURE BLOCK --
	pdf.SetFont("Times", "I", 11)
	pdf.CellFormat(0, 6, "For and on behalf of,", "", 1, "L", false, 0, "")
	
	pdf.SetFont("Times", "B", 11)
	pdf.CellFormat(0, 6, sellerName, "", 1, "L", false, 0, "")
	
	certY := pdf.GetY()
	
	// Draw signature image
	if firm != nil {
		if fileExists(firm.SignaturePath) {
			pdf.ImageOptions(firm.SignaturePath, 25, certY+2, 40, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
		}
		if fileExists(firm.CompanyStampPath) {
			pdf.ImageOptions(firm.CompanyStampPath, 80, certY, 30, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
		}
	}
	
	pdf.SetY(certY + 25)
	pdf.SetLineWidth(0.2)
	pdf.Line(25, pdf.GetY(), 85, pdf.GetY())
	pdf.Ln(1)
	pdf.SetFont("Times", "B", 10)
	pdf.CellFormat(60, 5, "Authorized Signatory", "", 1, "L", false, 0, "")
}
