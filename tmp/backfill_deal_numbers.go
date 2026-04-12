package main

import (
	"fmt"
	"log"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type LeadProduct struct {
	ID         uint
	LeadID     uint
	DealNumber int
	CreatedAt  string
}

func main() {
	dsn := "host=localhost user=yakuza password=exim_pass dbname=exim port=5432 sslmode=disable"
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatal(err)
	}

	var leads []uint
	db.Model(&LeadProduct{}).Distinct("lead_id").Pluck("lead_id", &leads)

	for _, leadID := range leads {
		var products []LeadProduct
		db.Where("lead_id = ?", leadID).Order("created_at asc").Find(&products)
		
		for i, p := range products {
			db.Model(&LeadProduct{}).Where("id = ?", p.ID).Update("deal_number", i+1)
			fmt.Printf("Updated Lead %d: Deal %d assigned to ID %d\n", leadID, i+1, p.ID)
		}
	}
	fmt.Println("Backfill complete!")
}
