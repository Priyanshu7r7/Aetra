package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"

	"exim-backend/internal/models"

	"github.com/go-pdf/fpdf"
)

// RenderComplianceCertificatePDF generates an A4 PDF certificate detailing sanctions screening due diligence.
func RenderComplianceCertificatePDF(
	deal models.LeadProduct,
	lead models.Lead,
	firm models.FirmProfile,
	screeningLogs []models.SanctionsScreeningLog,
	overrides []models.SanctionsOverride,
	redFlags []RedFlag,
) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.AddUTF8Font("Inter", "", "internal/pdfgen/fonts/Inter-Regular.ttf")
	pdf.AddUTF8Font("Inter", "B", "internal/pdfgen/fonts/Inter-Bold.ttf")
	pdf.AddUTF8Font("Inter", "I", "internal/pdfgen/fonts/Inter-Italic.ttf")

	pdf.SetMargins(15, 15, 15)
	pdf.SetAutoPageBreak(true, 15)

	// Ensure page numbers are available
	pdf.AliasNbPages("")

	// Header and Footer
	pdf.SetHeaderFunc(func() {
		// Header logic
		if pdf.PageNo() > 1 {
			pdf.SetFont("Inter", "B", 10)
			pdf.SetTextColor(50, 50, 50)
			pdf.CellFormat(0, 10, "TRADE COMPLIANCE CERTIFICATE", "", 0, "R", false, 0, "")
			pdf.Ln(10)
			pdf.Line(15, 20, 195, 20)
			pdf.Ln(5)
		}
	})

	pdf.SetFooterFunc(func() {
		pdf.SetY(-15)
		pdf.SetFont("Inter", "", 8)
		pdf.SetTextColor(128, 128, 128)
		ref := deal.ProductName
		if deal.ID != 0 {
			ref = fmt.Sprintf("DEAL-%d", deal.ID)
		}
		footerText := fmt.Sprintf("Aetra Compliance Certificate — %s — Page %d of {nb}", ref, pdf.PageNo())
		pdf.CellFormat(0, 10, footerText, "", 0, "C", false, 0, "")
	})

	pdf.AddPage()

	// PAGE 1 HEADER
	// Firm Logo
	if firm.CompanyLogoPath != "" {
		// Attempt to load logo - if it fails silently, we just continue without it
		pdf.ImageOptions(firm.CompanyLogoPath, 15, 15, 0, 15, false, fpdf.ImageOptions{ReadDpi: true}, 0, "")
	}

	pdf.SetY(35)
	pdf.SetFont("Inter", "B", 20)
	pdf.SetTextColor(30, 41, 59) // Slate-800
	pdf.CellFormat(0, 10, "TRADE COMPLIANCE CERTIFICATE", "", 1, "C", false, 0, "")

	pdf.SetFont("Inter", "", 12)
	pdf.SetTextColor(100, 116, 139) // Slate-500
	pdf.CellFormat(0, 8, "Sanctions Screening Due Diligence Record", "", 1, "C", false, 0, "")
	pdf.Ln(10)

	// Details Grid
	pdf.SetFont("Inter", "B", 10)
	pdf.SetTextColor(71, 85, 105) // Slate-600
	pdf.CellFormat(40, 7, "Generated:", "", 0, "L", false, 0, "")
	pdf.SetFont("Inter", "", 10)
	pdf.CellFormat(0, 7, time.Now().UTC().Format("02 Jan 2006 15:04:05 UTC"), "", 1, "L", false, 0, "")

	pdf.SetFont("Inter", "B", 10)
	pdf.CellFormat(40, 7, "Firm Name:", "", 0, "L", false, 0, "")
	pdf.SetFont("Inter", "", 10)
	pdf.CellFormat(0, 7, firm.CompanyName, "", 1, "L", false, 0, "")

	pdf.SetFont("Inter", "B", 10)
	pdf.CellFormat(40, 7, "Deal Reference:", "", 0, "L", false, 0, "")
	pdf.SetFont("Inter", "", 10)
	ref := fmt.Sprintf("DEAL-%d", deal.ID)
	pdf.CellFormat(0, 7, ref, "", 1, "L", false, 0, "")

	pdf.SetFont("Inter", "B", 10)
	pdf.CellFormat(40, 7, "Product:", "", 0, "L", false, 0, "")
	pdf.SetFont("Inter", "", 10)
	pdf.CellFormat(0, 7, deal.ProductName, "", 1, "L", false, 0, "")

	pdf.SetFont("Inter", "B", 10)
	pdf.CellFormat(40, 7, "Buyer:", "", 0, "L", false, 0, "")
	pdf.SetFont("Inter", "", 10)
	pdf.CellFormat(0, 7, lead.ContactName, "", 1, "L", false, 0, "")

	pdf.SetFont("Inter", "B", 10)
	pdf.CellFormat(40, 7, "Destination:", "", 0, "L", false, 0, "")
	pdf.SetFont("Inter", "", 10)
	pdf.CellFormat(0, 7, deal.DestinationCountry, "", 1, "L", false, 0, "")

	pdf.SetFont("Inter", "B", 10)
	pdf.CellFormat(40, 7, "Deal Value:", "", 0, "L", false, 0, "")
	pdf.SetFont("Inter", "", 10)
	val := fmt.Sprintf("%.2f %s", deal.TargetPrice, deal.TargetCurrency)
	pdf.CellFormat(0, 7, val, "", 1, "L", false, 0, "")
	pdf.Ln(10)

	// Determine overall status
	hasPossible := false
	hasMatch := false
	var earliest time.Time
	var latest time.Time

	for i, log := range screeningLogs {
		if i == 0 {
			earliest = log.ScreenedAt
			latest = log.ScreenedAt
		}
		if log.ScreenedAt.Before(earliest) {
			earliest = log.ScreenedAt
		}
		if log.ScreenedAt.After(latest) {
			latest = log.ScreenedAt
		}

		// check override
		overridden := false
		for _, o := range overrides {
			if o.ScreeningLogID == log.ID {
				if o.Decision == "FALSE_POSITIVE" {
					overridden = true
				}
				break
			}
		}

		if log.Result == "MATCH" && !overridden {
			hasMatch = true
		} else if log.Result == "POSSIBLE" && !overridden {
			hasPossible = true
		}
	}

	overallStatusText := "ALL PARTIES CLEAR"
	r, g, b := 16, 185, 129 // Emerald-500
	if hasMatch {
		overallStatusText = "MATCH DETECTED"
		r, g, b = 239, 68, 68 // Red-500
	} else if hasPossible {
		overallStatusText = "REVIEW REQUIRED"
		r, g, b = 245, 158, 11 // Amber-500
	}

	// SECTION 1 — Overall Compliance Status
	pdf.SetFont("Inter", "B", 14)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(0, 10, "SECTION 1 — OVERALL COMPLIANCE STATUS", "", 1, "L", false, 0, "")

	// Status Box
	pdf.SetFillColor(r, g, b)
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Inter", "B", 16)
	pdf.CellFormat(0, 15, overallStatusText, "", 1, "C", true, 0, "")
	pdf.Ln(5)

	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Inter", "B", 10)
	pdf.CellFormat(60, 7, "Total Entities Screened:", "", 0, "L", false, 0, "")
	pdf.SetFont("Inter", "", 10)
	pdf.CellFormat(0, 7, fmt.Sprintf("%d", len(screeningLogs)), "", 1, "L", false, 0, "")

	if len(screeningLogs) > 0 {
		pdf.SetFont("Inter", "B", 10)
		pdf.CellFormat(60, 7, "Screening Period:", "", 0, "L", false, 0, "")
		pdf.SetFont("Inter", "", 10)
		pdf.CellFormat(0, 7, fmt.Sprintf("%s to %s", earliest.Format("02 Jan 2006"), latest.Format("02 Jan 2006")), "", 1, "L", false, 0, "")
	}
	pdf.Ln(10)

	// SECTION 2 — Entity Screening Results
	pdf.SetFont("Inter", "B", 14)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(0, 10, "SECTION 2 — ENTITY SCREENING RESULTS", "", 1, "L", false, 0, "")

	if len(screeningLogs) == 0 {
		pdf.SetFont("Inter", "I", 10)
		pdf.CellFormat(0, 7, "No screening records found.", "", 1, "L", false, 0, "")
	}

	for _, log := range screeningLogs {
		pdf.SetFillColor(241, 245, 249) // Slate-100
		pdf.Rect(pdf.GetX(), pdf.GetY(), 180, 8, "F")
		
		pdf.SetFont("Inter", "B", 11)
		label := log.EntityType
		pdf.CellFormat(180, 8, fmt.Sprintf(" %s", label), "", 1, "L", false, 0, "")

		pdf.SetFont("Inter", "B", 9)
		pdf.CellFormat(40, 6, "Entity Name:", "", 0, "L", false, 0, "")
		pdf.SetFont("Inter", "", 9)
		pdf.CellFormat(0, 6, log.EntityName, "", 1, "L", false, 0, "")

		pdf.SetFont("Inter", "B", 9)
		pdf.CellFormat(40, 6, "Screen Date:", "", 0, "L", false, 0, "")
		pdf.SetFont("Inter", "", 9)
		pdf.CellFormat(0, 6, log.ScreenedAt.Format("02 Jan 2006 15:04 UTC"), "", 1, "L", false, 0, "")

		pdf.SetFont("Inter", "B", 9)
		pdf.CellFormat(40, 6, "Result:", "", 0, "L", false, 0, "")
		
		var resColor []int
		resText := log.Result
		if log.Result == "CLEAR" {
			resColor = []int{16, 185, 129}
		} else if log.Result == "POSSIBLE" {
			resColor = []int{245, 158, 11}
			if log.Score != nil {
				resText = fmt.Sprintf("POSSIBLE (Score: %.0f%%)", *log.Score*100)
			} else {
				resText = "POSSIBLE"
			}
		} else {
			resColor = []int{239, 68, 68}
			if log.Score != nil {
				resText = fmt.Sprintf("MATCH (Score: %.0f%%)", *log.Score*100)
			} else {
				resText = "MATCH"
			}
		}
		
		pdf.SetTextColor(resColor[0], resColor[1], resColor[2])
		pdf.SetFont("Inter", "B", 9)
		pdf.CellFormat(0, 6, resText, "", 1, "L", false, 0, "")
		pdf.SetTextColor(15, 23, 42) // Reset

		if log.Result != "CLEAR" {
			pdf.SetFont("Inter", "B", 9)
			pdf.CellFormat(40, 6, "Matched Entity:", "", 0, "L", false, 0, "")
			pdf.SetFont("Inter", "", 9)
			pdf.CellFormat(0, 6, log.MatchedCaption, "", 1, "L", false, 0, "")

			var ds []string
			if log.MatchedDatasets != nil {
				json.Unmarshal(log.MatchedDatasets, &ds)
			}
			pdf.SetFont("Inter", "B", 9)
			pdf.CellFormat(40, 6, "Datasets:", "", 0, "L", false, 0, "")
			pdf.SetFont("Inter", "", 9)
			pdf.CellFormat(0, 6, fmt.Sprintf("%v", ds), "", 1, "L", false, 0, "")

			var pg []string
			if log.MatchedPrograms != nil {
				json.Unmarshal(log.MatchedPrograms, &pg)
			}
			pdf.SetFont("Inter", "B", 9)
			pdf.CellFormat(40, 6, "Programs:", "", 0, "L", false, 0, "")
			pdf.SetFont("Inter", "", 9)
			pdf.CellFormat(0, 6, fmt.Sprintf("%v", pg), "", 1, "L", false, 0, "")
		}

		// Check for override
		var override *models.SanctionsOverride
		for _, o := range overrides {
			if o.ScreeningLogID == log.ID {
				override = &o
				break
			}
		}

		if override != nil {
			pdf.Ln(2)
			pdf.SetFillColor(254, 243, 199) // Amber-100
			pdf.Rect(pdf.GetX(), pdf.GetY(), 180, 6, "F")
			pdf.SetFont("Inter", "B", 9)
			pdf.CellFormat(180, 6, " OVERRIDE RECORD", "", 1, "L", false, 0, "")

			pdf.SetFont("Inter", "B", 9)
			pdf.CellFormat(40, 6, "Decision:", "", 0, "L", false, 0, "")
			pdf.SetFont("Inter", "", 9)
			pdf.CellFormat(0, 6, override.Decision, "", 1, "L", false, 0, "")

			pdf.SetFont("Inter", "B", 9)
			pdf.CellFormat(40, 6, "Reason:", "", 0, "L", false, 0, "")
			pdf.SetFont("Inter", "", 9)
			pdf.MultiCell(140, 6, override.Reason, "", "L", false)

			if override.ReferenceDocument != "" {
				pdf.SetFont("Inter", "B", 9)
				pdf.CellFormat(40, 6, "Reference:", "", 0, "L", false, 0, "")
				pdf.SetFont("Inter", "", 9)
				pdf.MultiCell(140, 6, override.ReferenceDocument, "", "L", false)
			}

			pdf.SetFont("Inter", "B", 9)
			pdf.CellFormat(40, 6, "Override By:", "", 0, "L", false, 0, "")
			pdf.SetFont("Inter", "", 9)
			userName := "Authorized User"
			if override.User.ID != 0 {
				userName = override.User.Name
				if userName == "" {
					userName = override.User.Email
				}
			}
			pdf.CellFormat(0, 6, fmt.Sprintf("%s on %s", userName, override.OverrideAt.Format("02 Jan 2006 15:04 UTC")), "", 1, "L", false, 0, "")
		}

		pdf.Ln(5)
	}
	pdf.Ln(5)

	// SECTION 3 — Behavioral Risk Analysis
	pdf.SetFont("Inter", "B", 14)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(0, 10, "SECTION 3 — BEHAVIORAL RISK ANALYSIS", "", 1, "L", false, 0, "")

	if len(redFlags) == 0 {
		pdf.SetFont("Inter", "", 10)
		pdf.CellFormat(0, 7, "No behavioral risk patterns detected.", "", 1, "L", false, 0, "")
	} else {
		for _, rf := range redFlags {
			pdf.SetFont("Inter", "B", 10)
			pdf.SetTextColor(220, 38, 38)
			pdf.CellFormat(0, 7, fmt.Sprintf("FLAG: %s", rf.PatternCode), "", 1, "L", false, 0, "")
			
			pdf.SetTextColor(15, 23, 42)
			pdf.SetFont("Inter", "", 9)
			pdf.MultiCell(0, 6, rf.Explanation, "", "L", false)
			
			actionText := rf.ActionRequired
			if actionText == "" {
				actionText = "No action recorded"
			}
			pdf.SetFont("Inter", "B", 9)
			pdf.CellFormat(30, 6, "Action Taken:", "", 0, "L", false, 0, "")
			pdf.SetFont("Inter", "", 9)
			pdf.MultiCell(0, 6, actionText, "", "L", false)
			pdf.Ln(4)
		}
	}
	pdf.Ln(10)

	// SECTION 4 — Declaration
	pdf.SetFont("Inter", "B", 14)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(0, 10, "SECTION 4 — DECLARATION", "", 1, "L", false, 0, "")

	pdf.SetFont("Inter", "", 9)
	decl := fmt.Sprintf("This certificate documents the sanctions screening due diligence conducted by %s for the above-referenced transaction. All screenings were performed using international sanctions data from OFAC, EU, UN, and HMT. Records are timestamped and maintained in compliance with applicable export control regulations. This document may be presented to regulatory authorities as evidence of a good-faith compliance program.", firm.CompanyName)
	pdf.MultiCell(0, 6, decl, "", "L", false)
	pdf.Ln(15)

	// Signatures
	pdf.SetFont("Inter", "B", 10)
	pdf.CellFormat(40, 6, "Authorized by:", "", 0, "L", false, 0, "")
	pdf.SetFont("Inter", "", 10)
	pdf.CellFormat(60, 6, "________________________", "", 1, "L", false, 0, "")
	pdf.Ln(2)

	pdf.SetFont("Inter", "B", 10)
	pdf.CellFormat(40, 6, "Date:", "", 0, "L", false, 0, "")
	pdf.SetFont("Inter", "", 10)
	pdf.CellFormat(60, 6, time.Now().UTC().Format("02 Jan 2006"), "", 1, "L", false, 0, "")
	pdf.Ln(2)

	pdf.SetFont("Inter", "B", 10)
	pdf.CellFormat(40, 6, "Firm:", "", 0, "L", false, 0, "")
	pdf.SetFont("Inter", "", 10)
	pdf.CellFormat(60, 6, firm.CompanyName, "", 1, "L", false, 0, "")

	var buf bytes.Buffer
	err := pdf.Output(&buf)
	if err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}
