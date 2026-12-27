package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"exim-backend/internal/models"

	"github.com/go-pdf/fpdf"
)

type RevoximPdf struct {
	*fpdf.Fpdf
	Status string
}

func (a *RevoximPdf) CellFormat(w, h float64, txtStr, borderStr string, ln int, alignStr string, fill bool, link int, linkStr string) {
	if a.Status == "draft" && txtStr == "—" {
		r, g, b := a.GetFillColor()
		a.SetFillColor(230, 230, 230)
		a.Fpdf.CellFormat(w, h, txtStr, borderStr, ln, alignStr, true, link, linkStr)
		a.SetFillColor(int(r), int(g), int(b))
	} else {
		a.Fpdf.CellFormat(w, h, txtStr, borderStr, ln, alignStr, fill, link, linkStr)
	}
}

func (a *RevoximPdf) MultiCell(w, h float64, txtStr, borderStr, alignStr string, fill bool) {
	if a.Status == "draft" && txtStr == "—" {
		r, g, b := a.GetFillColor()
		a.SetFillColor(230, 230, 230)
		a.Fpdf.MultiCell(w, h, txtStr, borderStr, alignStr, true)
		a.SetFillColor(int(r), int(g), int(b))
	} else {
		a.Fpdf.MultiCell(w, h, txtStr, borderStr, alignStr, fill)
	}
}

// RenderDocumentPDF builds an A4 PDF from a GeneratedDocument record and FirmProfile.
func RenderDocumentPDF(doc *models.GeneratedDocument, _ *models.FirmProfile) ([]byte, error) {
	if doc.DeletedAt.Valid {
		return nil, fmt.Errorf("Cannot render a deleted document.")
	}

	var data map[string]interface{}
	if err := json.Unmarshal([]byte(doc.SnapshotData), &data); err != nil {
		return nil, fmt.Errorf("failed to parse snapshot_data JSON: %w", err)
	}

	// Reconstruct firm profile from immutable snapshot data
	firm := &models.FirmProfile{
		CompanyName:      safeStr(data, "firm_company_name", ""),
		CompanyAddress:   safeStr(data, "firm_company_address", ""),
		BankName:         safeStr(data, "firm_bank_name", ""),
		BankBranch:       safeStr(data, "firm_bank_branch", ""),
		BankAccountNo:    safeStr(data, "firm_bank_account_no", ""),
		BankSWIFT:        safeStr(data, "firm_bank_swift", ""),
		IECCode:          safeStr(data, "firm_iec_code", ""),
		TaxId1:           safeStr(data, "firm_tax_id_1", ""),
		TaxId2:           safeStr(data, "firm_tax_id_2", ""),
		FirmCountry:      safeStr(data, "firm_country", ""),
		CompanyLogoPath:  safeStr(data, "firm_logo_path", ""),
		CompanyStampPath: safeStr(data, "firm_stamp_path", ""),
		SignaturePath:    safeStr(data, "firm_signature_path", ""),
	}

	docTitle := safeStr(data, "doc_type_display", docTypeTitle(doc.DocType))

	rawPdf := fpdf.New("P", "mm", "A4", "")
	pdf := &RevoximPdf{Fpdf: rawPdf, Status: doc.Status}
	pdf.SetAutoPageBreak(true, 25)

	// Universal Footer (runs on every page break)
	setupUniversalFooter(pdf, doc.DocNumber, firm)

	pdf.AddPage()
	if doc.DocType == "CommercialInvoice" || doc.DocType == "PackingList" || doc.DocType == "CertificateOfOrigin" || doc.DocType == "BillOfExchange" || doc.DocType == "BankCoverLetter" || doc.DocType == "NonDgDeclaration" || doc.DocType == "DangerousGoodsDeclaration" || doc.DocType == "ShippingBillDataSheet" || doc.DocType == "RodtepClaimSheet" || doc.DocType == "LcComplianceReport" {
		pdf.SetMargins(18, 15, 18)
	} else {
		pdf.SetMargins(20, 15, 20)
		// Universal Header & Separator
		renderUniversalHeader(pdf, docTitle, doc.DocNumber, safeStr(data, "date", "—"), firm)
	}

	// Routing specific documents
	switch doc.DocType {
	case "CommercialInvoice":
		renderCommercialInvoicePDF(pdf, data, firm)
	case "CertificateOfOrigin":
		renderCertificateOfOriginPDF(pdf, data, firm)
	case "BillOfExchange":
		renderBillOfExchangePDF(pdf, data, firm)
	case "NonDgDeclaration":
		renderNonDgDeclarationPDF(pdf, data, firm)
	case "DangerousGoodsDeclaration":
		renderDangerousGoodsDeclarationPDF(pdf, data, firm)
	case "ShippingBillDataSheet":
		renderShippingBillDataSheetPDF(pdf, data, firm)
	case "RodtepClaimSheet":
		renderRodtepClaimSheetPDF(pdf, data, firm)
	case "BankCoverLetter":
		renderBankCoverLetterPDF(pdf, data, firm)
	case "LcComplianceReport":
		renderLcComplianceReportPDF(pdf, data, firm)
	default:
		// Standard flow
		renderUniversalBuyerSeller(pdf, data, firm)
		renderUniversalProductTable(pdf, data, doc.DocType)
		renderTermsBlock(doc.DocType, pdf, data)
		renderBankDetails(doc.DocType, pdf, firm)
		renderPaymentSchedule(pdf, data)
		renderSignatureBlockLastPage(pdf, firm, doc.DocType)
	}

	renderDraftWatermark(pdf, doc.Status)

	if pdf.Err() {
		return nil, fmt.Errorf("fpdf error: %s", pdf.Error())
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("failed to write PDF to buffer: %w", err)
	}

	return buf.Bytes(), nil
}

