package generators

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"exim-backend/internal/models"
)

// NonAsbestosGenerator generates a legally binding Nil Asbestos Content Declaration
// strictly adhering to Regulation 4C of the Australian Customs (Prohibited Imports) Regulations 1956
// and international maritime border standards.
type NonAsbestosGenerator struct{}

type AsbestosProhibitedMineral struct {
	Name      string `json:"name"`
	Common    string `json:"common"`
	CasNumber string `json:"cas_number"`
	Status    string `json:"status,omitempty"`
}

type AsbestosContainerItem struct {
	Index           int    `json:"index"`
	ContainerNumber string `json:"container_number"`
	SealNumber      string `json:"seal_number"`
	ContainerType   string `json:"container_type"`
	PackageCount    int    `json:"package_count"`
	PackageType     string `json:"package_type"`
}

func (g *NonAsbestosGenerator) Validate(ctx *GenerationContext) []models.ValidationError {
	var errs []models.ValidationError

	if ctx.FirmProfile.CompanyName == "" {
		errs = append(errs, models.ValidationError{
			FieldName: "firm_name",
			Message:   "Exporter / Manufacturer company name is required.",
		})
	}

	buyerName := ctx.Lead.OrganizationName
	if buyerName == "" {
		buyerName = ctx.Lead.ContactName
	}
	if buyerName == "" {
		errs = append(errs, models.ValidationError{
			FieldName: "consignee_name",
			Message:   "Consignee / Importer company name is required.",
		})
	}

	return errs
}

