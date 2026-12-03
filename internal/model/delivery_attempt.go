package model

import "time"

type AttemptStatus string

const (
	AttemptProcessing AttemptStatus = "PROCESSING"
	AttemptSuccess    AttemptStatus = "SUCCESS"
	AttemptFailed     AttemptStatus = "FAILED"
	AttemptUnknown    AttemptStatus = "UNKNOWN"
)

type DeliveryAttempt struct {
	ID         int64         `gorm:"primaryKey;autoIncrement"`
	DeliveryID int64         `gorm:"not null"`
	AttemptNo  int32         `gorm:"not null"`
	Status     AttemptStatus `gorm:"type:varchar(16);not null"`

	HTTPStatus   *int32  `gorm:"column:http_status"`
	DurationMS   *int64  `gorm:"column:duration_ms"`
	ErrorMessage *string `gorm:"type:text"`

	StartedAt  time.Time `gorm:"autoCreateTime"`
	FinishedAt *time.Time
}

func (DeliveryAttempt) TableName() string {
	return "delivery_attempts"
}
