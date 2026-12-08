package webhook

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"time"
)

const MaxResponseBodySize = 64 * 1024

type DeliveryResult struct {
	StatusCode   int
	Duration     time.Duration
	ResponseBody []byte
}

// 判断 HTTP 响应是否成功
func (r *DeliveryResult) IsSuccess() bool {
	if r.StatusCode >= 200 && r.StatusCode < 300 {
		return true
	}
	return false
}

type WebhookClient struct {
	client           *http.Client
	allowedEndpoints map[string]struct{}
}

func NewWebhookClient(
	allowedEndpoints []string,
) *WebhookClient {

	// 初始化 HTTP Client，禁止自动重定向
	client := &http.Client{
		CheckRedirect: func(
			req *http.Request,
			via []*http.Request,
		) error {
			return http.ErrUseLastResponse
		},
	}

	// 初始化白名单集合
	endpoints := make(map[string]struct{}, len(allowedEndpoints))

	// 将地址逐个加入白名单
	for _, endpoint := range allowedEndpoints {
		endpoints[endpoint] = struct{}{}
	}

	// 返回 WebhookClient 实例
	return &WebhookClient{
		client:           client,
		allowedEndpoints: endpoints,
	}
}

// 发送 Webhook 请求
func (c *WebhookClient) Send(
	ctx context.Context,
	endpoint string,
	payload []byte,
	timeout time.Duration,
) (*DeliveryResult, error) {

	// 初始化 DeliveryResult
	// 即使请求失败，也需要尽可能返回执行耗时
	result := &DeliveryResult{}

	// 校验 endpoint 是否存在于允许访问的地址集合中
	// 如果不存在，返回错误
	if _, ok := c.allowedEndpoints[endpoint]; !ok {
		return result, errors.New("回调地址不在白名单中")
	}

	// 校验 timeout 是否大于 0
	if timeout < 0 {
		return result, errors.New("超时时间必须大于 0")
	}

	// 使用 context.WithTimeout 创建请求级 Context
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	// 使用 defer 释放 Context
	defer cancel()

	// 记录请求开始时间
	start := time.Now()

	// 构造 HTTP POST 请求
	// 使用 http.NewRequestWithContext
	// 使用 bytes.NewReader 包装 payload
	req, err := http.NewRequestWithContext(
		reqCtx,
		http.MethodPost,
		endpoint,
		bytes.NewReader(payload),
	)
	if err != nil {
		result.Duration = time.Since(start)
		return result, err
	}

	// 设置 Content-Type 为 application/json
	req.Header.Set("Content-Type", "application/json")

	// 调用 http.Client.Do 发送请求
	resp, err := c.client.Do(req)

	// 如果请求失败, 记录已耗费时间
	if err != nil {
		result.Duration = time.Since(start)
		return result, err
	}

	// 使用 defer 关闭 Response Body
	defer resp.Body.Close()

	// 保存 HTTP 状态码
	result.StatusCode = resp.StatusCode

	// 限制响应体读取大小
	// 最多读取 MaxResponseBodySize + 1 字节
	reader := io.LimitReader(
		resp.Body,
		MaxResponseBodySize+1,
	)

	// 读取响应体
	// 如果读取失败，记录耗时并返回错误
	body, err := io.ReadAll(reader)
	if err != nil {
		result.Duration = time.Since(start)
		return result, err
	}

	// 判断响应体是否超过大小限制
	// 如果超过，记录耗时并返回错误
	if len(body) > MaxResponseBodySize {
		result.Duration = time.Since(start)
		return result, errors.New("响应体超过大小限制")
	}

	// 保存响应体及请求执行耗时
	result.ResponseBody = body
	result.Duration = time.Since(start)

	// 返回 DeliveryResult 和 nil
	return result, nil
}
