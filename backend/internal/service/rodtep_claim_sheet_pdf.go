package service

import (
	"fmt"
	"strconv"
	"strings"

	"exim-backend/internal/models"

	"github.com/go-pdf/fpdf"
)

func renderRodtepClaimSheetPDF(pdf *RevoximPdf, data map[string]interface{}, firm *models.FirmProfile) {
	// Setup document font and margins
	pdf.SetFont("Arial", "", 9)
	pdf.SetMargins(18, 15, 18)

	// -- HEADER BAND --
	pdf.SetFillColor(30, 64, 175) // blue-800
	pdf.Rect(0, 0, 210, 22, "F")

	pdf.SetXY(18, 7)
	pdf.SetFont("Arial", "B", 14)
	pdf.SetTextColor(255, 255, 255)
	pdf.CellFormat(174, 6, "RODTEP CLAIM COMPUTATION SHEET", "", 2, "C", false, 0, "")

	pdf.SetFont("Arial", "", 8)
	pdf.CellFormat(174, 4, "Remission of Duties and Taxes on Exported Products (RoDTEP)", "", 2, "C", false, 0, "")

	pdf.SetFillColor(29, 78, 216) // blue-700
	pdf.Rect(0, 22, 210, 0.7, "F")

	pdf.SetY(26)

	// -- NOTICE BANNER --
	pdf.SetFillColor(254, 240, 138) // yellow-200
	pdf.SetDrawColor(202, 138, 4)   // yellow-600
	pdf.SetLineWidth(0.3)
	pdf.Rect(18, 26, 174, 12, "DF")

	pdf.SetXY(20, 28)
	pdf.SetFont("Arial", "I", 8.5)
	pdf.SetTextColor(133, 77, 14) // yellow-800
	pdf.MultiCell(170, 4, "NOTICE: This document is prepared to assist in filing the RoDTEP claim through the ICEGATE portal after receiving the Let Export Order (LEO) on the Shipping Bill.", "", "C", false)

	pdf.Ln(8)
	pdf.SetLineWidth(0.2) // reset

	renderHeader := func(title string) {
		pdf.SetFillColor(241, 245, 249)
		pdf.SetDrawColor(203, 213, 225)
		pdf.SetFont("Arial", "B", 9)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(174, 6, " "+title, "1", 1, "L", true, 0, "")
	}

	renderRowPair := func(l1, v1, l2, v2 string) {
		w1, w2, w3, w4 := 40.0, 47.0, 40.0, 47.0
		pdf.SetFont("Arial", "B", 8.5)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(w1, 6, " "+l1, "1", 0, "L", false, 0, "")
		pdf.SetFont("Arial", "B", 8.5)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(w2, 6, " "+v1, "1", 0, "L", false, 0, "")

		pdf.SetFont("Arial", "B", 8.5)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(w3, 6, " "+l2, "1", 0, "L", false, 0, "")
		pdf.SetFont("Arial", "B", 8.5)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(w4, 6, " "+v2, "1", 1, "L", false, 0, "")
	}

	renderFullRow := func(l, v string) {
		w1, w2 := 40.0, 134.0
		pdf.SetFont("Arial", "B", 8.5)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(w1, 6, " "+l, "1", 0, "L", false, 0, "")
		pdf.SetFont("Arial", "B", 8.5)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(w2, 6, " "+v, "1", 1, "L", false, 0, "")
	}

	// -- SHIPPING REFERENCE TABLE --
	renderHeader("SHIPPING REFERENCE")
	sbNo := safeStr(data, "shipping_bill_number", "To be filled")
	sbDate := safeStr(data, "shipping_bill_date", "To be filled")
	leoNo := safeStr(data, "leo_number", "To be filled after customs clearance")
	leoDate := safeStr(data, "let_export_order_date", "To be filled")

	renderRowPair("Shipping Bill Number", sbNo, "Shipping Bill Date", sbDate)
	renderFullRow("Let Export Order (LEO) No", leoNo)
	renderFullRow("Let Export Order Date", leoDate)

	pdf.Ln(4)

	// -- GOODS DETAILS --
	renderHeader("GOODS DETAILS")
	renderFullRow("Product Name", safeStr(data, "product_name", "—"))
	renderFullRow("HS Code", safeStr(data, "hs_code", "—"))
	renderFullRow("Description", safeStr(data, "technical_specifications", safeStr(data, "quality_grade", "—")))

	fobStr := safeStr(data, "fob_value", "0")
	renderFullRow("FOB Value (INR)", fobStr)

	pdf.Ln(4)

	// -- CALCULATION TABLE --
	renderHeader("RODTEP COMPUTATION")

	rateStr := "0"
	if firm != nil && firm.RodtepRate != "" {
		rateStr = firm.RodtepRate
	}

	// Try parsing mathematical values to calculate the claim
	fobVal, _ := strconv.ParseFloat(strings.ReplaceAll(fobStr, ",", ""), 64)
	rateVal, _ := strconv.ParseFloat(rateStr, 64)
	claimable := (fobVal * rateVal) / 100.0

	claimStr := "0.00"
	if claimable > 0 {
		claimStr = fmt.Sprintf("%.2f", claimable)
	}

	renderFullRow("Declared FOB Value (INR)", fobStr)
	renderFullRow("Applicable RoDTEP Rate (%)", rateStr+"%")

	// Highlight claimable amount row
	pdf.SetFillColor(220, 252, 231) // green-100
	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(40, 7, " Claimable Amount (INR)", "1", 0, "L", true, 0, "")
	pdf.SetFont("Arial", "B", 10)
	pdf.SetTextColor(21, 128, 61) // green-700
	pdf.CellFormat(134, 7, " "+claimStr, "1", 1, "L", true, 0, "")

	renderFullRow("Scroll Credit ID", "To be filled by system post-filing")

	pdf.Ln(4)

	// -- BANK DETAILS --
	renderHeader("BANK REMITTANCE DETAILS (For RoDTEP Credit)")
	bankName := "—"
	accNo := "—"
	ifsc := safeStr(data, "ifsc_code", "")

	if firm != nil {
		if firm.BankName != "" {
			bankName = firm.BankName
		}
		if firm.BankAccountNo != "" {
			accNo = firm.BankAccountNo
		}
	}

	renderFullRow("Bank Name", bankName)
	renderFullRow("Account Number", accNo)

	if ifsc == "" {
		pdf.SetFont("Arial", "B", 8.5)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(40, 6, " IFSC Code", "1", 0, "L", false, 0, "")
		pdf.SetFont("Arial", "I", 8.5)
		pdf.SetTextColor(220, 38, 38) // red
		pdf.CellFormat(134, 6, " Please update IFSC code in Firm Profile", "1", 1, "L", false, 0, "")
	} else {
		renderFullRow("IFSC Code", ifsc)
	}

	pdf.Ln(8)

	// -- DECLARATION --
	pdf.SetFont("Arial", "I", 8.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.MultiCell(174, 4.5, "We hereby declare that the above computation is based on the actual FOB value realized or to be realized. We undertake to refund the RoDTEP claim amount with applicable interest in case the export proceeds are not realized within the timeframe prescribed under FEMA.", "", "L", false)

	pdf.Ln(10)

	sigY := pdf.GetY()

	compName := safeStr(data, "exporter_name", "")
	iec := "—"
	gstin := "—"

	if firm != nil {
		if compName == "" {
			compName = firm.CompanyName
		}
		if firm.IECCode != "" {
			iec = firm.IECCode
		}
		if firm.GSTIN != "" {
			gstin = firm.GSTIN
		}

		if fileExists(firm.SignaturePath) {
			pdf.ImageOptions(firm.SignaturePath, 18, sigY, 25, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
		}
		if fileExists(firm.CompanyStampPath) {
			pdf.ImageOptions(firm.CompanyStampPath, 45, sigY-5, 25, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
		}
	}

	pdf.SetXY(18, sigY+25)
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(80, 5, "For "+compName, "", 1, "L", false, 0, "")
	pdf.SetFont("Arial", "", 8.5)
	pdf.CellFormat(80, 5, "IEC: "+iec+"   |   GSTIN: "+gstin, "", 1, "L", false, 0, "")
	pdf.CellFormat(80, 5, "Authorised Signatory", "", 1, "L", false, 0, "")
	pdf.CellFormat(80, 5, "Date: "+safeStr(data, "date", ""), "", 1, "L", false, 0, "")
}
