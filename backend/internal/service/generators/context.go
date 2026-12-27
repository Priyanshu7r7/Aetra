package generators

import (
	"exim-backend/internal/cargo"
	"exim-backend/internal/models"
	"exim-backend/internal/tariff"
	"gorm.io/gorm"
)

type GenerationContext struct {
	Product       models.LeadProduct
	Lead          models.Lead
	FirmProfile   models.FirmProfile
	ExtraData     map[string]string
	DocData       map[string]interface{}
	TodayStr      string
	QtyWithUnit   string
	DocNumber     string
	DocType       string
	IdentityBlock map[string]string
	Shipment      *models.Shipment
	Metrics       cargo.ConsignmentMetrics
	DB            *gorm.DB
	TariffSvc     *tariff.TariffScheduleService
}

type DocumentGenerator interface {
	Validate(ctx *GenerationContext) []models.ValidationError
	GenerateData(ctx *GenerationContext) (map[string]interface{}, []string)
}
