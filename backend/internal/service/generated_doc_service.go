package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/repository"
	"exim-backend/internal/utils"
)

type GeneratedDocService struct {
	docRepo     *repository.GeneratedDocRepository
	leadRepo    *repository.LeadRepository
	firmRepo    *repository.FirmRepository
	leadService *LeadService
}

func NewGeneratedDocService(docRepo *repository.GeneratedDocRepository, leadRepo *repository.LeadRepository, firmRepo *repository.FirmRepository, leadService *LeadService) *GeneratedDocService {
	return &GeneratedDocService{docRepo: docRepo, leadRepo: leadRepo, firmRepo: firmRepo, leadService: leadService}
}

// generateDocNumberFormats creates the formatted doc_number string.
func (s *GeneratedDocService) generateDocNumberFormat(firmID uint, docType, firmCountry, firmName string) (string, error) {
	// prefix mappings
	prefixes := map[string]string{
		"Quotation":             "QT",
		"ProformaInvoice":       "PI",
		"SPA":                   "SC",
		"SalesContract":         "SC",
		"PackingList":           "PL",
		"ShippingInstructions":  "SI",
		"CommercialInvoice":     "CI",
		"CertificateOfOrigin":   "CO",
		"BillOfExchange":        "BE",
		"BankCoverLetter":       "BC",
		"NonDgDeclaration":      "ND",
		"ShippingBillDataSheet": "SB",
		"RodtepClaimSheet":      "RD",
	}

	prefix, ok := prefixes[docType]
	if !ok {
		prefix = "DOC"
	}

	countryCode := "XX"
	if len(firmCountry) >= 2 {
		countryCode = strings.ToUpper(firmCountry[:2])
	}

	// Firm Code: first 4 letters, uppercase, spaces removed
	firmCode := "COMP"
	cleanName := strings.ReplaceAll(firmName, " ", "")
	if len(cleanName) >= 4 {
		firmCode = strings.ToUpper(cleanName[:4])
	} else if len(cleanName) > 0 {
		firmCode = strings.ToUpper(cleanName)
		for len(firmCode) < 4 {
			firmCode += "X"
		}
	}

	year := time.Now().Year()

	// Get the transactional sequence
	seq, err := s.docRepo.GetNextSequence(firmID, docType)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("%s-%s-%s-%d-%04d", prefix, countryCode, firmCode, year, seq), nil
}

