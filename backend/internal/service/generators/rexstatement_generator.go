package generators

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"time"

	"exim-backend/internal/models"
)

// RexStatementGenerator generates an EU Registered Exporter (REX) Statement on Origin
// strictly matching Commission Implementing Regulation (EU) 2015/2447, Annex 22-07.
type RexStatementGenerator struct{}

var rexDigitsRegex = regexp.MustCompile(`[^0-9]`)

func (g *RexStatementGenerator) Validate(ctx *GenerationContext) []models.ValidationError {
	return nil
}

func (g *RexStatementGenerator) GenerateData(ctx *GenerationContext) (map[string]interface{}, []string) {
	docData := ctx.DocData
	if docData == nil {
		docData = make(map[string]interface{})
	}
	product := ctx.Product
	firm := ctx.FirmProfile
	extra := ctx.ExtraData

	today := ctx.TodayStr
	if today == "" {
		today = time.Now().Format("02 January 2006")
	}
	docData["date"] = today
	docData["today_str"] = today
	docData["doc_type_display"] = "EU REGISTERED EXPORTER (REX) STATEMENT ON ORIGIN"
	docData["doc_title"] = "STATEMENT ON ORIGIN (EU REX SYSTEM)"
	docData["doc_subtitle"] = "Commission Implementing Regulation (EU) 2015/2447 — Annex 22-07"
	docData["statute"] = "Union Customs Code Implementing Act (EU Reg 2015/2447, Art. 92 / Annex 22-07)"

	applyCommonFirmSignatoryMeta(ctx, docData)

	originName := strFromData(docData, "origin_country")
	if originName == "" {
		originName = GetCountryName(product.OriginCountry)
	}
	if originName == "" {
		originName = product.OriginCountry
	}
	if originName == "" {
		originName = GetCountryName(firm.FirmCountry)
	}
	if originName == "" {
		originName = firm.FirmCountry
	}
	docData["origin_country"] = originName

	sellerName := strFromData(docData, "seller_name")
	if sellerName == "" {
		sellerName = firm.CompanyName
	}

	rexNum := extra["rex_number"]
	if rexNum == "" {
		rexNum = strFromData(docData, "rex_number")
	}
	if rexNum == "" && strings.Contains(strings.ToUpper(firm.GenericTaxId), "REX") {
		rexNum = firm.GenericTaxId
	}
	if rexNum == "" && strings.Contains(strings.ToUpper(firm.EoriNumber), "REX") {
		rexNum = firm.EoriNumber
	}

	cleanHS := rexDigitsRegex.ReplaceAllString(product.HsCode, "")
	criterion := extra["origin_criterion"]
	if criterion == "" {
		criterion = strFromData(docData, "origin_criterion")
	}
	criterionDetail := ""
	if criterion == "" {
		if len(cleanHS) >= 2 && cleanHS[:2] <= "24" {
			criterion = `"P"`
			criterionDetail = "P — Wholly obtained agricultural / natural product"
		} else if len(cleanHS) >= 4 {
			criterion = fmt.Sprintf(`"W" %s`, cleanHS[:4])
			criterionDetail = fmt.Sprintf(`W %s — Sufficiently worked or processed (4-digit HS heading)`, cleanHS[:4])
		} else {
			criterion = `"P"`
			criterionDetail = "P — Wholly obtained product"
		}
	} else {
		criterionDetail = criterion
	}
	docData["origin_criterion"] = criterion
	docData["origin_criterion_detail"] = criterionDetail

	if rexNum != "" {
		docData["rex_number"] = rexNum
	}

	docData["statement_text"] = FormatRexAnnexStatement(sellerName, rexNum, originName, criterion)
	docData["origin_scheme"] = "European Union GSP / Bilateral FTA Preferential Origin"
	docData["validity_note"] = "Valid for 12 months from the date of issue pursuant to Article 103 of Commission Implementing Regulation (EU) 2015/2447."
	docData["signature_rule_note"] = "Pursuant to Article 92(3) of Commission Implementing Regulation (EU) 2015/2447, a handwritten signature by the exporter is legally waived where the REX number uniquely identifies the exporter."
	docData["threshold_note"] = "REX Number mandatory for consignments > EUR 6,000; consignments <= EUR 6,000 may declare without REX registration."
	docData["quantity"] = ctx.QtyWithUnit
	if strFromData(docData, "po_reference") == "" {
		if extra["po_number"] != "" {
			docData["po_reference"] = extra["po_number"]
		} else if ctx.Shipment != nil && ctx.Shipment.PurchaseOrderRef != "" {
			docData["po_reference"] = ctx.Shipment.PurchaseOrderRef
		} else {
			docData["po_reference"] = fmt.Sprintf("ORD-%04d", product.ID)
		}
	}
	if strFromData(docData, "place_of_issue") == "" {
		if pol := strFromData(docData, "port_of_loading"); pol != "" {
			docData["place_of_issue"] = titleCaseIfLower(pol)
		} else {
			docData["place_of_issue"] = originName
		}
	}

	declaredVal := strings.TrimSpace(ctx.Metrics.TotalValueStr)
	if declaredVal == "" {
		curr := strFromData(docData, "currency")
		rawVal := strFromData(docData, "total_value")
		if rawVal != "" {
			if curr != "" && !strings.HasPrefix(strings.ToUpper(rawVal), strings.ToUpper(curr)) {
				declaredVal = curr + " " + rawVal
			} else {
				declaredVal = rawVal
			}
		} else {
			declaredVal = "—"
		}
	}
	docData["declared_value_display"] = declaredVal

	if curInv := strFromData(docData, "commercial_invoice_ref"); curInv == "" || curInv == ctx.DocNumber {
		if extra["invoice_number"] != "" {
			docData["commercial_invoice_ref"] = extra["invoice_number"]
		} else if invRef := strFromData(docData, "invoice_reference"); invRef != "" && invRef != ctx.DocNumber {
			docData["commercial_invoice_ref"] = invRef
		} else {
			docData["commercial_invoice_ref"] = "—"
		}
	}

	hash := sha256.Sum256([]byte(fmt.Sprintf("REX|%s|%d|%s", ctx.DocNumber, product.ID, today)))
	docData["verification_hash"] = strings.ToUpper(hex.EncodeToString(hash[:6]))

	var missing []string
	if strings.TrimSpace(rexNum) == "" {
		missing = append(missing, "rex_number")
	}
	return docData, missing
}

// FormatRexAnnexStatement formats the verbatim EU Reg (EU) 2015/2447 Annex 22-07 English statement on origin.
func FormatRexAnnexStatement(sellerName, rexNum, originCountry, criterion string) string {
	displaySeller := strings.TrimSpace(sellerName)
	if displaySeller == "" {
		displaySeller = "Exporter"
	}
	displayRex := strings.TrimSpace(rexNum)
	if displayRex == "" {
		displayRex = "[REX Registration No. — Mandatory > EUR 6,000]"
	}
	displayOrigin := strings.TrimSpace(originCountry)
	if displayOrigin == "" {
		displayOrigin = "Origin Country"
	}
	displayCrit := strings.TrimSpace(criterion)
	if displayCrit == "" {
		displayCrit = `"P"`
	}
	return fmt.Sprintf(
		"The exporter %s (Number of Registered Exporter: %s (2)(3)(4)) of the products covered by this document declares that, except where otherwise clearly indicated, these products are of %s preferential origin (5) according to rules of origin of the Generalised System of Preferences of the European Union and that the origin criterion met is %s (6).",
		displaySeller, displayRex, displayOrigin, displayCrit,
	)
}
