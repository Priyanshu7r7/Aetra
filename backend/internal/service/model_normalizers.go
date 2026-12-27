package service

import (
	"encoding/json"
	"strings"

	"exim-backend/internal/compliance"
	"exim-backend/internal/models"
	"exim-backend/internal/utils"

	"gorm.io/datatypes"
)

// NormalizeFirmProfileForSave cleans and normalizes FirmProfile fields safely on save.
func NormalizeFirmProfileForSave(p *models.FirmProfile) {
	if p == nil {
		return
	}
	p.CompanyName = utils.NormalizeEntityTitle(p.CompanyName)
	p.CompanyAddress = utils.NormalizeSentence(p.CompanyAddress)
	p.Email = utils.NormalizeEmail(p.Email)
	p.Phone = utils.CleanSingleLine(p.Phone)

	p.IECCode = utils.NormalizeCompactCode(p.IECCode)
	p.GSTIN = utils.NormalizeCompactCode(p.GSTIN)
	p.ADCode = utils.NormalizeCompactCode(p.ADCode)
	p.VatNumber = utils.NormalizeCompactCode(p.VatNumber)
	p.EoriNumber = utils.NormalizeCompactCode(p.EoriNumber)
	p.EinNumber = utils.NormalizeCompactCode(p.EinNumber)
	p.AbnNumber = utils.NormalizeCompactCode(p.AbnNumber)
	p.TrnNumber = utils.NormalizeCompactCode(p.TrnNumber)
	p.TaxId1 = utils.NormalizeCompactCode(p.TaxId1)
	p.TaxId2 = utils.NormalizeCompactCode(p.TaxId2)
	p.TaxId3 = utils.NormalizeCompactCode(p.TaxId3)
	p.GenericTaxId = utils.NormalizeCodeUpper(p.GenericTaxId)
	p.GenericTradeLicense = utils.NormalizeCodeUpper(p.GenericTradeLicense)

	p.BankName = utils.NormalizeEntityTitle(p.BankName)
	p.BankBranch = utils.NormalizeSmartTitle(p.BankBranch)
	p.BankAccountNo = utils.NormalizeCompactCode(p.BankAccountNo)
	p.BankSWIFT = utils.NormalizeCompactCode(p.BankSWIFT)
	p.BankIBAN = utils.NormalizeCompactCode(p.BankIBAN)
	p.DefaultLoadingPort = utils.NormalizePortNameOrCode(p.DefaultLoadingPort)
	p.RodtepRate = utils.CleanSingleLine(p.RodtepRate)

	if len(p.SectorLicenses) > 0 {
		var licenses map[string]string
		if err := json.Unmarshal(p.SectorLicenses, &licenses); err == nil && len(licenses) > 0 {
			changed := false
			for k, v := range licenses {
				norm := utils.CleanSingleLine(utils.NormalizeCodeUpper(v))
				if norm != v {
					licenses[k] = norm
					changed = true
				}
			}
			if changed {
				if raw, err := json.Marshal(licenses); err == nil {
					p.SectorLicenses = datatypes.JSON(raw)
				}
			}
		}
	}
}

// NormalizeLeadForSave normalizes trade contact fields while leaving internal statuses/platforms untouched.
func NormalizeLeadForSave(l *models.Lead) {
	if l == nil {
		return
	}
	l.OrganizationName = utils.NormalizeEntityTitle(l.OrganizationName)
	l.ContactName = utils.NormalizeSmartTitle(l.ContactName)
	l.Email = utils.NormalizeEmail(l.Email)
	l.MobileNo = utils.CleanSingleLine(l.MobileNo)
	l.PhoneNo = utils.CleanSingleLine(l.PhoneNo)
	l.BuyerAddress = utils.NormalizeSentence(l.BuyerAddress)
	l.Remarks = utils.NormalizeSentence(l.Remarks)
	l.LeadNotes = utils.NormalizeSentence(l.LeadNotes)
	l.TaxID = utils.NormalizeCodeUpper(l.TaxID)
	l.RegistrationNumber = utils.NormalizeCodeUpper(l.RegistrationNumber)
}