// GenerateDocument creates a new document for a deal by assembling data from the lead, product, and firm profile.
func (s *GeneratedDocService) GenerateDocument(userID uint, productID uint, docType string, extraData map[string]string) (*models.GeneratedDocument, error) {
	product, err := s.leadRepo.FindProductByID(productID)
	if err != nil {
		return nil, fmt.Errorf("product not found: %w", err)
	}

	lead, err := s.leadRepo.FindLeadByProductID(productID)
	if err != nil {
		return nil, fmt.Errorf("lead not found: %w", err)
	}

	firmProfile, _ := s.firmRepo.FindByUserID(userID)
	if firmProfile == nil {
		firmProfile = &models.FirmProfile{} // Fallback to avoid nil pointers
	}

	// 0. Pre-Generation Validation
	valErrs := ValidateForGeneration(docType, *product, *lead, *firmProfile, extraData)
	if len(valErrs) > 0 {
		return nil, models.ValidationErrors{Errors: valErrs}
	}

	// 0.5. COMPLIANCE GATE
	gateDocs := map[string]bool{
		"CommercialInvoice":    true,
		"ShippingInstructions": true,
		"BillOfExchange":       true,
		"BankCoverLetter":      true,
	}

	if gateDocs[docType] {
		statusMap, err := GetDealComplianceStatus(s.leadService.DB(), product.ID, lead.ID)
		if err == nil {
			entities := []string{"BUYER", "BANK", "VESSEL", "NOTIFY_PARTY"}
			for _, entityType := range entities {
				if statusMap[entityType] == "MATCH" {
					var count int64
					s.leadService.DB().Table("sanctions_overrides").
						Joins("JOIN sanctions_screening_logs ON sanctions_overrides.screening_log_id = sanctions_screening_logs.id").
						Where("sanctions_screening_logs.deal_id = ? AND sanctions_screening_logs.entity_type = ? AND sanctions_screening_logs.result = 'MATCH' AND sanctions_overrides.decision = 'FALSE_POSITIVE'", product.ID, entityType).
						Count(&count)

					if count == 0 {
						return nil, fmt.Errorf("COMPLIANCE_BLOCK:%s:MATCH:%s", entityType, statusMap[entityType])
					}
				}
			}
		}
	}

	// TRIGGER 4: NOTIFY PARTY (Synchronous)
	if docType == "ShippingInstructions" && product.NotifyPartyName != "" {
		result, err := ScreenEntity(s.leadService.osClient, product.NotifyPartyName, "NOTIFY_PARTY", product.DestinationCountry)
		if err != nil {
			fmt.Printf("Notify party screening error: %v\n", err)
		} else {
			SaveScreeningResult(s.leadService.DB(), result, &product.ID, nil, &userID, "SI_GENERATE")
			if result.Result == "MATCH" {
				return nil, errors.New("SANCTIONS_MATCH:NOTIFY_PARTY:" + result.MatchedCaption)
			}
		}
	}

	country := firmProfile.FirmCountry
	if country == "" {
		country = "XX"
	}

	// 1. Generate Transactional Doc Number
	firmID := lead.FirmID
	if firmID == 0 {
		firmID = firmProfile.ID
	}
	companyName := firmProfile.CompanyName
	if companyName == "" {
		companyName = "UNKN"
	}
	docNumber, err := s.generateDocNumberFormat(firmID, docType, country, companyName)
	if err != nil {
		return nil, fmt.Errorf("failed to generate doc sequence: %w", err)
	}

	// 1. Spaced Title for UI and PDF
	docTitle := docType
	switch docType {
	case "ProformaInvoice":
		docTitle = "PROFORMA INVOICE"
	case "SalesContract", "SPA":
		docTitle = "SALES CONTRACT"
	case "PackingList":
		docTitle = "PACKING LIST"
	case "ShippingInstructions":
		docTitle = "SHIPPING INSTRUCTIONS"
	case "CommercialInvoice":
		docTitle = "COMMERCIAL INVOICE"
	case "CertificateOfOrigin":
		docTitle = "CERTIFICATE OF ORIGIN"
	case "BillOfExchange":
		docTitle = "BILL OF EXCHANGE"
	case "BankCoverLetter":
		docTitle = "BANK COVER LETTER"
	case "NonDgDeclaration":
		docTitle = "NON-DANGEROUS GOODS DECLARATION"
	default:
		docTitle = strings.ToUpper(docType)
	}

	// 2. Identity Block (Fix 2 Implementation)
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

	// Helpers for standard mappings
	todayStr := time.Now().Format("02 January 2006") // "18 April 2026" format
	qtyWithUnit := fmt.Sprintf("%v %s", product.EstimatedQty, product.EstimatedQtyUnit)

	// 3. Document Specific Mappings
	docData := make(map[string]interface{})
	docData["doc_type"] = docType
	docData["doc_type_display"] = docTitle
	docData["doc_number"] = docNumber
	docData["identity_block"] = identityBlock

	// Firm Properties
	docData["firm_company_name"] = firmProfile.CompanyName
	docData["firm_company_address"] = firmProfile.CompanyAddress
	docData["firm_bank_name"] = firmProfile.BankName
	docData["firm_bank_branch"] = firmProfile.BankBranch
	docData["firm_bank_account_no"] = firmProfile.BankAccountNo
	docData["firm_bank_swift"] = firmProfile.BankSWIFT
	docData["firm_iec_code"] = firmProfile.IECCode
	docData["firm_tax_id_1"] = firmProfile.TaxId1
	docData["firm_tax_id_2"] = firmProfile.TaxId2
	docData["firm_country"] = firmProfile.FirmCountry

	// Visual Assets for PDF Immutability
	docData["firm_logo_path"] = firmProfile.CompanyLogoPath
	docData["firm_stamp_path"] = firmProfile.CompanyStampPath
	docData["firm_signature_path"] = firmProfile.SignaturePath

	docData["vessel_name"] = product.VesselName
	docData["voyage_number"] = product.VoyageNumber
	docData["container_number"] = product.ContainerNumber
	docData["seal_no"] = product.SealNo
	docData["container_type"] = product.ContainerType
	docData["bl_awb_number"] = product.BlAwbNumber
	docData["notify_party_name"] = product.NotifyPartyName
	docData["notify_party_address"] = product.NotifyPartyAddress

	gw := ""
	if product.GrossWeight > 0 {
		gw = fmt.Sprintf("%.3f %s", product.GrossWeight, product.WeightUnit)
	}
	docData["gross_weight"] = gw

	nw := ""
	if product.NetWeight > 0 {
		nw = fmt.Sprintf("%.3f %s", product.NetWeight, product.WeightUnit)
	}
	docData["net_weight"] = nw

	tp := ""
	if product.TotalPackages > 0 {
		tp = fmt.Sprintf("%d", product.TotalPackages)
	}
	docData["total_packages"] = tp

	docData["package_type"] = product.PackageType
	docData["shipping_marks"] = product.ShippingMarks

	cbmStr := ""
	if product.Cbm > 0 {
		cbmStr = fmt.Sprintf("%.3f", product.Cbm)
	}
	docData["cbm"] = cbmStr
	docData["dimensions_cm"] = product.DimensionsCm

	// Explicitly assign root level tax identities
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

	var userMustFill []string

	switch docType {
	case "Quotation":
		docData["date"] = todayStr
		docData["validity"] = product.ValidityPeriod
		docData["seller_name"] = firmProfile.CompanyName
		docData["seller_address"] = firmProfile.CompanyAddress
		docData["seller_bank_swift"] = firmProfile.BankSWIFT
		docData["seller_logo"] = firmProfile.CompanyLogoPath
		docData["seller_signature"] = firmProfile.SignaturePath
		docData["seller_stamp"] = firmProfile.CompanyStampPath
		docData["buyer_name"] = lead.ContactName
		docData["buyer_country"] = product.DestinationCountry
		{
			addr := lead.BuyerAddress
			if addr == "" {
				addr = getCountryName(product.DestinationCountry)
			}
			docData["buyer_address"] = addr
		}
		docData["product_name"] = product.ProductName
		docData["hs_code"] = product.HsCode
		docData["quantity_with_unit"] = qtyWithUnit

		docData["unit_price"] = fmt.Sprintf("%.2f", product.TargetPrice)
		docData["currency"] = product.TargetCurrency
		docData["total_value"] = fmt.Sprintf("%.2f", product.TargetPrice*product.EstimatedQty)
		docData["origin_country"] = getCountryName(product.OriginCountry)
		docData["quality_grade"] = product.RfqQuality
		docData["estimated_qty"] = fmt.Sprintf("%g", product.EstimatedQty)
		docData["estimated_qty_unit"] = product.EstimatedQtyUnit
		docData["payment_terms"] = product.PaymentMethod
		docData["vessel_etd"] = time.Now().AddDate(0, 0, 30).Format("02 January 2006") // Default Delivery Time

		docData["incoterm"] = product.Incoterm
		docData["port_of_loading"] = product.LoadingPort
		docData["port_of_destination"] = product.DestinationPort
		docData["specifications"] = product.Specifications
		docData["notes"] = ""

	case "ProformaInvoice":
		fPrice, fQty := product.TargetPrice, product.EstimatedQty

		totalVal := fPrice * fQty
		totalValStr := "To be confirmed"
		if fPrice > 0 && fQty > 0 {
			totalValStr = fmt.Sprintf("%.2f %s", totalVal, product.TargetCurrency)
			docData["total_amount_words"] = utils.FloatToWords(totalVal, product.TargetCurrency)
		}

		docData["date"] = todayStr
		docData["validity"] = product.ValidityPeriod
		validDays := 30
		fmt.Sscanf(product.ValidityPeriod, "%d", &validDays)
		if validDays == 0 {
			validDays = 30
		}
		docData["valid_until_date"] = time.Now().AddDate(0, 0, validDays).Format("02 January 2006")

		docData["seller_name"] = firmProfile.CompanyName
		docData["seller_address"] = firmProfile.CompanyAddress
		docData["seller_bank_swift"] = firmProfile.BankSWIFT
		docData["seller_logo"] = firmProfile.CompanyLogoPath
		docData["seller_signature"] = firmProfile.SignaturePath
		docData["seller_stamp"] = firmProfile.CompanyStampPath
		docData["buyer_name"] = lead.ContactName
		docData["buyer_country"] = product.DestinationCountry
		{
			addr := lead.BuyerAddress
			if addr == "" {
				addr = getCountryName(product.DestinationCountry)
			}
			docData["buyer_address"] = addr
		}
		docData["origin_country"] = product.OriginCountry
		docData["product_name"] = product.ProductName
		docData["hs_code"] = product.HsCode
		docData["quantity_with_unit"] = qtyWithUnit
		docData["unit_price"] = fmt.Sprintf("%v %s", product.TargetPrice, product.TargetCurrency)
		docData["total_value"] = totalValStr
		docData["incoterm"] = product.Incoterm
		docData["payment_method"] = product.PaymentMethod
		docData["port_of_loading"] = product.LoadingPort
		docData["port_of_destination"] = product.DestinationPort
		docData["specifications"] = product.Specifications
		docData["notes"] = ""
		docData["bank_name"] = firmProfile.BankName
		docData["bank_branch"] = firmProfile.BankBranch
		docData["bank_account_no"] = firmProfile.BankAccountNo
		docData["bank_swift"] = firmProfile.BankSWIFT
		docData["bank_iban"] = firmProfile.BankIBAN
		docData["estimated_shipment_date"] = time.Now().AddDate(0, 0, 30).Format("02 January 2006")

		// Fix 7 - Payment Schedule
		schedule := []map[string]string{}
		pm := strings.ToUpper(product.PaymentMethod)
		if strings.Contains(pm, "TT") || strings.Contains(pm, "TELEGRAPHIC") {
			schedule = append(schedule, map[string]string{"stage": "Advance payment before production", "amount": "30% of total invoice value"})
			schedule = append(schedule, map[string]string{"stage": "Balance payment before shipment", "amount": "70% of total invoice value"})
		} else if strings.Contains(pm, "LC") || strings.Contains(pm, "LETTER OF CREDIT") {
			schedule = append(schedule, map[string]string{"stage": "Letter of Credit to be opened in favour of seller within 7 days", "amount": "100% of total invoice value"})
		} else if strings.Contains(pm, "DP") {
			schedule = append(schedule, map[string]string{"stage": "Payment upon presentation of documents at buyer's bank", "amount": "100% of total invoice value"})
		} else {
			schedule = append(schedule, map[string]string{"stage": "As per agreed payment terms", "amount": "100% of total invoice value"})
		}
		docData["payment_schedule"] = schedule

	case "SPA", "SalesContract":
		docType = "SalesContract" // normalize
		docData["doc_type"] = docType

		// 1. Calculations
		fPrice, fQty := product.TargetPrice, product.EstimatedQty
		totalVal := fPrice * fQty
		totalValStr := fmt.Sprintf("%.2f %s", totalVal, product.TargetCurrency)

		// 2. Dates
		docData["date"] = todayStr
		docData["contract_date"] = todayStr
		docData["latest_shipment_date"] = time.Now().AddDate(0, 0, 90).Format("02 January 2006")

		// 3. Parties (Preamble)
		docData["seller_full_name"] = firmProfile.CompanyName
		docData["seller_address"] = firmProfile.CompanyAddress
		docData["seller_country"] = getCountryName(firmProfile.FirmCountry)
		docData["seller_logo"] = firmProfile.CompanyLogoPath
		docData["seller_signature"] = firmProfile.SignaturePath
		docData["seller_stamp"] = firmProfile.CompanyStampPath

		taxLabels := getTaxLabelsByCountry(firmProfile.FirmCountry)
		if len(taxLabels) > 0 {
			docData["seller_tax_id_label"] = taxLabels[0]
		} else {
			docData["seller_tax_id_label"] = "Tax ID"
		}
		docData["seller_tax_id_value"] = firmProfile.TaxId1
		docData["seller_registration"] = firmProfile.TaxId2

		docData["buyer_full_name"] = lead.ContactName
		docData["buyer_name"] = lead.ContactName
		// Buyer address: use stored address if available, else fallback to contact info
		buyerAddr := lead.BuyerAddress
		if buyerAddr == "" {
			buyerAddr = fmt.Sprintf("%s, %s", getCountryName(product.DestinationCountry), lead.Email)
		}
		docData["buyer_address"] = buyerAddr
		docData["buyer_country"] = getCountryName(product.DestinationCountry)

		// 4. Article 1: Goods
		docData["product_name"] = product.ProductName
		docData["product_description"] = product.ProductName
		docData["product_specifications"] = product.Specifications
		docData["hs_code"] = product.HsCode
		docData["quantity"] = qtyWithUnit
		docData["unit_price"] = fmt.Sprintf("%v %s", product.TargetPrice, product.TargetCurrency)
		docData["total_contract_value"] = totalValStr
		docData["incoterm"] = product.Incoterm
		docData["port_of_loading"] = product.LoadingPort
		docData["port_of_discharge"] = product.DestinationPort
		docData["packaging"] = product.PackagingType
		docData["origin_country"] = getCountryName(product.OriginCountry)

		// 5. Article 2: Payment Clause
		pm := strings.ToUpper(product.PaymentMethod)
		paymentClause := "Payment shall be made as per the agreed terms between the Buyer and the Seller."
		if strings.Contains(pm, "TT") || strings.Contains(pm, "TELEGRAPHIC") {
			paymentClause = "The Buyer shall pay 30% of the total contract value as an advance payment within 7 days of signing this Contract, and the remaining 70% balance shall be paid prior to shipment against presentation of the pre-shipment inspection certificate."
		} else if strings.Contains(pm, "LC") || strings.Contains(pm, "LETTER OF CREDIT") {
			paymentClause = "The Buyer shall cause an irrevocable Documentary Letter of Credit to be issued in favour of the Seller within 14 days of signing this Contract. The LC shall be issued by a first-class bank acceptable to the Seller, shall be valid for at least 45 days after the latest shipment date, and shall be issued on terms and conditions consistent with this Contract."
		} else if strings.Contains(pm, "DP") {
			paymentClause = "Payment shall be made by the Buyer on a Documents Against Payment (D/P) basis. The Seller shall present documents through the banking channel. Documents will be released to the Buyer against payment at sight."
		} else if strings.Contains(pm, "DA") {
			paymentClause = "Payment shall be made by the Buyer on a Documents Against Acceptance (D/A) basis. The Buyer shall accept the draft presented by the Seller and make payment on the due date as specified in the draft."
		}
		docData["payment_clause"] = paymentClause
		docData["payment_method"] = product.PaymentMethod

		// 6. Fixed Clauses
		docData["governing_law"] = "English Law and the United Nations Convention on Contracts for the International Sale of Goods (CISG)"
		docData["arbitration_city"] = "Singapore"
		docData["arbitration_institution"] = "Singapore International Arbitration Centre (SIAC)"

		docData["force_majeure_clause"] = "Neither party shall be liable for any failure or delay in performing its obligations under this Contract where such failure or delay results from any cause beyond the reasonable control of that party including but not limited to acts of God, war, terrorism, civil unrest, government action, labour disputes, fire, flood, earthquake, epidemic, pandemic, or any other cause beyond the reasonable control of the affected party. The affected party shall notify the other party within 5 business days of the occurrence of such event."

		docData["penalty_clause"] = "In the event that the Seller fails to deliver the goods within the agreed delivery period, the Seller shall pay to the Buyer liquidated damages at the rate of 0.5% of the total contract value for each week of delay, up to a maximum of 5% of the total contract value. Payment of such damages shall be the Buyer's sole remedy for late delivery."

		docData["quality_inspection_clause"] = "The Buyer shall have the right to appoint an internationally recognised independent inspection agency, such as SGS, Intertek, or Bureau Veritas, to inspect and verify the quality and quantity of the goods at the port of loading prior to shipment. The cost of such inspection shall be borne by the Buyer. The inspection certificate issued by the appointed agency shall be final and binding on both parties as to the quality and quantity of the goods inspected."

		docData["warranty_clause"] = "The Seller warrants that the goods delivered under this Contract shall conform to the specifications set out in this Contract, shall be free from defects in materials and workmanship, and shall comply with all applicable laws and regulations of the country of origin. Any claim for non-conformity must be made in writing within 30 days of the date of arrival of the goods at the port of destination."

		// 7. Signature placeholders
		docData["seller_stamp"] = firmProfile.CompanyStampPath
		docData["seller_signature"] = firmProfile.SignaturePath
		docData["inspection_rights_clause"] = "Buyer reserves the right to appoint an independent inspection agency at the port of loading prior to shipment at buyer's cost."
		docData["special_clauses"] = ""

		// 8. Bank Details from Firm Profile
		docData["seller_bank_name"] = firmProfile.BankName
		docData["bank_name"] = firmProfile.BankName
		docData["bank_branch"] = firmProfile.BankBranch
		docData["bank_account_no"] = firmProfile.BankAccountNo
		docData["bank_swift"] = firmProfile.BankSWIFT
		docData["seller_bank_swift"] = firmProfile.BankSWIFT
		docData["bank_iban"] = firmProfile.BankIBAN

	case "CommercialInvoice", "PackingList", "CertificateOfOrigin":
		fPrice, fQty := product.TargetPrice, product.EstimatedQty

		totalVal := fPrice * fQty
		totalValStr := "To be confirmed"
		if fPrice > 0 && fQty > 0 {
			totalValStr = fmt.Sprintf("%.2f %s", totalVal, product.TargetCurrency)
			docData["total_amount_words"] = utils.FloatToWords(totalVal, product.TargetCurrency)
		}

		docData["date"] = todayStr
		docData["validity"] = product.ValidityPeriod
		docData["seller_name"] = firmProfile.CompanyName
		docData["seller_address"] = firmProfile.CompanyAddress
		docData["seller_bank_swift"] = firmProfile.BankSWIFT
		docData["buyer_name"] = lead.ContactName
		docData["buyer_country"] = product.DestinationCountry
		{
			addr := lead.BuyerAddress
			if addr == "" {
				addr = getCountryName(product.DestinationCountry)
			}
			docData["buyer_address"] = addr
		}
		docData["product_name"] = product.ProductName
		docData["hs_code"] = product.HsCode
		docData["quantity_with_unit"] = qtyWithUnit
		docData["unit_price"] = fmt.Sprintf("%v %s", product.TargetPrice, product.TargetCurrency)
		docData["total_value"] = totalValStr
		docData["incoterm"] = product.Incoterm
		docData["port_of_loading"] = product.LoadingPort
		docData["port_of_destination"] = product.DestinationPort
		docData["origin_country"] = getCountryName(product.OriginCountry)
		docData["specifications"] = product.Specifications
		docData["notes"] = ""
		docData["bank_name"] = firmProfile.BankName
		docData["bank_branch"] = firmProfile.BankBranch
		docData["bank_account_no"] = firmProfile.BankAccountNo
		docData["bank_iban"] = firmProfile.BankIBAN
		docData["payment_method"] = product.PaymentMethod
		docData["estimated_shipment_date"] = time.Now().AddDate(0, 0, 30).Format("02 January 2006")

		docData["bl_number"] = ""
		docData["bl_date"] = ""
		docData["vessel_name"] = ""
		docData["actual_ship_date"] = ""
		userMustFill = []string{"bl_number", "bl_date", "vessel_name", "actual_ship_date"}

	case "BillOfExchange":
		fPrice, fQty := product.TargetPrice, product.EstimatedQty
		totalVal := fPrice * fQty

		docData["date"] = todayStr
		docData["city"] = firmProfile.BankBranch // fallback
		docData["amount_figures"] = fmt.Sprintf("%.2f %s", totalVal, product.TargetCurrency)
		docData["amount_words"] = utils.FloatToWords(totalVal, product.TargetCurrency)
		docData["tenor"] = "At Sight"
		docData["payable_at_bank"] = firmProfile.BankName + ", " + firmProfile.BankBranch
		docData["firm_bank_name"] = firmProfile.BankName + ", " + firmProfile.BankBranch
		docData["buyer_name"] = lead.ContactName
		docData["buyer_country"] = getCountryName(product.DestinationCountry)
		// Buyer address: use stored address if available
		beAddr := lead.BuyerAddress
		if beAddr == "" {
			beAddr = fmt.Sprintf("%s — %s", lead.Email, lead.MobileNo)
		}
		docData["buyer_address"] = beAddr
		docData["lc_reference"] = "—"
		docData["drawer_name"] = firmProfile.CompanyName
		docData["seller_signature"] = firmProfile.SignaturePath
		userMustFill = []string{"tenor"}

	case "BankCoverLetter":
		docData["date"] = todayStr
		docData["bank_name"] = "THE MANAGER / TRADE FINANCE DEPARTMENT\n" + firmProfile.BankName
		docData["bank_address"] = firmProfile.BankBranch
		docData["lc_number"] = "TBA"
		docData["buyer_name"] = lead.ContactName

		shipSummary := map[string]interface{}{
			"product":        product.ProductName,
			"quantity":       qtyWithUnit,
			"value":          fmt.Sprintf("%v %s", product.TargetPrice, product.TargetCurrency),
			"invoice_no":     "PI-" + docNumber[2:],
			"bl_no":          "TBA",
			"port_loading":   product.LoadingPort,
			"port_discharge": product.DestinationPort,
		}
		docData["shipment_summary"] = shipSummary
		docData["documents_enclosed"] = []string{
			"Original Bill of Lading (3/3)",
			"Signed Commercial Invoice",
			"Detailed Packing List",
			"Certificate of Origin",
			"Pre-Shipment Inspection Certificate",
		}

		docData["bank_details"] = map[string]string{
			"name":       firmProfile.BankName,
			"branch":     firmProfile.BankBranch,
			"account_no": firmProfile.BankAccountNo,
			"swift":      firmProfile.BankSWIFT,
		}
		docData["seller_signature"] = firmProfile.SignaturePath

	case "ShippingInstructions":
		docData["date"] = todayStr
		docData["forwarder_name"] = "TO: OUR FREIGHT FORWARDER"
		docData["shipper_name"] = firmProfile.CompanyName
		docData["shipper_address"] = firmProfile.CompanyAddress
		docData["shipper_tax_id"] = identityBlock
		docData["consignee_name"] = lead.ContactName + " / " + getCountryName(product.DestinationCountry)
		docData["notify_party"] = lead.ContactName + " / " + getCountryName(product.DestinationCountry)

		docData["product_name"] = product.ProductName
		docData["hs_code"] = product.HsCode
		docData["quantity"] = qtyWithUnit
		docData["packaging"] = product.PackagingType

		docData["port_loading"] = product.LoadingPort
		docData["port_discharge"] = product.DestinationPort
		docData["incoterm"] = product.Incoterm
		docData["freight_terms"] = "FREIGHT PREPAID"

		docData["container_no"] = product.ContainerNumber
		// seal_no is already set in the top-level mappings as product.SealNo
		docData["special_instructions"] = "PLN: SHIPMENT WITHIN VALIDITY PERIOD. ALL DOCUMENTS TO BE SENT TO BANK FOR NEGOTIATION."

		blInstructions := fmt.Sprintf("Shipper: %s, Consignee: %s, Notify Party: %s, Description: %s, Freight: PREPAID",
			firmProfile.CompanyName, lead.ContactName, lead.ContactName, product.ProductName)
		docData["bl_instructions"] = blInstructions
		docData["seller_signature"] = firmProfile.SignaturePath
		userMustFill = []string{"forwarder_name", "freight_terms"}

	case "NonDgDeclaration":
		docData["date"] = todayStr
		docData["shipper_name"] = firmProfile.CompanyName
		docData["shipper_address"] = firmProfile.CompanyAddress
		docData["forwarder_name"] = extraData["forwarder_name"]
		docData["buyer_name"] = lead.ContactName
		buyerAddr := lead.BuyerAddress
		if buyerAddr == "" {
			buyerAddr = fmt.Sprintf("%s, %s", getCountryName(product.DestinationCountry), lead.Email)
		}
		docData["buyer_address"] = buyerAddr
		docData["commodity"] = product.ProductName
		docData["hs_code"] = product.HsCode
		docData["quantity"] = qtyWithUnit
		docData["port_of_loading"] = product.LoadingPort
		docData["port_of_discharge"] = product.DestinationPort
		docData["vessel_flight_no"] = extraData["vessel_flight_no"]
		docData["container_no"] = extraData["container_no"]
		docData["declaration_text"] = "We hereby declare that the goods described above are NOT classified as Dangerous Goods under the IMDG Code, ICAO Technical Instructions, or IATA Dangerous Goods Regulations. The goods present no hazard to persons, property, or the environment during transport."
		docData["seller_signature"] = firmProfile.SignaturePath

	case "ShippingBillDataSheet":
		// India-specific customs filing data for CHA to file on ICEGATE
		fobValueINR := product.TargetPrice * product.EstimatedQty
		// Note: price is in target_currency; if not INR, flag as indicative
		fobLabel := fmt.Sprintf("%.2f %s (Indicative — convert to INR at prevailing RBI rate)", fobValueINR, product.TargetCurrency)
		if product.TargetCurrency == "INR" {
			fobLabel = fmt.Sprintf("INR %.2f", fobValueINR)
		}

		docData["date"] = todayStr
		docData["exporter_name"] = firmProfile.CompanyName
		docData["exporter_address"] = firmProfile.CompanyAddress
		docData["iec_code"] = firmProfile.IECCode
		docData["ad_code"] = firmProfile.ADCode
		docData["gstin"] = firmProfile.GSTIN
		docData["buyer_name"] = lead.ContactName
		docData["buyer_country"] = getCountryName(product.DestinationCountry)
		docData["hs_code"] = product.HsCode
		docData["product_name"] = product.ProductName
		docData["quantity_with_unit"] = qtyWithUnit
		docData["fob_value"] = fobLabel
		docData["port_of_loading"] = product.LoadingPort
		docData["port_of_destination"] = product.DestinationPort
		docData["destination_country"] = getCountryName(product.DestinationCountry)
		docData["incoterm"] = product.Incoterm
		docData["drawback_claim"] = "Yes — subject to eligibility"
		docData["note"] = "This data sheet is for your CHA to file the Shipping Bill on ICEGATE. It is not the official Shipping Bill. Your CHA will generate the official Shipping Bill using this data."

	case "RodtepClaimSheet":
		// India-specific RoDTEP / Duty Drawback calculation sheet
		fobValue := product.TargetPrice * product.EstimatedQty
		fobStr := fmt.Sprintf("%.2f %s", fobValue, product.TargetCurrency)

		rodtepRate := firmProfile.RodtepRate
		if rodtepRate == "" {
			rodtepRate = "0.00%"
		}

		// Parse rate as float for calculation
		var rateFloat float64
		fmt.Sscanf(strings.TrimSuffix(rodtepRate, "%"), "%f", &rateFloat)
		claimableAmt := (fobValue * rateFloat) / 100.0
		claimStr := fmt.Sprintf("%.2f %s", claimableAmt, product.TargetCurrency)

		docData["date"] = todayStr
		docData["exporter_name"] = firmProfile.CompanyName
		docData["iec_code"] = firmProfile.IECCode
		docData["gstin"] = firmProfile.GSTIN
		docData["product_name"] = product.ProductName
		docData["hs_code"] = product.HsCode
		docData["fob_value"] = fobStr
		docData["rodtep_rate"] = rodtepRate
		docData["claimable_amount"] = claimStr
		docData["shipping_bill_number"] = extraData["shipping_bill_number"]
		docData["shipping_bill_date"] = extraData["shipping_bill_date"]
		docData["let_export_order_date"] = extraData["let_export_order_date"]
		docData["bank_name"] = firmProfile.BankName
		docData["bank_account_no"] = firmProfile.BankAccountNo
		docData["bank_swift"] = firmProfile.BankSWIFT
		userMustFill = []string{"shipping_bill_number", "shipping_bill_date", "let_export_order_date"}

	case "LcComplianceReport":
		docData["date"] = todayStr
		docData["seller_name"] = firmProfile.CompanyName
		docData["buyer_name"] = lead.ContactName
		docData["product_name"] = product.ProductName
		docData["hs_code"] = product.HsCode
		docData["quantity"] = qtyWithUnit
		docData["payment_method"] = product.PaymentMethod
		docData["incoterm"] = product.Incoterm
		docData["port_of_loading"] = product.LoadingPort
		docData["port_of_destination"] = product.DestinationPort
		docData["origin_country"] = product.OriginCountry
		docData["destination_country"] = product.DestinationCountry
		docData["unit_price"] = fmt.Sprintf("%v %s", product.TargetPrice, product.TargetCurrency)
		docData["validity_period"] = product.ValidityPeriod
		docData["packaging"] = product.PackagingType
		docData["specifications"] = product.Specifications

		// LC Compliance checklist — auto-derived from deal data
		checklist := []map[string]interface{}{}
		addCheck := func(item string, ok bool, note string) {
			checklist = append(checklist, map[string]interface{}{"item": item, "ok": ok, "note": note})
		}
		addCheck("Product Name Matches", product.ProductName != "", "Product name is set")
		addCheck("HS Code Present", product.HsCode != "", "HS Code must match the LC exactly")
		addCheck("Quantity & Unit Specified", product.EstimatedQty > 0, fmt.Sprintf("%v %s", product.EstimatedQty, product.EstimatedQtyUnit))
		addCheck("Price & Currency Set", product.TargetPrice > 0, fmt.Sprintf("%v %s", product.TargetPrice, product.TargetCurrency))
		addCheck("Incoterm Specified", product.Incoterm != "", product.Incoterm)
		addCheck("Port of Loading Set", product.LoadingPort != "", product.LoadingPort)
		addCheck("Port of Destination Set", product.DestinationPort != "", product.DestinationPort)
		addCheck("Payment Method Set", product.PaymentMethod != "", product.PaymentMethod)
		addCheck("Packaging Specified", product.PackagingType != "", product.PackagingType)
		addCheck("Specifications Detailed", len(product.Specifications) > 20, "Technical specs help match LC requirements")
		addCheck("Seller Bank Details", firmProfile.BankSWIFT != "", "SWIFT code required for LC negotiation")
		addCheck("Seller Address Complete", firmProfile.CompanyAddress != "", "Address must match LC exactly")
		docData["lc_checklist"] = checklist

		// Inject the completed verification checklist data
		if product.LcComplianceRecord != nil {
			docData["lc_compliance_status"] = product.LcComplianceRecord.Status
			docData["lc_compliance_decision"] = product.LcComplianceRecord.OverallDecision
			docData["lc_compliance_bank_action"] = product.LcComplianceRecord.BankAction
			docData["lc_compliance_discrepancies_notes"] = product.LcComplianceRecord.DiscrepanciesNotes

			var ciData, tdData, insData, coData map[string]interface{}
			if len(product.LcComplianceRecord.CommercialInvoiceData) > 0 {
				json.Unmarshal(product.LcComplianceRecord.CommercialInvoiceData, &ciData)
				docData["lc_compliance_ci"] = ciData
			}
			if len(product.LcComplianceRecord.TransportDocData) > 0 {
				json.Unmarshal(product.LcComplianceRecord.TransportDocData, &tdData)
				docData["lc_compliance_td"] = tdData
			}
			if len(product.LcComplianceRecord.InsuranceData) > 0 {
				json.Unmarshal(product.LcComplianceRecord.InsuranceData, &insData)
				docData["lc_compliance_ins"] = insData
			}
			if len(product.LcComplianceRecord.OriginData) > 0 {
				json.Unmarshal(product.LcComplianceRecord.OriginData, &coData)
				docData["lc_compliance_co"] = coData
			}
		}

	default:
		// Fallback
		docData["date"] = todayStr
	}

	if userMustFill != nil {
		docData["user_must_fill"] = userMustFill
	}

	// 3.5 Inherit operational data from previous documents in the deal
	existingDocs, err := s.docRepo.FindByProductID(productID)
	if err == nil {
		inheritableFields := []string{
			"container_no", "seal_no", "number_of_packages",
			"gross_weight_kg", "net_weight_kg", "bl_number",
			"bl_date", "vessel_name", "actual_ship_date",
			"gross_weight", "invoice_reference", "freight_terms",
			"forwarder_name", "vessel_flight_no", "hs_code",
		}
		for _, exDoc := range existingDocs {
			var parsed map[string]interface{}
			if err := json.Unmarshal([]byte(exDoc.DocData), &parsed); err == nil {
				for _, f := range inheritableFields {
					if v, ok := parsed[f].(string); ok && v != "" {
						if existingVal, exists := docData[f]; !exists || existingVal == "" {
							docData[f] = v
						}
					}
				}
			}
		}
	}

	// 4. Merge extraData filled by User (only non-empty values to avoid overwriting product data)
	for k, v := range extraData {
		if v != "" {
			docData[k] = v
		}
	}

	// 4.1 Compute Locked FX Rate
	var fxRate *float64
	source := ""
	if product.TargetCurrency == firmProfile.DefaultCurrency {
		val := 1.0
		fxRate = &val
		source = "same_currency"
	} else if product.ManualFxRate != nil {
		fxRate = product.ManualFxRate
		source = "manual"
	} else {
		source = "not_provided"
	}
	docData["locked_fx_rate"] = map[string]interface{}{
		"document_currency":  product.TargetCurrency,
		"firm_base_currency": firmProfile.DefaultCurrency,
		"rate":               fxRate,
		"source":             source,
		"locked_at":          time.Now().Format(time.RFC3339),
	}

	// 5. Serialize
	jsonBytes, err := json.Marshal(docData)
	if err != nil {
		return nil, fmt.Errorf("failed to serialize doc data: %w", err)
	}
	jsonStr := string(jsonBytes)

	// Step 1: Find the most recent active document
	existingDoc, err := s.docRepo.FindMostRecentActive(productID, docType)
	if err != nil && err.Error() != "record not found" {
		return nil, err
	}

	var doc *models.GeneratedDocument

	if existingDoc != nil {
		if existingDoc.Status == "draft" {
			// Step 2: Overwrite draft in place
			updates := map[string]interface{}{
				"doc_data":      jsonStr,
				"snapshot_data": jsonStr,
				"generated_at":  time.Now(),
			}
			if err := s.docRepo.Updates(existingDoc.ID, updates); err != nil {
				return nil, err
			}
			existingDoc.DocData = jsonStr
			existingDoc.SnapshotData = jsonStr
			existingDoc.GeneratedAt = time.Now()
			doc = existingDoc
		} else if existingDoc.Status == "finalized" {
			// Step 3: Transition finalized to superseded
			now := time.Now()
			supUpdates := map[string]interface{}{
				"status":        "superseded",
				"superseded_at": &now,
			}
			if err := s.docRepo.Updates(existingDoc.ID, supUpdates); err != nil {
				return nil, err
			}

			// Create new version (Step 4 & 5)
			newVersion := existingDoc.Version + 1
			doc = &models.GeneratedDocument{
				ProductID:    productID,
				DocType:      docType,
				DocNumber:    docNumber,
				Version:      newVersion,
				Status:       "draft",
				DocData:      jsonStr,
				SnapshotData: jsonStr,
				GeneratedAt:  time.Now(),
			}
			if err := s.docRepo.Create(doc); err != nil {
				return nil, err
			}

			// Set the superseded document's superseded_by = new document's ID
			if err := s.docRepo.Updates(existingDoc.ID, map[string]interface{}{"superseded_by": doc.ID}); err != nil {
				return nil, err
			}
		}
	} else {
		// First time creation (Step 4 & 5)
		doc = &models.GeneratedDocument{
			ProductID:    productID,
			DocType:      docType,
			DocNumber:    docNumber,
			Version:      1,
			Status:       "draft",
			DocData:      jsonStr,
			SnapshotData: jsonStr,
			GeneratedAt:  time.Now(),
		}
		if err := s.docRepo.Create(doc); err != nil {
			return nil, fmt.Errorf("failed to save generated document: %w", err)
		}
	}

	s.leadService.RecalculateHealth(productID)
	return doc, nil
}

