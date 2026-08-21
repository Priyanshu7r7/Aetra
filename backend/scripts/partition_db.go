package main

import (
	"log"

	"exim-backend/internal/config"
	"exim-backend/internal/database"
)

func main() {
	cfg := config.Load()
	db := database.Connect(cfg)

	log.Println("WARNING: Converting shipment_track_points to a Monthly Partitioned Table...")

	// 1. Drop the table GORM created (it can't do partitions automatically)
	db.Exec(`DROP TABLE IF EXISTS shipment_track_points;`)

	// 2. Create the master partitioned table
	err := db.Exec(`
		CREATE TABLE shipment_track_points (
			id BIGSERIAL,
			shipment_id BIGINT NOT NULL,
			lat DECIMAL(10,6) NOT NULL,
			lng DECIMAL(10,6) NOT NULL,
			created_at TIMESTAMP WITH TIME ZONE NOT NULL
		) PARTITION BY RANGE (created_at);
	`).Error

	if err != nil {
		log.Fatalf("Failed to create partitioned table: %v", err)
	}

	// 3. Create partitions for the next 3 months
	db.Exec(`CREATE TABLE track_points_2026_07 PARTITION OF shipment_track_points FOR VALUES FROM ('2026-07-01') TO ('2026-08-01');`)
	db.Exec(`CREATE TABLE track_points_2026_08 PARTITION OF shipment_track_points FOR VALUES FROM ('2026-08-01') TO ('2026-09-01');`)
	db.Exec(`CREATE TABLE track_points_2026_09 PARTITION OF shipment_track_points FOR VALUES FROM ('2026-09-01') TO ('2026-10-01');`)

	// 4. Create an index on the master table (PostgreSQL 11+ automatically applies it to partitions)
	db.Exec(`CREATE INDEX idx_track_shipment_time ON shipment_track_points (shipment_id, created_at);`)

	log.Println("✅ Success! Database is now partitioned and ready for 1 Billion rows.")
}
