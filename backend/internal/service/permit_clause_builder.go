package service

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"exim-backend/internal/compliance"
	"exim-backend/internal/models"
)

// DocumentPermitsSummary holds formatted regulatory license/permit strings ready for export documents.
type DocumentPermitsSummary struct {
	SellerPermits      string
	ImporterPermits    string
	DealCertPermits    string
	PreferentialCOORef string
	CombinedClause     string
}

// ResolveDocumentPermits merges Deal CategoryData (with fallback to FirmProfile.SectorLicenses for blank
// eligible exporter fields) against SchemaBuilder scope metadata in O(K log K) deterministic order.
func ResolveDocumentPermits(product *models.LeadProduct, firm *models.FirmProfile, sb *compliance.SchemaBuilder) DocumentPermitsSummary {
	if product == nil || sb == nil {
		return DocumentPermitsSummary{}
	}

	var catMap map[string]interface{}
	if len(product.CategoryData) > 0 {
		_ = json.Unmarshal(product.CategoryData, &catMap)
	}
	var firmLicenses map[string]string
	if firm != nil && len(firm.SectorLicenses) > 0 {
		_ = json.Unmarshal(firm.SectorLicenses, &firmLicenses)
	}

	firmCountry := ""
	if firm != nil {
		firmCountry = sb.NormalizeCountry(firm.FirmCountry)
	}
	originCountry := sb.NormalizeCountry(product.OriginCountry)
	if originCountry == "" {
		originCountry = firmCountry
	}
	dispatchCountry := compliance.ResolveEffectiveDispatchCountry(product.DispatchCountry, product.LoadingPort, originCountry, firmCountry)
	destCountry := sb.NormalizeCountry(product.DestinationCountry)

	uiSchema := sb.BuildSchemaWithDispatch(product.HsCode, originCountry, dispatchCountry, destCountry)
	props, ok := uiSchema["properties"].(map[string]interface{})
	if !ok || len(props) == 0 {
		return DocumentPermitsSummary{}
	}
	effectiveOrigin, effectiveDispatch := schemaMetaCountries(uiSchema)

	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}
	sort.Strings(keys) // Deterministic ordering across runs & PDF renders

	var sellerParts, importerParts, certParts []string
	var cooRef string

	for _, key := range keys {
		defMap, ok := props[key].(map[string]interface{})
		if !ok {
			continue
		}
		scope, _ := defMap["scope"].(string)
		if scope == "" || scope == "commodity" {
			continue
		}

		val := ""
		if catMap != nil {
			if raw, exists := catMap[key]; exists && raw != nil {
				v := strings.TrimSpace(fmt.Sprint(raw))
				if v != "" && v != "<nil>" {
					val = v
				}
			}
		}
		if val == "" {
			if eligible, _ := defMap["firm_default_eligible"].(bool); eligible && firmLicenses != nil {
				storageKey, fieldCountry := resolveFieldOwnership(key, defMap, effectiveOrigin, effectiveDispatch)
				if firmCountry == "" || fieldCountry == "" || firmCountry == fieldCountry {
					val = strings.TrimSpace(firmLicenses[storageKey])
				}
			}
		}
		if val == "" {
			continue
		}

		label, _ := defMap["label"].(string)
		if label == "" {
			label = key
		}
		entry := fmt.Sprintf("%s: %s", label, val)

		switch scope {
		case "exporter":
			sellerParts = append(sellerParts, entry)
		case "importer":
			importerParts = append(importerParts, entry)
		case "deal_cert":
			if key == "cepa_coo_reference" || key == "preferential_coo_ref" {
				cooRef = val
			} else {
				certParts = append(certParts, entry)
			}
		}
	}

	sellerStr := strings.Join(sellerParts, " • ")
	importerStr := strings.Join(importerParts, " • ")
	certStr := strings.Join(certParts, " • ")

	var all []string
	if sellerStr != "" {
		all = append(all, sellerStr)
	}
	if importerStr != "" {
		all = append(all, importerStr)
	}
	if certStr != "" {
		all = append(all, certStr)
	}
	if cooRef != "" {
		all = append(all, "Preferential COO Ref: "+cooRef)
	}

	return DocumentPermitsSummary{
		SellerPermits:      sellerStr,
		ImporterPermits:    importerStr,
		DealCertPermits:    certStr,
		PreferentialCOORef: cooRef,
		CombinedClause:     strings.Join(all, " | "),
	}
}
