package dto

import "encoding/json"

// 发布事件请求
type PublishEventRequest struct {
	EventID   string          `json:"event_id" binding:"required,max=128"`
	EventType string          `json:"type" binding:"required,max=128"`
	Data      json.RawMessage `json:"data" binding:"required" swaggertype:"object"`
}

// 发布事件响应
type PublishEventResponse struct {
	ID      int64  `json:"id"`
	EventID string `json:"event_id"`
}
