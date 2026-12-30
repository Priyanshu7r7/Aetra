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

var pdfTextReplacer = strings.NewReplacer(
	"—", "-",
	"–", "-",
	"―", "-",
	"‘", "'",
	"’", "'",
	"“", `"`,
	"”", `"`,
	"…", "...",
	"→", "->",
	"←", "<-",
	"≥", ">=",
	"≤", "<=",
	"•", "*",
	"·", "-",
	"\u00a0", " ",
)

func pdfSafeText(s string, tr func(string) string) string {
	s = pdfTextReplacer.Replace(s)
	if tr != nil {
		return tr(s)
	}
	return s
}

// RenderComplianceCertificatePDF generates an A4 PDF certificate detailing sanctions screening due diligence.
func RenderComplianceCertificatePDF(
	deal models.LeadProduct,
	lead models.Lead,
	firm models.FirmProfile,
	screeningLogs []models.SanctionsScreeningLog,
	overrides []models.SanctionsOverride,
	redFlags []RedFlag,
) ([]byte, error) {
	return RenderComplianceCertificatePDFWithID("", deal, lead, firm, screeningLogs, overrides, redFlags)
}

// RenderComplianceCertificatePDFWithID renders the Compliance Certificate PDF with its
// issued certPublicID and public SHA-256 verification URL embedded directly in the document.
func RenderComplianceCertificatePDFWithID(
	certPublicID string,
	deal models.LeadProduct,
	lead models.Lead,
	firm models.FirmProfile,
	screeningLogs []models.SanctionsScreeningLog,
	overrides []models.SanctionsOverride,
	redFlags []RedFlag,
) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	tr := pdf.UnicodeTranslatorFromDescriptor("")
	clean := func(s string) string { return pdfSafeText(s, tr) }
	pdf.SetMargins(15, 15, 15)
	pdf.SetAutoPageBreak(true, 15)
	pdf.AliasNbPages("")

	// Format user-facing deal code using firm-wide DealNumber (fallback to ID only if unset).
	dealCode := fmt.Sprintf("DEAL-%03d", deal.DealNumber)
	if deal.DealNumber <= 0 {
		dealCode = fmt.Sprintf("DEAL-%d", deal.ID)
	}

	// ----- Header & Footer Setup -----
	pdf.SetHeaderFunc(func() {
		if pdf.PageNo() > 1 {
			pdf.SetFont("Arial", "B", 8)
			pdf.SetTextColor(100, 100, 100)
			pdf.CellFormat(0, 10, fmt.Sprintf("AUDIT TRAIL - %s", dealCode), "", 0, "R", false, 0, "")
			pdf.Ln(8)
			pdf.SetDrawColor(200, 200, 200)
			pdf.Line(15, 18, 195, 18)
			pdf.Ln(2)
		}
	})

	pdf.SetFooterFunc(func() {
		pdf.SetY(-15)
		pdf.SetFont("Arial", "", 8)
		pdf.SetTextColor(128, 128, 128)
		footerText := fmt.Sprintf("Revoxim Trade Compliance Engine v2.1 - Page %d of {nb}", pdf.PageNo())
		pdf.CellFormat(0, 10, footerText, "", 0, "C", false, 0, "")
	})

	pdf.AddPage()

	// Firm Logo
	if firm.CompanyLogoPath != "" {
		// Attempt to load logo - if it fails silently, we just continue without it
		pdf.ImageOptions(firm.CompanyLogoPath, 15, 15, 0, 15, false, fpdf.ImageOptions{ReadDpi: true}, 0, "")
	}

	// ----- Document Title -----
	pdf.SetY(30)
	pdf.SetFont("Arial", "B", 16)
	pdf.SetTextColor(15, 23, 42) // Slate-900
	pdf.CellFormat(0, 8, "SANCTIONS SCREENING AUDIT TRAIL", "", 1, "C", false, 0, "")

	pdf.SetFont("Arial", "", 10)
	pdf.SetTextColor(100, 116, 139) // Slate-500
	pdf.CellFormat(0, 5, "Official Due Diligence Record", "", 1, "C", false, 0, "")
	pdf.Ln(8)

	// ----- Report Metadata (Header Box) -----
	pdf.SetFillColor(248, 250, 252) // Slate-50
	pdf.SetDrawColor(203, 213, 225) // Slate-300
	pdf.Rect(15, pdf.GetY(), 180, 22, "FD")

	pdf.SetFont("Arial", "B", 8)
	pdf.SetTextColor(71, 85, 105)

	y := pdf.GetY() + 4
	reportIDLabel := "Report ID:"
	reportIDValue := fmt.Sprintf("RXM-%d-%d", deal.ID, time.Now().Unix())
	if certPublicID != "" {
		reportIDLabel = "Certificate ID:"
		reportIDValue = certPublicID
	}
	pdf.SetXY(18, y)
	pdf.CellFormat(30, 5, reportIDLabel, "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "", 8)
	pdf.CellFormat(60, 5, reportIDValue, "", 0, "L", false, 0, "")

	pdf.SetFont("Arial", "B", 8)
	pdf.CellFormat(35, 5, "Generated On:", "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "", 8)
	pdf.CellFormat(0, 5, time.Now().UTC().Format("2006-01-02 15:04:05 UTC"), "", 1, "L", false, 0, "")

	pdf.SetXY(18, y+7)
	pdf.SetFont("Arial", "B", 8)
	pdf.CellFormat(30, 5, "Filing Firm:", "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "", 8)
	pdf.CellFormat(60, 5, clean(firm.CompanyName), "", 0, "L", false, 0, "")

	pdf.SetFont("Arial", "B", 8)
	pdf.CellFormat(35, 5, "System / Engine:", "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "", 8)
	pdf.CellFormat(0, 5, "Revoxim Global Compliance v2.1", "", 1, "L", false, 0, "")

	pdf.SetY(y + 15)
	pdf.Ln(4)

	// ----- Executive Summary (Grid) -----
	pdf.SetFont("Arial", "B", 12)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(0, 10, "1. EXECUTIVE SUMMARY", "", 1, "L", false, 0, "")

	// Determine overall status
	hasPossible, hasMatch := false, false
	var earliest, latest time.Time
	for i, log := range screeningLogs {
		if i == 0 {
			earliest, latest = log.ScreenedAt, log.ScreenedAt
		}
		if log.ScreenedAt.Before(earliest) {
			earliest = log.ScreenedAt
		}
		if log.ScreenedAt.After(latest) {
			latest = log.ScreenedAt
		}

		overridden := false
		for _, o := range overrides {
			if o.ScreeningLogID == log.ID && o.Decision == "FALSE_POSITIVE" {
				overridden = true
				break
			}
		}
		if log.Result == "MATCH" && !overridden {
			hasMatch = true
		} else if log.Result == "POSSIBLE" && !overridden {
			hasPossible = true
		}
	}

	overallStatusText := "CLEARED FOR TRANSACTION"
	r, g, b := 16, 185, 129 // Emerald
	if hasMatch {
		overallStatusText = "BLOCKED - MATCH DETECTED"
		r, g, b = 220, 38, 38 // Red
	} else if hasPossible {
		overallStatusText = "REVIEW REQUIRED"
		r, g, b = 245, 158, 11 // Amber
	}

	// Status Banner
	pdf.SetFillColor(r, g, b)
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Arial", "B", 12)
	pdf.CellFormat(0, 10, overallStatusText, "", 1, "C", true, 0, "")

	// Two-column details
	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "", 9)

	drawRow := func(l1, v1, l2, v2 string, isZebra bool) {
		if isZebra {
			pdf.SetFillColor(248, 250, 252)
		} else {
			pdf.SetFillColor(255, 255, 255)
		}
		pdf.Rect(15, pdf.GetY(), 180, 8, "F")

		y := pdf.GetY()
		pdf.SetXY(17, y+1)
		pdf.SetFont("Arial", "B", 9)
		pdf.CellFormat(35, 6, l1, "", 0, "L", false, 0, "")
		pdf.SetFont("Arial", "", 9)
		pdf.CellFormat(55, 6, v1, "", 0, "L", false, 0, "")

		pdf.SetFont("Arial", "B", 9)
		pdf.CellFormat(35, 6, l2, "", 0, "L", false, 0, "")
		pdf.SetFont("Arial", "", 9)
		pdf.CellFormat(55, 6, v2, "", 1, "L", false, 0, "")
	}

	dateRange := "N/A"
	if len(screeningLogs) > 0 {
		dateRange = fmt.Sprintf("%s to %s", earliest.Format("02-Jan-2006"), latest.Format("02-Jan-2006"))
	}

	drawRow("Transaction Ref:", dealCode, "Screening Period:", dateRange, false)
	drawRow("Buyer:", clean(lead.ContactName), "Total Screened:", fmt.Sprintf("%d entities", len(screeningLogs)), true)

	exactMatches, possibleMatches := 0, 0
	for _, l := range screeningLogs {
		if l.Result == "MATCH" {
			exactMatches++
		}
		if l.Result == "POSSIBLE" {
			possibleMatches++
		}
	}
	drawRow("Destination:", deal.DestinationCountry, "Total Hits:", fmt.Sprintf("%d exact, %d possible", exactMatches, possibleMatches), false)
	drawRow("Deal Value:", fmt.Sprintf("%.2f %s", deal.TargetPrice, deal.TargetCurrency), "Cleared (Override):", fmt.Sprintf("%d entities", len(overrides)), true)

	pdf.Ln(6)

	// ----- Scope & Methodology -----
	pdf.SetFont("Arial", "B", 12)
	pdf.CellFormat(0, 10, "2. SCOPE & METHODOLOGY", "", 1, "L", false, 0, "")
	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(71, 85, 105)
	meth := "Screening was conducted using the Revoxim Global Compliance Engine against 8 official government watchlists: US OFAC SDN, US Trade CSL (BIS/Entity List), UK FCDO, EU FSF, UN Security Council Consolidated List, Canada SEMA, Switzerland SECO, and Australia DFAT. Fuzzy matching plus exact IMO, SWIFT/BIC, LEI, INN, OGRN, and VAT identifier indexing are applied."
	if os.Getenv("OFAC_50_TRAVERSAL_ENABLED") == "true" {
		meth += " Indirect ownership traversal (OFAC 50% Rule) was enabled for live API hits where available."
	} else {
		meth += " Multi-layer corporate ownership traversal (OFAC 50% Rule) was not enabled for direct local list checks."
	}
	pdf.MultiCell(0, 5, meth, "", "L", false)
	pdf.Ln(6)

	// ----- Detailed Alert Log (Table) -----
	pdf.SetFont("Arial", "B", 12)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(0, 10, "3. DETAILED ALERT LOG", "", 1, "L", false, 0, "")

	// Table Header
	pdf.SetFillColor(30, 41, 59) // Slate-800
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Arial", "B", 9)

	colW := []float64{45, 30, 30, 75} // Total = 180
	pdf.CellFormat(colW[0], 8, " Entity Name", "1", 0, "L", true, 0, "")
	pdf.CellFormat(colW[1], 8, " Role", "1", 0, "C", true, 0, "")
	pdf.CellFormat(colW[2], 8, " Status", "1", 0, "C", true, 0, "")
	pdf.CellFormat(colW[3], 8, " Match Details", "1", 1, "L", true, 0, "")

	// Table Body
	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "", 8)

	if len(screeningLogs) == 0 {
		pdf.CellFormat(180, 8, "No screening records found.", "1", 1, "C", false, 0, "")
	} else {
		for i, log := range screeningLogs {
			if i%2 == 0 {
				pdf.SetFillColor(255, 255, 255)
			} else {
				pdf.SetFillColor(248, 250, 252)
			}

			statusText := log.Result
			if log.Score != nil {
				statusText = fmt.Sprintf("%s (%.0f%%)", log.Result, *log.Score*100)
			}

			details := "No matches found."
			if log.Result != "CLEAR" {
				details = fmt.Sprintf("Matched: %s", log.MatchedCaption)
				var ds []string
				if log.MatchedDatasets != nil {
					json.Unmarshal(log.MatchedDatasets, &ds)
					if len(ds) > 0 {
						details += fmt.Sprintf(" | Source: %v", ds[0])
					}
				}
			}

			entName := log.EntityName
			if len(entName) > 25 {
				entName = entName[:22] + "..."
			}

			detTrunc := details
			if len(detTrunc) > 55 {
				detTrunc = detTrunc[:52] + "..."
			}

			pdf.CellFormat(colW[0], 7, " "+clean(entName), "1", 0, "L", true, 0, "")
			pdf.CellFormat(colW[1], 7, clean(log.EntityType), "1", 0, "C", true, 0, "")
			pdf.CellFormat(colW[2], 7, clean(statusText), "1", 0, "C", true, 0, "")
			pdf.CellFormat(colW[3], 7, " "+clean(detTrunc), "1", 1, "L", true, 0, "")
		}
	}
	pdf.Ln(6)

	// ----- Exceptions & Overrides (Table) -----
	if len(overrides) > 0 {
		pdf.SetFont("Arial", "B", 12)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(0, 10, "4. EXCEPTIONS & RESOLUTIONS", "", 1, "L", false, 0, "")

		pdf.SetFillColor(217, 119, 6) // Amber-600
		pdf.SetTextColor(255, 255, 255)
		pdf.SetFont("Arial", "B", 9)

		ow := []float64{40, 30, 30, 80}
		pdf.CellFormat(ow[0], 8, " Entity", "1", 0, "L", true, 0, "")
		pdf.CellFormat(ow[1], 8, " Decision", "1", 0, "C", true, 0, "")
		pdf.CellFormat(ow[2], 8, " Authorized By", "1", 0, "C", true, 0, "")
		pdf.CellFormat(ow[3], 8, " Justification", "1", 1, "L", true, 0, "")

		pdf.SetTextColor(15, 23, 42)
		pdf.SetFont("Arial", "", 8)

		for _, o := range overrides {
			entName := "Unknown"
			for _, l := range screeningLogs {
				if l.ID == o.ScreeningLogID {
					entName = l.EntityName
					break
				}
			}
			if len(entName) > 22 {
				entName = entName[:19] + "..."
			}

			authBy := "Authorized User"
			if o.User.Name != "" {
				authBy = o.User.Name
			}
			if len(authBy) > 15 {
				authBy = authBy[:12] + "..."
			}

			reason := o.Reason
			if len(reason) > 55 {
				reason = reason[:52] + "..."
			}

			pdf.CellFormat(ow[0], 7, " "+clean(entName), "1", 0, "L", false, 0, "")
			pdf.CellFormat(ow[1], 7, clean(o.Decision), "1", 0, "C", false, 0, "")
			pdf.CellFormat(ow[2], 7, clean(authBy), "1", 0, "C", false, 0, "")
			pdf.CellFormat(ow[3], 7, " "+clean(reason), "1", 1, "L", false, 0, "")
		}
		pdf.Ln(6)
	}

	// ----- UBO / OFAC 50% Rule -----
	hasUbo := false
	for _, log := range screeningLogs {
		if log.OFAC50Status != nil && *log.OFAC50Status != "" {
			hasUbo = true
			break
		}
	}

	if hasUbo {
		pdf.SetFont("Arial", "B", 12)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(0, 10, "5. ULTIMATE BENEFICIAL OWNER (UBO) ANALYSIS", "", 1, "L", false, 0, "")

		for _, log := range screeningLogs {
			if log.OFAC50Status == nil || *log.OFAC50Status == "" {
				continue
			}

			pdf.SetFont("Arial", "B", 9)
			pdf.CellFormat(0, 6, fmt.Sprintf("Entity Subject: %s", clean(log.EntityName)), "", 1, "L", false, 0, "")
			pdf.SetFont("Arial", "", 9)

			if *log.OFAC50Status == "CLEAR" {
				pdf.CellFormat(0, 5, "Result: No sanctioned beneficial owners found holding >= 50% aggregate stake.", "", 1, "L", false, 0, "")
			} else if *log.OFAC50Status == "OFAC50_MATCH" {
				pdf.SetTextColor(220, 38, 38)
				pdf.CellFormat(0, 5, "Result: WARNING - OFAC 50% Rule Threshold Met", "", 1, "L", false, 0, "")
				pdf.SetTextColor(15, 23, 42)
				owner := "Unknown"
				if log.OFAC50OwnerName != nil {
					owner = *log.OFAC50OwnerName
				}
				pct := 0.0
				if log.OFAC50OwnershipPct != nil {
					pct = *log.OFAC50OwnershipPct
				}
				pdf.CellFormat(0, 5, fmt.Sprintf("Sanctioned Owner Identified: %s (%.2f%%)", clean(owner), pct), "", 1, "L", false, 0, "")
			}
			pdf.Ln(2)
		}
		pdf.Ln(4)
	}

	// ----- Behavioral Risk Analysis -----
	if len(redFlags) > 0 {
		pdf.SetFont("Arial", "B", 12)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(0, 10, "6. BEHAVIORAL RISK ANALYSIS", "", 1, "L", false, 0, "")

		for _, rf := range redFlags {
			pdf.SetFont("Arial", "B", 9)
			pdf.SetTextColor(220, 38, 38)
			pdf.CellFormat(0, 6, fmt.Sprintf("[%s] %s (%s Priority)", clean(rf.PatternCode), clean(rf.PatternName), clean(rf.Severity)), "", 1, "L", false, 0, "")

			pdf.SetTextColor(71, 85, 105)
			pdf.SetFont("Arial", "", 9)
			pdf.MultiCell(0, 5, clean(rf.Explanation), "", "L", false)

			pdf.SetTextColor(15, 23, 42)
			pdf.SetFont("Arial", "B", 9)
			pdf.CellFormat(14, 5, "Action:", "", 0, "L", false, 0, "")
			pdf.SetFont("Arial", "", 9)
			pdf.MultiCell(0, 5, clean(rf.ActionRequired), "", "L", false)
			pdf.Ln(3)
		}
		pdf.Ln(4)
	}

	// ----- Declaration and Signatures -----
	if pdf.GetY() > 220 {
		pdf.AddPage()
	}

	pdf.SetFont("Arial", "B", 12)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(0, 10, "DECLARATION", "", 1, "L", false, 0, "")

	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(71, 85, 105)
	decl := fmt.Sprintf("This certificate documents the sanctions screening due diligence conducted by %s for the above-referenced transaction. Records are cryptographically hashed (SHA-256) and maintained in compliance with applicable export control regulations. This electronic document is generated automatically from system logs and serves as a formal audit artifact.", clean(firm.CompanyName))
	pdf.MultiCell(0, 5, decl, "", "L", false)
	if certPublicID != "" {
		pdf.Ln(3)
		pdf.SetFont("Arial", "B", 8.5)
		pdf.SetTextColor(30, 41, 59)
		pdf.CellFormat(0, 5, fmt.Sprintf("Certificate ID: %s  |  Verify SHA-256 at: /api/public/verify/cert/%s", certPublicID, certPublicID), "", 1, "L", false, 0, "")
	}
	pdf.Ln(10)

	pdf.SetTextColor(15, 23, 42)
	pdf.Ln(4)

	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(80, 5, "Compliance Officer Review:", "", 0, "L", false, 0, "")
	pdf.SetX(110)
	pdf.CellFormat(80, 5, "Date of Approval:", "", 1, "L", false, 0, "")

	pdf.CellFormat(80, 15, "", "B", 0, "L", false, 0, "")
	pdf.SetX(110)
	pdf.CellFormat(80, 15, "", "B", 1, "L", false, 0, "")

	pdf.SetFont("Arial", "", 8)
	pdf.CellFormat(80, 5, "Signature", "", 0, "L", false, 0, "")
	pdf.SetX(110)
	pdf.CellFormat(80, 5, "DD/MM/YYYY", "", 1, "L", false, 0, "")

	var buf bytes.Buffer
	err := pdf.Output(&buf)
	if err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}