// GetDocuments returns all generated documents for a product/deal.
func (s *GeneratedDocService) GetDocuments(productID uint) ([]models.GeneratedDocument, error) {
	return s.docRepo.FindByProductID(productID)
}

// GetDocument returns a single generated document by ID.
func (s *GeneratedDocService) GetDocument(id uint) (*models.GeneratedDocument, error) {
	return s.docRepo.FindByID(id)
}

// GetDocumentVersions returns all versions of a document.
func (s *GeneratedDocService) GetDocumentVersions(id uint) ([]repository.DocumentVersionDTO, error) {
	doc, err := s.docRepo.FindByID(id)
	if err != nil {
		return nil, fmt.Errorf("document not found: %w", err)
	}
	return s.docRepo.FindVersionsByDealAndType(doc.ProductID, doc.DocType)
}

// DeleteDocument removes a generated document.
func (s *GeneratedDocService) DeleteDocument(id uint) error {
	doc, _ := s.docRepo.FindByID(id)
	if err := s.docRepo.Delete(id); err != nil {
		return err
	}
	if doc != nil {
		s.leadService.RecalculateHealth(doc.ProductID)
	}
	return nil
}

// FinalizeDocument marks a document as final.
func (s *GeneratedDocService) FinalizeDocument(id uint) error {
	doc, err := s.docRepo.FindByID(id)
	if err != nil || doc == nil {
		return fmt.Errorf("document not found")
	}

	if doc.DocData == "" || doc.DocData == "null" {
		return fmt.Errorf("document data is missing")
	}

	now := time.Now()
	updates := map[string]interface{}{
		"status":       "finalized",
		"finalized_at": &now,
	}
	if err := s.docRepo.Updates(id, updates); err != nil {
		return err
	}

	s.leadService.RecalculateHealth(doc.ProductID)
	return nil
}

