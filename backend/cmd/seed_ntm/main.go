package main

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"exim-backend/internal/config"
	"exim-backend/internal/database"
	"exim-backend/internal/doccatalog"
	"exim-backend/internal/models"
	"gorm.io/datatypes"
)

// mapMastToSlot maps UNCTAD TRAINS MAST regulatory taxonomy codes deterministically to canonical doc slots.
func mapMastToSlot(mastCode string) string {
	code := strings.ToUpper(strings.TrimSpace(mastCode))
	switch {
	case strings.HasPrefix(code, "A83"), strings.HasPrefix(code, "A84"), strings.HasPrefix(code, "A85"):
		return "phytosanitary"
	case strings.HasPrefix(code, "A14"), strings.HasPrefix(code, "A15"):
		return "inspection_cert"
	case strings.HasPrefix(code, "B82"), strings.HasPrefix(code, "B83"):
		return "certificate_of_conformity"
	case strings.HasPrefix(code, "B84"), strings.HasPrefix(code, "C1"):
		return "inspection_cert"
	case strings.HasPrefix(code, "B31"), strings.HasPrefix(code, "B4"):
		return "coa"
	default:
		return ""
	}
}

func main() {
	csvPath := flag.String("csv", "", "Path to UNCTAD TRAINS NTM CSV (columns: country_iso,hs_code,mast_code,statute,title)")
	flag.Parse()

	if *csvPath == "" {
		log.Fatal("Usage: go run ./cmd/seed_ntm -csv /path/to/unctad_ntm.csv")
	}

	cfg := config.Load()
	db := database.Connect(cfg)

	f, err := os.Open(*csvPath)
	if err != nil {
		log.Fatalf("failed to open csv: %v", err)
	}
	defer f.Close()

	r := csv.NewReader(f)
	headers, err := r.Read()
	if err != nil {
		log.Fatalf("failed to read csv header: %v", err)
	}
	colIdx := make(map[string]int, len(headers))
	for i, h := range headers {
		colIdx[strings.ToLower(strings.TrimSpace(h))] = i
	}

	type ruleKey struct{ country, hs string }
	groupedSlots := make(map[ruleKey]map[string]bool)
	statutes := make(map[ruleKey]string)
	titles := make(map[ruleKey]string)

	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			log.Fatalf("csv read error: %v", err)
		}
		country := strings.ToUpper(strings.TrimSpace(rec[colIdx["country_iso"]]))
		hs := strings.ReplaceAll(strings.TrimSpace(rec[colIdx["hs_code"]]), ".", "")
		mast := strings.TrimSpace(rec[colIdx["mast_code"]])
		slot := mapMastToSlot(mast)
		if country == "" || len(hs) < 2 || doccatalog.Resolve(slot) == nil {
			continue
		}
		k := ruleKey{country: country, hs: hs}
		if groupedSlots[k] == nil {
			groupedSlots[k] = make(map[string]bool)
		}
		groupedSlots[k][slot] = true
		if i, ok := colIdx["statute"]; ok && strings.TrimSpace(rec[i]) != "" {
			statutes[k] = strings.TrimSpace(rec[i])
		}
		if i, ok := colIdx["title"]; ok && strings.TrimSpace(rec[i]) != "" {
			titles[k] = strings.TrimSpace(rec[i])
		}
	}

	imported := 0
	for k, slotSet := range groupedSlots {
		var list []string
		for s := range slotSet {
			list = append(list, s)
		}
		reqJSON, _ := json.Marshal(list)
		statute := statutes[k]
		if statute == "" {
			statute = "UNCTAD TRAINS NTM Regulatory Database"
		}
		title := titles[k]
		if title == "" {
			title = fmt.Sprintf("UNCTAD NTM Rule (%s · HS %s)", k.country, k.hs)
		}

		archetype := models.ProductArchetype{
			HsCodePrefix:       k.hs,
			DestinationCountry: k.country,
			CategoryName:       title,
			RequiredDocuments:  datatypes.JSON(reqJSON),
			ReviewStatus:       "approved",
			SourceAuthority:    statute,
		}
		if err := db.Where("hs_code_prefix = ? AND destination_country = ?", k.hs, k.country).
			Assign(archetype).FirstOrCreate(&archetype).Error; err != nil {
			log.Printf("skip %s/%s: %v", k.country, k.hs, err)
			continue
		}
		imported++
	}

	log.Printf("Imported/updated %d verified UNCTAD TRAINS NTM rules.", imported)
}
