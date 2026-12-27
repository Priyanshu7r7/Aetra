package service

import (
	"bytes"
	"fmt"

	"github.com/xuri/excelize/v2"
)

// ExcelService handles generating Excel files
type ExcelService struct {
	leadService *LeadService
}

func NewExcelService(leadService *LeadService) *ExcelService {
	return &ExcelService{
		leadService: leadService,
	}
}

// GenerateDataPackExcel creates an Excel workbook containing the full data pack
func (s *ExcelService) GenerateDataPackExcel(token string) (*bytes.Buffer, error) {
	// Retrieve data pack without redacting the bank account
	dataPack, err := s.leadService.GetDataPackByToken(token, false)
	if err != nil {
		return nil, err
	}

	f := excelize.NewFile()
	defer f.Close()

	sheet := "Data Pack"
	f.SetSheetName("Sheet1", sheet)

	// Set column widths
	f.SetColWidth(sheet, "A", "A", 25)
	f.SetColWidth(sheet, "B", "B", 35)
	f.SetColWidth(sheet, "C", "C", 25)
	f.SetColWidth(sheet, "D", "D", 35)

	// Define styles
	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 14, Color: "#ffffff"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#2a2a2a"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	categoryStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 12, Color: "#000000"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#e2efda"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
	})
	labelStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true},
	})
	valueStyle, _ := f.NewStyle(&excelize.Style{
		Alignment: &excelize.Alignment{WrapText: true},
	})

	// Add Header
	f.MergeCell(sheet, "A1", "D1")
	f.SetCellValue(sheet, "A1", "SHIPMENT DATA PACK - POWERED BY REVOXIM")
	f.SetCellStyle(sheet, "A1", "D1", headerStyle)
	f.SetRowHeight(sheet, 1, 30)

	currentRow := 3

	// Helper to add a category header
	addCategory := func(title string) {
		f.MergeCell(sheet, fmt.Sprintf("A%d", currentRow), fmt.Sprintf("D%d", currentRow))
		f.SetCellValue(sheet, fmt.Sprintf("A%d", currentRow), title)
		f.SetCellStyle(sheet, fmt.Sprintf("A%d", currentRow), fmt.Sprintf("D%d", currentRow), categoryStyle)
		currentRow++
	}

	// Helper to add key-value pairs
	addField := func(label1 string, value1 any, label2 string, value2 any) {
		f.SetCellValue(sheet, fmt.Sprintf("A%d", currentRow), label1)
		f.SetCellStyle(sheet, fmt.Sprintf("A%d", currentRow), fmt.Sprintf("A%d", currentRow), labelStyle)
		f.SetCellValue(sheet, fmt.Sprintf("B%d", currentRow), value1)
		f.SetCellStyle(sheet, fmt.Sprintf("B%d", currentRow), fmt.Sprintf("B%d", currentRow), valueStyle)

		if label2 != "" {
			f.SetCellValue(sheet, fmt.Sprintf("C%d", currentRow), label2)
			f.SetCellStyle(sheet, fmt.Sprintf("C%d", currentRow), fmt.Sprintf("C%d", currentRow), labelStyle)
			f.SetCellValue(sheet, fmt.Sprintf("D%d", currentRow), value2)
			f.SetCellStyle(sheet, fmt.Sprintf("D%d", currentRow), fmt.Sprintf("D%d", currentRow), valueStyle)
		}
		currentRow++
	}

	// 1. Shipper
	addCategory("1. Shipper (Exporter) Details")
	addField("Company Name:", dataPack.CompanyName, "IEC Code:", dataPack.IECCode)
	addField("Address:", dataPack.CompanyAddress, "GSTIN:", dataPack.GSTIN)
	addField("AD Code:", dataPack.ADCode, "Bank Name:", dataPack.BankName)
	addField("Bank Account No:", dataPack.BankAccountNo, "Bank SWIFT:", dataPack.BankSWIFT)
	currentRow++

	// 2. Buyer
	addCategory("2. Consignee (Buyer) Details")
	addField("Buyer Name:", dataPack.BuyerName, "Email:", dataPack.BuyerEmail)
	addField("Address:", dataPack.BuyerAddress, "Phone:", dataPack.BuyerPhone)
	currentRow++

	// 3. Commercial Terms
	addCategory("3. Commercial Terms")
	addField("Product Name:", dataPack.ProductName, "HS Code:", dataPack.HsCode)
	addField("Quantity:", dataPack.Quantity, "Unit:", dataPack.QuantityUnit)
	addField("Unit Price:", dataPack.UnitPrice, "Currency:", dataPack.Currency)
	addField("Incoterm:", dataPack.Incoterm, "Payment Method:", dataPack.PaymentMethod)
	addField("Packaging Type:", dataPack.PackagingType, "", "")
	currentRow++

	// 4. Route
	addCategory("4. Route & Logistics")
	addField("Origin Country:", dataPack.OriginCountry, "Destination Country:", dataPack.DestinationCountry)
	addField("Loading Port:", dataPack.LoadingPort, "Destination Port:", dataPack.DestinationPort)
	currentRow++

	// 5. Shipment
	addCategory("5. Shipment Details")
	addField("Vessel Name:", dataPack.VesselName, "Voyage Number:", dataPack.VoyageNumber)
	addField("Container Number:", dataPack.ContainerNumber, "Container Type:", dataPack.ContainerType)
	addField("Seal No:", dataPack.SealNo, "BL/AWB Number:", dataPack.BlAwbNumber)
	currentRow++

	// 6. Specs
	addCategory("6. Cargo Specifications")
	addField("Gross Weight:", dataPack.GrossWeight, "Net Weight:", dataPack.NetWeight)
	addField("Weight Unit:", dataPack.WeightUnit, "CBM:", dataPack.Cbm)
	addField("Total Packages:", dataPack.TotalPackages, "Package Type:", dataPack.PackageType)
	addField("Shipping Marks:", dataPack.ShippingMarks, "Dimensions:", dataPack.Dimensions)
	currentRow++

	// 7. Notify Party
	addCategory("7. Notify Party & Finance")
	addField("Notify Party Name:", dataPack.NotifyPartyName, "Notify Party Bank:", dataPack.NotifyPartyBank)
	addField("Notify Party Address:", dataPack.NotifyPartyAddress, "", "")

	// Write to buffer
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return &buf, nil
}
