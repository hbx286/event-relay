package dto

import "time"

type SubscriptionResponse struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	EventType   string    `json:"event_type"`
	Endpoint    string    `json:"endpoint"`
	Enabled     bool      `json:"enabled"`
	TimeoutMS   int32     `json:"timeout_ms"`
	MaxAttempts int32     `json:"max_attempts"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// 创建订阅请求
type CreateSubscriptionRequest struct {
	Name        string `json:"name" binding:"required,min=2,max=64"`
	EventType   string `json:"event_type" binding:"required,min=1,max=128"`
	Endpoint    string `json:"endpoint" binding:"required,url,max=2048"`
	Enabled     *bool  `json:"enabled" binding:"required"`
	TimeoutMS   int32  `json:"timeout_ms" binding:"required,min=100,max=30000"`
	MaxAttempts int32  `json:"max_attempts" binding:"required,min=1,max=10"`
}

// 更新订阅请求
type UpdateSubscriptionRequest struct {
	Name        *string `json:"name" binding:"omitempty,min=2,max=64"`
	EventType   *string `json:"event_type" binding:"omitempty,min=1,max=128"`
	Endpoint    *string `json:"endpoint" binding:"omitempty,url,max=2048"`
	Enabled     *bool   `json:"enabled" binding:"omitempty"`
	TimeoutMS   *int32  `json:"timeout_ms" binding:"omitempty,min=100,max=30000"`
	MaxAttempts *int32  `json:"max_attempts" binding:"omitempty,min=1,max=10"`
}
