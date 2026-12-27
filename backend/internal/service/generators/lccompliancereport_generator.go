package generators

import (
	"encoding/json"
	"exim-backend/internal/models"
	"fmt"
)

type LcComplianceReportGenerator struct{}

func (g *LcComplianceReportGenerator) GenerateData(ctx *GenerationContext) (map[string]interface{}, []string) {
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
	docData["validity_period"] = product.ValidityPeriod
	docData["packaging"] = product.PackagingType

	// LC Compliance checklist — auto-derived from deal data
	checklist := []map[string]interface{}{}
	addCheck := func(item string, ok bool, note string) {
		checklist = append(checklist, map[string]interface{}{"item": item, "ok": ok, "note": note})
	}
	productNote := "Missing"
	if product.ProductName != "" { productNote = product.ProductName }
	addCheck("Product Name Matches", product.ProductName != "", productNote)
	
	hsNote := "Missing"
	if product.HsCode != "" { hsNote = product.HsCode }
	addCheck("HS Code Present", product.HsCode != "", hsNote)
	
	addCheck("Quantity & Unit Specified", product.EstimatedQty > 0, fmt.Sprintf("%v %s", product.EstimatedQty, product.EstimatedQtyUnit))
	addCheck("Price & Currency Set", product.TargetPrice > 0, fmt.Sprintf("%v %s", product.TargetPrice, product.TargetCurrency))
	addCheck("Incoterm Specified", product.Incoterm != "", product.Incoterm)
	addCheck("Port of Loading Set", product.LoadingPort != "", product.LoadingPort)
	addCheck("Port of Destination Set", product.DestinationPort != "", product.DestinationPort)
	addCheck("Payment Method Set", product.PaymentMethod != "", product.PaymentMethod)
	addCheck("Packaging Specified", product.PackagingType != "", product.PackagingType)
	
	specNote := "Insufficient details"
	if len(product.Specifications) > 20 { 
		if len(product.Specifications) > 80 {
			specNote = product.Specifications[:77] + "..."
		} else {
			specNote = product.Specifications
		}
	}
	addCheck("Specifications Detailed", len(product.Specifications) > 20, specNote)
	
	bankNote := "Missing SWIFT code"
	if firmProfile.BankSWIFT != "" { bankNote = firmProfile.BankSWIFT }
	addCheck("Seller Bank Details", firmProfile.BankSWIFT != "", bankNote)
	
	addrNote := "Missing seller address"
	if firmProfile.CompanyAddress != "" { addrNote = firmProfile.CompanyAddress }
	addCheck("Seller Address Complete", firmProfile.CompanyAddress != "", addrNote)
	docData["lc_checklist"] = checklist

	// Inject the completed verification checklist data
	if product.LcComplianceRecord != nil {
		docData["lc_compliance_status"] = product.LcComplianceRecord.Status
		docData["lc_compliance_decision"] = product.LcComplianceRecord.OverallDecision
		docData["lc_compliance_bank_action"] = product.LcComplianceRecord.BankAction
		docData["lc_compliance_discrepancies_notes"] = product.LcComplianceRecord.DiscrepanciesNotes
		
		// Map MT700 Fields
		docData["lc_number"] = product.LcComplianceRecord.LcNumber
		docData["issuing_bank"] = product.LcComplianceRecord.IssuingBank
		docData["lc_expiry_date"] = product.LcComplianceRecord.LcExpiryDate
		docData["lc_expiry_place"] = product.LcComplianceRecord.LcExpiryPlace
		docData["presentation_date"] = product.LcComplianceRecord.PresentationDate
		docData["latest_shipment_date"] = product.LcComplianceRecord.LatestShipmentDate
		docData["partial_shipment_permitted"] = product.LcComplianceRecord.PartialShipmentPermitted
		docData["transhipment_permitted"] = product.LcComplianceRecord.TranshipmentPermitted

		// Map Section Notes
		docData["lc_compliance_ci_notes"] = product.LcComplianceRecord.CiNotes
		docData["lc_compliance_td_notes"] = product.LcComplianceRecord.TdNotes
		docData["lc_compliance_ins_notes"] = product.LcComplianceRecord.InsNotes
		docData["lc_compliance_co_notes"] = product.LcComplianceRecord.CoNotes
		docData["lc_compliance_pl_notes"] = product.LcComplianceRecord.PlNotes
		docData["lc_compliance_draft_notes"] = product.LcComplianceRecord.DraftNotes

		var ciData, tdData, insData, coData, plData, draftData map[string]interface{}

		addManualCheck := func(data map[string]interface{}, key string, label string) {
			if val, ok := data[key].(map[string]interface{}); ok {
				status, _ := val["status"].(string)
				note, _ := val["note"].(string)

				if status != "" && status != "na" {
					isOk := (status == "pass")
					if note == "" {
						if isOk {
							note = "Verified Compliant"
						} else {
							note = "Discrepancy Identified"
						}
					}
					addCheck(label, isOk, note)
				}
			}
		}

		if len(product.LcComplianceRecord.CommercialInvoiceData) > 0 {
			json.Unmarshal(product.LcComplianceRecord.CommercialInvoiceData, &ciData)
			docData["lc_compliance_ci"] = ciData

			addManualCheck(ciData, "issued_by_beneficiary", "[CI] Issued by Beneficiary?")
			addManualCheck(ciData, "made_to_applicant", "[CI] Made out to Applicant?")
			addManualCheck(ciData, "currency_matches", "[CI] Currency matches LC?")
			addManualCheck(ciData, "description_matches", "[CI] Description of goods corresponds?")
			addManualCheck(ciData, "value_not_exceed", "[CI] Value doesn't exceed credit amount?")
			addManualCheck(ciData, "no_overshipment", "[CI] No over-shipment breached?")
		}
		if len(product.LcComplianceRecord.TransportDocData) > 0 {
			json.Unmarshal(product.LcComplianceRecord.TransportDocData, &tdData)
			docData["lc_compliance_td"] = tdData

			addManualCheck(tdData, "clean_on_board", "[BL] Is it Clean on Board?")
			addManualCheck(tdData, "ports_correct", "[BL] Ports of Loading/Discharge correct?")
			addManualCheck(tdData, "signed_properly", "[BL] Properly signed by Carrier/Master?")
			addManualCheck(tdData, "shipped_on_board", "[BL] Indicates goods shipped on board?")
			addManualCheck(tdData, "consignee_correct", "[BL] Consignee/Notify Party as per LC?")
			addManualCheck(tdData, "presented_within_21_days", "[BL] Presented within 21 days?")
			addManualCheck(tdData, "all_originals_presented", "[BL] All originals presented?")
		}
		if len(product.LcComplianceRecord.InsuranceData) > 0 {
			json.Unmarshal(product.LcComplianceRecord.InsuranceData, &insData)
			docData["lc_compliance_ins"] = insData

			addManualCheck(insData, "issued_by_insurance_co", "[INS] Issued by insurance company?")
			addManualCheck(insData, "date_not_later_than_shipment", "[INS] Date not later than shipment?")
			addManualCheck(insData, "coverage_110", "[INS] Coverage at least 110% of CIF/CIP?")
		}
		if len(product.LcComplianceRecord.OriginData) > 0 {
			json.Unmarshal(product.LcComplianceRecord.OriginData, &coData)
			docData["lc_compliance_co"] = coData

			addManualCheck(coData, "issued_by_correct_entity", "[COO] Issued by stated entity?")
			addManualCheck(coData, "consignor_matches", "[COO] Consignor matches beneficiary?")
			addManualCheck(coData, "origin_matches", "[COO] Country of origin matches LC?")
			addManualCheck(coData, "description_not_conflict", "[COO] Goods desc doesn't conflict?")

			// FTA specific checks based on destination region
			dest := product.DestinationCountry
			if dest == "GB" || dest == "UK" || dest == "FR" || dest == "DE" || dest == "IT" || dest == "ES" || dest == "EU" {
				addManualCheck(coData, "fta_eur1_rex", "[COO] EUR.1 or REX declaration present?")
			}
			if dest == "US" || dest == "CA" || dest == "AU" {
				addManualCheck(coData, "fta_form_a", "[COO] GSP Form A present (if applicable)?")
			}
			if dest == "SG" || dest == "MY" || dest == "ID" || dest == "TH" || dest == "VN" {
				addManualCheck(coData, "fta_asean_form_d", "[COO] ASEAN Form D / ATIGA compliant?")
			}
		}
		
		if len(product.LcComplianceRecord.PackingListData) > 0 {
			json.Unmarshal(product.LcComplianceRecord.PackingListData, &plData)
			docData["lc_compliance_pl"] = plData

			addManualCheck(plData, "issued_by_beneficiary", "[PL] Issued by beneficiary?")
			addManualCheck(plData, "marks_numbers_match", "[PL] Marks & numbers match B/L?")
			addManualCheck(plData, "weight_consistent", "[PL] Gross/Net weight consistent?")
			addManualCheck(plData, "packages_match", "[PL] Number of packages matches?")
		}
		
		if len(product.LcComplianceRecord.DraftData) > 0 {
			json.Unmarshal(product.LcComplianceRecord.DraftData, &draftData)
			docData["lc_compliance_draft"] = draftData

			addManualCheck(draftData, "drawn_on_correct_bank", "[Draft] Drawn on correct bank?")
			addManualCheck(draftData, "tenor_correct", "[Draft] Tenor correctly stated?")
			addManualCheck(draftData, "amount_matches_invoice", "[Draft] Amount matches invoice?")
			addManualCheck(draftData, "signed_by_beneficiary", "[Draft] Signed by beneficiary?")
		}

		// Update the checklist again so the manual checks are included
		docData["lc_checklist"] = checklist
	}

	return docData, userMustFill
}

func (g *LcComplianceReportGenerator) Validate(ctx *GenerationContext) []models.ValidationError {
	var errors []models.ValidationError
	return errors
}
