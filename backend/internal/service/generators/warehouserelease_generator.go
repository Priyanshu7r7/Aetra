package generators

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"exim-backend/internal/models"
)

// WarehouseReleaseGenerator generates an Incoterms 2020 EXW Factory Gate / Warehouse Release Note
// following international EXIM cargo release standards (IncoDocs / CargoWise / ICC EXW).
type WarehouseReleaseGenerator struct{}

func (g *WarehouseReleaseGenerator) Validate(ctx *GenerationContext) []models.ValidationError {
	var errs []models.ValidationError
	if ctx.FirmProfile.CompanyName == "" {
		errs = append(errs, models.ValidationError{FieldName: "firm_name", FixLocation: "Firm Profile", Message: "Exporter / Warehouse custodian company name is required"})
	}
	if ctx.Product.ProductName == "" {
		errs = append(errs, models.ValidationError{FieldName: "product_name", FixLocation: "Deal Details", Message: "Product name is required for warehouse handover note"})
	}
	return errs
}

func (g *WarehouseReleaseGenerator) GenerateData(ctx *GenerationContext) (map[string]interface{}, []string) {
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
	docData["doc_type_display"] = "EXW WAREHOUSE / FACTORY GATE RELEASE NOTE"
	docData["doc_title"] = "WAREHOUSE / FACTORY GATE RELEASE NOTE"
	docData["doc_subtitle"] = "Authorization for Cargo Collection & Ex Works Transfer of Risk • ICC Incoterms® 2020"
	docData["statute"] = "ICC Incoterms® 2020 — EXW (Ex Works Named Place)"
	docData["release_status"] = "AUTHORIZED FOR COLLECTION"

	applyCommonFirmSignatoryMeta(ctx, docData)

	setDefault := func(key string, candidates ...string) {
		if existing, ok := docData[key].(string); ok && strings.TrimSpace(existing) != "" && existing != "—" {
			return
		}
		for _, c := range candidates {
			if strings.TrimSpace(c) != "" {
				docData[key] = c
				return
			}
		}
	}

	setDefault("handover_location", extra["handover_location"], firm.CompanyAddress, product.LoadingPort, "Seller's Named Warehouse / Factory Premises")
	setDefault("collection_bay", extra["collection_bay"], "Export Dispatch Gate / Loading Bay 01")
	setDefault("pickup_window", extra["pickup_window"], fmt.Sprintf("Valid from %s (08:00–17:00 Local Business Hours)", today))

	shipmentPO := ""
	if ctx.Shipment != nil {
		shipmentPO = ctx.Shipment.PurchaseOrderRef
	}
	setDefault("po_reference", extra["po_number"], extra["po_reference"], shipmentPO, strFromData(docData, "sales_contract_number"), strFromData(docData, "invoice_reference"), fmt.Sprintf("ORD-%04d", product.ID))

	// Never treat the Warehouse Release's own docNumber (WHR-...) as a Commercial Invoice Ref
	if curInv := strFromData(docData, "commercial_invoice_ref"); curInv == "" || curInv == ctx.DocNumber {
		if extra["invoice_number"] != "" {
			docData["commercial_invoice_ref"] = extra["invoice_number"]
		} else if invRef := strFromData(docData, "invoice_reference"); invRef != "" && invRef != ctx.DocNumber {
			docData["commercial_invoice_ref"] = invRef
		} else {
			docData["commercial_invoice_ref"] = "—"
		}
	}

	carrier := ""
	if ctx.Shipment != nil {
		if ctx.Shipment.CarrierScac != "" {
			carrier = ctx.Shipment.CarrierScac
		} else if ctx.Shipment.VesselName != "" {
			carrier = ctx.Shipment.VesselName
		}
	}
	setDefault("collecting_carrier", extra["forwarder_name"], extra["collecting_carrier"], strFromData(docData, "forwarder_name"), carrier, "Buyer Nominated Carrier / Forwarder")
	setDefault("driver_name", extra["driver_name"], "To be recorded at warehouse gate")
	setDefault("driver_id", extra["driver_id"], "ID / License verified on pickup")
	setDefault("vehicle_reg", extra["vehicle_reg"], extra["truck_number"], "Plate / Chassis No. at gate")
	setDefault("quantity", ctx.QtyWithUnit)
	if docData["total_packages"] == nil && product.TotalPackages > 0 {
		docData["total_packages"] = product.TotalPackages
	}
	setDefault("notes", extra["notes"], "Goods inspected, export-packed, and placed unconditionally at buyer's disposal at the named warehouse/factory gate per ICC Incoterms® 2020 EXW. Loading onto collecting vehicle and export customs clearance are strictly for buyer's account and risk.")

	hash := sha256.Sum256([]byte(fmt.Sprintf("WRN|%s|%d|%s", ctx.DocNumber, product.ID, today)))
	docData["verification_hash"] = strings.ToUpper(hex.EncodeToString(hash[:6]))

	return docData, nil
}

func applyCommonFirmSignatoryMeta(ctx *GenerationContext, docData map[string]interface{}) {
	firm := ctx.FirmProfile
	if strFromData(docData, "firm_logo_path") == "" {
		docData["firm_logo_path"] = firm.CompanyLogoPath
	}
	if strFromData(docData, "firm_signature_path") == "" {
		docData["firm_signature_path"] = firm.SignaturePath
	}
	if strFromData(docData, "firm_stamp_path") == "" {
		docData["firm_stamp_path"] = firm.CompanyStampPath
	}
	if strFromData(docData, "shipper_tax_id") == "" {
		for _, candidate := range []string{firm.IECCode, firm.EinNumber, firm.EoriNumber, firm.VatNumber, firm.GSTIN, firm.GenericTaxId} {
			if strings.TrimSpace(candidate) != "" {
				docData["shipper_tax_id"] = candidate
				break
			}
		}
	}
	if strFromData(docData, "signatory_name") == "" {
		if ctx.ExtraData["signatory_name"] != "" {
			docData["signatory_name"] = ctx.ExtraData["signatory_name"]
		} else {
			docData["signatory_name"] = "AUTHORIZED SIGNATORY"
		}
	}
	if strFromData(docData, "signatory_title") == "" {
		docData["signatory_title"] = "Export Operations & Logistics Manager"
	}
}

func strFromData(d map[string]interface{}, key string) string {
	v, ok := d[key]
	if !ok || v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return fmt.Sprintf("%v", v)
	}
	return strings.TrimSpace(s)
}
