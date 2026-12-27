package generators

import (
	"exim-backend/internal/doccatalog"
	"exim-backend/internal/models"
	"exim-backend/internal/utils"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type ProformaInvoiceGenerator struct{}

func (g *ProformaInvoiceGenerator) GenerateData(ctx *GenerationContext) (map[string]interface{}, []string) {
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

	fPrice, fQty := product.TargetPrice, product.EstimatedQty

	totalVal := fPrice * fQty
	totalValStr := "To be confirmed"
	if fPrice > 0 && fQty > 0 {
		totalValStr = fmt.Sprintf("%.2f", totalVal)
		docData["total_amount_words"] = utils.FloatToWords(totalVal, product.TargetCurrency)
	}

	docData["date"] = todayStr
	if val := extraData["validity"]; val != "" {
		docData["validity"] = val
	} else if product.ValidityPeriod != "" {
		docData["validity"] = product.ValidityPeriod
	} else if product.RfqDuration != "" {
		docData["validity"] = product.RfqDuration
	}
	validDays := 30
	if valStr, ok := docData["validity"].(string); ok {
		fmt.Sscanf(valStr, "%d", &validDays)
	}
	if validDays == 0 {
		validDays = 30
	}
	docData["valid_until_date"] = time.Now().AddDate(0, 0, validDays).Format("02 January 2006")

	unitHeader := "UNIT PRICE"
	unitUpper := strings.ToUpper(product.EstimatedQtyUnit)
	if unitUpper == "LITERS" || unitUpper == "BARRELS" {
		unitHeader = "RATE PER " + unitUpper
	} else if unitUpper == "MT" || unitUpper == "KG" {
		unitHeader = "RATE PER " + unitUpper
	}
	docData["unit_header"] = unitHeader

	docData["unit_price"] = fmt.Sprintf("%v %s", product.TargetPrice, product.TargetCurrency)
	docData["total_value"] = totalValStr
	docData["incoterm"] = product.Incoterm
	docData["payment_method"] = product.PaymentMethod
	isSplitTT := (product.PaymentMethod == "TT Advance" || product.PaymentMethod == "Split TT") && product.PaymentDepositPercent > 0 && product.PaymentDepositPercent < 100
	docData["is_split_tt"] = isSplitTT
	if isSplitTT {
		depositPct := product.PaymentDepositPercent
		balancePct := 100.0 - depositPct
		depositAmount := totalVal * (depositPct / 100.0)
		balanceAmount := totalVal * (balancePct / 100.0)
		docData["deposit_percent"] = fmt.Sprintf("%.0f%%", depositPct)
		docData["balance_percent"] = fmt.Sprintf("%.0f%%", balancePct)
		docData["deposit_amount"] = fmt.Sprintf("%.2f", depositAmount)
		docData["deposit_amount_formatted"] = fmt.Sprintf("%.2f %s", depositAmount, product.TargetCurrency)
		docData["balance_amount"] = fmt.Sprintf("%.2f", balanceAmount)
		docData["balance_amount_formatted"] = fmt.Sprintf("%.2f %s", balanceAmount, product.TargetCurrency)
		docData["payment_terms_detail"] = fmt.Sprintf("%.0f%% Advance Deposit (%.2f %s) via SWIFT MT103; %.0f%% Balance (%.2f %s) payable against copy of Bill of Lading prior to original B/L release.",
			depositPct, depositAmount, product.TargetCurrency, balancePct, balanceAmount, product.TargetCurrency)
	}
	docData["estimated_shipment_date"] = time.Now().AddDate(0, 0, 30).Format("02 January 2006")

	excludePkg := extraData["exclude_packaging_details"] == "true"

	if !excludePkg {
		// Priority: Use values from the form (extraData) that the user just typed,
		// falling back to DB values only if the form didn't send them.
		// This avoids race conditions between DB sync and document generation.
		if v := extraData["gross_weight_kg"]; v != "" {
			parsed, _ := strconv.ParseFloat(v, 64)
			docData["gross_weight"] = parsed
		} else {
			docData["gross_weight"] = product.GrossWeight
		}
		if v := extraData["net_weight_kg"]; v != "" {
			parsed, _ := strconv.ParseFloat(v, 64)
			docData["net_weight"] = parsed
		} else {
			docData["net_weight"] = product.NetWeight
		}
		if v := extraData["number_of_packages"]; v != "" {
			parsed, _ := strconv.Atoi(v)
			docData["number_of_packages"] = parsed
		} else {
			docData["number_of_packages"] = product.TotalPackages
		}
		if v := extraData["package_type"]; v != "" {
			docData["packaging_type"] = v
		} else if product.PackageType != "" {
			docData["packaging_type"] = product.PackageType
		} else {
			docData["packaging_type"] = product.PackagingType
		}
		if v := extraData["cbm"]; v != "" {
			parsed, _ := strconv.ParseFloat(v, 64)
			docData["cbm"] = parsed
		} else {
			docData["cbm"] = product.Cbm
		}
		if v := extraData["shipping_marks"]; v != "" {
			docData["marks_and_numbers"] = v
		} else {
			docData["marks_and_numbers"] = product.ShippingMarks
		}
		if product.WeightUnit != "" {
			docData["weight_unit"] = product.WeightUnit
		} else if product.EstimatedQtyUnit != "" {
			docData["weight_unit"] = product.EstimatedQtyUnit
		} else {
			docData["weight_unit"] = "KG"
		}
		docData["container_type"] = product.ContainerType
	} else {
		// User explicitly closed the packaging accordion — zero everything out
		docData["gross_weight"] = 0.0
		docData["net_weight"] = 0.0
		docData["weight_unit"] = ""
		docData["cbm"] = 0.0
		docData["number_of_packages"] = 0
		docData["packaging_type"] = ""
		docData["marks_and_numbers"] = ""
		docData["container_type"] = ""
	}

	modeOfTransport := ""
	inco := strings.ToUpper(product.Incoterm)
	if strings.HasPrefix(inco, "FOB") || strings.HasPrefix(inco, "CFR") || strings.HasPrefix(inco, "CIF") || strings.HasPrefix(inco, "FAS") || strings.HasPrefix(inco, "EXW") {
		modeOfTransport = "Sea Freight"
	} else if strings.Contains(inco, "AIR") {
		modeOfTransport = "Air Freight"
	}
	docData["mode_of_transport"] = modeOfTransport

	pm := strings.ToUpper(product.PaymentMethod)
	payChan := doccatalog.ClassifyPaymentMethod(product.PaymentMethod)

	if payChan.IsLC {
		docData["bank_section_label"] = "BENEFICIARY BANK DETAILS"
		docData["show_full_bank_block"] = false
	} else if payChan.IsDP || payChan.IsDA || strings.Contains(pm, "DOCUMENT") {
		docData["bank_section_label"] = "COLLECTING BANK DETAILS"
		docData["show_full_bank_block"] = false
	} else if payChan.IsTT {
		docData["bank_section_label"] = "PAYMENT INSTRUCTIONS (Wire Transfer)"
		docData["show_full_bank_block"] = true
	} else if strings.Contains(pm, "MIXED") {
		docData["bank_section_label"] = "PAYMENT INSTRUCTIONS"
		docData["show_full_bank_block"] = true
	} else {
		docData["bank_section_label"] = "PAYMENT & BANKING DETAILS"
		docData["show_full_bank_block"] = true
	}

	// Fix 7 - Payment Schedule
	schedule := []map[string]string{}

	if payChan.IsTT {
		schedule = append(schedule, map[string]string{"stage": "Advance payment before production", "amount": "30% of total invoice value"})
		schedule = append(schedule, map[string]string{"stage": "Balance payment before shipment", "amount": "70% of total invoice value"})
	} else if payChan.IsLC {
		schedule = append(schedule, map[string]string{"stage": "Letter of Credit to be opened in favour of seller within 7 days", "amount": "100% of total invoice value"})
	} else if payChan.IsDP {
		schedule = append(schedule, map[string]string{"stage": "Payment upon presentation of documents at buyer's bank", "amount": "100% of total invoice value"})
	} else {
		schedule = append(schedule, map[string]string{"stage": "As per agreed payment terms", "amount": "100% of total invoice value"})
	}
	docData["payment_schedule"] = schedule

	if docData["buyer_contact_name"] == "" {
		userMustFill = append(userMustFill, "buyer_contact_name")
	}
	if docData["buyer_phone"] == "" {
		userMustFill = append(userMustFill, "buyer_phone")
	}
	if docData["buyer_email"] == "" {
		userMustFill = append(userMustFill, "buyer_email")
	}
	if docData["buyer_tax_id"] == "" {
		userMustFill = append(userMustFill, "buyer_tax_id")
	}

	return docData, userMustFill
}
func (g *ProformaInvoiceGenerator) Validate(ctx *GenerationContext) []models.ValidationError {
	errors := ValidateCommon(ctx.Product, ctx.Lead, ctx.FirmProfile)

	addErr := func(field, curr, fixLoc, msg string) {
		errors = append(errors, models.ValidationError{
			FieldName:    field,
			CurrentValue: curr,
			FixLocation:  fixLoc,
			Message:      msg,
		})
	}

	if ctx.Product.TargetPrice <= 0 {
		addErr("Target Price", fmt.Sprintf("%.2f", ctx.Product.TargetPrice), "Deal → Target Price", "Must be greater than 0")
	}
	if ctx.Product.EstimatedQty <= 0 {
		addErr("Quantity", fmt.Sprintf("%.2f", ctx.Product.EstimatedQty), "Deal → Quantity", "Must be greater than 0")
	}
	if ctx.Product.Incoterm == "" {
		addErr("Incoterm", "", "Deal → Incoterm", "Cannot be empty")
	}
	if ctx.Product.LoadingPort == "" {
		addErr("Port of Loading", "", "Deal → Port of Loading", "Cannot be empty")
	}
	if ctx.Product.DestinationPort == "" {
		addErr("Port of Destination", "", "Deal → Port of Destination", "Cannot be empty")
	}
	if ctx.Product.TargetCurrency == "" {
		addErr("Currency", "", "Deal → Currency", "Cannot be empty")
	}
	if ctx.FirmProfile.BankSWIFT == "" {
		addErr("Bank SWIFT", "", "Firm Profile → SWIFT Code", "Cannot be empty")
	}
	if ctx.Lead.ContactName == "" {
		addErr("Contact Name", "", "Lead → Contact Name", "Cannot be empty")
	}
	return errors
}
