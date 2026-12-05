package router

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/hbx286/event-relay/internal/handler"
	"github.com/hbx286/event-relay/internal/repository"
	"github.com/hbx286/event-relay/internal/service"
)

func registerApplicationRoutes(
	r *gin.RouterGroup,
	db *gorm.DB,
) {
	// 初始化业务模块依赖
	repo := repository.NewApplicationRepository(db)
	svc := service.NewApplicationService(repo)
	h := handler.NewApplicationHandler(svc)

	// 创建应用路由组
	group := r.Group("/applications")

	group.GET("", handler.Wrap(h.List))
	group.POST("", handler.Wrap(h.Create))
	group.GET("/:id", handler.Wrap(h.GetByID))
	group.PATCH("/:id", handler.Wrap(h.Update))
	group.DELETE("/:id", handler.Wrap(h.Delete))

	subRepo := repository.NewSubscriptionRepository(db)
	subSvc := service.NewSubscriptionService(subRepo, repo)
	subHandler := handler.NewSubscriptionHandler(subSvc)
	group.GET("/:id/subscriptions", handler.Wrap(subHandler.ListSubscription))

}
