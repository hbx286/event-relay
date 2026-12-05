package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/hbx286/event-relay/internal/dto"
	"github.com/hbx286/event-relay/internal/errs"
	"github.com/hbx286/event-relay/internal/middleware"
	"github.com/hbx286/event-relay/internal/model"
	"github.com/hbx286/event-relay/internal/service"
)

type SubscriptionHandler struct {
	service *service.SubscriptionService
}

func NewSubscriptionHandler(
	service *service.SubscriptionService,
) *SubscriptionHandler {
	return &SubscriptionHandler{
		service: service,
	}
}

// 获取订阅列表
// @Summary 获取订阅列表
// @Description 获取订阅列表
// @Tags 订阅管理
// @Produce json
// @Param cursor query int64 false "分页游标"
// @Param limit query int false "每页数量" default(20) minimum(1) maximum(100)
// @Success 200 {object} dto.CursorResponse[dto.SubscriptionResponse]
// @Failure 200 {object} dto.Response[any]
// @Router /api/v1/subscriptions [get]
func (h *SubscriptionHandler) List(c *gin.Context) error {
	var req dto.CursorRequest[int64]

	if err := c.ShouldBindQuery(&req); err != nil {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "请求参数错误",
		}
	}

	subs, hasMore, err := h.service.List(
		c.Request.Context(),
		req.Cursor,
		req.Limit,
	)
	if err != nil {
		return err
	}
	result := make([]dto.SubscriptionResponse, len(subs))
	for index, value := range subs {
		result[index] = toSubscriptionResponse(&value)
	}

	dto.SuccessResponse(
		c,
		http.StatusOK,
		dto.CursorResponse[dto.SubscriptionResponse]{
			List:    result,
			HasMore: hasMore,
		},
	)

	return nil
}

// 查询应用下的订阅
// @Summary 获取应用下的订阅列表
// @Description 获取应用下的订阅列表
// @Tags 订阅管理
// @Produce json
// @Security ApiKeyAuth
// @Param id path int64 true "应用ID"
// @Param cursor query int64 false "分页游标"
// @Param limit query int false "每页数量" default(20) minimum(1) maximum(100)
// @Success 200 {object} dto.CursorResponse[dto.SubscriptionResponse]
// @Failure 200 {object} dto.Response[any]
// @Router /api/v1/applications/{id}/subscriptions [get]
func (h *SubscriptionHandler) ListByApplicationID(c *gin.Context) error {
	var path *dto.IDRequest
	if err := c.ShouldBindUri(&path); err != nil {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "请求参数错误",
		}
	}

	var cursorReq *dto.CursorRequest[int64]
	if err := c.ShouldBindQuery(&cursorReq); err != nil {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "请求参数错误",
		}
	}
	subs, hasMore, err := h.service.ListByApplicationID(
		c.Request.Context(),
		path.ID,
		cursorReq.Cursor,
		cursorReq.Limit,
	)
	if err != nil {
		return err
	}
	result := make([]dto.SubscriptionResponse, len(subs))
	for i, v := range subs {
		result[i] = toSubscriptionResponse(&v)
	}
	dto.SuccessResponse(
		c,
		http.StatusOK,
		dto.CursorResponse[dto.SubscriptionResponse]{
			List:    result,
			HasMore: hasMore,
		},
	)
	return nil
}

// 查询订阅详情
// @Summary 获取订阅详情
// @Description 获取订阅详情
// @Tags 订阅管理
// @Produce json
// @Security ApiKeyAuth
// @Param id path int64 true "订阅ID"
// @Success 200 {object} dto.Response[dto.SubscriptionResponse]
// @Failure 200 {object} dto.Response[any]
// @Router /api/v1/subscriptions/{id} [get]
func (h *SubscriptionHandler) GetByID(c *gin.Context) error {
	var path *dto.IDRequest
	if err := c.ShouldBindUri(&path); err != nil {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "请求参数错误",
		}
	}
	appID, _ := middleware.GetApplicationID(c)
	sub, err := h.service.GetByID(
		c.Request.Context(),
		path.ID,
		appID,
	)
	if err != nil {
		return err
	}
	dto.SuccessResponse(
		c,
		http.StatusOK,
		toSubscriptionResponse(sub),
	)
	return nil
}

