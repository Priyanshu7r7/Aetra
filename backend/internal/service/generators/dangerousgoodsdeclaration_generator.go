package generators

import (
	"encoding/json"
	"fmt"

	"exim-backend/internal/models"
)

type DangerousGoodsDeclarationGenerator struct{}

func (g *DangerousGoodsDeclarationGenerator) GenerateData(ctx *GenerationContext) (map[string]interface{}, []string) {
	product := ctx.Product
	lead := ctx.Lead
	_ = lead
	firmProfile := ctx.FirmProfile
	docData := ctx.DocData
	extraData := ctx.ExtraData
	shipment := ctx.Shipment
	var userMustFill []string

	docData["date"] = ctx.TodayStr
	docData["doc_number"] = ctx.DocNumber

	// Ensure route & destination context are fresh
	dest := ResolveDestinationContext(ctx)
	docData["port_of_loading"] = dest.PortOfLoading
	docData["port_of_discharge"] = dest.PortOfDischarge
	docData["port_of_destination"] = dest.PortOfDischarge
	docData["destination_country"] = dest.CountryCode
	docData["country_of_destination"] = dest.CountryName
	docData["final_destination"] = dest.FinalDestination

	// Freight Forwarder / Booking Reference (Box 8)
	forwarderName := "Carrier / Freight Forwarder Agent"
	if f, ok := extraData["forwarder_name"]; ok && f != "" {
		forwarderName = f
	}
	docData["forwarder_name"] = forwarderName

	bookingNo := "Pending Booking"
	if shipment != nil && shipment.BlNumber != "" {
		bookingNo = shipment.BlNumber
	} else if product.BlAwbNumber != "" {
		bookingNo = product.BlAwbNumber
	}
	docData["booking_number"] = bookingNo

	// Single Source of Truth Dangerous Goods Fields
	unNo := product.UnNumber
	imdgClass := product.ImdgClass
	packingGroup := product.PackingGroup
	dgName := product.DgProperShippingName
	if dgName == "" {
		dgName = product.ProductName
	}
	dgPhone := product.DgEmergencyContact

	if shipment != nil {
		if shipment.UnNumber != "" {
			unNo = shipment.UnNumber
		}
		if shipment.ImdgClass != "" {
			imdgClass = shipment.ImdgClass
		}
		if shipment.PackingGroup != "" {
			packingGroup = shipment.PackingGroup
		}
		if shipment.DgProperShippingName != "" {
			dgName = shipment.DgProperShippingName
		}
		if shipment.DgEmergencyContact != "" {
			dgPhone = shipment.DgEmergencyContact
		}
	}

	if unNo == "" {
		unNo = "UN REGULATED"
	}
	if imdgClass == "" {
		imdgClass = "Class 9: Miscellaneous DG"
	}
	if packingGroup == "" {
		packingGroup = "II"
	}
	if dgPhone == "" {
		dgPhone = "+1-800-535-5053 (CHEMTREC)"
	}

	docData["un_number"] = unNo
	docData["imdg_class"] = imdgClass
	docData["packing_group"] = packingGroup
	docData["dg_proper_shipping_name"] = dgName
	docData["dg_emergency_contact"] = dgPhone
	docData["flash_point"] = "N/A"
	docData["marine_pollutant"] = "NO"

	// Statutory IMDG Shipping String
	// e.g. "UN 3481, LITHIUM ION BATTERIES CONTAINED IN EQUIPMENT, Class 9, PG II"
	statutoryString := fmt.Sprintf("%s, %s, %s", unNo, dgName, imdgClass)
	if packingGroup != "" && packingGroup != "—" && packingGroup != "N/A" {
		statutoryString += fmt.Sprintf(", PG %s", packingGroup)
	}
	docData["statutory_imdg_string"] = statutoryString

	// Packaging, Quantities & Weights
	pkgCount := 1
	if product.TotalPackages > 0 && shipment == nil {
		pkgCount = product.TotalPackages
	}
	pkgType := product.PackagingType
	grossWt := 0.0
	if product.GrossWeight > 0 && shipment == nil {
		grossWt = product.GrossWeight
	}
	netWt := 0.0
	if product.NetWeight > 0 && shipment == nil {
		netWt = product.NetWeight
	}
	cbmVal := 0.0
	if product.Cbm > 0 && shipment == nil {
		cbmVal = product.Cbm
	}

	if ctx.Metrics.TotalPackages > 0 {
		pkgCount = ctx.Metrics.TotalPackages
	} else if shipment != nil && shipment.TotalPackages > 0 {
		pkgCount = shipment.TotalPackages
	}
	if ctx.Metrics.PackageType != "" {
		pkgType = ctx.Metrics.PackageType
	} else if shipment != nil && shipment.PackageType != "" {
		pkgType = shipment.PackageType
	}
	if ctx.Metrics.TotalGrossKg > 0 {
		grossWt = ctx.Metrics.TotalGrossKg
	} else if shipment != nil && shipment.GrossWeight > 0 {
		grossWt = shipment.GrossWeight
	}
	if ctx.Metrics.TotalNetKg > 0 {
		netWt = ctx.Metrics.TotalNetKg
	} else if shipment != nil && shipment.NetWeight > 0 {
		netWt = shipment.NetWeight
	}
	if ctx.Metrics.TotalCbm > 0 {
		cbmVal = ctx.Metrics.TotalCbm
	} else if shipment != nil && shipment.Cbm > 0 {
		cbmVal = shipment.Cbm
	}

	if pkgType == "" {
		pkgType = "Fibreboard Boxes / Pallets"
	}
	docData["package_type"] = pkgType
	docData["total_packages"] = fmt.Sprintf("%d", pkgCount)
	docData["packages_display"] = fmt.Sprintf("%d %s", pkgCount, pkgType)
	docData["gross_weight"] = fmt.Sprintf("%.2f KG", grossWt)
	docData["net_weight"] = fmt.Sprintf("%.2f KG", netWt)
	docData["cbm"] = fmt.Sprintf("%.2f CBM", cbmVal)
	docData["net_dg_quantity"] = fmt.Sprintf("%.2f KG", netWt)

	// Containers and Line Items extraction
	var containers []map[string]interface{}
	containerNo := "TBA"
	sealNo := "TBA"
	cType := "20' Dry Standard"
	tareWt := "2,200 KG"

	if shipment != nil && len(shipment.ContainersData) > 0 && string(shipment.ContainersData) != "[]" && string(shipment.ContainersData) != "null" {
		_ = json.Unmarshal(shipment.ContainersData, &containers)
	}
	if len(containers) > 0 {
		if c, ok := containers[0]["container_no"].(string); ok && c != "" {
			containerNo = c
		}
		if s, ok := containers[0]["seal_no"].(string); ok && s != "" {
			sealNo = s
		}
		if t, ok := containers[0]["type"].(string); ok && t != "" {
			cType = t
		}
		if tw, ok := containers[0]["tare_weight"].(string); ok && tw != "" {
			tareWt = tw
		}
	} else if product.ContainerNumber != "" {
		containerNo = product.ContainerNumber
		sealNo = product.SealNo
		if product.ContainerType != "" {
			cType = product.ContainerType
		}
	}

	docData["container_number"] = containerNo
	docData["container_no"] = containerNo
	docData["seal_no"] = sealNo
	docData["container_type"] = cType
	docData["tare_weight"] = tareWt

	// Signatures & Certificates
	docData["seller_signature"] = firmProfile.SignaturePath
	docData["seller_stamp"] = firmProfile.CompanyStampPath
	docData["firm_logo_path"] = firmProfile.CompanyLogoPath

	// Box 20 Container Packing Certificate Clause
	docData["box20_cpc_clause"] = "It is hereby certified that the goods mentioned above have been packed into the container/vehicle indicated in accordance with applicable provisions of IMDG Code 5.4.2."

	// Box 22 Shipper's Declaration Clause
	docData["box22_shippers_declaration"] = "I hereby declare that the contents of this consignment are fully and accurately described above by the proper shipping name, and are classified, packaged, marked and labelled/placarded, and are in all respects in proper condition for transport according to applicable international and national government regulations (IMDG Code / SOLAS Chapter VII)."

	return docData, userMustFill
}

func (g *DangerousGoodsDeclarationGenerator) Validate(ctx *GenerationContext) []models.ValidationError {
	var errors []models.ValidationError
	addErr := func(field, curr, fixLoc, msg string) {
		errors = append(errors, models.ValidationError{
			FieldName:    field,
			CurrentValue: curr,
			FixLocation:  fixLoc,
			Message:      msg,
		})
	}

	isHaz := ctx.Product.IsHazardous
	if ctx.Shipment != nil {
		isHaz = ctx.Shipment.IsHazardous
	}

	if isHaz {
		un := ctx.Product.UnNumber
		if ctx.Shipment != nil && ctx.Shipment.UnNumber != "" {
			un = ctx.Shipment.UnNumber
		}
		if un == "" {
			addErr("UN Number", "", "Shipment Details", "Mandatory for Dangerous Goods Declaration")
		}

		class := ctx.Product.ImdgClass
		if ctx.Shipment != nil && ctx.Shipment.ImdgClass != "" {
			class = ctx.Shipment.ImdgClass
		}
		if class == "" {
			addErr("IMDG Class", "", "Shipment Details", "Mandatory for Dangerous Goods Declaration")
		}
	}

	return errors
}
