package router

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/hbx286/event-relay/internal/handler"
	"github.com/hbx286/event-relay/internal/middleware"
	"github.com/hbx286/event-relay/internal/repository"
	"github.com/hbx286/event-relay/internal/service"
)

func registerEventRoutes(
	r *gin.RouterGroup,
	db *gorm.DB,
) {
	svc := service.NewEventService(db)
	h := handler.NewEventHandler(svc)
	appRepo := repository.NewApplicationRepository(db)
	appSvc := service.NewApplicationService(appRepo)

	group := r.Group("/events", middleware.APIKeyAuth(appSvc))
	{
		group.POST("", handler.Wrap(h.Publish))
	}
}
