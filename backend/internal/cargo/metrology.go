package cargo

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"exim-backend/internal/models"
)

// Unit Conversion Constants (Base SI = Kilograms)
var unitMultiplierToKg = map[string]float64{
	"KG":      1.0,
	"KGS":     1.0,
	"MT":      1000.0,
	"METRIC TON": 1000.0,
	"TON":     1000.0,
	"TONS":    1000.0,
	"T":       1000.0,
	"LBS":     0.45359237,
	"LB":      0.45359237,
	"POUND":   0.45359237,
	"POUNDS":  0.45359237,
	"G":       0.001,
	"GRAM":    0.001,
	"GRAMS":   0.001,
	"QUINTAL": 100.0,
}

// Standard ISO Container Tare Weights (KG)
var standardContainerTareKg = map[string]float64{
	"20GP":          2200.0,
	"20FT":          2200.0,
	"20' STANDARD":  2200.0,
	"20 STANDARD":   2200.0,
	"40GP":          3750.0,
	"40FT":          3750.0,
	"40' STANDARD":  3750.0,
	"40 STANDARD":   3750.0,
	"40HC":          3900.0,
	"40' HIGH CUBE": 3900.0,
	"40 HIGH CUBE":  3900.0,
	"45HC":          4800.0,
	"45' HIGH CUBE": 4800.0,
	"REEFER":        4500.0,
}

// Maximum Permissible Gross Mass per ISO 668 (KG)
var maxPermissibleGrossKg = map[string]float64{
	"20GP":          30480.0,
	"20FT":          30480.0,
	"20' STANDARD":  30480.0,
	"40GP":          32500.0,
	"40FT":          32500.0,
	"40' STANDARD":  32500.0,
	"40HC":          32500.0,
	"40' HIGH CUBE": 32500.0,
	"45HC":          34000.0,
}

// ContainerScheduleItem models a single container in a multi-container consignment
type ContainerScheduleItem struct {
	Index              int     `json:"index"`
	ContainerNo        string  `json:"container_no"`
	SealNo             string  `json:"seal_no"`
	EquipmentType      string  `json:"equipment_type"`
	IsoType            string  `json:"iso_type"`
	TareWeightKg       float64 `json:"tare_weight_kg"`
	TareWeightLbs      float64 `json:"tare_weight_lbs"`
	CargoNetKg         float64 `json:"cargo_net_kg"`
	CargoNetLbs        float64 `json:"cargo_net_lbs"`
	CargoGrossKg       float64 `json:"cargo_gross_kg"`
	CargoGrossLbs      float64 `json:"cargo_gross_lbs"`
	VgmKg              float64 `json:"vgm_kg"`
	VgmLbs             float64 `json:"vgm_lbs"`
	MaxGrossKg         float64 `json:"max_gross_kg"`
	PackageCount       int     `json:"package_count"`
	PackageType        string  `json:"package_type"`
	Cbm                float64 `json:"cbm"`
	Cft                float64 `json:"cft"`
	WeighingMethod     string  `json:"weighing_method"`
	WeighbridgeTicket  string  `json:"weighbridge_ticket"`
	WeighbridgeStation string  `json:"weighbridge_station"`
	IsOverweight       bool    `json:"is_overweight"`
	Status             string  `json:"status"` // "COMPLIANT" or "OVERWEIGHT"
}

// CargoLineItemEntry models an itemized product line item in a shipment
type CargoLineItemEntry struct {
	Index         int     `json:"index"`
	ContainerNo   string  `json:"container_no"`
	Description   string  `json:"description"`
	HsCode        string  `json:"hs_code"`
	ProductCode   string  `json:"product_code"`
	ShippingMarks string  `json:"shipping_marks"`
	Quantity      float64 `json:"quantity"`
	Unit          string  `json:"unit"`
	UnitPrice     float64 `json:"unit_price"`
	TotalPrice    float64 `json:"total_price"`
	NetWeightKg   float64 `json:"net_weight_kg"`
	GrossWeightKg float64 `json:"gross_weight_kg"`
	TotalPkgs     int     `json:"pkgs"`
	PackageType   string  `json:"pkg_type"`
	UnitsPerPkg   float64 `json:"units_per_pkg"`
	Cbm           float64 `json:"cbm"`
	Dimensions    string  `json:"dimensions"`
}

