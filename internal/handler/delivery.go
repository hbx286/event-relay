package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/hbx286/event-relay/internal/dto"
	"github.com/hbx286/event-relay/internal/errs"
	"github.com/hbx286/event-relay/internal/middleware"
	"github.com/hbx286/event-relay/internal/model"
	"github.com/hbx286/event-relay/internal/service"
	"github.com/hbx286/event-relay/internal/webhook"
)

type DeliveryHandler struct {
	service *service.DeliveryService
}

func NewDeliveryHandler(
	service *service.DeliveryService,
) *DeliveryHandler {
	return &DeliveryHandler{
		service: service,
	}
}

// GetByID 查询投递任务详情
// @Summary 获取投递任务详情
// @Tags 投递管理
// @Produce json
// @Security ApiKeyAuth
// @Param id path int64 true "投递任务ID"
// @Success 200 {object} dto.Response[dto.DeliveryResponse]
// @Failure 200 {object} dto.Response[any]
// @Router /api/v1/deliveries/{id} [get]
func (h *DeliveryHandler) GetByID(
	c *gin.Context,
) error {
	var path dto.IDRequest

	if err := c.ShouldBindUri(&path); err != nil {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "请求参数错误",
		}
	}

	appID, ok := middleware.GetApplicationID(c)
	if !ok || appID <= 0 {
		return &errs.BusinessError{
			Code:    errs.CodeForbidden,
			Message: "应用鉴权失败",
		}
	}

	ctx := c.Request.Context()

	delivery, err := h.service.GetByID(
		ctx,
		appID,
		path.ID,
	)
	if err != nil {
		return err
	}

	result := toDeliveryResponse(delivery)

	times, err := h.service.GetAttemptTimes(
		ctx, appID, path.ID,
	)
	if err != nil {
		return err
	}

	result.FirstAttemptAt = times.FirstAttemptAt
	result.LastAttemptAt = times.LastAttemptAt

	dto.SuccessResponse(
		c,
		http.StatusOK,
		result,
	)

	return nil
}

// 查询投递历史
// @Summary 获取投递历史
// @Description 根据投递任务ID分页查询投递执行记录，按照投递次数升序排列
// @Tags 投递管理
// @Produce json
// @Security ApiKeyAuth
// @Param id path int64 true "投递任务ID" minimum(1)
// @Param cursor query int32 false "分页游标（上一页最后一条记录的attempt_no）" minimum(1)
// @Param limit query int false "每页数量" default(20) minimum(1) maximum(100)
// @Success 200 {object} dto.Response[dto.CursorResponse[dto.DeliveryAttemptResponse]]
// @Failure 200 {object} dto.Response[any]
// @Router /api/v1/deliveries/{id}/attempts [get]
func (h *DeliveryHandler) ListAttempts(
	c *gin.Context,
) error {
	var path dto.IDRequest
	var req dto.CursorRequest[int32]

	if err := c.ShouldBindUri(&path); err != nil {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "请求参数错误",
		}
	}

	if err := c.ShouldBindQuery(&req); err != nil {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "分页参数错误",
		}
	}

	if req.Cursor != nil && *req.Cursor <= 0 {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "分页游标错误",
		}
	}

	appID, ok := middleware.GetApplicationID(c)
	if !ok || appID <= 0 {
		return &errs.BusinessError{
			Code:    errs.CodeForbidden,
			Message: "应用鉴权失败",
		}
	}

	attempts, hasMore, err := h.service.ListAttempts(
		c.Request.Context(),
		appID,
		path.ID,
		req.Cursor,
		req.Limit,
	)

	if err != nil {
		return err
	}

	result := make(
		[]dto.DeliveryAttemptResponse,
		len(attempts),
	)

	for i := range attempts {
		result[i] = toDeliveryAttemptResponse(
			&attempts[i],
		)
	}

	dto.SuccessResponse(
		c,
		http.StatusOK,
		dto.CursorResponse[dto.DeliveryAttemptResponse]{
			List:    result,
			HasMore: hasMore,
		},
	)

	return nil
}

