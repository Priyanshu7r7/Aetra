package handler

import (
	"exim-backend/internal/authz"
	"exim-backend/internal/middleware"
	"exim-backend/internal/models"

	"github.com/gin-gonic/gin"
)

func requestAccessScope(c *gin.Context, firmID uint) authz.AccessScope {
	if scope, ok := middleware.GetAccessScope(c); ok {
		return scope
	}
	return authz.SystemScope(firmID)
}

func redactDealCosts(p *models.LeadProduct) {
	if p == nil {
		return
	}
	p.EstimatedUnitCost = 0
	p.UnitCostCurrency = ""
	p.Costs = models.DealCosts{}
}

func redactLeadCosts(l *models.Lead) {
	if l == nil {
		return
	}
	for i := range l.Products {
		redactDealCosts(&l.Products[i])
	}
}

func redactLeadsCosts(leads []models.Lead) {
	for i := range leads {
		redactLeadCosts(&leads[i])
	}
}
