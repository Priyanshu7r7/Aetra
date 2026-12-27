package service

import (
	"bytes"
	"compress/zlib"
	"io"
	"strings"
	"testing"
	"time"

	"exim-backend/internal/models"
)

func extractPDFTextStreams(t *testing.T, pdfBytes []byte) string {
	t.Helper()
	var out strings.Builder
	data := pdfBytes
	for {
		idx := bytes.Index(data, []byte("stream\n"))
		if idx == -1 {
			break
		}
		start := idx + len("stream\n")
		end := bytes.Index(data[start:], []byte("\nendstream"))
		if end == -1 {
			break
		}
		chunk := data[start : start+end]
		if zr, err := zlib.NewReader(bytes.NewReader(chunk)); err == nil {
			decoded, _ := io.ReadAll(zr)
			_ = zr.Close()
			out.Write(decoded)
			out.WriteByte('\n')
		}
		data = data[start+end+len("\nendstream"):]
	}
	return out.String()
}

func TestRenderComplianceCertificatePDFWithID_EmbedsIDAndRespectsOFACEnv(t *testing.T) {
	deal := models.LeadProduct{ID: 42, ProductName: "Basmati Rice", DestinationCountry: "AE", TargetPrice: 10000, TargetCurrency: "USD"}
	lead := models.Lead{ContactName: "Acme Buyer"}
	firm := models.FirmProfile{CompanyName: "Revoxim Test Exports"}
	logs := []models.SanctionsScreeningLog{{
		ID: 1, EntityName: "Acme Buyer", EntityType: "BUYER", Result: "CLEAR", ScreenedAt: time.Now().UTC(),
	}}
	certID := "cert_0123456789abcdef01234567"

	redFlags := []RedFlag{{
		PatternCode:    "RF004",
		PatternName:    "Ocean Vessel — Add MMSI or Check Flag Manually",
		Severity:       "MEDIUM",
		Explanation:    "Check vessel registry — shadows fleets use Palau/Cameroon.",
		ActionRequired: "Verify ‘MV TEST’ manually.",
	}}

	// Exact "TRUE" (uppercase) must NOT claim OFAC 50% traversal was enabled (matches ofac50_traversal_service.go)
	t.Setenv("OFAC_50_TRAVERSAL_ENABLED", "TRUE")
	pdfOff, err := RenderComplianceCertificatePDFWithID(certID, deal, lead, firm, logs, nil, redFlags)
	if err != nil {
		t.Fatalf("render PDF (TRUE): %v", err)
	}
	if !bytes.HasPrefix(pdfOff, []byte("%PDF-")) {
		t.Fatalf("expected valid PDF header, got %q", pdfOff[:min(8, len(pdfOff))])
	}
	textOff := extractPDFTextStreams(t, pdfOff)
	if strings.Contains(textOff, "â€") || !strings.Contains(textOff, "Ocean Vessel - Add MMSI or Check Flag Manually") {
		t.Fatalf("expected UTF-8 em-dash converted cleanly without mojibake")
	}
	if strings.Count(textOff, certID) < 2 {
		t.Fatalf("expected certID %s embedded in header AND declaration (found %d times; hasVerify=%v; textLen=%d; sample=%q)", certID, strings.Count(textOff, certID), strings.Contains(textOff, "/api/public/verify/cert/"), len(textOff), textOff[max(0, len(textOff)-300):])
	}
	if !strings.Contains(textOff, "/api/public/verify/cert/"+certID) {
		t.Fatalf("expected verify path in PDF text")
	}
	if !strings.Contains(textOff, "was not enabled for direct local list checks") {
		t.Fatalf("expected OFAC 50%% disabled disclosure when env is uppercase TRUE")
	}
	if strings.Contains(textOff, "timestamped") {
		t.Fatalf("PDF must not falsely claim timestamped when HASH_ONLY")
	}

	// Exact "true" (lowercase) claims OFAC 50% traversal enabled
	t.Setenv("OFAC_50_TRAVERSAL_ENABLED", "true")
	pdfOn, err := RenderComplianceCertificatePDFWithID(certID, deal, lead, firm, logs, nil, nil)
	if err != nil {
		t.Fatalf("render PDF (true): %v", err)
	}
	textOn := extractPDFTextStreams(t, pdfOn)
	if !strings.Contains(textOn, "was enabled for live API hits where available") {
		t.Fatalf("expected OFAC 50%% enabled disclosure when env is exact lowercase true")
	}
}
