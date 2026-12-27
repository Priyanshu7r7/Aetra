package generators

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"exim-backend/internal/models"
)

type WeightCertificateGenerator struct{}

// WeightContainerScheduleItem represents a single container's weight & dimensional row.
type WeightContainerScheduleItem struct {
	Index           int     `json:"index"`
	ContainerNumber string  `json:"container_number"`
	SealNumber      string  `json:"seal_number"`
	EquipmentType   string  `json:"equipment_type"`
	PackageCount    int     `json:"package_count"`
	PackageType     string  `json:"package_type"`
	NetWeightKg     float64 `json:"net_weight_kg"`
	NetWeightLbs    float64 `json:"net_weight_lbs"`
	TareWeightKg    float64 `json:"tare_weight_kg"`
	TareWeightLbs   float64 `json:"tare_weight_lbs"`
	GrossWeightKg   float64 `json:"gross_weight_kg"`
	GrossWeightLbs  float64 `json:"gross_weight_lbs"`
	Cbm             float64 `json:"cbm"`
	Cft             float64 `json:"cft"`
}

func (g *WeightCertificateGenerator) Validate(ctx *GenerationContext) []models.ValidationError {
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

func (g *WeightCertificateGenerator) GenerateData(ctx *GenerationContext) (map[string]interface{}, []string) {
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

	// 1. Basic Metadata & Dates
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
	docData["doc_title"] = "CERTIFICATE OF WEIGHT AND MEASUREMENT"
	docData["doc_subtitle"] = "Shipper's Statutory Weight List & Volumetric Cargo Manifest • ICC UCP 600 / ISBP 745 Compliant"
	docData["governing_standard"] = "ICC UCP 600 (Articles 14, 18) • ISBP 745 Paragraphs L1-L4 • WCO Harmonized System"

	// 2. Shipper / Exporter Profile (SSOT: FirmProfile)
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
	docData["shipper_country"] = firmProfile.FirmCountry

	// Universal Multi-Country Tax Identifier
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

	docData["firm_logo_path"] = firmProfile.CompanyLogoPath
	docData["firm_signature_path"] = firmProfile.SignaturePath
	docData["firm_stamp_path"] = firmProfile.CompanyStampPath

	// 3. Consignee / Importer of Record (SSOT: Lead)
	consigneeName := lead.OrganizationName
	if consigneeName == "" {
		consigneeName = lead.ContactName
	}
	if consigneeName == "" {
		consigneeName = "International Cargo Importers LLC"
		userMustFill = append(userMustFill, "consignee_name")
	}
	consigneeAddress := lead.BuyerAddress
	if consigneeAddress == "" {
		consigneeAddress = "Port Logistics Zone, Destination Country"
	}
	dest := ResolveDestinationContext(ctx)
	docData["consignee_name"] = consigneeName
	docData["consignee_address"] = consigneeAddress
	docData["consignee_country"] = dest.CountryCode
	docData["destination_country"] = dest.CountryCode
	docData["country_of_destination"] = dest.CountryName

	// 4. Banking & Addressee Details (LC Support)
	lcNumber := extraData["lc_number"]
	if lcNumber == "" {
		lcNumber = extraData["purchase_order_ref"]
	}
	docData["lc_number"] = lcNumber

	issuingBank := extraData["issuing_bank"]
	if issuingBank == "" {
		issuingBank = extraData["bank_name"]
	}
	if issuingBank == "" && (product.PaymentMethod == "Letter of Credit" || extraData["payment_method"] == "Letter of Credit") {
		issuingBank = "Documentary Credit Issuing / Negotiating Bank"
	}
	docData["issuing_bank"] = issuingBank

	// 5. Shipment & Voyage References
	blNo := ""
	vesselName := ""
	voyageNo := ""
	carrierName := extraData["carrier_name"]
	pol := ""
	pod := ""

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
		blNo = extraData["bill_of_lading_no"]
	}
	if blNo == "" {
		blNo = extraData["bl_awb_number"]
	}

	if vesselName == "" {
		vesselName = extraData["vessel_name"]
	}
	if voyageNo == "" {
		voyageNo = extraData["voyage_number"]
	}
	if pol == "" {
		pol = dest.PortOfLoading
	}
	if pod == "" {
		pod = dest.PortOfDischarge
	}

	docData["bl_number"] = blNo
	docData["vessel_name"] = vesselName
	docData["voyage_number"] = voyageNo
	docData["carrier_name"] = carrierName
	docData["port_of_loading"] = pol
	docData["port_of_discharge"] = pod
	docData["port_of_destination"] = pod
	docData["final_destination"] = dest.FinalDestination

	// Shipping Marks & Numbers
	shippingMarks := ""
	if shipment != nil && shipment.ShippingMarks != "" {
		shippingMarks = shipment.ShippingMarks
	} else if product.ShippingMarks != "" {
		shippingMarks = product.ShippingMarks
	}
	if shippingMarks == "" {
		shippingMarks = extraData["shipping_marks"]
	}
	if shippingMarks == "" {
		shippingMarks = extraData["marks_and_numbers"]
	}
	if shippingMarks == "" && lead.OrganizationName != "" {
		shippingMarks = fmt.Sprintf("%s / %s", strings.ToUpper(lead.OrganizationName), strings.ToUpper(pod))
	}
	if shippingMarks == "" {
		shippingMarks = "ALPHA / DUBAI / 1-1000"
	}
	docData["marks_and_numbers"] = shippingMarks
	docData["shipping_marks"] = shippingMarks

	// Commercial Invoice Reference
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
	docData["invoice_number"] = invoiceNo

	// Commodity & Packaging Specs
	productName := product.ProductName
	if productName == "" {
		productName = "Export Commodity Goods"
	}
	docData["product_name"] = productName
	docData["hs_code"] = product.HsCode

	packageType := ""
	if shipment != nil && shipment.PackageType != "" {
		packageType = shipment.PackageType
	} else if product.PackageType != "" {
		packageType = product.PackageType
	} else if product.PackagingType != "" {
		packageType = product.PackagingType
	} else {
		packageType = "Standard Export Packaging"
	}
	docData["package_type"] = packageType

	totalPackages := int64(0)
	if ctx.Metrics.TotalPackages > 0 {
		totalPackages = int64(ctx.Metrics.TotalPackages)
	} else if shipment != nil && shipment.TotalPackages > 0 {
		totalPackages = int64(shipment.TotalPackages)
	} else if shipment == nil && product.EstimatedQty > 0 {
		totalPackages = int64(product.EstimatedQty)
	}
	docData["total_packages"] = totalPackages

	// 6. Weight & Dimensional Calculations (Dual Metric + Imperial)
	netKg := ctx.Metrics.TotalNetKg
	grossKg := ctx.Metrics.TotalGrossKg
	tareKg := ctx.Metrics.TotalTareKg
	cbm := ctx.Metrics.TotalCbm

	shipmentUnit := "KG"
	if shipment != nil && shipment.WeightUnit != "" {
		shipmentUnit = shipment.WeightUnit
	} else if product.WeightUnit != "" {
		shipmentUnit = product.WeightUnit
	}

	if netKg == 0 && shipment != nil && shipment.NetWeight > 0 {
		netKg = normalizeToKg(shipment.NetWeight, shipmentUnit)
	} else if netKg == 0 && shipment != nil && shipment.ShipmentQty > 0 {
		netKg = normalizeToKg(shipment.ShipmentQty, shipmentUnit)
	} else if netKg == 0 && shipment == nil && product.NetWeight > 0 {
		netKg = normalizeToKg(product.NetWeight, product.WeightUnit)
	} else if netKg == 0 && shipment == nil && product.EstimatedQty > 0 {
		netKg = normalizeToKg(product.EstimatedQty, product.EstimatedQtyUnit)
	}

	if grossKg == 0 && shipment != nil && shipment.GrossWeight > 0 {
		grossKg = normalizeToKg(shipment.GrossWeight, shipmentUnit)
	} else if grossKg == 0 && shipment == nil && product.GrossWeight > 0 {
		grossKg = normalizeToKg(product.GrossWeight, product.WeightUnit)
	}
	if grossKg == 0 && netKg > 0 {
		grossKg = netKg * 1.02 // 2% packaging tare fallback
	}

	if cbm == 0 && shipment != nil && shipment.Cbm > 0 {
		cbm = shipment.Cbm
	} else if cbm == 0 && shipment == nil && product.Cbm > 0 {
		cbm = product.Cbm
	}

	if tareKg <= 0 {
		tareKg = grossKg - netKg
		if tareKg < 0 {
			tareKg = 0
		}
	}

	// Imperial Conversions (1 kg = 2.20462 lbs, 1 MT = 1000 kg, 1 CBM = 35.3147 CFT)
	netLbs := netKg * 2.20462
	grossLbs := grossKg * 2.20462
	tareLbs := tareKg * 2.20462
	netMt := netKg / 1000.0
	grossMt := grossKg / 1000.0
	cft := cbm * 35.3147

	docData["net_weight_kg"] = round2(netKg)
	docData["net_weight_lbs"] = round2(netLbs)
	docData["net_weight_mt"] = round3(netMt)
	docData["gross_weight_kg"] = round2(grossKg)
	docData["gross_weight_lbs"] = round2(grossLbs)
	docData["gross_weight_mt"] = round3(grossMt)
	docData["tare_weight_kg"] = round2(tareKg)
	docData["tare_weight_lbs"] = round2(tareLbs)
	docData["cbm"] = round3(cbm)
	docData["cft"] = round2(cft)

	docData["net_weight_str"] = fmt.Sprintf("%.2f KG (%.2f LBS / %.3f MT)", netKg, netLbs, netMt)
	docData["gross_weight_str"] = fmt.Sprintf("%.2f KG (%.2f LBS / %.3f MT)", grossKg, grossLbs, grossMt)
	docData["tare_weight_str"] = fmt.Sprintf("%.2f KG (%.2f LBS)", tareKg, tareLbs)
	docData["cbm_str"] = fmt.Sprintf("%.3f CBM (%.2f CFT)", cbm, cft)

	// UCP 600 Weight & Quantity in Words
	docData["net_weight_in_words"] = weightToWords(netKg, netMt)
	docData["gross_weight_in_words"] = weightToWords(grossKg, grossMt)
	docData["total_packages_in_words"] = packagesToWords(totalPackages, packageType)

	// 7. Multi-Container Schedule Breakdown
	var containerList []WeightContainerScheduleItem
	if len(ctx.Metrics.Containers) > 0 {
		for _, sc := range ctx.Metrics.Containers {
			containerList = append(containerList, WeightContainerScheduleItem{
				Index:           sc.Index,
				ContainerNumber: sc.ContainerNo,
				SealNumber:      sc.SealNo,
				EquipmentType:   sc.EquipmentType,
				PackageCount:    sc.PackageCount,
				PackageType:     packageType,
				NetWeightKg:     round2(sc.CargoNetKg),
				NetWeightLbs:    round2(sc.CargoNetLbs),
				TareWeightKg:    round2(sc.TareWeightKg),
				TareWeightLbs:   round2(sc.TareWeightLbs),
				GrossWeightKg:   round2(sc.CargoGrossKg),
				GrossWeightLbs:  round2(sc.CargoGrossLbs),
				Cbm:             round3(sc.Cbm),
				Cft:             round2(sc.Cft),
			})
		}
	} else if ctx.DB != nil && shipment != nil && shipment.ID > 0 {
		var dbContainers []models.ShipmentContainer
		if err := ctx.DB.Where("shipment_id = ?", shipment.ID).Order("id ASC").Find(&dbContainers).Error; err == nil && len(dbContainers) > 0 {
			numCont := float64(len(dbContainers))
			for i, sc := range dbContainers {
				scTare := 3800.0 // 40ft standard tare kg default
				if strings.Contains(strings.ToUpper(sc.EquipmentType), "20") {
					scTare = 2200.0 // 20ft standard tare kg
				}
				contNet := netKg / numCont
				contGross := grossKg / numCont
				contTare := contGross - contNet
				if contTare <= 0 {
					contTare = scTare
				}
				contPkg := int(math.Round(float64(totalPackages) / numCont))
				contCbm := cbm / numCont

				containerList = append(containerList, WeightContainerScheduleItem{
					Index:           i + 1,
					ContainerNumber: sc.ContainerNo,
					SealNumber:      product.SealNo,
					EquipmentType:   sc.EquipmentType,
					PackageCount:    contPkg,
					PackageType:     packageType,
					NetWeightKg:     round2(contNet),
					NetWeightLbs:    round2(contNet * 2.20462),
					TareWeightKg:    round2(contTare),
					TareWeightLbs:   round2(contTare * 2.20462),
					GrossWeightKg:   round2(contGross),
					GrossWeightLbs:  round2(contGross * 2.20462),
					Cbm:             round3(contCbm),
					Cft:             round2(contCbm * 35.3147),
				})
			}
		}
	}

	// Fallback to shipment.ContainersData JSON if empty
	if len(containerList) == 0 && shipment != nil && len(shipment.ContainersData) > 0 {
		var rawConts []map[string]interface{}
		if err := json.Unmarshal(shipment.ContainersData, &rawConts); err == nil && len(rawConts) > 0 {
			numCont := float64(len(rawConts))
			for i, rc := range rawConts {
				cNo, _ := rc["container_no"].(string)
				sNo, _ := rc["seal_no"].(string)
				cType, _ := rc["container_type"].(string)
				if cType == "" {
					cType = "40' Standard FCL"
				}
				contNet := netKg / numCont
				contGross := grossKg / numCont
				contTare := contGross - contNet
				contPkg := int(math.Round(float64(totalPackages) / numCont))
				contCbm := cbm / numCont

				containerList = append(containerList, WeightContainerScheduleItem{
					Index:           i + 1,
					ContainerNumber: cNo,
					SealNumber:      sNo,
					EquipmentType:   cType,
					PackageCount:    contPkg,
					PackageType:     packageType,
					NetWeightKg:     round2(contNet),
					NetWeightLbs:    round2(contNet * 2.20462),
					TareWeightKg:    round2(contTare),
					TareWeightLbs:   round2(contTare * 2.20462),
					GrossWeightKg:   round2(contGross),
					GrossWeightLbs:  round2(contGross * 2.20462),
					Cbm:             round3(contCbm),
					Cft:             round2(contCbm * 35.3147),
				})
			}
		}
	}

	// Single default container if non-containerized or empty
	if len(containerList) == 0 {
		containerNo := "FCL / BULK CARGO"
		sealNo := "SEAL-VERIFIED"
		if shipment != nil && shipment.BlNumber != "" {
			containerNo = "B/L Ref: " + shipment.BlNumber
		}
		containerList = append(containerList, WeightContainerScheduleItem{
			Index:           1,
			ContainerNumber: containerNo,
			SealNumber:      sealNo,
			EquipmentType:   "Consignment Load",
			PackageCount:    int(totalPackages),
			PackageType:     packageType,
			NetWeightKg:     round2(netKg),
			NetWeightLbs:    round2(netLbs),
			TareWeightKg:    round2(tareKg),
			TareWeightLbs:   round2(tareLbs),
			GrossWeightKg:   round2(grossKg),
			GrossWeightLbs:  round2(grossLbs),
			Cbm:             round3(cbm),
			Cft:             round2(cft),
		})
	}

	docData["containers"] = containerList
	docData["total_containers"] = len(containerList)

	// 8. Certified Weighing Method (Global Port Standard)
	weighMethod := extraData["weighing_method"]
	if weighMethod == "" {
		weighMethod = "Method 1: Calibrated Static Weighbridge Gross/Tare Slips"
	}
	docData["weighing_method"] = weighMethod

	scaleCert := extraData["scale_certification_no"]
	if scaleCert == "" {
		scaleCert = fmt.Sprintf("CAL-ISO-17025-%d", time.Now().Year())
	}
	docData["scale_certification_no"] = scaleCert

	// 9. Statutory Legal Warranty & Certification Statement
	docData["warranty_statement"] = "We hereby solemnly declare, certify, and warrant under penalty of law that the goods and shipping containers described above were accurately weighed and measured prior to / upon loading in strict accordance with the contract terms, commercial invoice, and international commercial practice. All net, tare, and gross weights and volumetric measurements stated herein are true, exact, and complete."

	// 10. Signatory Details (SSOT: FirmProfile)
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
	docData["signature_date"] = today
	docData["place_of_declaration"] = pol

	return docData, userMustFill
}

