package service

import (
	"encoding/json"
	"fmt"
	"strings"

	"exim-backend/internal/cargo"
	"exim-backend/internal/models"

	"gorm.io/gorm"
)

// ContinuationColumnLabels defines HS-tailored column headers for Continuation Sheets.
type ContinuationColumnLabels struct {
	Title        string `json:"title"`
	PrimaryCol   string `json:"primary_col"`
	SecondaryCol string `json:"secondary_col"`
	GroupCol     string `json:"group_col"`
	NotesCol     string `json:"notes_col"`
	UnitLabel    string `json:"unit_label"`
}

// ContinuationBundle holds SSOT continuation pages or linked PDF annex metadata for a single shipment document.
type ContinuationBundle struct {
	IncludeAnnex  bool
	TotalItems    int
	Cols          ContinuationColumnLabels
	Pages         []cargo.TraceabilityContinuationPage
	AnnexPDFPath  string
	AnnexFileName string
	ManifestDocID uint
}

// ContinuationColumnLabelsForHS maps an HS prefix to localized continuation table headings in O(1) time
// strictly from the embedded canonical HS catalog JSON.
func ContinuationColumnLabelsForHS(hsCode string) ContinuationColumnLabels {
	cols := cargo.ResolveCatalogColumnsForHS(hsCode)
	return ContinuationColumnLabels{
		Title:        cols.Title,
		PrimaryCol:   cols.PrimaryCol,
		SecondaryCol: cols.SecondaryCol,
		GroupCol:     cols.GroupCol,
		NotesCol:     cols.NotesCol,
		UnitLabel:    cols.UnitLabel,
	}
}

func parseIncludeAnnexToggle(docType string, rawData map[string]interface{}) bool {
	if rawData != nil {
		if v, exists := rawData["include_traceability_annex"]; exists && v != nil {
			switch b := v.(type) {
			case bool:
				return b
			case string:
				low := strings.ToLower(strings.TrimSpace(b))
				if low == "true" || low == "1" || low == "yes" {
					return true
				}
				if low == "false" || low == "0" || low == "no" {
					return false
				}
			}
		}
	}
	// Default: PackingList prints Continuation Sheets / Annex automatically; CommercialInvoice is opt-in per UCP 600.
	return docType == "PackingList"
}

// ResolveShipmentContinuationBundle builds Continuation Pages or locates an attached signed PDF annex
// strictly from the single authoritative Shipment + ProductDocument SSOT in the database.
func ResolveShipmentContinuationBundle(
	db *gorm.DB,
	product *models.LeadProduct,
	shipment *models.Shipment,
	docType string,
	rawData map[string]interface{},
) ContinuationBundle {
	if docType != "PackingList" && docType != "CommercialInvoice" {
		return ContinuationBundle{}
	}
	include := parseIncludeAnnexToggle(docType, rawData)
	hs := ""
	if product != nil {
		hs = product.HsCode
	} else if rawData != nil {
		hs = strVal(rawData, "hs_code")
	}
	cols := ContinuationColumnLabelsForHS(hs)
	if !include {
		return ContinuationBundle{IncludeAnnex: false, Cols: cols}
	}

	// Resolve shipment from DB if caller didn't pass an instance
	if shipment == nil && db != nil && rawData != nil {
		var shipID uint
		if sidStr := strVal(rawData, "shipment_id"); sidStr != "" {
			var parsed uint
			_, _ = fmt.Sscanf(sidStr, "%d", &parsed)
			shipID = parsed
		}
		if shipID > 0 {
			var loaded models.Shipment
			if err := db.Where("id = ?", shipID).First(&loaded).Error; err == nil {
				shipment = &loaded
			}
		} else if product != nil && product.ID > 0 {
			var loaded models.Shipment
			if err := db.Where("product_id = ?", product.ID).Order("shipment_seq ASC, id ASC").First(&loaded).Error; err == nil {
				shipment = &loaded
			}
		}
	}
	if shipment == nil {
		return ContinuationBundle{IncludeAnnex: true, Cols: cols}
	}

	var meta cargo.TraceabilityMeta
	if len(shipment.TraceabilityMeta) > 0 && string(shipment.TraceabilityMeta) != "null" {
		_ = json.Unmarshal(shipment.TraceabilityMeta, &meta)
	}

	var manifestDoc models.ProductDocument
	if db != nil {
		if meta.ManifestDocID > 0 {
			_ = db.Where("id = ?", meta.ManifestDocID).First(&manifestDoc).Error
		}
		if manifestDoc.ID == 0 && product != nil && product.ID > 0 {
			_ = db.Where("product_id = ? AND shipment_id = ? AND doc_slot IN ?", product.ID, shipment.ID, []string{"id_manifest", "health_cert"}).
				Order("CASE WHEN doc_slot = 'id_manifest' THEN 0 ELSE 1 END, id DESC").
				First(&manifestDoc).Error
		}
	}

	var rows []cargo.TraceabilityManifestRow
	if manifestDoc.ID > 0 && len(manifestDoc.ExtractedData) > 0 {
		var ext struct {
			ManifestRows []cargo.TraceabilityManifestRow `json:"manifest_rows"`
		}
		if err := json.Unmarshal(manifestDoc.ExtractedData, &ext); err == nil && len(ext.ManifestRows) > 0 {
			rows = ext.ManifestRows
		}
	}

	var annexPDFPath, annexFileName string
	if manifestDoc.ID > 0 && strings.HasSuffix(strings.ToLower(strings.TrimSpace(manifestDoc.FilePath)), ".pdf") {
		annexPDFPath = manifestDoc.FilePath
		annexFileName = manifestDoc.FileName
	}

	// Only auto-expand sequential range strings into multi-page continuation tables for unit-serialized cargo
	// (Live Animals HS 01, Electronics HS 84-85, Coils HS 72-83). Bulk Lot cargo (Rice, Wheat, Food, Pharma)
	// prints its Lot code on Page 1 unless an explicit CSV/XLSX manifest or PDF annex was uploaded.
	profile := cargo.TraceabilityConfigForHS(hs)
	if len(rows) == 0 && annexPDFPath == "" && strings.TrimSpace(shipment.TraceabilityRef) != "" && profile.TrackingTier == cargo.TrackingTierSerial {
		if expanded, err := cargo.ExpandRangeToManifestRows(shipment.TraceabilityRef, 5000); err == nil && len(expanded) > 0 {
			rows = expanded
		}
	}

	var pages []cargo.TraceabilityContinuationPage
	if len(rows) > 0 {
		pages = cargo.BuildContinuationPages(rows, cargo.DefaultRowsPerSheet)
	}

	return ContinuationBundle{
		IncludeAnnex:  true,
		TotalItems:    len(rows),
		Cols:          cols,
		Pages:         pages,
		AnnexPDFPath:  annexPDFPath,
		AnnexFileName: annexFileName,
		ManifestDocID: manifestDoc.ID,
	}
}