// GeneratePDF renders a PDF for the given document, saves it to disk, and returns bytes.
func (s *GeneratedDocService) GeneratePDF(userID uint, docID uint) ([]byte, string, error) {
	doc, err := s.docRepo.FindByID(docID)
	if err != nil {
		return nil, "", fmt.Errorf("document not found: %w", err)
	}

	firmProfile, _ := s.firmRepo.FindByUserID(userID)
	if firmProfile == nil {
		firmProfile = &models.FirmProfile{} // Fallback to avoid nil pointers
	}

	pdfBytes, err := RenderDocumentPDF(doc, firmProfile)
	if err != nil {
		return nil, "", fmt.Errorf("PDF rendering failed: %w", err)
	}

	// Save to disk
	outDir := "uploads/generated"
	if mkErr := os.MkdirAll(outDir, os.ModePerm); mkErr != nil {
		return nil, "", fmt.Errorf("failed to create output directory: %w", mkErr)
	}

	fileName := doc.DocNumber
	if fileName == "" {
		fileName = fmt.Sprintf("doc_%d", doc.ID)
	}
	// Sanitize filename: replace slashes and spaces
	fileName = strings.ReplaceAll(fileName, "/", "-")
	fileName = strings.ReplaceAll(fileName, " ", "_")
	filePath := fmt.Sprintf("%s/%s.pdf", outDir, fileName)

	if err := os.WriteFile(filePath, pdfBytes, 0644); err != nil {
		return nil, "", fmt.Errorf("failed to write PDF file: %w", err)
	}

	// Update file_path in DB
	if err := s.docRepo.UpdateFilePath(docID, filePath); err != nil {
		// Non-fatal — PDF was generated successfully, just path update failed
		fmt.Printf("[WARN] Failed to update file_path for doc %d: %v\n", docID, err)
	}

	return pdfBytes, doc.DocNumber, nil
}

