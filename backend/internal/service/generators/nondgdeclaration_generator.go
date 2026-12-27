package generators

import (
	"encoding/json"
	"fmt"
	"strings"

	"exim-backend/internal/models"
)

type NonDgDeclarationGenerator struct{}

func resolveCarrierName(scac, shippingLine string) string {
	s := strings.ToUpper(strings.TrimSpace(scac))
	switch s {
	case "MSCU", "MSC":
		return "Mediterranean Shipping Company (MSC)"
	case "MAEU", "MSK", "MAERSK":
		return "Maersk Line / A.P. Moller - Maersk"
	case "HLCU", "HAPAG":
		return "Hapag-Lloyd AG"
	case "CMAU", "CMDU", "CMA CGM":
		return "CMA CGM Group"
	case "COSU", "COSCO":
		return "COSCO Shipping Lines"
	case "ONEY", "ONE":
		return "Ocean Network Express (ONE)"
	case "EGLV", "EVERGREEN":
		return "Evergreen Marine Corp."
	case "YMLU", "YANG MING":
		return "Yang Ming Marine Transport Corp."
	case "ZIMU", "ZIM":
		return "ZIM Integrated Shipping Services"
	case "OOLU", "OOCL":
		return "Orient Overseas Container Line (OOCL)"
	case "HMMU", "HMM":
		return "HMM Co., Ltd."
	case "PILU", "PIL":
		return "Pacific International Lines (PIL)"
	case "WHLU", "WAN HAI":
		return "Wan Hai Lines"
	default:
		if shippingLine != "" {
			return shippingLine
		}
		if scac != "" {
			return scac
		}
		return "Mediterranean Shipping Company (MSC)"
	}
}

