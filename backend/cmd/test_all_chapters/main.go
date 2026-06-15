package main

import (
	"encoding/json"
	"fmt"
	"log"

	"exim-backend/internal/config"
	"exim-backend/internal/database"
	"exim-backend/internal/service"
)

func main() {
	cfg := config.Load()
	db := database.Connect(cfg)
	ruleEngine := service.NewRuleEngineService(db)

	log.Println("=== Testing ALL 99 HS Chapters ===")

	broken := []string{}
	ok := []string{}

	for i := 1; i <= 99; i++ {
		hsCode := fmt.Sprintf("%02d", i) // 2-digit chapter codes

		docs, schema, err := ruleEngine.GetComplianceMatrix(hsCode, "")
		if err != nil {
			broken = append(broken, fmt.Sprintf("Chapter %s: ERROR - %v", hsCode, err))
			continue
		}

		props, hasProps := schema["properties"].(map[string]interface{})
		if !hasProps || len(props) == 0 {
			broken = append(broken, fmt.Sprintf("Chapter %s: WARNING - Empty schema properties", hsCode))
			continue
		}

		b, _ := json.Marshal(props)
		ok = append(ok, fmt.Sprintf("Chapter %s: OK | %d docs | %d fields | keys: %s", hsCode, len(docs), len(props), string(b)))
	}

	fmt.Println("\n✅ PASSING CHAPTERS:")
	for _, s := range ok {
		fmt.Println(" ", s)
	}

	if len(broken) > 0 {
		fmt.Println("\n❌ BROKEN CHAPTERS:")
		for _, s := range broken {
			fmt.Println(" ", s)
		}
	} else {
		fmt.Println("\n🎉 ALL 99 CHAPTERS PASSED!")
	}
}
