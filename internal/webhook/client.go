package webhook

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"sync/atomic"
	"time"

	"github.com/hbx286/event-relay/internal/config"
)

const MaxResponseBodySize = 64 * 1024

type DeliveryResult struct {
	RequestStarted bool
	StatusCode     int
	Duration       time.Duration
	ResponseBody   []byte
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
	cfg config.HTTPConfig,
) *WebhookClient {

	// 初始化 HTTP Client，禁止自动重定向
	client := &http.Client{
		Transport: newTransport(cfg),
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
		return result, ErrEndpointNotAllowed
	}

	// 校验 timeout 是否大于 0
	if timeout <= 0 {
		return result, ErrInvalidTimeout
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
		return result, fmt.Errorf(
			"%w: %w", ErrInvalidRequest, err,
		)
	}

	// 设置 Content-Type 为 application/json
	req.Header.Set("Content-Type", "application/json")

	if err := ctx.Err(); err != nil {
		return result, err
	}
	var started atomic.Bool
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), &httptrace.ClientTrace{
		WroteHeaders: func() { started.Store(true) },
	}))
	// 调用 http.Client.Do 发送请求
	resp, err := c.client.Do(req)
	result.RequestStarted = started.Load()

	// 如果请求失败, 记录已耗费时间
	if err != nil {
		result.Duration = time.Since(start)
		return result, fmt.Errorf(
			"%w: %w", ErrTransport, err,
		)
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
		return result, fmt.Errorf("%w: %w", ErrResponseBody, err)
	}

	// 判断响应体是否超过大小限制
	// 如果超过，记录耗时并返回错误
	if len(body) > MaxResponseBodySize {
		result.Duration = time.Since(start)
		return result, ErrResponseBody
	}

	// 保存响应体及请求执行耗时
	result.ResponseBody = body
	result.Duration = time.Since(start)

	// 返回 DeliveryResult 和 nil
	return result, nil
}

func newTransport(cfg config.HTTPConfig) *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()

	// 全局最大空闲连接数量
	transport.MaxIdleConns = cfg.MaxIdleConns

	// 每个 Host 最大空闲连接数量
	transport.MaxIdleConnsPerHost = cfg.MaxIdleConnsPerHost

	// 每个 Host 最大连接总数
	transport.MaxConnsPerHost = cfg.MaxConnsPerHost

	// 空闲连接存活时间
	transport.IdleConnTimeout = cfg.IdleConnTimeout

	// TLS 握手超时时间
	transport.TLSHandshakeTimeout = cfg.TLSHandshakeTimeout

	// HTTP Keep-Alive 开启
	transport.DisableKeepAlives = false

	dialer := &net.Dialer{
		// 建立网络连接的超时时间
		Timeout: cfg.DialTimeout,

		// TCP KeepAlive 探测配置, 用于检测空闲 TCP 连接是否仍然有效
		KeepAlive: cfg.TCPKeepAlive,
	}
	// 将 Dialer 的连接建立方法交给 Transport
	transport.DialContext = dialer.DialContext
	return transport
}

// Close 负责释放 HTTP Client 的空闲连接资源
func (c *WebhookClient) Close() {
	// 关闭连接池中所有空闲的连接
	// 不会强制中断正在执行的 HTTP 请求
	c.client.CloseIdleConnections()
}
