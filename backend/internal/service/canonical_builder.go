package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"exim-backend/internal/cargo"
	"exim-backend/internal/compliance"
	"exim-backend/internal/models"
	"exim-backend/internal/service/generators"
	"exim-backend/internal/utils"
)

// BuildCanonicalTradeData constructs the Universal Canonical Trade Envelope.
// It initializes a pre-allocated map (capacity 96) to prevent heap reallocations (DSA optimization)
// and deterministically binds both Canonical Enterprise Keys and Legacy Transport Aliases.
func BuildCanonicalTradeData(
	firmProfile *models.FirmProfile,
	lead *models.Lead,
	product *models.LeadProduct,
	shipment *models.Shipment,
	docType string,
	docTitle string,
	docNumber string,
	extraData map[string]string,
) map[string]interface{} {
	// Guard against nil inputs
	if firmProfile == nil {
		firmProfile = &models.FirmProfile{}
	}
	if lead == nil {
		lead = &models.Lead{}
	}
	if product == nil {
		product = &models.LeadProduct{}
	}
	if extraData == nil {
		extraData = make(map[string]string)
	}

	// DSA Optimization: Pre-allocate map capacity (96 elements) to eliminate hashmap growth reallocations
	docData := make(map[string]interface{}, 96)

	// ---------------------------------------------------------
	// 1. Document & Metadata Namespace
	// ---------------------------------------------------------
	todayStr := time.Now().Format("02 January 2006")
	docData["doc_type"] = docType
	docData["doc_type_display"] = docTitle
	docData["doc_number"] = docNumber
	docData["invoice_no"] = docNumber
	docData["invoice_number"] = docNumber
	docData["date"] = todayStr
	docData["doc_date"] = todayStr
	docData["issue_date"] = todayStr
	docData["today_str"] = todayStr

	// ---------------------------------------------------------
	// 2. Tax Identities & Identity Block
	// ---------------------------------------------------------
	country := firmProfile.FirmCountry
	if country == "" {
		country = "IN"
	}
	identityBlock := map[string]string{}
	labels := getTaxLabelsByCountry(country)
	values := getTaxValuesByCountry(firmProfile)
	for i := 1; i <= 3; i++ {
		labelKey := fmt.Sprintf("identity_slot%d_label", i)
		valueKey := fmt.Sprintf("identity_slot%d_value", i)
		if i-1 < len(labels) {
			identityBlock[labelKey] = labels[i-1]
		} else {
			identityBlock[labelKey] = ""
		}
		if i-1 < len(values) {
			identityBlock[valueKey] = values[i-1]
		} else {
			identityBlock[valueKey] = ""
		}
	}
	docData["identity_block"] = identityBlock

	// Assign root level tax identity slots
	for i := 1; i <= 3; i++ {
		labelKey := fmt.Sprintf("seller_tax_slot%d_label", i)
		valueKey := fmt.Sprintf("seller_tax_slot%d_value", i)
		if i-1 < len(labels) {
			docData[labelKey] = labels[i-1]
		} else {
			docData[labelKey] = ""
		}
		if i-1 < len(values) {
			docData[valueKey] = values[i-1]
		} else {
			docData[valueKey] = ""
		}
	}

	// ---------------------------------------------------------
	// 3. Exporter / Seller / Shipper Namespace (Party 1)
	// ---------------------------------------------------------
	sellerName := firmProfile.CompanyName
	docData["seller_name"] = sellerName
	docData["firm_company_name"] = sellerName
	docData["shipper_name"] = sellerName
	docData["exporter_name"] = sellerName

	sellerAddr := firmProfile.CompanyAddress
	docData["seller_address"] = sellerAddr
	docData["firm_company_address"] = sellerAddr
	docData["shipper_address"] = sellerAddr
	docData["exporter_address"] = sellerAddr

	sellerPhone := firmProfile.Phone
	docData["seller_phone"] = sellerPhone
	docData["firm_phone"] = sellerPhone
	docData["shipper_phone"] = sellerPhone
	docData["seller_contact"] = sellerPhone

	sellerEmail := firmProfile.Email
	docData["seller_email"] = sellerEmail
	docData["firm_email"] = sellerEmail
	docData["shipper_email"] = sellerEmail

	docData["firm_country"] = firmProfile.FirmCountry
	docData["seller_country"] = firmProfile.FirmCountry
	docData["seller_country_name"] = generators.GetCountryName(firmProfile.FirmCountry)

	originCountryCode := product.OriginCountry
	if originCountryCode == "" {
		originCountryCode = firmProfile.FirmCountry
	}
	originCountryName := generators.GetCountryName(originCountryCode)
	docData["origin_country"] = originCountryName
	docData["country_of_origin"] = originCountryName
	docData["origin_country_code"] = originCountryCode

	activePort := product.LoadingPort
	if shipment != nil && strings.TrimSpace(shipment.PortOfLoading) != "" {
		activePort = shipment.PortOfLoading
	}
	dispatchCountryCode := compliance.ResolveEffectiveDispatchCountry(product.DispatchCountry, activePort, originCountryCode, firmProfile.FirmCountry)
	dispatchCountryName := generators.GetCountryName(dispatchCountryCode)
	docData["dispatch_country_code"] = dispatchCountryCode
	docData["dispatch_country_name"] = dispatchCountryName
	docData["shipped_from_country"] = dispatchCountryName
	docData["is_reexport_dispatch"] = dispatchCountryCode != "" && originCountryCode != "" && !strings.EqualFold(dispatchCountryCode, originCountryCode)

	// Bank details
	docData["firm_bank_name"] = firmProfile.BankName
	docData["seller_bank_name"] = firmProfile.BankName
	docData["firm_bank_branch"] = firmProfile.BankBranch
	docData["seller_bank_branch"] = firmProfile.BankBranch
	docData["firm_bank_account_no"] = firmProfile.BankAccountNo
	docData["seller_bank_account_no"] = firmProfile.BankAccountNo
	docData["firm_bank_swift"] = firmProfile.BankSWIFT
	docData["seller_bank_swift"] = firmProfile.BankSWIFT
	docData["firm_bank_iban"] = firmProfile.BankIBAN
	docData["seller_bank_iban"] = firmProfile.BankIBAN

	// Exporter Tax & Statutory IDs
	docData["firm_iec_code"] = firmProfile.IECCode
	docData["seller_iec_code"] = firmProfile.IECCode
	docData["iec_code"] = firmProfile.IECCode
	docData["firm_tax_id_1"] = firmProfile.TaxId1
	docData["firm_tax_id_2"] = firmProfile.TaxId2
	docData["firm_tax_id_3"] = firmProfile.TaxId3
	sellerTaxID := firmProfile.TaxId1
	if sellerTaxID == "" && firmProfile.IECCode != "" {
		sellerTaxID = firmProfile.IECCode
	}
	docData["seller_tax_id"] = sellerTaxID

	// Visual Assets
	docData["firm_logo_path"] = firmProfile.CompanyLogoPath
	docData["seller_logo"] = firmProfile.CompanyLogoPath
	docData["firm_stamp_path"] = firmProfile.CompanyStampPath
	docData["seller_stamp"] = firmProfile.CompanyStampPath
	docData["firm_signature_path"] = firmProfile.SignaturePath
	docData["seller_signature"] = firmProfile.SignaturePath

	// Signatory Details
	signName := "Authorized Signatory"
	if firmProfile.CompanyName != "" {
		signName = firmProfile.CompanyName + " Authorized Signatory"
	}
	if v, ok := extraData["signatory_name"]; ok && v != "" {
		signName = v
	}
	docData["signatory_name"] = signName
	docData["authorized_signatory"] = signName
	docData["exporter_signatory"] = signName
	docData["signatory_company"] = firmProfile.CompanyName

	signDesig := "Export Manager"
	if v, ok := extraData["signatory_designation"]; ok && v != "" {
		signDesig = v
	}
	docData["signatory_designation"] = signDesig
	docData["signatory_title"] = signDesig
	docData["authorized_designation"] = signDesig

	// ---------------------------------------------------------
	// 4. Importer / Buyer / Consignee Namespace (Party 2)
	// ---------------------------------------------------------
	buyerName := lead.OrganizationName
	if buyerName == "" {
		buyerName = lead.ContactName
	}
	docData["buyer_name"] = buyerName
	docData["consignee_name"] = buyerName
	docData["customer_name"] = buyerName
	docData["importer_name"] = buyerName
	docData["buyer_contact_name"] = lead.ContactName
	docData["contact_person"] = lead.ContactName

	buyerAddress := lead.BuyerAddress
	if buyerAddress == "" {
		destCountry := product.DestinationCountry
		if destCountry == "" {
			destCountry = lead.BuyerCountry
		}
		if destCountry != "" {
			buyerAddress = generators.GetCountryName(destCountry)
		}
	}
	docData["buyer_address"] = buyerAddress
	docData["consignee_address"] = buyerAddress
	docData["importer_address"] = buyerAddress

	buyerPhone := lead.MobileNo
	if buyerPhone == "" {
		buyerPhone = lead.PhoneNo
	}
	docData["buyer_phone"] = buyerPhone
	docData["consignee_phone"] = buyerPhone
	docData["mobile_no"] = buyerPhone
	docData["buyer_email"] = lead.Email
	docData["consignee_email"] = lead.Email
	docData["buyer_tax_id"] = lead.TaxID
	docData["consignee_tax_id"] = lead.TaxID

	destCountry := extraData["destination_country"]
	if destCountry == "" {
		destCountry = product.DestinationCountry
	}
	if destCountry == "" {
		destCountry = lead.BuyerCountry
	}
	if destCountry == "" {
		destCountry = extraData["buyer_country"]
	}
	destCountryCode := utils.NormalizeCountry(destCountry)
	if destCountryCode == "" {
		destCountryCode = destCountry
	}
	destCountryName := generators.GetCountryName(destCountryCode)
	if destCountryName == "" {
		destCountryName = destCountryCode
	}

	docData["buyer_country"] = destCountryCode
	docData["buyer_country_name"] = destCountryName
	docData["consignee_country"] = destCountryCode
	docData["destination_country"] = destCountryCode
	docData["destination_country_name"] = destCountryName
	docData["country_of_destination"] = destCountryName
	docData["buyer_tax_label"] = generators.GetBuyerTaxLabel(destCountryCode)

	// ---------------------------------------------------------
	// 5. Multimodal Transport & Logistics Namespace
	// ---------------------------------------------------------
	pol := extraData["port_of_loading"]
	if pol == "" && shipment != nil && shipment.PortOfLoading != "" {
		pol = shipment.PortOfLoading
	} else if pol == "" && product.LoadingPort != "" {
		pol = product.LoadingPort
	} else if pol == "" && firmProfile.DefaultLoadingPort != "" {
		pol = firmProfile.DefaultLoadingPort
	}
	docData["port_of_loading"] = pol
	docData["port_loading"] = pol
	docData["pol"] = pol

	pod := extraData["port_of_discharge"]
	if pod == "" {
		pod = extraData["port_of_destination"]
	}
	if pod == "" && shipment != nil && shipment.PortOfDischarge != "" {
		pod = shipment.PortOfDischarge
	} else if pod == "" && product.DestinationPort != "" {
		pod = product.DestinationPort
	}
	docData["port_of_discharge"] = pod
	docData["port_discharge"] = pod
	docData["pod"] = pod
	docData["port_of_destination"] = pod
	docData["destination_port"] = pod

	finalDest := pod
	if finalDest == "" {
		finalDest = destCountryName
	} else if destCountryName != "" && !strings.Contains(strings.ToUpper(finalDest), strings.ToUpper(destCountryName)) && (destCountryCode == "" || !strings.Contains(strings.ToUpper(finalDest), strings.ToUpper(destCountryCode))) {
		finalDest = fmt.Sprintf("%s, %s", finalDest, destCountryName)
	}
	docData["final_destination"] = finalDest
	docData["place_of_delivery"] = finalDest

	// Vessel & Voyage
	vessel := ""
	if shipment != nil && shipment.VesselName != "" {
		vessel = shipment.VesselName
	} else {
		vessel = product.VesselName
	}
	docData["vessel_name"] = vessel
	docData["vessel_flight_no"] = vessel

	voyage := ""
	if shipment != nil && shipment.VoyageNumber != "" {
		voyage = shipment.VoyageNumber
	} else {
		voyage = product.VoyageNumber
	}
	docData["voyage_number"] = voyage
	docData["voyage_no"] = voyage

	if vessel != "" && voyage != "" {
		docData["vessel_voyage"] = fmt.Sprintf("%s / %s", vessel, voyage)
	} else if vessel != "" {
		docData["vessel_voyage"] = vessel
	} else {
		docData["vessel_voyage"] = ""
	}

	// Bill of Lading / AWB
	bl := ""
	if shipment != nil && shipment.BlNumber != "" {
		bl = shipment.BlNumber
	} else {
		bl = product.BlAwbNumber
	}
	docData["bl_awb_number"] = bl
	docData["bl_number"] = bl
	docData["bill_of_lading_no"] = bl
	docData["sea_waybill_no"] = bl

	blDate := extraData["bl_date"]
	docData["bl_date"] = blDate

	// Notify Parties
	npName := ""
	npAddr := ""
	if shipment != nil && shipment.NotifyPartyName != "" {
		npName = shipment.NotifyPartyName
		npAddr = shipment.NotifyPartyAddress
	} else {
		npName = product.NotifyPartyName
		npAddr = product.NotifyPartyAddress
	}
	docData["notify_party_name"] = npName
	docData["notify_party_address"] = npAddr
	docData["notify_party"] = npName

	anName := ""
	anAddr := ""
	if shipment != nil && shipment.AlsoNotifyName != "" {
		anName = shipment.AlsoNotifyName
		anAddr = shipment.AlsoNotifyAddress
	} else {
		anName = product.AlsoNotifyName
		anAddr = product.AlsoNotifyAddress
	}
	docData["also_notify_name"] = anName
	docData["also_notify_address"] = anAddr

	// ---------------------------------------------------------
	// 6. Containers, Packaging, Weight & Measurement
	// ---------------------------------------------------------
	contNo := product.ContainerNumber
	if shipment != nil && len(shipment.ContainersData) > 0 {
		var conts []map[string]interface{}
		if err := json.Unmarshal(shipment.ContainersData, &conts); err == nil && len(conts) > 0 {
			if no, ok := conts[0]["container_no"].(string); ok && no != "" {
				contNo = no
			}
			if sNo, ok := conts[0]["seal_no"].(string); ok && sNo != "" && product.SealNo == "" {
				docData["seal_no"] = sNo
				docData["seal_number"] = sNo
			}
		}
	}
	docData["container_number"] = contNo
	docData["container_no"] = contNo

	sealNo := product.SealNo
	if docData["seal_no"] == nil || docData["seal_no"] == "" {
		docData["seal_no"] = sealNo
		docData["seal_number"] = sealNo
	}

	contType := product.ContainerType
	if shipment != nil && shipment.ContainerType != "" {
		contType = shipment.ContainerType
	}
	docData["container_type"] = contType

	// Total Packages
	totalPkgs := 0
	if shipment != nil && shipment.TotalPackages > 0 {
		totalPkgs = shipment.TotalPackages
	} else if product.TotalPackages > 0 {
		totalPkgs = product.TotalPackages
	}
	tpStr := ""
	if totalPkgs > 0 {
		tpStr = fmt.Sprintf("%d", totalPkgs)
	}
	docData["total_packages"] = tpStr
	docData["number_of_packages"] = tpStr
	docData["package_count"] = tpStr

	pkgType := product.PackageType
	if pkgType == "" {
		pkgType = product.PackagingType
	}
	if shipment != nil && shipment.PackageType != "" {
		pkgType = shipment.PackageType
	}
	docData["package_type"] = pkgType
	docData["packaging_unit"] = pkgType
	if product.PackagingType != "" {
		docData["packaging_type"] = product.PackagingType
	} else {
		docData["packaging_type"] = pkgType
	}

	shipMarks := product.ShippingMarks
	if shipment != nil && shipment.ShippingMarks != "" {
		shipMarks = shipment.ShippingMarks
	}
	docData["shipping_marks"] = shipMarks
	docData["marks_and_numbers"] = shipMarks

	// Weights & CBM
	wtUnit := "KG"
	if shipment != nil && shipment.WeightUnit != "" {
		wtUnit = shipment.WeightUnit
	} else if product.WeightUnit != "" {
		wtUnit = product.WeightUnit
	}

	gwVal := 0.0
	if shipment != nil && shipment.GrossWeight > 0 {
		gwVal = shipment.GrossWeight
	} else if product.GrossWeight > 0 {
		gwVal = product.GrossWeight
	}
	gwStr := ""
	gwKgStr := ""
	if gwVal > 0 {
		gwStr = fmt.Sprintf("%.3f %s", gwVal, wtUnit)
		gwKgStr = fmt.Sprintf("%.3f", gwVal)
	}
	docData["gross_weight"] = gwStr
	docData["gross_weight_kg"] = gwKgStr
	docData["gw"] = gwStr

	nwVal := 0.0
	if shipment != nil && shipment.NetWeight > 0 {
		nwVal = shipment.NetWeight
	} else if product.NetWeight > 0 {
		nwVal = product.NetWeight
	}
	nwStr := ""
	nwKgStr := ""
	if nwVal > 0 {
		nwStr = fmt.Sprintf("%.3f %s", nwVal, wtUnit)
		nwKgStr = fmt.Sprintf("%.3f", nwVal)
	}
	docData["net_weight"] = nwStr
	docData["net_weight_kg"] = nwKgStr
	docData["nw"] = nwStr

	cbmVal := 0.0
	if shipment != nil && shipment.Cbm > 0 {
		cbmVal = shipment.Cbm
	} else if product.Cbm > 0 {
		cbmVal = product.Cbm
	}
	cbmStr := ""
	if cbmVal > 0 {
		cbmStr = fmt.Sprintf("%.3f", cbmVal)
	}
	docData["cbm"] = cbmStr

	dims := product.DimensionsCm
	if shipment != nil && shipment.DimensionsCm != "" {
		dims = shipment.DimensionsCm
	}
	docData["dimensions_cm"] = dims

	// ---------------------------------------------------------
	// 7. Commercial Terms & Pricing Namespace
	// ---------------------------------------------------------
	incoterm := product.Incoterm
	if incoterm == "" {
		incoterm = firmProfile.DefaultIncoterm
	}
	docData["incoterm"] = incoterm
	docData["incoterms"] = incoterm
	docData["delivery_terms"] = incoterm

	freightTerms := extraData["freight_terms"]
	if freightTerms == "" {
		incoUpper := strings.ToUpper(incoterm)
		if strings.HasPrefix(incoUpper, "CIF") || strings.HasPrefix(incoUpper, "CFR") || strings.HasPrefix(incoUpper, "CIP") || strings.HasPrefix(incoUpper, "CPT") || strings.HasPrefix(incoUpper, "DDP") || strings.HasPrefix(incoUpper, "DAP") {
			freightTerms = "PREPAID"
		} else if strings.HasPrefix(incoUpper, "FOB") || strings.HasPrefix(incoUpper, "EXW") || strings.HasPrefix(incoUpper, "FCA") || strings.HasPrefix(incoUpper, "FAS") {
			freightTerms = "COLLECT"
		}
	}
	docData["freight_terms"] = freightTerms

	payMethod := product.PaymentMethod
	if payMethod == "" {
		payMethod = firmProfile.DefaultPaymentTerm
	}
	docData["payment_terms"] = payMethod
	docData["payment_method"] = payMethod

	validity := extraData["validity"]
	if validity == "" {
		if product.ValidityPeriod != "" {
			validity = product.ValidityPeriod
		} else if product.RfqDuration != "" {
			validity = product.RfqDuration
		}
	}
	docData["validity"] = validity
	docData["quote_validity"] = validity

	// Product & Quantities
	docData["product_name"] = product.ProductName
	docData["cargo_description"] = product.ProductName
	docData["description_of_goods"] = product.ProductName
	docData["hs_code"] = product.HsCode
	docData["quality_grade"] = product.RfqQuality

	// Product & Quantities (Scope to partial shipment if present)
	qtyVal := product.EstimatedQty
	qtyUnit := product.EstimatedQtyUnit
	if shipment != nil {
		if shipment.ShipmentQty > 0 {
			qtyVal = shipment.ShipmentQty
		} else if shipment.NetWeight > 0 {
			qtyVal = shipment.NetWeight
		}
		qtyUpper := strings.ToUpper(strings.TrimSpace(qtyUnit))
		isWeightQty := qtyUnit == "" || qtyUpper == "KG" || qtyUpper == "KGS" || qtyUpper == "MT" || qtyUpper == "TON" || qtyUpper == "TONS" || qtyUpper == "MTS" || qtyUpper == "LBS" || qtyUpper == "LB" || qtyUpper == "GRAMS" || qtyUpper == "G"
		if isWeightQty && shipment.WeightUnit != "" {
			qtyUnit = shipment.WeightUnit
		}
	}
	qtyStr := fmt.Sprintf("%g", qtyVal)
	docData["quantity"] = qtyStr
	docData["estimated_qty"] = qtyStr
	docData["quantity_unit"] = qtyUnit
	docData["estimated_qty_unit"] = qtyUnit
	docData["qty_unit"] = qtyUnit
	docData["quantity_with_unit"] = fmt.Sprintf("%g %s", qtyVal, qtyUnit)

	priceStr := fmt.Sprintf("%.2f", product.TargetPrice)
	docData["unit_price"] = priceStr
	docData["target_price"] = priceStr

	curr := product.TargetCurrency
	if curr == "" {
		curr = firmProfile.DefaultCurrency
	}
	if curr == "" {
		curr = "USD"
	}
	docData["currency"] = curr
	docData["target_currency"] = curr

	totalVal := product.TargetPrice * qtyVal
	totalValStr := fmt.Sprintf("%.2f", totalVal)
	docData["total_value"] = totalValStr
	docData["total_amount"] = totalValStr
	docData["invoice_value"] = totalValStr

	docData["technical_specifications"] = product.Specifications
	docData["specifications"] = product.Specifications

	// ---------------------------------------------------------
	// 8. Dangerous Goods & Logistics Traits Pass-Through
	// ---------------------------------------------------------
	if shipment != nil {
		docData["is_hazardous"] = shipment.IsHazardous
		docData["un_number"] = shipment.UnNumber
		docData["imdg_class"] = shipment.ImdgClass
		docData["packing_group"] = shipment.PackingGroup
		docData["proper_shipping_name"] = shipment.DgProperShippingName
		docData["emergency_contact"] = shipment.DgEmergencyContact
		docData["purchase_order_ref"] = shipment.PurchaseOrderRef
		docData["vgm_method"] = shipment.VGMMethod
		docData["shipment_id"] = fmt.Sprintf("%d", shipment.ID)
	}

	// Shipment-level Traceability / Ear-Tag / Serial Annex Clause
	traceRes := cargo.ResolveShipmentTraceability(shipment, product)
	docData["traceability_mode"] = traceRes.Mode
	docData["traceability_ref"] = traceRes.NormalizedRef
	docData["traceability_clause"] = traceRes.InvoiceClause

	// Deal & Firm Regulatory Permits (Seller Licenses, Importer Permits, Preferential COO)
	permits := ResolveDocumentPermits(product, firmProfile, compliance.SharedSchemaBuilder())
	if permits.SellerPermits != "" {
		docData["seller_regulatory_permits"] = permits.SellerPermits
	}
	if permits.ImporterPermits != "" {
		docData["importer_regulatory_permits"] = permits.ImporterPermits
	}
	if permits.DealCertPermits != "" {
		docData["deal_regulatory_permits"] = permits.DealCertPermits
	}
	if permits.PreferentialCOORef != "" {
		docData["preferential_coo_ref"] = permits.PreferentialCOORef
	}
	if permits.CombinedClause != "" {
		docData["regulatory_permits_clause"] = permits.CombinedClause
	}

	// ---------------------------------------------------------
	// 9. Deal & Product References
	// ---------------------------------------------------------
	docData["product_id"] = product.ID
	docData["deal_number"] = product.DealNumber

	// ---------------------------------------------------------
	// 10. Merge ExtraData (User Overrides)
	// ---------------------------------------------------------
	for k, v := range extraData {
		if v != "" {
			docData[k] = v
		}
	}

	return docData
}