// NormalizeCategoryDataJSON enforces scope-aware normalization strictly on `type == "string"` schema fields,
// leaving select, number, date, and boolean values untouched.
func NormalizeCategoryDataJSON(
	raw datatypes.JSON,
	hsCode, origin, dispatch, dest string,
	sb *compliance.SchemaBuilder,
) datatypes.JSON {
	if len(raw) == 0 || sb == nil {
		return raw
	}
	var catMap map[string]interface{}
	if err := json.Unmarshal(raw, &catMap); err != nil || len(catMap) == 0 {
		return raw
	}

	uiSchema := sb.BuildSchemaWithDispatch(hsCode, origin, dispatch, dest)
	props, _ := uiSchema["properties"].(map[string]interface{})

	changed := false
	for k, v := range catMap {
		strVal, isStr := v.(string)
		if !isStr {
			continue
		}
		if k == "packaging_description" {
			norm := utils.NormalizeSentence(strVal)
			if norm != strVal {
				catMap[k] = norm
				changed = true
			}
			continue
		}
		def, exists := props[k].(map[string]interface{})
		if !exists {
			continue
		}
		fieldType, _ := def["type"].(string)
		if fieldType != "string" {
			continue // Never alter select, number, date, or boolean fields
		}
		scope, _ := def["scope"].(string)
		var norm string
		switch scope {
		case "exporter", "importer", "deal_cert":
			norm = utils.CleanSingleLine(utils.NormalizeCodeUpper(strVal))
		case "commodity":
			norm = utils.NormalizeSentence(strVal)
		default:
			norm = utils.CleanWhitespaceMultiline(strVal)
		}
		if norm != strVal {
			catMap[k] = norm
			changed = true
		}
	}

	if !changed {
		return raw
	}
	if out, err := json.Marshal(catMap); err == nil {
		return datatypes.JSON(out)
	}
	return raw
}

// NormalizeProductForSave enforces unified enterprise text normalization across LeadProduct & CategoryData.
// When touched is non-nil, only fields returning true from touched(jsonKey) are rewritten (preventing
// partial PATCHes from producing unrelated compliance ledger diffs on legacy records).
func NormalizeProductForSave(p *models.LeadProduct, sb *compliance.SchemaBuilder) {
	NormalizeProductFields(p, sb, nil)
}

func NormalizeProductFields(p *models.LeadProduct, sb *compliance.SchemaBuilder, touched func(string) bool) {
	if p == nil {
		return
	}
	should := func(key string) bool {
		return touched == nil || touched(key)
	}
	if should("product_name") {
		p.ProductName = utils.NormalizeSmartTitle(p.ProductName)
	}
	if should("category") {
		p.Category = utils.CleanSingleLine(p.Category)
	}
	if should("sub_category") {
		p.SubCategory = utils.CleanSingleLine(p.SubCategory)
	}
	if should("specifications") {
		p.Specifications = utils.NormalizeSentence(p.Specifications)
	}
	if should("loading_port") {
		p.LoadingPort = utils.NormalizePortNameOrCode(p.LoadingPort)
	}
	if should("destination_port") {
		p.DestinationPort = utils.NormalizePortNameOrCode(p.DestinationPort)
	}
	if should("hs_code") {
		p.HsCode = utils.CleanSingleLine(p.HsCode)
	}
	if should("deal_notes") {
		p.DealNotes = utils.NormalizeSentence(p.DealNotes)
	}
	if should("bank_name") {
		p.BankName = utils.NormalizeEntityTitle(p.BankName)
	}
	if should("bank_swift") {
		p.BankSwift = utils.NormalizeCompactCode(p.BankSwift)
	}
	if should("collecting_bank_branch") {
		p.CollectingBankBranch = utils.NormalizeSmartTitle(p.CollectingBankBranch)
	}
	if should("collecting_bank_address") {
		p.CollectingBankAddress = utils.NormalizeSentence(p.CollectingBankAddress)
	}
	if should("payment_reference") {
		p.PaymentReference = utils.NormalizeCodeUpper(p.PaymentReference)
	}
	if should("balance_payment_reference") {
		p.BalancePaymentReference = utils.NormalizeCodeUpper(p.BalancePaymentReference)
	}
	if should("purchase_order_ref") {
		p.PurchaseOrderRef = utils.NormalizeCodeUpper(p.PurchaseOrderRef)
	}
	if should("third_party_cert_no") {
		p.ThirdPartyCertNo = utils.NormalizeCodeUpper(p.ThirdPartyCertNo)
	}
	if should("shipping_marks") {
		p.ShippingMarks = utils.NormalizeCodeUpper(p.ShippingMarks)
	}
	if should("vessel_name") {
		p.VesselName = utils.NormalizeEntityTitle(p.VesselName)
	}
	if should("voyage_number") {
		p.VoyageNumber = utils.NormalizeCodeUpper(p.VoyageNumber)
	}
	if should("container_number") {
		p.ContainerNumber = utils.NormalizeCompactCode(p.ContainerNumber)
	}
	if should("seal_no") {
		p.SealNo = utils.NormalizeCodeUpper(p.SealNo)
	}
	if should("bl_awb_number") {
		p.BlAwbNumber = utils.NormalizeCompactCode(p.BlAwbNumber)
	}
	if should("notify_party_name") {
		p.NotifyPartyName = utils.NormalizeEntityTitle(p.NotifyPartyName)
	}
	if should("notify_party_address") {
		p.NotifyPartyAddress = utils.NormalizeSentence(p.NotifyPartyAddress)
	}
	if should("also_notify_name") {
		p.AlsoNotifyName = utils.NormalizeEntityTitle(p.AlsoNotifyName)
	}
	if should("also_notify_address") {
		p.AlsoNotifyAddress = utils.NormalizeSentence(p.AlsoNotifyAddress)
	}
	if should("un_number") {
		p.UnNumber = utils.NormalizeCompactCode(p.UnNumber)
	}
	if should("imdg_class") {
		p.ImdgClass = utils.NormalizeCodeUpper(p.ImdgClass)
	}
	if should("packing_group") {
		p.PackingGroup = utils.NormalizeCodeUpper(p.PackingGroup)
	}
	if should("dg_proper_shipping_name") {
		p.DgProperShippingName = utils.NormalizeSmartTitle(p.DgProperShippingName)
	}
	if should("dg_emergency_contact") {
		p.DgEmergencyContact = utils.CleanSingleLine(p.DgEmergencyContact)
	}
	if should("category_data") {
		p.CategoryData = NormalizeCategoryDataJSON(
			p.CategoryData, p.HsCode, p.OriginCountry, p.DispatchCountry, p.DestinationCountry, sb,
		)
	}
}

