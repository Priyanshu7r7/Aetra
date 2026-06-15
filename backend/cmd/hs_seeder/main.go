package main

import (
	"encoding/json"
	"fmt"
	"log"

	"exim-backend/internal/config"
	"exim-backend/internal/database"
	"exim-backend/internal/models"

	"gorm.io/datatypes"
)

func main() {
	cfg := config.Load()
	db := database.Connect(cfg)

	log.Println("Starting Real-World HS Code Universal Seeder...")

	// Clear existing archetypes to ensure new schema applies cleanly
	db.Migrator().DropTable(&models.ProductArchetype{})
	db.AutoMigrate(&models.ProductArchetype{})

	chapterNames := map[int]string{
		1: "Live animals", 2: "Meat and edible meat offal", 3: "Fish and crustaceans", 4: "Dairy produce; birds' eggs; natural honey", 5: "Products of animal origin",
		6: "Live trees and other plants", 7: "Edible vegetables and certain roots", 8: "Edible fruit and nuts", 9: "Coffee, tea, maté and spices", 10: "Cereals",
		11: "Products of the milling industry", 12: "Oil seeds and oleaginous fruits", 13: "Lac; gums, resins and other vegetable saps", 14: "Vegetable plaiting materials",
		15: "Animal or vegetable fats and oils",
		16: "Preparations of meat, of fish", 17: "Sugars and sugar confectionery", 18: "Cocoa and cocoa preparations", 19: "Preparations of cereals, flour, starch or milk", 20: "Preparations of vegetables, fruit, nuts", 21: "Miscellaneous edible preparations", 22: "Beverages, spirits and vinegar", 23: "Residues and waste from the food industries", 24: "Tobacco and manufactured tobacco substitutes",
		25: "Salt; sulphur; earths and stone", 26: "Ores, slag and ash", 27: "Mineral fuels, mineral oils",
		28: "Inorganic chemicals", 29: "Organic chemicals", 30: "Pharmaceutical products", 31: "Fertilisers", 32: "Tanning or dyeing extracts; dyes, pigments", 33: "Essential oils and resinoids; perfumery", 34: "Soap, organic surface-active agents, washing preparations", 35: "Albuminoidal substances; modified starches; glues", 36: "Explosives; pyrotechnic products; matches", 37: "Photographic or cinematographic goods", 38: "Miscellaneous chemical products",
		39: "Plastics and articles thereof", 40: "Rubber and articles thereof",
		41: "Raw hides and skins (other than furskins) and leather", 42: "Articles of leather; saddlery and harness", 43: "Furskins and artificial fur; manufactures thereof",
		44: "Wood and articles of wood; wood charcoal", 45: "Cork and articles of cork", 46: "Manufactures of straw, of esparto",
		47: "Pulp of wood or of other fibrous cellulosic material", 48: "Paper and paperboard", 49: "Printed books, newspapers, pictures",
		50: "Silk", 51: "Wool, fine or coarse animal hair", 52: "Cotton", 53: "Other vegetable textile fibres", 54: "Man-made filaments", 55: "Man-made staple fibres", 56: "Wadding, felt and nonwovens", 57: "Carpets and other textile floor coverings", 58: "Special woven fabrics; tufted textile fabrics", 59: "Impregnated, coated, covered or laminated textile fabrics", 60: "Knitted or crocheted fabrics", 61: "Articles of apparel and clothing accessories, knitted or crocheted", 62: "Articles of apparel and clothing accessories, not knitted or crocheted", 63: "Other made up textile articles; sets; worn clothing",
		64: "Footwear, gaiters and the like", 65: "Headgear and parts thereof", 66: "Umbrellas, sun umbrellas, walking-sticks", 67: "Prepared feathers and down and articles made of feathers",
		68: "Articles of stone, plaster, cement, asbestos, mica", 69: "Ceramic products", 70: "Glass and glassware",
		71: "Natural or cultured pearls, precious or semi-precious stones, precious metals",
		72: "Iron and steel", 73: "Articles of iron or steel", 74: "Copper and articles thereof", 75: "Nickel and articles thereof", 76: "Aluminium and articles thereof", 77: "(Reserved for future use)", 78: "Lead and articles thereof", 79: "Zinc and articles thereof", 80: "Tin and articles thereof", 81: "Other base metals; cermets", 82: "Tools, implements, cutlery, spoons and forks, of base metal", 83: "Miscellaneous articles of base metal",
		84: "Nuclear reactors, boilers, machinery and mechanical appliances", 85: "Electrical machinery and equipment and parts thereof",
		86: "Railway or tramway locomotives, rolling-stock", 87: "Vehicles other than railway or tramway rolling-stock", 88: "Aircraft, spacecraft, and parts thereof", 89: "Ships, boats and floating structures",
		90: "Optical, photographic, cinematographic, measuring, checking, precision, medical or surgical instruments", 91: "Clocks and watches and parts thereof", 92: "Musical instruments; parts and accessories of such articles",
		93: "Arms and ammunition; parts and accessories thereof",
		94: "Furniture; bedding, mattresses, mattress supports", 95: "Toys, games and sports requisites", 96: "Miscellaneous manufactured articles",
		97: "Works of art, collectors' pieces and antiques", 98: "(Reserved for special use by Contracting Parties)", 99: "(Reserved for special use by Contracting Parties)",
	}

	for i := 1; i <= 99; i++ {
		prefix := fmt.Sprintf("%02d", i)
		name := chapterNames[i]
		if name == "" {
			name = fmt.Sprintf("HS Chapter %02d", i)
		}

		docs := getRequiredDocsForChapter(i)
		schema := getUISchemaForChapter(i)

		docsJSON, _ := json.Marshal(docs)
		schemaJSON, _ := json.Marshal(schema)

		archetype := models.ProductArchetype{
			HsCodePrefix:      prefix,
			CategoryName:      name,
			RequiredDocuments: datatypes.JSON(docsJSON),
			UISchema:          datatypes.JSON(schemaJSON),
		}

		if err := db.Create(&archetype).Error; err != nil {
			log.Printf("Failed to seed chapter %s: %v", prefix, err)
		}
	}

	// ==========================================
	// SEED COUNTRY-SPECIFIC OVERRIDES
	// ==========================================

	auOverride := models.ProductArchetype{
		HsCodePrefix:       "1001",
		DestinationCountry: "AU",
		CategoryName:       "Australia Strict Biosecurity Rules (Wheat)",
		RequiredDocuments:  datatypes.JSON(`["Commercial_Invoice", "Packing_List", "BMSB_Fumigation_Certificate", "DAFF_Import_Permit"]`),
		UISchema: datatypes.JSON(`{
			"type": "object",
			"properties": {
				"commercial_value": {"type": "number", "label": "Commercial Value (USD)"},
				"origin_country": {"type": "string", "label": "Country of Origin"},
				"bmsb_treatment_provider": {"type": "string", "label": "BMSB Treatment Provider ID"},
				"offshore_treatment_date": {"type": "date", "label": "Offshore Treatment Date"}
			}
		}`),
	}
	db.Create(&auOverride)

	euOverride := models.ProductArchetype{
		HsCodePrefix:       "28",
		DestinationCountry: "EU",
		CategoryName:       "EU REACH Compliance (Inorganic Chemicals)",
		RequiredDocuments:  datatypes.JSON(`["Commercial_Invoice", "Packing_List", "MSDS", "REACH_Compliance_Certificate", "EU_Importer_Declaration"]`),
		UISchema: datatypes.JSON(`{
			"type": "object",
			"properties": {
				"commercial_value": {"type": "number", "label": "Commercial Value (USD)"},
				"origin_country": {"type": "string", "label": "Country of Origin"},
				"un_number": {"type": "string", "label": "UN Hazmat Number"},
				"reach_registration_no": {"type": "string", "label": "REACH Registration No."},
				"eu_representative_name": {"type": "string", "label": "EU Only Representative (OR) Name"}
			}
		}`),
	}
	db.Create(&euOverride)

	log.Println("Successfully seeded 99 HS Chapters and Country Overrides into ProductArchetypes.")
}

