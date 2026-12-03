package router

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ProbeResponse 探针响应结构
type ProbeResponse struct {
	Status string `json:"status" example:"ok"`
}

// 注册探针路由
func registerProbeRoutes(r *gin.Engine, db *gorm.DB) {
	r.GET("/health", health)
	r.GET("/ready", ready(db))
}

// health 存活检查
// @Summary 存活检查
// @Description 检查 HTTP 服务是否正常运行
// @Tags 系统探针
// @Produce json
// @Success 200 {object} ProbeResponse "服务存活"
// @Router /health [get]
func health(c *gin.Context) {
	c.JSON(http.StatusOK, ProbeResponse{
		Status: "ok",
	})
}

// ready 就绪检查
// @Summary 就绪检查
// @Description 检查服务是否具备处理请求的能力，包括数据库连接状态
// @Tags 系统探针
// @Produce json
// @Success 200 {object} ProbeResponse "服务就绪"
// @Failure 503 {object} ProbeResponse "服务不可用"
// @Router /ready [get]
func ready(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		sqlDB, err := db.DB()
		if err != nil {
			c.JSON(http.StatusServiceUnavailable, ProbeResponse{
				Status: "unavailable",
			})
			return
		}

		ctx, cancel := context.WithTimeout(
			c.Request.Context(),
			2*time.Second,
		)
		defer cancel()

		if err := sqlDB.PingContext(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, ProbeResponse{
				Status: "unavailable",
			})
			return
		}

		c.JSON(http.StatusOK, ProbeResponse{
			Status: "ready",
		})
	}
}
