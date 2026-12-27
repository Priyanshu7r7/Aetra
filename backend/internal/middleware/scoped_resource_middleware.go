package middleware

import (
	"net/http"
	"strconv"
	"strings"

	"exim-backend/internal/authz"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func parseNumericParam(c *gin.Context, key string) (uint, bool) {
	ref := strings.TrimSpace(c.Param(key))
	if ref == "" {
		return 0, false
	}
	numID, err := strconv.ParseUint(ref, 10, 64)
	if err != nil || numID == 0 {
		return 0, false
	}
	return uint(numID), true
}

func resolveDealRefID(db *gorm.DB, ref string, includeDeleted bool) (uint, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return 0, gorm.ErrRecordNotFound
	}
	q := db.Table("lead_products").Select("id")
	if !includeDeleted {
		q = q.Where("deleted_at IS NULL")
	}
	if numID, err := strconv.ParseUint(ref, 10, 64); err == nil && numID > 0 {
		q = q.Where("id = ?", uint(numID))
	} else if strings.HasPrefix(ref, "deal_") {
		q = q.Where("public_id = ?", ref)
	} else {
		return 0, gorm.ErrInvalidData
	}
	var id uint
	if err := q.Limit(1).Take(&id).Error; err != nil {
		return 0, err
	}
	return id, nil
}

func resolveLeadRefID(db *gorm.DB, ref string, includeDeleted bool) (uint, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return 0, gorm.ErrRecordNotFound
	}
	q := db.Table("leads").Select("id")
	if !includeDeleted {
		q = q.Where("deleted_at IS NULL")
	}
	if numID, err := strconv.ParseUint(ref, 10, 64); err == nil && numID > 0 {
		q = q.Where("id = ?", uint(numID))
	} else if strings.HasPrefix(ref, "lead_") {
		q = q.Where("public_id = ?", ref)
	} else {
		return 0, gorm.ErrInvalidData
	}
	var id uint
	if err := q.Limit(1).Take(&id).Error; err != nil {
		return 0, err
	}
	return id, nil
}

func resolveShipmentRefID(db *gorm.DB, ref string) (uint, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return 0, gorm.ErrRecordNotFound
	}
	q := db.Table("shipments").Select("id")
	if numID, err := strconv.ParseUint(ref, 10, 64); err == nil && numID > 0 {
		q = q.Where("id = ?", uint(numID))
	} else if strings.HasPrefix(ref, "ship_") {
		q = q.Where("public_id = ?", ref)
	} else {
		return 0, gorm.ErrInvalidData
	}
	var id uint
	if err := q.Limit(1).Take(&id).Error; err != nil {
		return 0, err
	}
	return id, nil
}

func checkDealParam(c *gin.Context, db *gorm.DB, scope authz.AccessScope, paramKey string, includeDeleted bool, rewrite bool) bool {
	id, err := resolveDealRefID(db, c.Param(paramKey), includeDeleted)
	if err == gorm.ErrInvalidData {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid deal identifier"})
		return false
	}
	if err != nil || id == 0 {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "deal not found"})
		return false
	}
	ok, err := authz.CanAccessDeal(db, scope, id, includeDeleted)
	if err != nil || !ok {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "deal not found"})
		return false
	}
	if rewrite {
		rewriteRouteParam(c, paramKey, strconv.FormatUint(uint64(id), 10))
	}
	if paramKey == "id" || paramKey == "dealId" || paramKey == "product_id" {
		c.Set("resolved_product_id", id)
	}
	return true
}

func checkLeadParam(c *gin.Context, db *gorm.DB, scope authz.AccessScope, paramKey string, includeDeleted bool, rewrite bool) bool {
	id, err := resolveLeadRefID(db, c.Param(paramKey), includeDeleted)
	if err == gorm.ErrInvalidData {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid lead identifier"})
		return false
	}
	if err != nil || id == 0 {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "lead not found"})
		return false
	}
	ok, err := authz.CanAccessLead(db, scope, id, includeDeleted)
	if err != nil || !ok {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "lead not found"})
		return false
	}
	if rewrite {
		rewriteRouteParam(c, paramKey, strconv.FormatUint(uint64(id), 10))
	}
	c.Set("resolved_lead_id", id)
	return true
}

func checkChildResource(c *gin.Context, db *gorm.DB, scope authz.AccessScope, paramKey, errLabel string, checkFn func(*gorm.DB, authz.AccessScope, uint) (bool, error)) bool {
	id, ok := parseNumericParam(c, paramKey)
	if !ok {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid " + errLabel + " identifier"})
		return false
	}
	allowed, err := checkFn(db, scope, id)
	if err != nil || !allowed {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": errLabel + " not found"})
		return false
	}
	return true
}

func checkShipmentParam(c *gin.Context, db *gorm.DB, scope authz.AccessScope, paramKey string) bool {
	id, err := resolveShipmentRefID(db, c.Param(paramKey))
	if err == gorm.ErrInvalidData {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid shipment identifier"})
		return false
	}
	if err != nil || id == 0 {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "shipment not found"})
		return false
	}
	allowed, err := authz.CanAccessShipment(db, scope, id)
	if err != nil || !allowed {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "shipment not found"})
		return false
	}
	return true
}

