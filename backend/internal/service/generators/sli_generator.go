package generators

import (
	"encoding/json"
	"exim-backend/internal/models"
	"fmt"
	"strings"
)

type SLIGenerator struct{}

func (g *SLIGenerator) GenerateData(ctx *GenerationContext) (map[string]interface{}, []string) {
	product := ctx.Product
	lead := ctx.Lead
	_ = lead
	firmProfile := ctx.FirmProfile
	docData := ctx.DocData
	if docData == nil {
		docData = make(map[string]interface{})
	}
	qtyWithUnit := ctx.QtyWithUnit
	todayStr := ctx.TodayStr
	extraData := ctx.ExtraData
	shipment := ctx.Shipment

	docData["date"] = todayStr
	docData["doc_number"] = ctx.DocNumber
	docData["firm_country"] = firmProfile.FirmCountry

	// Forwarder & Booking Details
	fwdName := "Global Freight Forwarding Ltd"
	if fn, ok := extraData["forwarder_name"]; ok && strings.TrimSpace(fn) != "" {
		fwdName = strings.TrimSpace(fn)
	}
	docData["forwarder_name"] = fwdName

	bookingRef := "TBA"
	if shipment != nil && shipment.PurchaseOrderRef != "" {
		bookingRef = shipment.PurchaseOrderRef
	} else if product.PurchaseOrderRef != "" {
		bookingRef = product.PurchaseOrderRef
	} else if shipment != nil && shipment.BlNumber != "" {
		bookingRef = shipment.BlNumber
	} else if product.BlAwbNumber != "" {
		bookingRef = product.BlAwbNumber
	}
	docData["booking_ref"] = bookingRef
	docData["booking_number"] = bookingRef

	dest := ResolveDestinationContext(ctx)
	if dest.PortOfLoading != "" {
		docData["port_of_loading"] = dest.PortOfLoading
		docData["port_loading"] = dest.PortOfLoading
	} else if docData["port_of_loading"] == "" {
		docData["port_of_loading"] = "Port of Loading (TBA)"
		docData["port_loading"] = "Port of Loading (TBA)"
	}
	if dest.PortOfDischarge != "" {
		docData["port_of_discharge"] = dest.PortOfDischarge
		docData["port_discharge"] = dest.PortOfDischarge
		docData["port_of_destination"] = dest.PortOfDischarge
	} else if docData["port_of_discharge"] == "" {
		docData["port_of_discharge"] = "Port of Discharge (TBA)"
		docData["port_discharge"] = "Port of Discharge (TBA)"
	}
	if dest.CountryCode != "" {
		docData["buyer_country"] = dest.CountryCode
		docData["destination_country"] = dest.CountryCode
		docData["country_of_destination"] = dest.CountryName
	}
	if dest.FinalDestination != "" {
		docData["final_destination"] = dest.FinalDestination
		docData["place_of_delivery"] = dest.FinalDestination
	}
	if docData["container_no"] == "" {
		docData["container_no"] = "TBA"
		docData["container_number"] = "TBA"
	}
	if docData["seal_no"] == "" {
		docData["seal_no"] = "TBA"
	}
	if docData["vessel_name"] == "" {
		docData["vessel_name"] = "TBA"
	}
	if docData["voyage_number"] == "" {
		docData["voyage_number"] = "TBA"
		docData["voyage_no"] = "TBA"
	}

	// Incoterm & Freight Terms (Incoterms 2020 Rules)
	inco := strings.ToUpper(strings.TrimSpace(product.Incoterm))
	if inco == "" {
		inco = "FOB"
	}
	docData["incoterm"] = inco
	docData["incoterms"] = inco

	isCollect := inco == "FOB" || inco == "FCA" || inco == "EXW" || inco == "FAS"
	if ft, ok := extraData["freight_terms"]; ok && ft != "" {
		ftUpper := strings.ToUpper(ft)
		if strings.Contains(ftUpper, "COLLECT") {
			isCollect = true
		} else if strings.Contains(ftUpper, "PREPAID") {
			isCollect = false
		}
	}
	if isCollect {
		docData["freight_terms"] = "FREIGHT COLLECT"
		docData["freight_payable_at"] = docData["port_of_discharge"]
	} else {
		docData["freight_terms"] = "FREIGHT PREPAID"
		docData["freight_payable_at"] = docData["port_of_loading"]
	}

	// 5. Cargo Insurance
	cargoIns := "No"
	if ci, ok := extraData["cargo_insurance"]; ok && strings.TrimSpace(ci) != "" {
		cargoIns = strings.TrimSpace(ci)
	}
	docData["cargo_insurance"] = cargoIns

	insuredVal := "—"
	cargoQty := ctx.Metrics.DeclaredQty
	if cargoQty <= 0 && shipment != nil && shipment.ShipmentQty > 0 {
		cargoQty = shipment.ShipmentQty
	} else if cargoQty <= 0 && shipment != nil && shipment.NetWeight > 0 {
		cargoQty = shipment.NetWeight
	} else if cargoQty <= 0 && shipment == nil {
		cargoQty = product.EstimatedQty
	}
	totalValNum := ctx.Metrics.TotalValue
	if totalValNum <= 0 {
		totalValNum = product.TargetPrice * cargoQty
	}
	if strings.EqualFold(cargoIns, "Yes") {
		if iv, ok := extraData["insured_value_usd"]; ok && strings.TrimSpace(iv) != "" {
			insuredVal = fmt.Sprintf("USD %s", strings.TrimSpace(iv))
		} else {
			defaultIns := totalValNum * 1.10 // Standard CIF + 10%
			insuredVal = fmt.Sprintf("USD %.2f (CIF + 10%%)", defaultIns)
		}
	}
	docData["insured_value"] = insuredVal
	docData["insured_value_usd"] = insuredVal

	// 6. Regulatory & Customs Fields (with smart trade defaults)
	routed := "No"
	if r, ok := extraData["routed_export"]; ok && r != "" {
		routed = r
	}
	docData["routed_export"] = routed

	related := "No"
	if rel, ok := extraData["related_parties"]; ok && rel != "" {
		related = rel
	}
	docData["related_parties"] = related

	consigneeType := "Direct Consumer"
	if ct, ok := extraData["consignee_type"]; ok && ct != "" {
		consigneeType = ct
	}
	docData["consignee_type"] = consigneeType

	originInd := "D"
	if oi, ok := extraData["origin_indicator"]; ok && oi != "" {
		originInd = strings.TrimSpace(oi)
		if strings.HasPrefix(strings.ToUpper(originInd), "D") {
			originInd = "D"
		} else if strings.HasPrefix(strings.ToUpper(originInd), "F") {
			originInd = "F"
		}
	}
	docData["origin_indicator"] = originInd

	eccn := "EAR99"
	if e, ok := extraData["eccn"]; ok && strings.TrimSpace(e) != "" {
		eccn = strings.TrimSpace(e)
	}
	docData["eccn"] = eccn

	licenseType := "NLR"
	if l, ok := extraData["license_type"]; ok && strings.TrimSpace(l) != "" {
		licenseType = strings.TrimSpace(l)
	}
	docData["license_type"] = licenseType

	customsRep := "Direct Representation"
	if cr, ok := extraData["customs_representation"]; ok && strings.TrimSpace(cr) != "" {
		customsRep = strings.TrimSpace(cr)
	}
	docData["customs_representation"] = customsRep

	// 7. Commodity & Line Items Matrix
	docData["product_name"] = product.ProductName
	docData["commodity_description"] = product.ProductName
	docData["hs_code"] = product.HsCode
	docData["quantity"] = ctx.Metrics.QuantityWithUnit
	if docData["quantity"] == "" {
		docData["quantity"] = qtyWithUnit
	}
	sliPkg := ctx.Metrics.PackageType
	if sliPkg == "" || sliPkg == "Packages" {
		if shipment != nil && shipment.PackageType != "" {
			sliPkg = shipment.PackageType
		} else if product.PackagingType != "" {
			sliPkg = product.PackagingType
		} else if product.PackageType != "" {
			sliPkg = product.PackageType
		}
	}
	docData["packaging"] = sliPkg
	docData["package_type"] = sliPkg

	gw := product.GrossWeight
	nw := product.NetWeight
	cbm := product.Cbm
	pkgs := product.TotalPackages
	wtUnit := product.WeightUnit
	if wtUnit == "" {
		wtUnit = "KG"
	}
	if shipment != nil {
		if shipment.GrossWeight > 0 {
			gw = shipment.GrossWeight
		}
		if shipment.NetWeight > 0 {
			nw = shipment.NetWeight
		}
		if shipment.Cbm > 0 {
			cbm = shipment.Cbm
		}
		if shipment.TotalPackages > 0 {
			pkgs = shipment.TotalPackages
		}
		if shipment.WeightUnit != "" {
			wtUnit = shipment.WeightUnit
		}
	}
	if gw == 0 && shipment == nil {
		gw = product.EstimatedQty * 1.02
	}
	if nw == 0 && shipment == nil {
		nw = product.EstimatedQty
	}
	if pkgs == 0 {
		pkgs = 1
	}

	if ctx.Metrics.DeclaredUnit != "" {
		docData["weight_unit"] = ctx.Metrics.DeclaredUnit
	} else {
		docData["weight_unit"] = wtUnit
	}

	if ctx.Metrics.GrossWeightStr != "" {
		docData["gross_weight"] = ctx.Metrics.GrossWeightStr
	} else {
		docData["gross_weight"] = fmt.Sprintf("%.2f %s", gw, wtUnit)
	}
	if ctx.Metrics.NetWeightStr != "" {
		docData["net_weight"] = ctx.Metrics.NetWeightStr
	} else {
		docData["net_weight"] = fmt.Sprintf("%.2f %s", nw, wtUnit)
	}
	if ctx.Metrics.TotalPackagesStr != "" {
		docData["total_packages"] = ctx.Metrics.TotalPackagesStr
	} else {
		docData["total_packages"] = fmt.Sprintf("%d %s", pkgs, product.PackagingType)
	}
	if ctx.Metrics.TotalCbm > 0 {
		docData["cbm"] = fmt.Sprintf("%.2f CBM", ctx.Metrics.TotalCbm)
	} else {
		docData["cbm"] = fmt.Sprintf("%.2f CBM", cbm)
	}

	// Multi-Container Extraction
	var containers []map[string]interface{}
	var containersJSON []byte
	if shipment != nil && len(shipment.ContainersData) > 0 {
		containersJSON = shipment.ContainersData
	} else if len(product.ContainersData) > 0 {
		containersJSON = product.ContainersData
	} else if extraData["containers"] != "" {
		containersJSON = []byte(extraData["containers"])
	}
	if len(containersJSON) > 0 {
		_ = json.Unmarshal(containersJSON, &containers)
	}
	if len(containers) > 0 {
		for i, c := range containers {
			if _, ok := c["gross_weight"]; !ok || c["gross_weight"] == "" {
				if len(containers) == 1 {
					c["gross_weight"] = docData["gross_weight"]
				}
			}
			if _, ok := c["net_weight"]; !ok || c["net_weight"] == "" {
				if len(containers) == 1 {
					c["net_weight"] = docData["net_weight"]
				}
			}
			containers[i] = c
		}
		docData["containers"] = containers
	}

	valCurrency := product.TargetCurrency
	if valCurrency == "" {
		valCurrency = "USD"
	}
	docData["commercial_value"] = fmt.Sprintf("%s %.2f", valCurrency, totalValNum)
	docData["total_value"] = fmt.Sprintf("%s %.2f", valCurrency, totalValNum)
	docData["total_amount_usd"] = fmt.Sprintf("%s %.2f", valCurrency, totalValNum)

	// 8. Hazardous Goods (IMDG / IATA)
	isHaz := product.IsHazardous
	unNo := product.UnNumber
	imdgClass := product.ImdgClass
	pg := product.PackingGroup
	emContact := product.DgEmergencyContact
	if shipment != nil {
		if shipment.IsHazardous {
			isHaz = true
		}
		if shipment.UnNumber != "" {
			unNo = shipment.UnNumber
		}
		if shipment.ImdgClass != "" {
			imdgClass = shipment.ImdgClass
		}
		if shipment.PackingGroup != "" {
			pg = shipment.PackingGroup
		}
		if shipment.DgEmergencyContact != "" {
			emContact = shipment.DgEmergencyContact
		}
	}
	docData["is_hazardous"] = isHaz
	if isHaz {
		docData["hazmat_details"] = fmt.Sprintf("UN: %s | Class: %s | PG: %s | Emergency Contact: %s", unNo, imdgClass, pg, emContact)
	} else {
		docData["hazmat_details"] = "NON-HAZARDOUS / NON-RESTRICTED (Certified compliant with IMDG / ICAO regulations)"
	}

	// 9. 4-Tier Country Extension Engine
	country := strings.ToUpper(strings.TrimSpace(firmProfile.FirmCountry))
	switch {
	case country == "US":
		// Tier 1: United States (NCBFAA & 15 CFR Part 30 AES Standard)
		ein := firmProfile.EinNumber
		if ein == "" {
			ein = firmProfile.GenericTaxId
		}
		if ein == "" {
			ein = firmProfile.TaxId1
		}
		docData["tax_id_label"] = "USPPI IRS EIN"
		docData["tax_id_value"] = ein
		docData["customs_system"] = "AES Direct / ACE (US Census Bureau EEI Filing)"
		docData["legal_clause_title"] = "POWER OF ATTORNEY & STATUTORY EXPORT DECLARATION (15 CFR § 30.3 / NCBFAA)"
		docData["legal_clause_text"] = "The USPPI named herein hereby authorizes the named forwarding agent to act as its true and lawful agent for export control and customs purposes, to transmit Electronic Export Information (EEI) to the Automated Export System (AES) pursuant to 15 CFR Part 30, and to sign export documents on the USPPI’s behalf. The USPPI certifies that all statements and information contained herein are true and correct. Civil and criminal penalties may be imposed for fraudulent statements or violation of export control laws (13 U.S.C. § 305; 18 U.S.C. § 1001). Shipper certifies that this cargo contains no unauthorized explosives or hazardous materials and consents to cargo security screening under TSA regulations."
		docData["standard_subtitle"] = "NCBFAA US STANDARD SHIPPER'S LETTER OF INSTRUCTION"

	case country == "IN":
		// Tier 2: India (Section 146 Customs Act 1962 / ICEGATE EDI Standard)
		iec := firmProfile.IECCode
		gstin := firmProfile.GSTIN
		adCode := firmProfile.ADCode
		var taxParts []string
		if iec != "" {
			taxParts = append(taxParts, fmt.Sprintf("IEC: %s", iec))
		}
		if gstin != "" {
			taxParts = append(taxParts, fmt.Sprintf("GSTIN: %s", gstin))
		}
		if adCode != "" {
			taxParts = append(taxParts, fmt.Sprintf("AD Code: %s", adCode))
		}
		docData["tax_id_label"] = "IEC / GSTIN / AD CODE"
		docData["tax_id_value"] = strings.Join(taxParts, " | ")
		docData["customs_system"] = "ICEGATE EDI Single Window (CBIC Customs & DGFT)"
		docData["legal_clause_title"] = "CUSTOMS BROKER / FORWARDER AUTHORIZATION (SECTION 146, CUSTOMS ACT 1962)"
		docData["legal_clause_text"] = "The Exporter named herein hereby authorizes the designated Freight Forwarder / Customs Broker to act as its authorized agent under Section 146 of the Customs Act, 1962 and Customs Brokers Licensing Regulations (CBLR) to prepare, sign, certify, and lodge the Electronic Shipping Bill on the ICEGATE portal, coordinate seaport/airport terminal gate handling, and obtain the Let Export Order (LEO) on the exporter's behalf. The Exporter confirms that export goods comply with the Foreign Trade (Development and Regulation) Act and relevant export promotion schemes."
		docData["standard_subtitle"] = "SHIPPER'S LETTER OF INSTRUCTION & CUSTOMS CLEARANCE AUTHORIZATION"

	case country == "GB" || isEUCountry(country):
		// Tier 3: United Kingdom & European Union (UCC Art. 18 / HMRC CDS Standard)
		eori := firmProfile.EoriNumber
		vat := firmProfile.VatNumber
		var taxParts []string
		if eori != "" {
			taxParts = append(taxParts, fmt.Sprintf("EORI: %s", eori))
		}
		if vat != "" {
			taxParts = append(taxParts, fmt.Sprintf("VAT: %s", vat))
		}
		docData["tax_id_label"] = "EORI / VAT NUMBER"
		docData["tax_id_value"] = strings.Join(taxParts, " | ")
		docData["customs_system"] = "HMRC CDS (UK) / EU ATLAS & AES Customs System"
		docData["legal_clause_title"] = fmt.Sprintf("DIRECT REPRESENTATION APPOINTMENT (UCC ARTICLE 18 / TCTA 2018 — %s)", customsRep)
		docData["legal_clause_text"] = fmt.Sprintf("The Shipper hereby appoints the named Forwarding Agent to act as its %s in accordance with Article 18 of the Union Customs Code (Regulation (EU) No 952/2013) / UK Taxation (Cross-border Trade) Act 2018. The forwarder is authorized to submit export declarations and customs formalities in the name and on behalf of the principal.", customsRep)
		docData["standard_subtitle"] = "STANDARD FORWARDING INSTRUCTIONS (SFI / DIRECT REPRESENTATION)"

	default:
		// Tier 4: Rest of the World (Universal FIATA FFI Standard)
		taxVal := firmProfile.GenericTaxId
		if taxVal == "" {
			taxVal = firmProfile.TrnNumber
		}
		if taxVal == "" {
			taxVal = firmProfile.AbnNumber
		}
		if taxVal == "" {
			taxVal = firmProfile.TaxId1
		}
		if taxVal == "" {
			taxVal = "—"
		}
		docData["tax_id_label"] = "TAX ID / BUSINESS REGISTRATION NO."
		docData["tax_id_value"] = taxVal
		docData["customs_system"] = "FIATA International Multimodal Forwarding Dispatch"
		docData["legal_clause_title"] = "FORWARDING INSTRUCTION & AGENCY MANDATE (FIATA MODEL RULES)"
		docData["legal_clause_text"] = "The Shipper hereby instructs the named Forwarding Agent to handle the international transport, booking, and export clearance of the described consignment subject to FIATA Model Rules for Freight Forwarding Services and national Standard Trading Conditions. All statements regarding goods description, tariff classification, value, and packaging are certified true and correct."
		docData["standard_subtitle"] = "FIATA FORWARDING INSTRUCTIONS (FFI / INTERNATIONAL STANDARD)"
	}

	// 10. Signatory Details
	signName := firmProfile.CompanyName
	docData["signatory_name"] = signName
	docData["signatory_title"] = "Export Director / Authorized Officer"
	docData["company_stamp_path"] = firmProfile.CompanyStampPath
	docData["company_logo_path"] = firmProfile.CompanyLogoPath
	docData["signature_path"] = firmProfile.SignaturePath

	userMustFill := []string{"forwarder_name"}
	return docData, userMustFill
}

func (g *SLIGenerator) Validate(ctx *GenerationContext) []models.ValidationError {
	errors := ValidateCommon(ctx.Product, ctx.Lead, ctx.FirmProfile)
	return errors
}

func isEUCountry(code string) bool {
	euCodes := []string{"DE", "FR", "IT", "NL", "ES", "BE", "PL", "AT", "SE", "DK", "FI", "IE", "PT", "GR"}
	for _, c := range euCodes {
		if c == code {
			return true
		}
	}
	return false
}