// ConsignmentMetrics provides a single source of truth for consignment math
type ConsignmentMetrics struct {
	// Consignment Identifiers
	ShipmentID   uint   `json:"shipment_id"`
	ShipmentSeq  int    `json:"shipment_seq"`
	ShipmentCode string `json:"shipment_code"`
	BlNumber     string `json:"bl_number"`

	// Quantities & Normalization
	DeclaredQty     float64 `json:"declared_qty"`
	DeclaredUnit    string  `json:"declared_unit"`
	NormalizedQtyKg float64 `json:"normalized_qty_kg"`
	NormalizedQtyMt float64 `json:"normalized_qty_mt"`

	// Weights (Base KG + Dual Display)
	TotalNetKg    float64 `json:"total_net_kg"`
	TotalNetMt    float64 `json:"total_net_mt"`
	TotalNetLbs   float64 `json:"total_net_lbs"`
	TotalGrossKg  float64 `json:"total_gross_kg"`
	TotalGrossMt  float64 `json:"total_gross_mt"`
	TotalGrossLbs float64 `json:"total_gross_lbs"`
	TotalTareKg   float64 `json:"total_tare_kg"`
	TotalTareLbs  float64 `json:"total_tare_lbs"`
	TotalVgmKg    float64 `json:"total_vgm_kg"`
	TotalVgmLbs   float64 `json:"total_vgm_lbs"`

	// Packaging & Volume
	TotalPackages int     `json:"total_packages"`
	PackageType   string  `json:"package_type"`
	TotalCbm      float64 `json:"total_cbm"`
	TotalCft      float64 `json:"total_cft"`

	// Financial Valuation (Strictly Scoped to Consignment Cargo)
	Currency       string  `json:"currency"`
	UnitPrice      float64 `json:"unit_price"`
	TotalValue     float64 `json:"total_value"`
	DepositPercent float64 `json:"deposit_percent"`
	DepositAmount  float64 `json:"deposit_amount"`
	BalancePercent float64 `json:"balance_percent"`
	BalanceAmount  float64 `json:"balance_amount"`

	// Formatted Display Strings
	ContainerSummary string `json:"container_summary"`
	QuantityWithUnit string `json:"quantity_with_unit"`
	NetWeightStr     string `json:"net_weight_str"`
	GrossWeightStr   string `json:"gross_weight_str"`
	TareWeightStr    string `json:"tare_weight_str"`
	TotalPackagesStr string `json:"total_packages_str"`
	TotalValueStr    string `json:"total_value_str"`

	// Multi-Container & Multi-Cargo Line Items
	Containers []ContainerScheduleItem `json:"containers"`
	LineItems  []CargoLineItemEntry    `json:"line_items"`
}

// NormalizeToKg converts any mass value to kilograms
func NormalizeToKg(val float64, unit string) float64 {
	clean := strings.ToUpper(strings.TrimSpace(unit))
	if mult, ok := unitMultiplierToKg[clean]; ok && mult > 0 {
		return val * mult
	}
	return val
}

// ConvertUnit converts a value from fromUnit to toUnit
func ConvertUnit(val float64, fromUnit, toUnit string) float64 {
	kg := NormalizeToKg(val, fromUnit)
	toClean := strings.ToUpper(strings.TrimSpace(toUnit))
	if mult, ok := unitMultiplierToKg[toClean]; ok && mult > 0 {
		return kg / mult
	}
	return kg
}