// enforceScopedRouteGuards enforces AccessScope across all parameterized deal, lead,
// shipment, compliance, document, activity, note, commitment, and KYB routes.
// Returns true if the request is allowed to proceed.
func enforceScopedRouteGuards(c *gin.Context, db *gorm.DB, scope authz.AccessScope, fullPath string) bool {
	switch {
	case strings.HasPrefix(fullPath, "/api/leads/products/generated/:docId"):
		return checkChildResource(c, db, scope, "docId", "document", authz.CanAccessGeneratedDoc)

	case strings.HasPrefix(fullPath, "/api/leads/products/:id"):
		includeDeleted := strings.HasSuffix(fullPath, "/restore") || strings.HasSuffix(fullPath, "/permanent")
		if !checkDealParam(c, db, scope, "id", includeDeleted, true) {
			return false
		}
		if strings.Contains(fullPath, "/copy-shipment-to/:targetId") {
			return checkDealParam(c, db, scope, "targetId", false, true)
		}
		return true

	case strings.HasPrefix(fullPath, "/api/leads/documents/:id"):
		return checkChildResource(c, db, scope, "id", "document", authz.CanAccessDocument)

	case strings.HasPrefix(fullPath, "/api/leads/activities/:id"):
		return checkChildResource(c, db, scope, "id", "activity", authz.CanAccessActivity)

	case strings.HasPrefix(fullPath, "/api/leads/notes/:noteId"):
		return checkChildResource(c, db, scope, "noteId", "note", authz.CanAccessNote)

	case strings.HasPrefix(fullPath, "/api/leads/buyer-notes/:noteId"):
		return checkChildResource(c, db, scope, "noteId", "note", authz.CanAccessBuyerNote)

	case strings.HasPrefix(fullPath, "/api/leads/commitments/:commitmentId"):
		return checkChildResource(c, db, scope, "commitmentId", "commitment", authz.CanAccessCommitment)

	case strings.HasPrefix(fullPath, "/api/leads/:id"):
		includeDeleted := strings.HasSuffix(fullPath, "/restore") ||
			strings.HasSuffix(fullPath, "/permanent") ||
			strings.HasSuffix(fullPath, "/products/deleted") ||
			strings.HasSuffix(fullPath, "/products/restore-all")
		if !checkLeadParam(c, db, scope, "id", includeDeleted, true) {
			return false
		}
		if strings.Contains(fullPath, "/products/:productId") {
			if !checkDealParam(c, db, scope, "productId", false, true) {
				return false
			}
			// Verify the deal actually belongs to :id so callers cannot pair unrelated lead + deal IDs.
			leadID, _ := parseNumericParam(c, "id")
			productID, _ := parseNumericParam(c, "productId")
			var matched uint
			if err := db.Table("lead_products").Select("id").Where("id = ? AND lead_id = ? AND deleted_at IS NULL", productID, leadID).Limit(1).Take(&matched).Error; err != nil || matched == 0 {
				c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "deal not found"})
				return false
			}
		}
		if strings.Contains(fullPath, "/shipments/:shipment_id") {
			if !checkShipmentParam(c, db, scope, "shipment_id") {
				return false
			}
			// Verify the shipment actually belongs to :productId (prevents pairing two owned IDs across deals).
			productID, _ := parseNumericParam(c, "productId")
			if shipID, err := resolveShipmentRefID(db, c.Param("shipment_id")); err == nil && productID > 0 {
				var matched uint
				if err := db.Table("shipments").Select("id").Where("id = ? AND product_id = ?", shipID, productID).Limit(1).Take(&matched).Error; err != nil || matched == 0 {
					c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "shipment not found"})
					return false
				}
			}
			return true
		}
		return true

	case strings.HasPrefix(fullPath, "/api/products/:id"):
		return checkDealParam(c, db, scope, "id", false, true)

	case strings.HasPrefix(fullPath, "/api/compliance/products/:id"):
		return checkDealParam(c, db, scope, "id", false, true)

	case strings.HasPrefix(fullPath, "/api/compliance/deal/:dealId"):
		return checkDealParam(c, db, scope, "dealId", false, true)

	case strings.HasPrefix(fullPath, "/api/compliance/lead/kyb/documents/:docId"):
		return checkChildResource(c, db, scope, "docId", "document", authz.CanAccessKybDoc)

	case strings.HasPrefix(fullPath, "/api/compliance/lead/:leadId"):
		return checkLeadParam(c, db, scope, "leadId", false, true)

	case strings.HasPrefix(fullPath, "/api/shipments/deal/:product_id"):
		return checkDealParam(c, db, scope, "product_id", false, true)

	case strings.HasPrefix(fullPath, "/api/shipments/:id"):
		return checkShipmentParam(c, db, scope, "id")
	}
	return true
}
