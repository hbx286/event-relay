package router

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/hbx286/event-relay/internal/middleware"
)

func New(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	// 创建 Gin Engine
	// 默认注册 Logger 和 Recovery 中间件
	r := gin.New()

	r.Use(
		gin.Logger(),
		middleware.RecoveryHandler(),
		middleware.RequestID(),
		middleware.BusinessErrorHandler(),
	)

	registerSwaggerRoutes(r)
	registerProbeRoutes(r, db)

	v1Group := r.Group("/api/v1")
	registerApplicationRoutes(v1Group, db)
	registerSubscriptionRoutes(v1Group, db)
	registerEventRoutes(v1Group, db)
	registerDeliveryRoutes(v1Group, db)

	return r
}