// ResolveConsignmentMetrics computes authoritative, mathematically consistent metrics
func ResolveConsignmentMetrics(product *models.LeadProduct, shipment *models.Shipment) ConsignmentMetrics {
	var m ConsignmentMetrics

	if product != nil {
		m.Currency = product.TargetCurrency
		m.UnitPrice = product.TargetPrice
		m.PackageType = product.PackageType
		if m.PackageType == "" {
			m.PackageType = product.PackagingType
		}
		m.DepositPercent = product.PaymentDepositPercent
		if m.DepositPercent > 0 && m.DepositPercent <= 100 {
			m.BalancePercent = 100.0 - m.DepositPercent
		}
	}
	if m.Currency == "" {
		m.Currency = "USD"
	}
	if m.PackageType == "" {
		m.PackageType = "Packages"
	}

	weightUnitForFormatting := "KG"

	// -------------------------------------------------------------
	// SCENARIO 1: SHIPMENT PROVIDED (Consignment Mode)
	// -------------------------------------------------------------
	if shipment != nil {
		m.ShipmentID = shipment.ID
		m.ShipmentSeq = shipment.ShipmentSeq
		m.ShipmentCode = shipment.ShipmentCode
		if m.ShipmentCode == "" && m.ShipmentSeq > 0 {
			m.ShipmentCode = models.FormatShipmentCode(m.ShipmentSeq)
		}
		m.BlNumber = shipment.BlNumber

		// Declared Weight Unit vs Commercial Qty Unit
		weightUnitForFormatting = strings.ToUpper(strings.TrimSpace(shipment.WeightUnit))
		if weightUnitForFormatting == "" && product != nil {
			weightUnitForFormatting = strings.ToUpper(strings.TrimSpace(product.WeightUnit))
			if weightUnitForFormatting == "" {
				weightUnitForFormatting = strings.ToUpper(strings.TrimSpace(product.EstimatedQtyUnit))
			}
		}
		if weightUnitForFormatting == "" {
			weightUnitForFormatting = "KG"
		}
		m.DeclaredUnit = weightUnitForFormatting
		// Preserve non-weight commercial units (Pieces, Units, Sets, Cartons, etc.) for qty display
		if product != nil && product.EstimatedQtyUnit != "" {
			estU := strings.ToUpper(strings.TrimSpace(product.EstimatedQtyUnit))
			if _, isWt := unitMultiplierToKg[estU]; !isWt {
				m.DeclaredUnit = estU
			}
		}

		if shipment.PackageType != "" {
			m.PackageType = shipment.PackageType
		}

		// 1. Resolve Multi-Cargo Line Items
		m.LineItems = resolveShipmentLineItems(product, shipment)

		if len(m.LineItems) > 0 {
			var sumNetKg, sumGrossKg, sumQty, sumVal, sumCbm float64
			var sumPkgs int

			for _, li := range m.LineItems {
				sumNetKg += li.NetWeightKg
				sumGrossKg += li.GrossWeightKg
				sumQty += li.Quantity
				sumVal += li.TotalPrice
				sumPkgs += li.TotalPkgs
				sumCbm += li.Cbm
			}

			m.TotalNetKg = sumNetKg
			m.TotalGrossKg = sumGrossKg
			m.TotalPackages = sumPkgs
			m.TotalCbm = sumCbm

			if shipment.ShipmentQty > 0 {
				m.DeclaredQty = shipment.ShipmentQty
				m.TotalValue = m.DeclaredQty * m.UnitPrice
			} else {
				m.DeclaredQty = sumQty
				m.TotalValue = sumVal
			}
		} else {
			// Single consignment fallback when line items not populated
			qty := shipment.ShipmentQty
			if qty <= 0 {
				qty = shipment.NetWeight
			}
			m.DeclaredQty = qty

			net := shipment.NetWeight
			if net <= 0 {
				net = qty
			}
			gross := shipment.GrossWeight
			if gross <= 0 {
				gross = net * 1.02 // default 2% tare allowance
			}

			m.TotalNetKg = NormalizeToKg(net, weightUnitForFormatting)
			m.TotalGrossKg = NormalizeToKg(gross, weightUnitForFormatting)
			m.TotalPackages = int(shipment.TotalPackages)
			m.TotalCbm = shipment.Cbm
			m.TotalValue = m.DeclaredQty * m.UnitPrice
		}

		// 2. Resolve Multi-Containers
		m.Containers = resolveShipmentContainers(product, shipment, m.TotalNetKg, m.TotalGrossKg, m.TotalPackages, m.TotalCbm, m.PackageType)

		// Aggregate tare and VGM across containers
		for _, c := range m.Containers {
			m.TotalTareKg += c.TareWeightKg
			m.TotalVgmKg += c.VgmKg
		}

		if m.TotalTareKg <= 0 {
			m.TotalTareKg = math.Max(0, m.TotalGrossKg-m.TotalNetKg)
		}
		if m.TotalVgmKg <= 0 {
			m.TotalVgmKg = m.TotalGrossKg + m.TotalTareKg
		}

	} else if product != nil {
		// -------------------------------------------------------------
		// SCENARIO 2: SHIPMENT IS NIL (Legacy Pre-Shipment Order Mode)
		// -------------------------------------------------------------
		m.DeclaredQty = product.EstimatedQty
		m.DeclaredUnit = strings.ToUpper(strings.TrimSpace(product.EstimatedQtyUnit))
		if m.DeclaredUnit == "" {
			m.DeclaredUnit = strings.ToUpper(strings.TrimSpace(product.WeightUnit))
		}
		if m.DeclaredUnit == "" {
			m.DeclaredUnit = "KG"
		}
		weightUnitForFormatting = strings.ToUpper(strings.TrimSpace(product.WeightUnit))
		if weightUnitForFormatting == "" {
			weightUnitForFormatting = m.DeclaredUnit
		}

		net := product.NetWeight
		if net <= 0 {
			net = product.EstimatedQty
		}
		gross := product.GrossWeight
		if gross <= 0 {
			gross = net * 1.02
		}

		m.TotalNetKg = NormalizeToKg(net, weightUnitForFormatting)
		m.TotalGrossKg = NormalizeToKg(gross, weightUnitForFormatting)
		m.TotalPackages = int(product.TotalPackages)
		m.TotalCbm = product.Cbm
		m.TotalValue = product.EstimatedQty * m.UnitPrice

		// Single virtual container if master product has container info
		if product.ContainerNumber != "" {
			tare := 3800.0
			vgm := m.TotalGrossKg + tare
			m.Containers = append(m.Containers, ContainerScheduleItem{
				Index:          1,
				ContainerNo:    product.ContainerNumber,
				SealNo:         product.SealNo,
				EquipmentType:  product.ContainerType,
				TareWeightKg:   tare,
				TareWeightLbs:  tare * 2.20462,
				CargoNetKg:     m.TotalNetKg,
				CargoNetLbs:    m.TotalNetKg * 2.20462,
				CargoGrossKg:   m.TotalGrossKg,
				CargoGrossLbs:  m.TotalGrossKg * 2.20462,
				VgmKg:          vgm,
				VgmLbs:         vgm * 2.20462,
				MaxGrossKg:     32500.0,
				PackageCount:   m.TotalPackages,
				PackageType:    m.PackageType,
				Cbm:            m.TotalCbm,
				Cft:            m.TotalCbm * 35.3147,
				WeighingMethod: "Method 2 — Calculation",
				Status:         "COMPLIANT",
			})
			m.TotalTareKg = tare
			m.TotalVgmKg = vgm
		}
	}

	// 3. Derived Dual Display Units
	m.NormalizedQtyKg = NormalizeToKg(m.DeclaredQty, m.DeclaredUnit)
	m.NormalizedQtyMt = m.NormalizedQtyKg / 1000.0

	m.TotalNetMt = m.TotalNetKg / 1000.0
	m.TotalNetLbs = m.TotalNetKg * 2.20462
	m.TotalGrossMt = m.TotalGrossKg / 1000.0
	m.TotalGrossLbs = m.TotalGrossKg * 2.20462
	m.TotalTareLbs = m.TotalTareKg * 2.20462
	m.TotalVgmLbs = m.TotalVgmKg * 2.20462
	m.TotalCft = m.TotalCbm * 35.3147

	// 4. Proportional Split TT Calculations
	if m.DepositPercent > 0 {
		m.DepositAmount = (m.DepositPercent / 100.0) * m.TotalValue
	}
	if m.BalancePercent > 0 {
		m.BalanceAmount = (m.BalancePercent / 100.0) * m.TotalValue
	} else if m.DepositPercent > 0 && m.DepositPercent < 100 {
		m.BalancePercent = 100.0 - m.DepositPercent
		m.BalanceAmount = m.TotalValue - m.DepositAmount
	}

	// 5. Container Summary String (e.g. "MSCU1111 / SL01, MSCU2222 / SL02")
	var contSummaries []string
	for _, c := range m.Containers {
		if c.ContainerNo != "" {
			if c.SealNo != "" {
				contSummaries = append(contSummaries, fmt.Sprintf("%s / %s", c.ContainerNo, c.SealNo))
			} else {
				contSummaries = append(contSummaries, c.ContainerNo)
			}
		}
	}
	m.ContainerSummary = strings.Join(contSummaries, ", ")

	// Formatted Display Strings
	m.QuantityWithUnit = fmt.Sprintf("%.2f %s", m.DeclaredQty, m.DeclaredUnit)

	unitUpper := strings.ToUpper(strings.TrimSpace(weightUnitForFormatting))
	switch unitUpper {
	case "MT", "TON", "TONS", "MTS":
		m.NetWeightStr = fmt.Sprintf("%.3f MT", m.TotalNetMt)
		m.GrossWeightStr = fmt.Sprintf("%.3f MT", m.TotalGrossMt)
		m.TareWeightStr = fmt.Sprintf("%.3f MT", m.TotalTareKg/1000.0)
	case "LBS", "LB":
		m.NetWeightStr = fmt.Sprintf("%.2f LBS", m.TotalNetLbs)
		m.GrossWeightStr = fmt.Sprintf("%.2f LBS", m.TotalGrossLbs)
		m.TareWeightStr = fmt.Sprintf("%.2f LBS", m.TotalTareLbs)
	default: // "KG" or package-based
		m.NetWeightStr = fmt.Sprintf("%.2f KG", m.TotalNetKg)
		m.GrossWeightStr = fmt.Sprintf("%.2f KG", m.TotalGrossKg)
		m.TareWeightStr = fmt.Sprintf("%.2f KG", m.TotalTareKg)
	}

	m.TotalPackagesStr = fmt.Sprintf("%d %s", m.TotalPackages, m.PackageType)
	m.TotalValueStr = fmt.Sprintf("%s %.2f", m.Currency, m.TotalValue)

	return m
}