// ── Universal Layout Components ──────────────────────────────────────────────

func renderUniversalHeader(pdf *RevoximPdf, title, docNo, date string, firm *models.FirmProfile) {
	// 3 Column Layout: Logo/Name | Title | Ref Block

	// Left: Logo or Name
	if firm != nil && fileExists(firm.CompanyLogoPath) {
		pdf.ImageOptions(firm.CompanyLogoPath, 20, 15, 35, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
	} else if firm != nil {
		pdf.SetXY(20, 20)
		pdf.SetFont("Arial", "B", 14)
		pdf.CellFormat(60, 6, firm.CompanyName, "", 0, "L", false, 0, "")
	}

	// Center: Title
	pdf.SetXY(80, 22)
	pdf.SetFont("Arial", "B", 18)
	pdf.CellFormat(50, 8, title, "", 0, "C", false, 0, "")

	// Right: Reference Block
	pdf.SetXY(140, 15)
	pdf.SetFont("Arial", "B", 8)
	pdf.SetFillColor(245, 245, 242)
	pdf.CellFormat(50, 6, "Doc No: "+docNo, "1", 2, "L", true, 0, "")
	pdf.CellFormat(50, 6, "Date: "+date, "1", 2, "L", true, 0, "")
	pdf.CellFormat(50, 6, fmt.Sprintf("Page: %d", pdf.PageNo()), "1", 0, "L", true, 0, "")

	// Separator
	pdf.SetDrawColor(150, 150, 150)
	pdf.Line(20, 40, 190, 40)
	pdf.SetY(45)
}

func renderUniversalBuyerSeller(pdf *RevoximPdf, data map[string]interface{}, firm *models.FirmProfile) {
	colW := float64(85)

	// Headers
	pdf.SetFillColor(230, 241, 251)
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(colW, 7, "EXPORTER / SELLER", "1", 0, "L", true, 0, "")
	pdf.CellFormat(colW, 7, "IMPORTER / BUYER", "1", 1, "L", true, 0, "")

	// Content Setup
	sellerName := safeStr(data, "seller_name", "")
	if sellerName == "" && firm != nil {
		sellerName = firm.CompanyName
	}

	sellerAddr := safeStr(data, "seller_address", "")
	if sellerAddr == "" && firm != nil {
		sellerAddr = firm.CompanyAddress
	}

	buyerName := safeStr(data, "buyer_name", "—")
	buyerAddr := safeStr(data, "buyer_country", "—")

	// Tax IDs
	sellerTax := ""
	if firm != nil {
		if firm.FirmCountry == "IN" {
			sellerTax = "IEC: " + firm.IECCode
		} else {
			vals := getTaxValuesByCountry(firm)
			if len(vals) > 0 {
				sellerTax = "Tax ID: " + vals[0]
			}
		}
	}

	pdf.SetFillColor(255, 255, 255)

	// Row 1: Names
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(colW, 6, sellerName, "LRT", 0, "L", false, 0, "")
	pdf.CellFormat(colW, 6, buyerName, "LRT", 1, "L", false, 0, "")

	// Row 2: Addresses
	pdf.SetFont("Arial", "", 9)
	pdf.CellFormat(colW, 6, sellerAddr, "LR", 0, "L", false, 0, "")
	pdf.CellFormat(colW, 6, buyerAddr, "LR", 1, "L", false, 0, "")

	// Row 3: Tax IDs
	pdf.SetFont("Arial", "I", 8)
	pdf.CellFormat(colW, 6, sellerTax, "LRB", 0, "L", false, 0, "")
	pdf.CellFormat(colW, 6, "", "LRB", 1, "L", false, 0, "")

	pdf.Ln(5)
}

func renderUniversalProductTable(pdf *RevoximPdf, data map[string]interface{}, docType string) {
	// Proportional Widths: Desc (40%), HS (15%), Qty (15%), Price (15%), Total (15%)
	wDesc, wHs, wQty, wPrc, wTot := 68.0, 25.5, 25.5, 25.5, 25.5

	pdf.SetFillColor(230, 241, 251)
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(wDesc, 7, "Description", "1", 0, "L", true, 0, "")
	pdf.CellFormat(wHs, 7, "HS Code", "1", 0, "C", true, 0, "")
	pdf.CellFormat(wQty, 7, "Quantity", "1", 0, "C", true, 0, "")
	unitHeader := safeStr(data, "unit_header", "Unit Price")
	if strings.HasPrefix(unitHeader, "RATE PER ") {
		unitHeader = "Rate per " + unitHeader[9:]
	}
	pdf.CellFormat(wPrc, 7, unitHeader, "1", 0, "C", true, 0, "")
	pdf.CellFormat(wTot, 7, "Total", "1", 1, "C", true, 0, "")

	pdf.SetFillColor(250, 250, 250) // Very light grey shading for row 1
	pdf.SetFont("Arial", "", 9)
	pdf.CellFormat(wDesc, 8, safeStr(data, "product_name", "—"), "1", 0, "L", true, 0, "")
	pdf.CellFormat(wHs, 8, safeStr(data, "hs_code", "—"), "1", 0, "C", true, 0, "")
	pdf.CellFormat(wQty, 8, safeStr(data, "quantity_with_unit", "—"), "1", 0, "C", true, 0, "")
	pdf.CellFormat(wPrc, 8, safeStr(data, "unit_price", "—"), "1", 0, "C", true, 0, "")
	pdf.CellFormat(wTot, 8, safeStr(data, "total_value", "See Invoice"), "1", 1, "C", true, 0, "")

	if docType == "ProformaInvoice" || docType == "CommercialInvoice" {
		pdf.SetFont("Arial", "B", 9)
		pdf.SetFillColor(255, 255, 255)
		pdf.CellFormat(wDesc+wHs+wQty+wPrc, 7, "TOTAL SHIPMENT VALUE", "1", 0, "R", false, 0, "")
		pdf.CellFormat(wTot, 7, safeStr(data, "total_value", "—"), "1", 1, "C", false, 0, "")

		if words := safeStr(data, "total_amount_words", ""); words != "" {
			pdf.SetFont("Arial", "BI", 9)
			pdf.MultiCell(170, 7, words, "", "L", false)
		}
	}
	pdf.Ln(5)
}

func setupUniversalFooter(pdf *RevoximPdf, docNumber string, firm *models.FirmProfile) {
	pdf.SetFooterFunc(func() {
		pdf.SetY(-15)
		pdf.SetDrawColor(180, 180, 180)
		pdf.Line(20, pdf.GetY(), 190, pdf.GetY())
		pdf.Ln(2)

		pdf.SetFont("Arial", "", 8)
		pdf.SetTextColor(150, 150, 150)
		pdf.CellFormat(85, 4, "Doc No: "+docNumber, "", 0, "L", false, 0, "")
		pdf.CellFormat(85, 4, fmt.Sprintf("Page %d", pdf.PageNo()), "", 0, "R", false, 0, "")
		pdf.SetTextColor(0, 0, 0)
	})
}

// ── Specific Document Renderers ──────────────────────────────────────────────

func renderPackingListTable(pdf *RevoximPdf, data map[string]interface{}) {
	pdf.SetFillColor(230, 241, 251)
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(55, 7, "Description", "1", 0, "L", true, 0, "")
	pdf.CellFormat(30, 7, "Packages", "1", 0, "C", true, 0, "")
	pdf.CellFormat(35, 7, "Gross Wt (KG)", "1", 0, "C", true, 0, "")
	pdf.CellFormat(35, 7, "Net Wt (KG)", "1", 0, "C", true, 0, "")
	pdf.CellFormat(15, 7, "Dims", "1", 1, "C", true, 0, "")

	pdf.SetFont("Arial", "", 9)
	pdf.CellFormat(55, 7, safeStr(data, "product_name", "—"), "1", 0, "L", false, 0, "")
	pdf.CellFormat(30, 7, safeStr(data, "number_of_packages", "—"), "1", 0, "C", false, 0, "")
	pdf.CellFormat(35, 7, safeStr(data, "gross_weight_kg", "—"), "1", 0, "C", false, 0, "")
	pdf.CellFormat(35, 7, safeStr(data, "net_weight_kg", "—"), "1", 0, "C", false, 0, "")
	pdf.CellFormat(15, 7, "—", "1", 1, "C", false, 0, "")
	pdf.Ln(5)
}

func renderSalesContractClauses(pdf *RevoximPdf, data map[string]interface{}) {
	clauses := []struct {
		heading string
		key     string
	}{
		{"ARTICLE 1 - GOVERNING LAW", "governing_law"},
		{"ARTICLE 2 - FORCE MAJEURE", "force_majeure_clause"},
		{"ARTICLE 3 - PENALTY CLAUSE", "penalty_clause"},
		{"ARTICLE 4 - ARBITRATION", "arbitration_clause"},
	}

	for _, c := range clauses {
		text := safeStr(data, c.key, "")
		if text == "" {
			continue
		}
		pdf.SetFont("Arial", "B", 9)
		pdf.Cell(170, 5, c.heading+":")
		pdf.Ln(5)
		pdf.SetFont("Arial", "", 8)
		pdf.MultiCell(170, 4, text, "", "L", false)
		pdf.Ln(2)
	}
}

func renderBillOfExchangeText(pdf *RevoximPdf, data map[string]interface{}) {
	pdf.SetFont("Arial", "", 10)
	text := fmt.Sprintf(
		"Pay %s of this FIRST of Exchange (Second of same tenor and date being unpaid), PAY TO THE ORDER OF %s THE SUM OF %s (%s) VALUE RECEIVED.\n\nDrawn on: %s\nB/L Reference: %s",
		safeStr(data, "tenor", "At Sight"),
		safeStr(data, "payable_at_bank", "—"),
		safeStr(data, "amount_figures", "—"),
		safeStr(data, "amount_words", "SAY ... ONLY"),
		safeStr(data, "buyer_name", "—"),
		safeStr(data, "bl_reference", "—"),
	)
	pdf.MultiCell(170, 6, text, "", "L", false)
}

func renderBankCoverLetterText(pdf *RevoximPdf, data map[string]interface{}) {
	pdf.SetFont("Arial", "B", 10)
	pdf.Cell(170, 6, "To: "+safeStr(data, "bank_name", "[Bank Name]"))
	pdf.Ln(7)
	pdf.SetFont("Arial", "", 9)
	pdf.Cell(170, 5, safeStr(data, "bank_address", "[Bank Address]"))
	pdf.Ln(8)

	body := fmt.Sprintf(
		"Dear Sir/Madam,\n\nRe: Letter of Credit No. %s\n\nWe hereby present the following documents for negotiation under the above-referenced Letter of Credit.\n\nShipment: %s\nInvoice Value: %s\n\nDocuments Enclosed:",
		safeStr(data, "lc_number", "—"),
		safeStr(data, "shipment_summary", "—"),
		safeStr(data, "invoice_value", "—"),
	)
	pdf.MultiCell(170, 5, body, "", "L", false)
}

func renderTermsBlock(docType string, pdf *RevoximPdf, data map[string]interface{}) {
	terms := []struct{ label, key string }{
		{"Incoterm:", "incoterm"},
		{"Payment Terms:", "payment_method"},
		{"Port of Loading:", "port_of_loading"},
		{"Port of Destination:", "port_of_destination"},
	}
	for _, t := range terms {
		val := safeStr(data, t.key, "—")
		pdf.SetFont("Arial", "B", 9)
		pdf.Cell(35, 5, t.label)
		pdf.SetFont("Arial", "", 9)
		pdf.Cell(135, 5, val)
		pdf.Ln(5)
	}
}

func renderBankDetails(docType string, pdf *RevoximPdf, firm *models.FirmProfile) {
	if docType != "ProformaInvoice" && docType != "CommercialInvoice" && docType != "BankCoverLetter" || firm == nil {
		return
	}
	pdf.Ln(5)
	pdf.SetFont("Arial", "B", 9)
	pdf.Cell(170, 6, "BANKING DETAILS")
	pdf.Ln(7)

	rows := []struct{ label, value string }{
		{"Bank Name:", firm.BankName},
		{"Branch:", firm.BankBranch},
		{"Account No:", firm.BankAccountNo},
		{"SWIFT/BIC:", firm.BankSWIFT},
	}
	for _, r := range rows {
		if r.value == "" {
			continue
		}
		pdf.SetFont("Arial", "B", 9)
		pdf.Cell(30, 5, r.label)
		pdf.SetFont("Arial", "", 9)
		pdf.Cell(140, 5, r.value)
		pdf.Ln(5)
	}
}

func renderPaymentSchedule(pdf *RevoximPdf, data map[string]interface{}) {
	schedule, ok := data["payment_schedule"].([]interface{})
	if !ok || len(schedule) == 0 {
		return
	}
	pdf.Ln(5)
	pdf.SetFont("Arial", "B", 9)
	pdf.Cell(170, 7, "PAYMENT SCHEDULE")
	pdf.Ln(7)
	pdf.SetFillColor(245, 245, 245)
	pdf.CellFormat(120, 7, "Payment Stage", "1", 0, "L", true, 0, "")
	pdf.CellFormat(50, 7, "Amount", "1", 1, "C", true, 0, "")

	pdf.SetFont("Arial", "", 8)
	for _, item := range schedule {
		it, _ := item.(map[string]interface{})
		pdf.CellFormat(120, 6, safeStr(it, "stage", ""), "1", 0, "L", false, 0, "")
		pdf.CellFormat(50, 6, safeStr(it, "amount", ""), "1", 1, "C", false, 0, "")
	}
}

func renderSignatureBlockLastPage(pdf *RevoximPdf, firm *models.FirmProfile, docType string) {
	y := pdf.GetY()
	if y > 230 {
		pdf.AddPage()
		y = 20
	}

	pdf.SetXY(20, y+10)
	if firm != nil && fileExists(firm.SignaturePath) {
		pdf.ImageOptions(firm.SignaturePath, 20, pdf.GetY(), 40, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
	}
	if firm != nil && fileExists(firm.CompanyStampPath) {
		pdf.ImageOptions(firm.CompanyStampPath, 150, pdf.GetY(), 30, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
	}

	pdf.SetDrawColor(0, 0, 0)
	pdf.Line(20, pdf.GetY()+20, 80, pdf.GetY()+20)
	pdf.SetXY(20, pdf.GetY()+21)
	pdf.SetFont("Arial", "", 9)
	pdf.Cell(60, 4, "Authorised Signatory")

	if firm != nil {
		pdf.SetXY(20, pdf.GetY()+4)
		pdf.Cell(60, 4, firm.CompanyName)
	}
}

func renderDraftWatermark(pdf *RevoximPdf, status string) {
	if status == "final" || status == "finalized" {
		return
	}

	for i := 1; i <= pdf.PageCount(); i++ {
		pdf.SetPage(i)
		pdf.SetAlpha(0.08, "Normal")
		pdf.TransformBegin()
		pdf.TransformRotate(45, 105, 148)
		pdf.SetFont("Arial", "B", 72)
		pdf.SetTextColor(180, 0, 0)
		pdf.Text(40, 180, "DRAFT")
		pdf.TransformEnd()
		pdf.SetAlpha(1.0, "Normal")
	}
	pdf.SetTextColor(0, 0, 0)
}

// ── Helpers ─────────────────────────────────────────────────────────

func safeVal(v string) string {
	if strings.TrimSpace(v) == "" {
		return "—"
	}
	return v
}

func safeStr(data map[string]interface{}, key string, fallback string) string {
	val := fallback
	if v, ok := data[key]; ok {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			val = s
		}
	}
	return safeVal(val)
}

func fileExists(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

func docTypeTitle(docType string) string {
	titles := map[string]string{
		"Quotation":             "QUOTATION",
		"ProformaInvoice":       "PROFORMA INVOICE",
		"SalesContract":         "SALES CONTRACT",
		"PackingList":           "PACKING LIST",
		"ShippingInstructions":  "SHIPPING INSTRUCTIONS",
		"CommercialInvoice":     "COMMERCIAL INVOICE",
		"CertificateOfOrigin":   "CERTIFICATE OF ORIGIN",
		"BillOfExchange":        "BILL OF EXCHANGE",
		"BankCoverLetter":       "BANK COVER LETTER",
		"NonDgDeclaration":          "NON-DANGEROUS GOODS DECLARATION",
		"DangerousGoodsDeclaration": "DANGEROUS GOODS DECLARATION (IMO MDGF)",
		"ShippingBillDataSheet": "SHIPPING BILL DATA SHEET",
		"RodtepClaimSheet":      "RoDTEP CLAIM SHEET",
		"LcComplianceReport":    "LC COMPLIANCE REPORT",
		"WarehouseRelease":      "WAREHOUSE / FACTORY GATE RELEASE NOTE",
		"ShippingAdvice":        "NOTICE OF SHIPMENT (SHIPPING ADVICE)",
		"RexStatement":          "EU REX STATEMENT ON ORIGIN",
	}
	if t, ok := titles[docType]; ok {
		return t
	}
	return strings.ToUpper(docType)
}

// renderLcComplianceReportPDF renders a checklist-based LC Compliance Report.
func renderLcComplianceReportPDF(pdf *RevoximPdf, data map[string]interface{}, firm *models.FirmProfile) {
	pdf.SetMargins(18, 15, 18)

	// Header
	renderUniversalHeader(pdf, "LC COMPLIANCE REPORT", safeStr(data, "doc_number", ""), safeStr(data, "date", ""), firm)

	// Deal Summary block
	pdf.SetFont("Arial", "B", 9)
	pdf.SetFillColor(230, 241, 251)
	pdf.CellFormat(170, 7, "DEAL SUMMARY", "1", 1, "L", true, 0, "")
	pdf.SetFont("Arial", "", 9)

	summaryRows := []struct{ label, key string }{
		{"Seller:", "seller_name"},
		{"Buyer:", "buyer_name"},
		{"Product:", "product_name"},
		{"HS Code:", "hs_code"},
		{"Quantity:", "quantity"},
		{"Unit Price:", "unit_price"},
		{"Incoterm:", "incoterm"},
		{"Payment Method:", "payment_method"},
		{"Port of Loading:", "port_of_loading"},
		{"Port of Destination:", "port_of_destination"},
		{"Quote Validity:", "validity_period"},
		{"Packaging:", "packaging"},
	}
	for _, row := range summaryRows {
		val := safeStr(data, row.key, "—")
		pdf.SetFont("Arial", "B", 8)
		pdf.CellFormat(55, 5.5, row.label, "LR", 0, "L", false, 0, "")
		pdf.SetFont("Arial", "", 8)
		pdf.CellFormat(115, 5.5, val, "R", 1, "L", false, 0, "")
	}
	pdf.CellFormat(170, 0, "", "T", 1, "", false, 0, "")
	pdf.Ln(6)

	// Compliance Checklist
	pdf.SetFont("Arial", "B", 9)
	pdf.SetFillColor(230, 241, 251)
	pdf.CellFormat(170, 7, "DOCUMENT COMPLIANCE CHECKLIST", "1", 1, "L", true, 0, "")
	pdf.Ln(1)

	// Table header
	pdf.SetFont("Arial", "B", 8)
	pdf.SetFillColor(245, 245, 245)
	pdf.CellFormat(8, 6.5, "✓", "1", 0, "C", true, 0, "")
	pdf.CellFormat(90, 6.5, "Compliance Item", "1", 0, "L", true, 0, "")
	pdf.CellFormat(72, 6.5, "Current Value / Note", "1", 1, "L", true, 0, "")

	checklist, _ := data["lc_checklist"].([]interface{})
	for i, raw := range checklist {
		item, _ := raw.(map[string]interface{})
		if item == nil {
			continue
		}
		name, _ := item["item"].(string)
		ok, _ := item["ok"].(bool)
		note, _ := item["note"].(string)

		// Alternate row shading
		if i%2 == 0 {
			pdf.SetFillColor(252, 252, 252)
		} else {
			pdf.SetFillColor(255, 255, 255)
		}

		if ok {
			pdf.SetTextColor(0, 160, 80)
			pdf.SetFont("Arial", "B", 9)
			pdf.CellFormat(8, 6.5, "\u2713", "1", 0, "C", true, 0, "")
		} else {
			pdf.SetTextColor(200, 30, 30)
			pdf.SetFont("Arial", "B", 9)
			pdf.CellFormat(8, 6.5, "\u2717", "1", 0, "C", true, 0, "")
		}
		pdf.SetTextColor(0, 0, 0)
		pdf.SetFont("Arial", "", 8)
		pdf.CellFormat(90, 6.5, name, "1", 0, "L", true, 0, "")
		pdf.CellFormat(72, 6.5, note, "1", 1, "L", true, 0, "")
	}

	pdf.Ln(6)

	// Important note
	pdf.SetFont("Arial", "BI", 8)
	pdf.SetTextColor(80, 80, 80)
	pdf.MultiCell(170, 4.5, "IMPORTANT: This is an automated pre-check based on your deal data. Always cross-reference against the actual Letter of Credit terms received from the buyer's bank. Discrepancies not listed here may still exist. Contact your trade finance officer if in doubt.", "", "L", false)
	pdf.SetTextColor(0, 0, 0)
}

// RenderDealDiaryPDF builds a chronological deal communication record.
func RenderDealDiaryPDF(product *models.LeadProduct, lead *models.Lead, firm *models.FirmProfile) ([]byte, error) {
	rawPdf := fpdf.New("P", "mm", "A4", "")
	pdf := &RevoximPdf{Fpdf: rawPdf, Status: "final"}
	pdf.SetAutoPageBreak(true, 25)
	pdf.SetMargins(20, 15, 20)

	pdf.SetFooterFunc(func() {
		pdf.SetY(-20)
		pdf.SetFont("Arial", "", 7)
		pdf.SetTextColor(120, 120, 120)
		pdf.SetDrawColor(180, 180, 180)
		pdf.Line(20, pdf.GetY(), 190, pdf.GetY())
		pdf.Ln(2)
		today := time.Now().Format("02 Jan 2006")

		taxLabel1 := "Tax ID"
		if firm.FirmCountry == "IN" {
			taxLabel1 = "PAN"
		}

		footerText := fmt.Sprintf("Chronological communication record for the above deal. Generated by Revoxim on %s. Firm: %s — %s: %s.",
			today, firm.CompanyName, taxLabel1, firm.TaxId1)
		pdf.CellFormat(140, 4, footerText, "", 0, "L", false, 0, "")
		pdf.CellFormat(30, 4, fmt.Sprintf("Page %d", pdf.PageNo()), "", 0, "R", false, 0, "")
	})

	pdf.AddPage()

	// Header (Page 1 only - manually triggered here)
	if fileExists(firm.CompanyLogoPath) {
		pdf.Image(firm.CompanyLogoPath, 20, 15, 30, 0, false, "", 0, "")
	}
	pdf.SetXY(20, 50)
	pdf.SetFont("Arial", "B", 16)
	pdf.CellFormat(170, 10, "DEAL ACTIVITY RECORD", "", 1, "C", false, 0, "")
	pdf.Ln(5)

	// Meta details
	pdf.SetFont("Arial", "", 10)
	meta := [][]string{
		{"Deal Name:", product.ProductName},
		{"Buyer Name:", lead.ContactName},
		{"Prepared by:", firm.CompanyName},
	}

	// Date range
	if len(product.Activities) > 0 {
		earliest := product.Activities[len(product.Activities)-1].OccurredAt
		latest := product.Activities[0].OccurredAt
		if earliest != nil && latest != nil {
			meta = append(meta, []string{"Date Range:", earliest.Format("02 Jan 2006") + " to " + latest.Format("02 Jan 2006")})
		}
	}
	meta = append(meta, []string{"Total Entries:", fmt.Sprintf("%d", len(product.Activities))})

	for _, m := range meta {
		pdf.SetFont("Arial", "B", 10)
		pdf.Cell(35, 6, m[0])
		pdf.SetFont("Arial", "", 10)
		pdf.Cell(135, 6, m[1])
		pdf.Ln(6)
	}
	pdf.Ln(2)
	pdf.Line(20, pdf.GetY(), 190, pdf.GetY())
	pdf.Ln(8)

	// Body entries - Chronological (Oldest First)
	// product.Activities is usually Descending (newest first) in our code
	for i := len(product.Activities) - 1; i >= 0; i-- {
		act := product.Activities[i]

		t := act.CreatedAt
		if act.OccurredAt != nil {
			t = *act.OccurredAt
		}

		pdf.SetFont("Arial", "B", 10)
		dateStr := t.Format("02 Jan 2006 · 3:04 PM")
		platformStr := fmt.Sprintf("[%s]", act.Platform)

		pdf.Cell(55, 6, dateStr)
		pdf.SetTextColor(59, 130, 246) // Blue for platform
		pdf.Cell(115, 6, platformStr)
		pdf.SetTextColor(0, 0, 0)
		pdf.Ln(6)

		pdf.SetFont("Arial", "", 10)
		pdf.MultiCell(170, 5, act.Summary, "", "L", false)

		if act.Remarks != "" {
			pdf.SetFont("Arial", "I", 9)
			pdf.SetTextColor(100, 100, 100)
			pdf.MultiCell(170, 4, act.Remarks, "", "L", false)
			pdf.SetTextColor(0, 0, 0)
		}

		if act.NextAction != "" {
			pdf.SetFont("Arial", "BI", 9)
			pdf.Cell(25, 6, "Next action:")
			pdf.SetFont("Arial", "I", 9)
			pdf.MultiCell(145, 6, act.NextAction, "", "L", false)
		}

		pdf.Ln(4)
		pdf.SetDrawColor(230, 230, 230)
		pdf.Line(20, pdf.GetY(), 190, pdf.GetY())
		pdf.Ln(6)

		if pdf.GetY() > 250 {
			pdf.AddPage()
		}
	}

	if pdf.Err() {
		return nil, pdf.Error()
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
