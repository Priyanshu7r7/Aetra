package generators

import (
	"exim-backend/internal/models"
	"fmt"
)

type BankCoverLetterGenerator struct{}

func (g *BankCoverLetterGenerator) GenerateData(ctx *GenerationContext) (map[string]interface{}, []string) {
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
	docData["bank_name"] = "THE MANAGER / TRADE FINANCE DEPARTMENT\n" + firmProfile.BankName
	docData["bank_address"] = firmProfile.BankBranch

	pm := product.PaymentMethod
	if pm == "DP" || pm == "DA" {
		docData["instruction_type"] = "DOCUMENTARY COLLECTION (ICC URC 522)"
		docData["lc_number"] = "N/A (Documentary Collection under ICC URC 522)"
		if pm == "DP" {
			docData["collection_instruction"] = "Deliver documents to Drawee/Buyer ONLY against 100% full payment at sight."
		} else {
			tenorStr := product.PaymentTenor
			if tenorStr == "" { tenorStr = "Agreed Usance Period" }
			docData["collection_instruction"] = fmt.Sprintf("Deliver documents to Drawee/Buyer ONLY against acceptance of attached draft payable at %s.", tenorStr)
		}
		if ctx.Shipment != nil && ctx.Shipment.BankName != "" {
			docData["collecting_bank"] = ctx.Shipment.BankName
		} else if product.BankName != "" {
			docData["collecting_bank"] = product.BankName
			if product.BankSwift != "" {
				docData["collecting_bank"] = fmt.Sprintf("%s (SWIFT: %s)", product.BankName, product.BankSwift)
			}
		}
	} else if pm == "TT Advance" {
		docData["lc_number"] = "N/A (Telegraphic Transfer Advance)"
		docData["collection_instruction"] = "Payment received via Wire Transfer. For record purposes only."
	} else {
		docData["lc_number"] = "TBA"
		docData["instruction_type"] = "DOCUMENTARY CREDIT PRESENTATION (UCP 600)"
	}

	dest := ResolveDestinationContext(ctx)
	portLoading := dest.PortOfLoading
	portDischarge := dest.PortOfDischarge
	docData["port_of_loading"] = portLoading
	docData["port_of_discharge"] = portDischarge
	docData["port_of_destination"] = portDischarge
	docData["destination_country"] = dest.CountryCode
	docData["country_of_destination"] = dest.CountryName
	docData["final_destination"] = dest.FinalDestination

	blNo := "TBA"
	if ctx.Metrics.BlNumber != "" {
		blNo = ctx.Metrics.BlNumber
	} else if b, ok := docData["bl_number"].(string); ok && b != "" {
		blNo = b
	}

	invoiceNo := "CI-" + ctx.DocNumber[2:]
	if inv, ok := docData["invoice_reference"].(string); ok && inv != "" {
		invoiceNo = inv
	}

	docData["amount"] = fmt.Sprintf("%.2f", ctx.Metrics.TotalValue)
	docData["amount_figures"] = fmt.Sprintf("%s %.2f", ctx.Metrics.Currency, ctx.Metrics.TotalValue)
	docData["total_value"] = fmt.Sprintf("%.2f", ctx.Metrics.TotalValue)

	shipSummary := map[string]interface{}{
		"product":        product.ProductName,
		"quantity":       ctx.Metrics.QuantityWithUnit,
		"value":          fmt.Sprintf("%.2f %s", ctx.Metrics.TotalValue, ctx.Metrics.Currency),
		"invoice_no":     invoiceNo,
		"bl_no":          blNo,
		"port_loading":   portLoading,
		"port_discharge": portDischarge,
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

	return docData, userMustFill
}

func (g *BankCoverLetterGenerator) Validate(ctx *GenerationContext) []models.ValidationError {
	errors := ValidateCommon(ctx.Product, ctx.Lead, ctx.FirmProfile)

	addErr := func(field, curr, fixLoc, msg string) {
		errors = append(errors, models.ValidationError{
			FieldName:    field,
			CurrentValue: curr,
			FixLocation:  fixLoc,
			Message:      msg,
		})
	}

	requiredFields := []string{"bank_name", "bank_address"}
	// lc_number is strictly required ONLY for Letter of Credit
	if ctx.Product.PaymentMethod == "Letter of Credit" {
		requiredFields = append(requiredFields, "lc_number")
	}

	for _, key := range requiredFields {
		val := ctx.ExtraData[key]
		if key == "bank_name" && val == "" {
			val = ctx.FirmProfile.BankName
		}
		if key == "bank_address" && val == "" {
			val = ctx.FirmProfile.BankBranch
		}
		if val == "" {
			addErr(key, "", "Form Input", "Cannot be empty")
		}
	}

	return errors
}