func getRequiredDocsForChapter(chapter int) []string {
	baseDocs := []string{"Commercial_Invoice", "Packing_List"}

	switch {
	case chapter >= 1 && chapter <= 5:
		return append(baseDocs, "Veterinary_Certificate", "Origin_Certificate", "CITES_Permit")
	case chapter >= 6 && chapter <= 14:
		return append(baseDocs, "Phytosanitary_Certificate", "Fumigation_Certificate", "Allergen_Declaration")
	case chapter >= 15 && chapter <= 24:
		return append(baseDocs, "FSSAI_Central_License", "Health_Certificate", "Certificate_of_Analysis")
	case chapter >= 25 && chapter <= 27:
		return append(baseDocs, "MSDS", "Certificate_of_Analysis")
	case chapter == 30: // Pharma
		return append(baseDocs, "WHO_GMP_Certificate", "Free_Sale_Certificate", "Certificate_of_Analysis")
	case chapter == 36: // Explosives
		return append(baseDocs, "MSDS", "Export_License_PESO", "Dangerous_Goods_Declaration", "End_User_Certificate")
	case chapter >= 28 && chapter <= 38: // Other Chemicals
		return append(baseDocs, "MSDS", "REACH_Certificate", "Hazmat_Declaration")
	case chapter == 44: // Wood
		return append(baseDocs, "Phytosanitary_Certificate", "Fumigation_Certificate", "CITES_Export_Permit")
	case chapter >= 41 && chapter <= 49: // Hides, Leather, Paper
		return append(baseDocs, "Origin_Certificate", "Fumigation_Certificate")
	case chapter >= 50 && chapter <= 63: // Textiles
		return append(baseDocs, "Certificate_of_Origin", "Quality_Inspection_Certificate", "Fumigation_Certificate")
	case chapter == 71: // Precious Metals / Jewellery
		return append(baseDocs, "Hallmark_Certificate", "Assay_Certificate", "Kimberley_Process_Certificate")
	case chapter >= 72 && chapter <= 83: // Base Metals
		return append(baseDocs, "Mill_Test_Certificate", "Certificate_of_Origin")
	case chapter >= 84 && chapter <= 85: // Machinery / Electronics
		return append(baseDocs, "CE_FCC_Certificate", "Lithium_Battery_Declaration")
	case chapter >= 86 && chapter <= 89: // Vehicles
		return append(baseDocs, "Certificate_of_Conformity", "Roadworthiness_Certificate")
	case chapter >= 90 && chapter <= 92: // Medical / Optical
		return append(baseDocs, "ISO_13485_Certificate", "CE_Marking_or_FDA_Registration", "Free_Sale_Certificate")
	case chapter == 93: // Arms / Ammo
		return append(baseDocs, "End_User_Certificate", "Export_License", "Dangerous_Goods_Declaration")
	default:
		return baseDocs
	}
}