var shipmentFieldMode = map[string]func(string) string{
	"bl_number":               utils.NormalizeCompactCode,
	"bl_awb_number":           utils.NormalizeCompactCode,
	"booking_ref":             utils.NormalizeCompactCode,
	"vessel_imo":              utils.NormalizeCompactCode,
	"vessel_mmsi":             utils.NormalizeCompactCode,
	"carrier_scac":            utils.NormalizeCompactCode,
	"un_number":               utils.NormalizeCompactCode,
	"voyage_number":           utils.NormalizeCodeUpper,
	"imdg_class":              utils.NormalizeCodeUpper,
	"packing_group":           utils.NormalizeCodeUpper,
	"purchase_order_ref":      utils.NormalizeCodeUpper,
	"shipping_marks":          utils.NormalizeCodeUpper,
	"vessel_name":             utils.NormalizeEntityTitle,
	"forwarder_name":          utils.NormalizeEntityTitle,
	"notify_party_name":       utils.NormalizeEntityTitle,
	"also_notify_name":        utils.NormalizeEntityTitle,
	"bank_name":               utils.NormalizeEntityTitle,
	"notify_party_bank":       utils.NormalizeEntityTitle,
	"notify_party_address":    utils.NormalizeSentence,
	"also_notify_address":     utils.NormalizeSentence,
	"port_of_loading":         utils.NormalizePortNameOrCode,
	"port_of_discharge":       utils.NormalizePortNameOrCode,
	"port_of_destination":     utils.NormalizePortNameOrCode,
	"dg_proper_shipping_name": utils.NormalizeSmartTitle,
	"dg_emergency_contact":    utils.CleanSingleLine,
	"dimensions_cm":           utils.CleanSingleLine,
}

// NormalizeShipmentUpdateMap normalizes shipment header fields, container rows, and line items cleanly.
func NormalizeShipmentUpdateMap(updateData map[string]interface{}) {
	for key, fn := range shipmentFieldMode {
		if raw, ok := updateData[key]; ok {
			if s, isStr := raw.(string); isStr {
				updateData[key] = fn(s)
			}
		}
	}

	if rawConts, ok := updateData["containers_data"]; ok && rawConts != nil {
		if b, err := json.Marshal(rawConts); err == nil {
			updateData["containers_data"] = NormalizeContainersJSON(datatypes.JSON(b))
		}
	}
}

// NormalizeContainersJSON normalizes container_no and seal_no entries inside containers_data JSONB.
func NormalizeContainersJSON(raw datatypes.JSON) datatypes.JSON {
	if len(raw) == 0 {
		return raw
	}
	var conts []map[string]interface{}
	if err := json.Unmarshal(raw, &conts); err != nil || len(conts) == 0 {
		return raw
	}
	changed := false
	for i := range conts {
		if v, ok := conts[i]["container_no"].(string); ok {
			norm := utils.NormalizeCompactCode(v)
			if norm != v {
				conts[i]["container_no"] = norm
				changed = true
			}
		}
		if v, ok := conts[i]["container_number"].(string); ok {
			norm := utils.NormalizeCompactCode(v)
			if norm != v {
				conts[i]["container_number"] = norm
				changed = true
			}
		}
		if v, ok := conts[i]["seal_no"].(string); ok {
			norm := utils.NormalizeCodeUpper(v)
			if norm != v {
				conts[i]["seal_no"] = norm
				changed = true
			}
		}
	}
	if !changed {
		return raw
	}
	if nb, err := json.Marshal(conts); err == nil {
		return datatypes.JSON(nb)
	}
	return raw
}

