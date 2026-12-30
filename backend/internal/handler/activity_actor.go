package handler

import (
	"exim-backend/internal/service/ledger"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// extractActorContext builds a verified ActorContext strictly from JWT claims (never trusting request JSON).
func extractActorContext(c *gin.Context, db *gorm.DB, sourceEngine string) ledger.ActorContext {
	uid := c.GetUint("user_id")
	role := c.GetString("role")
	ip := c.ClientIP()
	return ledger.ResolveActorFromDB(db, uid, 0, role, sourceEngine, ip)
}
