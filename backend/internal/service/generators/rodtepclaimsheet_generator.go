package generators

import (
	"context"
	"fmt"
	"strings"

	"exim-backend/internal/compliance"
	"exim-backend/internal/models"
	"exim-backend/internal/tariff"
	"exim-backend/internal/utils"
)

type RodtepClaimSheetGenerator struct{}

func (g *RodtepClaimSheetGenerator) GenerateData(ctx *GenerationContext) (map[string]interface{}, []string) {
	product := ctx.Product
	firmProfile := ctx.FirmProfile
	docData := ctx.DocData
	todayStr := ctx.TodayStr
	extraData := ctx.ExtraData

	// India-specific RoDTEP computation
	invoiceTotalFC := ctx.Metrics.TotalValue
	if invoiceTotalFC <= 0 {
		invoiceTotalFC = product.TargetPrice * product.EstimatedQty
		if ctx.Shipment != nil && ctx.Shipment.ShipmentQty > 0 {
			invoiceTotalFC = product.TargetPrice * ctx.Shipment.ShipmentQty
		}
	}

	var dealCosts models.DealCosts
	if ctx.DB != nil && product.ID > 0 {
		ctx.DB.Where("product_id = ?", product.ID).First(&dealCosts)
	}

	freightCost := dealCosts.FreightCost
	if dealCosts.ActualFreightCost > 0 {
		freightCost = dealCosts.ActualFreightCost
	}
	insuranceCost := dealCosts.InsuranceCost
	if dealCosts.ActualInsuranceCost > 0 {
		insuranceCost = dealCosts.ActualInsuranceCost
	}

	currencySvc := utils.GetGlobalCurrencyService()
	if dealCosts.Currency != "" && product.TargetCurrency != "" && dealCosts.Currency != product.TargetCurrency {
		if freightCost > 0 {
			freightCost, _, _ = currencySvc.Convert(dealCosts.Currency, product.TargetCurrency, freightCost)
		}
		if insuranceCost > 0 {
			insuranceCost, _, _ = currencySvc.Convert(dealCosts.Currency, product.TargetCurrency, insuranceCost)
		}
	}

	valInput := tariff.CustomsValuationInput{
		Incoterm:      product.Incoterm,
		InvoiceTotal:  invoiceTotalFC,
		FreightCost:   freightCost,
		InsuranceCost: insuranceCost,
		Currency:      product.TargetCurrency,
		Destination:   product.DestinationCountry,
	}
	customsVal := tariff.ResolveCustomsValuation(valInput)
	fobValue := customsVal.AssessedFOB
	fobStr := customsVal.AssessedFOBLabel

	convertedFOB, fxRate, fxLabel := currencySvc.Convert(product.TargetCurrency, "INR", fobValue)

	calcQty := ctx.Metrics.DeclaredQty
	calcUnit := ctx.Metrics.DeclaredUnit
	if calcQty <= 0 {
		calcQty = product.EstimatedQty
		calcUnit = product.EstimatedQtyUnit
		if ctx.Shipment != nil && ctx.Shipment.ShipmentQty > 0 {
			calcQty = ctx.Shipment.ShipmentQty
		}
	}

	var tariffBenefit *tariff.TariffBenefitResult
	if ctx.TariffSvc != nil {
		tariffBenefit = ctx.TariffSvc.CalculateBenefit(
			context.Background(),
			"IN",
			"RODTEP",
			product.HsCode,
			calcQty,
			calcUnit,
			convertedFOB,
			fxRate,
			firmProfile.RodtepRate,
		)
	}

	var rateStr string
	var claimStr string
	var claimINRStr string

	if tariffBenefit != nil {
		rateStr = tariffBenefit.RateLabel
		if tariffBenefit.CapLabel != "" {
			rateStr = fmt.Sprintf("%s (%s)", tariffBenefit.RateLabel, tariffBenefit.CapLabel)
		}
		claimStr = fmt.Sprintf("%.2f %s", tariffBenefit.BenefitFC, product.TargetCurrency)
		claimINRStr = fmt.Sprintf("₹ %.2f INR", tariffBenefit.BenefitLocal)
		docData["rodtep_status_note"] = tariffBenefit.StatusNote
	} else {
		rateStr = firmProfile.RodtepRate
		if rateStr == "" {
			rateStr = "0.00%"
		}
		var rateFloat float64
		fmt.Sscanf(strings.TrimSuffix(rateStr, "%"), "%f", &rateFloat)
		claimableAmt := (fobValue * rateFloat) / 100.0
		claimStr = fmt.Sprintf("%.2f %s", claimableAmt, product.TargetCurrency)
		claimINRStr = fmt.Sprintf("₹ %.2f INR", (convertedFOB*rateFloat)/100.0)
	}

	docData["doc_title"] = "RODTEP BENEFIT CLAIM & COMPUTATION SHEET"
	docData["doc_subtitle"] = "Statement of Export & Rebate Ledger Declaration • Chapter 4 of Foreign Trade Policy (FTP 2023)"
	docData["statutory_authority"] = "Customs Notification No. 76/2021-Customs (N.T.) • DGFT Public Notice No. 19/2021-2026"
	docData["scheme_name"] = "Remission of Duties and Taxes on Exported Products (RoDTEP)"
	docData["icegate_info_code"] = "RODEPY"
	docData["icegate_statement_code"] = "RD001"
	docData["icegate_info_type"] = "DTY / RDT"

	docData["date"] = todayStr
	docData["gstin"] = firmProfile.GSTIN
	docData["iec_code"] = firmProfile.IECCode
	docData["ad_code"] = firmProfile.ADCode
	docData["exporter_name"] = firmProfile.CompanyName
	docData["seller_name"] = firmProfile.CompanyName
	docData["exporter_address"] = firmProfile.CompanyAddress
	docData["seller_address"] = firmProfile.CompanyAddress
	docData["firm_phone"] = firmProfile.Phone
	docData["firm_email"] = firmProfile.Email
	docData["firm_logo_path"] = firmProfile.CompanyLogoPath
	docData["firm_signature_path"] = firmProfile.SignaturePath
	docData["firm_stamp_path"] = firmProfile.CompanyStampPath

	pan := firmProfile.TaxId2
	if pan == "" {
		pan = firmProfile.TaxId1
	}
	if (pan == "" || pan == "—") && len(firmProfile.GSTIN) == 15 {
		pan = firmProfile.GSTIN[2:12]
	}
	docData["exporter_pan"] = pan

	docData["bank_name"] = firmProfile.BankName
	docData["bank_account_no"] = firmProfile.BankAccountNo
	docData["bank_branch"] = firmProfile.BankBranch
	docData["bank_swift"] = firmProfile.BankSWIFT

	dest := ResolveDestinationContext(ctx)
	pol := dest.PortOfLoading
	if pol == "" {
		pol = "INNSA1 (Nhava Sheva)"
	}
	docData["port_of_loading"] = pol
	docData["port_of_discharge"] = dest.PortOfDischarge
	docData["port_of_destination"] = dest.PortOfDischarge
	docData["destination_country"] = dest.CountryCode
	docData["country_of_destination"] = dest.CountryName
	docData["final_destination"] = dest.FinalDestination

	docData["product_name"] = product.ProductName
	docData["product_description"] = product.Specifications
	docData["hs_code"] = product.HsCode
	docData["quantity"] = calcQty
	docData["quantity_unit"] = calcUnit
	docData["quantity_str"] = fmt.Sprintf("%.3f %s", calcQty, calcUnit)
	docData["net_weight"] = fmt.Sprintf("%.3f %s", calcQty, calcUnit)
	docData["target_price"] = fmt.Sprintf("%.2f %s / %s", product.TargetPrice, product.TargetCurrency, calcUnit)
	docData["currency"] = product.TargetCurrency

	docData["incoterm"] = customsVal.Incoterm
	docData["invoice_value"] = customsVal.InvoiceLabel
	docData["has_deductions"] = customsVal.HasDeductions
	docData["freight_deducted"] = customsVal.FreightLabel
	docData["insurance_deducted"] = customsVal.InsuranceLabel
	docData["customs_valuation_note"] = customsVal.GuidanceNote
	docData["fob_value"] = fobStr
	docData["fob_value_inr"] = fmt.Sprintf("₹ %.2f INR", convertedFOB)
	docData["fx_rate_label"] = fxLabel
	docData["fx_rate"] = fxRate
	docData["rodtep_rate"] = rateStr
	docData["claimable_amount"] = claimStr
	docData["claimable_amount_inr"] = claimINRStr

	if firmProfile.BankSWIFT != "" {
		docData["ifsc_code"] = firmProfile.BankSWIFT
	} else if firmProfile.ADCode != "" {
		docData["ifsc_code"] = firmProfile.ADCode
	}

	if ctx.Shipment != nil && ctx.Shipment.BlNumber != "" {
		docData["bl_awb_number"] = ctx.Shipment.BlNumber
	} else if product.BlAwbNumber != "" {
		docData["bl_awb_number"] = product.BlAwbNumber
	}

	docData["shipping_bill_number"] = extraData["shipping_bill_number"]
	docData["shipping_bill_date"] = extraData["shipping_bill_date"]
	docData["let_export_order_date"] = extraData["let_export_order_date"]
	userMustFill := []string{"shipping_bill_number", "shipping_bill_date", "let_export_order_date"}

	return docData, userMustFill
}

func (g *RodtepClaimSheetGenerator) Validate(ctx *GenerationContext) []models.ValidationError {
	var errors []models.ValidationError

	firmCountry := strings.ToUpper(strings.TrimSpace(ctx.FirmProfile.FirmCountry))
	manufacturingOrigin := strings.ToUpper(strings.TrimSpace(ctx.Product.OriginCountry))
	if manufacturingOrigin == "" {
		manufacturingOrigin = firmCountry
	}
	activePort := ctx.Product.LoadingPort
	if ctx.Shipment != nil && strings.TrimSpace(ctx.Shipment.PortOfLoading) != "" {
		activePort = ctx.Shipment.PortOfLoading
	}
	dispatchCountry := compliance.ResolveEffectiveDispatchCountry(ctx.Product.DispatchCountry, activePort, manufacturingOrigin, firmCountry)

	if dispatchCountry != "IN" || manufacturingOrigin != "IN" {
		errors = append(errors, models.ValidationError{
			FieldName: "dispatch_country",
			Message:   "RoDTEP Claim Sheet strictly requires both Indian customs dispatch and Indian manufacturing origin.",
		})
	}

	return errors
}
