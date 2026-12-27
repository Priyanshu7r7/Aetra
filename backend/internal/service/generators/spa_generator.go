package generators

import (
	"exim-backend/internal/doccatalog"
	"exim-backend/internal/models"
	"fmt"
	"strings"
	"time"
)

type SPAGenerator struct{}

func (g *SPAGenerator) GenerateData(ctx *GenerationContext) (map[string]interface{}, []string) {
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

	ctx.DocType = "SalesContract" // normalize
	docData["doc_type"] = ctx.DocType

	// 1. Calculations
	fPrice, fQty := product.TargetPrice, product.EstimatedQty
	totalVal := fPrice * fQty
	totalValStr := fmt.Sprintf("%.2f %s", totalVal, product.TargetCurrency)

	// 2. Dates
	docData["date"] = todayStr
	docData["contract_date"] = todayStr
	docData["latest_shipment_date"] = time.Now().AddDate(0, 0, 90).Format("02 January 2006")

	// 3. Parties (Preamble Aliases)
	docData["seller_full_name"] = docData["seller_name"]
	docData["buyer_full_name"] = docData["buyer_name"]
	taxLabels := GetTaxLabelsByCountry(firmProfile.FirmCountry)
	if len(taxLabels) > 0 {
		docData["seller_tax_id_label"] = taxLabels[0]
	} else {
		docData["seller_tax_id_label"] = "Tax ID"
	}
	sellerTaxVal := ""
	for _, candidate := range []string{
		firmProfile.TaxId1,
		firmProfile.IECCode,
		firmProfile.EinNumber,
		firmProfile.EoriNumber,
		firmProfile.TrnNumber,
		firmProfile.AbnNumber,
		firmProfile.VatNumber,
		firmProfile.GenericTaxId,
	} {
		if v := strings.TrimSpace(candidate); v != "" {
			sellerTaxVal = v
			break
		}
	}
	if sellerTaxVal == "" {
		if existing, ok := docData["seller_tax_id"].(string); ok {
			sellerTaxVal = strings.TrimSpace(existing)
		}
	}
	if sellerTaxVal != "" {
		docData["seller_tax_id_value"] = sellerTaxVal
	}
	docData["seller_registration"] = firmProfile.TaxId2

	// 4. Article 1: Goods & Contract Value
	docData["product_description"] = product.ProductName
	docData["product_specifications"] = product.Specifications
	docData["quantity"] = qtyWithUnit
	if product.PackagingType != "" {
		docData["packaging"] = product.PackagingType
	} else {
		docData["packaging"] = product.PackageType
	}
	docData["total_contract_value"] = totalValStr

	unitHeader := "UNIT PRICE"
	unitUpper := strings.ToUpper(product.EstimatedQtyUnit)
	if unitUpper == "LITERS" || unitUpper == "BARRELS" {
		unitHeader = "RATE PER " + unitUpper
	} else if unitUpper == "MT" || unitUpper == "KG" {
		unitHeader = "RATE PER " + unitUpper
	}
	docData["unit_header"] = unitHeader

	// 5. Article 2: Payment Clause
	payChan := doccatalog.ClassifyPaymentMethod(product.PaymentMethod)
	paymentClause := "Payment shall be made as per the agreed terms between the Buyer and the Seller."
	if payChan.IsTT {
		paymentClause = "The Buyer shall pay 30% of the total contract value as an advance payment within 7 days of signing this Contract, and the remaining 70% balance shall be paid prior to shipment against presentation of the pre-shipment inspection certificate."
	} else if payChan.IsLC {
		paymentClause = "The Buyer shall cause an irrevocable Documentary Letter of Credit to be issued in favour of the Seller within 14 days of signing this Contract. The LC shall be issued by a first-class bank acceptable to the Seller, shall be valid for at least 45 days after the latest shipment date, and shall be issued on terms and conditions consistent with this Contract."
	} else if payChan.IsDP {
		paymentClause = "Payment shall be made by the Buyer on a Documents Against Payment (D/P) basis. The Seller shall present documents through the banking channel. Documents will be released to the Buyer against payment at sight."
	} else if payChan.IsDA {
		paymentClause = "Payment shall be made by the Buyer on a Documents Against Acceptance (D/A) basis. The Buyer shall accept the draft presented by the Seller and make payment on the due date as specified in the draft."
	}
	docData["payment_clause"] = paymentClause
	docData["payment_method"] = product.PaymentMethod

	// 6. Fixed Clauses
	docData["governing_law"] = "English Law and the United Nations Convention on Contracts for the International Sale of Goods (CISG)"
	docData["arbitration_city"] = "London, UK"
	docData["arbitration_institution"] = "International Chamber of Commerce (ICC)"

	docData["force_majeure_clause"] = "Neither party shall be liable for any failure or delay in performing its obligations under this Contract where such failure or delay results from any cause beyond the reasonable control of that party including but not limited to acts of God, war, terrorism, civil unrest, government action, labour disputes, fire, flood, earthquake, epidemic, pandemic, or any other cause beyond the reasonable control of the affected party. The affected party shall notify the other party within 5 business days of the occurrence of such event."

	docData["penalty_clause"] = "In the event that the Seller fails to deliver the goods within the agreed delivery period, the Seller shall pay to the Buyer liquidated damages at the rate of 0.5% of the total contract value for each week of delay, up to a maximum of 5% of the total contract value. Payment of such damages shall be the Buyer's sole remedy for late delivery."

	docData["quality_inspection_clause"] = "The Buyer shall have the right to appoint an internationally recognised independent inspection agency, such as SGS, Intertek, or Bureau Veritas, to inspect and verify the quality and quantity of the goods at the port of loading prior to shipment. The cost of such inspection shall be borne by the Buyer. The inspection certificate issued by the appointed agency shall be final and binding on both parties as to the quality and quantity of the goods inspected."

	docData["warranty_clause"] = "The Seller warrants that the goods delivered under this Contract shall conform to the specifications set out in this Contract, shall be free from defects in materials and workmanship, and shall comply with all applicable laws and regulations of the country of origin. Any claim for non-conformity must be made in writing within 30 days of the date of arrival of the goods at the port of destination."

	docData["sanctions_clause"] = "Neither party shall be required to perform any obligation under this Contract if such performance would violate any applicable economic or trade sanctions laws, regulations, or orders, including but not limited to those administered by the United Nations Security Council, the United States Office of Foreign Assets Control (OFAC), the European Union, and Her Majesty's Treasury (UK)."
	docData["anti_corruption_clause"] = "Each party represents and warrants that neither it, nor any of its officers, directors, employees, agents, or representatives has made, offered, or authorized any payment, gift, or transfer of anything of value, directly or indirectly, to any government official or any other person for the purpose of influencing any act or decision of such person in violation of the U.S. Foreign Corrupt Practices Act (FCPA), the UK Bribery Act 2010, or any similar applicable anti-corruption law."
	docData["limitation_of_liability_clause"] = "In no event shall either party be liable to the other for any indirect, incidental, consequential, special, or punitive damages, including but not limited to loss of profits, loss of revenue, or loss of business opportunity, regardless of whether such damages were foreseeable. The total aggregate liability of either party under this Agreement shall not exceed the total contract value."
	docData["entire_agreement_clause"] = "This Agreement constitutes the entire agreement between the Parties with respect to the subject matter hereof and supersedes all prior negotiations, representations, and agreements. No amendment or modification of this Agreement shall be binding unless made in writing and signed by both Parties."
	docData["notices_clause"] = "Any notice required or permitted to be given under this Agreement shall be in writing and shall be deemed properly given if sent by registered mail, courier, or email to the respective addresses of the Parties as set forth in this Agreement. Notices sent by email shall be deemed received upon transmission, provided no delivery failure notification is received."
	docData["assignment_clause"] = "Neither Party may assign, transfer, or delegate any of its rights or obligations under this Agreement without the prior written consent of the other Party, which consent shall not be unreasonably withheld."

	// 7. Signature placeholders
	docData["seller_stamp"] = firmProfile.CompanyStampPath
	docData["seller_signature"] = firmProfile.SignaturePath
	docData["inspection_rights_clause"] = "Buyer reserves the right to appoint an independent inspection agency at the port of loading prior to shipment at buyer's cost."
	docData["special_clauses"] = ""

	return docData, userMustFill
}

func (g *SPAGenerator) Validate(ctx *GenerationContext) []models.ValidationError {
	var errors []models.ValidationError
	return errors
}