func getUISchemaForChapter(chapter int) map[string]interface{} {
	baseSchema := map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"commercial_value": map[string]interface{}{"type": "number", "label": "Commercial Value (USD)"},
			"origin_country":   map[string]interface{}{"type": "string", "label": "Country of Origin"},
		},
	}

	props := baseSchema["properties"].(map[string]interface{})

	switch {
	case chapter >= 1 && chapter <= 5:
		props["animal_breed"] = map[string]interface{}{"type": "string", "label": "Breed / Species"}
		props["age_months"] = map[string]interface{}{"type": "number", "label": "Age (Months)"}
	case chapter >= 6 && chapter <= 14:
		props["crop_year"] = map[string]interface{}{"type": "string", "label": "Crop Year"}
		props["moisture_content"] = map[string]interface{}{"type": "number", "label": "Moisture Content (%)"}
		props["fumigation_date"] = map[string]interface{}{"type": "date", "label": "Fumigation Date"}
	case chapter >= 15 && chapter <= 24:
		props["fssai_license_no"] = map[string]interface{}{"type": "string", "label": "FSSAI License No."}
		props["shelf_life_months"] = map[string]interface{}{"type": "number", "label": "Shelf Life (Months)"}
		if chapter == 17 {
			props["sugar_icumsa"] = map[string]interface{}{"type": "string", "label": "ICUMSA Grade"}
		}
	case chapter >= 25 && chapter <= 27:
		props["un_number"] = map[string]interface{}{"type": "string", "label": "UN Hazmat Number"}
		props["flash_point_c"] = map[string]interface{}{"type": "number", "label": "Flash Point (°C)"}
	case chapter == 30:
		props["who_gmp_cert_no"] = map[string]interface{}{"type": "string", "label": "WHO-GMP Certificate No."}
		props["active_ingredient"] = map[string]interface{}{"type": "string", "label": "Active Pharmaceutical Ingredient (API)"}
	case chapter == 36 || chapter == 93:
		props["un_number"] = map[string]interface{}{"type": "string", "label": "UN Hazmat Number"}
		props["military_end_use"] = map[string]interface{}{"type": "boolean", "label": "For Military End-Use?"}
		props["export_license_no"] = map[string]interface{}{"type": "string", "label": "Export License No."}
	case chapter >= 28 && chapter <= 38:
		props["un_number"] = map[string]interface{}{"type": "string", "label": "UN Hazmat Number"}
		props["purity_percentage"] = map[string]interface{}{"type": "number", "label": "Purity (%)"}
	case chapter == 39 || chapter == 40:
		props["polymer_grade"] = map[string]interface{}{"type": "string", "label": "Polymer / Material Grade"}
	case chapter >= 41 && chapter <= 43:
		props["hide_grade"] = map[string]interface{}{
			"type": "select", "label": "Grade", "options": []string{"A", "B", "C", "Reject"},
		}
		props["thickness_mm"] = map[string]interface{}{"type": "number", "label": "Thickness (mm)"}
	case chapter >= 44 && chapter <= 49:
		props["timber_species"] = map[string]interface{}{"type": "string", "label": "Wood / Timber Species"}
		props["ispm15_stamped"] = map[string]interface{}{"type": "boolean", "label": "ISPM-15 Fumigation Stamped?"}
	case chapter >= 50 && chapter <= 63:
		props["gsm_weight"] = map[string]interface{}{"type": "number", "label": "Fabric Weight (GSM)"}
		props["fiber_composition"] = map[string]interface{}{"type": "string", "label": "Fiber Composition (e.g. 100% Cotton)"}
	case chapter >= 64 && chapter <= 70:
		props["material_type"] = map[string]interface{}{"type": "string", "label": "Primary Material"}
	case chapter == 71:
		props["karat_purity"] = map[string]interface{}{"type": "string", "label": "Purity (Karat/Fineness)"}
		props["metal_weight_grams"] = map[string]interface{}{"type": "number", "label": "Net Metal Weight (g)"}
	case chapter >= 72 && chapter <= 83:
		props["alloy_grade"] = map[string]interface{}{"type": "string", "label": "Alloy / Metal Grade (e.g. SS304)"}
		props["heat_number"] = map[string]interface{}{"type": "string", "label": "Heat / Melt Number"}
	case chapter >= 84 && chapter <= 85:
		props["voltage"] = map[string]interface{}{"type": "string", "label": "Operating Voltage"}
		props["contains_lithium"] = map[string]interface{}{"type": "boolean", "label": "Contains Lithium Batteries?"}
	case chapter >= 86 && chapter <= 89:
		props["vin_number"] = map[string]interface{}{"type": "string", "label": "VIN / Hull Number"}
		props["emission_standard"] = map[string]interface{}{"type": "string", "label": "Emission Standard (e.g. Euro 6)"}
	case chapter >= 90 && chapter <= 92:
		props["device_class"] = map[string]interface{}{"type": "select", "label": "Medical Device Class", "options": []string{"Class I", "Class IIa", "Class IIb", "Class III", "N/A"}}
		props["medical_intended_use"] = map[string]interface{}{"type": "string", "label": "Intended Medical Use"}
	case chapter >= 94 && chapter <= 96:
		props["material_type"] = map[string]interface{}{"type": "string", "label": "Primary Material"}
	case chapter >= 97 && chapter <= 99:
		props["year_of_creation"] = map[string]interface{}{"type": "number", "label": "Year of Creation / Origin"}
	}

	return baseSchema
}
