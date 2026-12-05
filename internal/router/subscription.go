package router

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/hbx286/event-relay/internal/handler"
	"github.com/hbx286/event-relay/internal/middleware"
	"github.com/hbx286/event-relay/internal/repository"
	"github.com/hbx286/event-relay/internal/service"
)

func registerSubscriptionRoutes(
	r *gin.RouterGroup,
	db *gorm.DB,
) {
	// 初始化业务模块依赖
	repo := repository.NewSubscriptionRepository(db)
	appRepo := repository.NewApplicationRepository(db)
	svc := service.NewSubscriptionService(repo, appRepo)
	appSvc := service.NewApplicationService(appRepo)
	h := handler.NewSubscriptionHandler(svc)

	group := r.Group("/subscriptions", middleware.APIKeyAuth(appSvc))
	{
		group.GET("", handler.Wrap(h.ListByApplicationID))
		group.POST("", handler.Wrap(h.Create))
		group.GET("/:id", handler.Wrap(h.GetByID))
		group.PATCH("/:id", handler.Wrap(h.Update))
		group.DELETE("/:id", handler.Wrap(h.Delete))
	}

}