// 查询事件关联的投递任务
// @Summary 获取事件投递任务列表
// @Description 根据事件ID分页查询关联的投递任务，按照任务ID升序排列；首次与最近尝试时间与详情一致，无尝试时为 null
// @Tags 投递管理
// @Produce json
// @Security ApiKeyAuth
// @Param id path int64 true "事件ID" minimum(1)
// @Param cursor query int64 false "分页游标（上一页最后一条记录的ID）" minimum(1)
// @Param limit query int false "每页数量" default(20) minimum(1) maximum(100)
// @Success 200 {object} dto.Response[dto.CursorResponse[dto.DeliveryResponse]]
// @Failure 200 {object} dto.Response[any]
// @Router /api/v1/events/{id}/deliveries [get]
func (h *DeliveryHandler) ListByEventID(
	c *gin.Context,
) error {
	var path dto.IDRequest
	var req dto.CursorRequest[int64]

	// 校验路径参数
	if err := c.ShouldBindUri(&path); err != nil {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "请求参数错误",
		}
	}

	// 校验分页参数
	if err := c.ShouldBindQuery(&req); err != nil {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "分页参数错误",
		}
	}

	// 校验游标是否合法
	if req.Cursor != nil && *req.Cursor <= 0 {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "分页游标错误",
		}
	}

	// 获取已经通过鉴权的应用ID
	appID, ok := middleware.GetApplicationID(c)
	if !ok || appID <= 0 {
		return &errs.BusinessError{
			Code:    errs.CodeForbidden,
			Message: "应用鉴权失败",
		}
	}

	// 查询事件关联的投递任务
	deliveries, hasMore, err := h.service.ListByEventID(
		c.Request.Context(),
		appID,
		path.ID,
		req.Cursor,
		req.Limit,
	)

	if err != nil {
		return err
	}

	// 将数据库模型转换为响应DTO
	result := make(
		[]dto.DeliveryResponse,
		len(deliveries),
	)

	for i := range deliveries {
		result[i] = toDeliveryResponse(&deliveries[i])
	}

	// 返回统一分页响应
	dto.SuccessResponse(
		c,
		http.StatusOK,
		dto.CursorResponse[dto.DeliveryResponse]{
			List:    result,
			HasMore: hasMore,
		},
	)

	return nil
}

// 重放失败的投递任务
// @Summary 手动重放投递任务
// @Description 对已经失败的投递任务创建新的投递任务，相同幂等Key不会重复创建
// @Tags 投递管理
// @Produce json
// @Security ApiKeyAuth
// @Param id path int64 true "原始投递任务ID" minimum(1)
// @Param Idempotency-Key header string true "重放幂等Key" maxlength(128)
// @Success 200 {object} dto.Response[dto.ReplayDeliveryResponse]
// @Failure 200 {object} dto.Response[any]
// @Router /api/v1/deliveries/{id}/replay [post]
func (h *DeliveryHandler) Replay(
	c *gin.Context,
) error {
	// 1. 校验路径参数
	var path dto.IDRequest

	if err := c.ShouldBindUri(&path); err != nil {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "请求参数错误",
		}
	}

	// 2. 获取当前应用ID
	appID, ok := middleware.GetApplicationID(c)

	if !ok || appID <= 0 {
		return &errs.BusinessError{
			Code:    errs.CodeForbidden,
			Message: "应用鉴权失败",
		}
	}

	// 3. 获取重放幂等Key
	replayKey := c.GetHeader("Idempotency-Key")

	// 4. 执行重放操作
	delivery, created, err := h.service.Replay(
		c.Request.Context(),
		appID,
		path.ID,
		replayKey,
	)

	if err != nil {
		return err
	}

	// 5. 返回重放任务信息
	dto.SuccessResponse(
		c,
		http.StatusOK,
		dto.ReplayDeliveryResponse{
			ID:         delivery.ID,
			ReplayOfID: path.ID,
			Created:    created,
		},
	)

	return nil
}

func toDeliveryResponse(
	delivery *model.Delivery,
) dto.DeliveryResponse {
	result := dto.DeliveryResponse{
		FirstAttemptAt: delivery.FirstAttemptAt,
		LastAttemptAt:  delivery.LastAttemptAt,
		ID:             delivery.ID,
		EventID:        delivery.EventID,
		SubscriptionID: delivery.SubscriptionID,

		Endpoint:    delivery.Endpoint,
		TimeoutMS:   delivery.TimeoutMS,
		MaxAttempts: delivery.MaxAttempts,

		Status:       string(delivery.Status),
		AttemptCount: delivery.AttemptCount,

		ReplayOfID: delivery.ReplayOfID,
		CreatedAt:  delivery.CreatedAt,
		UpdatedAt:  delivery.UpdatedAt,
	}

	// 只有等待调度的任务才具有下一次执行时间
	if delivery.Status == model.DeliveryPending ||
		delivery.Status == model.DeliveryRetrying {
		next := delivery.NextAttemptAt
		result.NextAttemptAt = &next
	}

	return result
}

func toDeliveryAttemptResponse(
	attempt *model.DeliveryAttempt,
) dto.DeliveryAttemptResponse {
	return dto.DeliveryAttemptResponse{
		ID:           attempt.ID,
		DeliveryID:   attempt.DeliveryID,
		AttemptNo:    attempt.AttemptNo,
		Status:       string(attempt.Status),
		HTTPStatus:   attempt.HTTPStatus,
		DurationMS:   attempt.DurationMS,
		ErrorMessage: webhook.SafeStoredError(attempt.ErrorMessage),
		StartedAt:    attempt.StartedAt,
		FinishedAt:   attempt.FinishedAt,
	}
}
