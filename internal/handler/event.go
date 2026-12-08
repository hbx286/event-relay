package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/hbx286/event-relay/internal/dto"
	"github.com/hbx286/event-relay/internal/errs"
	"github.com/hbx286/event-relay/internal/middleware"
	"github.com/hbx286/event-relay/internal/model"
	"github.com/hbx286/event-relay/internal/service"
)

const MaxRequestBodySize = 1024 * 1024

type EventHandler struct {
	service *service.EventService
}

// 初始化 EventHandler
func NewEventHandler(
	service *service.EventService,
) *EventHandler {
	return &EventHandler{
		service: service,
	}
}

// 发布事件
// @Summary 发布事件
// @Description 发布事件
// @Tags 事件管理
// @Accept json
// @Produce json
// @Security ApiKeyAuth
// @Param body body dto.PublishEventRequest true "发布事件请求"
// @Success 202 {object} dto.Response[dto.PublishEventResponse]
// @Failure 200 {object} dto.Response[any]
// @Router /api/v1/events [post]
func (h *EventHandler) Publish(c *gin.Context) error {
	// 限制 HTTP 请求体大小，最大为 1 MiB
	c.Request.Body = http.MaxBytesReader(
		c.Writer,
		c.Request.Body,
		MaxRequestBodySize,
	)

	var req dto.PublishEventRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		// 判断是否超过请求体大小限制
		var maxBytesErr *http.MaxBytesError

		if errors.As(err, &maxBytesErr) {
			return &errs.BusinessError{
				Code:    errs.CodeRequestBodyTooLarge,
				Message: "请求体不能超过 1 MiB",
			}
		}

		// 其他 JSON 解析或参数校验错误
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "请求参数错误",
		}
	}

	appID, ok := middleware.GetApplicationID(c)
	if !ok || appID < 0 {
		return &errs.BusinessError{
			Code:    errs.CodeForbidden,
			Message: "未携带授权参数, 中间件鉴权失败",
		}
	}

	event, err := h.service.Publish(c.Request.Context(), appID, req)
	if err != nil {
		return err
	}

	dto.SuccessResponse(
		c,
		http.StatusAccepted,
		toPublishEventResponse(event),
	)

	return nil
}

// 将事件数据库模型转换为接口响应模型
func toPublishEventResponse(
	event *model.Event,
) dto.PublishEventResponse {
	return dto.PublishEventResponse{
		ID:      event.ID,
		EventID: event.ExternalEventID,
	}
}
