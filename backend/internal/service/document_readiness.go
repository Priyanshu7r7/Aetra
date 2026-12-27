package service

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"exim-backend/internal/compliance"
	"exim-backend/internal/doccatalog"
	"exim-backend/internal/models"
	"exim-backend/internal/utils"
)

type DocumentReadinessReport struct {
	DocType            string           `json:"doc_type"`
	ReadinessScore     int              `json:"readiness_score"`
	MissingCritical    []ReadinessField `json:"missing_critical"`
	MissingRecommended []ReadinessField `json:"missing_recommended"`
	FilledFields       []ReadinessField `json:"filled_fields"`
}

type ReadinessField struct {
	FieldKey   string `json:"field_key"`
	FieldLabel string `json:"field_label"`
	Source     string `json:"source"`
	Section    string `json:"section"`
	NavigateTo string `json:"navigate_to"`
	Value      string `json:"value,omitempty"`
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
	"port_of_discharge":    {FieldKey: "port_of_discharge", FieldLabel: "Port of Discharge", Source: "shipment", Section: "Logistics", NavigateTo: "deal-overview#shipment"},
	"origin_country":       {FieldKey: "origin_country", FieldLabel: "Origin Country", Source: "deal", Section: "Logistics", NavigateTo: "deal-overview"},
	"destination_country":  {FieldKey: "destination_country", FieldLabel: "Destination Country", Source: "deal", Section: "Logistics", NavigateTo: "deal-overview"},
	"quantity":             {FieldKey: "quantity", FieldLabel: "Quantity", Source: "deal", Section: "Product Details", NavigateTo: "deal-overview"},
	"packaging_type":       {FieldKey: "packaging_type", FieldLabel: "Packaging Type", Source: "deal", Section: "Product Details", NavigateTo: "deal-overview"},
	"bl_awb_number":        {FieldKey: "bl_awb_number", FieldLabel: "BL/AWB Number", Source: "shipment", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"vessel_name":          {FieldKey: "vessel_name", FieldLabel: "Vessel / Flight No", Source: "shipment", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"voyage_number":        {FieldKey: "voyage_number", FieldLabel: "Voyage Number", Source: "shipment", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"container_number":     {FieldKey: "container_number", FieldLabel: "Container Number", Source: "shipment", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"notify_party_name":    {FieldKey: "notify_party_name", FieldLabel: "Notify Party Name", Source: "shipment", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"notify_party_address": {FieldKey: "notify_party_address", FieldLabel: "Notify Party Address", Source: "shipment", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"also_notify_name":    {FieldKey: "also_notify_name", FieldLabel: "Also Notify (Customs Broker)", Source: "shipment", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"also_notify_address": {FieldKey: "also_notify_address", FieldLabel: "Also Notify (Broker) Address", Source: "shipment", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"is_hazardous":         {FieldKey: "is_hazardous", FieldLabel: "Cargo Hazard Classification", Source: "shipment", Section: "Hazardous & IMDG Declarations", NavigateTo: "deal-overview#shipment"},
	"un_number":            {FieldKey: "un_number", FieldLabel: "UN Number (IMDG / IATA)", Source: "shipment", Section: "Hazardous & IMDG Declarations", NavigateTo: "deal-overview#shipment"},
	"imdg_class":           {FieldKey: "imdg_class", FieldLabel: "IMDG Hazard Class", Source: "shipment", Section: "Hazardous & IMDG Declarations", NavigateTo: "deal-overview#shipment"},
	"packing_group":        {FieldKey: "packing_group", FieldLabel: "Packing Group", Source: "shipment", Section: "Hazardous & IMDG Declarations", NavigateTo: "deal-overview#shipment"},
	"dg_emergency_contact": {FieldKey: "dg_emergency_contact", FieldLabel: "24/7 Emergency Response Phone", Source: "shipment", Section: "Hazardous & IMDG Declarations", NavigateTo: "deal-overview#shipment"},
	"gross_weight":         {FieldKey: "gross_weight", FieldLabel: "Gross Weight", Source: "shipment", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"net_weight":           {FieldKey: "net_weight", FieldLabel: "Net Weight", Source: "shipment", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"weight_unit":          {FieldKey: "weight_unit", FieldLabel: "Weight Unit", Source: "shipment", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"total_packages":       {FieldKey: "total_packages", FieldLabel: "Total Packages", Source: "shipment", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"package_type":         {FieldKey: "package_type", FieldLabel: "Package Type", Source: "shipment", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"shipping_marks":       {FieldKey: "shipping_marks", FieldLabel: "Shipping Marks", Source: "shipment", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"cbm":                  {FieldKey: "cbm", FieldLabel: "CBM", Source: "shipment", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"container_type":       {FieldKey: "container_type", FieldLabel: "Container Type", Source: "shipment", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"seal_no":              {FieldKey: "seal_no", FieldLabel: "Seal Number", Source: "shipment", Section: "Shipment Details", NavigateTo: "deal-overview#shipment"},
	"seller_name":          {FieldKey: "seller_name", FieldLabel: "Seller Name", Source: "firm_profile", Section: "Company Identity", NavigateTo: "/firm-profile"},
	"seller_address":       {FieldKey: "seller_address", FieldLabel: "Seller Address", Source: "firm_profile", Section: "Company Identity", NavigateTo: "/firm-profile"},
	"bank_name":            {FieldKey: "bank_name", FieldLabel: "Bank Name", Source: "firm_profile", Section: "Banking Details", NavigateTo: "/firm-profile"},
	"bank_branch":          {FieldKey: "bank_branch", FieldLabel: "Bank Branch", Source: "firm_profile", Section: "Banking Details", NavigateTo: "/firm-profile"},
	"bank_account_no":      {FieldKey: "bank_account_no", FieldLabel: "Bank Account No", Source: "firm_profile", Section: "Banking Details", NavigateTo: "/firm-profile"},
	"bank_swift":           {FieldKey: "bank_swift", FieldLabel: "Bank SWIFT", Source: "firm_profile", Section: "Banking Details", NavigateTo: "/firm-profile"},
	"iec_code":             {FieldKey: "iec_code", FieldLabel: "IEC Code", Source: "firm_profile", Section: "Company Identity", NavigateTo: "/firm-profile"},
	"ad_code":              {FieldKey: "ad_code", FieldLabel: "AD Code (Authorized Dealer)", Source: "firm_profile", Section: "Banking Details", NavigateTo: "/firm-profile"},
	"gstin":                {FieldKey: "gstin", FieldLabel: "GSTIN", Source: "firm_profile", Section: "Company Identity", NavigateTo: "/firm-profile"},
	"exporter_tax_id":      {FieldKey: "exporter_tax_id", FieldLabel: "Tax ID / Registration Number", Source: "firm_profile", Section: "Company Identity", NavigateTo: "/firm-profile"},
	"buyer_name":           {FieldKey: "buyer_name", FieldLabel: "Buyer Name", Source: "lead", Section: "Lead Details", NavigateTo: "lead-details"},
	"buyer_address":        {FieldKey: "buyer_address", FieldLabel: "Buyer Address", Source: "lead", Section: "Lead Details", NavigateTo: "lead-details"},
	"rodtep_rate":          {FieldKey: "rodtep_rate", FieldLabel: "RoDTEP Incentive Rate", Source: "firm_profile", Section: "Government Incentives", NavigateTo: "/firm-profile"},
	"firm_country_in":      {FieldKey: "firm_country_in", FieldLabel: "Indian Origin Firm (RoDTEP Eligibility)", Source: "firm_profile", Section: "Company Identity", NavigateTo: "/firm-profile"},
	"lc_compliance_record": {FieldKey: "lc_compliance_record", FieldLabel: "Compliance Verification Complete", Source: "system", Section: "Compliance Check", NavigateTo: ""},
	"third_party_cert_no":  {FieldKey: "third_party_cert_no", FieldLabel: "Third-Party Certificate / License No", Source: "deal", Section: "Regulatory Compliance", NavigateTo: "deal-overview"},
}

// Container and Seal lookup helpers for strict scope isolation
func shipmentHasContainer(s *models.Shipment) (string, bool) {
	if s == nil {
		return "", false
	}
	if len(s.Containers) > 0 && s.Containers[0].ContainerNo != "" {
		return s.Containers[0].ContainerNo, true
	}
	if len(s.ContainersData) > 0 && string(s.ContainersData) != "[]" && string(s.ContainersData) != "null" {
		var conts []map[string]interface{}
		if err := json.Unmarshal(s.ContainersData, &conts); err == nil {
			for _, c := range conts {
				if cno, ok := c["container_no"].(string); ok && cno != "" {
					return cno, true
				}
				if cno, ok := c["container_number"].(string); ok && cno != "" {
					return cno, true
				}
			}
		}
	}
	if len(s.LineItems) > 0 {
		for _, item := range s.LineItems {
			if item.ContainerNo != "" {
				return item.ContainerNo, true
			}
		}
	}
	return "", false
}

func shipmentHasSeal(s *models.Shipment) (string, bool) {
	if s == nil {
		return "", false
	}
	if len(s.ContainersData) > 0 && string(s.ContainersData) != "[]" && string(s.ContainersData) != "null" {
		var conts []map[string]interface{}
		if err := json.Unmarshal(s.ContainersData, &conts); err == nil {
			for _, c := range conts {
				if seal, ok := c["seal_no"].(string); ok && seal != "" {
					return seal, true
				}
				if seal, ok := c["seal_number"].(string); ok && seal != "" {
					return seal, true
				}
			}
		}
	}
	return "", false
}

func shipmentHasContainerType(s *models.Shipment) (string, bool) {
	if s == nil {
		return "", false
	}
	if s.ContainerType != "" {
		return s.ContainerType, true
	}
	if len(s.Containers) > 0 && s.Containers[0].EquipmentType != "" {
		return s.Containers[0].EquipmentType, true
	}
	if len(s.ContainersData) > 0 && string(s.ContainersData) != "[]" && string(s.ContainersData) != "null" {
		var conts []map[string]interface{}
		if err := json.Unmarshal(s.ContainersData, &conts); err == nil {
			for _, c := range conts {
				if ct, ok := c["type"].(string); ok && ct != "" {
					return ct, true
				}
				if ct, ok := c["container_type"].(string); ok && ct != "" {
					return ct, true
				}
			}
		}
	}
	return "", false
}

func productHasContainer(p models.LeadProduct) (string, bool) {
	if len(p.ContainersData) > 0 && string(p.ContainersData) != "[]" && string(p.ContainersData) != "null" {
		var conts []map[string]interface{}
		if err := json.Unmarshal(p.ContainersData, &conts); err == nil {
			for _, c := range conts {
				if cno, ok := c["container_no"].(string); ok && cno != "" {
					return cno, true
				}
				if cno, ok := c["container_number"].(string); ok && cno != "" {
					return cno, true
				}
			}
		}
	}
	if p.ContainerNumber != "" {
		return p.ContainerNumber, true
	}
	return "", false
}

func productHasSeal(p models.LeadProduct) (string, bool) {
	if len(p.ContainersData) > 0 && string(p.ContainersData) != "[]" && string(p.ContainersData) != "null" {
		var conts []map[string]interface{}
		if err := json.Unmarshal(p.ContainersData, &conts); err == nil {
			for _, c := range conts {
				if seal, ok := c["seal_no"].(string); ok && seal != "" {
					return seal, true
				}
			}
		}
	}
	if p.SealNo != "" {
		return p.SealNo, true
	}
	return "", false
}

func productHasContainerType(p models.LeadProduct) (string, bool) {
	if p.ContainerType != "" {
		return p.ContainerType, true
	}
	if len(p.ContainersData) > 0 && string(p.ContainersData) != "[]" && string(p.ContainersData) != "null" {
		var conts []map[string]interface{}
		if err := json.Unmarshal(p.ContainersData, &conts); err == nil {
			for _, c := range conts {
				if ct, ok := c["type"].(string); ok && ct != "" {
					return ct, true
				}
				if ct, ok := c["container_type"].(string); ok && ct != "" {
					return ct, true
				}
			}
		}
	}
	return "20' Dry Standard", true
}

func resolveReadinessJurisdiction(product models.LeadProduct, firm models.FirmProfile, shipment *models.Shipment) (dispatch string, origin string, rodtepEligible bool) {
	firmCountry := strings.ToUpper(strings.TrimSpace(firm.FirmCountry))
	origin = strings.ToUpper(strings.TrimSpace(product.OriginCountry))
	if origin == "" {
		origin = firmCountry
	}
	activePort := product.LoadingPort
	if shipment != nil && strings.TrimSpace(shipment.PortOfLoading) != "" {
		activePort = shipment.PortOfLoading
	}
	dispatch = compliance.ResolveEffectiveDispatchCountry(product.DispatchCountry, activePort, origin, firmCountry)
	rodtepEligible = dispatch == "IN" && origin == "IN"
	return dispatch, origin, rodtepEligible
}

func getDocRequirements(docType string, product models.LeadProduct, firm models.FirmProfile, shipment *models.Shipment) (critical []string, recommended []string) {
	desc := doccatalog.Resolve(docType)
	if desc == nil {
		return []string{}, []string{}
	}

	critical = append([]string{}, desc.CriticalFields...)
	recommended = append([]string{}, desc.RecommendedFields...)

	dispatch, _, rodtepEligible := resolveReadinessJurisdiction(product, firm, shipment)
	isIndiaDispatch := dispatch == "IN"

	if desc.CanonicalType == "RodtepClaimSheet" && !rodtepEligible {
		// RoDTEP is an Indian government incentive requiring BOTH Indian dispatch and Indian product origin
		return []string{"firm_country_in"}, []string{}
	}

	// 1. Non-Indian Dispatch Jurisdiction adjustments
	if !isIndiaDispatch {
		replaceKey := func(slice []string, oldKey, newKey string) []string {
			out := make([]string, len(slice))
			for i, k := range slice {
				if k == oldKey {
					out[i] = newKey
				} else {
					out[i] = k
				}
			}
			return out
		}
		critical = replaceKey(critical, "iec_code", "exporter_tax_id")
		recommended = replaceKey(recommended, "iec_code", "exporter_tax_id")

		if desc.CanonicalType == "ShippingBillDataSheet" {
			// US EEI / EU EAD / UK CDS require universal exporter_tax_id, omitting Indian-specific statutory codes
			filteredCrit := make([]string, 0, len(critical))
			for _, k := range critical {
				if k != "iec_code" && k != "ad_code" && k != "gstin" {
					filteredCrit = append(filteredCrit, k)
				}
			}
			critical = append(filteredCrit, "exporter_tax_id")

			filteredRecom := make([]string, 0, len(recommended))
			for _, k := range recommended {
				if k != "ad_code" && k != "gstin" {
					filteredRecom = append(filteredRecom, k)
				}
			}
			recommended = filteredRecom
		}
	}

	// 2. Payment Method adjustments for ProformaInvoice
	if desc.CanonicalType == "ProformaInvoice" {
		isLC := false
		pm := strings.ToUpper(product.PaymentMethod)
		if strings.Contains(pm, "LC") || strings.Contains(pm, "LETTER OF CREDIT") {
			isLC = true
		}
		if isLC {
			// For LC, bank details are recommended (best practice) but not strictly critical
			recommended = append(recommended, "bank_name", "bank_swift", "bank_account_no")
		} else {
			// For TT/Advance, bank details are absolutely critical to receive payment
			critical = append(critical, "bank_name", "bank_swift", "bank_account_no")
		}
	}

	// 3. Hazardous goods adjustments for transport documents
	if desc.CanonicalType == "ShippingInstructions" || desc.CanonicalType == "SLI" {
		isHaz := (shipment != nil && shipment.IsHazardous) || (shipment == nil && product.IsHazardous)
		if isHaz {
			critical = append(critical, "un_number", "imdg_class")
			recommended = append(recommended, "packing_group", "dg_emergency_contact")
		}
	}

	// Deduplicate in case of dynamic additions
	dedup := func(slice []string) []string {
		seen := make(map[string]bool, len(slice))
		res := make([]string, 0, len(slice))
		for _, s := range slice {
			if !seen[s] {
				seen[s] = true
				res = append(res, s)
			}
		}
		return res
	}

	return dedup(critical), dedup(recommended)
}

func getFieldValue(key string, product models.LeadProduct, lead models.Lead, firm models.FirmProfile, shipment *models.Shipment) string {
	switch key {
	// Firm scope
	case "seller_name":
		return firm.CompanyName
	case "seller_address":
		return firm.CompanyAddress
	case "bank_name":
		return firm.BankName
	case "bank_branch":
		return firm.BankBranch
	case "bank_account_no":
		return firm.BankAccountNo
	case "bank_swift":
		return firm.BankSWIFT
	case "iec_code":
		return firm.IECCode
	case "ad_code":
		return firm.ADCode
	case "gstin":
		return firm.GSTIN
	case "exporter_tax_id":
		if firm.EinNumber != "" { return firm.EinNumber }
		if firm.IECCode != "" { return firm.IECCode }
		if firm.EoriNumber != "" { return firm.EoriNumber }
		if firm.AbnNumber != "" { return firm.AbnNumber }
		if firm.TrnNumber != "" { return firm.TrnNumber }
		if firm.GenericTaxId != "" { return firm.GenericTaxId }
		return firm.TaxId1
	case "firm_country_in":
		dispatch, origin, ok := resolveReadinessJurisdiction(product, firm, shipment)
		if ok {
			return "India (Eligible)"
		}
		return fmt.Sprintf("Dispatch: %s / Origin: %s (Ineligible — Requires Both India Dispatch & India Origin)", dispatch, origin)
	case "rodtep_rate":
		if firm.RodtepRate != "" { return firm.RodtepRate }
		if product.HsCode != "" { return "Customs Tariff Schedule (Auto)" }
		return ""

	// Lead scope
	case "buyer_name":
		if lead.OrganizationName != "" { return lead.OrganizationName }
		return lead.ContactName
	case "buyer_address":
		if lead.BuyerAddress != "" { return lead.BuyerAddress }
		if product.DestinationCountry != "" { return utils.GetCountryName(product.DestinationCountry) }
		return utils.GetCountryName(lead.BuyerCountry)

	// Deal / Order scope
	case "product_name":
		return product.ProductName
	case "origin_country":
		if product.OriginCountry != "" {
			return utils.GetCountryName(product.OriginCountry)
		}
		return ""
	case "destination_country":
		code := product.DestinationCountry
		if code == "" {
			code = lead.BuyerCountry
		}
		if code != "" {
			return utils.GetCountryName(code)
		}
		return ""
	case "target_price":
		if product.TargetPrice > 0 { return fmt.Sprintf("%v", product.TargetPrice) }
		return ""
	case "currency":
		return product.TargetCurrency
	case "incoterm":
		return product.Incoterm
	case "payment_method":
		return product.PaymentMethod
	case "hs_code":
		return product.HsCode
	case "quote_validity":
		if product.ValidityPeriod != "" { return product.ValidityPeriod }
		return product.RfqDuration
	case "specifications":
		return product.Specifications
	case "lc_compliance_record":
		if product.LcComplianceRecord != nil { return product.LcComplianceRecord.Status }
		return ""
	case "third_party_cert_no":
		if product.ThirdPartyCertNo != "" { return product.ThirdPartyCertNo }
		if product.Specifications != "" && strings.Contains(strings.ToUpper(product.Specifications), "CERT") {
			return product.Specifications
		}
		return ""

	// Consignment scope (Compile-Time & Run-Time Zero Fallback when shipment != nil)
	case "quantity":
		if shipment != nil {
			if shipment.ShipmentQty > 0 { return fmt.Sprintf("%v", shipment.ShipmentQty) }
			if shipment.NetWeight > 0 { return fmt.Sprintf("%v", shipment.NetWeight) }
			if len(shipment.LineItems) > 0 {
				var totalQty float64
				for _, itm := range shipment.LineItems { totalQty += itm.Quantity }
				if totalQty > 0 { return fmt.Sprintf("%v", totalQty) }
			}
			return "" // Zero fallback to master contract estimate
		}
		if product.EstimatedQty > 0 { return fmt.Sprintf("%v", product.EstimatedQty) }
		return ""

	case "bl_awb_number":
		if shipment != nil { return shipment.BlNumber }
		return product.BlAwbNumber

	case "vessel_name":
		if shipment != nil { return shipment.VesselName }
		return product.VesselName

	case "voyage_number":
		if shipment != nil { return shipment.VoyageNumber }
		return product.VoyageNumber

	case "container_number":
		if shipment != nil {
			val, _ := shipmentHasContainer(shipment)
			return val
		}
		val, _ := productHasContainer(product)
		return val

	case "seal_no":
		if shipment != nil {
			val, _ := shipmentHasSeal(shipment)
			return val
		}
		val, _ := productHasSeal(product)
		return val

	case "gross_weight":
		if shipment != nil {
			if shipment.GrossWeight > 0 { return fmt.Sprintf("%v", shipment.GrossWeight) }
			var sum float64
			for _, itm := range shipment.LineItems { sum += itm.GrossWeight }
			if sum > 0 { return fmt.Sprintf("%v", sum) }
			return ""
		}
		if product.GrossWeight > 0 { return fmt.Sprintf("%v", product.GrossWeight) }
		return ""

	case "net_weight":
		if shipment != nil {
			if shipment.NetWeight > 0 { return fmt.Sprintf("%v", shipment.NetWeight) }
			var sum float64
			for _, itm := range shipment.LineItems { sum += itm.NetWeight }
			if sum > 0 { return fmt.Sprintf("%v", sum) }
			return ""
		}
		if product.NetWeight > 0 { return fmt.Sprintf("%v", product.NetWeight) }
		return ""

	case "weight_unit":
		if shipment != nil {
			if shipment.WeightUnit != "" { return shipment.WeightUnit }
			if shipment.GrossWeight > 0 || shipment.NetWeight > 0 || len(shipment.LineItems) > 0 { return "MT" }
			return ""
		}
		if product.WeightUnit != "" { return product.WeightUnit }
		if product.EstimatedQtyUnit != "" { return product.EstimatedQtyUnit }
		return "MT"

	case "total_packages":
		if shipment != nil {
			if shipment.TotalPackages > 0 { return fmt.Sprintf("%v", shipment.TotalPackages) }
			var sum int
			for _, itm := range shipment.LineItems { sum += itm.TotalPkgs }
			if sum > 0 { return fmt.Sprintf("%v", sum) }
			return ""
		}
		if product.TotalPackages > 0 { return fmt.Sprintf("%v", product.TotalPackages) }
		return ""

	case "package_type":
		if shipment != nil {
			if shipment.PackageType != "" { return shipment.PackageType }
			for _, itm := range shipment.LineItems {
				if itm.PackageType != "" { return itm.PackageType }
			}
			return ""
		}
		if product.PackageType != "" { return product.PackageType }
		return product.PackagingType

	case "packaging_type":
		if product.PackagingType != "" { return product.PackagingType }
		if shipment != nil && shipment.PackageType != "" { return shipment.PackageType }
		return product.PackageType

	case "shipping_marks":
		if shipment != nil { return shipment.ShippingMarks }
		return product.ShippingMarks

	case "cbm":
		if shipment != nil {
			if shipment.Cbm > 0 { return fmt.Sprintf("%v", shipment.Cbm) }
			return ""
		}
		if product.Cbm > 0 { return fmt.Sprintf("%v", product.Cbm) }
		return ""

	case "container_type":
		if shipment != nil {
			val, _ := shipmentHasContainerType(shipment)
			return val
		}
		val, _ := productHasContainerType(product)
		return val

	case "port_of_loading":
		if shipment != nil && shipment.PortOfLoading != "" {
			return shipment.PortOfLoading
		}
		if product.LoadingPort != "" {
			return product.LoadingPort
		}
		return firm.DefaultLoadingPort

	case "port_of_destination", "port_of_discharge":
		if shipment != nil && shipment.PortOfDischarge != "" {
			return shipment.PortOfDischarge
		}
		return product.DestinationPort

	case "is_hazardous":
		if shipment != nil {
			if shipment.IsHazardous { return "YES" }
			return "NO"
		}
		if product.IsHazardous { return "YES" }
		return "NO"

	case "un_number":
		if shipment != nil { return shipment.UnNumber }
		return product.UnNumber

	case "imdg_class":
		if shipment != nil { return shipment.ImdgClass }
		return product.ImdgClass

	case "packing_group":
		if shipment != nil { return shipment.PackingGroup }
		return product.PackingGroup

	case "dg_emergency_contact":
		if shipment != nil { return shipment.DgEmergencyContact }
		return product.DgEmergencyContact

	case "notify_party_name":
		if shipment != nil && shipment.NotifyPartyName != "" { return shipment.NotifyPartyName }
		if product.NotifyPartyName != "" { return product.NotifyPartyName }
		if lead.OrganizationName != "" { return lead.OrganizationName }
		return lead.ContactName

	case "notify_party_address":
		if shipment != nil && shipment.NotifyPartyAddress != "" { return shipment.NotifyPartyAddress }
		if product.NotifyPartyAddress != "" { return product.NotifyPartyAddress }
		return lead.BuyerAddress

	case "also_notify_name":
		if shipment != nil { return shipment.AlsoNotifyName }
		return product.AlsoNotifyName

	case "also_notify_address":
		if shipment != nil { return shipment.AlsoNotifyAddress }
		return product.AlsoNotifyAddress
	}
	return ""
}

func checkFieldFilled(key string, product models.LeadProduct, lead models.Lead, firm models.FirmProfile, shipment *models.Shipment) bool {
	switch key {
	// Firm scope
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
	case "ad_code":
		return firm.ADCode != ""
	case "gstin":
		return firm.GSTIN != ""
	case "exporter_tax_id":
		return firm.EinNumber != "" || firm.IECCode != "" || firm.EoriNumber != "" || firm.AbnNumber != "" || firm.TrnNumber != "" || firm.GenericTaxId != "" || firm.TaxId1 != ""
	case "firm_country_in":
		_, _, ok := resolveReadinessJurisdiction(product, firm, shipment)
		return ok
	case "rodtep_rate":
		return firm.RodtepRate != "" || product.HsCode != ""

	// Lead scope
	case "buyer_name":
		return lead.OrganizationName != "" || lead.ContactName != ""
	case "buyer_address":
		return lead.BuyerAddress != "" || lead.BuyerCountry != "" || product.DestinationCountry != ""

	// Deal / Order scope
	case "product_name":
		return product.ProductName != ""
	case "origin_country":
		return product.OriginCountry != ""
	case "destination_country":
		return product.DestinationCountry != "" || lead.BuyerCountry != ""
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
		return product.ValidityPeriod != "" || product.RfqDuration != ""
	case "specifications":
		return product.Specifications != ""
	case "lc_compliance_record":
		return product.LcComplianceRecord != nil && product.LcComplianceRecord.Status == "completed"
	case "third_party_cert_no":
		if product.ThirdPartyCertNo != "" { return true }
		return product.Specifications != "" && strings.Contains(strings.ToUpper(product.Specifications), "CERT")

	// Consignment scope (Compile-Time & Run-Time Zero Fallback when shipment != nil)
	case "quantity":
		if shipment != nil {
			if shipment.ShipmentQty > 0 || shipment.NetWeight > 0 { return true }
			if len(shipment.LineItems) > 0 {
				var totalQty float64
				for _, itm := range shipment.LineItems { totalQty += itm.Quantity }
				return totalQty > 0
			}
			return false // Zero fallback to master contract estimate
		}
		return product.EstimatedQty > 0

	case "bl_awb_number":
		if shipment != nil { return shipment.BlNumber != "" }
		return product.BlAwbNumber != ""

	case "vessel_name":
		if shipment != nil { return shipment.VesselName != "" }
		return product.VesselName != ""

	case "voyage_number":
		if shipment != nil { return shipment.VoyageNumber != "" }
		return product.VoyageNumber != ""

	case "container_number":
		if shipment != nil {
			_, ok := shipmentHasContainer(shipment)
			return ok
		}
		_, ok := productHasContainer(product)
		return ok

	case "seal_no":
		if shipment != nil {
			_, ok := shipmentHasSeal(shipment)
			return ok
		}
		_, ok := productHasSeal(product)
		return ok

	case "gross_weight":
		if shipment != nil {
			if shipment.GrossWeight > 0 { return true }
			var sum float64
			for _, itm := range shipment.LineItems { sum += itm.GrossWeight }
			return sum > 0
		}
		return product.GrossWeight > 0

	case "net_weight":
		if shipment != nil {
			if shipment.NetWeight > 0 { return true }
			var sum float64
			for _, itm := range shipment.LineItems { sum += itm.NetWeight }
			return sum > 0
		}
		return product.NetWeight > 0

	case "weight_unit":
		if shipment != nil {
			return shipment.WeightUnit != "" || shipment.GrossWeight > 0 || shipment.NetWeight > 0 || len(shipment.LineItems) > 0
		}
		return product.WeightUnit != "" || product.EstimatedQtyUnit != ""

	case "total_packages":
		if shipment != nil {
			if shipment.TotalPackages > 0 { return true }
			var sum int
			for _, itm := range shipment.LineItems { sum += itm.TotalPkgs }
			return sum > 0
		}
		return product.TotalPackages > 0

	case "package_type":
		if shipment != nil {
			if shipment.PackageType != "" { return true }
			for _, itm := range shipment.LineItems {
				if itm.PackageType != "" { return true }
			}
			return false
		}
		return product.PackageType != "" || product.PackagingType != ""

	case "packaging_type":
		if product.PackagingType != "" || product.PackageType != "" { return true }
		return shipment != nil && shipment.PackageType != ""

	case "shipping_marks":
		if shipment != nil { return shipment.ShippingMarks != "" }
		return product.ShippingMarks != ""

	case "cbm":
		if shipment != nil { return shipment.Cbm > 0 }
		return product.Cbm > 0

	case "container_type":
		if shipment != nil {
			_, ok := shipmentHasContainerType(shipment)
			return ok
		}
		_, ok := productHasContainerType(product)
		return ok

	case "port_of_loading":
		if shipment != nil && shipment.PortOfLoading != "" {
			return true
		}
		return product.LoadingPort != "" || firm.DefaultLoadingPort != ""

	case "port_of_destination", "port_of_discharge":
		if shipment != nil && shipment.PortOfDischarge != "" {
			return true
		}
		return product.DestinationPort != ""

	case "is_hazardous":
		return true // Binary classification, always filled (default NO)

	case "un_number":
		if shipment != nil { return shipment.UnNumber != "" }
		return product.UnNumber != ""

	case "imdg_class":
		if shipment != nil { return shipment.ImdgClass != "" }
		return product.ImdgClass != ""

	case "packing_group":
		if shipment != nil { return shipment.PackingGroup != "" }
		return product.PackingGroup != ""

	case "dg_emergency_contact":
		if shipment != nil { return shipment.DgEmergencyContact != "" }
		return product.DgEmergencyContact != ""

	case "notify_party_name":
		if shipment != nil && shipment.NotifyPartyName != "" { return true }
		if product.NotifyPartyName != "" { return true }
		return lead.OrganizationName != "" || lead.ContactName != ""

	case "notify_party_address":
		if shipment != nil && shipment.NotifyPartyAddress != "" { return true }
		if product.NotifyPartyAddress != "" { return true }
		return lead.BuyerAddress != ""

	case "also_notify_name":
		if shipment != nil { return shipment.AlsoNotifyName != "" }
		return product.AlsoNotifyName != ""

	case "also_notify_address":
		if shipment != nil { return shipment.AlsoNotifyAddress != "" }
		return product.AlsoNotifyAddress != ""
	}
	return false
}

// GetDocumentReadiness evaluates a single document against deal/shipment context
func GetDocumentReadiness(docType string, product models.LeadProduct, lead models.Lead, firm models.FirmProfile, shipment *models.Shipment) DocumentReadinessReport {
	// Order-scoped documents (Quotation, ProformaInvoice, SalesContract, LcComplianceReport)
	// are bound strictly to the commercial contract commitment, never to partial consignments
	if !doccatalog.IsShipmentScoped(docType) {
		shipment = nil
	}

	criticalKeys, recommendedKeys := getDocRequirements(docType, product, firm, shipment)

	var missingCritical []ReadinessField
	var missingRecommended []ReadinessField
	var filledFields []ReadinessField

	filledCriticalCount := 0
	filledRecommendedCount := 0

	for _, key := range criticalKeys {
		if checkFieldFilled(key, product, lead, firm, shipment) {
			filledCriticalCount++
			if field, ok := AllFields[key]; ok {
				field.Value = getFieldValue(key, product, lead, firm, shipment)
				filledFields = append(filledFields, field)
			}
		} else {
			if field, ok := AllFields[key]; ok {
				missingCritical = append(missingCritical, field)
			}
		}
	}

	for _, key := range recommendedKeys {
		if checkFieldFilled(key, product, lead, firm, shipment) {
			filledRecommendedCount++
			if field, ok := AllFields[key]; ok {
				field.Value = getFieldValue(key, product, lead, firm, shipment)
				filledFields = append(filledFields, field)
			}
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
		criticalScore = 70.0
	}

	recommendedScore := 0.0
	if totalRecommended > 0 {
		recommendedScore = float64(filledRecommendedCount) / float64(totalRecommended) * 30.0
	} else {
		recommendedScore = 30.0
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
		filledFields = []ReadinessField{}
	}

	return DocumentReadinessReport{
		DocType:            docType,
		ReadinessScore:     readinessScore,
		MissingCritical:    missingCritical,
		MissingRecommended: missingRecommended,
		FilledFields:       filledFields,
	}
}

// GetBatchDocumentReadiness evaluates all 20 canonical documents for a deal in a single in-memory execution.
func GetBatchDocumentReadiness(product models.LeadProduct, lead models.Lead, firm models.FirmProfile, shipment *models.Shipment) map[string]DocumentReadinessReport {
	allDocs := doccatalog.GetAll()
	reports := make(map[string]DocumentReadinessReport, len(allDocs))
	for _, desc := range allDocs {
		reports[desc.CanonicalType] = GetDocumentReadiness(desc.CanonicalType, product, lead, firm, shipment)
	}
	return reports
}