// SendEmailDocument builds/reads PDF, encodes via SMTP, and tracks activity.
func (s *GeneratedDocService) SendEmailDocument(userID uint, docID uint, to, cc, subject, message string) error {
	doc, err := s.docRepo.FindByID(docID)
	if err != nil {
		return fmt.Errorf("document not found: %w", err)
	}

	var pdfBytes []byte
	var docNumber string
	var pdfErr error

	// Ensure PDF exists
	if doc.FilePath == "" {
		pdfBytes, docNumber, pdfErr = s.GeneratePDF(userID, docID)
		if pdfErr != nil {
			return fmt.Errorf("failed generating PDF for email attachment: %w", pdfErr)
		}
	} else {
		// Read from disk fallback structure
		pdfBytes, err = os.ReadFile(doc.FilePath)
		if err != nil || len(pdfBytes) == 0 {
			// Regen if disk lost it
			pdfBytes, docNumber, pdfErr = s.GeneratePDF(userID, docID)
			if pdfErr != nil {
				return fmt.Errorf("failed generating PDF for email attachment: %w", pdfErr)
			}
		} else {
			docNumber = doc.DocNumber
		}
	}

	fileName := docNumber
	if fileName == "" {
		fileName = fmt.Sprintf("document_%d", docID)
	}
	fileName += ".pdf"

	err = utils.SendEmailWithAttachment(to, cc, subject, message, fileName, pdfBytes)
	if err != nil {
		return fmt.Errorf("failed to send document email: %w", err)
	}

	now := time.Now()
	_ = s.docRepo.UpdateSentStatus(docID, to, &now)

	// Format a spaced doc type for UI visibility
	docTypeHuman := doc.DocType
	if docTypeHuman == "ProformaInvoice" {
		docTypeHuman = "Proforma Invoice"
	} else if docTypeHuman == "SalesContract" || docTypeHuman == "SPA" {
		docTypeHuman = "Sales Contract"
	} else if docTypeHuman == "CommercialInvoice" {
		docTypeHuman = "Commercial Invoice"
	} else if docTypeHuman == "CertificateOfOrigin" {
		docTypeHuman = "Certificate of Origin"
	}

	summary := fmt.Sprintf("%s %s sent to %s", docTypeHuman, docNumber, to)
	_, _ = s.leadService.AddProductActivity(doc.ProductID, "Email", summary, "", 0, &now)

	return nil
}

