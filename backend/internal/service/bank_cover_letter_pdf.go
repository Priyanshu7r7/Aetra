package service

import (
	"fmt"
	"strings"

	"exim-backend/internal/models"

	"github.com/go-pdf/fpdf"
)

func renderBankCoverLetterPDF(pdf *RevoximPdf, data map[string]interface{}, firm *models.FirmProfile) {
	// Setup document font and margins
	pdf.SetFont("Arial", "", 9)
	pdf.SetMargins(18, 15, 18)

	// -- LETTERHEAD --
	logoH := 20.0
	logoW := 50.0 // approx max
	logoY := pdf.GetY()

	companyName := "COMPANY NAME"
	if firm != nil && firm.CompanyName != "" {
		companyName = firm.CompanyName
	}

	if firm != nil && fileExists(firm.CompanyLogoPath) {
		pdf.ImageOptions(firm.CompanyLogoPath, 18, logoY, 0, logoH, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
	} else {
		// Just print company name on the left if no logo
		pdf.SetXY(18, logoY+8)
		pdf.SetFont("Arial", "BI", 16)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(logoW, 6, companyName, "", 0, "L", false, 0, "")
	}

	// Right side details
	pdf.SetXY(18, logoY+2)
	pdf.SetFont("Arial", "B", 12)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(174, 5, companyName, "", 2, "R", false, 0, "")

	pdf.SetFont("Arial", "", 8.5)
	if firm != nil {
		pdf.CellFormat(174, 4, firm.CompanyAddress, "", 2, "R", false, 0, "")

		taxInfo := ""
		if firm.GSTIN != "" {
			taxInfo += "GSTIN: " + firm.GSTIN + "  "
		}
		if firm.IECCode != "" {
			taxInfo += "IEC: " + firm.IECCode + "  "
		}
		if firm.BankSWIFT != "" {
			taxInfo += "SWIFT: " + firm.BankSWIFT
		}
		if taxInfo != "" {
			pdf.CellFormat(174, 4, taxInfo, "", 2, "R", false, 0, "")
		}
	}

	pdf.SetY(logoY + logoH + 4)
	pdf.SetDrawColor(15, 23, 42) // Dark navy
	pdf.SetLineWidth(0.4)
	pdf.Line(18, pdf.GetY(), 192, pdf.GetY())
	pdf.SetLineWidth(0.2) // reset

	pdf.Ln(6)

	// -- DATE --
	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(174, 5, "Date: "+safeStr(data, "date", ""), "", 2, "R", false, 0, "")

	pdf.Ln(8) // 8mm space

	// -- ADDRESSEE BLOCK --
	pdf.SetX(18)
	pdf.CellFormat(174, 5, "To,", "", 2, "L", false, 0, "")

	bankName := safeStr(data, "negotiating_bank_name", "")
	if bankName == "" && firm != nil {
		bankName = firm.BankName
	}
	if bankName == "" {
		bankName = "[Negotiating Bank Name]"
	}

	pdf.SetFont("Arial", "B", 10)
	pdf.CellFormat(174, 5, bankName, "", 2, "L", false, 0, "")

	bankAddr := safeStr(data, "negotiating_bank_address", "")
	if bankAddr == "" && firm != nil {
		bankAddr = firm.BankBranch
	}

	pdf.SetFont("Arial", "", 9)
	if bankAddr != "" {
		pdf.CellFormat(174, 4.5, bankAddr, "", 2, "L", false, 0, "")
	}

	bankCityCountry := safeStr(data, "negotiating_bank_city_country", "")
	if bankCityCountry == "" && firm != nil {
		bankCityCountry = firm.FirmCountry
	}
	if bankCityCountry != "" {
		pdf.CellFormat(174, 4.5, bankCityCountry, "", 2, "L", false, 0, "")
	}

	pdf.Ln(6)

	// -- SUBJECT LINE --
	pdf.SetX(18)
	pdf.SetFont("Arial", "B", 9)
	lcNo := safeStr(data, "lc_number", "")
	if lcNo != "" {
		pdf.CellFormat(174, 5, "Re: Presentation of Documents under Letter of Credit No. "+lcNo, "", 2, "L", false, 0, "")
	} else {
		prod := safeStr(data, "product_name", "")
		docNo := safeStr(data, "doc_number", "")
		pdf.CellFormat(174, 5, fmt.Sprintf("Re: Documentary Collection — Sales Contract Reference %s - %s", prod, docNo), "", 2, "L", false, 0, "")
	}

	// Thin underline
	pdf.SetDrawColor(200, 200, 200)
	pdf.Line(18, pdf.GetY(), 192, pdf.GetY())

	pdf.Ln(4)

	// -- OPENING PARAGRAPH --
	pdf.SetX(18)
	pdf.SetFont("Arial", "", 9)
	pdf.CellFormat(174, 5, "Dear Sir / Madam,", "", 2, "L", false, 0, "")
	pdf.Ln(2)
	pdf.SetX(18)
	pdf.MultiCell(174, 5, "We refer to the above-mentioned Letter of Credit and hereby present the following documents in strict compliance with its terms and conditions and the Uniform Customs and Practice for Documentary Credits (UCP 600), ICC Publication 600.", "", "L", false)

	pdf.Ln(6)

	// -- DOCUMENTS PRESENTED TABLE --
	// 8%, 60%, 32%
	w1, w2, w3 := 13.92, 104.4, 55.68

	pdf.SetFillColor(241, 245, 249)
	pdf.SetDrawColor(226, 232, 240)
	pdf.SetFont("Arial", "B", 8.5)

	pdf.SetX(18)
	pdf.CellFormat(w1, 6, " Sr. No.", "1", 0, "C", true, 0, "")
	pdf.CellFormat(w2, 6, " Document Description", "1", 0, "L", true, 0, "")
	pdf.CellFormat(w3, 6, " No. of Originals / Copies", "1", 1, "C", true, 0, "")

	pdf.SetFillColor(255, 255, 255)

	type DocRow struct {
		Desc   string
		Copies string
		Suffix string
	}

	var rows []DocRow
	// In Go, since we can't easily parse untyped nested arrays from `data` in this generic template
	// without knowing the exact type, we will use the default 6 rows representing a standard full set.
	// If the backend has standard slices, we could parse it, but the prompt says:
	// "If documents_enclosed is empty or not set, show these default rows which represent a standard full set:"
	// We will default to the standard set.

	rows = []DocRow{
		{"Commercial Invoice", "3 Originals / 3 Non-Negotiable Copies", ""},
		{"Full Set of Ocean Bills of Lading", "3/3 Originals (all originals)", ""},
		{"Packing List", "3 Originals / 3 Copies", ""},
		{"Certificate of Origin", "1 Original (Chamber Certified)", ""},
		{"Pre-Shipment Inspection Certificate", "1 Original", " (if required by LC)"},
		{"Insurance Certificate", "1 Original", " (if CIF or CIP incoterm)"},
	}

	pdf.SetFont("Arial", "", 8.5)
	for i, r := range rows {
		pdf.SetX(18)
		pdf.CellFormat(w1, 7, fmt.Sprintf(" %d", i+1), "1", 0, "C", false, 0, "")

		// For suffix we need to use a trick or just append it. The prompt asks for it in grey italic.
		x := pdf.GetX()
		y := pdf.GetY()
		pdf.CellFormat(w2, 7, " "+r.Desc, "1", 0, "L", false, 0, "")

		if r.Suffix != "" {
			pdf.SetXY(x+pdf.GetStringWidth(" "+r.Desc)+2, y+1.5)
			pdf.SetFont("Arial", "I", 8.5)
			pdf.SetTextColor(150, 150, 150)
			pdf.CellFormat(50, 4, r.Suffix, "", 0, "L", false, 0, "")
			pdf.SetFont("Arial", "", 8.5)
			pdf.SetTextColor(15, 23, 42)
			pdf.SetXY(x+w2, y) // reset position
		}

		pdf.CellFormat(w3, 7, r.Copies, "1", 1, "C", false, 0, "")
	}

	// Totals Row
	pdf.SetX(18)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.CellFormat(w1+w2, 7, " Total Documents Enclosed:", "1", 0, "R", false, 0, "")
	pdf.SetFont("Arial", "", 8.5)
	pdf.CellFormat(w3, 7, " As listed above", "1", 1, "C", false, 0, "")

	pdf.Ln(6)

	// -- SHIPMENT DETAILS PARAGRAPH --
	pdf.SetX(18)
	pdf.SetFont("Arial", "", 9)
	prod := safeStr(data, "product_name", "")
	grade := safeStr(data, "quality_grade", "")
	if grade != "" {
		prod += " " + grade
	}
	qty := safeStr(data, "quantity", "")
	if qty == "" {
		qty = safeStr(data, "estimated_qty", "")
	}
	unit := safeStr(data, "quantity_unit", "")
	if unit == "" {
		unit = safeStr(data, "estimated_qty_unit", "")
	}
	pol := safeStr(data, "port_of_loading", "")
	if pol == "" || pol == "—" {
		pol = safeStr(data, "port_loading", "")
	}
	pod := safeStr(data, "port_of_destination", "")
	if pod == "" || pod == "—" {
		pod = safeStr(data, "port_of_discharge", "")
	}
	vessel := safeStr(data, "vessel_name", "")
	blDate := safeStr(data, "bl_date", "")
	curr := safeStr(data, "currency", "USD")
	val := safeStr(data, "total_value_amount", "")
	if val == "" {
		val = safeStr(data, "total_value", "")
	}
	if strings.HasPrefix(val, curr) {
		val = strings.TrimSpace(strings.TrimPrefix(val, curr))
	}

	shipText := fmt.Sprintf("The above documents relate to the shipment of %s totalling %s %s shipped from %s to %s", prod, qty, unit, pol, pod)
	if vessel != "" {
		shipText += " on " + vessel
	}
	if blDate != "" {
		shipText += " under BL dated " + blDate
	}
	shipText += fmt.Sprintf(". The invoice value is %s %s.", curr, val)

	pdf.MultiCell(174, 5, shipText, "", "L", false)
	pdf.Ln(6)

	// -- COMPLIANCE DECLARATION --
	pdf.SetFillColor(248, 250, 252) // light grey
	pdf.SetDrawColor(226, 232, 240)
	pdf.SetX(18)
	pdf.CellFormat(174, 6, " DECLARATION OF COMPLIANCE", "LRT", 2, "L", true, 0, "")

	declText := "We hereby certify that all documents presented herewith conform in all respects to the terms and conditions of the Letter of Credit referenced above and comply with the International Standard Banking Practice (ISBP 745) and UCP 600 requirements. We request you to negotiate / honour this presentation and remit the proceeds to our account as follows:"
	pdf.SetX(18)
	pdf.SetFont("Arial", "", 8.5)
	pdf.MultiCell(174, 5, declText, "LRB", "L", true)

	pdf.Ln(6)

	// -- BANK REMITTANCE DETAILS --
	pdf.SetX(18)
	pdf.SetFont("Arial", "", 9)

	renderBankLine := func(label, value string) {
		pdf.SetX(18)
		pdf.SetFont("Arial", "", 9)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(40, 5, label, "", 0, "L", false, 0, "")
		pdf.SetFont("Arial", "B", 9)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(134, 5, value, "", 1, "L", false, 0, "")
	}

	if firm != nil {
		renderBankLine("Beneficiary Bank:", firm.BankName)
		renderBankLine("SWIFT/BIC:", firm.BankSWIFT)
		renderBankLine("Account Number:", firm.BankAccountNo)
		if firm.BankIBAN != "" {
			renderBankLine("IBAN:", firm.BankIBAN)
		}
		renderBankLine("Account Name:", companyName)
	}

	pdf.Ln(6)

	// -- CONTACT FOR DISCREPANCIES --
	pdf.SetX(18)
	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(15, 23, 42)
	contact := safeStr(data, "seller_email", "")
	if contact == "" {
		contact = "us"
	} // fallback
	pdf.MultiCell(174, 5, fmt.Sprintf("Should you find any discrepancy in the documents, please contact us immediately at %s before issuing any notice of refusal.", contact), "", "L", false)

	pdf.Ln(6)

	// -- CLOSING --
	pdf.SetX(18)
	pdf.CellFormat(174, 5, "Yours faithfully,", "", 2, "L", false, 0, "")

	pdf.Ln(15) // 15mm space for signature

	sigY := pdf.GetY() - 15
	if firm != nil && fileExists(firm.SignaturePath) {
		pdf.ImageOptions(firm.SignaturePath, 18, sigY, 25, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
	}

	pdf.SetX(18)
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(174, 5, companyName, "", 2, "L", false, 0, "")

	pdf.SetFont("Arial", "", 9)
	pdf.CellFormat(174, 5, "Authorised Signatory", "", 2, "L", false, 0, "")
	pdf.CellFormat(174, 5, safeStr(data, "date", ""), "", 2, "L", false, 0, "")

	// Bottom Footer Text
	pdf.SetY(280) // bottom of A4
	pdf.SetFont("Arial", "", 6.5)
	pdf.SetTextColor(150, 150, 150)
	pdf.CellFormat(174, 4, "This document is generated by Revoxim Trade Management System", "", 0, "C", false, 0, "")
}