// NormalizeShipmentForSave normalizes newly created Shipment structs before DB insert.
func NormalizeShipmentForSave(s *models.Shipment) {
	if s == nil {
		return
	}
	s.BlNumber = utils.NormalizeCompactCode(s.BlNumber)
	s.CarrierScac = utils.NormalizeCompactCode(s.CarrierScac)
	s.VesselImo = utils.NormalizeCompactCode(s.VesselImo)
	s.VesselMmsi = utils.NormalizeCompactCode(s.VesselMmsi)
	s.UnNumber = utils.NormalizeCompactCode(s.UnNumber)
	s.VoyageNumber = utils.NormalizeCodeUpper(s.VoyageNumber)
	s.ImdgClass = utils.NormalizeCodeUpper(s.ImdgClass)
	s.PackingGroup = utils.NormalizeCodeUpper(s.PackingGroup)
	s.PurchaseOrderRef = utils.NormalizeCodeUpper(s.PurchaseOrderRef)
	s.ShippingMarks = utils.NormalizeCodeUpper(s.ShippingMarks)
	s.VesselName = utils.NormalizeEntityTitle(s.VesselName)
	s.NotifyPartyName = utils.NormalizeEntityTitle(s.NotifyPartyName)
	s.AlsoNotifyName = utils.NormalizeEntityTitle(s.AlsoNotifyName)
	s.BankName = utils.NormalizeEntityTitle(s.BankName)
	s.NotifyPartyAddress = utils.NormalizeSentence(s.NotifyPartyAddress)
	s.AlsoNotifyAddress = utils.NormalizeSentence(s.AlsoNotifyAddress)
	s.PortOfLoading = utils.NormalizePortNameOrCode(s.PortOfLoading)
	s.PortOfDischarge = utils.NormalizePortNameOrCode(s.PortOfDischarge)
	s.DgProperShippingName = utils.NormalizeSmartTitle(s.DgProperShippingName)
	s.DgEmergencyContact = utils.CleanSingleLine(s.DgEmergencyContact)
	s.DimensionsCm = utils.CleanSingleLine(s.DimensionsCm)
	s.ContainersData = NormalizeContainersJSON(s.ContainersData)
	NormalizeShipmentLineItems(s.LineItems)
}

// NormalizeShipmentLineItems normalizes relational ShipmentLineItem fields before DB insert.
func NormalizeShipmentLineItems(lines []models.ShipmentLineItem) {
	for i := range lines {
		lines[i].Description = utils.NormalizeSmartTitle(lines[i].Description)
		lines[i].HsCode = utils.CleanSingleLine(lines[i].HsCode)
		lines[i].ContainerNo = utils.NormalizeCompactCode(lines[i].ContainerNo)
		lines[i].ShippingMarks = utils.NormalizeCodeUpper(lines[i].ShippingMarks)
	}
}

var docExtraFieldMode = map[string]func(string) string{
	"buyer_contact_name": utils.NormalizeSmartTitle,
	"buyer_name":         utils.NormalizeEntityTitle,
	"buyer_email":        utils.NormalizeEmail,
	"buyer_address":      utils.NormalizeSentence,
	"buyer_tax_id":       utils.NormalizeCodeUpper,
	"vessel_name":        utils.NormalizeEntityTitle,
	"forwarder_name":     utils.NormalizeEntityTitle,
	"notify_party_name":  utils.NormalizeEntityTitle,
	"bl_number":          utils.NormalizeCompactCode,
	"bl_awb_number":      utils.NormalizeCompactCode,
	"lc_number":          utils.NormalizeCodeUpper,
	"container_number":   utils.NormalizeCompactCode,
	"seal_number":        utils.NormalizeCodeUpper,
	"seal_no":            utils.NormalizeCodeUpper,
	"voyage_number":      utils.NormalizeCodeUpper,
	"shipping_marks":     utils.NormalizeCodeUpper,
	"port_of_loading":    utils.NormalizePortNameOrCode,
	"port_of_discharge":  utils.NormalizePortNameOrCode,
	"eccn":               utils.NormalizeCodeUpper,
	"test_report_number": utils.NormalizeCodeUpper,
	"test_lab_name":      utils.NormalizeEntityTitle,
}

// NormalizeDocExtraData normalizes user overrides submitted in Document Studio prior to PDF generation.
func NormalizeDocExtraData(extra map[string]string) {
	if extra == nil {
		return
	}
	for k, fn := range docExtraFieldMode {
		if v, ok := extra[k]; ok && strings.TrimSpace(v) != "" {
			extra[k] = fn(v)
		}
	}
}