// ApplyContinuationBundleToDocData writes resolved SSOT continuation metadata cleanly onto docData.
func ApplyContinuationBundleToDocData(docData map[string]interface{}, product *models.LeadProduct, shipment *models.Shipment, bundle ContinuationBundle) {
	if docData == nil {
		return
	}
	docData["include_traceability_annex"] = bundle.IncludeAnnex
	docData["traceability_cols"] = bundle.Cols
	docData["traceability_total_items"] = bundle.TotalItems
	if bundle.ManifestDocID > 0 {
		docData["traceability_manifest_doc_id"] = bundle.ManifestDocID
	}
	if len(bundle.Pages) > 0 {
		docData["continuation_pages"] = bundle.Pages
	} else {
		delete(docData, "continuation_pages")
	}
	if bundle.AnnexPDFPath != "" {
		docData["traceability_annex_pdf_path"] = bundle.AnnexPDFPath
		docData["traceability_annex_pdf_name"] = bundle.AnnexFileName
	} else {
		delete(docData, "traceability_annex_pdf_path")
		delete(docData, "traceability_annex_pdf_name")
	}

	// Update Page 1 clause to reflect exact annex page count or attached PDF filename cleanly
	if bundle.IncludeAnnex && shipment != nil {
		hs := ""
		if product != nil {
			hs = product.HsCode
		}
		profile := cargo.TraceabilityConfigForHS(hs)
		ref := strVal(docData, "traceability_ref")
		if len(bundle.Pages) > 0 {
			lastDisplay := bundle.Pages[len(bundle.Pages)-1].DisplayPage
			pageRange := fmt.Sprintf("Page 2–%d", lastDisplay)
			if lastDisplay == 2 {
				pageRange = "Page 2"
			}
			if ref != "" {
				docData["traceability_clause"] = fmt.Sprintf("%s: %s (%d %s) — See Attached Continuation Sheets (%s)", profile.DocumentLabel, ref, bundle.TotalItems, profile.SingularUnit, pageRange)
			} else {
				docData["traceability_clause"] = fmt.Sprintf("%s: %d %s — See Attached Continuation Sheets (%s)", profile.DocumentLabel, bundle.TotalItems, profile.SingularUnit, pageRange)
			}
		} else if bundle.AnnexFileName != "" {
			if ref != "" {
				docData["traceability_clause"] = fmt.Sprintf("%s: %s — As per Attached Annex (%s)", profile.DocumentLabel, ref, bundle.AnnexFileName)
			} else {
				docData["traceability_clause"] = fmt.Sprintf("%s: As per Attached Annex (%s)", profile.DocumentLabel, bundle.AnnexFileName)
			}
		}
	}
}
