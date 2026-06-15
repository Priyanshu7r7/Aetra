package service

import (
	"math"

	"exim-backend/internal/models"
)

type DocumentReadinessReport struct {
	DocType            string           `json:"doc_type"`
	ReadinessScore     int              `json:"readiness_score"`
	MissingCritical    []ReadinessField `json:"missing_critical"`
	MissingRecommended []ReadinessField `json:"missing_recommended"`
	FilledFields       []string         `json:"filled_fields"`
}

type ReadinessField struct {
	FieldKey   string `json:"field_key"`
	FieldLabel string `json:"field_label"`
	Source     string `json:"source"`
	Section    string `json:"section"`
	NavigateTo string `json:"navigate_to"`
}

var AllFields = map[string]ReadinessField{
	"product_name":         {FieldKey: "product_name", FieldLabel: "Product Name", Source: "deal", Section: "Product Details", NavigateTo: "deal-overview"},
	"target_price":         {FieldKey: "target_price", FieldLabel: "Target Price", Source: "deal", Section: "Price & Payment", NavigateTo: "deal-overview"},
	"currency":             {FieldKey: "currency", FieldLabel: "Currency", Source: "deal", Section: "Price & Payment", NavigateTo: "deal-overview"},
	"incoterm":             {FieldKey: "incoterm", FieldLabel: "Incoterm", Source: "deal", Section: "Logistics", NavigateTo: "deal-overview"},
	"payment_method":       {FieldKey: "payment_method", FieldLabel: "Payment Method", Source: "deal", Section: "Price & Payment", NavigateTo: "deal-overview"},
	"hs_code":              {FieldKey: "hs_code", FieldLabel: "HS Code", Source: "deal", Section: "Product Details", NavigateTo: "deal-overview"},
	"quote_validity":       {FieldKey: "quote_validity", FieldLabel: "Quote Validity", Source: "deal", Section: "Product Details", NavigateTo: "deal-overview"},
	"specifications":       {FieldKey: "specifications", FieldLabel: "Specifications", Source: "deal", Section: "Product Details", NavigateTo: "deal-overview"},
	"port_of_loading":      {FieldKey: "port_of_loading", FieldLabel: "Port of Loading", Source: "deal", Section: "Logistics", NavigateTo: "deal-overview"},
	"port_of_destination":  {FieldKey: "port_of_destination", FieldLabel: "Port of Destination", Source: "deal", Section: "Logistics", NavigateTo: "deal-overview"},
	"origin_country":       {FieldKey: "origin_country", FieldLabel: "Origin Country", Source: "deal", Section: "Logistics", NavigateTo: "deal-overview"},
	"destination_country":  {FieldKey: "destination_country", FieldLabel: "Destination Country", Source: "deal", Section: "Logistics", NavigateTo: "deal-overview"},
	"quantity":             {FieldKey: "quantity", FieldLabel: "Quantity", Source: "deal", Section: "Product Details", NavigateTo: "deal-overview"},
	"packaging_type":       {FieldKey: "packaging_type", FieldLabel: "Packaging Type", Source: "deal", Section: "Product Details", NavigateTo: "deal-overview"},
	"bl_awb_number":        {FieldKey: "bl_awb_number", FieldLabel: "BL/AWB Number", Source: "deal", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"vessel_name":          {FieldKey: "vessel_name", FieldLabel: "Vessel Name", Source: "deal", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"voyage_number":        {FieldKey: "voyage_number", FieldLabel: "Voyage Number", Source: "deal", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"container_number":     {FieldKey: "container_number", FieldLabel: "Container Number", Source: "deal", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"notify_party_name":    {FieldKey: "notify_party_name", FieldLabel: "Notify Party Name", Source: "deal", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"notify_party_address": {FieldKey: "notify_party_address", FieldLabel: "Notify Party Address", Source: "deal", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"gross_weight":         {FieldKey: "gross_weight", FieldLabel: "Gross Weight", Source: "deal", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"net_weight":           {FieldKey: "net_weight", FieldLabel: "Net Weight", Source: "deal", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"weight_unit":          {FieldKey: "weight_unit", FieldLabel: "Weight Unit", Source: "deal", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"total_packages":       {FieldKey: "total_packages", FieldLabel: "Total Packages", Source: "deal", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"package_type":         {FieldKey: "package_type", FieldLabel: "Package Type", Source: "deal", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"shipping_marks":       {FieldKey: "shipping_marks", FieldLabel: "Shipping Marks", Source: "deal", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"cbm":                  {FieldKey: "cbm", FieldLabel: "CBM", Source: "deal", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"container_type":       {FieldKey: "container_type", FieldLabel: "Container Type", Source: "deal", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"seller_name":          {FieldKey: "seller_name", FieldLabel: "Seller Name", Source: "firm_profile", Section: "Company Identity", NavigateTo: "/firm-profile"},
	"seller_address":       {FieldKey: "seller_address", FieldLabel: "Seller Address", Source: "firm_profile", Section: "Company Identity", NavigateTo: "/firm-profile"},
	"bank_name":            {FieldKey: "bank_name", FieldLabel: "Bank Name", Source: "firm_profile", Section: "Banking Details", NavigateTo: "/firm-profile"},
	"bank_branch":          {FieldKey: "bank_branch", FieldLabel: "Bank Branch", Source: "firm_profile", Section: "Banking Details", NavigateTo: "/firm-profile"},
	"bank_account_no":      {FieldKey: "bank_account_no", FieldLabel: "Bank Account No", Source: "firm_profile", Section: "Banking Details", NavigateTo: "/firm-profile"},
	"bank_swift":           {FieldKey: "bank_swift", FieldLabel: "Bank SWIFT", Source: "firm_profile", Section: "Banking Details", NavigateTo: "/firm-profile"},
	"iec_code":             {FieldKey: "iec_code", FieldLabel: "IEC Code", Source: "firm_profile", Section: "Company Identity", NavigateTo: "/firm-profile"},
	"buyer_name":           {FieldKey: "buyer_name", FieldLabel: "Buyer Name", Source: "lead", Section: "Lead Details", NavigateTo: "lead-details"},
	"buyer_address":        {FieldKey: "buyer_address", FieldLabel: "Buyer Address", Source: "lead", Section: "Lead Details", NavigateTo: "lead-details"},
	"lc_compliance_record": {FieldKey: "lc_compliance_record", FieldLabel: "Compliance Verification Complete", Source: "system", Section: "Compliance Check", NavigateTo: ""},
}

func getDocRequirements(docType string) (critical []string, recommended []string) {
	switch docType {
	case "Quotation":
		return []string{"product_name", "seller_name", "buyer_name", "target_price", "currency", "quantity", "origin_country"},
			[]string{"specifications", "incoterm", "port_of_loading", "port_of_destination", "payment_method", "quote_validity", "hs_code"}
	case "ProformaInvoice":
		return []string{"product_name", "seller_name", "seller_address", "buyer_name", "target_price", "currency", "incoterm", "payment_method", "bank_name", "bank_swift", "bank_account_no", "origin_country"},
			[]string{"hs_code", "specifications", "port_of_loading", "port_of_destination", "quote_validity", "iec_code"}
	case "CommercialInvoice":
		return []string{"product_name", "seller_name", "seller_address", "buyer_name", "target_price", "currency", "quantity", "incoterm", "bl_awb_number"},
			[]string{"hs_code", "vessel_name", "voyage_number", "container_number", "notify_party_name", "origin_country", "iec_code"}
	case "PackingList":
		return []string{"product_name", "seller_name", "buyer_name", "quantity", "package_type", "gross_weight", "net_weight", "weight_unit"},
			[]string{"container_number", "vessel_name", "total_packages", "shipping_marks", "cbm", "bl_awb_number"}
	case "CertificateOfOrigin":
		return []string{"product_name", "seller_name", "seller_address", "buyer_name", "buyer_address", "origin_country", "destination_country", "quantity", "hs_code"},
			[]string{"vessel_name", "port_of_loading", "bl_awb_number", "iec_code"}
	case "ShippingInstructions":
		return []string{"product_name", "seller_name", "seller_address", "buyer_name", "buyer_address", "notify_party_name", "notify_party_address", "incoterm", "port_of_loading", "port_of_destination", "container_type"},
			[]string{"vessel_name", "voyage_number", "hs_code", "gross_weight", "package_type", "shipping_marks"}
	case "BillOfExchange":
		return []string{"seller_name", "seller_address", "buyer_name", "target_price", "currency", "payment_method", "bank_name"},
			[]string{"bl_awb_number"}
	case "BankCoverLetter":
		return []string{"seller_name", "seller_address", "bank_name", "bank_branch", "bank_account_no", "bank_swift", "buyer_name"},
			[]string{"bl_awb_number", "vessel_name"}
	case "SalesContract":
		return []string{"product_name", "seller_name", "seller_address", "buyer_name", "buyer_address", "target_price", "currency", "quantity", "incoterm", "payment_method", "origin_country"},
			[]string{"hs_code", "specifications", "port_of_loading", "port_of_destination", "packaging_type", "bank_name", "bank_swift"}
	case "LcComplianceReport":
		return []string{"lc_compliance_record"}, []string{}
	default:
		return []string{}, []string{}
	}
}

func checkFieldFilled(key string, product models.LeadProduct, lead models.Lead, firm models.FirmProfile) bool {
	switch key {
	// Firm
	case "seller_name":
		return firm.CompanyName != ""
	case "seller_address":
		return firm.CompanyAddress != ""
	case "bank_name":
		return firm.BankName != ""
	case "bank_branch":
		return firm.BankBranch != ""
	case "bank_account_no":
		return firm.BankAccountNo != ""
	case "bank_swift":
		return firm.BankSWIFT != ""
	case "iec_code":
		return firm.IECCode != ""
	// Lead
	case "buyer_name":
		return lead.ContactName != ""
	case "buyer_address":
		return lead.BuyerAddress != ""
	// Deal
	case "product_name":
		return product.ProductName != ""
	case "target_price":
		return product.TargetPrice > 0
	case "currency":
		return product.TargetCurrency != ""
	case "incoterm":
		return product.Incoterm != ""
	case "payment_method":
		return product.PaymentMethod != ""
	case "hs_code":
		return product.HsCode != ""
	case "quote_validity":
		return product.ValidityPeriod != ""
	case "specifications":
		return product.Specifications != ""
	case "port_of_loading":
		return product.LoadingPort != ""
	case "port_of_destination":
		return product.DestinationPort != ""
	case "origin_country":
		return product.OriginCountry != ""
	case "destination_country":
		return product.DestinationCountry != ""
	case "quantity":
		return product.EstimatedQty > 0
	case "packaging_type":
		return product.PackagingType != ""
	case "bl_awb_number":
		return product.BlAwbNumber != ""
	case "vessel_name":
		return product.VesselName != ""
	case "voyage_number":
		return product.VoyageNumber != ""
	case "container_number":
		return product.ContainerNumber != ""
	case "notify_party_name":
		return product.NotifyPartyName != ""
	case "notify_party_address":
		return product.NotifyPartyAddress != ""
	case "gross_weight":
		return product.GrossWeight > 0
	case "net_weight":
		return product.NetWeight > 0
	case "weight_unit":
		return product.WeightUnit != ""
	case "total_packages":
		return product.TotalPackages > 0
	case "package_type":
		return product.PackageType != ""
	case "shipping_marks":
		return product.ShippingMarks != ""
	case "cbm":
		return product.Cbm > 0
	case "container_type":
		return product.ContainerType != ""
	case "lc_compliance_record":
		return product.LcComplianceRecord != nil && product.LcComplianceRecord.Status == "completed"
	}
	return false
}

func GetDocumentReadiness(docType string, product models.LeadProduct, lead models.Lead, firm models.FirmProfile) DocumentReadinessReport {
	criticalKeys, recommendedKeys := getDocRequirements(docType)

	var missingCritical []ReadinessField
	var missingRecommended []ReadinessField
	var filledFields []string

	filledCriticalCount := 0
	filledRecommendedCount := 0

	for _, key := range criticalKeys {
		if checkFieldFilled(key, product, lead, firm) {
			filledCriticalCount++
			filledFields = append(filledFields, key)
		} else {
			if field, ok := AllFields[key]; ok {
				missingCritical = append(missingCritical, field)
			}
		}
	}

	for _, key := range recommendedKeys {
		if checkFieldFilled(key, product, lead, firm) {
			filledRecommendedCount++
			filledFields = append(filledFields, key)
		} else {
			if field, ok := AllFields[key]; ok {
				missingRecommended = append(missingRecommended, field)
			}
		}
	}

	totalCritical := len(criticalKeys)
	totalRecommended := len(recommendedKeys)

	criticalScore := 0.0
	if totalCritical > 0 {
		criticalScore = float64(filledCriticalCount) / float64(totalCritical) * 70.0
	} else {
		criticalScore = 70.0 // If no critical fields, assume 100% for this weight
	}

	recommendedScore := 0.0
	if totalRecommended > 0 {
		recommendedScore = float64(filledRecommendedCount) / float64(totalRecommended) * 30.0
	} else {
		recommendedScore = 30.0 // If no recommended fields, assume 100% for this weight
	}

	if totalCritical == 0 && totalRecommended == 0 {
		criticalScore = 0
		recommendedScore = 0
	}

	readinessScore := int(math.Round(criticalScore + recommendedScore))

	if missingCritical == nil {
		missingCritical = []ReadinessField{}
	}
	if missingRecommended == nil {
		missingRecommended = []ReadinessField{}
	}
	if filledFields == nil {
		filledFields = []string{}
	}

	return DocumentReadinessReport{
		DocType:            docType,
		ReadinessScore:     readinessScore,
		MissingCritical:    missingCritical,
		MissingRecommended: missingRecommended,
		FilledFields:       filledFields,
	}
}
