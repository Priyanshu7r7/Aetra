package generators

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"exim-backend/internal/models"
)

// ShippingAdviceGenerator generates a statutory Notice of Shipment (Shipping Advice)
// tailored for ICC Incoterms 2020 CFR and CPT consignments (IncoDocs / CargoWise aligned).
type ShippingAdviceGenerator struct{}

func (g *ShippingAdviceGenerator) Validate(ctx *GenerationContext) []models.ValidationError {
	return nil
}

func (g *ShippingAdviceGenerator) GenerateData(ctx *GenerationContext) (map[string]interface{}, []string) {
	docData := ctx.DocData
	if docData == nil {
		docData = make(map[string]interface{})
	}
	product := ctx.Product
	extra := ctx.ExtraData
	ship := ctx.Shipment

	today := ctx.TodayStr
	if today == "" {
		today = time.Now().Format("02 January 2006")
	}
	docData["date"] = today
	docData["today_str"] = today
	docData["doc_type_display"] = "NOTICE OF SHIPMENT (SHIPPING ADVICE)"
	docData["doc_title"] = "SHIPPING ADVICE (NOTICE OF SHIPMENT)"

	inco := strings.ToUpper(strings.TrimSpace(product.Incoterm))
	if inco == "" {
		inco = "CFR"
	}
	docData["incoterm"] = inco
	destPlace := strFromData(docData, "port_of_destination")
	if ship != nil && ship.PortOfDischarge != "" {
		destPlace = ship.PortOfDischarge
	}
	destPlace = titleCaseIfLower(destPlace)
	docData["port_of_destination"] = destPlace
	docData["port_of_discharge"] = destPlace
	docData["port_of_loading"] = titleCaseIfLower(strFromData(docData, "port_of_loading"))

	docData["incoterm_rule"] = fmt.Sprintf("%s %s — Incoterms® 2020", inco, strings.TrimSpace(destPlace))
	docData["doc_subtitle"] = fmt.Sprintf("Notice of Shipment & Transport Advice (%s Incoterms® 2020)", inco)
	docData["statute"] = fmt.Sprintf("ICC Incoterms® 2020 (%s Risk Transfer & Notice Obligation)", inco)

	applyCommonFirmSignatoryMeta(ctx, docData)

	if ship != nil {
		if ship.VesselName != "" {
			docData["vessel_name"] = ship.VesselName
		}
		if ship.VoyageNumber != "" {
			docData["voyage_number"] = ship.VoyageNumber
		}
		if ship.BlNumber != "" {
			docData["bl_awb_number"] = ship.BlNumber
		}
		if ship.PortOfLoading != "" {
			docData["port_of_loading"] = titleCaseIfLower(ship.PortOfLoading)
		}
		if ship.PortOfDischarge != "" {
			docData["port_of_destination"] = titleCaseIfLower(ship.PortOfDischarge)
			docData["port_of_discharge"] = titleCaseIfLower(ship.PortOfDischarge)
		}
		if ship.CarrierScac != "" {
			docData["carrier_name"] = ship.CarrierScac
		}
		if ship.EstimatedArrival != nil {
			docData["eta"] = ship.EstimatedArrival.Format("02 January 2006")
		}
	}

	mode := strings.TrimSpace(product.TransportMode)
	if ship != nil && strings.TrimSpace(ship.TransportMode) != "" {
		mode = strings.TrimSpace(ship.TransportMode)
	}
	if mode == "" {
		if inco == "CFR" {
			mode = "Sea Freight"
		} else {
			mode = "Multimodal / Air / Sea"
		}
	}
	docData["transport_mode"] = mode

	if strFromData(docData, "etd") == "" {
		if extra["actual_ship_date"] != "" {
			docData["etd"] = extra["actual_ship_date"]
		} else if extra["bl_date"] != "" {
			docData["etd"] = extra["bl_date"]
		} else {
			docData["etd"] = today
		}
	}
	if strFromData(docData, "eta") == "" {
		if extra["eta"] != "" {
			docData["eta"] = extra["eta"]
		} else {
			docData["eta"] = "Per Carrier Sailing Schedule"
		}
	}
	if strFromData(docData, "carrier_name") == "" {
		if extra["forwarder_name"] != "" {
			docData["carrier_name"] = extra["forwarder_name"]
		} else {
			docData["carrier_name"] = "Contracted Ocean / Air Carrier"
		}
	}
	if strFromData(docData, "po_reference") == "" {
		if extra["po_number"] != "" {
			docData["po_reference"] = extra["po_number"]
		} else if ship != nil && ship.PurchaseOrderRef != "" {
			docData["po_reference"] = ship.PurchaseOrderRef
		} else {
			docData["po_reference"] = fmt.Sprintf("ORD-%04d", product.ID)
		}
	}
	if curInv := strFromData(docData, "commercial_invoice_ref"); curInv == "" || curInv == ctx.DocNumber {
		if extra["invoice_number"] != "" {
			docData["commercial_invoice_ref"] = extra["invoice_number"]
		} else if invRef := strFromData(docData, "invoice_reference"); invRef != "" && invRef != ctx.DocNumber {
			docData["commercial_invoice_ref"] = invRef
		} else {
			docData["commercial_invoice_ref"] = "—"
		}
	}
	if strFromData(docData, "dispatch_method") == "" {
		if strings.Contains(strings.ToUpper(product.PaymentMethod), "LC") || strings.Contains(strings.ToUpper(product.PaymentMethod), "LETTER OF CREDIT") {
			docData["dispatch_method"] = "Negotiating Bank Presentation under Documentary Credit (UCP 600)"
		} else {
			docData["dispatch_method"] = "International Express Courier (DHL / FedEx) to Consignee"
		}
	}
	if docData["quantity"] == nil || docData["quantity"] == "" {
		docData["quantity"] = ctx.QtyWithUnit
	}
	if strFromData(docData, "container_numbers") == "" && ctx.Metrics.ContainerSummary != "" {
		docData["container_numbers"] = ctx.Metrics.ContainerSummary
	}
	if strFromData(docData, "container_numbers") == "" {
		cNo := strFromData(docData, "container_number")
		sNo := strFromData(docData, "seal_no")
		if cNo != "" && sNo != "" {
			docData["container_numbers"] = fmt.Sprintf("%s / Seal: %s", cNo, sNo)
		} else if cNo != "" {
			docData["container_numbers"] = cNo
		} else {
			docData["container_numbers"] = "LCL / To be advised"
		}
	}
	if strFromData(docData, "bl_date") == "" {
		docData["bl_date"] = strFromData(docData, "etd")
	}

	isInsuredTerm := inco == "CIF" || inco == "CIP"
	isDeliveredTerm := inco == "DAP" || inco == "DPU" || inco == "DDP"
	isLC := strings.Contains(strings.ToUpper(product.PaymentMethod), "LC") || strings.Contains(strings.ToUpper(product.PaymentMethod), "LETTER OF CREDIT")

	if strFromData(docData, "docs_enclosed") == "" {
		docs := []string{"Original B/L or Sea Waybill (3/3)", "Signed Commercial Invoice", "Detailed Packing List", "Certificate of Origin"}
		if isInsuredTerm {
			docs = append(docs, "Marine Cargo Insurance Policy / Certificate (110%)")
		}
		docData["docs_enclosed"] = strings.Join(docs, " • ")
	}
	if strFromData(docData, "courier_tracking") == "" {
		if isLC {
			docData["courier_tracking"] = "Submitted to Negotiating Bank (UCP 600 Presentation)"
		} else {
			docData["courier_tracking"] = "AWB Tracking to be advised upon courier dispatch"
		}
	}

	if isInsuredTerm {
		docData["insurance_status"] = fmt.Sprintf("SELLER-INSURED (%s — 110%% CARGO VALUE)", inco)
		if strFromData(docData, "insurance_policy_no") == "" {
			docData["insurance_policy_no"] = extra["insurance_policy_no"]
		}
		if strFromData(docData, "insurance_policy_no") == "" {
			docData["insurance_policy_no"] = "Endorsed Marine Policy Attached / Bank Set"
		}
		docData["insurance_warning"] = fmt.Sprintf("MARINE CARGO INSURANCE CONFIRMATION (%s INCOTERMS® 2020): Under %s terms, Seller has arranged and paid for transit cargo insurance covering 110%% of contract value to the named destination. While risk of loss/damage transfers to Buyer upon on-board handover at origin, the endorsed insurance policy/certificate is enclosed for direct claim protection.", inco, inco)
	} else if isDeliveredTerm {
		docData["insurance_status"] = fmt.Sprintf("SELLER RISK TO NAMED DESTINATION (%s)", inco)
		if strFromData(docData, "insurance_policy_no") == "" {
			docData["insurance_policy_no"] = "Seller Transit Coverage"
		}
		docData["insurance_warning"] = fmt.Sprintf("DESTINATION DELIVERY NOTICE (%s INCOTERMS® 2020): Seller bears transit risk up to the named place of destination (%s). Buyer should initiate import customs clearance arrangements ahead of the ETA listed above.", inco, destPlace)
	} else {
		docData["insurance_status"] = fmt.Sprintf("NOT INSURED BY SELLER — BUYER MUST INSURE (%s)", inco)
		if strFromData(docData, "insurance_policy_no") == "" {
			docData["insurance_policy_no"] = "Buyer to Declare on Open / Specific Marine Policy"
		}
		docData["insurance_warning"] = fmt.Sprintf("IMPORTANT INSURANCE NOTICE (%s INCOTERMS® 2020): Under %s terms, seller arranges and pays for main carriage to the named destination, while risk of loss or damage transfers to the buyer upon handover to the carrier at origin. Seller has NOT procured transit cargo insurance. Buyer should immediately declare this shipment to their marine/cargo insurer.", inco, inco)
	}
	docData["notes"] = docData["insurance_warning"]

	hash := sha256.Sum256([]byte(fmt.Sprintf("SA|%s|%d|%s", ctx.DocNumber, product.ID, today)))
	docData["verification_hash"] = strings.ToUpper(hex.EncodeToString(hash[:6]))

	var missing []string
	if product.BlAwbNumber == "" && (ship == nil || ship.BlNumber == "") {
		missing = append(missing, "bl_awb_number")
	}
	return docData, missing
}

func titleCaseIfLower(val string) string {
	s := strings.TrimSpace(val)
	if s == "" || s != strings.ToLower(s) {
		return s
	}
	parts := strings.Fields(s)
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}
