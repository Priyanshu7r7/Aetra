package generators

import (
	"exim-backend/internal/models"
	"strings"
	"time"
)

type QuotationGenerator struct{}

func (g *QuotationGenerator) GenerateData(ctx *GenerationContext) (map[string]interface{}, []string) {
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
	if val := extraData["validity"]; val != "" {
		docData["validity"] = val
	} else if product.ValidityPeriod != "" {
		docData["validity"] = product.ValidityPeriod
	} else if product.RfqDuration != "" {
		docData["validity"] = product.RfqDuration
	}
	// Quotation-specific traits
	unitHeader := "UNIT PRICE"
	unitUpper := strings.ToUpper(product.EstimatedQtyUnit)
	if unitUpper == "LITERS" || unitUpper == "BARRELS" {
		unitHeader = "RATE PER " + unitUpper
	} else if unitUpper == "MT" || unitUpper == "KG" {
		unitHeader = "RATE PER " + unitUpper
	}
	docData["unit_header"] = unitHeader
	docData["vessel_etd"] = time.Now().AddDate(0, 0, 30).Format("02 January 2006") // Default Delivery Time
	if docData["notes"] == nil {
		docData["notes"] = ""
	}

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

func (g *QuotationGenerator) Validate(ctx *GenerationContext) []models.ValidationError {
	var errors []models.ValidationError
	return errors
}
