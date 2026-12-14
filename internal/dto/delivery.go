package dto

import "time"

type DeliveryResponse struct {
	ID             int64      `json:"id"`
	EventID        int64      `json:"event_id"`
	SubscriptionID int64      `json:"subscription_id"`
	Endpoint       string     `json:"endpoint"`
	TimeoutMS      int32      `json:"timeout_ms"`
	MaxAttempts    int32      `json:"max_attempts"`
	Status         string     `json:"status"`
	AttemptCount   int32      `json:"attempt_count"`
	NextAttemptAt  *time.Time `json:"next_attempt_at"`
	// FirstAttemptAt 首次尝试开始时间；列表与详情均返回，尚无尝试时为 null。
	FirstAttemptAt *time.Time `json:"first_attempt_at"`
	// LastAttemptAt 最近尝试开始时间；包含 PROCESSING 和 UNKNOWN。
	LastAttemptAt *time.Time `json:"last_attempt_at"`
	ReplayOfID    *int64     `json:"replay_of_id"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type DeliveryAttemptResponse struct {
	ID           int64      `json:"id"`
	DeliveryID   int64      `json:"delivery_id"`
	AttemptNo    int32      `json:"attempt_no"`
	Status       string     `json:"status"`
	HTTPStatus   *int32     `json:"http_status"`
	DurationMS   *int64     `json:"duration_ms"`
	ErrorMessage *string    `json:"error_message"`
	StartedAt    time.Time  `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
}

type ReplayDeliveryResponse struct {
	ID         int64 `json:"id"`
	ReplayOfID int64 `json:"replay_of_id"`
	Created    bool  `json:"created"`
}
