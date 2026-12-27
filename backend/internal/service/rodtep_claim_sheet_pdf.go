package service

import (
	"fmt"
	"strings"

	"exim-backend/internal/models"

	"github.com/go-pdf/fpdf"
)

func renderRodtepClaimSheetPDF(pdf *RevoximPdf, data map[string]interface{}, firm *models.FirmProfile) {
	// Setup document font and margins for A4 (210 x 297 mm)
	pdf.SetFont("Arial", "", 8)
	pdf.SetMargins(14, 10, 14)

	// -- TOP TRICOLOR RIBBON (Indian National Tricolor) --
	// Saffron (255, 153, 51) | White / Slate (203, 213, 225) | Green (19, 136, 8)
	pdf.SetFillColor(255, 153, 51)
	pdf.Rect(14, 10, 60.6, 2.5, "F")
	pdf.SetFillColor(203, 213, 225)
	pdf.Rect(74.6, 10, 60.6, 2.5, "F")
	pdf.SetFillColor(19, 136, 8)
	pdf.Rect(135.2, 10, 60.8, 2.5, "F")

	pdf.SetY(14)

	// Resolve basic entity data
	compName := safeStr(data, "exporter_name", "")
	compAddr := safeStr(data, "exporter_address", "")
	compPhone := safeStr(data, "firm_phone", "")
	compEmail := safeStr(data, "firm_email", "")
	iec := safeStr(data, "iec_code", "")
	gstin := safeStr(data, "gstin", "")
	pan := safeStr(data, "exporter_pan", "")
	adCode := safeStr(data, "ad_code", "")

	if firm != nil {
		if compName == "" {
			compName = firm.CompanyName
		}
		if compAddr == "" {
			compAddr = firm.CompanyAddress
		}
		if compPhone == "" {
			compPhone = firm.Phone
		}
		if compEmail == "" {
			compEmail = firm.Email
		}
		if iec == "" {
			iec = firm.IECCode
		}
		if gstin == "" {
			gstin = firm.GSTIN
		}
		if pan == "" {
			pan = firm.TaxId2
			if pan == "" {
				pan = firm.TaxId1
			}
			if (pan == "" || pan == "—") && len(firm.GSTIN) == 15 {
				pan = firm.GSTIN[2:12]
			}
		}
		if adCode == "" {
			adCode = firm.ADCode
		}
	}
	if pan == "" {
		pan = "—"
	}

	// -- HEADER BLOCK: Exporter (Left) vs Title & Reference (Right) --
	headerStartY := pdf.GetY()

	// Left: Company Profile
	pdf.SetXY(14, headerStartY)
	pdf.SetFont("Arial", "B", 10.5)
	pdf.SetTextColor(15, 23, 42) // slate-900
	pdf.CellFormat(95, 4.5, compName, "", 2, "L", false, 0, "")

	pdf.SetFont("Arial", "", 6.8)
	pdf.SetTextColor(71, 85, 105) // slate-600
	pdf.MultiCell(95, 3.2, compAddr, "", "L", false)

	contactLine := ""
	if compPhone != "" {
		contactLine += "Tel: " + compPhone
	}
	if compEmail != "" {
		if contactLine != "" {
			contactLine += "  |  "
		}
		contactLine += "Email: " + compEmail
	}
	if contactLine != "" {
		pdf.SetFont("Arial", "I", 6.5)
		pdf.CellFormat(95, 3.5, contactLine, "", 2, "L", false, 0, "")
	}

	// Right: Document Title & Metadata
	pdf.SetXY(112, headerStartY)
	pdf.SetFont("Arial", "B", 10)
	pdf.SetTextColor(30, 58, 138) // blue-900
	pdf.CellFormat(84, 4.5, "RODTEP BENEFIT CLAIM & COMPUTATION SHEET", "", 2, "R", false, 0, "")

	pdf.SetFont("Arial", "B", 6.8)
	pdf.SetTextColor(2, 132, 199) // sky-600
	pdf.CellFormat(84, 3.5, "Statement of Export & Rebate Ledger Declaration \x95 Chapter 4 of FTP 2023", "", 2, "R", false, 0, "")

	pdf.SetFont("Arial", "I", 6.2)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(84, 3.2, "Customs Notification No. 76/2021-Customs (N.T.) \x95 DGFT Notice 19/2021-2026", "", 2, "R", false, 0, "")

	// Meta Box on Right
	metaY := pdf.GetY() + 1
	pdf.SetXY(112, metaY)
	pdf.SetFillColor(248, 250, 252)
	pdf.SetDrawColor(203, 213, 225)
	pdf.SetLineWidth(0.2)
	pdf.Rect(112, metaY, 84, 15, "DF")

	docNo := safeStr(data, "doc_number", "PENDING")
	docDate := safeStr(data, "date", "—")
	pol := safeStr(data, "port_of_loading", "INNSA1 (Nhava Sheva)")

	pdf.SetXY(114, metaY+1.5)
	pdf.SetFont("Arial", "B", 6.5)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(22, 3.2, "Filing Reference:", "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 6.8)
	pdf.SetTextColor(30, 58, 138)
	pdf.CellFormat(60, 3.2, docNo, "", 1, "L", false, 0, "")

	pdf.SetX(114)
	pdf.SetFont("Arial", "B", 6.5)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(22, 3.2, "Claim Date:", "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "", 6.8)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(22, 3.2, docDate, "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 6.5)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(16, 3.2, "Port (POL):", "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "", 6.8)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(22, 3.2, pol, "", 1, "L", false, 0, "")

	pdf.SetX(114)
	pdf.SetFont("Arial", "B", 6.5)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(22, 3.2, "EDI Scheme:", "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 6.5)
	pdf.SetTextColor(21, 128, 61)
	pdf.CellFormat(26, 3.2, "INFO: RODEPY", "", 0, "L", false, 0, "")
	pdf.SetTextColor(2, 132, 199)
	pdf.CellFormat(34, 3.2, "STATEMENT: RD001", "", 1, "L", false, 0, "")

	pdf.SetY(metaY + 18)

	// -- STATUTORY CUSTOMS ADVISORY BOX --
	pdf.SetFillColor(255, 251, 235) // amber-50
	pdf.SetDrawColor(245, 158, 11)  // amber-500
	pdf.SetLineWidth(0.25)
	pdf.Rect(14, pdf.GetY(), 182, 9, "DF")

	pdf.SetXY(16, pdf.GetY()+1.2)
	pdf.SetFont("Arial", "B", 6.4)
	pdf.SetTextColor(180, 83, 9) // dark amber
	pdf.Write(3.2, "STATUTORY CUSTOMS & DGFT NOTICE: ")
	pdf.SetFont("Arial", "", 6.2)
	pdf.SetTextColor(146, 64, 14)
	pdf.Write(3.2, "This statement is prepared pursuant to Appendix 4R of FTP for electronic duty credit ledger disbursement under RoDTEP Scheme. Remission entitlement is verified against Let Export Order (LEO) and credited directly to the exporter's ICEGATE electronic duty ledger.")

	pdf.Ln(6)
	pdf.SetLineWidth(0.2) // reset

	// Table Helpers
	renderSectionHeader := func(title, tag string) {
		pdf.SetFillColor(30, 41, 59) // slate-800
		pdf.SetFont("Arial", "B", 7)
		pdf.SetTextColor(255, 255, 255)
		pdf.CellFormat(140, 5, " "+title, "1", 0, "L", true, 0, "")
		pdf.SetFont("Arial", "B", 6)
		pdf.SetTextColor(148, 163, 184)
		pdf.CellFormat(42, 5, tag+" ", "1", 1, "R", true, 0, "")
	}

	renderRowQuad := func(l1, v1, l2, v2 string, isHighlight bool) {
		w1, w2, w3, w4 := 32.0, 59.0, 32.0, 59.0
		pdf.SetFillColor(248, 250, 252)
		pdf.SetDrawColor(203, 213, 225)

		// Col 1
		pdf.SetFont("Arial", "B", 6.5)
		pdf.SetTextColor(71, 85, 105)
		pdf.CellFormat(w1, 4.8, " "+l1, "1", 0, "L", true, 0, "")

		// Col 2
		if isHighlight {
			pdf.SetFont("Arial", "B", 7.2)
			pdf.SetTextColor(30, 58, 138)
		} else {
			pdf.SetFont("Arial", "", 6.8)
			pdf.SetTextColor(15, 23, 42)
		}
		pdf.CellFormat(w2, 4.8, " "+v1, "1", 0, "L", false, 0, "")

		// Col 3
		pdf.SetFont("Arial", "B", 6.5)
		pdf.SetTextColor(71, 85, 105)
		pdf.CellFormat(w3, 4.8, " "+l2, "1", 0, "L", true, 0, "")

		// Col 4
		if isHighlight {
			pdf.SetFont("Arial", "B", 7.2)
			pdf.SetTextColor(30, 58, 138)
		} else {
			pdf.SetFont("Arial", "", 6.8)
			pdf.SetTextColor(15, 23, 42)
		}
		pdf.CellFormat(w4, 4.8, " "+v2, "1", 1, "L", false, 0, "")
	}

	renderFullSpanRow := func(l, v string, isBold bool) {
		w1, w2 := 32.0, 150.0
		pdf.SetFillColor(248, 250, 252)
		pdf.SetDrawColor(203, 213, 225)
		pdf.SetFont("Arial", "B", 6.5)
		pdf.SetTextColor(71, 85, 105)
		pdf.CellFormat(w1, 4.8, " "+l, "1", 0, "L", true, 0, "")

		if isBold {
			pdf.SetFont("Arial", "B", 7)
			pdf.SetTextColor(15, 23, 42)
		} else {
			pdf.SetFont("Arial", "", 6.8)
			pdf.SetTextColor(15, 23, 42)
		}
		pdf.CellFormat(w2, 4.8, " "+v, "1", 1, "L", false, 0, "")
	}

	// -- SECTION 1: EXPORTER PARTICULARS --
	pdf.Ln(2)
	renderSectionHeader("1. EXPORTER & STATUTORY REGISTRATION PARTICULARS", "Customs Header Profile")
	renderRowQuad("IEC Number", iec, "Exporter PAN", pan, true)
	renderRowQuad("GSTIN (15-Digit)", gstin, "ICEGATE AD Code", adCode, false)
	renderFullSpanRow("Exporter Legal Name", compName+" (Registered Exporter \x95 Origin Jurisdiction: India)", true)
	renderFullSpanRow("Registered Office", compAddr, false)

	// Bank info
	bankName := safeStr(data, "bank_name", "")
	accNo := safeStr(data, "bank_account_no", "")
	ifsc := safeStr(data, "ifsc_code", "")
	if firm != nil {
		if bankName == "" {
			bankName = firm.BankName
		}
		if accNo == "" {
			accNo = firm.BankAccountNo
		}
		if ifsc == "" {
			ifsc = firm.BankSWIFT
			if ifsc == "" {
				ifsc = firm.ADCode
			}
		}
	}
	bankDetailsStr := fmt.Sprintf("%s \x95 A/C: %s \x95 IFSC/AD: %s", bankName, accNo, ifsc)
	renderFullSpanRow("RoDTEP Credit Bank", bankDetailsStr, false)

	// -- SECTION 2: EXPORT SHIPMENT & CUSTOMS VALUATION --
	pdf.Ln(2)
	renderSectionHeader("2. EXPORT SHIPMENT & CUSTOMS VALUATION PARTICULARS", "Customs FOB Assessment")

	sbNo := safeStr(data, "shipping_bill_number", "To be updated post-filing")
	sbDate := safeStr(data, "shipping_bill_date", "—")
	leoDate := safeStr(data, "let_export_order_date", "Pending LEO Issuance")
	destCountry := safeStr(data, "destination_country", "")
	if destCountry == "" || destCountry == "—" {
		destCountry = safeStr(data, "buyer_country", "—")
	}
	pod := safeStr(data, "port_of_discharge", "")
	if pod == "" || pod == "—" {
		pod = safeStr(data, "port_of_destination", "—")
	}
	incoterm := safeStr(data, "incoterm", "FOB")
	invVal := safeStr(data, "invoice_value", safeStr(data, "fob_value", "—"))

	renderRowQuad("Shipping Bill No.", sbNo, "Shipping Bill Date", sbDate, true)
	renderRowQuad("Let Export Order (LEO)", leoDate, "Port of Loading (POL)", pol, false)
	renderRowQuad("Destination Country", destCountry, "Port of Discharge (POD)", pod, false)
	renderRowQuad("Total Invoice Value", invVal, "Contract Incoterm", incoterm, false)

	deductionsStr := "Nil (Contract evaluated on pure FOB basis)"
	if hasDeduct, _ := data["has_deductions"].(bool); hasDeduct {
		fr := safeStr(data, "freight_deducted", "")
		ins := safeStr(data, "insurance_deducted", "")
		deductionsStr = fmt.Sprintf("Freight: %s \x95 Insurance: %s (Deducted to derive statutory FOB)", fr, ins)
	}
	renderFullSpanRow("Statutory Deductions", deductionsStr, false)

	fobFC := safeStr(data, "fob_value", "—")
	fxLabel := safeStr(data, "fx_rate_label", "1 USD = 84.15 INR")
	fobINR := safeStr(data, "fob_value_inr", "—")

	renderRowQuad("Assessed FOB (FC)", fobFC, "Customs FX Rate", fxLabel, false)

	// Highlight INR FOB
	pdf.SetFillColor(240, 253, 244) // green-50
	pdf.SetDrawColor(203, 213, 225)
	pdf.SetFont("Arial", "B", 6.8)
	pdf.SetTextColor(22, 101, 52)
	pdf.CellFormat(32, 5, " Assessed FOB (INR)", "1", 0, "L", true, 0, "")
	pdf.SetFont("Arial", "B", 7.5)
	pdf.SetTextColor(21, 128, 61)
	pdf.CellFormat(150, 5, " "+fobINR, "1", 1, "L", true, 0, "")

	// -- SECTION 3: TARIFF ITEMIZATION & BENEFIT SCHEDULE --
	pdf.Ln(2)
	renderSectionHeader("3. TARIFF ITEMIZATION & RODTEP BENEFIT SCHEDULE", "ITC-HS Notification 76/2021-Customs")

	// Table Header
	pdf.SetFillColor(15, 23, 42) // slate-900
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Arial", "B", 6.3)
	pdf.CellFormat(10, 5, "Item", "1", 0, "C", true, 0, "")
	pdf.CellFormat(24, 5, "ITC-HS Code", "1", 0, "L", true, 0, "")
	pdf.CellFormat(50, 5, "Description of Export Goods", "1", 0, "L", true, 0, "")
	pdf.CellFormat(22, 5, "Export Qty", "1", 0, "R", true, 0, "")
	pdf.CellFormat(28, 5, "Assessed FOB (INR)", "1", 0, "R", true, 0, "")
	pdf.CellFormat(18, 5, "RoDTEP Rate", "1", 0, "C", true, 0, "")
	pdf.CellFormat(30, 5, "Eligible Benefit (INR)", "1", 1, "R", true, 0, "")

	// Table Row
	hsCode := safeStr(data, "hs_code", "—")
	prodName := safeStr(data, "product_name", "Export Merchandise")
	qtyStr := safeStr(data, "quantity_str", "")
	if qtyStr == "" || qtyStr == "—" {
		qtyStr = safeStr(data, "quantity", safeStr(data, "net_weight", "—"))
	}
	rateStr := safeStr(data, "rodtep_rate", "0.00%")
	claimINR := safeStr(data, "claimable_amount_inr", "₹ 0.00 INR")
	claimFC := safeStr(data, "claimable_amount", "")

	pdf.SetFillColor(255, 255, 255)
	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "B", 6.8)
	pdf.CellFormat(10, 6, "1", "1", 0, "C", false, 0, "")

	pdf.SetFont("Arial", "B", 6.8)
	pdf.CellFormat(24, 6, " "+hsCode, "1", 0, "L", false, 0, "")

	pdf.SetFont("Arial", "", 6.6)
	pdf.CellFormat(50, 6, " "+prodName, "1", 0, "L", false, 0, "")

	pdf.SetFont("Arial", "", 6.6)
	pdf.CellFormat(22, 6, qtyStr+" ", "1", 0, "R", false, 0, "")

	pdf.SetFont("Arial", "B", 6.6)
	pdf.CellFormat(28, 6, fobINR+" ", "1", 0, "R", false, 0, "")

	pdf.SetFont("Arial", "B", 6.8)
	pdf.SetTextColor(2, 132, 199)
	pdf.CellFormat(18, 6, rateStr, "1", 0, "C", false, 0, "")

	pdf.SetFont("Arial", "B", 7.5)
	pdf.SetTextColor(21, 128, 61)
	pdf.CellFormat(30, 6, claimINR+" ", "1", 1, "R", false, 0, "")

	// Table Total Row
	pdf.SetFillColor(240, 253, 244)
	pdf.SetDrawColor(22, 163, 74)
	pdf.SetFont("Arial", "B", 6.5)
	pdf.SetTextColor(30, 58, 138)
	pdf.CellFormat(134, 5.5, " TOTAL ELIGIBLE RoDTEP REMISSION CREDIT (ICEGATE LEDGER ENTITLEMENT)", "1", 0, "L", true, 0, "")

	pdf.SetFont("Arial", "B", 8)
	pdf.SetTextColor(21, 128, 61)
	totalDisplay := claimINR
	if claimFC != "" {
		totalDisplay = fmt.Sprintf("%s (%s eq.)", claimINR, claimFC)
	}
	pdf.CellFormat(48, 5.5, totalDisplay+" ", "1", 1, "R", true, 0, "")

	pdf.SetDrawColor(203, 213, 225) // reset draw color

	// -- SECTION 4: MANDATORY STATUTORY DECLARATIONS (RD001) --
	pdf.Ln(2)
	renderSectionHeader("4. MANDATORY STATUTORY DECLARATIONS & UNDERTAKING", "Statement Code RD001 Compliance")

	pdf.SetFillColor(248, 250, 252)
	pdf.SetDrawColor(203, 213, 225)
	pdf.SetFont("Arial", "", 5.8)
	pdf.SetTextColor(51, 65, 85)

	declText := "1. I/We undertake to abide by the provisions and conditions of the Remission of Duties and Taxes on Exported Products (RoDTEP) Scheme notified by DGFT and CBIC Customs Notification No. 76/2021-Customs (N.T.).\n" +
		"2. I/We declare that the values, description, quantities, and 8-digit ITC-HS Code mentioned in this claim statement strictly conform to the actual export consignment covered under the declared Shipping Bill.\n" +
		"3. I/We affirm under Statement Code RD001 that no duties, taxes, or levies remitted under this scheme have been claimed or will be claimed as an exemption, refund, or rebate under any other concurrent statutory scheme prohibited under FTP guidelines.\n" +
		"4. I/We undertake to preserve and produce all original commercial invoices, shipping bills, and bank realization documents (e-BRC/FIRC) for a minimum of 5 years, and agree to refund any excess or ineligible credit along with statutory interest upon demand."

	pdf.MultiCell(182, 3, declText, "1", "L", true)

	// -- SECTION 5: SIGNATURE & VERIFICATION CARDS --
	pdf.Ln(2)
	sigCardY := pdf.GetY()
	cardW := 89.0
	cardH := 20.0

	// Card 1: Exporter Profile
	pdf.SetFillColor(255, 255, 255)
	pdf.SetDrawColor(203, 213, 225)
	pdf.Rect(14, sigCardY, cardW, cardH, "DF")

	pdf.SetXY(16, sigCardY+1.5)
	pdf.SetFont("Arial", "B", 6.2)
	pdf.SetTextColor(30, 58, 138)
	pdf.CellFormat(cardW-4, 3, "EXPORTER VERIFICATION & FILING DETAILS", "", 1, "L", false, 0, "")

	pdf.SetX(16)
	pdf.SetFont("Arial", "", 6)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(cardW-4, 2.8, "Exporter: "+compName, "", 1, "L", false, 0, "")

	pdf.SetX(16)
	pdf.CellFormat(cardW-4, 2.8, fmt.Sprintf("IEC: %s   \x95   PAN: %s", iec, pan), "", 1, "L", false, 0, "")

	pdf.SetX(16)
	pdf.CellFormat(cardW-4, 2.8, fmt.Sprintf("Date: %s   \x95   Place: Origin Jurisdiction, India", docDate), "", 1, "L", false, 0, "")

	pdf.SetX(16)
	pdf.SetFont("Arial", "B", 6)
	pdf.SetTextColor(21, 128, 61)
	pdf.CellFormat(cardW-4, 3, "Verified for Electronic RoDTEP e-Scrip Generation", "", 1, "L", false, 0, "")

	// Card 2: Authorized Signatory
	pdf.Rect(107, sigCardY, cardW, cardH, "DF")

	pdf.SetXY(109, sigCardY+1.5)
	pdf.SetFont("Arial", "B", 6.2)
	pdf.SetTextColor(30, 58, 138)
	pdf.CellFormat(cardW-4, 3, "FOR "+strings.ToUpper(compName), "", 1, "L", false, 0, "")

	// Render Signature and Stamp if available
	sigDrawn := false
	if firm != nil {
		stampX := 110.0
		sigX := 130.0
		if fileExists(firm.CompanyStampPath) {
			pdf.ImageOptions(firm.CompanyStampPath, stampX, sigCardY+4.5, 12, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
			sigDrawn = true
		}
		if fileExists(firm.SignaturePath) {
			pdf.ImageOptions(firm.SignaturePath, sigX, sigCardY+5, 18, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
			sigDrawn = true
		}
	}
	if !sigDrawn {
		pdf.SetXY(110, sigCardY+7)
		pdf.SetFont("Arial", "I", 5.8)
		pdf.SetTextColor(148, 163, 184)
		pdf.CellFormat(40, 4, "[Digital Signature & Seal]", "", 0, "L", false, 0, "")
	}

	pdf.SetXY(150, sigCardY+5)
	pdf.SetFont("Arial", "B", 6.8)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(44, 3.5, "Authorized Signatory", "", 2, "R", false, 0, "")
	pdf.SetFont("Arial", "", 5.8)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(44, 3, "Designated Officer / Attorney-in-Fact", "", 2, "R", false, 0, "")
	pdf.SetFont("Arial", "B", 5.8)
	pdf.SetTextColor(30, 58, 138)
	pdf.CellFormat(44, 3, "IEC: "+iec, "", 2, "R", false, 0, "")
}
