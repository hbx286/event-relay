package webhook

import (
	"context"
	"errors"
)

var (
	ErrEndpointNotAllowed = errors.New("回调地址不在白名单中")
	ErrInvalidTimeout     = errors.New("非法超时时间")
	ErrInvalidRequest     = errors.New("非法 HTTP 请求")
	ErrTransport          = errors.New("HTTP 传输失败")
)

func SafeErrorMessage(err error) string {
	switch {
	case err == nil:
		return ""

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

	case errors.Is(err, ErrTransport):
		return "HTTP 网络传输失败"

	default:
		return "内部投递错误"
	}
}