func round2(val float64) float64 {
	return math.Round(val*100) / 100
}

func round3(val float64) float64 {
	return math.Round(val*1000) / 1000
}

var (
	onesNames = []string{"", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten", "Eleven", "Twelve", "Thirteen", "Fourteen", "Fifteen", "Sixteen", "Seventeen", "Eighteen", "Nineteen"}
	tensNames = []string{"", "", "Twenty", "Thirty", "Forty", "Fifty", "Sixty", "Seventy", "Eighty", "Ninety"}
	scaleNames = []string{"", "Thousand", "Million", "Billion"}
)

func integerToWords(n int64) string {
	if n == 0 {
		return "Zero"
	}
	if n < 0 {
		return "Minus " + integerToWords(-n)
	}
	words := ""
	for i := 0; n > 0; i++ {
		if n%1000 != 0 {
			chunk := n % 1000
			chunkWords := ""
			if chunk >= 100 {
				chunkWords += onesNames[chunk/100] + " Hundred "
				chunk %= 100
			}
			if chunk >= 20 {
				chunkWords += tensNames[chunk/10] + " "
				chunk %= 10
			}
			if chunk > 0 {
				chunkWords += onesNames[chunk] + " "
			}
			if i < len(scaleNames) && scaleNames[i] != "" {
				chunkWords += scaleNames[i] + " "
			}
			words = chunkWords + words
		}
		n /= 1000
	}
	return strings.Join(strings.Fields(words), " ")
}

func weightToWords(kg float64, mt float64) string {
	intKg := int64(math.Round(kg))
	words := integerToWords(intKg)
	return fmt.Sprintf("%s Kilograms (%.3f Metric Tons) Only", words, mt)
}

func packagesToWords(count int64, pkgType string) string {
	words := integerToWords(count)
	if pkgType == "" {
		pkgType = "Packages"
	}
	return fmt.Sprintf("%s %s Only", words, pkgType)
}
