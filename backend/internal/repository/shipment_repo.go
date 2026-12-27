package repository

import (
	"errors"
	"time"

	"exim-backend/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ShipmentRepository interface {
	CreateShipment(shipment *models.Shipment) error
	CreateShipmentLineItem(lineItem *models.ShipmentLineItem) error
	GetShipmentByID(shipmentID uint, firmID uint) (*models.Shipment, error)
	GetShipmentByPublicID(publicID string, firmID uint) (*models.Shipment, error)
	GetShipmentByBL(firmID uint, blNumber string) (*models.Shipment, error)
	GetShipmentByProductID(productID uint) (*models.Shipment, error)
	GetShipmentsByProductID(productID uint) ([]models.Shipment, error)
	DeleteShipment(shipmentID uint, firmID uint) error
	GetAllShipments(firmID uint) ([]models.Shipment, error)
	AddShipmentEvent(event *models.ShipmentEvent) error
	GetShipmentEvents(shipmentID uint) ([]models.ShipmentEvent, error)
	UpdateShipmentStatus(shipment *models.Shipment) error

	// Upsert methods for live parsing
	UpsertShipment(shipment *models.Shipment) error
	UpsertContainer(container *models.ShipmentContainer) error
	UpsertEvent(event *models.ShipmentEvent) error

	UpdateShipmentMMSI(shipmentID uint, mmsi string) error
	GetActiveMMSIs() ([]string, error)
	UpdateShipmentLocationByMMSI(mmsi string, lat float64, lng float64) error
	UpdateTransportMode(shipmentID uint, mode string) error

	// Hot/Cold Tiering tracking methods
	AppendTrackPoint(shipmentID uint, point []float64) error
	AppendTrackPointByMMSI(mmsi string, point []float64) error
	GetTrackHistory(shipmentID uint) ([][]float64, error)
	ClearTrackHistory(shipmentID uint, r2Key string) error
	GetShipmentsForArchival(daysOld int) ([]models.Shipment, error)
}

type shipmentRepository struct {
	db *gorm.DB
}

func NewShipmentRepository(db *gorm.DB) ShipmentRepository {
	return &shipmentRepository{db: db}
}

func (r *shipmentRepository) CreateShipment(shipment *models.Shipment) error {
	return r.db.Create(shipment).Error
}

func (r *shipmentRepository) CreateShipmentLineItem(lineItem *models.ShipmentLineItem) error {
	return r.db.Create(lineItem).Error
}

func (r *shipmentRepository) UpsertShipment(shipment *models.Shipment) error {
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "bl_number"}, {Name: "firm_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"current_milestone", "estimated_arrival", "carrier_scac", "vessel_name", "vessel_imo", "vessel_mmsi", "last_synced_at"}),
	}).Create(shipment).Error
}

func (r *shipmentRepository) UpsertContainer(container *models.ShipmentContainer) error {
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "shipment_id"}, {Name: "container_no"}},
		DoUpdates: clause.AssignmentColumns([]string{"current_milestone", "equipment_type", "equipment_length", "weight_lbs", "external_id"}),
	}).Create(container).Error
}

func (r *shipmentRepository) UpsertEvent(event *models.ShipmentEvent) error {
	// For events, if an event with the same code exists for the container, update it (or ignore)
	return r.db.Clauses(clause.OnConflict{
		// Since we don't have a strict unique constraint on (shipment_id, container_id, event_code) in schema yet,
		// we'll just check if it exists manually or rely on Gorm to insert.
		// Actually, let's just create if it doesn't exist by querying first to be safe without schema migrations.
		DoNothing: true,
	}).Create(event).Error
}

func (r *shipmentRepository) UpdateShipmentMMSI(shipmentID uint, mmsi string) error {
	return r.db.Model(&models.Shipment{}).Where("id = ?", shipmentID).Update("vessel_mmsi", mmsi).Error
}