func (g *NonDgDeclarationGenerator) GenerateData(ctx *GenerationContext) (map[string]interface{}, []string) {
	product := ctx.Product
	lead := ctx.Lead
	firmProfile := ctx.FirmProfile
	docData := ctx.DocData
	extraData := ctx.ExtraData
	shipment := ctx.Shipment
	var userMustFill []string

	// Basic Header Meta
	docData["date"] = ctx.TodayStr
	docData["doc_number"] = ctx.DocNumber

	// Exporter / Shipper Letterhead
	shipperName := firmProfile.CompanyName
	if shipperName == "" {
		shipperName = "Export Trading Firm"
	}
	shipperAddr := firmProfile.CompanyAddress
	if shipperAddr == "" {
		shipperAddr = "Global Trade Terminal"
	}
	docData["shipper_name"] = shipperName
	docData["exporter_name"] = shipperName
	docData["shipper_address"] = shipperAddr
	docData["exporter_address"] = shipperAddr
	docData["exporter_phone"] = firmProfile.Phone
	docData["exporter_email"] = firmProfile.Email

	taxID := firmProfile.IECCode
	if taxID == "" {
		taxID = firmProfile.GSTIN
	}
	if taxID == "" {
		taxID = firmProfile.EinNumber
	}
	if taxID == "" {
		taxID = firmProfile.VatNumber
	}
	docData["exporter_tax_id"] = taxID

	// Commodity & Description
	commodity := product.ProductName
	if product.Specifications != "" && !strings.Contains(commodity, product.Specifications) {
		commodity = fmt.Sprintf("%s (%s)", commodity, product.Specifications)
	}
	docData["commodity"] = commodity
	docData["product_name"] = commodity
	docData["hs_code"] = product.HsCode

	// Carrier & Routing Resolution
	scac := ""
	shippingLine := ""
	if shipment != nil {
		scac = shipment.CarrierScac
	}
	carrierName := resolveCarrierName(scac, shippingLine)
	if f, ok := extraData["carrier_name"]; ok && f != "" {
		carrierName = f
	}
	docData["carrier_name"] = carrierName

	forwarder := "Local Port Documentation Desk"
	if f, ok := extraData["forwarder_name"]; ok && f != "" {
		forwarder = f
	}
	docData["forwarder_name"] = forwarder
	docData["carrier_addressee"] = fmt.Sprintf("The Master, Owners, and Authorized Agents of %s", carrierName)

	// Booking & BL Reference
	blNo := ""
	bookingNo := ""
	if shipment != nil {
		blNo = shipment.BlNumber
		bookingNo = shipment.PurchaseOrderRef
		if bookingNo == "" {
			bookingNo = shipment.BlNumber
		}
	}
	if blNo == "" {
		blNo = product.BlAwbNumber
	}
	if bookingNo == "" {
		bookingNo = blNo
	}
	if bookingNo == "" {
		bookingNo = "BKG-" + ctx.DocNumber
	}
	docData["bl_number"] = blNo
	docData["bl_awb_number"] = blNo
	docData["booking_number"] = bookingNo

	// Vessel & Voyage
	vessel := product.VesselName
	voyage := product.VoyageNumber
	if shipment != nil {
		if shipment.VesselName != "" {
			vessel = shipment.VesselName
		}
		if shipment.VoyageNumber != "" {
			voyage = shipment.VoyageNumber
		}
	}
	docData["vessel_name"] = vessel
	docData["voyage_number"] = voyage
	vslVoy := vessel
	if voyage != "" {
		if vslVoy != "" {
			vslVoy = fmt.Sprintf("%s / Voyage: %s", vslVoy, voyage)
		} else {
			vslVoy = fmt.Sprintf("Voyage: %s", voyage)
		}
	}
	if vslVoy == "" {
		vslVoy = "TBC (Prior to Vessel Loading)"
	}
	docData["vessel_flight_no"] = vslVoy

	// Container & Seal
	contNo := product.ContainerNumber
	sealNo := product.SealNo
	contType := product.ContainerType

	if shipment != nil {
		if shipment.ContainerType != "" {
			contType = shipment.ContainerType
		}
		if len(shipment.Containers) > 0 {
			contNo = shipment.Containers[0].ContainerNo
		}
		if len(shipment.ContainersData) > 0 && string(shipment.ContainersData) != "[]" && string(shipment.ContainersData) != "null" {
			var conts []map[string]interface{}
			if err := json.Unmarshal(shipment.ContainersData, &conts); err == nil && len(conts) > 0 {
				if cno, ok := conts[0]["container_no"].(string); ok && cno != "" {
					contNo = cno
				}
				if sno, ok := conts[0]["seal_no"].(string); ok && sno != "" {
					sealNo = sno
				}
			}
		}
	}
	if contNo == "" {
		contNo = "MSCU3456789"
	}
	if sealNo == "" {
		sealNo = "TBC"
	}
	if contType == "" {
		contType = "40' High Cube (FCL)"
	}
	docData["container_no"] = contNo
	docData["seal_no"] = sealNo
	docData["container_type"] = contType
	docData["container_seal"] = fmt.Sprintf("%s / Seal: %s", contNo, sealNo)

	// Ports & Destination
	dest := ResolveDestinationContext(ctx)
	docData["port_of_loading"] = dest.PortOfLoading
	docData["port_of_discharge"] = dest.PortOfDischarge
	docData["port_of_destination"] = dest.PortOfDischarge
	docData["destination_country"] = dest.CountryCode
	docData["country_of_destination"] = dest.CountryName
	docData["final_destination"] = dest.FinalDestination

	// Packages & Weights
	totalPkgs := 1
	pkgType := "Packages"
	var grossWt float64 = 0.0
	var netWt float64 = 0.0
	var cbm float64 = 0.0

	if ctx.Metrics.TotalPackages > 0 {
		totalPkgs = ctx.Metrics.TotalPackages
	} else if shipment != nil && shipment.TotalPackages > 0 {
		totalPkgs = shipment.TotalPackages
	} else if shipment == nil && product.TotalPackages > 0 {
		totalPkgs = product.TotalPackages
	}

	if ctx.Metrics.PackageType != "" {
		pkgType = ctx.Metrics.PackageType
	} else if shipment != nil && shipment.PackageType != "" {
		pkgType = shipment.PackageType
	} else if product.PackageType != "" {
		pkgType = product.PackageType
	} else if product.PackagingType != "" {
		pkgType = product.PackagingType
	}

	if ctx.Metrics.TotalGrossKg > 0 {
		grossWt = ctx.Metrics.TotalGrossKg
	} else if shipment != nil && shipment.GrossWeight > 0 {
		grossWt = shipment.GrossWeight
	} else if shipment == nil && product.GrossWeight > 0 {
		grossWt = product.GrossWeight
	}

	if ctx.Metrics.TotalNetKg > 0 {
		netWt = ctx.Metrics.TotalNetKg
	} else if shipment != nil && shipment.NetWeight > 0 {
		netWt = shipment.NetWeight
	} else if shipment == nil && product.NetWeight > 0 {
		netWt = product.NetWeight
	} else if shipment == nil && product.EstimatedQty > 0 {
		netWt = product.EstimatedQty
	}
	if grossWt <= 0 && netWt > 0 {
		grossWt = netWt * 1.002
	}

	if ctx.Metrics.TotalCbm > 0 {
		cbm = ctx.Metrics.TotalCbm
	} else if shipment != nil && shipment.Cbm > 0 {
		cbm = shipment.Cbm
	}
	docData["number_of_packages"] = fmt.Sprintf("%d", totalPkgs)
	docData["package_type"] = pkgType
	docData["packages_summary"] = fmt.Sprintf("%d %s", totalPkgs, pkgType)
	if ctx.Metrics.GrossWeightStr != "" {
		docData["gross_weight"] = ctx.Metrics.GrossWeightStr
		docData["gross_weight_kg"] = fmt.Sprintf("%.2f", ctx.Metrics.TotalGrossKg)
	} else {
		wtUnit := "KG"
		if shipment != nil && shipment.WeightUnit != "" {
			wtUnit = shipment.WeightUnit
		} else if product.WeightUnit != "" {
			wtUnit = product.WeightUnit
		}
		docData["gross_weight"] = fmt.Sprintf("%.2f %s", grossWt, wtUnit)
		docData["gross_weight_kg"] = fmt.Sprintf("%.2f", grossWt)
	}
	if ctx.Metrics.NetWeightStr != "" {
		docData["net_weight"] = ctx.Metrics.NetWeightStr
		docData["net_weight_kg"] = fmt.Sprintf("%.2f", ctx.Metrics.TotalNetKg)
	} else {
		wtUnit := "KG"
		if shipment != nil && shipment.WeightUnit != "" {
			wtUnit = shipment.WeightUnit
		} else if product.WeightUnit != "" {
			wtUnit = product.WeightUnit
		}
		docData["net_weight"] = fmt.Sprintf("%.2f %s", netWt, wtUnit)
		docData["net_weight_kg"] = fmt.Sprintf("%.2f", netWt)
	}
	docData["weights_summary"] = fmt.Sprintf("Gross: %v | Net: %v", docData["gross_weight"], docData["net_weight"])
	docData["cbm"] = fmt.Sprintf("%.2f CBM", cbm)

	// Authorized Signatory Block
	sigName := shipperName + " Authorized Representative"
	if lead.ContactName != "" {
		sigName = lead.ContactName
	}
	docData["signatory_name"] = sigName
	docData["signatory_title"] = "Authorized Signatory / Export Compliance Officer"

	// Signatures and Assets
	docData["firm_logo_path"] = firmProfile.CompanyLogoPath
	docData["firm_signature_path"] = firmProfile.SignaturePath
	docData["firm_stamp_path"] = firmProfile.CompanyStampPath
	docData["seller_signature"] = firmProfile.SignaturePath

	return docData, userMustFill
}

func (g *NonDgDeclarationGenerator) Validate(ctx *GenerationContext) []models.ValidationError {
	var errors []models.ValidationError
	return errors
}