func getTaxLabelsByCountry(countryCode string) []string {
	switch countryCode {
	case "IN":
		return []string{"IEC Code", "GSTIN", "AD Code"}
	case "US":
		return []string{"EIN"}
	case "GB":
		return []string{"VAT Registration", "EORI Number"}
	case "AE":
		return []string{"TRN Number", "Trade License"}
	case "AU":
		return []string{"ABN Number"}
	case "DE":
		return []string{"Ust-IdNr (VAT ID)", "Steuer-ID"}
	case "FR":
		return []string{"SIRET / SIREN"}
	case "IT":
		return []string{"Partita IVA"}
	case "ES":
		return []string{"NIF / CIF"}
	case "NL":
		return []string{"BTW-id (VAT)", "KVK Number"}
	case "BE":
		return []string{"TVA (VAT)"}
	case "PL":
		return []string{"NIP / VAT"}
	case "PT":
		return []string{"NIF / NIPC"}
	case "SE":
		return []string{"VAT / Org No"}
	case "DK":
		return []string{"CVR Number"}
	case "FI":
		return []string{"ALV / Y-tunnus"}
	case "AT":
		return []string{"UID (VAT ID)"}
	case "IE":
		return []string{"VAT Number"}
	case "CN":
		return []string{"USCI Number"}
	case "SG":
		return []string{"UEN Number"}
	case "JP":
		return []string{"Corporate No.", "JCT Number"}
	case "KR":
		return []string{"BRN Number", "PCCC Code"}
	case "BR":
		return []string{"CNPJ", "State Reg (IE)"}
	case "CA":
		return []string{"Business No (BN)", "RM Number"}
	case "MX":
		return []string{"RFC Number"}
	case "AR":
		return []string{"CUIT Number"}
	case "SA":
		return []string{"CR Number", "VAT / TRN"}
	case "ZA":
		return []string{"Income Tax No.", "VAT Number"}
	case "NG":
		return []string{"TIN Number"}
	case "KE":
		return []string{"PIN Number"}
	case "PK":
		return []string{"NTN / FTN"}
	case "ID":
		return []string{"NPWP"}
	case "MY":
		return []string{"TIN Number", "BRN / MyCoID"}
	case "VN":
		return []string{"MST (Tax Code)"}
	case "RU":
		return []string{"INN Number", "KPP Code"}
	case "TR":
		return []string{"VKN (Corporate)"}
	default:
		return []string{"National Tax ID", "Business Registration No"}
	}
}