func (r *shipmentRepository) GetActiveMMSIs() ([]string, error) {
	var mmsis []string
	err := r.db.Model(&models.Shipment{}).
		Where("vessel_mmsi IS NOT NULL AND vessel_mmsi != ''").
		Where("current_milestone NOT IN ?", []string{"EMPTY_IN", "GATE_OUT_POD", "CUSTOMS_CLEARED", "DISCHARGED"}).
		Pluck("vessel_mmsi", &mmsis).Error
	return mmsis, err
}

func (r *shipmentRepository) UpdateShipmentLocationByMMSI(mmsi string, lat float64, lng float64) error {
	return r.db.Model(&models.Shipment{}).
		Where("vessel_mmsi = ?", mmsi).
		Updates(map[string]interface{}{
			"current_lat": lat,
			"current_lng": lng,
		}).Error
}

func (r *shipmentRepository) UpdateTransportMode(shipmentID uint, mode string) error {
	err := r.db.Model(&models.Shipment{}).Where("id = ?", shipmentID).Updates(map[string]interface{}{
		"transport_mode": mode,
		"vessel_mmsi":    "",
		"current_lat":    0,
		"current_lng":    0,
	}).Error
	if err != nil {
		return err
	}
	return r.db.Where("shipment_id = ?", shipmentID).Delete(&models.ShipmentTrackPoint{}).Error
}

func (r *shipmentRepository) GetShipmentByID(shipmentID uint, firmID uint) (*models.Shipment, error) {
	var shipment models.Shipment
	err := r.db.Preload("LineItems").Preload("Containers").Preload("Events", func(db *gorm.DB) *gorm.DB {
		return db.Order("occurred_at DESC")
	}).Where("firm_id = ?", firmID).First(&shipment, shipmentID).Error
	return &shipment, err
}

func (r *shipmentRepository) GetShipmentByPublicID(publicID string, firmID uint) (*models.Shipment, error) {
	var shipment models.Shipment
	err := r.db.Preload("LineItems").Preload("Containers").Preload("Events", func(db *gorm.DB) *gorm.DB {
		return db.Order("occurred_at DESC")
	}).Where("public_id = ? AND firm_id = ?", publicID, firmID).First(&shipment).Error
	return &shipment, err
}

func (r *shipmentRepository) GetShipmentByBL(firmID uint, blNumber string) (*models.Shipment, error) {
	var shipment models.Shipment
	err := r.db.Preload("LineItems").Preload("Containers").Preload("Events", func(db *gorm.DB) *gorm.DB {
		return db.Order("occurred_at DESC")
	}).Where("firm_id = ? AND bl_number = ?", firmID, blNumber).First(&shipment).Error
	return &shipment, err
}

func (r *shipmentRepository) GetShipmentByProductID(productID uint) (*models.Shipment, error) {
	var shipment models.Shipment
	err := r.db.Preload("LineItems").Preload("Containers").Preload("Events", func(db *gorm.DB) *gorm.DB {
		return db.Order("occurred_at DESC")
	}).Where("product_id = ?", productID).First(&shipment).Error
	return &shipment, err
}

func (r *shipmentRepository) GetShipmentsByProductID(productID uint) ([]models.Shipment, error) {
	var shipments []models.Shipment
	err := r.db.Preload("LineItems").Preload("Containers").Preload("Events", func(db *gorm.DB) *gorm.DB {
		return db.Order("occurred_at DESC")
	}).Where("product_id = ?", productID).Find(&shipments).Error
	return shipments, err
}