// resolveShipmentLineItems extracts relational or JSONB line items
func resolveShipmentLineItems(product *models.LeadProduct, shipment *models.Shipment) []CargoLineItemEntry {
	var result []CargoLineItemEntry

	// Check relational LineItems first
	if len(shipment.LineItems) > 0 {
		for i, li := range shipment.LineItems {
			unit := li.Unit
			if unit == "" {
				unit = shipment.WeightUnit
			}
			if unit == "" && product != nil {
				unit = product.WeightUnit
			}
			if unit == "" {
				unit = "KG"
			}

			qty := li.Quantity
			if qty <= 0 {
				qty = li.NetWeight
			}
			unitPrice := 0.0
			if product != nil {
				unitPrice = product.TargetPrice
			}
			totalPrice := qty * unitPrice

			netKg := NormalizeToKg(li.NetWeight, unit)
			if netKg <= 0 {
				netKg = NormalizeToKg(qty, unit)
			}
			grossKg := NormalizeToKg(li.GrossWeight, unit)
			if grossKg <= 0 {
				grossKg = netKg * 1.02
			}

			pCode := li.HsCode
			if li.ShippingMarks != "" && !strings.Contains(li.ShippingMarks, " ") {
				pCode = li.ShippingMarks
			}

			result = append(result, CargoLineItemEntry{
				Index:         i + 1,
				ContainerNo:   li.ContainerNo,
				Description:   li.Description,
				HsCode:        li.HsCode,
				ProductCode:   pCode,
				ShippingMarks: li.ShippingMarks,
				Quantity:      qty,
				Unit:          unit,
				UnitPrice:     unitPrice,
				TotalPrice:    totalPrice,
				NetWeightKg:   netKg,
				GrossWeightKg: grossKg,
				TotalPkgs:     li.TotalPkgs,
				PackageType:   li.PackageType,
				UnitsPerPkg:   li.UnitsPerPkg,
				Cbm:           li.Cbm,
				Dimensions:    li.Dimensions,
			})
		}
		return result
	}

	// Fallback to JSONB LineItemsData if relational empty
	var jsonBytes []byte
	if product != nil && len(product.LineItemsData) > 0 {
		jsonBytes = product.LineItemsData
	}

	if len(jsonBytes) > 0 {
		var rawItems []map[string]interface{}
		if err := json.Unmarshal(jsonBytes, &rawItems); err == nil && len(rawItems) > 0 {
			for i, raw := range rawItems {
				desc, _ := raw["description"].(string)
				hs, _ := raw["hs_code"].(string)
				cNo, _ := raw["container_no"].(string)
				marks, _ := raw["shipping_marks"].(string)
				pType, _ := raw["pkg_type"].(string)

				qty := parseJsonFloat(raw["quantity"])
				net := parseJsonFloat(raw["net_weight"])
				gross := parseJsonFloat(raw["gross_weight"])
				pkgs := int(parseJsonFloat(raw["pkgs"]))
				cbm := parseJsonFloat(raw["cbm"])

				if qty <= 0 {
					qty = net
				}
				unitPrice := 0.0
				if product != nil {
					unitPrice = product.TargetPrice
				}
				totalPrice := qty * unitPrice

				netKg := NormalizeToKg(net, "KG")
				if netKg <= 0 {
					netKg = NormalizeToKg(qty, "KG")
				}
				grossKg := NormalizeToKg(gross, "KG")
				if grossKg <= 0 {
					grossKg = netKg * 1.02
				}

				result = append(result, CargoLineItemEntry{
					Index:         i + 1,
					ContainerNo:   cNo,
					Description:   desc,
					HsCode:        hs,
					ProductCode:   hs,
					ShippingMarks: marks,
					Quantity:      qty,
					Unit:          "KG",
					UnitPrice:     unitPrice,
					TotalPrice:    totalPrice,
					NetWeightKg:   netKg,
					GrossWeightKg: grossKg,
					TotalPkgs:     pkgs,
					PackageType:   pType,
					Cbm:           cbm,
				})
			}
		}
	}

	return result
}

