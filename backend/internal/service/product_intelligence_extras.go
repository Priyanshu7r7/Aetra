package service

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/service/ledger"

	"github.com/go-pdf/fpdf"
)

// SelectExactHSInput locks an 8/10-digit national tariff code on a deal product.
type SelectExactHSInput struct {
	Product  models.LeadProduct
	FirmID   uint
	Origin   string
	Dest     string
	HSCode   string
	Actor    ledger.ActorContext
	Note     string
}

// SelectExactHSResult returns the locked code and newly created SHA-256 audit snapshot.
type SelectExactHSResult struct {
	ProductID uint                  `json:"product_id"`
	HSCode    string                `json:"hs_code"`
	Snapshot  models.TariffSnapshot `json:"snapshot"`
}

// SelectExactHSCode validates that the chosen code is an 8–10 digit numeric sub-code
// (and matches the existing HS6 prefix when present), persists it to lead_products.hs_code,
// refreshes the tariff quote for that exact code, and appends an immutable SHA-256 snapshot.
func (s *ProductIntelligenceService) SelectExactHSCode(in SelectExactHSInput) (*SelectExactHSResult, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database unavailable")
	}
	chosen := reNonDigits.ReplaceAllString(strings.TrimSpace(in.HSCode), "")
	if len(chosen) < 8 || len(chosen) > 10 {
		return nil, fmt.Errorf("selected HS sub-code must be 8 to 10 digits")
	}
	existing := reNonDigits.ReplaceAllString(strings.TrimSpace(in.Product.HsCode), "")
	if len(existing) >= 6 && !strings.HasPrefix(chosen, existing[:6]) {
		return nil, fmt.Errorf("selected HS code %s does not match deal HS6 heading %s", chosen, existing[:6])
	}

	if err := s.db.Model(&models.LeadProduct{}).
		Where("id = ?", in.Product.ID).
		Update("hs_code", chosen).Error; err != nil {
		return nil, fmt.Errorf("failed to update deal HS code: %w", err)
	}

	updated := in.Product
	updated.HsCode = chosen
	note := strings.TrimSpace(in.Note)
	if note == "" {
		note = fmt.Sprintf("Locked exact HS sub-code %s via Product Intelligence picker", formatDisplayHS(chosen))
	}
	snap, err := s.SaveTariffSnapshot(TariffSnapshotInput{
		Product: updated,
		FirmID:  in.FirmID,
		Origin:  in.Origin,
		Dest:    in.Dest,
		Note:    note,
		Actor:   in.Actor,
	})
	if err != nil {
		return nil, err
	}
	return &SelectExactHSResult{
		ProductID: in.Product.ID,
		HSCode:    chosen,
		Snapshot:  *snap,
	}, nil
}

func formatDisplayHS(digits string) string {
	switch len(digits) {
	case 10:
		return fmt.Sprintf("%s.%s.%s.%s", digits[0:4], digits[4:6], digits[6:8], digits[8:10])
	case 8:
		return fmt.Sprintf("%s.%s.%s", digits[0:4], digits[4:6], digits[6:8])
	case 6:
		return fmt.Sprintf("%s.%s", digits[0:4], digits[4:6])
	default:
		return digits
	}
}

func pdfSafe(s string) string {
	// fpdf's built-in Helvetica uses CP1252; replace common Unicode punctuation cleanly.
	r := strings.NewReplacer(
		"—", "-", "–", "-", "→", "->", "↗", "",
		"•", "-", "·", "|", "£", "GBP ", "€", "EUR ",
		"’", "'", "‘", "'", "“", "\"", "”", "\"",
		"…", "...", "✓", "OK",
	)
	out := r.Replace(strings.TrimSpace(s))
	var b strings.Builder
	b.Grow(len(out))
	for _, ch := range out {
		if ch >= 32 && ch <= 126 || ch == '\n' {
			b.WriteRune(ch)
		} else if ch >= 160 && ch <= 255 {
			b.WriteRune(ch)
		}
	}
	return b.String()
}

