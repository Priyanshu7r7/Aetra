package generators

import (
	"encoding/json"
	"exim-backend/internal/doccatalog"
	"exim-backend/internal/models"
	"fmt"
	"strings"
)

type ShippingInstructionsGenerator struct{}

func (g *ShippingInstructionsGenerator) GenerateData(ctx *GenerationContext) (map[string]interface{}, []string) {
	product := ctx.Product
	lead := ctx.Lead
	firmProfile := ctx.FirmProfile
	docData := ctx.DocData
	qtyWithUnit := ctx.QtyWithUnit
	todayStr := ctx.TodayStr
	extraData := ctx.ExtraData
	var userMustFill []string

	// Bypass unused variable errors safely
	_ = product
	_ = lead
	_ = firmProfile
	_ = docData
	_ = qtyWithUnit
	_ = todayStr
	_ = extraData

	docData["date"] = todayStr
	shipment := ctx.Shipment
	docData["forwarder_name"] = "TO: OUR FREIGHT FORWARDER"
	docData["shipper_tax_id"] = ctx.IdentityBlock
	siPkg := product.PackagingType
	if shipment != nil && shipment.PackageType != "" {
		siPkg = shipment.PackageType
	} else if product.PackageType != "" {
		siPkg = product.PackageType
	}
	docData["packaging"] = siPkg

	// Place of Receipt (Inland Origin) & Place of Delivery (Final Destination)
	dest := ResolveDestinationContext(ctx)
	pol := dest.PortOfLoading
	pod := dest.PortOfDischarge
	buyerAddr := fmt.Sprintf("%v", docData["buyer_address"])
	containerNo := fmt.Sprintf("%v", docData["container_no"])
	originCity := pol
	if pr, ok := extraData["place_of_receipt"]; ok && pr != "" {
		originCity = pr
	}
	docData["place_of_receipt"] = originCity
	docData["port_of_loading"] = pol
	docData["port_loading"] = pol
	docData["port_of_discharge"] = pod
	docData["port_discharge"] = pod
	docData["port_of_destination"] = pod
	docData["destination_country"] = dest.CountryCode
	docData["country_of_destination"] = dest.CountryName
	docData["place_of_delivery"] = dest.FinalDestination
	docData["final_destination"] = dest.FinalDestination

	// Incoterm & Freight Breakdown (Incoterms 2020 Rules)
	isFreightCollect := product.Incoterm == "FOB" || product.Incoterm == "FCA" || product.Incoterm == "EXW" || product.Incoterm == "FAS"
	if ft, ok := extraData["freight_terms"]; ok && ft != "" {
		ftUpper := strings.ToUpper(ft)
		if strings.Contains(ftUpper, "COLLECT") {
			isFreightCollect = true
		} else if strings.Contains(ftUpper, "PREPAID") {
			isFreightCollect = false
		}
	}
	if isFreightCollect {
		docData["freight_terms"] = "FREIGHT COLLECT"
		docData["freight_payable_at"] = pod
	} else {
		docData["freight_terms"] = "FREIGHT PREPAID"
		docData["freight_payable_at"] = pol
	}

	payChan := doccatalog.ClassifyPaymentMethod(product.PaymentMethod)
	isDP := payChan.IsDP
	isDA := payChan.IsDA
	isSplitTT := payChan.IsTT && product.PaymentDepositPercent > 0 && product.PaymentDepositPercent < 100
	isTitleProtected := isDP || isDA || isSplitTT

	// Automated B/L Type & LC Compliance
	isLC := payChan.IsLC
	if isLC {
		docData["is_lc"] = "YES"
	} else {
		docData["is_lc"] = "NO"
	}

	// Hazardous / Dangerous Goods (IMDG / IATA Code)
	isHaz := false
	unNo := ""
	imdgClass := ""
	pkgGrp := ""
	dgName := product.ProductName
	dgPhone := ""

	if shipment != nil {
		if shipment.IsHazardous {
			isHaz = true
			unNo = shipment.UnNumber
			imdgClass = shipment.ImdgClass
			pkgGrp = shipment.PackingGroup
			if shipment.DgProperShippingName != "" {
				dgName = shipment.DgProperShippingName
			}
			dgPhone = shipment.DgEmergencyContact

			// Fallback empty fields to product master
			if unNo == "" {
				unNo = product.UnNumber
			}
			if imdgClass == "" {
				imdgClass = product.ImdgClass
			}
			if pkgGrp == "" {
				pkgGrp = product.PackingGroup
			}
			if dgPhone == "" {
				dgPhone = product.DgEmergencyContact
			}
		} else {
			isHaz = false
		}
	} else if product.IsHazardous {
		isHaz = true
		unNo = product.UnNumber
		imdgClass = product.ImdgClass
		pkgGrp = product.PackingGroup
		if product.DgProperShippingName != "" {
			dgName = product.DgProperShippingName
		}
		dgPhone = product.DgEmergencyContact
	}

	if isHaz {
		docData["is_hazardous"] = "YES"
		docData["un_number"] = unNo
		docData["imdg_class"] = imdgClass
		docData["packing_group"] = pkgGrp
		docData["dg_proper_shipping_name"] = dgName
		docData["dg_emergency_contact"] = dgPhone
		dgSummary := fmt.Sprintf("REGULATED HAZARDOUS CARGO: %s, %s", unNo, imdgClass)
		if pkgGrp != "" {
			dgSummary += fmt.Sprintf(", PG %s", pkgGrp)
		}
		if dgPhone != "" {
			dgSummary += fmt.Sprintf(" | 24/7 Emergency Tel: %s", dgPhone)
		}
		docData["dg_declaration"] = dgSummary
	} else {
		docData["is_hazardous"] = "NO"
		docData["dg_declaration"] = "Non-Hazardous / Non-DG (IMDG / IATA Non-Restricted)"
	}

	if isTitleProtected || isLC {
		docData["bl_type"] = "NEGOTIABLE BILL OF LADING"
		docData["bl_type_negotiable"] = "true"
		docData["bl_type_waybill"] = "false"
	} else {
		docData["bl_type"] = "EXPRESS SEA WAYBILL"
		docData["bl_type_negotiable"] = "false"
		docData["bl_type_waybill"] = "true"
	}

	if isTitleProtected {
		docData["consignee_name"] = "TO ORDER OF SHIPPER (TITLE RETAINED PENDING PAYMENT)"
		docData["consignee_address"] = "TITLE RETAINED PENDING PAYMENT — TO ORDER OF SHIPPER"
		docData["notify_party"] = lead.OrganizationName + " (" + lead.ContactName + ") / " + dest.CountryName
		docData["special_instructions"] = "TITLE PROTECTION: ISSUE NEGOTIABLE OCEAN BILL OF LADING 'TO ORDER OF SHIPPER'. DO NOT ISSUE STRAIGHT B/L OR SURRENDER CARGO WITHOUT SHIPPER'S WRITTEN TELEX RELEASE OR ORIGINAL ENDORSED B/L."
		blInstructions := fmt.Sprintf("Shipper: %s, Consignee: TO ORDER OF SHIPPER, Notify Party: %s, Description: %s, Freight: %s",
			firmProfile.CompanyName, lead.OrganizationName, product.ProductName, docData["freight_terms"])
		docData["bl_instructions"] = blInstructions
	} else {
		docData["consignee_name"] = lead.OrganizationName
		if docData["consignee_name"] == "" {
			docData["consignee_name"] = lead.ContactName
		}
		docData["consignee_address"] = buyerAddr
		docData["notify_party"] = lead.OrganizationName
		docData["special_instructions"] = "PLN: SHIPMENT WITHIN VALIDITY PERIOD. ALL DOCUMENTS TO BE SENT ACCORDING TO AGREED TERMS."
		blInstructions := fmt.Sprintf("Shipper: %s, Consignee: %s, Notify Party: %s, Description: %s, Freight: %s",
			firmProfile.CompanyName, lead.ContactName, lead.ContactName, product.ProductName, docData["freight_terms"])
		docData["bl_instructions"] = blInstructions
	}

	// 1st Notify Party
	notifyName := product.NotifyPartyName
	if notifyName == "" {
		notifyName = lead.OrganizationName
	}
	notifyAddr := product.NotifyPartyAddress
	if notifyAddr == "" {
		notifyAddr = buyerAddr
	}
	if shipment != nil && shipment.NotifyPartyName != "" {
		notifyName = shipment.NotifyPartyName
	}
	if shipment != nil && shipment.NotifyPartyAddress != "" {
		notifyAddr = shipment.NotifyPartyAddress
	}
	docData["notify_party_name"] = notifyName
	docData["notify_party_address"] = notifyAddr

	// 2nd Notify Party (Also Notify / Destination Clearing Broker)
	alsoNotifyName := "SAME AS NOTIFY PARTY"
	alsoNotifyAddr := "CARRIER DESTINATION PORT AGENT / LOCAL CLEARANCE BROKER"
	if shipment != nil && shipment.AlsoNotifyName != "" {
		alsoNotifyName = shipment.AlsoNotifyName
		if shipment.AlsoNotifyAddress != "" {
			alsoNotifyAddr = shipment.AlsoNotifyAddress
		}
	} else if product.AlsoNotifyName != "" {
		alsoNotifyName = product.AlsoNotifyName
		if product.AlsoNotifyAddress != "" {
			alsoNotifyAddr = product.AlsoNotifyAddress
		}
	} else if an, ok := extraData["also_notify_name"]; ok && an != "" {
		alsoNotifyName = an
		if aa, ok := extraData["also_notify_address"]; ok && aa != "" {
			alsoNotifyAddr = aa
		}
	}
	docData["also_notify_name"] = alsoNotifyName
	docData["also_notify_address"] = alsoNotifyAddr

	// Booking Number & Statutory Maritime Additions
	bookingNo := ""
	if shipment != nil && shipment.BlNumber != "" {
		bookingNo = shipment.BlNumber
	}
	if bookingNo == "" && product.BlAwbNumber != "" {
		bookingNo = product.BlAwbNumber
	}
	if bookingNo == "" {
		bookingNo = "Pending Carrier Booking"
	}
	docData["booking_number"] = bookingNo

	// IMO SOLAS VGM Method
	vgmMethod := product.VgmMethod
	if shipment != nil && shipment.VGMMethod != "" {
		vgmMethod = shipment.VGMMethod
	}
	if vgmMethod == "" {
		vgmMethod = "Method 2 — Calculation"
	}
	docData["vgm_method"] = vgmMethod

	docData["seller_signature"] = firmProfile.SignaturePath

	// Multi-Container & Line Items Extraction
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

	wtUnit := ctx.Metrics.DeclaredUnit
	if wtUnit == "" {
		if shipment != nil && shipment.WeightUnit != "" {
			wtUnit = shipment.WeightUnit
		} else if product.WeightUnit != "" {
			wtUnit = product.WeightUnit
		} else {
			wtUnit = "KG"
		}
	}
	docData["weight_unit"] = wtUnit

	originLineCountry := product.OriginCountry
	if originLineCountry == "" {
		originLineCountry = firmProfile.FirmCountry
	}
	originLineCountryName := GetCountryName(originLineCountry)

	// Relational Line Items from Shipment (The SSoT)
	var lineItems []map[string]interface{}
	if shipment != nil && len(shipment.LineItems) > 0 {
		for _, li := range shipment.LineItems {
			liMap := map[string]interface{}{
				"container_no":   li.ContainerNo,
				"description":    li.Description,
				"hs_code":        li.HsCode,
				"shipping_marks": li.ShippingMarks,
				"pkgs":           fmt.Sprintf("%d", li.TotalPkgs),
				"pkg_type":       li.PackageType,
				"gross_weight":   fmt.Sprintf("%.3f %s", li.GrossWeight, wtUnit),
				"net_weight":     fmt.Sprintf("%.3f %s", li.NetWeight, wtUnit),
				"cbm":            fmt.Sprintf("%.3f", li.Cbm),
				"dimensions":     li.Dimensions,
				"origin_country": originLineCountryName,
			}
			if liMap["description"] == "" {
				liMap["description"] = product.ProductName
			}
			if liMap["hs_code"] == "" {
				liMap["hs_code"] = product.HsCode
			}
			if liMap["shipping_marks"] == "" {
				liMap["shipping_marks"] = docData["shipping_marks"]
			}
			lineItems = append(lineItems, liMap)
		}
	}

	// Fallback single container if no containers found
	if len(containers) == 0 {
		sealNo := product.SealNo
		if s, ok := docData["seal_no"].(string); ok && s != "" {
			sealNo = s
		}
		cType := product.ContainerType
		if shipment != nil && shipment.ContainerType != "" {
			cType = shipment.ContainerType
		}
		if cType == "" {
			cType = "20' Dry Standard"
		}
		tareVal := 2200.0
		if strings.Contains(strings.ToLower(cType), "40") {
			tareVal = 3800.0
		}
		singleCont := map[string]interface{}{
			"container_no":   containerNo,
			"seal_no":        sealNo,
			"container_type": cType,
			"tare_weight":    fmt.Sprintf("%.0f KG", tareVal),
		}
		containers = append(containers, singleCont)
	}

	// Map line items to containers and calculate individual container weights, pkgs, CBM, and VGM
	var totalGrossWeight float64
	var totalNetWeight float64
	var totalPkgs int
	var totalCBM float64

	for i, c := range containers {
		cNo, _ := c["container_no"].(string)
		if cNo == "" {
			cNo, _ = c["container_number"].(string)
		}

		// Find line items belonging to this container
		var matchingItems []map[string]interface{}
		for _, li := range lineItems {
			liContNo, _ := li["container_no"].(string)
			if liContNo == cNo || (len(containers) == 1 && liContNo == "") {
				matchingItems = append(matchingItems, li)
			}
		}

		var contGross float64
		var contNet float64
		var contPkgs int
		var contCbm float64
		var contDesc []string
		var contHsCode string
		var contMarks string
		var contPkgType string
		var contDims string

		for _, mi := range matchingItems {
			var gw float64
			fmt.Sscanf(fmt.Sprintf("%v", mi["gross_weight"]), "%f", &gw)
			contGross += gw

			var nw float64
			fmt.Sscanf(fmt.Sprintf("%v", mi["net_weight"]), "%f", &nw)
			contNet += nw

			var cbmVal float64
			fmt.Sscanf(fmt.Sprintf("%v", mi["cbm"]), "%f", &cbmVal)
			contCbm += cbmVal

			var pVal int
			fmt.Sscanf(fmt.Sprintf("%v", mi["pkgs"]), "%d", &pVal)
			contPkgs += pVal

			if d, ok := mi["description"].(string); ok && d != "" {
				contDesc = append(contDesc, d)
			}
			if hs, ok := mi["hs_code"].(string); ok && hs != "" && contHsCode == "" {
				contHsCode = hs
			}
			if m, ok := mi["shipping_marks"].(string); ok && m != "" && contMarks == "" {
				contMarks = m
			}
			if pt, ok := mi["pkg_type"].(string); ok && pt != "" && contPkgType == "" {
				contPkgType = pt
			}
			if dm, ok := mi["dimensions"].(string); ok && dm != "" && contDims == "" {
				contDims = dm
			}
		}

		// Container Tare
		var contTare float64
		if tw, ok := c["tare_weight"]; ok {
			fmt.Sscanf(fmt.Sprintf("%v", tw), "%f", &contTare)
		}
		if contTare <= 0 {
			cType, _ := c["type"].(string)
			if cType == "" {
				cType, _ = c["container_type"].(string)
			}
			if strings.Contains(strings.ToLower(cType), "40") {
				contTare = 3800.0
			} else {
				contTare = 2200.0
			}
		}
		c["tare_weight"] = fmt.Sprintf("%.0f KG", contTare)

		// If line items matched this container, set container-specific details
		if len(matchingItems) > 0 {
			if contGross > 0 {
				c["gross_weight"] = fmt.Sprintf("%.3f %s", contGross, wtUnit)
				c["vgm"] = fmt.Sprintf("%.3f %s", contGross+contTare, wtUnit)
			}
			if contNet > 0 {
				c["net_weight"] = fmt.Sprintf("%.3f %s", contNet, wtUnit)
			}
			if contPkgs > 0 {
				c["packages"] = fmt.Sprintf("%d", contPkgs)
				c["pkgs"] = fmt.Sprintf("%d", contPkgs)
			}
			if contPkgType != "" {
				c["package_type"] = contPkgType
				c["pkg_type"] = contPkgType
			}
			if contCbm > 0 {
				c["cbm"] = fmt.Sprintf("%.3f", contCbm)
			}
			if contDims != "" {
				c["dimensions"] = contDims
			}
			if contMarks != "" {
				c["shipping_marks"] = contMarks
			}
			if len(contDesc) > 0 {
				c["description"] = strings.Join(contDesc, ", ")
			}
			if contHsCode != "" {
				c["hs_code"] = contHsCode
			}
		} else if len(containers) == 1 {
			// Single container fallback if no line items exist
			var gw float64
			fmt.Sscanf(fmt.Sprintf("%v", docData["gross_weight"]), "%f", &gw)
			if gw > 0 {
				c["gross_weight"] = docData["gross_weight"]
				c["vgm"] = fmt.Sprintf("%.3f %s", gw+contTare, wtUnit)
			}
			c["net_weight"] = docData["net_weight"]
			c["packages"] = docData["total_packages"]
			c["pkgs"] = docData["total_packages"]
			c["package_type"] = docData["package_type"]
			c["cbm"] = docData["cbm"]
			c["dimensions"] = docData["dimensions_cm"]
			c["shipping_marks"] = docData["shipping_marks"]
			c["description"] = docData["product_name"]
			c["hs_code"] = docData["hs_code"]
		}

		totalGrossWeight += contGross
		totalNetWeight += contNet
		totalPkgs += contPkgs
		totalCBM += contCbm

		containers[i] = c
	}

	// Update consignment totals if line items provided aggregate values
	if totalGrossWeight > 0 {
		docData["gross_weight"] = fmt.Sprintf("%.3f %s", totalGrossWeight, wtUnit)
	}
	if totalNetWeight > 0 {
		docData["net_weight"] = fmt.Sprintf("%.3f %s", totalNetWeight, wtUnit)
	}
	if totalPkgs > 0 {
		docData["total_packages"] = fmt.Sprintf("%d", totalPkgs)
	}
	if totalCBM > 0 {
		docData["cbm"] = fmt.Sprintf("%.3f", totalCBM)
	}

	// If no line items, create at least 1 synthetic line item
	if len(lineItems) == 0 {
		item := map[string]interface{}{
			"description":    product.ProductName,
			"hs_code":        product.HsCode,
			"shipping_marks": docData["shipping_marks"],
			"origin_country": originLineCountryName,
			"pkg_type":       docData["package_type"],
			"pkgs":           docData["total_packages"],
			"gross_weight":   docData["gross_weight"],
			"net_weight":     docData["net_weight"],
			"cbm":            docData["cbm"],
			"dimensions":     docData["dimensions_cm"],
			"container_no":   containerNo,
		}
		lineItems = append(lineItems, item)
	}

	docData["containers"] = containers
	docData["line_items"] = lineItems

	userMustFill = []string{"forwarder_name", "freight_terms"}

	return docData, userMustFill
}

func (g *ShippingInstructionsGenerator) Validate(ctx *GenerationContext) []models.ValidationError {
	errors := ValidateCommon(ctx.Product, ctx.Lead, ctx.FirmProfile)

	addErr := func(field, curr, fixLoc, msg string) {
		errors = append(errors, models.ValidationError{
			FieldName:    field,
			CurrentValue: curr,
			FixLocation:  fixLoc,
			Message:      msg,
		})
	}

	if v := ctx.ExtraData["forwarder_name"]; v == "" {
		addErr("Forwarder Name", "", "Form Input", "Cannot be empty")
	}

	return errors
}
