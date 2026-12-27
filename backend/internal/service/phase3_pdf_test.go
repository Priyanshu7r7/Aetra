package service

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"exim-backend/internal/config"
	"exim-backend/internal/database"
	"exim-backend/internal/repository"
)

func TestPhase3_PDFGenerationAndInspection(t *testing.T) {
	cfg := config.Load()
	db := database.Connect(cfg)

	docRepo := repository.NewGeneratedDocRepository(db)
	firmRepo := repository.NewFirmRepository(db)
	leadRepo := repository.NewLeadRepository(db)
	shipmentRepo := repository.NewShipmentRepository(db)

	leadSvc := NewLeadService(leadRepo, firmRepo, nil, nil, nil, nil, shipmentRepo, nil, nil)
	docService := NewGeneratedDocService(docRepo, leadRepo, firmRepo, leadSvc)

	userID := uint(5) // test1@gmail.com
	productID := uint(44)
	shipment1ID := uint(23)
	shipment2ID := uint(24)

	testCases := []struct {
		name        string
		docType     string
		shipmentID  uint
		expectedVal string
		expectedQty string
	}{
		{"Shipment 1 Commercial Invoice", "CommercialInvoice", shipment1ID, "24000.00", "50000"},
		{"Shipment 1 Bill of Exchange", "BillOfExchange", shipment1ID, "24000.00", "50000"},
		{"Shipment 1 Bank Cover Letter", "BankCoverLetter", shipment1ID, "24000.00", "50000"},
		{"Shipment 2 Commercial Invoice", "CommercialInvoice", shipment2ID, "4800.00", "10000"},
		{"Shipment 2 Bill of Exchange", "BillOfExchange", shipment2ID, "4800.00", "10000"},
		{"Shipment 2 Bank Cover Letter", "BankCoverLetter", shipment2ID, "4800.00", "10000"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			extraData := map[string]string{
				"shipment_id": fmt.Sprintf("%d", tc.shipmentID),
				"tenor": "At Sight",
				"lc_number": "LC-2026-DXB-901",
				"bl_number": "MEDU99887766",
				"bl_date": "2026-11-28",
				"vessel_name": "MSC GÜLSÜN",
				"actual_ship_date": "2026-11-28",
			}

			doc, err := docService.GenerateDocument(userID, productID, tc.docType, extraData)
			if err != nil {
				t.Fatalf("Failed to generate %s: %v", tc.name, err)
			}

			pdfBytes, docNum, err := docService.GeneratePDF(userID, doc.ID)
			if err != nil {
				t.Fatalf("Failed to generate PDF for %s: %v", tc.name, err)
			}

			if len(pdfBytes) < 500 {
				t.Fatalf("PDF byte slice suspiciously small (%d bytes) for %s", len(pdfBytes), tc.name)
			}

			tmpPdf := fmt.Sprintf("/tmp/test_%s_%d.pdf", tc.docType, tc.shipmentID)
			if err := os.WriteFile(tmpPdf, pdfBytes, 0644); err != nil {
				t.Fatalf("Failed to write tmp PDF: %v", err)
			}
			defer os.Remove(tmpPdf)

			cmd := exec.Command("pdftotext", tmpPdf, "-")
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("pdftotext failed on %s: %v", tmpPdf, err)
			}
			text := string(out)

			// Clean whitespace for search
			cleanText := strings.ReplaceAll(text, ",", "")

			if !strings.Contains(cleanText, tc.expectedVal) {
				t.Errorf("[%s] PDF text does not contain expected value %s! Extracted text excerpt: \n%s",
					tc.name, tc.expectedVal, text[:min(len(text), 400)])
			}

			t.Logf(" Verified %s: PDF (%s, %d bytes) successfully rendered and contains %s!",
				tc.name, docNum, len(pdfBytes), tc.expectedVal)
		})
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