func getTaxValuesByCountry(f *models.FirmProfile) []string {
	// Dynamically return existing mapped slots. The labels resolver will dictate meaning.
	var values []string
	if f.TaxId1 != "" {
		values = append(values, f.TaxId1)
	}
	if f.TaxId2 != "" {
		values = append(values, f.TaxId2)
	}
	if f.TaxId3 != "" {
		values = append(values, f.TaxId3)
	}

	// Legacy fallback support for IN and Generic
	if len(values) == 0 {
		switch f.FirmCountry {
		case "IN":
			if f.IECCode != "" || f.GSTIN != "" || f.ADCode != "" {
				return []string{f.IECCode, f.GSTIN, f.ADCode}
			}
		case "US":
			if f.EinNumber != "" {
				return []string{f.EinNumber}
			}
		case "GB":
			if f.VatNumber != "" || f.EoriNumber != "" {
				return []string{f.VatNumber, f.EoriNumber}
			}
		case "AE":
			if f.TrnNumber != "" || f.GenericTradeLicense != "" {
				return []string{f.TrnNumber, f.GenericTradeLicense}
			}
		case "AU":
			if f.AbnNumber != "" {
				return []string{f.AbnNumber}
			}
		default:
			if f.GenericTaxId != "" || f.GenericTradeLicense != "" {
				return []string{f.GenericTaxId, f.GenericTradeLicense}
			}
		}
	}

	return values
}

