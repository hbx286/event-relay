package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"
)

// Webhook 接收记录
type Record struct {
	Path       string          `json:"path"`
	Payload    json.RawMessage `json:"payload"`
	ReceivedAt time.Time       `json:"received_at"`
}

var (
	records = make([]Record, 0)
	mu      sync.Mutex
)

const MaxRequestBodySize = 1024 * 1024

// 读取并保存 Webhook 请求数据
func saveRecord(
	w http.ResponseWriter,
	r *http.Request,
) error {
	// 1. 使用 http.MaxBytesReader 限制请求体大小
	// 最大允许 1 MiB
	r.Body = http.MaxBytesReader(w, r.Body, MaxRequestBodySize)

	// 2. 使用 io.ReadAll 读取请求体
	body, err := io.ReadAll(r.Body)

	// 3. 判断读取是否失败
	if err != nil {
		return errors.New("非法 JSON 请求体")
	}

	// 4. 使用 json.Valid 校验 JSON 合法性
	if !json.Valid(body) || bytes.Equal(bytes.TrimSpace(body), []byte("null")) {
		return err
	}

	// 5. 构造 Record
	// Path = r.URL.Path
	// Payload = 接收到的 JSON 数据
	// ReceivedAt = time.Now()
	record := Record{
		Path:       r.URL.Path,
		Payload:    body,
		ReceivedAt: time.Now(),
	}

	// 6. 使用 mu.Lock() 获取互斥锁
	mu.Lock()

	// 7. 使用 defer mu.Unlock() 释放互斥锁
	defer mu.Unlock()

	// 8. 使用 append 将记录加入 records
	records = append(records, record)

	// 9. 返回 nil
	return nil
}

// 模拟正常接收 Webhook
func successHandler(
	w http.ResponseWriter,
	r *http.Request,
) {
	// 1. 调用 saveRecord 保存接收记录
	err := saveRecord(w, r)

	// 2. 如果保存失败
	// 根据错误类型返回 HTTP 400 或 413
	// return
	if err != nil {
		var maxBytesErr *http.MaxBytesError

		if errors.As(err, &maxBytesErr) {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}

		w.WriteHeader(http.StatusBadRequest)
		return
	}

	// 3. 设置 Content-Type 为 application/json
	w.Header().Set("Content-Type", "application/json")

	// 4. 返回 HTTP 200
	w.WriteHeader(http.StatusOK)

	// 5. 写入响应内容
	// {"message":"success"}
	if err := json.NewEncoder(w).Encode(map[string]string{
		"message": "success",
	}); err != nil {
		slog.Error("写入响应失败", "error", err)
	}
}

// 模拟 Webhook 接收失败
func failureHandler(
	w http.ResponseWriter,
	r *http.Request,
) {
	// 1. 调用 saveRecord 保存接收记录
	err := saveRecord(w, r)

	// 2. 处理保存失败的情况
	if err != nil {
		var maxBytesErr *http.MaxBytesError

		if errors.As(err, &maxBytesErr) {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}

		w.WriteHeader(http.StatusBadRequest)
		return
	}

	// 3. 设置 Content-Type 为 application/json
	w.Header().Set("Content-Type", "application/json")

	// 4. 返回 HTTP 503
	w.WriteHeader(http.StatusServiceUnavailable)

	// 5. 写入响应内容
	// {"message":"service unavailable"}
	if err := json.NewEncoder(w).Encode(map[string]string{
		"message": "service unavailable",
	}); err != nil {
		slog.Error("写入响应失败", "error", err)
	}
}

// 模拟 Webhook 接收超时
func timeoutHandler(
	w http.ResponseWriter,
	r *http.Request,
) {
	// 1. 调用 saveRecord 保存接收记录
	err := saveRecord(w, r)

	// 2. 处理保存失败的情况
	if err != nil {
		var maxBytesErr *http.MaxBytesError

		if errors.As(err, &maxBytesErr) {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}

		w.WriteHeader(http.StatusBadRequest)
		return
	}

	// 3. 使用 select 等待以下两个事件
	select {
	// 分支一：等待 10 秒
	case <-time.After(10 * time.Second):
		// 返回 HTTP 200
		w.WriteHeader(http.StatusOK)

		// 分支二：r.Context().Done()
	case <-r.Context().Done():
		// 客户端已经取消请求，直接返回
		return
	}
}

// 查询所有 Webhook 接收记录
func recordsHandler(
	w http.ResponseWriter,
	r *http.Request,
) {
	// 1. 获取互斥锁
	mu.Lock()

	// 2. 复制 records 切片
	snapshot := make([]Record, len(records))
	copy(snapshot, records)

	// 3. 释放互斥锁
	mu.Unlock()

	// 4. 设置 Content-Type 为 application/json
	w.Header().Set("Content-Type", "application/json")

	// 5. 使用 json.NewEncoder(w).Encode()
	// 将复制后的记录序列化并写入响应
	if err := json.NewEncoder(w).Encode(snapshot); err != nil {
		slog.Error("写入响应失败", "error", err)
	}
}

func main() {
	mux := http.NewServeMux()

	// 注册路由及对应的 Handler
	mux.HandleFunc("POST /webhook/success", successHandler)
	mux.HandleFunc("POST /webhook/failure", failureHandler)
	mux.HandleFunc("POST /webhook/timeout", timeoutHandler)
	mux.HandleFunc("GET /webhook/records", recordsHandler)

	slog.Info(
		"webhook receiver started",
		"addr", "0.0.0.0:8081",
	)

	// 启动 HTTP Server
	if err := http.ListenAndServe("0.0.0.0:8081", mux); err != nil {
		slog.Error("启动接收服务失败", "error", err)
		os.Exit(1)
	}
}