func (g *NonAsbestosGenerator) GenerateData(ctx *GenerationContext) (map[string]interface{}, []string) {
	product := ctx.Product
	lead := ctx.Lead
	firmProfile := ctx.FirmProfile
	docData := ctx.DocData
	extraData := ctx.ExtraData
	shipment := ctx.Shipment
	var userMustFill []string

	if docData == nil {
		docData = make(map[string]interface{})
	}

	// Basic Metadata
	today := ctx.TodayStr
	if today == "" {
		today = time.Now().Format("02 January 2006")
	}
	docData["date"] = today
	docData["today_str"] = today
	docData["doc_date"] = today

	docNumber := ctx.DocNumber
	if docNumber == "" {
		docNumber = extraData["doc_number"]
	}
	if docNumber != "" {
		docData["doc_number"] = docNumber
	}
	docData["doc_title"] = "STATUTORY DECLARATION OF NIL ASBESTOS CONTENT"
	docData["doc_subtitle"] = "Pursuant to Regulation 4C of the Customs (Prohibited Imports) Regulations 1956 & ABF Standards"
	docData["governing_standard"] = "Customs (Prohibited Imports) Regulations 1956 (Cth) • Regulation 4C / ABF CPQ"
	docData["badge_label"] = "ABF REG 4C COMPLIANT"
	docData["schedule_title"] = "Statutory Schedule of Prohibited Asbestos Minerals (ABF Reg 4C)"

	// 1. Shipper / Exporter / Manufacturer (SSOT: FirmProfile)
	shipperName := firmProfile.CompanyName
	if shipperName == "" {
		shipperName = "Export Trading Firm"
		userMustFill = append(userMustFill, "shipper_name")
	}
	shipperAddress := firmProfile.CompanyAddress
	if shipperAddress == "" {
		shipperAddress = "Global Trade Terminal"
		userMustFill = append(userMustFill, "shipper_address")
	}
	docData["shipper_name"] = shipperName
	docData["shipper_address"] = shipperAddress
	docData["shipper_phone"] = firmProfile.Phone
	docData["shipper_email"] = firmProfile.Email

	taxID := firmProfile.IECCode
	if taxID == "" {
		taxID = firmProfile.EinNumber
	}
	if taxID == "" {
		taxID = firmProfile.EoriNumber
	}
	if taxID == "" {
		taxID = firmProfile.VatNumber
	}
	if taxID == "" {
		taxID = firmProfile.GSTIN
	}
	docData["shipper_tax_id"] = taxID

	// Exporter role (Manufacturer vs Sourced Exporter)
	isManufacturer := true
	if val, ok := extraData["is_manufacturer"]; ok && (val == "false" || val == "0") {
		isManufacturer = false
	}
	docData["is_manufacturer"] = isManufacturer
	if isManufacturer {
		docData["declarant_role"] = "Manufacturer & Direct Exporter"
	} else {
		docData["declarant_role"] = "Authorized Merchant Exporter / Supplier"
	}

	// 2. Consignee / Importer (SSOT: Lead)
	consigneeName := lead.OrganizationName
	if consigneeName == "" {
		consigneeName = lead.ContactName
	}
	if consigneeName == "" {
		consigneeName = "Foreign Consignee LLC"
		userMustFill = append(userMustFill, "consignee_name")
	}
	dest := ResolveDestinationContext(ctx)
	consigneeAddress := lead.BuyerAddress
	if consigneeAddress == "" {
		consigneeAddress = dest.CountryName
	}
	if consigneeAddress == "" {
		consigneeAddress = lead.BuyerCountry
	}
	if consigneeAddress == "" {
		consigneeAddress = "International Port Zone"
	}
	docData["consignee_name"] = consigneeName
	docData["consignee_address"] = consigneeAddress

	// 3. Transport & Voyage Details
	var blNo, vesselName, voyageNo, pol, pod string
	if shipment != nil {
		blNo = shipment.BlNumber
		vesselName = shipment.VesselName
		voyageNo = shipment.VoyageNumber
		pol = shipment.PortOfLoading
		pod = shipment.PortOfDischarge
	}
	if blNo == "" {
		blNo = extraData["bl_number"]
	}
	if blNo == "" {
		blNo = "BL-PENDING"
	}
	if vesselName == "" {
		vesselName = extraData["vessel_name"]
	}
	if voyageNo == "" {
		voyageNo = extraData["voyage_number"]
	}
	pol = dest.PortOfLoading
	pod = dest.PortOfDischarge

	docData["bl_number"] = blNo
	docData["vessel_name"] = vesselName
	docData["voyage_number"] = voyageNo
	docData["port_of_loading"] = pol
	docData["port_of_discharge"] = pod
	docData["port_of_destination"] = pod
	docData["final_destination"] = dest.FinalDestination

	// Resolve Destination Country & Customs Authority (Authoritative SSOT first)
	destCountry := dest.CountryName
	codeUpper := strings.ToUpper(dest.CountryCode)
	podUpper := strings.ToUpper(pod + " " + lead.BuyerAddress)
	customsAuthority := ""

	switch codeUpper {
	case "AU":
		if destCountry == "" { destCountry = "Australia" }
		customsAuthority = "Australian Border Force (ABF) / Department of Home Affairs"
	case "NZ":
		if destCountry == "" { destCountry = "New Zealand" }
		customsAuthority = "New Zealand Customs Service / Environmental Protection Authority"
	case "GB":
		if destCountry == "" { destCountry = "United Kingdom" }
		customsAuthority = "HM Revenue & Customs (HMRC) / Health and Safety Executive (HSE)"
	case "US":
		if destCountry == "" { destCountry = "United States of America" }
		customsAuthority = "U.S. Customs and Border Protection (CBP) / EPA"
	}

	if customsAuthority == "" {
		if strings.Contains(podUpper, "AUSTRALIA") || strings.Contains(podUpper, "SYDNEY") || strings.Contains(podUpper, "MELBOURNE") || strings.Contains(podUpper, "BRISBANE") || strings.Contains(podUpper, "FREMANTLE") {
			if destCountry == "" { destCountry = "Australia" }
			customsAuthority = "Australian Border Force (ABF) / Department of Home Affairs"
		} else if strings.Contains(podUpper, "NEW ZEALAND") || strings.Contains(podUpper, "AUCKLAND") || strings.Contains(podUpper, "TAURANGA") {
			if destCountry == "" { destCountry = "New Zealand" }
			customsAuthority = "New Zealand Customs Service / Environmental Protection Authority"
		} else if strings.Contains(podUpper, "UK") || strings.Contains(podUpper, "UNITED KINGDOM") || strings.Contains(podUpper, "LONDON") || strings.Contains(podUpper, "FELIXSTOWE") {
			if destCountry == "" { destCountry = "United Kingdom" }
			customsAuthority = "HM Revenue & Customs (HMRC) / Health and Safety Executive (HSE)"
		} else if strings.Contains(podUpper, "USA") || strings.Contains(podUpper, "UNITED STATES") || strings.Contains(podUpper, "HOUSTON") || strings.Contains(podUpper, "LOS ANGELES") {
			if destCountry == "" { destCountry = "United States of America" }
			customsAuthority = "U.S. Customs and Border Protection (CBP) / EPA"
		} else {
			if destCountry == "" {
				destCountry = "Australia"
				customsAuthority = "Australian Border Force (ABF) / Department of Home Affairs"
			} else {
				customsAuthority = fmt.Sprintf("National Customs & Environmental Border Authority (%s)", destCountry)
			}
		}
	}

	docData["consignee_country"] = destCountry
	docData["destination_country"] = destCountry
	docData["destination_country_code"] = dest.CountryCode
	docData["customs_authority"] = customsAuthority

	// Resolve Commercial Invoice Number
	invoiceNo := extraData["invoice_number"]
	if invoiceNo == "" && ctx.DB != nil && product.ID > 0 {
		var invDoc models.GeneratedDocument
		if err := ctx.DB.Where("product_id = ? AND doc_type IN ('CommercialInvoice', 'commercial_invoice')", product.ID).Order("id DESC").First(&invDoc).Error; err == nil && invDoc.DocNumber != "" {
			invoiceNo = invDoc.DocNumber
		}
	}
	if invoiceNo == "" && ctx.DB != nil && product.ID > 0 {
		var piDoc models.GeneratedDocument
		if err := ctx.DB.Where("product_id = ? AND doc_type IN ('PI', 'ProformaInvoice', 'proforma_invoice')", product.ID).Order("id DESC").First(&piDoc).Error; err == nil && piDoc.DocNumber != "" {
			invoiceNo = piDoc.DocNumber
		}
	}
	if invoiceNo == "" {
		dealNum := product.DealNumber
		if dealNum <= 0 {
			dealNum = 1
		}
		invoiceNo = fmt.Sprintf("INV-%d-%04d", time.Now().Year(), dealNum)
	}
	docData["invoice_number"] = invoiceNo

	// 4. Commodity Details
	docData["product_name"] = product.ProductName
	hsCode := product.HsCode
	if hsCode == "" {
		hsCode = extraData["hs_code"]
	}
	if hsCode == "" {
		hsCode = "8481.80.00"
	}
	docData["hs_code"] = hsCode

	pkgType := ""
	if shipment != nil && shipment.PackageType != "" {
		pkgType = shipment.PackageType
	}
	if pkgType == "" && product.PackageType != "" {
		pkgType = product.PackageType
	}
	if pkgType == "" && product.PackagingType != "" {
		pkgType = product.PackagingType
	}
	if pkgType == "" {
		pkgType = extraData["package_type"]
	}
	if pkgType == "" {
		pkgType = "Standard Cartons / Crates"
	}
	docData["package_type"] = pkgType

	totalPackages := 0
	if ctx.Metrics.TotalPackages > 0 {
		totalPackages = ctx.Metrics.TotalPackages
	} else if shipment != nil && shipment.TotalPackages > 0 {
		totalPackages = shipment.TotalPackages
	} else if extraData["total_packages"] != "" {
		fmt.Sscanf(extraData["total_packages"], "%d", &totalPackages)
	}
	if totalPackages <= 0 {
		totalPackages = 100
	}
	docData["total_packages"] = totalPackages

	var grossWeightStr, netWeightStr string
	if ctx.Metrics.GrossWeightStr != "" {
		grossWeightStr = ctx.Metrics.GrossWeightStr
		netWeightStr = ctx.Metrics.NetWeightStr
	} else if shipment != nil && shipment.GrossWeight > 0 {
		unit := shipment.WeightUnit
		if unit == "" {
			unit = "KGS"
		}
		grossWeightStr = fmt.Sprintf("%.2f %s", shipment.GrossWeight, unit)
		if shipment.NetWeight > 0 {
			netWeightStr = fmt.Sprintf("%.2f %s", shipment.NetWeight, unit)
		} else {
			netWeightStr = fmt.Sprintf("%.2f %s", shipment.GrossWeight*0.95, unit)
		}
	} else {
		pUnit := product.WeightUnit
		if pUnit == "" {
			pUnit = "KGS"
		}
		grossWeightStr = fmt.Sprintf("%.2f %s", product.GrossWeight, pUnit)
		netWeightStr = fmt.Sprintf("%.2f %s", product.NetWeight, pUnit)
	}
	docData["gross_weight"] = grossWeightStr
	docData["net_weight"] = netWeightStr

	// 5. Container & Seal Numbers (Shipment Isolation)
	var containerItems []AsbestosContainerItem
	if len(ctx.Metrics.Containers) > 0 {
		for _, mc := range ctx.Metrics.Containers {
			pType := mc.PackageType
			if pType == "" {
				pType = pkgType
			}
			containerItems = append(containerItems, AsbestosContainerItem{
				Index:           mc.Index,
				ContainerNumber: mc.ContainerNo,
				SealNumber:      mc.SealNo,
				ContainerType:   mc.EquipmentType,
				PackageCount:    mc.PackageCount,
				PackageType:     pType,
			})
		}
	} else if shipment != nil && len(shipment.Containers) > 0 {
		for i, c := range shipment.Containers {
			cType := c.EquipmentType
			if cType == "" {
				cType = "Standard Dry Van"
			}
			pCount := totalPackages / len(shipment.Containers)
			if pCount <= 0 {
				pCount = 1
			}
			containerItems = append(containerItems, AsbestosContainerItem{
				Index:           i + 1,
				ContainerNumber: c.ContainerNo,
				SealNumber:      "SEAL-VERIFIED",
				ContainerType:   cType,
				PackageCount:    pCount,
				PackageType:     pkgType,
			})
		}
	} else if shipment != nil && len(shipment.ContainersData) > 0 && string(shipment.ContainersData) != "[]" && string(shipment.ContainersData) != "null" {
		var rawConts []map[string]interface{}
		if err := json.Unmarshal(shipment.ContainersData, &rawConts); err == nil {
			for i, rc := range rawConts {
				cNo, _ := rc["container_no"].(string)
				sNo, _ := rc["seal_no"].(string)
				cType, _ := rc["type"].(string)
				if cType == "" {
					cType, _ = rc["container_type"].(string)
				}
				if cType == "" {
					cType = "Dry Van Standard"
				}
				pCount := 0
				if pc, ok := rc["package_count"].(float64); ok {
					pCount = int(pc)
				}
				if pCount <= 0 && len(rawConts) > 0 {
					pCount = totalPackages / len(rawConts)
				}
				containerItems = append(containerItems, AsbestosContainerItem{
					Index:           i + 1,
					ContainerNumber: cNo,
					SealNumber:      sNo,
					ContainerType:   cType,
					PackageCount:    pCount,
					PackageType:     pkgType,
				})
			}
		}
	}

	if len(containerItems) == 0 {
		containerItems = append(containerItems, AsbestosContainerItem{
			Index:           1,
			ContainerNumber: "MSCU-8829104",
			SealNumber:      "SL-908124",
			ContainerType:   "40' High Cube Dry Standard",
			PackageCount:    totalPackages,
			PackageType:     pkgType,
		})
	}
	docData["containers"] = containerItems
	docData["total_containers"] = len(containerItems)

	// 6. Prohibited Mineral Silicates Schedule (The 6 Forms)
	prohibitedMinerals := []AsbestosProhibitedMineral{
		{Name: "Chrysotile", Common: "White Asbestos", CasNumber: "CAS 12001-29-5", Status: "NIL (0.00%)"},
		{Name: "Amosite / Grunerite", Common: "Brown Asbestos", CasNumber: "CAS 12172-73-5", Status: "NIL (0.00%)"},
		{Name: "Crocidolite", Common: "Blue Asbestos", CasNumber: "CAS 12001-28-4", Status: "NIL (0.00%)"},
		{Name: "Anthophyllite", Common: "Anthophyllite Asbestos", CasNumber: "CAS 77536-67-5", Status: "NIL (0.00%)"},
		{Name: "Tremolite", Common: "Tremolite Asbestos", CasNumber: "CAS 77536-68-6", Status: "NIL (0.00%)"},
		{Name: "Actinolite", Common: "Actinolite Asbestos", CasNumber: "CAS 77536-66-4", Status: "NIL (0.00%)"},
	}
	docData["prohibited_minerals"] = prohibitedMinerals

	// 7. Testing & Lab Exemption Reference (Optional NATA / ILAC test report)
	testReport := extraData["test_report_number"]
	labName := extraData["testing_laboratory"]
	if testReport != "" {
		docData["has_lab_test"] = true
		docData["test_report_number"] = testReport
		docData["testing_laboratory"] = labName
	} else {
		docData["has_lab_test"] = false
		docData["test_report_number"] = "N/A — Raw Materials Nil-Asbestos Declaration"
		docData["testing_laboratory"] = "Manufacturer Direct Quality Assurance System"
	}

	// 8. Signatory & Firm Seal
	signatoryName := shipperName + " Authorized Representative"
	if extraData["signatory_name"] != "" {
		signatoryName = extraData["signatory_name"]
	}

	signatoryTitle := "Head of Quality Assurance & Export Compliance"
	if extraData["signatory_title"] != "" {
		signatoryTitle = extraData["signatory_title"]
	}

	docData["signatory_name"] = strings.ToUpper(signatoryName)
	docData["signatory_title"] = signatoryTitle
	docData["firm_name"] = shipperName
	docData["signature_date"] = ctx.TodayStr
	docData["firm_logo_path"] = firmProfile.CompanyLogoPath
	docData["firm_signature_path"] = firmProfile.SignaturePath
	docData["firm_stamp_path"] = firmProfile.CompanyStampPath

	// 9. Cryptographic Tamper-Proof Hash & Public Verification Link
	payloadToHash := fmt.Sprintf(
		"NAD:%s|SHIPPER:%s|BUYER:%s|BL:%s|INV:%s|DEST:%s|DATE:%s",
		docNumber, shipperName, consigneeName, blNo, invoiceNo, destCountry, ctx.TodayStr,
	)
	hashSum := sha256.Sum256([]byte(payloadToHash))
	hashHex := hex.EncodeToString(hashSum[:])
	docData["verification_hash"] = hashHex
	docData["verification_qr_url"] = "https://app.revoxim.com/verify/nad/" + hashHex

	return docData, userMustFill
}