func getCountryName(code string) string {
	countries := map[string]string{
		"IN": "India",
		"US": "United States of America",
		"GB": "United Kingdom",
		"AE": "United Arab Emirates",
		"SG": "Singapore",
		"DE": "Germany",
		"FR": "France",
		"CN": "China",
		"JP": "Japan",
		"AU": "Australia",
		"CA": "Canada",
		"BR": "Brazil",
		"QA": "Qatar",
		"SA": "Saudi Arabia",
		"TR": "Turkey",
		"RU": "Russia",
		"ZA": "South Africa",
	}
	if name, ok := countries[strings.ToUpper(code)]; ok {
		return name
	}
	return code
}

// ValidateForGeneration checks required fields across models for a specific document type.
func ValidateForGeneration(docType string, product models.LeadProduct, lead models.Lead, firm models.FirmProfile, extraData map[string]string) []models.ValidationError {
	var errors []models.ValidationError

	addErr := func(field, curr, fixLoc, msg string) {
		errors = append(errors, models.ValidationError{
			FieldName:    field,
			CurrentValue: curr,
			FixLocation:  fixLoc,
			Message:      msg,
		})
	}

	// ALL documents
	if firm.CompanyName == "" {
		addErr("Company Name", "", "Firm Profile → Company Name", "Cannot be empty")
	}
	if firm.CompanyAddress == "" {
		addErr("Company Address", "", "Firm Profile → Address", "Cannot be empty")
	}
	if product.OriginCountry == "" {
		addErr("Origin Country", "", "Deal → Origin Country", "Cannot be empty")
	}
	if product.DestinationCountry == "" {
		addErr("Destination Country", "", "Deal → Destination Country", "Cannot be empty")
	}

	// Proforma Invoice rules
	if docType == "ProformaInvoice" {
		if product.TargetPrice <= 0 {
			addErr("Target Price", fmt.Sprintf("%.2f", product.TargetPrice), "Deal → Target Price", "Must be greater than 0")
		}
		if product.EstimatedQty <= 0 {
			addErr("Quantity", fmt.Sprintf("%.2f", product.EstimatedQty), "Deal → Quantity", "Must be greater than 0")
		}
		if product.Incoterm == "" {
			addErr("Incoterm", "", "Deal → Incoterm", "Cannot be empty")
		}
		if product.LoadingPort == "" {
			addErr("Port of Loading", "", "Deal → Port of Loading", "Cannot be empty")
		}
		if product.DestinationPort == "" {
			addErr("Port of Destination", "", "Deal → Port of Destination", "Cannot be empty")
		}
		if product.TargetCurrency == "" {
			addErr("Currency", "", "Deal → Currency", "Cannot be empty")
		}
		if firm.BankSWIFT == "" {
			addErr("Bank SWIFT", "", "Firm Profile → SWIFT Code", "Cannot be empty")
		}
		if lead.ContactName == "" {
			addErr("Contact Name", "", "Lead → Contact Name", "Cannot be empty")
		}
	}

	// Commercial Invoice rules
	if docType == "CommercialInvoice" {
		if v := extraData["bl_number"]; v == "" {
			addErr("BL Number", "", "Form Input", "Cannot be empty")
		}
		if v := extraData["bl_date"]; v == "" {
			addErr("BL Date", "", "Form Input", "Must be a valid date")
		}
		if v := extraData["vessel_name"]; v == "" {
			addErr("Vessel Name", "", "Form Input", "Cannot be empty")
		}
		if v := extraData["actual_ship_date"]; v == "" {
			addErr("Actual Ship Date", "", "Form Input", "Must be a valid date")
		}
	}

	// Packing List rules
	if docType == "PackingList" {
		if product.EstimatedQty <= 0 {
			addErr("Estimated Quantity", fmt.Sprintf("%.2f", product.EstimatedQty), "Deal → Quantity", "Must be greater than 0")
		}
		if product.EstimatedQtyUnit == "" {
			addErr("Quantity Unit", "", "Deal → Unit", "Cannot be empty")
		}

		// extraData checks
		for _, key := range []string{"container_no", "seal_no"} {
			if v := extraData[key]; v == "" {
				addErr(key, "", "Form Input", "Cannot be empty")
			}
		}
		for _, key := range []string{"gross_weight_kg", "net_weight_kg", "number_of_packages"} {
			if v := extraData[key]; v == "" {
				addErr(key, "", "Form Input", "Must be a valid number")
			}
		}
	}

	// Shipping Instructions rules
	if docType == "ShippingInstructions" {
		if v := extraData["forwarder_name"]; v == "" {
			addErr("Forwarder Name", "", "Form Input", "Cannot be empty")
		}
	}

	// Certificate of Origin rules
	if docType == "CertificateOfOrigin" {
		if product.OriginCountry == "" {
			addErr("Origin Country", "", "Deal → Origin Country", "Cannot be empty")
		}
	}

	// Bill of Exchange rules
	if docType == "BillOfExchange" {
		if firm.BankName == "" || firm.BankBranch == "" {
			addErr("Bank Name / Branch", "", "Firm Profile → Bank Details", "Cannot be empty")
		}
		if v := extraData["tenor"]; v == "" {
			addErr("Tenor", "", "Form Input", "Cannot be empty")
		} else {
			validTenors := map[string]bool{
				"At Sight":             true,
				"30 days from BL date": true,
				"60 days from BL date": true,
				"90 days from BL date": true,
			}
			if !validTenors[v] {
				addErr("Tenor", v, "Form Input", "Must be a valid tenor option")
			}
		}
	}

	// Bank Cover Letter rules
	if docType == "BankCoverLetter" {
		for _, key := range []string{"bank_name", "bank_address", "lc_number"} {
			if v := extraData[key]; v == "" {
				addErr(key, "", "Form Input", "Cannot be empty")
			}
		}
	}

	return errors
}