func (r *shipmentRepository) DeleteShipment(shipmentID uint, firmID uint) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		// 1. Delete associated line items
		if err := tx.Where("shipment_id = ?", shipmentID).Delete(&models.ShipmentLineItem{}).Error; err != nil {
			return err
		}

		// 2. Delete associated containers
		if err := tx.Where("shipment_id = ?", shipmentID).Delete(&models.ShipmentContainer{}).Error; err != nil {
			return err
		}

		// 3. Delete associated events
		if err := tx.Where("shipment_id = ?", shipmentID).Delete(&models.ShipmentEvent{}).Error; err != nil {
			return err
		}

		// 4. Delete the shipment itself ensuring firm_id matches
		res := tx.Where("id = ? AND firm_id = ?", shipmentID, firmID).Delete(&models.Shipment{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errors.New("shipment not found or unauthorized")
		}

		return nil
	})
}

func (r *shipmentRepository) GetAllShipments(firmID uint) ([]models.Shipment, error) {
	var shipments []models.Shipment
	// Do not preload all events for list view to save memory, just return shipment headers
	// (Track History JSONB bloat removed, so Limit is no longer necessary to prevent OOM)
	err := r.db.Where("firm_id = ?", firmID).Order("updated_at DESC").Find(&shipments).Error
	return shipments, err
}

func (r *shipmentRepository) AddShipmentEvent(event *models.ShipmentEvent) error {
	return r.db.Create(event).Error
}

func (r *shipmentRepository) GetShipmentEvents(shipmentID uint) ([]models.ShipmentEvent, error) {
	var events []models.ShipmentEvent
	err := r.db.Where("shipment_id = ?", shipmentID).Order("occurred_at DESC").Find(&events).Error
	return events, err
}

func (r *shipmentRepository) UpdateShipmentStatus(shipment *models.Shipment) error {
	return r.db.Save(shipment).Error
}

func (r *shipmentRepository) AppendTrackPoint(shipmentID uint, point []float64) error {
	if len(point) < 2 {
		return nil
	}
	trackPoint := models.ShipmentTrackPoint{
		ShipmentID: shipmentID,
		Lat:        point[0],
		Lng:        point[1],
	}
	return r.db.Create(&trackPoint).Error
}

func (r *shipmentRepository) AppendTrackPointByMMSI(mmsi string, point []float64) error {
	if len(point) < 2 {
		return nil
	}
	var shipmentID uint
	err := r.db.Model(&models.Shipment{}).Where("vessel_mmsi = ?", mmsi).Pluck("id", &shipmentID).Error
	if err != nil || shipmentID == 0 {
		return err
	}
	trackPoint := models.ShipmentTrackPoint{
		ShipmentID: shipmentID,
		Lat:        point[0],
		Lng:        point[1],
	}
	return r.db.Create(&trackPoint).Error
}

func (r *shipmentRepository) GetTrackHistory(shipmentID uint) ([][]float64, error) {
	var points []models.ShipmentTrackPoint
	err := r.db.Where("shipment_id = ?", shipmentID).Order("created_at ASC").Find(&points).Error
	if err != nil {
		return nil, err
	}

	var result [][]float64
	for _, p := range points {
		result = append(result, []float64{p.Lat, p.Lng})
	}
	return result, nil
}

func (r *shipmentRepository) ClearTrackHistory(shipmentID uint, r2Key string) error {
	if err := r.db.Model(&models.Shipment{}).Where("id = ?", shipmentID).Update("track_r2_key", r2Key).Error; err != nil {
		return err
	}
	return r.db.Where("shipment_id = ?", shipmentID).Delete(&models.ShipmentTrackPoint{}).Error
}

func (r *shipmentRepository) GetShipmentsForArchival(daysOld int) ([]models.Shipment, error) {
	var shipments []models.Shipment
	cutoff := time.Now().AddDate(0, 0, -daysOld)

	// Terminal milestones: EMPTY_IN, GATE_OUT_POD, CUSTOMS_CLEARED, DISCHARGED
	err := r.db.Where("current_milestone IN ?", []string{"EMPTY_IN", "GATE_OUT_POD", "CUSTOMS_CLEARED", "DISCHARGED"}).
		Where("updated_at < ?", cutoff).
		Where("track_r2_key IS NULL").
		Find(&shipments).Error
	return shipments, err
}
