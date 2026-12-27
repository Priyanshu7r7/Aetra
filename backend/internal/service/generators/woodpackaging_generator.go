package generators

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"exim-backend/internal/models"
)

type WoodPackagingGenerator struct{}

type PackagingContainerItem struct {
	Index           int    `json:"index"`
	ContainerNumber string `json:"container_number"`
	SealNumber      string `json:"seal_number"`
	ContainerType   string `json:"container_type"`
	PackageCount    int    `json:"package_count"`
	PackageType     string `json:"package_type"`
}

func (g *WoodPackagingGenerator) Validate(ctx *GenerationContext) []models.ValidationError {
	var errs []models.ValidationError

	if ctx.FirmProfile.CompanyName == "" {
		errs = append(errs, models.ValidationError{
			FieldName: "firm_name",
			Message:   "Exporter / Shipper company name is required.",
		})
	}

	buyerName := ctx.Lead.OrganizationName
	if buyerName == "" {
		buyerName = ctx.Lead.ContactName
	}
	if buyerName == "" {
		errs = append(errs, models.ValidationError{
			FieldName: "consignee_name",
			Message:   "Consignee / Buyer company name is required.",
		})
	}

	return errs
}

func (g *WoodPackagingGenerator) GenerateData(ctx *GenerationContext) (map[string]interface{}, []string) {
	product := ctx.Product
	lead := ctx.Lead
	firmProfile := ctx.FirmProfile
	docData := ctx.DocData
	extraData := ctx.ExtraData
	shipment := ctx.Shipment
	var userMustFill []string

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
	docData["doc_title"] = "ISPM-15 WOOD PACKAGING & BIOSECURITY PACKING DECLARATION"
	docData["doc_subtitle"] = "Phytosanitary & Plant Quarantine Compliance Statement (IPPC ISPM-15 / DAFF / USDA APHIS / EU 2016/2031)"
	docData["governing_standard"] = "International Standards for Phytosanitary Measures No. 15 (ISPM-15) • IPPC / FAO"

	// 1. Shipper / Exporter (SSOT: FirmProfile)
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

	// 2. Consignee / Importer (SSOT: Lead)
	consigneeName := lead.OrganizationName
	if consigneeName == "" {
		consigneeName = lead.ContactName
	}
	if consigneeName == "" {
		consigneeName = "Foreign Consignee LLC"
		userMustFill = append(userMustFill, "consignee_name")
	}
	consigneeAddress := lead.BuyerAddress
	if consigneeAddress == "" {
		consigneeAddress = lead.BuyerCountry
	}
	if consigneeAddress == "" {
		consigneeAddress = "International Port Zone"
	}
	docData["consignee_name"] = consigneeName
	docData["consignee_address"] = consigneeAddress

	// 3. Transport & Voyage Details
	var blNo, vesselName, voyageNo, pol, pod, carrierName string
	if shipment != nil {
		blNo = shipment.BlNumber
		vesselName = shipment.VesselName
		voyageNo = shipment.VoyageNumber
		carrierName = resolveCarrierName(shipment.CarrierScac, extraData["carrier_name"])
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
	if carrierName == "" {
		carrierName = extraData["carrier_name"]
	}
	dest := ResolveDestinationContext(ctx)
	pol = dest.PortOfLoading
	pod = dest.PortOfDischarge

	docData["bl_number"] = blNo
	docData["vessel_name"] = vesselName
	docData["voyage_number"] = voyageNo
	docData["carrier_name"] = carrierName
	docData["port_of_loading"] = pol
	docData["port_of_discharge"] = pod
	docData["port_of_destination"] = pod
	docData["final_destination"] = dest.FinalDestination

	// Resolve Realistic Destination Country & Quarantine Authority (SSOT first, port keywords second)
	destCountry := dest.CountryName
	quarantineAuthority := ""
	codeUpper := strings.ToUpper(dest.CountryCode)
	podUpper := strings.ToUpper(pod + " " + lead.BuyerAddress)

	switch codeUpper {
	case "AU":
		if destCountry == "" { destCountry = "Australia" }
		quarantineAuthority = "Department of Agriculture, Fisheries and Forestry (DAFF / BICON)"
	case "NZ":
		if destCountry == "" { destCountry = "New Zealand" }
		quarantineAuthority = "Ministry for Primary Industries (MPI Biosecurity New Zealand)"
	case "US":
		if destCountry == "" { destCountry = "United States of America" }
		quarantineAuthority = "USDA Animal and Plant Health Inspection Service (APHIS) / US CBP"
	case "GB":
		if destCountry == "" { destCountry = "United Kingdom" }
		quarantineAuthority = "Department for Environment, Food & Rural Affairs (DEFRA / Plant Health)"
	case "DE", "NL", "FR", "IT", "ES", "BE", "PL", "AT", "SE", "DK", "FI", "IE", "PT", "GR", "RO", "CZ", "HU":
		quarantineAuthority = "EU Directorate-General for Health and Food Safety / National Phytosanitary Service"
	case "AE":
		if destCountry == "" { destCountry = "United Arab Emirates" }
		quarantineAuthority = "Ministry of Climate Change & Environment (MOCCAE) / Biosecurity Border Operations"
	}

	if quarantineAuthority == "" {
		if strings.Contains(podUpper, "AUSTRALIA") || strings.Contains(podUpper, "SYDNEY") || strings.Contains(podUpper, "MELBOURNE") || strings.Contains(podUpper, "BRISBANE") || strings.Contains(podUpper, "FREMANTLE") || strings.Contains(podUpper, "ADELAIDE") {
			if destCountry == "" { destCountry = "Australia" }
			quarantineAuthority = "Department of Agriculture, Fisheries and Forestry (DAFF / BICON)"
		} else if strings.Contains(podUpper, "NEW ZEALAND") || strings.Contains(podUpper, "AUCKLAND") || strings.Contains(podUpper, "TAURANGA") {
			if destCountry == "" { destCountry = "New Zealand" }
			quarantineAuthority = "Ministry for Primary Industries (MPI Biosecurity New Zealand)"
		} else if strings.Contains(podUpper, "USA") || strings.Contains(podUpper, "UNITED STATES") || strings.Contains(podUpper, "HOUSTON") || strings.Contains(podUpper, "LOS ANGELES") || strings.Contains(podUpper, "NEW YORK") || strings.Contains(podUpper, "SAVANNAH") {
			if destCountry == "" { destCountry = "United States" }
			quarantineAuthority = "USDA Animal and Plant Health Inspection Service (APHIS) / US CBP"
		} else if strings.Contains(podUpper, "UK") || strings.Contains(podUpper, "UNITED KINGDOM") || strings.Contains(podUpper, "LONDON") || strings.Contains(podUpper, "FELIXSTOWE") || strings.Contains(podUpper, "SOUTHAMPTON") {
			if destCountry == "" { destCountry = "United Kingdom" }
			quarantineAuthority = "Department for Environment, Food & Rural Affairs (DEFRA / Plant Health)"
		} else if strings.Contains(podUpper, "ROTTERDAM") || strings.Contains(podUpper, "HAMBURG") || strings.Contains(podUpper, "ANTWERP") || strings.Contains(podUpper, "GERMANY") || strings.Contains(podUpper, "NETHERLANDS") || strings.Contains(podUpper, "FRANCE") || strings.Contains(podUpper, "EUROPE") {
			if destCountry == "" { destCountry = "European Union" }
			quarantineAuthority = "EU Directorate-General for Health and Food Safety / National Phytosanitary Service"
		} else if strings.Contains(podUpper, "UAE") || strings.Contains(podUpper, "DUBAI") || strings.Contains(podUpper, "JEBEL ALI") || strings.Contains(podUpper, "ABU DHABI") || strings.Contains(podUpper, "SHARJAH") {
			if destCountry == "" { destCountry = "United Arab Emirates" }
			quarantineAuthority = "Ministry of Climate Change & Environment (MOCCAE) / Biosecurity Border Operations"
		} else {
			if destCountry == "" {
				destCountry = "Destination Customs & Biosecurity Jurisdiction"
			}
			quarantineAuthority = fmt.Sprintf("National Plant Protection Organization (NPPO) & Biosecurity Border Division (%s)", destCountry)
		}
	}

	docData["consignee_country"] = destCountry
	docData["destination_country"] = destCountry
	docData["destination_country_code"] = dest.CountryCode
	docData["quarantine_authority"] = quarantineAuthority

	// Resolve Realistic Commercial Invoice Number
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

	// 4. Commodity & Packaging Details
	docData["product_name"] = product.ProductName
	hsCode := product.HsCode
	if hsCode == "" {
		hsCode = extraData["hs_code"]
	}
	if hsCode == "" {
		hsCode = "1006.30.20"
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
		pkgType = "Standard Packaging"
	}
	docData["package_type"] = pkgType

	totalPackages := 0
	if ctx.Metrics.TotalPackages > 0 {
		totalPackages = ctx.Metrics.TotalPackages
	} else if shipment != nil && shipment.TotalPackages > 0 {
		totalPackages = shipment.TotalPackages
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
			netWeightStr = fmt.Sprintf("%.2f %s", shipment.GrossWeight*0.98, unit)
		}
	} else if shipment == nil && product.EstimatedQty > 0 {
		unit := product.EstimatedQtyUnit
		if unit == "" {
			unit = "MT"
		}
		grossWeightStr = fmt.Sprintf("%.2f %s (Est.)", product.EstimatedQty*1.02, unit)
		netWeightStr = fmt.Sprintf("%.2f %s", product.EstimatedQty, unit)
	} else {
		grossWeightStr = "As Declared on B/L"
		netWeightStr = "As Declared on Packing List"
	}
	docData["gross_weight"] = grossWeightStr
	docData["net_weight"] = netWeightStr

	// 5. Biosecurity Destination Detection ($O(1) Jurisdictional Lookup)
	destLower := strings.ToLower(pod + " " + dest.CountryName + " " + dest.CountryCode)
	isAustraliaOrNZ := strings.Contains(destLower, "australia") || strings.Contains(destLower, "sydney") ||
		strings.Contains(destLower, "melbourne") || strings.Contains(destLower, "brisbane") ||
		strings.Contains(destLower, "fremantle") || strings.Contains(destLower, "new zealand") ||
		strings.Contains(destLower, "auckland") || strings.Contains(destLower, "tauranga")
	docData["is_daff_destination"] = isAustraliaOrNZ

	// 6. Dynamic Declaration Mode ($O(1) Keyword Resolution)
	pkgLower := strings.ToLower(pkgType)
	isWoodDetected := strings.Contains(pkgLower, "wood") || strings.Contains(pkgLower, "crate") ||
		strings.Contains(pkgLower, "pallet") || strings.Contains(pkgLower, "timber") ||
		strings.Contains(pkgLower, "dunnage") || strings.Contains(pkgLower, "skid")

	mode := extraData["declaration_mode"]
	if mode == "" {
		if isWoodDetected {
			mode = "TREATED_WOOD"
		} else {
			mode = "NON_WOOD"
		}
	}

	docData["declaration_mode"] = mode
	docData["is_treated_wood"] = (mode == "TREATED_WOOD")
	docData["is_non_wood"] = (mode == "NON_WOOD")
	docData["is_australian_daff"] = (mode == "AUSTRALIAN_DAFF" || (isAustraliaOrNZ && mode != "TREATED_WOOD"))

	// 7. Treatment Details (Mode A: Treated Wood)
	treatmentType := extraData["treatment_type"]
	if treatmentType == "" {
		treatmentType = "Heat Treatment (HT) • 56°C core temp for 30 minutes"
	}
	treatmentCode := extraData["treatment_code"]
	if treatmentCode == "" {
		if taxID != "" {
			treatmentCode = fmt.Sprintf("IPPC-%s-HT", taxID)
		} else {
			treatmentCode = "IN-482-HT"
		}
	}
	treatmentDate := extraData["treatment_date"]
	if treatmentDate == "" {
		treatmentDate = ctx.TodayStr
	}

	docData["treatment_type"] = treatmentType
	docData["treatment_code"] = treatmentCode
	docData["treatment_date"] = treatmentDate
	docData["ispm15_mark"] = treatmentCode

	// 8. Containers & Manifest Table (Linear O(C) Extraction)
	var rawContainers []map[string]interface{}
	if shipment != nil && len(shipment.ContainersData) > 0 {
		_ = json.Unmarshal(shipment.ContainersData, &rawContainers)
	}
	if len(rawContainers) == 0 && len(product.ContainersData) > 0 {
		_ = json.Unmarshal(product.ContainersData, &rawContainers)
	}
	if len(rawContainers) == 0 && shipment != nil && len(shipment.Containers) > 0 {
		for _, sc := range shipment.Containers {
			rawContainers = append(rawContainers, map[string]interface{}{
				"container_no": sc.ContainerNo,
				"seal_no":      product.SealNo,
				"type":         sc.EquipmentType,
				"packages":     totalPackages,
				"package_type": pkgType,
			})
		}
	}

	var containerList []PackagingContainerItem
	if len(ctx.Metrics.Containers) > 0 {
		for _, mc := range ctx.Metrics.Containers {
			pType := mc.PackageType
			if pType == "" {
				pType = pkgType
			}
			containerList = append(containerList, PackagingContainerItem{
				Index:           mc.Index,
				ContainerNumber: mc.ContainerNo,
				SealNumber:      mc.SealNo,
				ContainerType:   mc.EquipmentType,
				PackageCount:    mc.PackageCount,
				PackageType:     pType,
			})
		}
	} else if len(rawContainers) > 0 {
		for i, c := range rawContainers {
			cNo, _ := c["container_no"].(string)
			sNo, _ := c["seal_no"].(string)
			cType, _ := c["type"].(string)
			if cType == "" {
				cType, _ = c["container_type"].(string)
			}
			if cType == "" {
				cType = "40' High Cube"
			}
			pCount := 0
			if val, ok := c["packages"].(float64); ok {
				pCount = int(val)
			} else if val, ok := c["package_count"].(float64); ok {
				pCount = int(val)
			}
			pType, _ := c["package_type"].(string)
			if pType == "" {
				pType = pkgType
			}

			containerList = append(containerList, PackagingContainerItem{
				Index:           i + 1,
				ContainerNumber: cNo,
				SealNumber:      sNo,
				ContainerType:   cType,
				PackageCount:    pCount,
				PackageType:     pType,
			})
		}
	}

	// Fallback to 1 container item if no structured containers defined
	if len(containerList) == 0 {
		contNo := "FCL / GENERAL CONTAINER"
		if shipment != nil && shipment.BlNumber != "" {
			contNo = "B/L Ref: " + shipment.BlNumber
		}
		containerList = append(containerList, PackagingContainerItem{
			Index:           1,
			ContainerNumber: contNo,
			SealNumber:      "SEAL-VERIFIED",
			ContainerType:   "Standard Ocean FCL",
			PackageCount:    totalPackages,
			PackageType:     pkgType,
		})
	}
	docData["containers"] = containerList
	docData["total_containers"] = len(containerList)

	// 9. Statutory Questions for Australian DAFF / BICON
	docData["daff_q1_timber_present"] = (mode == "TREATED_WOOD")
	docData["daff_q2_ispm15_treated"] = (mode == "TREATED_WOOD")
	docData["daff_q3_bark_free"] = true
	docData["daff_q4_clean_container"] = true

	// 10. Signatory Information
	signatoryName := shipperName + " Authorized Representative"
	if extraData["signatory_name"] != "" {
		signatoryName = extraData["signatory_name"]
	}
	signatoryTitle := "Export Logistics & Compliance Manager"
	if extraData["signatory_title"] != "" {
		signatoryTitle = extraData["signatory_title"]
	}

	docData["signatory_name"] = strings.ToUpper(signatoryName)
	docData["signatory_title"] = signatoryTitle
	docData["signature_date"] = ctx.TodayStr

	docData["firm_logo_path"] = firmProfile.CompanyLogoPath
	docData["firm_signature_path"] = firmProfile.SignaturePath
	docData["firm_stamp_path"] = firmProfile.CompanyStampPath

	return docData, userMustFill
}
