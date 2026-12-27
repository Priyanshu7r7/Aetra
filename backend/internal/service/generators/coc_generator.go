package generators

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/utils"
)

// CertificateOfConformityGenerator produces an ISO/IEC 17050-1 conformant Manufacturer's Certificate of Conformity
type CertificateOfConformityGenerator struct{}

func (g *CertificateOfConformityGenerator) Validate(ctx *GenerationContext) []models.ValidationError {
	var errs []models.ValidationError

	if ctx.FirmProfile.CompanyName == "" {
		errs = append(errs, models.ValidationError{
			FieldName: "firm_name",
			Message:   "Manufacturer / Exporter company name is required.",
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

	if ctx.Product.ProductName == "" {
		errs = append(errs, models.ValidationError{
			FieldName: "product_name",
			Message:   "Product / Merchandise description is required.",
		})
	}

	return errs
}

func (g *CertificateOfConformityGenerator) GenerateData(ctx *GenerationContext) (map[string]interface{}, []string) {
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
	docData["doc_title"] = "MANUFACTURER'S CERTIFICATE OF CONFORMITY"
	docData["doc_subtitle"] = "Supplier's Declaration of Conformity (SDoC) • ISO/IEC 17050-1 & 17050-2 • ICC UCP 600 Art. 14 Compliant"
	docData["governing_standard"] = "ISO/IEC 17050-1:2004 • ISO/IEC 17050-2:2004 • WTO TBT Agreement Art. 5 & 6 • ICC UCP 600"

	// 2. Issuer / Manufacturer Profile (SSOT: FirmProfile)
	shipperName := firmProfile.CompanyName
	if shipperName == "" {
		shipperName = "Manufacturing & Exporting Facility"
		userMustFill = append(userMustFill, "shipper_name")
	}
	shipperAddress := firmProfile.CompanyAddress
	if shipperAddress == "" {
		shipperAddress = "Industrial Export Zone"
		userMustFill = append(userMustFill, "shipper_address")
	}
	docData["shipper_name"] = shipperName
	docData["shipper_address"] = shipperAddress
	docData["shipper_phone"] = firmProfile.Phone
	docData["shipper_email"] = firmProfile.Email
	docData["shipper_country"] = firmProfile.FirmCountry

	// Universal Multi-Country Tax Identifier
	taxID := firmProfile.IECCode
	taxLabel := "IEC"
	if taxID == "" {
		taxID = firmProfile.EinNumber
		taxLabel = "EIN"
	}
	if taxID == "" {
		taxID = firmProfile.VatNumber
		taxLabel = "VAT / EORI"
	}
	if taxID == "" {
		taxID = firmProfile.GSTIN
		taxLabel = "GSTIN"
	}
	if taxID == "" {
		taxID = "TAX-ID-PENDING"
		taxLabel = "TAX ID"
		userMustFill = append(userMustFill, "exporter_tax_id")
	}
	docData["tax_id"] = taxID
	docData["tax_label"] = taxLabel
	docData["shipper_tax_id"] = taxID
	docData["shipper_tax_label"] = taxLabel

	// 3. Buyer / Consignee Profile (SSOT: Lead)
	consigneeName := lead.OrganizationName
	if consigneeName == "" {
		consigneeName = lead.ContactName
	}
	if consigneeName == "" {
		consigneeName = "Import Consignee Entity"
		userMustFill = append(userMustFill, "consignee_name")
	}
	consigneeAddress := lead.BuyerAddress
	if consigneeAddress == "" {
		consigneeAddress = "Destination Commercial Terminal"
		userMustFill = append(userMustFill, "consignee_address")
	}
	dest := ResolveDestinationContext(ctx)
	docData["consignee_name"] = consigneeName
	docData["consignee_address"] = consigneeAddress
	docData["consignee_country"] = dest.CountryCode

	destCountry := dest.CountryCode
	if destCountry == "" {
		destCountry = "GLOBAL"
	}
	docData["destination_country"] = destCountry
	countryName := dest.CountryName
	if countryName == "" {
		countryName = destCountry
	}
	docData["destination_country_name"] = countryName
	docData["country_of_destination"] = countryName

	// 4. Commercial & Transport Traceability Linkage
	invoiceNo := extraData["commercial_invoice_no"]
	invoiceDate := extraData["commercial_invoice_date"]
	if invoiceNo == "" {
		invoiceNo = "CI-" + docNumber
	}
	if invoiceDate == "" {
		invoiceDate = today
	}
	docData["commercial_invoice_no"] = invoiceNo
	docData["commercial_invoice_date"] = invoiceDate

	blNumber := extraData["bl_awb_no"]
	if blNumber == "" && shipment != nil && shipment.BlNumber != "" {
		blNumber = shipment.BlNumber
	}
	if blNumber == "" {
		blNumber = "BL-TO-BE-ISSUED"
	}
	docData["bl_awb_no"] = blNumber

	pol := dest.PortOfLoading
	pod := dest.PortOfDischarge
	if pol == "" {
		pol = "Origin Sea/Air Terminal"
	}
	if pod == "" {
		pod = "Destination Sea/Air Terminal"
	}
	docData["port_of_loading"] = pol
	docData["port_of_discharge"] = pod
	docData["port_of_destination"] = pod
	docData["final_destination"] = dest.FinalDestination

	containerNo := extraData["container_no"]
	sealNo := extraData["seal_no"]

	// Enterprise Multi-Tier Resolution for Container & Seal Number:
	// Priority 1: extraData
	// Priority 2: shipment.ContainersData (JSONB array from frontend shipment form)
	// Priority 3: shipment.Containers (relational records)
	// Priority 4: product.ContainersData (JSONB)
	// Priority 5: product.ContainerNumber / product.SealNo
	if containerNo == "" || sealNo == "" {
		if shipment != nil && len(shipment.ContainersData) > 0 {
			var conts []map[string]interface{}
			if err := json.Unmarshal(shipment.ContainersData, &conts); err == nil && len(conts) > 0 {
				if containerNo == "" {
					if cNo, ok := conts[0]["container_no"].(string); ok && cNo != "" {
						containerNo = cNo
					}
				}
				if sealNo == "" {
					if sNo, ok := conts[0]["seal_no"].(string); ok && sNo != "" {
						sealNo = sNo
					}
				}
			}
		}
	}
	if containerNo == "" && shipment != nil && len(shipment.Containers) > 0 {
		containerNo = shipment.Containers[0].ContainerNo
	}
	if containerNo == "" || sealNo == "" {
		if len(product.ContainersData) > 0 {
			var conts []map[string]interface{}
			if err := json.Unmarshal(product.ContainersData, &conts); err == nil && len(conts) > 0 {
				if containerNo == "" {
					if cNo, ok := conts[0]["container_no"].(string); ok && cNo != "" {
						containerNo = cNo
					}
				}
				if sealNo == "" {
					if sNo, ok := conts[0]["seal_no"].(string); ok && sNo != "" {
						sealNo = sNo
					}
				}
			}
		}
	}
	if containerNo == "" && product.ContainerNumber != "" {
		containerNo = product.ContainerNumber
	}
	if sealNo == "" && product.SealNo != "" {
		sealNo = product.SealNo
	}

	if containerNo == "" {
		containerNo = "PENDING DISPATCH"
	}
	if sealNo == "" {
		sealNo = "PENDING DISPATCH"
	}
	docData["container_no"] = containerNo
	docData["seal_no"] = sealNo

	// 5. Product & Technical Object of Declaration (SSOT: LeadProduct)
	productName := product.ProductName
	if productName == "" {
		productName = "Export Merchandise"
		userMustFill = append(userMustFill, "product_name")
	}
	docData["product_name"] = productName
	docData["product_description"] = extraData["product_description"]
	if docData["product_description"] == "" {
		docData["product_description"] = productName
	}

	hsCode := product.HsCode
	if hsCode == "" {
		hsCode = extraData["hs_code"]
	}
	if hsCode == "" {
		hsCode = "0000.00"
		userMustFill = append(userMustFill, "hs_code")
	}
	docData["hs_code"] = hsCode

	// Quantities & Packaging (Prioritize partial shipment metrics over whole-deal total)
	qtyStr := extraData["quantity"]
	if qtyStr == "" && ctx.Metrics.QuantityWithUnit != "" {
		qtyStr = ctx.Metrics.QuantityWithUnit
	}
	if qtyStr == "" && shipment != nil && shipment.ShipmentQty > 0 {
		unit := shipment.WeightUnit
		if unit == "" {
			unit = product.EstimatedQtyUnit
		}
		if unit == "" {
			unit = "Units"
		}
		qtyStr = fmt.Sprintf("%.2f %s", shipment.ShipmentQty, unit)
	}
	if qtyStr == "" && shipment != nil && shipment.NetWeight > 0 {
		wtUnit := shipment.WeightUnit
		if wtUnit == "" {
			wtUnit = "KG"
		}
		qtyStr = fmt.Sprintf("%.2f %s", shipment.NetWeight, wtUnit)
	}
	if qtyStr == "" && shipment == nil && product.EstimatedQty > 0 {
		unit := product.EstimatedQtyUnit
		if unit == "" {
			unit = "Units"
		}
		qtyStr = fmt.Sprintf("%.2f %s", product.EstimatedQty, unit)
	}
	if qtyStr == "" && shipment == nil && product.NetWeight > 0 {
		wtUnit := product.WeightUnit
		if wtUnit == "" {
			wtUnit = "KG"
		}
		qtyStr = fmt.Sprintf("%.2f %s", product.NetWeight, wtUnit)
	}
	if qtyStr == "" {
		qtyStr = "As per Packing List"
	}
	docData["quantity"] = qtyStr

	packagesStr := extraData["packages"]
	if packagesStr == "" && ctx.Metrics.TotalPackagesStr != "" {
		packagesStr = ctx.Metrics.TotalPackagesStr
	}
	if packagesStr == "" && shipment != nil && shipment.TotalPackages > 0 {
		pkgType := shipment.PackageType
		if pkgType == "" {
			pkgType = product.PackageType
		}
		if pkgType == "" {
			pkgType = product.PackagingType
		}
		if pkgType == "" {
			pkgType = "Packages"
		}
		packagesStr = fmt.Sprintf("%d %s", shipment.TotalPackages, pkgType)
	}
	if packagesStr == "" && shipment == nil && product.TotalPackages > 0 {
		pkgType := product.PackageType
		if pkgType == "" {
			pkgType = product.PackagingType
		}
		if pkgType == "" {
			pkgType = "Packages"
		}
		packagesStr = fmt.Sprintf("%d %s", product.TotalPackages, pkgType)
	}
	if packagesStr == "" && product.PackageType != "" {
		packagesStr = product.PackageType
	} else if packagesStr == "" && product.PackagingType != "" {
		packagesStr = product.PackagingType
	}
	if packagesStr == "" {
		packagesStr = "Export Standard Packaging"
	}
	docData["packages"] = packagesStr

	// Production Batch / Lot Traceability
	batchNo := extraData["batch_lot_no"]
	if batchNo == "" {
		batchNo = extraData["batch_no"]
	}
	if batchNo == "" {
		batchNo = fmt.Sprintf("LOT-%d-%s", time.Now().Year(), strings.ReplaceAll(docNumber, "-", ""))
	}
	docData["batch_lot_no"] = batchNo

	prodDate := extraData["production_date"]
	if prodDate == "" {
		prodDate = time.Now().AddDate(0, -1, 0).Format("02 Jan 2006")
	}
	docData["production_date"] = prodDate

	expDate := extraData["expiry_date"]
	if expDate == "" {
		expDate = time.Now().AddDate(2, 0, 0).Format("02 Jan 2006")
	}
	docData["expiry_date"] = expDate

	// 6. Standards Trie Lookup (DSA: O(k) Prefix Match)
	category, matchedStandards := utils.LookupStandards(hsCode)
	docData["standards_category"] = category

	// Allow user to supply extra custom standards
	var allStandards []string
	if custom := extraData["custom_standards"]; custom != "" {
		for _, s := range strings.Split(custom, ";") {
			s = strings.TrimSpace(s)
			if s != "" {
				allStandards = append(allStandards, s)
			}
		}
	}
	for _, std := range matchedStandards {
		allStandards = append(allStandards, std)
	}
	docData["standards_list"] = allStandards
	docData["standards_count"] = len(allStandards)

	// 7. Destination Regulatory Matrix (DSA: O(1) Rule Lookup)
	regRule := utils.GetRegulatoryRequirement(destCountry)
	docData["reg_regime"] = string(regRule.Regime)
	docData["reg_program_name"] = regRule.ProgramName
	docData["reg_alert_message"] = regRule.AlertMessage
	docData["reg_mandatory_body"] = regRule.MandatoryBody
	docData["reg_requires_license_ref"] = regRule.RequiresLicenseRef

	// 8. Layer 2: Third-Party & Testing Laboratory Block
	thirdPartyCertNo := extraData["third_party_cert_no"]
	if thirdPartyCertNo == "" {
		thirdPartyCertNo = product.ThirdPartyCertNo
	}
	if thirdPartyCertNo == "" && regRule.RequiresLicenseRef {
		thirdPartyCertNo = extraData["license_no"]
	}
	if thirdPartyCertNo == "" && strings.Contains(strings.ToUpper(product.Specifications), "CERT") {
		thirdPartyCertNo = product.Specifications
	}
	thirdPartyBody := extraData["third_party_body"]
	if thirdPartyBody == "" {
		thirdPartyBody = regRule.MandatoryBody
	}
	labReportNo := extraData["lab_report_no"]
	if labReportNo == "" {
		if batchNo != "" && batchNo != "—" {
			labReportNo = "Internal QC Batch Release (" + batchNo + ")"
		} else {
			labReportNo = "Manufacturer Pre-Shipment Quality Inspection Release"
		}
	}
	labTestDate := extraData["lab_test_date"]
	if labTestDate == "" {
		if prodDate != "" && prodDate != "—" {
			labTestDate = prodDate
		} else {
			labTestDate = time.Now().Format("02 Jan 2006")
		}
	}
	labName := extraData["lab_name"]
	if labName == "" {
		if thirdPartyCertNo != "" {
			labName = thirdPartyBody + " Authorized Conformity Inspection"
		} else {
			labName = "Manufacturer QA & Quality Inspection Laboratory (ISO 17025 Accredited)"
		}
	}

	docData["third_party_cert_no"] = thirdPartyCertNo
	docData["third_party_body"] = thirdPartyBody
	docData["lab_report_no"] = labReportNo
	docData["lab_test_date"] = labTestDate
	docData["lab_name"] = labName
	docData["has_third_party_ref"] = (thirdPartyCertNo != "")

	// 9. Legally Binding Conformity Statement
	conformityText := extraData["conformity_statement"]
	if conformityText == "" {
		conformityText = fmt.Sprintf(
			"We, %s, hereby declare under our sole legal responsibility that the merchandise described above "+
				"conforms strictly to the normative specifications, cited international standards, and terms of the purchase contract. "+
				"The products were manufactured under an audited Quality Management System and have successfully passed all quality assurance, "+
				"dimensional, and safety acceptance testing prior to packaging and dispatch.",
			shipperName,
		)
	}
	docData["conformity_statement"] = conformityText

	// 10. Cryptographic Tamper-Proof Hash & Public Verification Link
	payloadToHash := fmt.Sprintf(
		"DOC:%s|TAX:%s|INV:%s|BATCH:%s|DEST:%s|STDS:%s|DATE:%s",
		docNumber, taxID, invoiceNo, batchNo, destCountry, strings.Join(allStandards, ","), today,
	)
	hashSum := sha256.Sum256([]byte(payloadToHash))
	hashHex := hex.EncodeToString(hashSum[:])
	docData["verification_hash"] = hashHex
	docData["verification_qr_url"] = "https://app.revoxim.com/verify/coc/" + hashHex

	// 11. Signatory (SSOT: FirmProfile + ExtraData)
	signatoryName := shipperName + " Authorized Representative"
	if extraData["signatory_name"] != "" {
		signatoryName = extraData["signatory_name"]
	}
	signatoryDesignation := "Director of Quality Assurance & Export Compliance"
	if extraData["signatory_designation"] != "" {
		signatoryDesignation = extraData["signatory_designation"]
	} else if extraData["signatory_title"] != "" {
		signatoryDesignation = extraData["signatory_title"]
	}
	docData["signatory_name"] = strings.ToUpper(signatoryName)
	docData["signatory_designation"] = signatoryDesignation
	docData["signatory_place"] = pol

	return docData, userMustFill
}
