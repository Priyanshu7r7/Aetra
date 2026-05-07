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

// RenderDocumentPDF builds an A4 PDF from a GeneratedDocument record and FirmProfile.
// Returns the PDF as a byte slice. Never panics — returns error on failure.
func RenderDocumentPDF(doc *models.GeneratedDocument, firm *models.FirmProfile) ([]byte, error) {
	// Parse doc_data JSON
	var data map[string]interface{}
	if err := json.Unmarshal([]byte(doc.DocData), &data); err != nil {
		return nil, fmt.Errorf("failed to parse doc_data JSON: %w", err)
	}

	docTitle := safeStr(data, "doc_type_display", doc.DocType)

	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetAutoPageBreak(true, 25)
	pdf.AddPage()
	pdf.SetMargins(20, 15, 20)

	// Build all sections
	renderHeader(pdf, firm)
	renderIdentitySection(pdf, data)

	if doc.DocType == "SalesContract" {
		renderSalesContractPDF(pdf, data, firm)
	} else {
		renderTitle(pdf, doc.DocType, docTitle)
		y := renderReferenceBlock(pdf, doc.DocNumber, data)
		y = renderBuyerSellerBlock(pdf, firm, data, y)
		y = renderProductOrTextBlock(pdf, doc.DocType, data, y)
		y = renderTermsBlock(doc.DocType, pdf, data, y)
		y = renderBankDetails(doc.DocType, pdf, firm, y)
		y = renderPaymentSchedule(pdf, data, y)
		renderSpecialClauses(doc.DocType, pdf, data, y)
		renderSignatureBlock(pdf, doc.DocType, firm)
	}

	renderDraftWatermark(pdf, doc.Status)
	renderFooter(pdf, firm)

	if pdf.Err() {
		return nil, fmt.Errorf("fpdf error: %s", pdf.Error())
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("failed to write PDF to buffer: %w", err)
	}

	return buf.Bytes(), nil
}

func renderTermsBlock(docType string, pdf *fpdf.Fpdf, data map[string]interface{}, startY float64) float64 {
	// Skip terms for BOE and BCL
	if docType == "BillOfExchange" || docType == "BankCoverLetter" {
		return startY
	}

	y := startY + 5
	pdf.SetY(y)

	terms := []struct {
		label string
		key   string
	}{
		{"Incoterm:", "incoterm"},
		{"Payment Terms:", "payment_method"},
		{"Port of Loading:", "port_of_loading"},
		{"Port of Destination:", "port_of_destination"},
	}

	for _, t := range terms {
		val := safeStr(data, t.key, "—")
		if val == "—" {
			// Try alternate key names
			switch t.key {
			case "port_of_loading":
				val = safeStr(data, "port_loading", "—")
			case "port_of_destination":
				val = safeStr(data, "port_discharge", safeStr(data, "port_destination", "—"))
			}
		}
		pdf.SetX(20)
		pdf.SetFont("Arial", "B", 9)
		pdf.Cell(35, 5, t.label)
		pdf.SetFont("Arial", "", 9)
		pdf.Cell(135, 5, val)
		pdf.Ln(5)
	}

	return pdf.GetY()
}

func renderBankDetails(docType string, pdf *fpdf.Fpdf, firm *models.FirmProfile, startY float64) float64 {
	// Only for PI, CommercialInvoice, BankCoverLetter
	if docType != "ProformaInvoice" && docType != "CommercialInvoice" && docType != "BankCoverLetter" {
		return startY
	}
	if firm == nil {
		return startY
	}

	y := startY + 5
	pdf.SetY(y)

	pdf.SetX(20)
	pdf.SetFont("Arial", "B", 9)
	pdf.Cell(170, 6, "BANKING DETAILS")
	pdf.Ln(7)

	rows := []struct {
		label string
		value string
	}{
		{"Bank Name:", firm.BankName},
		{"Branch:", firm.BankBranch},
		{"Account No:", firm.BankAccountNo},
		{"SWIFT/BIC:", firm.BankSWIFT},
		{"IBAN:", firm.BankIBAN},
	}

	pdf.SetFont("Arial", "", 9)
	for _, r := range rows {
		if r.value == "" {
			continue
		}
		pdf.SetX(20)
		pdf.SetFont("Arial", "B", 9)
		pdf.Cell(30, 5, r.label)
		pdf.SetFont("Arial", "", 9)
		pdf.Cell(140, 5, r.value)
		pdf.Ln(5)
	}

	return pdf.GetY()
}

