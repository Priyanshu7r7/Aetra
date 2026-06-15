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

	docs, schema, err := ruleEngine.GetComplianceMatrix("100100", "AU")
	if err != nil {
		log.Fatal(err)
	}

	b, _ := json.MarshalIndent(schema, "", "  ")
	fmt.Println("Docs:", docs)
	fmt.Println("Schema:", string(b))
}