// resolveShipmentContainers extracts relational or JSONB containers
func resolveShipmentContainers(product *models.LeadProduct, shipment *models.Shipment, totalNetKg, totalGrossKg float64, totalPackages int, totalCbm float64, packageType string) []ContainerScheduleItem {
	var list []ContainerScheduleItem

	sealNo := ""
	if product != nil {
		sealNo = product.SealNo
	}

	// 1. Relational Containers
	if len(shipment.Containers) > 0 {
		num := float64(len(shipment.Containers))
		for i, sc := range shipment.Containers {
			contType := strings.ToUpper(strings.TrimSpace(sc.EquipmentType))
			tare := resolveDefaultTare(contType)
			netKg := totalNetKg / num
			grossKg := totalGrossKg / num
			vgm := grossKg + tare

			maxGross := resolveMaxGross(contType)
			isOver := vgm > maxGross
			status := "COMPLIANT"
			if isOver {
				status = "OVERWEIGHT"
			}

			pkgCount := int(math.Round(float64(totalPackages) / num))
			cbm := totalCbm / num

			list = append(list, ContainerScheduleItem{
				Index:              i + 1,
				ContainerNo:        sc.ContainerNo,
				SealNo:             sealNo,
				EquipmentType:      sc.EquipmentType,
				TareWeightKg:       tare,
				TareWeightLbs:      tare * 2.20462,
				CargoNetKg:         netKg,
				CargoNetLbs:        netKg * 2.20462,
				CargoGrossKg:       grossKg,
				CargoGrossLbs:      grossKg * 2.20462,
				VgmKg:              vgm,
				VgmLbs:             vgm * 2.20462,
				MaxGrossKg:         maxGross,
				PackageCount:       pkgCount,
				PackageType:        packageType,
				Cbm:                cbm,
				Cft:                cbm * 35.3147,
				WeighingMethod:     shipment.VGMMethod,
				WeighbridgeTicket:  "SCALE-TICKET-AUTO",
				WeighbridgeStation: "Certified Weighbridge",
				IsOverweight:       isOver,
				Status:             status,
			})
		}
		return list
	}

	// 2. JSONB ContainersData fallback
	if len(shipment.ContainersData) > 0 {
		var rawConts []map[string]interface{}
		if err := json.Unmarshal(shipment.ContainersData, &rawConts); err == nil && len(rawConts) > 0 {
			num := float64(len(rawConts))
			for i, rc := range rawConts {
				cNo, _ := rc["container_no"].(string)
				sNo, _ := rc["seal_no"].(string)
				cType, _ := rc["container_type"].(string)
				if cType == "" {
					cType = "40' Standard FCL"
				}

				tare := parseJsonFloat(rc["tare_weight"])
				if tare <= 0 {
					tare = resolveDefaultTare(strings.ToUpper(cType))
				}

				netKg := parseJsonFloat(rc["net_weight"])
				if netKg <= 0 {
					netKg = totalNetKg / num
				} else {
					netKg = NormalizeToKg(netKg, "KG")
				}

				grossKg := parseJsonFloat(rc["gross_weight"])
				if grossKg <= 0 {
					grossKg = totalGrossKg / num
				} else {
					grossKg = NormalizeToKg(grossKg, "KG")
				}

				vgm := grossKg + tare
				maxGross := resolveMaxGross(strings.ToUpper(cType))
				isOver := vgm > maxGross
				status := "COMPLIANT"
				if isOver {
					status = "OVERWEIGHT"
				}

				pkgCount := int(parseJsonFloat(rc["pkgs"]))
				if pkgCount <= 0 {
					pkgCount = int(math.Round(float64(totalPackages) / num))
				}
				cbm := parseJsonFloat(rc["cbm"])
				if cbm <= 0 {
					cbm = totalCbm / num
				}

				ticket, _ := rc["scale_ticket"].(string)
				station, _ := rc["weighbridge_name"].(string)

				list = append(list, ContainerScheduleItem{
					Index:              i + 1,
					ContainerNo:        cNo,
					SealNo:             sNo,
					EquipmentType:      cType,
					TareWeightKg:       tare,
					TareWeightLbs:      tare * 2.20462,
					CargoNetKg:         netKg,
					CargoNetLbs:        netKg * 2.20462,
					CargoGrossKg:       grossKg,
					CargoGrossLbs:      grossKg * 2.20462,
					VgmKg:              vgm,
					VgmLbs:             vgm * 2.20462,
					MaxGrossKg:         maxGross,
					PackageCount:       pkgCount,
					PackageType:        packageType,
					Cbm:                cbm,
					Cft:                cbm * 35.3147,
					WeighingMethod:     shipment.VGMMethod,
					WeighbridgeTicket:  ticket,
					WeighbridgeStation: station,
					IsOverweight:       isOver,
					Status:             status,
				})
			}
			return list
		}
	}

	// 3. Single Container from shipment header fields if available
	cNo := shipment.ContainerType
	if cNo == "" && shipment.BlNumber != "" {
		cNo = "B/L Ref: " + shipment.BlNumber
	}
	if cNo != "" {
		tare := 3800.0
		vgm := totalGrossKg + tare
		list = append(list, ContainerScheduleItem{
			Index:              1,
			ContainerNo:        cNo,
			SealNo:             sealNo,
			EquipmentType:      "40' Standard FCL",
			TareWeightKg:       tare,
			TareWeightLbs:      tare * 2.20462,
			CargoNetKg:         totalNetKg,
			CargoNetLbs:        totalNetKg * 2.20462,
			CargoGrossKg:       totalGrossKg,
			CargoGrossLbs:      totalGrossKg * 2.20462,
			VgmKg:              vgm,
			VgmLbs:             vgm * 2.20462,
			MaxGrossKg:         32500.0,
			PackageCount:       totalPackages,
			PackageType:        packageType,
			Cbm:                totalCbm,
			Cft:                totalCbm * 35.3147,
			WeighingMethod:     shipment.VGMMethod,
			WeighbridgeTicket:  "SCALE-TICKET-AUTO",
			WeighbridgeStation: "Port Weighbridge",
			Status:             "COMPLIANT",
		})
	}

	return list
}

func resolveDefaultTare(contType string) float64 {
	for k, tare := range standardContainerTareKg {
		if strings.Contains(contType, k) {
			return tare
		}
	}
	return 3800.0 // 40' standard default
}

func resolveMaxGross(contType string) float64 {
	for k, max := range maxPermissibleGrossKg {
		if strings.Contains(contType, k) {
			return max
		}
	}
	return 32500.0
}

func parseJsonFloat(v interface{}) float64 {
	if v == nil {
		return 0
	}
	switch val := v.(type) {
	case float64:
		return val
	case float32:
		return float64(val)
	case int:
		return float64(val)
	case int64:
		return float64(val)
	case string:
		f, _ := strconv.ParseFloat(val, 64)
		return f
	}
	return 0
}