func renderSpecialClauses(docType string, pdf *fpdf.Fpdf, data map[string]interface{}, startY float64) {
	if docType != "SalesContract" {
		return
	}

	y := startY + 5
	pdf.SetY(y)

	clauses := []struct {
		heading string
		key     string
	}{
		{"Governing Law", "governing_law"},
		{"Force Majeure", "force_majeure_clause"},
		{"Penalty Clause", "penalty_clause"},
		{"Arbitration", "arbitration_clause"},
	}

	for _, c := range clauses {
		text := safeStr(data, c.key, "")
		if text == "" {
			continue
		}
		pdf.SetX(20)
		pdf.SetFont("Arial", "B", 9)
		pdf.Cell(170, 5, c.heading+":")
		pdf.Ln(5)
		pdf.SetX(20)
		pdf.SetFont("Arial", "", 8)
		pdf.MultiCell(170, 4, text, "", "L", false)
		pdf.Ln(2)
	}
}

// ── Helpers ─────────────────────────────────────────────────────

// safeStr extracts a string from a map, returning fallback if missing or wrong type.
func safeStr(data map[string]interface{}, key string, fallback string) string {
	if v, ok := data[key]; ok {
		if s, ok := v.(string); ok && s != "" {
			return s
		}
	}
	return fallback
}