func formatPDFDuty(rate *float64, rawText, dutyKind string) string {
	if rawText != "" && (dutyKind == DutyKindSpecific || dutyKind == DutyKindCompound) {
		return pdfSafe(rawText)
	}
	if rate != nil {
		if *rate == 0 {
			return "0% (Free)"
		}
		return fmt.Sprintf("%.2f%%", *rate)
	}
	if rawText != "" {
		return pdfSafe(rawText)
	}
	return "- Not Checked"
}

// RenderComplianceReportPDF builds a clean, broker-ready PDF compliance sheet
// using the existing go-pdf/fpdf dependency.
func RenderComplianceReportPDF(view *ProductIntelligenceView, latestSnapshot *models.TariffSnapshot) ([]byte, error) {
	if view == nil {
		return nil, fmt.Errorf("missing intelligence view")
	}

	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(14, 14, 14)
	pdf.SetAutoPageBreak(true, 14)
	pdf.AddPage()

	// Title Bar
	pdf.SetFillColor(18, 24, 38)
	pdf.Rect(0, 0, 210, 26, "F")
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Helvetica", "B", 14)
	pdf.SetXY(14, 7)
	pdf.Cell(182, 7, "REVOXIM COMPLIANCE & TARIFF SHEET")
	pdf.SetFont("Helvetica", "", 9)
	pdf.SetXY(14, 15)
	pdf.Cell(182, 5, pdfSafe(fmt.Sprintf("Deal Product: %s  |  Generated: %s UTC", nonEmpty(view.ProductName, fmt.Sprintf("#%d", view.ProductID)), time.Now().UTC().Format("02 Jan 2006 15:04"))))

	pdf.SetY(32)
	pdf.SetTextColor(25, 32, 48)

	// Route & Confidence Summary
	pdf.SetFillColor(242, 245, 250)
	pdf.SetDrawColor(210, 218, 230)
	pdf.Rect(14, 32, 182, 22, "DF")
	pdf.SetXY(18, 35)
	pdf.SetFont("Helvetica", "B", 10)
	pdf.Cell(90, 6, pdfSafe(fmt.Sprintf("Route: %s (%s) -> %s (%s)", nonEmpty(view.OriginName, view.OriginCountry), view.OriginCountry, nonEmpty(view.DestinationName, view.DestinationCountry), view.DestinationCountry)))
	pdf.SetX(118)
	pdf.Cell(74, 6, pdfSafe("Confidence: "+nonEmpty(view.ConfidenceLabel, "Verify Required")))
	pdf.SetXY(18, 42)
	pdf.SetFont("Helvetica", "", 8.5)
	pdf.SetTextColor(70, 82, 102)
	pdf.MultiCell(174, 4.2, pdfSafe(nonEmpty(view.ConfidenceReason, view.Summary)), "", "L", false)

	pdf.SetY(59)
	pdf.SetTextColor(25, 32, 48)

	// Tariffs & Taxes Table
	sectionHeader := func(title string) {
		pdf.Ln(2)
		pdf.SetFont("Helvetica", "B", 10)
		pdf.SetTextColor(18, 24, 38)
		pdf.Cell(182, 6, pdfSafe(title))
		pdf.Ln(6)
		pdf.SetDrawColor(200, 208, 220)
		pdf.Line(14, pdf.GetY(), 196, pdf.GetY())
		pdf.Ln(2.5)
		pdf.SetTextColor(40, 50, 68)
		pdf.SetFont("Helvetica", "", 9)
	}

	sectionHeader("1. TARIFFS, TAXES & DATA SOURCES")
	vatStr := "- Not Checked"
	if view.VATPercent != nil {
		label := nonEmpty(view.VATName, "VAT/GST")
		vatStr = fmt.Sprintf("%.2f%% (%s", *view.VATPercent, label)
		if view.Sources.Taxes == "standard_reference" {
			yr := view.VATYear
			if yr == 0 {
				yr = time.Now().Year()
			}
			vatStr += fmt.Sprintf(" - Std Headline %d, confirm exemption)", yr)
		} else {
			vatStr += " - SimplyDuty)"
		}
	} else if view.VATName != "" {
		vatStr = pdfSafe(view.VATName + " (no single national rate)")
	}

	rows := [][2]string{
		{"HS Code", pdfSafe(nonEmpty(view.NationalHSCode, nonEmpty(view.HsCode, "-")))},
		{"Import Duty (MFN)", formatPDFDuty(view.ImportDutyPercent, view.RawMFNText, view.DutyKind)},
		{"Preferential / FTA Rate", formatPDFDuty(view.FTARatePercent, view.RawFTAText, view.FTADutyKind)},
		{"Import VAT / GST", pdfSafe(vatStr)},
		{"Anti-Dumping / CVD", "- Verify Required (no free global live API)"},
		{"Export Taxes", "- Verify Required"},
		{"Tariff Source", pdfSafe(nonEmpty(view.SourceLabel, view.Sources.Tariffs))},
		{"Status", pdfSafe(nonEmpty(view.ProhibitedStatus, "Verify Required"))},
	}
	for _, rw := range rows {
		pdf.SetFont("Helvetica", "B", 8.8)
		pdf.Cell(54, 5.5, rw[0])
		pdf.SetFont("Helvetica", "", 8.8)
		pdf.MultiCell(128, 5.5, rw[1], "", "L", false)
	}
	if view.VATNote != "" {
		pdf.SetFont("Helvetica", "I", 8)
		pdf.SetTextColor(95, 105, 120)
		pdf.MultiCell(182, 4.2, pdfSafe("VAT/GST Note: "+view.VATNote), "", "L", false)
	}

	// Extra-Duty & Remedy Advisories
	if len(view.RemedyAdvisories) > 0 {
		sectionHeader("2. EXTRA-DUTY, ANTI-DUMPING & EXPORT WATCHES")
		for _, a := range view.RemedyAdvisories {
			pdf.SetFont("Helvetica", "B", 8.5)
			pdf.Cell(182, 4.5, pdfSafe("- "+a.Label))
			pdf.Ln(4.5)
			pdf.SetFont("Helvetica", "", 8.2)
			pdf.MultiCell(182, 4.0, pdfSafe("  "+a.Reason), "", "L", false)
		}
	}

	// Required Documents & Playbook
	sectionHeader("3. MANDATORY DOCUMENTS & WORKFLOW CHECKLIST")
	if len(view.RequiredCertificates) > 0 {
		pdf.SetFont("Helvetica", "", 8.5)
		pdf.MultiCell(182, 4.3, pdfSafe("Documents: "+strings.Join(view.RequiredCertificates, " | ")), "", "L", false)
		pdf.Ln(1.5)
	}
	for i, step := range view.WorkflowSteps {
		if i >= 6 {
			break
		}
		pdf.SetFont("Helvetica", "", 8.5)
		pdf.MultiCell(182, 4.2, pdfSafe(fmt.Sprintf("%d. %s", i+1, step)), "", "L", false)
	}

	// Footnotes & WTO Notices
	if len(view.TariffFootnotes) > 0 {
		sectionHeader("4. OFFICIAL SCHEDULE FOOTNOTES")
		pdf.SetFont("Helvetica", "", 8)
		for i, fn := range view.TariffFootnotes {
			if i >= 6 {
				break
			}
			pdf.MultiCell(182, 4.0, pdfSafe("- "+fn), "", "L", false)
		}
	}

	// Audit Footer
	pdf.Ln(4)
	pdf.SetDrawColor(210, 218, 230)
	pdf.Line(14, pdf.GetY(), 196, pdf.GetY())
	pdf.Ln(2)
	pdf.SetFont("Helvetica", "", 7.5)
	pdf.SetTextColor(100, 110, 125)
	if latestSnapshot != nil && latestSnapshot.SnapshotSHA256 != "" {
		pdf.MultiCell(182, 3.8, pdfSafe(fmt.Sprintf("Audit Snapshot #%d | Captured: %s UTC | SHA-256: %s", latestSnapshot.ID, latestSnapshot.CreatedAt.UTC().Format("02 Jan 2006 15:04"), latestSnapshot.SnapshotSHA256)), "", "L", false)
	}
	pdf.MultiCell(182, 3.8, "Advisory Notice: This sheet compiles official open feeds, global reference tables, and rule-engine checks. Confirm final HS code, duties, VAT/GST exemptions, and anti-dumping orders with a licensed customs broker before filing.", "", "L", false)

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
