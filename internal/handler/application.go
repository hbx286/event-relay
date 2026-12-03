package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/hbx286/event-relay/internal/dto"
	"github.com/hbx286/event-relay/internal/errs"
	"github.com/hbx286/event-relay/internal/model"
	"github.com/hbx286/event-relay/internal/response"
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

// 创建应用
// @Summary 创建应用
// @Description 创建应用
// @Tags 应用管理
// @Accept json
// @Produce json
// @Param body body dto.CreateApplicationRequest true "创建应用请求"
// @Success 200 {object} response.Response[dto.ApplicationResponse]
// @Failure 200 {object} response.Response[any]
// @Router /api/v1/applications/{id} [post]
func (h *ApplicationHandler) Create(c *gin.Context) error {
	var req dto.CreateApplicationRequest

	// 1. 绑定并校验 JSON 参数
	if err := c.ShouldBindJSON(&req); err != nil {
		return &errs.BusinessError{
			Code:    40000,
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
	response.Success(c, http.StatusCreated, result)

	return nil
}

// 查询应用详情接口
// @Summary 获取应用详情
// @Description 根据应用 ID 获取应用详细信息
// @Tags 应用管理
// @Produce json
// @Param id path int true "应用ID"
// @Success 200 {object} response.Response[dto.ApplicationResponse]
// @Failure 200 {object} response.Response[any]
// @Router /api/v1/applications/{id} [get]
func (h *ApplicationHandler) GetByID(c *gin.Context) error {
	// 1. 获取路径参数并转换为 10 进制, 按有符号 64 位整数的范围解析
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)

	// 校验 ID 格式及取值范围
	if err != nil || id <= 0 {
		return &errs.BusinessError{
			Code:    40000,
			Message: "无效的应用ID",
		}
	}

	// 2. 调用 Service
	app, err := h.service.GetByID(
		c.Request.Context(),
		id,
	)

	if err != nil {
		return err
	}

	// 3. 返回响应
	response.Success(
		c,
		http.StatusOK,
		toApplicationResponse(app),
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
