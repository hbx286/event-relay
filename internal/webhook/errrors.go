package webhook

import "errors"

var (
	ErrEndpointNotAllowed = errors.New("回调地址不在白名单中")
	ErrInvalidTimeout     = errors.New("非法超时时间")
	ErrInvalidRequest     = errors.New("非法 HTTP 请求")
	ErrTransport          = errors.New("HTTP 传输失败")
)
