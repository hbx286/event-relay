package router

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/hbx286/event-relay/internal/handler"
	"github.com/hbx286/event-relay/internal/middleware"
	"github.com/hbx286/event-relay/internal/repository"
	"github.com/hbx286/event-relay/internal/service"
)

func registerDeliveryRoutes(
	r *gin.RouterGroup,
	db *gorm.DB,
) {
	// 初始化投递管理模块
	repo := repository.NewDeliveryRepository(db)
	attemptRepo := repository.NewDeliveryAttemptRepository(db)
	eventRepo := repository.NewEventRepository(db)

	svc := service.NewDeliveryService(
		repo,
		attemptRepo,
		eventRepo,
	)

	h := handler.NewDeliveryHandler(svc)

	// 初始化应用鉴权依赖
	appRepo := repository.NewApplicationRepository(db)
	appSvc := service.NewApplicationService(appRepo)

	// 注册投递管理路由
	group := r.Group("/deliveries", middleware.APIKeyAuth(appSvc))
	{
		group.GET("/:id", handler.Wrap(h.GetByID))
		group.GET("/:id/attempts", handler.Wrap(h.ListAttempts))
		group.POST("/:id/replay", handler.Wrap(h.Replay))
	}

	// 注册事件关联投递任务查询
	r.GET(
		"/events/:id/deliveries",
		middleware.APIKeyAuth(appSvc),
		handler.Wrap(h.ListByEventID),
	)
}
