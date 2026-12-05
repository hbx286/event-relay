package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/hbx286/event-relay/internal/dto"
	"github.com/hbx286/event-relay/internal/errs"
	"github.com/hbx286/event-relay/internal/model"
	"github.com/hbx286/event-relay/internal/service"
)

type ApplicationHandler struct {
	service *service.ApplicationService
}

// 初始化 Handler
func NewApplicationHandler(
	service *service.ApplicationService,
) *ApplicationHandler {
	return &ApplicationHandler{
		service: service,
	}
}

// 获取应用列表
// @Summary 获取应用列表
// @Description 获取应用列表
// @Tags 应用管理
// @Produce json
// @Param cursor query int64 false "分页游标"
// @Param limit query int false "每页数量" default(20) minimum(1) maximum(100)
// @Success 200 {object} dto.CursorResponse[dto.ApplicationResponse]
// @Failure 200 {object} dto.Response[any]
// @Router /api/v1/applications [get]
func (h *ApplicationHandler) List(c *gin.Context) error {
	var req dto.CursorRequest[int64]
	if err := c.ShouldBindQuery(&req); err != nil {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "请求参数错误",
		}
	}

	apps, hasMore, err := h.service.GetList(c.Request.Context(), req.Cursor, req.Limit)
	if err != nil {
		return err
	}
	result := make([]dto.ApplicationResponse, len(apps))
	for i, value := range apps {
		result[i] = toApplicationResponse(&value)
	}

	dto.SuccessResponse(
		c,
		http.StatusOK,
		dto.CursorResponse[dto.ApplicationResponse]{
			List:    result,
			HasMore: hasMore,
		},
	)
	return nil
}

// 创建应用
// @Summary 创建应用
// @Description 创建应用
// @Tags 应用管理
// @Accept json
// @Produce json
// @Param body body dto.CreateApplicationRequest true "创建应用请求"
// @Success 200 {object} dto.Response[dto.ApplicationResponse]
// @Failure 200 {object} dto.Response[any]
// @Router /api/v1/applications [post]
func (h *ApplicationHandler) Create(c *gin.Context) error {
	var req dto.CreateApplicationRequest

	// 1. 绑定并校验 JSON 参数
	if err := c.ShouldBindJSON(&req); err != nil {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "请求参数错误",
		}
	}

	// 2. 调用 Service 执行业务逻辑
	app, apiKey, err := h.service.Create(
		c.Request.Context(),
		req.Name,
		req.Description,
	)

	if err != nil {
		return err
	}

	// 3. 构建响应对象
	result := dto.CreateApplicationResponse{
		ApplicationResponse: toApplicationResponse(app),
		APIKey:              apiKey,
	}

	// 防止包含 API Key 的响应被 HTTP 缓存
	c.Header("Cache-Control", "no-store")

	// 4. 返回统一响应
	dto.SuccessResponse(c, http.StatusOK, result)

	return nil
}

// 查询应用详情接口
// @Summary 获取应用详情
// @Description 根据应用 ID 获取应用详细信息
// @Tags 应用管理
// @Produce json
// @Param id path int true "应用ID"
// @Success 200 {object} dto.Response[dto.ApplicationResponse]
// @Failure 200 {object} dto.Response[any]
// @Router /api/v1/applications/{id} [get]
func (h *ApplicationHandler) GetByID(c *gin.Context) error {
	// 1. 获取路径参数并转换为 10 进制, 按有符号 64 位整数的范围解析
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)

	// 校验 ID 格式及取值范围
	if err != nil || id <= 0 {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "请求参数错误",
		}
	}

	// 2. 调用 Service
	app, err := h.service.GetByID(c.Request.Context(), id)

	if err != nil {
		return err
	}

	// 3. 返回响应
	dto.SuccessResponse(
		c,
		http.StatusOK,
		toApplicationResponse(app),
	)

	return nil
}

// 更新应用
// @Summary 更新应用
// @Description 更新应用
// @Tags 应用管理
// @Accept json
// @Produce json
// @Param id path int true "应用ID"
// @Param body body dto.UpdateApplicationRequest true "更新应用请求"
// @Success 200 {object} dto.Response[any]
// @Failure 200 {object} dto.Response[any]
// @Router /api/v1/applications/{id} [patch]
func (h *ApplicationHandler) Update(c *gin.Context) error {
	var req dto.UpdateApplicationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "请求参数错误",
		}
	}

	var path dto.IDRequest

	if err := c.ShouldBindUri(&path); err != nil {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "请求参数错误",
		}
	}

	data := make(map[string]any)

	if req.Name != nil {
		data["name"] = *req.Name
	}

	if req.Description != nil {
		data["description"] = *req.Description
	}

	if req.Enabled != nil {
		data["enabled"] = *req.Enabled
	}

	if len(data) == 0 {
		dto.SuccessResponse[any](c, http.StatusOK, nil)
		return nil
	}

	err := h.service.UpdateByID(c.Request.Context(), path.ID, data)
	if err != nil {
		return err
	}

	dto.SuccessResponse[any](c, http.StatusOK, nil)
	return nil
}

// 删除应用
// @Summary 删除应用
// @Description 删除应用
// @Tags 应用管理
// @Produce json
// @Param id path int true "应用ID"
// @Success 200 {object} dto.Response[any]
// @Failure 200 {object} dto.Response[any]
// @Router /api/v1/applications/{id} [delete]
func (h *ApplicationHandler) Delete(c *gin.Context) error {
	var req dto.IDRequest

	if err := c.ShouldBindUri(&req); err != nil {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "请求参数错误",
		}
	}

	err := h.service.Delete(c.Request.Context(), req.ID)
	if err != nil {
		return err
	}

	dto.SuccessResponse[any](c, http.StatusOK, nil)
	return nil
}

// 查询应用下的订阅
// @Summary 获取应用下的订阅列表
// @Description 获取应用下的订阅列表
// @Tags 应用管理
// @Produce json
// @Param id path int64 true "应用ID"
// @Param cursor query int64 false "分页游标"
// @Param limit query int false "每页数量" default(20) minimum(1) maximum(100)
// @Success 200 {object} dto.CursorResponse[dto.SubscriptionResponse]
// @Failure 200 {object} dto.Response[any]
// @Router /api/v1/applications/{id}/subscriptions [get]
func (h *SubscriptionHandler) ListSubscription(c *gin.Context) error {
	var path dto.IDRequest
	if err := c.ShouldBindUri(&path); err != nil {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "请求参数错误",
		}
	}

	var cursorReq dto.CursorRequest[int64]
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

// 将数据库实体转换为响应 DTO
func toApplicationResponse(
	app *model.Application,
) dto.ApplicationResponse {
	return dto.ApplicationResponse{
		ID:          app.ID,
		Name:        app.Name,
		Description: app.Description,
		Enabled:     app.Enabled,
		CreatedAt:   app.CreatedAt,
		UpdatedAt:   app.UpdatedAt,
	}
}
