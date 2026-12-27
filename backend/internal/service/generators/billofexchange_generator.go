package generators

import (
	"exim-backend/internal/models"
	"exim-backend/internal/utils"
	"fmt"
)

type BillOfExchangeGenerator struct{}

func (g *BillOfExchangeGenerator) GenerateData(ctx *GenerationContext) (map[string]interface{}, []string) {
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

	totalVal := ctx.Metrics.TotalValue
	currency := ctx.Metrics.Currency
	if currency == "" {
		currency = product.TargetCurrency
	}

	dest := ResolveDestinationContext(ctx)
	docData["buyer_country"] = dest.CountryCode
	docData["destination_country"] = dest.CountryCode
	docData["country_of_destination"] = dest.CountryName
	docData["port_of_discharge"] = dest.PortOfDischarge
	docData["port_of_destination"] = dest.PortOfDischarge
	docData["date"] = todayStr
	docData["city"] = firmProfile.BankBranch // fallback
	docData["currency"] = currency
	docData["amount_figures"] = fmt.Sprintf("%.2f %s", totalVal, currency)
	docData["amount"] = fmt.Sprintf("%.2f", totalVal)
	docData["total_value"] = fmt.Sprintf("%.2f", totalVal)
	docData["total_value_amount"] = fmt.Sprintf("%.2f", totalVal)
	docData["amount_words"] = utils.FloatToWords(totalVal, currency)
	docData["total_amount_words"] = utils.FloatToWords(totalVal, currency)
	if ctx.Metrics.BlNumber != "" {
		docData["bl_number"] = ctx.Metrics.BlNumber
		docData["bill_of_lading_no"] = ctx.Metrics.BlNumber
		docData["bl_reference"] = ctx.Metrics.BlNumber
	}

	tenorVal := "At Sight"
	if product.PaymentTenor != "" {
		tenorVal = product.PaymentTenor
	}
	docData["tenor"] = tenorVal

	payableBank := firmProfile.BankName + ", " + firmProfile.BankBranch
	if ctx.Shipment != nil && ctx.Shipment.BankName != "" {
		payableBank = ctx.Shipment.BankName
	} else if product.BankName != "" {
		payableBank = product.BankName
		if product.CollectingBankBranch != "" {
			payableBank += ", " + product.CollectingBankBranch
		}
		if product.BankSwift != "" {
			payableBank += fmt.Sprintf(" (SWIFT: %s)", product.BankSwift)
		}
	}
	docData["payable_at_bank"] = payableBank
	docData["firm_bank_name"] = firmProfile.BankName + ", " + firmProfile.BankBranch
	docData["drawer_name"] = firmProfile.CompanyName
	docData["lc_reference"] = "—"
	docData["seller_signature"] = firmProfile.SignaturePath
	userMustFill = []string{"tenor"}

	return docData, userMustFill
}

func (g *BillOfExchangeGenerator) Validate(ctx *GenerationContext) []models.ValidationError {
	errors := ValidateCommon(ctx.Product, ctx.Lead, ctx.FirmProfile)

	addErr := func(field, curr, fixLoc, msg string) {
		errors = append(errors, models.ValidationError{
			FieldName:    field,
			CurrentValue: curr,
			FixLocation:  fixLoc,
			Message:      msg,
		})
	}

	if ctx.FirmProfile.BankName == "" || ctx.FirmProfile.BankBranch == "" {
		addErr("Bank Name / Branch", "", "Firm Profile → Bank Details", "Cannot be empty")
	}

	tenor := ctx.ExtraData["tenor"]
	if tenor == "" && ctx.Product.PaymentTenor != "" {
		tenor = ctx.Product.PaymentTenor
	}

	if tenor == "" {
		addErr("Tenor", "", "Form Input", "Cannot be empty")
	}

	return errors
}