// 创建订阅
// @Summary 创建订阅
// @Description 创建订阅
// @Tags 订阅管理
// @Accept json
// @Produce json
// @Security ApiKeyAuth
// @Param body body dto.CreateSubscriptionRequest true "创建订阅请求"
// @Success 200 {object} dto.Response[dto.SubscriptionResponse]
// @Failure 200 {object} dto.Response[any]
// @Router /api/v1/subscriptions [post]
func (h *SubscriptionHandler) Create(c *gin.Context) error {
	var req *dto.CreateSubscriptionRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "请求参数错误",
		}
	}
	appID, _ := c.Get(middleware.ApplicationIDKey)
	data := make(map[string]any)
	data["name"] = req.Name
	data["event_type"] = req.EventType
	data["endpoint"] = req.Endpoint
	data["enabled"] = req.Enabled
	data["timeout_ms"] = req.TimeoutMS
	data["max_attempts"] = req.MaxAttempts
	data["application_id"] = appID

	sub, err := h.service.Create(c.Request.Context(), data)
	if err != nil {
		return err
	}
	dto.SuccessResponse(
		c,
		http.StatusOK,
		toSubscriptionResponse(sub),
	)
	return nil
}

// 更新订阅
// @Summary 更新订阅
// @Description 更新订阅
// @Tags 订阅管理
// @Accept json
// @Produce json
// @Security ApiKeyAuth
// @Param id path int64 true "订阅ID"
// @Param body body dto.UpdateSubscriptionRequest true "更新订阅请求"
// @Success 200 {object} dto.Response[any]
// @Failure 200 {object} dto.Response[any]
// @Router /api/v1/subscriptions/{id} [patch]
func (h *SubscriptionHandler) Update(c *gin.Context) error {
	var path *dto.IDRequest
	if err := c.ShouldBindUri(&path); err != nil {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "请求参数错误",
		}
	}

	var req *dto.UpdateSubscriptionRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "请求参数错误",
		}
	}

	data := make(map[string]any)
	if req.Name != nil {
		data["name"] = req.Name
	}
	if req.EventType != nil {
		data["event_type"] = req.EventType
	}
	if req.Endpoint != nil {
		data["endpoint"] = req.Endpoint
	}
	if req.Enabled != nil {
		data["enabled"] = req.Enabled
	}
	if req.TimeoutMS != nil {
		data["timeout_ms"] = req.TimeoutMS
	}
	if req.MaxAttempts != nil {
		data["max_attempts"] = req.MaxAttempts
	}

	appID, _ := middleware.GetApplicationID(c)
	err := h.service.Update(c.Request.Context(), path.ID, appID, data)
	if err != nil {
		return err
	}
	dto.SuccessResponse[any](c, http.StatusOK, nil)
	return nil
}

// 删除订阅
// @Summary 删除订阅
// @Description 删除订阅
// @Tags 订阅管理
// @Produce json
// @Security ApiKeyAuth
// @Param id path int64 true "订阅ID"
// @Success 200 {object} dto.Response[any]
// @Failure 200 {object} dto.Response[any]
// @Router /api/v1/subscriptions/{id} [delete]
func (h *SubscriptionHandler) Delete(c *gin.Context) error {
	var req *dto.IDRequest

	if err := c.ShouldBindUri(&req); err != nil {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "请求参数错误",
		}
	}
	appID, _ := middleware.GetApplicationID(c)
	err := h.service.Delete(c.Request.Context(), req.ID, appID)
	if err != nil {
		return err
	}
	dto.SuccessResponse[any](c, http.StatusOK, nil)
	return nil
}

func toSubscriptionResponse(
	sub *model.Subscription,
) dto.SubscriptionResponse {
	return dto.SubscriptionResponse{
		ID:          sub.ID,
		Name:        sub.Name,
		EventType:   sub.EventType,
		Endpoint:    sub.Endpoint,
		Enabled:     sub.Enabled,
		TimeoutMS:   sub.TimeoutMS,
		MaxAttempts: sub.MaxAttempts,
		CreatedAt:   sub.CreatedAt,
		UpdatedAt:   sub.UpdatedAt,
	}

}