// InheritableFieldAliases defines the set of operational consignment fields inherited across trade stages.
// Mapping each key to its canonical alias allows single-pass O(1) set lookup and dual-binding.
var InheritableFieldAliases = map[string]string{
	"container_no":       "container_number",
	"container_number":   "container_no",
	"seal_no":            "seal_number",
	"seal_number":        "seal_no",
	"number_of_packages": "total_packages",
	"total_packages":     "number_of_packages",
	"gross_weight":       "gw",
	"gross_weight_kg":    "gross_weight",
	"net_weight":         "nw",
	"net_weight_kg":      "net_weight",
	"bl_number":          "bl_awb_number",
	"bl_awb_number":      "bl_number",
	"bl_date":            "",
	"vessel_name":        "vessel_flight_no",
	"vessel_flight_no":   "vessel_name",
	"voyage_number":      "voyage_no",
	"voyage_no":          "voyage_number",
	"actual_ship_date":   "",
	"invoice_reference":  "export_invoice_no",
	"export_invoice_no":  "invoice_reference",
	"freight_terms":      "",
	"forwarder_name":     "",
	"hs_code":            "",
	"port_of_loading":    "port_loading",
	"port_loading":       "port_of_loading",
	"port_of_discharge":  "port_discharge",
	"port_discharge":     "port_of_discharge",
	"booking_ref":        "booking_number",
	"booking_number":     "booking_ref",
}
