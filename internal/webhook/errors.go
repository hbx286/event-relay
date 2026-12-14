package webhook

import (
	"context"
	"errors"
	"fmt"
)

var (
	ErrEndpointNotAllowed = errors.New("回调地址不在白名单中")
	ErrInvalidTimeout     = errors.New("非法超时时间")
	ErrInvalidRequest     = errors.New("非法 HTTP 请求")
	ErrResponseBody       = errors.New("响应体读取失败")
	ErrEventLookup        = errors.New("事件查询暂时失败")
	ErrEventMissing       = errors.New("原始事件不存在")
	ErrSerialization      = errors.New("事件序列化失败")
	ErrTransport          = errors.New("HTTP 传输失败")
)

func SafeErrorMessage(err error) string {
	switch {
	case err == nil:
		return ""

	case errors.Is(err, ErrResponseBody):
		return "响应体读取失败或超限"

	case errors.Is(err, context.Canceled):
		return "投递任务已取消"

	case errors.Is(err, context.DeadlineExceeded):
		return "HTTP 请求超时"

	case errors.Is(err, ErrEndpointNotAllowed):
		return "回调地址不在白名单中"

	case errors.Is(err, ErrInvalidTimeout):
		return "非法超时时间"

	case errors.Is(err, ErrInvalidRequest):
		return "非法 HTTP 请求"

	case errors.Is(err, ErrEventLookup):
		return "事件查询暂时失败"
	case errors.Is(err, ErrEventMissing):
		return "原始事件不存在"
	case errors.Is(err, ErrSerialization):
		return "事件序列化失败"
	case errors.Is(err, ErrTransport):
		return "HTTP 网络传输失败"

	default:
		return "内部投递错误"
	}
}

// SafeStoredError prevents old raw URL/SQL errors from being exposed through the API.
func SafeStoredError(message *string) *string {
	if message == nil {
		return nil
	}
	safe := "历史投递错误（详情已隐藏）"
	switch *message {
	case "投递任务已取消", "HTTP 请求超时", "回调地址不在白名单中", "非法超时时间", "非法 HTTP 请求", "HTTP 网络传输失败", "内部投递错误", "事件查询暂时失败", "原始事件不存在", "事件序列化失败", "响应体读取失败或超限", "任务租约过期，投递结果未知", "旧版空租约修复，投递结果未知", "旧版在途投递结果未知，开始时间取旧记录更新时间":
		safe = *message
	default:
		var status int
		if n, err := fmt.Sscanf(*message, "HTTP %d", &status); err == nil && n == 1 && status >= 100 && status <= 599 && *message == fmt.Sprintf("HTTP %d", status) {
			safe = *message
		}
	}
	return &safe
}
