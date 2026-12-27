package generators

import (
	"encoding/json"
	"exim-backend/internal/models"
	"exim-backend/internal/utils"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type CommercialInvoiceGenerator struct{}

func (g *CommercialInvoiceGenerator) GenerateData(ctx *GenerationContext) (map[string]interface{}, []string) {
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
	shipment := ctx.Shipment

	fPrice := ctx.Metrics.UnitPrice
	fQty := ctx.Metrics.DeclaredQty
	totalVal := ctx.Metrics.TotalValue

	totalValStr := "To be confirmed"
	if fPrice > 0 && fQty > 0 {
		totalValStr = fmt.Sprintf("%.2f", totalVal)
		docData["total_amount_words"] = utils.FloatToWords(totalVal, ctx.Metrics.Currency)
	}
	docData["total_value"] = totalValStr
	docData["total_amount"] = totalValStr
	docData["total_amount_formatted"] = fmt.Sprintf("%.2f %s", totalVal, ctx.Metrics.Currency)
	docData["quantity"] = fmt.Sprintf("%.3f", fQty)
	docData["quantity_unit"] = ctx.Metrics.DeclaredUnit
	docData["quantity_with_unit"] = ctx.Metrics.QuantityWithUnit
	docData["weight_unit"] = ctx.Metrics.DeclaredUnit
	if ctx.Metrics.NetWeightStr != "" {
		docData["net_weight"] = ctx.Metrics.NetWeightStr
	} else if ctx.Metrics.TotalNetKg > 0 {
		docData["net_weight"] = fmt.Sprintf("%.3f", ctx.Metrics.TotalNetKg)
	}
	if ctx.Metrics.GrossWeightStr != "" {
		docData["gross_weight"] = ctx.Metrics.GrossWeightStr
	} else if ctx.Metrics.TotalGrossKg > 0 {
		docData["gross_weight"] = fmt.Sprintf("%.3f", ctx.Metrics.TotalGrossKg)
	}
	if ctx.Metrics.TotalPackages > 0 {
		docData["total_packages"] = fmt.Sprintf("%d", ctx.Metrics.TotalPackages)
	}
	if ctx.Metrics.ContainerSummary != "" {
		docData["container_numbers"] = ctx.Metrics.ContainerSummary
		docData["container_seal_numbers"] = ctx.Metrics.ContainerSummary
	}

	docData["date"] = todayStr
	docData["validity"] = product.ValidityPeriod
	unitHeader := "UNIT PRICE"
	unitUpper := strings.ToUpper(ctx.Metrics.DeclaredUnit)
	if unitUpper == "LITERS" || unitUpper == "BARRELS" {
		unitHeader = "RATE PER " + unitUpper
	} else if unitUpper == "MT" || unitUpper == "KG" {
		unitHeader = "RATE PER " + unitUpper
	}
	docData["unit_header"] = unitHeader
	docData["estimated_shipment_date"] = time.Now().AddDate(0, 0, 30).Format("02 January 2006")

	isSplitTT := (product.PaymentMethod == "TT Advance" || product.PaymentMethod == "Split TT") && product.PaymentDepositPercent > 0 && product.PaymentDepositPercent < 100
	docData["is_split_tt"] = isSplitTT
	if isSplitTT {
		depositPct := product.PaymentDepositPercent
		balancePct := 100.0 - depositPct
		depositAmount := ctx.Metrics.DepositAmount
		balanceAmount := ctx.Metrics.BalanceAmount
		docData["deposit_percent"] = fmt.Sprintf("%.0f%%", depositPct)
		docData["balance_percent"] = fmt.Sprintf("%.0f%%", balancePct)
		docData["deposit_amount"] = fmt.Sprintf("%.2f", depositAmount)
		docData["deposit_amount_formatted"] = fmt.Sprintf("%.2f %s", depositAmount, ctx.Metrics.Currency)
		docData["balance_amount"] = fmt.Sprintf("%.2f", balanceAmount)
		docData["balance_amount_formatted"] = fmt.Sprintf("%.2f %s", balanceAmount, ctx.Metrics.Currency)
		docData["deposit_ref"] = product.PaymentReference
		docData["balance_ref"] = product.BalancePaymentReference
		docData["balance_payable_terms"] = fmt.Sprintf("Net balance of %.2f %s (%.0f%%) payable against non-negotiable B/L copy prior to original B/L / telex release.", balanceAmount, ctx.Metrics.Currency, balancePct)
	}

	if shipment != nil {
		var userMustFillTemp []string
		if docData["bl_number"] == "" { userMustFillTemp = append(userMustFillTemp, "bl_number") }
		userMustFillTemp = append(userMustFillTemp, "bl_date")
		if docData["vessel_name"] == "" { userMustFillTemp = append(userMustFillTemp, "vessel_name") }
		userMustFillTemp = append(userMustFillTemp, "actual_ship_date")
		userMustFill = userMustFillTemp
	} else {
		userMustFill = []string{"bl_number", "bl_date", "vessel_name", "actual_ship_date"}
	}

	if v, ok := extraData["also_notify_name"]; ok && v != "" { docData["also_notify_name"] = v }
	if v, ok := extraData["also_notify_address"]; ok && v != "" { docData["also_notify_address"] = v }
	if v, ok := extraData["notify_party_name"]; ok && v != "" { docData["notify_party_name"] = v }
	if v, ok := extraData["notify_party_address"]; ok && v != "" { docData["notify_party_address"] = v }
	if np, ok := docData["notify_party_name"].(string); ok && np != "" {
		docData["notify_party"] = np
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

	// Dangerous Goods & IMDG Disclosure Synchronization
	isHaz := false
	unNo := ""
	imdgClass := ""
	packingGroup := ""
	dgName := product.ProductName
	dgPhone := ""

	if shipment != nil {
		if shipment.IsHazardous {
			isHaz = true
			unNo = shipment.UnNumber
			imdgClass = shipment.ImdgClass
			packingGroup = shipment.PackingGroup
			if shipment.DgProperShippingName != "" { dgName = shipment.DgProperShippingName }
			dgPhone = shipment.DgEmergencyContact

			// Fallback empty fields to product master
			if unNo == "" { unNo = product.UnNumber }
			if imdgClass == "" { imdgClass = product.ImdgClass }
			if packingGroup == "" { packingGroup = product.PackingGroup }
			if dgName == "" { dgName = product.DgProperShippingName }
			if dgPhone == "" { dgPhone = product.DgEmergencyContact }
		} else {
			isHaz = false
		}
	} else if product.IsHazardous {
		isHaz = true
		unNo = product.UnNumber
		imdgClass = product.ImdgClass
		packingGroup = product.PackingGroup
		if product.DgProperShippingName != "" { dgName = product.DgProperShippingName }
		dgPhone = product.DgEmergencyContact
	}

	if isHaz && unNo != "" {
		dgClause := fmt.Sprintf("(REGULATED HAZARDOUS CARGO: %s, %s, %s", unNo, dgName, imdgClass)
		if packingGroup != "" && packingGroup != "—" && packingGroup != "N/A" {
			dgClause += fmt.Sprintf(", PG %s", packingGroup)
		}
		if dgPhone != "" {
			dgClause += fmt.Sprintf(" | 24/7 Tel: %s", dgPhone)
		}
		dgClause += ")"
		docData["dg_declaration_clause"] = dgClause
		docData["is_hazardous"] = "YES"
		docData["un_number"] = unNo
		docData["imdg_class"] = imdgClass
		docData["packing_group"] = packingGroup
		docData["dg_emergency_contact"] = dgPhone

		// Append to product description so it automatically displays in invoice table
		docData["product_name"] = fmt.Sprintf("%s\n%s", product.ProductName, dgClause)
	} else {
		docData["is_hazardous"] = "NO"
	}

	if ctx.DocType == "PackingList" {
		docData["lc_number"] = ""
		if product.LcComplianceRecord != nil && product.LcComplianceRecord.LcNumber != "" {
			docData["lc_number"] = product.LcComplianceRecord.LcNumber
		}
		
		if cr, ok := extraData["contract_reference"]; ok && cr != "" {
			docData["contract_reference"] = cr
		}

		poRef := ""
		if shipment != nil && shipment.PurchaseOrderRef != "" { poRef = shipment.PurchaseOrderRef } else { poRef = product.PurchaseOrderRef }
		if poRef == "" {
			poRef = extraData["purchase_order_ref"]
		}
		docData["purchase_order_ref"] = poRef
		
		docData["tare_weight"] = extraData["tare_weight"]
		
		vgm := ""
		grossForVgm := product.GrossWeight
		if shipment != nil && shipment.GrossWeight > 0 {
			grossForVgm = shipment.GrossWeight
		}
		if ctx.Metrics.TotalGrossKg > 0 {
			grossForVgm = ctx.Metrics.TotalGrossKg
		}
		if grossForVgm > 0 && extraData["tare_weight"] != "" {
			var tare float64
			fmt.Sscanf(extraData["tare_weight"], "%f", &tare)
			if tare > 0 {
				vgm = fmt.Sprintf("%.3f", grossForVgm+tare)
			}
		}
		docData["vgm"] = vgm
		
		vgmMethod := ""
		if shipment != nil && shipment.VGMMethod != "" { vgmMethod = shipment.VGMMethod } else { vgmMethod = product.VgmMethod }
		if vgmMethod == "" {
			vgmMethod = extraData["vgm_method"]
		}
		if vgmMethod == "" {
			vgmMethod = "Method 2 — Calculation"
		}
		docData["vgm_method"] = vgmMethod

		transportMode := ""
		if shipment != nil && shipment.TransportMode != "" { transportMode = shipment.TransportMode } else { transportMode = product.TransportMode }
		if transportMode == "" {
			transportMode = extraData["transport_mode"]
		}
		if transportMode == "" {
			transportMode = "Sea" // Default
		}
		docData["transport_mode"] = transportMode

		// UNLK Transport & Routing Matrix Fields
		methodOfDispatch := "Sea"
		if transportMode != "" {
			methodOfDispatch = transportMode
		}
		docData["method_of_dispatch"] = methodOfDispatch

		typeOfShipment := "FCL"
		if extraData["type_of_shipment"] != "" {
			typeOfShipment = extraData["type_of_shipment"]
		} else if strings.ToUpper(fmt.Sprintf("%v", extraData["transport_type"])) == "LCL" ||
			strings.ToUpper(fmt.Sprintf("%v", docData["transport_type"])) == "LCL" {
			typeOfShipment = "LCL"
		}
		docData["type_of_shipment"] = typeOfShipment

		dest := ResolveDestinationContext(ctx)
		docData["country_of_origin"] = docData["origin_country"]
		docData["destination_country"] = dest.CountryCode
		docData["destination_country_name"] = dest.CountryName
		docData["country_of_destination"] = dest.CountryName
		if dest.CountryCode != "" {
			docData["buyer_country"] = dest.CountryCode
			docData["consignee_country"] = dest.CountryCode
		}
		if dest.PortOfDischarge != "" {
			docData["port_of_discharge"] = dest.PortOfDischarge
			docData["port_discharge"] = dest.PortOfDischarge
			docData["port_of_destination"] = dest.PortOfDischarge
			docData["destination_port"] = dest.PortOfDischarge
		}
		if dest.PortOfLoading != "" {
			docData["port_of_loading"] = dest.PortOfLoading
			docData["port_loading"] = dest.PortOfLoading
		}

		// Consignee & Buyer fields
		consigneeName := fmt.Sprintf("%v", docData["buyer_name"])
		if v, ok := extraData["consignee_name"]; ok && v != "" {
			consigneeName = v
		}
		docData["consignee_name"] = consigneeName

		consigneeAddress := fmt.Sprintf("%v", docData["buyer_address"])
		if v, ok := extraData["consignee_address"]; ok && v != "" {
			consigneeAddress = v
		}
		docData["consignee_address"] = consigneeAddress

		// Buyer (if not Consignee)
		buyerIfNotConsignee := ""
		if v, ok := extraData["buyer_if_not_consignee"]; ok && v != "" {
			buyerIfNotConsignee = v
		}
		docData["buyer_if_not_consignee"] = buyerIfNotConsignee

		// Departure date & Final destination
		departureDate := ""
		if v, ok := extraData["date_of_departure"]; ok && v != "" {
			departureDate = v
		} else if v, ok := extraData["vessel_etd"]; ok && v != "" {
			departureDate = v
		} else if docData["estimated_shipment_date"] != nil && fmt.Sprintf("%v", docData["estimated_shipment_date"]) != "" {
			departureDate = fmt.Sprintf("%v", docData["estimated_shipment_date"])
		} else {
			departureDate = todayStr
		}
		docData["date_of_departure"] = departureDate
		docData["final_destination"] = dest.FinalDestination
		docData["place_of_delivery"] = dest.FinalDestination

		// Packing summary
		pkgSummary := ""
		if v, ok := extraData["packing_information"]; ok && v != "" {
			pkgSummary = v
		} else if v, ok := extraData["packing_summary"]; ok && v != "" {
			pkgSummary = v
		} else if docData["total_packages"] != "" && docData["package_type"] != "" {
			pkgSummary = fmt.Sprintf("CARGO PACKED INTO %v %s", docData["total_packages"], strings.ToUpper(fmt.Sprintf("%v", docData["package_type"])))
		} else if docData["package_type"] != "" {
			pkgSummary = fmt.Sprintf("GOODS PACKED IN %s", strings.ToUpper(fmt.Sprintf("%v", docData["package_type"])))
		} else {
			pkgSummary = "STANDARD EXPORT PACKING"
		}
		docData["packing_summary"] = pkgSummary

		// Signatory company
		docData["signatory_company"] = firmProfile.CompanyName
		if v, ok := extraData["signatory_name"]; ok && v != "" {
			docData["signatory_name"] = v
		} else if docData["signatory_name"] == nil || docData["signatory_name"] == "" {
			docData["signatory_name"] = "Authorized Signatory"
		}
		if v, ok := extraData["signatory_designation"]; ok && v != "" {
			docData["signatory_designation"] = v
		} else if docData["signatory_designation"] == nil || docData["signatory_designation"] == "" {
			docData["signatory_designation"] = "Export Manager"
		}

		if transportMode == "Air" {
			docData["transport_doc_label"] = "AWB Number"
			docData["vessel_label"] = "Flight No."
		} else if transportMode == "Road" {
			docData["transport_doc_label"] = "CMR Number"
			docData["vessel_label"] = "Truck No."
		} else if transportMode == "Rail" {
			docData["transport_doc_label"] = "Rail Waybill"
			docData["vessel_label"] = "Train No."
		} else {
			docData["transport_doc_label"] = "B/L Number"
			docData["vessel_label"] = "Vessel / Voyage"
		}

		wtUnitResolved := ctx.Metrics.DeclaredUnit
		if shipment != nil && shipment.WeightUnit != "" {
			wtUnitResolved = shipment.WeightUnit
		} else if wtUnitResolved == "" {
			wtUnitResolved = product.WeightUnit
		}
		if wtUnitResolved == "" {
			wtUnitResolved = "kg"
		}
		docData["weight_unit"] = wtUnitResolved
		
		docData["certification_text"] = "We hereby certify that the above packing details are true and correct, and that all goods are packed and labelled in accordance with international shipping standards and the requirements of the applicable Letter of Credit, if any. Solid wood packaging materials, if any, have been treated and marked in compliance with ISPM 15 regulations."
		if isHaz && unNo != "" {
			docData["certification_text"] = fmt.Sprintf("%s DANGEROUS GOODS DECLARATION: This consignment contains regulated dangerous goods packed in certified UN specification packaging. 24/7 Emergency Response Telephone: %s.", docData["certification_text"], dgPhone)
		}
	}

	// Parse Line Items and Containers
	var lineItems []map[string]interface{}
	var containers []map[string]interface{}

		// Try to parse from Shipment first, then Product, fallback to extraData for legacy
		var validLineItems []map[string]interface{}

		if shipment != nil && len(shipment.LineItems) > 0 {
			// Use Relational Line Items (The SSoT)
			for _, li := range shipment.LineItems {
				item := make(map[string]interface{})
				item["description"] = li.Description
				item["hs_code"] = li.HsCode
				item["container_no"] = li.ContainerNo
				pkgType := strings.TrimSpace(li.PackageType)
				if pkgType == "" {
					pkgType = "Packages"
				}
				item["pkgs"] = fmt.Sprintf("%d", li.TotalPkgs)

				// Explicit Line Unit
				lineUnit := strings.ToUpper(strings.TrimSpace(li.Unit))
				if lineUnit == "" {
					if strings.Contains(strings.ToUpper(li.PackageType), "BAG") {
						lineUnit = "BAGS"
					} else if li.PackageType != "" {
						lineUnit = strings.ToUpper(li.PackageType)
					} else {
						lineUnit = strings.ToUpper(product.EstimatedQtyUnit)
					}
				}
				item["unit"] = lineUnit

				isPackageBased := lineUnit == "BAGS" || lineUnit == "PKGS" || lineUnit == "CARTONS" || lineUnit == "PIECES" || lineUnit == "PCS" || lineUnit == "UNITS" || lineUnit == "BOXES" || lineUnit == "DRUMS" || lineUnit == "BALES" || lineUnit == "ROLLS" || lineUnit == "SETS" || lineUnit == "PALLETS"
				isWeightBased := lineUnit == "KG" || lineUnit == "MT" || lineUnit == "TON" || lineUnit == "TONS" || lineUnit == "LBS"

				// Dynamically assemble packaging description if not already prefixed with weight (e.g. "50kg PP Bags")
				if li.UnitsPerPkg > 0 {
					hasDigits := false
					for _, r := range pkgType {
						if r >= '0' && r <= '9' {
							hasDigits = true
							break
						}
					}
					if !hasDigits {
						packSizeStr := fmt.Sprintf("%.0f", li.UnitsPerPkg)
						if li.UnitsPerPkg != float64(int(li.UnitsPerPkg)) {
							packSizeStr = fmt.Sprintf("%.1f", li.UnitsPerPkg)
						}
						uLabel := strings.ToLower(lineUnit)
						if uLabel == "" || uLabel == "bags" || uLabel == "pkgs" {
							uLabel = "kg"
						} else if uLabel == "grams" {
							uLabel = "g"
						}
						if isWeightBased || uLabel == "kg" || uLabel == "g" || uLabel == "mt" || uLabel == "lbs" {
							pkgType = fmt.Sprintf("%s%s %s", packSizeStr, uLabel, pkgType)
						}
					}
				}
				item["pkg_type"] = pkgType

				qty := li.Quantity
				if qty <= 0 {
					if isPackageBased && li.TotalPkgs > 0 {
						// 1 Unit = 1 Package (e.g. 1 Unit = 1 50kg Bag)
						qty = float64(li.TotalPkgs)
					} else if isWeightBased && li.NetWeight > 0 {
						qty = li.NetWeight
					} else if li.UnitsPerPkg > 1 && li.TotalPkgs > 0 {
						qty = float64(li.TotalPkgs) * li.UnitsPerPkg
					} else if li.TotalPkgs > 0 {
						qty = float64(li.TotalPkgs)
					} else if li.NetWeight > 0 {
						qty = li.NetWeight
					} else if shipment != nil && shipment.ShipmentQty > 0 && len(shipment.LineItems) == 1 {
						qty = shipment.ShipmentQty
					}
				}
				item["quantity"] = fmt.Sprintf("%.3f", qty)
				item["units_per_pkg"] = fmt.Sprintf("%.2f", li.UnitsPerPkg)
				item["gross_weight"] = fmt.Sprintf("%.3f", li.GrossWeight)
				item["net_weight"] = fmt.Sprintf("%.3f", li.NetWeight)
				item["cbm"] = fmt.Sprintf("%.3f", li.Cbm)
				item["dimensions"] = li.Dimensions
				productCode := li.HsCode
				if li.ShippingMarks != "" && !strings.Contains(li.ShippingMarks, " ") {
					productCode = li.ShippingMarks
				}
				item["product_code"] = productCode
				validLineItems = append(validLineItems, item)
			}
		} else {
			// Legacy JSON parsing
			var lineItemsJSON []byte
			if len(product.LineItemsData) > 0 {
				lineItemsJSON = product.LineItemsData
			} else if extraData["line_items"] != "" {
				lineItemsJSON = []byte(extraData["line_items"])
			}
			
			if len(lineItemsJSON) > 0 {
				if err := json.Unmarshal(lineItemsJSON, &lineItems); err == nil && len(lineItems) > 0 {
					for _, item := range lineItems {
						hasData := false
						for k, v := range item {
							strV := fmt.Sprintf("%v", v)
							if k != "container_no" && strV != "" && strV != "0" && strV != "<nil>" {
								hasData = true
								break
							}
						}
						if hasData {
							if item["product_code"] == nil || item["product_code"] == "" {
								item["product_code"] = item["hs_code"]
							}
							validLineItems = append(validLineItems, item)
						}
					}
				}
			}
		}

		if len(validLineItems) > 0 {
			docData["line_items"] = validLineItems
			
			// Calculate Totals dynamically
			var totalGross, totalNet, totalCBM, totalQty float64
			var totalPkgs int
			
			for _, item := range validLineItems {
				if gw, _ := strconv.ParseFloat(fmt.Sprintf("%v", item["gross_weight"]), 64); gw > 0 {
					totalGross += gw
				}
				if nw, _ := strconv.ParseFloat(fmt.Sprintf("%v", item["net_weight"]), 64); nw > 0 {
					totalNet += nw
				}
				if cbm, _ := strconv.ParseFloat(fmt.Sprintf("%v", item["cbm"]), 64); cbm > 0 {
					totalCBM += cbm
				}
				if pkgs, _ := strconv.Atoi(fmt.Sprintf("%v", item["pkgs"])); pkgs > 0 {
					totalPkgs += pkgs
				}
				if q, _ := strconv.ParseFloat(fmt.Sprintf("%v", item["quantity"]), 64); q > 0 {
					totalQty += q
				}
			}
			
			if totalGross > 0 { docData["gross_weight"] = fmt.Sprintf("%.3f", totalGross) }
			if totalNet > 0 { docData["net_weight"] = fmt.Sprintf("%.3f", totalNet) }
			if totalPkgs > 0 { docData["total_packages"] = fmt.Sprintf("%d", totalPkgs) }
			if totalCBM > 0 { docData["cbm"] = fmt.Sprintf("%.2f", totalCBM) }
			
			if totalQty <= 0 && totalNet > 0 {
				totalQty = totalNet
			}
			if totalQty <= 0 && shipment != nil && shipment.ShipmentQty > 0 {
				totalQty = shipment.ShipmentQty
			}
			if totalQty > 0 {
				docData["total_quantity"] = fmt.Sprintf("%.3f", totalQty)
			} else if ctx.Metrics.DeclaredQty > 0 {
				docData["total_quantity"] = fmt.Sprintf("%.3f", ctx.Metrics.DeclaredQty)
			} else if shipment == nil && product.EstimatedQty > 0 {
				docData["total_quantity"] = fmt.Sprintf("%.3f", product.EstimatedQty)
			}
		} else {
			// Synthesize a line item from product and shipment
			item := make(map[string]interface{})
			item["description"] = product.ProductName
			item["hs_code"] = product.HsCode
			item["origin_country"] = product.OriginCountry
			item["product_code"] = product.HsCode
			synthQty := ctx.Metrics.DeclaredQty
			if synthQty <= 0 && shipment == nil {
				synthQty = product.EstimatedQty
			}
			item["quantity"] = fmt.Sprintf("%.2f", synthQty)
			docData["total_quantity"] = fmt.Sprintf("%.2f", synthQty)
			
			var containersJSON []byte
			if shipment != nil && len(shipment.ContainersData) > 0 {
				containersJSON = shipment.ContainersData
			} else if len(product.ContainersData) > 0 {
				containersJSON = product.ContainersData
			}
			var tempContainers []map[string]interface{}
			if err := json.Unmarshal(containersJSON, &tempContainers); err == nil && len(tempContainers) > 0 {
				if cno, ok := tempContainers[0]["container_no"]; ok && cno != "" {
					item["container_no"] = cno
				}
			}
			if item["container_no"] == nil && ctx.Metrics.ContainerSummary != "" {
				item["container_no"] = ctx.Metrics.ContainerSummary
			} else if item["container_no"] == nil && product.ContainerNumber != "" {
				item["container_no"] = product.ContainerNumber
			}

			if shipment != nil && shipment.PackageType != "" {
				item["pkg_type"] = shipment.PackageType
			} else if product.PackageType != "" {
				item["pkg_type"] = product.PackageType
			} else {
				item["pkg_type"] = product.PackagingType
			}

			if ctx.Metrics.TotalPackages > 0 {
				item["pkgs"] = fmt.Sprintf("%d", ctx.Metrics.TotalPackages)
			} else if shipment != nil && shipment.TotalPackages > 0 {
				item["pkgs"] = fmt.Sprintf("%d", shipment.TotalPackages)
			} else if shipment == nil && product.TotalPackages > 0 {
				item["pkgs"] = fmt.Sprintf("%d", product.TotalPackages)
			}

			if ctx.Metrics.TotalGrossKg > 0 {
				item["gross_weight"] = fmt.Sprintf("%.3f", ctx.Metrics.TotalGrossKg)
			} else if shipment != nil && shipment.GrossWeight > 0 {
				item["gross_weight"] = fmt.Sprintf("%.3f", shipment.GrossWeight)
			} else if shipment == nil && product.GrossWeight > 0 {
				item["gross_weight"] = fmt.Sprintf("%.3f", product.GrossWeight)
			}
			
			if ctx.Metrics.TotalNetKg > 0 {
				item["net_weight"] = fmt.Sprintf("%.3f", ctx.Metrics.TotalNetKg)
			} else if shipment != nil && shipment.NetWeight > 0 {
				item["net_weight"] = fmt.Sprintf("%.3f", shipment.NetWeight)
			} else if shipment == nil && product.NetWeight > 0 {
				item["net_weight"] = fmt.Sprintf("%.3f", product.NetWeight)
			}

			if shipment != nil && shipment.Cbm > 0 {
				item["cbm"] = fmt.Sprintf("%.3f", shipment.Cbm)
			} else if product.Cbm > 0 {
				item["cbm"] = fmt.Sprintf("%.3f", product.Cbm)
			}
			
			if shipment != nil && shipment.DimensionsCm != "" {
				item["dimensions"] = shipment.DimensionsCm
			} else if product.DimensionsCm != "" {
				item["dimensions"] = product.DimensionsCm
			}

			item["quantity"] = fmt.Sprintf("%.3f", synthQty)
			docData["total_quantity"] = fmt.Sprintf("%.3f", synthQty)

			docData["line_items"] = []map[string]interface{}{item}
		}
		
		var containersJSON []byte
		if shipment != nil && len(shipment.ContainersData) > 0 {
			containersJSON = shipment.ContainersData
		} else if len(product.ContainersData) > 0 {
			containersJSON = product.ContainersData
		} else if extraData["containers"] != "" {
			containersJSON = []byte(extraData["containers"])
		}
		if len(containersJSON) > 0 {
			if err := json.Unmarshal(containersJSON, &containers); err == nil && len(containers) > 0 {
				docData["containers"] = containers
			}
		}

		// FTA Preferential Origin Declaration logic
		applyFta := false
		if v, ok := extraData["apply_fta_declaration"]; ok {
			if b, err := strconv.ParseBool(fmt.Sprintf("%v", v)); err == nil {
				applyFta = b
			}
		}

		if applyFta {
			docData["apply_fta_declaration"] = true
			treaty := extraData["fta_treaty"]
			if treaty == "" {
				treaty = "CUSTOM"
			}
			docData["fta_treaty"] = treaty

			authNo := extraData["fta_auth_number"]
			if authNo == "" {
				if firmProfile.EoriNumber != "" {
					authNo = firmProfile.EoriNumber
				} else if firmProfile.IECCode != "" {
					authNo = firmProfile.IECCode
				}
			}
			docData["fta_auth_number"] = authNo

			criterion := extraData["fta_origin_criterion"]
			if criterion == "" {
				criterion = "Criterion B - Substantial Transformation / Value Addition"
			}
			docData["fta_origin_criterion"] = criterion

			originCtry := fmt.Sprintf("%v", docData["origin_country"])
			if originCtry == "" || originCtry == "<nil>" {
				originCtry = product.OriginCountry
			}
			if originCtry == "" {
				originCtry = firmProfile.FirmCountry
			}

			treatyName := "Preferential Free Trade Agreement Declaration"
			declarationText := ""

			switch treaty {
			case "USMCA":
				treatyName = "USMCA Rules of Origin (Annex 5-A)"
				declarationText = fmt.Sprintf("I certify that the goods described in this document qualify as originating goods under the rules of origin of the United States-Mexico-Canada Agreement (USMCA). The information contained on this document is true and accurate, and I assume the responsibility for proving such representations. (Origin Criterion: %s).", criterion)
			case "EU_REX":
				treatyName = "EU REX / GSP Statement on Origin"
				declarationText = fmt.Sprintf("The exporter of the products covered by this document (Customs Authorization / REX No: %s) declares that, except where otherwise clearly indicated, these products are of %s preferential origin according to the rules of origin of the European Union, and that the origin criterion met is %s.", authNo, originCtry, criterion)
			case "UK_TCA":
				treatyName = "UK-EU TCA Statement on Origin"
				declarationText = fmt.Sprintf("The exporter of the products covered by this document (Exporter Reference No: %s) declares that, except where otherwise clearly indicated, these products are of %s preferential origin under the UK-EU Trade and Cooperation Agreement.", authNo, originCtry)
			case "RCEP":
				treatyName = "RCEP Declaration of Origin"
				declarationText = fmt.Sprintf("The exporter of the products covered by this document (Approved Exporter No: %s) declares that, except where otherwise clearly indicated, these products satisfy the requirements to be RCEP originating goods.", authNo)
			case "INDIA_UAE_CEPA":
				treatyName = "India-UAE CEPA Origin Declaration"
				declarationText = fmt.Sprintf("The exporter of the products covered by this document (DGFT/Customs Authorization No: %s) declares that, except where otherwise clearly indicated, these products meet the rules of origin under the India-UAE Comprehensive Economic Partnership Agreement.", authNo)
			case "CUSTOM":
				treatyName = "Custom Statutory Origin Declaration"
				if customText := extraData["fta_custom_text"]; customText != "" {
					declarationText = customText
				} else {
					declarationText = "The exporter of the goods covered by this document declares that these products qualify as originating under applicable Free Trade Agreement rules of origin."
				}
			default:
				treatyName = "Preferential Origin Declaration"
				declarationText = fmt.Sprintf("The exporter of the products covered by this document (Auth No: %s) declares that these products are of %s preferential origin.", authNo, originCtry)
			}

			docData["fta_treaty_name"] = treatyName
			docData["fta_declaration_text"] = declarationText
		}

	return docData, userMustFill
}

func (g *CommercialInvoiceGenerator) Validate(ctx *GenerationContext) []models.ValidationError {
	errors := ValidateCommon(ctx.Product, ctx.Lead, ctx.FirmProfile)

	addErr := func(field, curr, fixLoc, msg string) {
		errors = append(errors, models.ValidationError{
			FieldName:    field,
			CurrentValue: curr,
			FixLocation:  fixLoc,
			Message:      msg,
		})
	}

	if ctx.DocType == "CommercialInvoice" {
		if v := ctx.ExtraData["bl_number"]; v == "" {
			addErr("BL Number", "", "Form Input", "Cannot be empty")
		}
		if v := ctx.ExtraData["bl_date"]; v == "" {
			addErr("BL Date", "", "Form Input", "Must be a valid date")
		}
		if v := ctx.ExtraData["vessel_name"]; v == "" {
			addErr("Vessel Name", "", "Form Input", "Cannot be empty")
		}
		if v := ctx.ExtraData["actual_ship_date"]; v == "" {
			addErr("Actual Ship Date", "", "Form Input", "Must be a valid date")
		}
	} else if ctx.DocType == "PackingList" {
		validQty := ctx.Metrics.DeclaredQty > 0 || (ctx.Shipment != nil && (ctx.Shipment.ShipmentQty > 0 || ctx.Shipment.NetWeight > 0)) || ctx.Product.EstimatedQty > 0
		if !validQty {
			addErr("Quantity", "0", "Shipment → Quantity", "Must be greater than 0")
		}
		if ctx.Metrics.DeclaredUnit == "" && ctx.Product.EstimatedQtyUnit == "" {
			addErr("Quantity Unit", "", "Deal → Unit", "Cannot be empty")
		}
		hasContainers := len(ctx.Metrics.Containers) > 0
		if ctx.Shipment != nil && len(ctx.Shipment.Containers) > 0 {
			hasContainers = true
		} else if ctx.Shipment != nil && len(ctx.Shipment.ContainersData) > 0 {
			var conts []interface{}
			if err := json.Unmarshal(ctx.Shipment.ContainersData, &conts); err == nil && len(conts) > 0 {
				hasContainers = true
			}
		} else if len(ctx.Product.ContainersData) > 0 {
			var conts []interface{}
			if err := json.Unmarshal(ctx.Product.ContainersData, &conts); err == nil && len(conts) > 0 {
				hasContainers = true
			}
		}

		if !hasContainers {
			containerNo := ctx.Product.ContainerNumber
			sealNo := ctx.Product.SealNo
			if ctx.Shipment != nil && len(ctx.Shipment.ContainersData) > 0 {
				var conts []map[string]interface{}
				if err := json.Unmarshal(ctx.Shipment.ContainersData, &conts); err == nil && len(conts) > 0 {
					if no, ok := conts[0]["container_no"].(string); ok && no != "" {
						containerNo = no
					}
					if seal, ok := conts[0]["seal_no"].(string); ok && seal != "" {
						sealNo = seal
					}
				}
			}
			if containerNo == "" {
				addErr("Container Number", "", "Deal → Shipment Details", "Please add at least one container")
			}
			
			if sealNo == "" {
				addErr("Seal Number", "", "Deal → Shipment Details", "Please add seal number")
			}
			
			grossWeight := ctx.Product.GrossWeight
			if ctx.Shipment != nil && ctx.Shipment.GrossWeight > 0 { grossWeight = ctx.Shipment.GrossWeight }
			if grossWeight <= 0 {
				addErr("Gross Weight", "", "Deal → Shipment Details", "Please add gross weight")
			}
			
			netWeight := ctx.Product.NetWeight
			if ctx.Shipment != nil && ctx.Shipment.NetWeight > 0 { netWeight = ctx.Shipment.NetWeight }
			if netWeight <= 0 {
				addErr("Net Weight", "", "Deal → Shipment Details", "Please add net weight")
			}
			
			totalPackages := ctx.Product.TotalPackages
			if ctx.Shipment != nil && ctx.Shipment.TotalPackages > 0 { totalPackages = ctx.Shipment.TotalPackages }
			if totalPackages <= 0 {
				addErr("Number of Packages", "", "Deal → Shipment Details", "Please add number of packages")
			}
			
			transportMode := ctx.Product.TransportMode
			if ctx.Shipment != nil && ctx.Shipment.TransportMode != "" { transportMode = ctx.Shipment.TransportMode }
			if transportMode == "" {
				addErr("Transport Mode", "", "Deal → Shipment Details", "Please specify transport mode")
			}
		}
	} else if ctx.DocType == "CertificateOfOrigin" {
		if ctx.Product.OriginCountry == "" {
			addErr("Origin Country", "", "Deal → Origin Country", "Cannot be empty")
		}
	}

	return errors
}
