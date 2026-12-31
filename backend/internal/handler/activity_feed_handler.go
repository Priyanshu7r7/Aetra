package handler

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"exim-backend/internal/service"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var allowedActivityCategories = map[string]bool{
	"":          true,
	"all":       true,
	"edits":     true,
	"docs":      true,
	"stages":    true,
	"approvals": true,
	"ownership": true,
}

// ActivityFeedHandler serves the scoped, keyset-paginated firm team activity feed.
type ActivityFeedHandler struct {
	svc *service.ActivityFeedService
}

func NewActivityFeedHandler(db *gorm.DB) *ActivityFeedHandler {
	return &ActivityFeedHandler{svc: service.NewActivityFeedService(db)}
}

// GetRecentActivity handles GET /api/analytics/activity.
func (h *ActivityFeedHandler) GetRecentActivity(c *gin.Context) {
	firmID := getTargetFirmID(c)
	scope := requestAccessScope(c, firmID)
	if scope.IsDenied() {
		c.JSON(http.StatusOK, &service.ActivityFeedPage{
			Items:  []service.ActivityFeedItem{},
			Actors: []service.ActivityActorOption{},
		})
		return
	}

	category := strings.ToLower(strings.TrimSpace(c.Query("category")))
	if !allowedActivityCategories[category] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid category filter"})
		return
	}

	limit := service.DefaultActivityLimit
	if rawLimit := strings.TrimSpace(c.Query("limit")); rawLimit != "" {
		v, err := strconv.Atoi(rawLimit)
		if err != nil || v <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid limit"})
			return
		}
		if v > service.MaxActivityLimit {
			v = service.MaxActivityLimit
		}
		limit = v
	}

	var actorUserID uint
	if rawActor := strings.TrimSpace(c.Query("actor_user_id")); rawActor != "" {
		parsed, err := strconv.ParseUint(rawActor, 10, 32)
		if err != nil || parsed == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid actor_user_id"})
			return
		}
		actorUserID = uint(parsed)
		if !scope.CanAccessUser(actorUserID) {
			c.JSON(http.StatusForbidden, gin.H{"error": "actor is outside your access scope"})
			return
		}
	}

	var beforeTS *time.Time
	var beforeID uint
	rawTS := strings.TrimSpace(c.Query("before_ts"))
	rawID := strings.TrimSpace(c.Query("before_id"))
	if rawTS != "" || rawID != "" {
		if rawTS == "" || rawID == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "both before_ts and before_id are required for cursor pagination"})
			return
		}
		parsedTS, err := time.Parse(time.RFC3339Nano, rawTS)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid before_ts cursor"})
			return
		}
		parsedID, err := strconv.ParseUint(rawID, 10, 32)
		if err != nil || parsedID == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid before_id cursor"})
			return
		}
		utc := parsedTS.UTC()
		beforeTS = &utc
		beforeID = uint(parsedID)
	}

	page, err := h.svc.ListRecentFirmActivity(scope, service.ActivityFeedFilter{
		Category:    category,
		ActorUserID: actorUserID,
		BeforeTS:    beforeTS,
		BeforeID:    beforeID,
		Limit:       limit,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load team activity"})
		return
	}
	c.JSON(http.StatusOK, page)
}
