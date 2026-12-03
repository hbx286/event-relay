package router

import (
	"context"
	"net/http"
	"time"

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

	// 注册存活检查接口
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status": "ok",
		})
	})

	// 注册就绪检查接口
	r.GET("/ready", func(c *gin.Context) {
		sqlDB, err := db.DB()
		if err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"status": "unavailable",
			})
			return
		}

		ctx, cancel := context.WithTimeout(
			c.Request.Context(),
			2*time.Second,
		)
		defer cancel()

		if err := sqlDB.PingContext(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"status": "unavailable",
			})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"status": "ready",
		})
	})

	return r
}