// fileExists checks if a path is non-empty and the file is accessible.
func fileExists(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

// docTypeTitle maps internal doc_type to PDF display title.
func docTypeTitle(docType string) string {
	titles := map[string]string{
		"Quotation":            "QUOTATION",
		"ProformaInvoice":      "PROFORMA INVOICE",
		"SalesContract":        "SALES CONTRACT",
		"PackingList":          "PACKING LIST",
		"ShippingInstructions": "SHIPPING INSTRUCTIONS",
		"CommercialInvoice":    "COMMERCIAL INVOICE",
		"CertificateOfOrigin":  "CERTIFICATE OF ORIGIN",
		"BillOfExchange":       "BILL OF EXCHANGE",
		"BankCoverLetter":      "BANK COVER LETTER",
	}
	if t, ok := titles[docType]; ok {
		return t
	}
	return strings.ToUpper(docType)
}

// ── Section Renderers ───────────────────────────────────────────

func renderHeader(pdf *fpdf.Fpdf, firm *models.FirmProfile) {
	// Company logo
	if firm != nil && fileExists(firm.CompanyLogoPath) {
		pdf.Image(firm.CompanyLogoPath, 20, 15, 35, 0, false, "", 0, "")
	}

	// Company info — right of logo
	pdf.SetXY(58, 18)
	pdf.SetFont("Arial", "B", 14)
	pdf.Cell(0, 6, firm.CompanyName)

	pdf.SetXY(58, 25)
	pdf.SetFont("Arial", "", 9)
	pdf.Cell(0, 4, firm.CompanyAddress)

	// Horizontal rule
	pdf.SetDrawColor(180, 180, 180)
	pdf.Line(20, 48, 190, 48)
}

func renderTitle(pdf *fpdf.Fpdf, docType, docTitle string) {
	pdf.SetXY(20, 55)
	pdf.SetFont("Arial", "B", 14)
	pdf.CellFormat(170, 8, docTitle, "", 1, "C", false, 0, "")
}

func renderReferenceBlock(pdf *fpdf.Fpdf, docNumber string, data map[string]interface{}) float64 {
	y := float64(68)
	pdf.SetY(y)

	// Shaded background
	pdf.SetFillColor(245, 245, 242)
	pdf.SetFont("Arial", "B", 9)

	// Row 1: Doc Number + Date
	pdf.SetX(20)
	pdf.CellFormat(85, 8, "Document No: "+docNumber, "1", 0, "L", true, 0, "")
	pdf.CellFormat(85, 8, "Date: "+safeStr(data, "date", "—"), "1", 1, "L", true, 0, "")
	y += 8

	return y
}

func renderBuyerSellerBlock(pdf *fpdf.Fpdf, firm *models.FirmProfile, data map[string]interface{}, startY float64) float64 {
	y := startY + 5
	pdf.SetY(y)
	colW := float64(85)

	// Header row — blue fill
	pdf.SetFillColor(230, 241, 251)
	pdf.SetFont("Arial", "B", 9)
	pdf.SetX(20)
	pdf.CellFormat(colW, 7, "EXPORTER / SELLER", "1", 0, "L", true, 0, "")
	pdf.CellFormat(colW, 7, "IMPORTER / BUYER", "1", 1, "L", true, 0, "")
	y += 7

	// Data rows
	pdf.SetFont("Arial", "", 9)
	pdf.SetFillColor(255, 255, 255)

	// Row 1: Names
	sellerName := safeStr(data, "seller_name", "")
	if sellerName == "" && firm != nil {
		sellerName = firm.CompanyName
	}
	pdf.SetX(20)
	pdf.CellFormat(colW, 6, sellerName, "1", 0, "L", false, 0, "")
	pdf.CellFormat(colW, 6, safeStr(data, "buyer_name", "—"), "1", 1, "L", false, 0, "")
	y += 6

	// Row 2: Address / Country
	sellerAddr := safeStr(data, "seller_address", "")
	if sellerAddr == "" && firm != nil {
		sellerAddr = firm.CompanyAddress
	}
	pdf.SetX(20)
	pdf.CellFormat(colW, 6, sellerAddr, "1", 0, "L", false, 0, "")
	pdf.CellFormat(colW, 6, safeStr(data, "buyer_country", "—"), "1", 1, "L", false, 0, "")
	y += 6

	return y
}

func renderProductOrTextBlock(pdf *fpdf.Fpdf, docType string, data map[string]interface{}, startY float64) float64 {
	y := startY + 5

	switch docType {
	case "BillOfExchange":
		return renderBillOfExchangeText(pdf, data, y)
	case "BankCoverLetter":
		return renderBankCoverLetterText(pdf, data, y)
	case "PackingList":
		return renderPackingListTable(pdf, data, y)
	default:
		return renderStandardProductTable(pdf, docType, data, y)
	}
}

func renderPackingListTable(pdf *fpdf.Fpdf, data map[string]interface{}, startY float64) float64 {
	y := startY
	pdf.SetY(y)

	// Header
	pdf.SetFillColor(230, 241, 251)
	pdf.SetFont("Arial", "B", 9)
	pdf.SetX(20)
	pdf.CellFormat(55, 7, "Description", "1", 0, "L", true, 0, "")
	pdf.CellFormat(30, 7, "Packages", "1", 0, "C", true, 0, "")
	pdf.CellFormat(35, 7, "Gross Wt (KG)", "1", 0, "C", true, 0, "")
	pdf.CellFormat(35, 7, "Net Wt (KG)", "1", 0, "C", true, 0, "")
	pdf.CellFormat(15, 7, "Dims", "1", 1, "C", true, 0, "")
	y += 7

	// Data row
	pdf.SetFont("Arial", "", 9)
	pdf.SetX(20)
	pdf.CellFormat(55, 7, safeStr(data, "product_name", "—"), "1", 0, "L", false, 0, "")
	pdf.CellFormat(30, 7, safeStr(data, "number_of_packages", "—"), "1", 0, "C", false, 0, "")
	pdf.CellFormat(35, 7, safeStr(data, "gross_weight_kg", "—"), "1", 0, "C", false, 0, "")
	pdf.CellFormat(35, 7, safeStr(data, "net_weight_kg", "—"), "1", 0, "C", false, 0, "")
	pdf.CellFormat(15, 7, "—", "1", 1, "C", false, 0, "")
	y += 7

	return y
}

func renderBillOfExchangeText(pdf *fpdf.Fpdf, data map[string]interface{}, startY float64) float64 {
	y := startY
	pdf.SetY(y)
	pdf.SetX(20)
	pdf.SetFont("Arial", "B", 11)
	pdf.Cell(170, 8, "BILL OF EXCHANGE")
	y += 10

	pdf.SetFont("Arial", "", 10)
	pdf.SetXY(20, y)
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
	y = pdf.GetY()

	return y
}

func renderBankCoverLetterText(pdf *fpdf.Fpdf, data map[string]interface{}, startY float64) float64 {
	y := startY
	pdf.SetY(y)
	pdf.SetX(20)

	pdf.SetFont("Arial", "B", 10)
	pdf.Cell(170, 6, "To: "+safeStr(data, "bank_name", "[Bank Name]"))
	y += 7
	pdf.SetXY(20, y)
	pdf.SetFont("Arial", "", 9)
	pdf.Cell(170, 5, safeStr(data, "bank_address", "[Bank Address]"))
	y += 8

	pdf.SetXY(20, y)
	pdf.SetFont("Arial", "", 10)
	body := fmt.Sprintf(
		"Dear Sir/Madam,\n\nRe: Letter of Credit No. %s\n\nWe hereby present the following documents for negotiation under the above-referenced Letter of Credit.\n\nShipment: %s\nInvoice Value: %s\n\nDocuments Enclosed:",
		safeStr(data, "lc_number", "—"),
		safeStr(data, "shipment_summary", "—"),
		safeStr(data, "invoice_value", "—"),
	)
	pdf.MultiCell(170, 5, body, "", "L", false)
	y = pdf.GetY()

	// Enclosed documents list
	if docs, ok := data["documents_enclosed"]; ok {
		if docList, ok := docs.([]interface{}); ok {
			pdf.SetFont("Arial", "", 9)
			for i, d := range docList {
				if s, ok := d.(string); ok {
					pdf.SetX(25)
					pdf.Cell(160, 5, fmt.Sprintf("%d. %s", i+1, s))
					pdf.Ln(5)
				}
			}
			y = pdf.GetY()
		}
	}

	y += 3
	pdf.SetXY(20, y)
	pdf.SetFont("Arial", "", 9)
	pdf.MultiCell(170, 5, safeStr(data, "compliance_declaration", ""), "", "L", false)
	y = pdf.GetY()

	return y
}

func renderIdentitySection(pdf *fpdf.Fpdf, data map[string]interface{}) {
	identity, ok := data["identity_block"].(map[string]interface{})
	if !ok {
		return
	}

	yPos := float64(30)
	pdf.SetFont("Arial", "", 9)
	pdf.SetXY(58, yPos)

	count := 0
	for i := 1; i <= 3; i++ {
		labelKey := fmt.Sprintf("identity_slot%d_label", i)
		valueKey := fmt.Sprintf("identity_slot%d_value", i)
		label := safeStr(identity, labelKey, "")
		value := safeStr(identity, valueKey, "")

		if value != "" {
			pdf.SetXY(58, yPos)
			pdf.Cell(0, 4, label+": "+value)
			yPos += 4.5
			count++
			if count >= 2 {
				break // Header usually only shows 2 major IDs
			}
		}
	}
}

func renderStandardProductTable(pdf *fpdf.Fpdf, docType string, data map[string]interface{}, startY float64) float64 {
	y := startY
	pdf.SetY(y)

	// Header
	pdf.SetFillColor(230, 241, 251)
	pdf.SetFont("Arial", "B", 9)
	pdf.SetX(20)
	pdf.CellFormat(55, 7, "Description", "1", 0, "L", true, 0, "")
	pdf.CellFormat(25, 7, "HS Code", "1", 0, "C", true, 0, "")
	pdf.CellFormat(25, 7, "Quantity", "1", 0, "C", true, 0, "")
	pdf.CellFormat(30, 7, "Unit Price", "1", 0, "C", true, 0, "")
	pdf.CellFormat(35, 7, "Total", "1", 1, "C", true, 0, "")
	y += 7

	// Data row
	pdf.SetFont("Arial", "", 9)
	pdf.SetX(20)
	pdf.CellFormat(55, 7, safeStr(data, "product_name", "—"), "1", 0, "L", false, 0, "")
	pdf.CellFormat(25, 7, safeStr(data, "hs_code", "—"), "1", 0, "C", false, 0, "")
	pdf.CellFormat(25, 7, safeStr(data, "quantity_with_unit", "—"), "1", 0, "C", false, 0, "")
	pdf.CellFormat(30, 7, safeStr(data, "unit_price", "—"), "1", 0, "C", false, 0, "")
	pdf.CellFormat(35, 7, safeStr(data, "total_value", "See Invoice"), "1", 1, "C", false, 0, "")
	y += 7

	// Total Row (Fix 4)
	if docType == "ProformaInvoice" || docType == "CommercialInvoice" {
		pdf.SetFont("Arial", "B", 9)
		pdf.SetX(20)
		pdf.CellFormat(135, 7, "TOTAL SHIPMENT VALUE", "1", 0, "R", false, 0, "")
		pdf.CellFormat(35, 7, safeStr(data, "total_value", "—"), "1", 1, "C", false, 0, "")
		y += 7

		// Amount in Words
		if words := safeStr(data, "total_amount_words", ""); words != "" {
			pdf.SetX(20)
			pdf.SetFont("Arial", "BI", 9)
			pdf.MultiCell(170, 7, words, "", "L", false)
			y = pdf.GetY()
		}
	}

	return y
}

func renderPaymentSchedule(pdf *fpdf.Fpdf, data map[string]interface{}, startY float64) float64 {
	schedule, ok := data["payment_schedule"].([]interface{})
	if !ok || len(schedule) == 0 {
		return startY
	}

	y := startY + 5
	pdf.SetY(y)
	pdf.SetX(20)
	pdf.SetFont("Arial", "B", 9)
	pdf.Cell(170, 7, "PAYMENT SCHEDULE")
	y += 7

	pdf.SetX(20)
	pdf.SetFillColor(245, 245, 245)
	pdf.CellFormat(120, 7, "Payment Stage", "1", 0, "L", true, 0, "")
	pdf.CellFormat(50, 7, "Amount / Percentage", "1", 1, "C", true, 0, "")
	y += 7

	pdf.SetFont("Arial", "", 8)
	for _, item := range schedule {
		it, _ := item.(map[string]interface{})
		pdf.SetX(20)
		pdf.CellFormat(120, 6, safeStr(it, "stage", ""), "1", 0, "L", false, 0, "")
		pdf.CellFormat(50, 6, safeStr(it, "amount", ""), "1", 1, "C", false, 0, "")
		y += 6
	}

	return y
}

func renderSignatureBlock(pdf *fpdf.Fpdf, docType string, firm *models.FirmProfile) {
	// Fix 5: PI Declaration Text
	if docType == "ProformaInvoice" {
		pdf.SetXY(20, 230)
		pdf.SetFont("Arial", "I", 7)
		pdf.SetTextColor(100, 100, 100)
		declaration := "This document is a Proforma Invoice issued for the purpose of confirming order details, arranging advance payment, and facilitating the opening of a Letter of Credit. It is not a tax invoice and does not constitute a demand for final payment. Final quantities and values will be confirmed on the Commercial Invoice issued after shipment."
		pdf.MultiCell(170, 3.5, declaration, "", "L", false)
		pdf.SetTextColor(0, 0, 0)
	}

	// Signature image
	if firm != nil && fileExists(firm.SignaturePath) {
		pdf.Image(firm.SignaturePath, 20, 250, 40, 0, false, "", 0, "")
	}

	// Stamp image
	if firm != nil && fileExists(firm.CompanyStampPath) {
		pdf.Image(firm.CompanyStampPath, 150, 250, 30, 0, false, "", 0, "")
	}

	// Signature line
	pdf.SetDrawColor(0, 0, 0)
	pdf.Line(20, 260, 80, 260)

	pdf.SetXY(20, 261)
	pdf.SetFont("Arial", "", 9)
	pdf.Cell(60, 4, "Authorised Signatory")

	companyName := ""
	if firm != nil {
		companyName = firm.CompanyName
	}
	pdf.SetXY(20, 265)
	pdf.SetFont("Arial", "", 9)
	pdf.Cell(60, 4, companyName)
}

func renderFooter(pdf *fpdf.Fpdf, firm *models.FirmProfile) {
	// Footer line
	pdf.SetDrawColor(180, 180, 180)
	pdf.Line(20, 285, 190, 285)

	// Regulatory note
	country := ""
	taxID := ""
	if firm != nil {
		country = firm.FirmCountry
		values := getTaxValuesByCountry(firm)
		if len(values) > 0 {
			taxID = values[0]
		}
	}

	pdf.SetXY(20, 288)
	pdf.SetFont("Arial", "", 7)
	pdf.SetTextColor(150, 150, 150)

	var note string
	switch country {
	case "IN":
		note = "Exported from India under IEC: " + taxID + ". Subject to Indian Foreign Trade Policy."
	case "GB":
		note = "Exported from United Kingdom. VAT Reg: " + taxID + "."
	case "US":
		note = "Exported from the United States of America. EIN: " + taxID + "."
	case "AE":
		note = "Exported from the United Arab Emirates. TRN: " + taxID + "."
	default:
		note = "Exported from " + country + "."
	}

	pdf.Cell(140, 4, note)

	// Page number
	pdf.SetXY(170, 288)
	pdf.Cell(20, 4, fmt.Sprintf("Page %d", pdf.PageNo()))

	// Reset text colour
	pdf.SetTextColor(0, 0, 0)
}

func renderDraftWatermark(pdf *fpdf.Fpdf, status string) {
	if status == "final" {
		return
	}

	pdf.TransformBegin()
	pdf.TransformRotate(45, 105, 148)
	pdf.SetFont("Arial", "B", 60)
	pdf.SetTextColor(220, 220, 215)
	pdf.Text(40, 180, "DRAFT")
	pdf.TransformEnd()

	// Reset text colour
	pdf.SetTextColor(0, 0, 0)
}

// ── Sales Contract Specialized Renderer ───────────────────────

func renderSalesContractPDF(pdf *fpdf.Fpdf, data map[string]interface{}, firm *models.FirmProfile) {
	pdf.SetMargins(25, 20, 25) // Slightly wider margins for legal feel

	// Title
	pdf.SetY(55)
	pdf.SetFont("Arial", "B", 16)
	pdf.CellFormat(0, 10, "SALES CONTRACT", "", 1, "C", false, 0, "")

	// Reference Row (Shaded)
	pdf.SetY(70)
	pdf.SetFillColor(0, 0, 0)
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Arial", "B", 10)
	pdf.CellFormat(80, 10, " Contract No: " + safeStr(data, "doc_number", "—"), "1", 0, "L", true, 0, "")
	pdf.CellFormat(0, 10, " Date: " + safeStr(data, "contract_date", "—"), "1", 1, "R", true, 0, "")
	pdf.SetTextColor(0, 0, 0)

	// Preamble
	pdf.SetY(85)
	pdf.SetFont("Arial", "", 10)
	preamble := fmt.Sprintf(
		"This Sales Contract (the 'Contract') is entered into on %s between %s, a company registered under the laws of %s with %s: %s, having its registered address at %s (hereinafter referred to as 'Seller'); AND %s, a company/entity having its principal place of business in %s (hereinafter referred to as 'Buyer'). Both parties agree to the following terms and conditions:",
		safeStr(data, "contract_date", "—"),
		safeStr(data, "seller_full_name", "—"),
		safeStr(data, "seller_country", "—"),
		safeStr(data, "seller_tax_id_label", "Tax ID"),
		safeStr(data, "seller_tax_id_value", "—"),
		safeStr(data, "seller_address", "—"),
		safeStr(data, "buyer_full_name", "—"),
		safeStr(data, "buyer_country", "—"),
	)
	pdf.MultiCell(0, 6, preamble, "", "J", false)
	pdf.Ln(10)

	// Article 1
	renderArticleHeading(pdf, "ARTICLE 1 — GOODS")
	pdf.SetFont("Arial", "", 10)
	pdf.Cell(0, 6, "The Seller agrees to sell and the Buyer agrees to purchase the following goods:")
	pdf.Ln(8)

	// Goods Table
	fields := []struct{ L, V string }{
		{"Description", safeStr(data, "product_description", "—")},
		{"Specifications", safeStr(data, "product_specifications", "—")},
		{"HS Code", safeStr(data, "hs_code", "—")},
		{"Quantity", safeStr(data, "quantity", "—")},
		{"Unit Price", safeStr(data, "unit_price", "—")},
		{"Total Contract Value", safeStr(data, "total_contract_value", "—")},
		{"Incoterm and Place", fmt.Sprintf("%s (%s)", safeStr(data, "incoterm", "—"), safeStr(data, "port_of_loading", "—"))},
		{"Packaging", safeStr(data, "packaging", "—")},
	}

	for _, f := range fields {
		pdf.SetFont("Arial", "B", 9)
		pdf.SetFillColor(245, 245, 245)
		pdf.CellFormat(50, 7, f.L, "1", 0, "L", true, 0, "")
		pdf.SetFont("Arial", "", 9)
		pdf.CellFormat(0, 7, f.V, "1", 1, "L", false, 0, "")
	}
	pdf.Ln(10)

	// Article 2
	renderArticleHeading(pdf, "ARTICLE 2 — PRICE AND PAYMENT")
	pdf.SetFont("Arial", "", 10)
	pdf.MultiCell(0, 6, safeStr(data, "payment_clause", ""), "", "L", false)
	pdf.Ln(8)

	// Article 3
	renderArticleHeading(pdf, "ARTICLE 3 — DELIVERY")
	pdf.SetFont("Arial", "", 10)
	delivery := fmt.Sprintf("The Seller shall deliver the goods in accordance with %s %s. Delivery shall be made no later than %s. The Seller shall provide the Buyer with advance notice of at least 7 days before the expected shipment date.",
		safeStr(data, "incoterm", "—"),
		safeStr(data, "port_of_loading", "—"),
		safeStr(data, "latest_shipment_date", "—"),
	)
	pdf.MultiCell(0, 6, delivery, "", "L", false)
	pdf.Ln(8)

	// Articles 4-7
	renderArticleHeading(pdf, "ARTICLE 4 — QUALITY INSPECTION")
	pdf.MultiCell(0, 6, safeStr(data, "quality_inspection_clause", ""), "", "L", false)
	pdf.Ln(8)

	renderArticleHeading(pdf, "ARTICLE 5 — FORCE MAJEURE")
	pdf.MultiCell(0, 6, safeStr(data, "force_majeure_clause", ""), "", "L", false)
	pdf.Ln(8)

	renderArticleHeading(pdf, "ARTICLE 6 — PENALTIES FOR LATE DELIVERY")
	pdf.MultiCell(0, 6, safeStr(data, "penalty_clause", ""), "", "L", false)
	pdf.Ln(8)

	renderArticleHeading(pdf, "ARTICLE 7 — WARRANTIES")
	pdf.MultiCell(0, 6, safeStr(data, "warranty_clause", ""), "", "L", false)
	pdf.Ln(8)

	// Article 8
	renderArticleHeading(pdf, "ARTICLE 8 — GOVERNING LAW AND DISPUTE RESOLUTION")
	law := fmt.Sprintf("This Contract shall be governed by %s. Any dispute arising out of or in connection with this Contract, including any question regarding its existence, validity, or termination, shall be referred to and finally resolved by arbitration under the rules of the %s. The seat of arbitration shall be %s. The language of arbitration shall be English.",
		safeStr(data, "governing_law", "—"),
		safeStr(data, "arbitration_institution", "—"),
		safeStr(data, "arbitration_city", "—"),
	)
	pdf.MultiCell(0, 6, law, "", "L", false)
	pdf.Ln(15)

	// Signature Block
	renderSignatureBlockSC(pdf, data)
}

func renderArticleHeading(pdf *fpdf.Fpdf, text string) {
	pdf.SetFont("Arial", "B", 10)
	pdf.SetDrawColor(0, 0, 0)
	pdf.CellFormat(0, 7, text, "B", 1, "L", false, 0, "")
	pdf.Ln(2)
}

func renderSignatureBlockSC(pdf *fpdf.Fpdf, data map[string]interface{}) {
	y := pdf.GetY()
	// Ensure we have space for sig block, otherwise page break
	if y > 230 {
		pdf.AddPage()
		y = 20
	}

	pdf.SetY(y)
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(80, 6, "FOR AND ON BEHALF OF SELLER", "", 0, "L", false, 0, "")
	pdf.CellFormat(80, 6, "FOR AND ON BEHALF OF BUYER", "", 1, "L", false, 0, "")
	y += 10

	// Signatures space
	pdf.SetY(y)

	// Seller Column
	sigPath := safeStr(data, "seller_signature", "")
	stampPath := safeStr(data, "seller_stamp", "")

	if sigPath != "" && fileExists(sigPath) {
		pdf.Image(sigPath, 25, y, 40, 0, false, "", 0, "")
	}
	if stampPath != "" && fileExists(stampPath) {
		pdf.Image(stampPath, 50, y-5, 30, 0, false, "", 0, "")
	}

	y += 30
	pdf.Line(25, y, 90, y)
	pdf.Line(115, y, 180, y)

	pdf.SetY(y + 2)
	pdf.SetFont("Arial", "", 8)
	pdf.CellFormat(80, 5, "Authorized Signature", "", 0, "L", false, 0, "")
	pdf.CellFormat(80, 5, "Authorized Signature", "", 1, "L", false, 0, "")

	pdf.Ln(5)
	pdf.CellFormat(80, 5, "Printed Name: _________________", "", 0, "L", false, 0, "")
	pdf.CellFormat(80, 5, "Printed Name: _________________", "", 1, "L", false, 0, "")
	
	pdf.CellFormat(80, 5, "Title: ________________________", "", 0, "L", false, 0, "")
	pdf.CellFormat(80, 5, "Title: ________________________", "", 1, "L", false, 0, "")

	pdf.CellFormat(80, 5, "Date: "+safeStr(data, "contract_date", ""), "", 0, "L", false, 0, "")
	pdf.CellFormat(80, 5, "Date: ________________________", "", 1, "L", false, 0, "")
}

// RenderDealDiaryPDF builds a chronological deal communication record.
func RenderDealDiaryPDF(product *models.LeadProduct, lead *models.Lead, firm *models.FirmProfile) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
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
		if firm.FirmCountry == "IN" { taxLabel1 = "PAN" }
		
		footerText := fmt.Sprintf("Chronological communication record for the above deal. Generated by Aetra on %s. Firm: %s — %s: %s.", 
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
