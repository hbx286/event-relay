package model

import "time"

// 自定义任务状态类型
type DeliveryStatus string

const (
	DeliveryPending    DeliveryStatus = "PENDING"
	DeliveryProcessing DeliveryStatus = "PROCESSING"
	DeliveryRetrying   DeliveryStatus = "RETRYING"
	DeliverySuccess    DeliveryStatus = "SUCCESS"
	DeliveryFailed     DeliveryStatus = "FAILED"
)

type Delivery struct {
	BaseModel

	// 关联信息
	ApplicationID  int64 `gorm:"not null"`
	EventID        int64 `gorm:"not null"`
	SubscriptionID int64 `gorm:"not null"`

	// 投递配置快照
	Endpoint    string `gorm:"type:text;not null"`
	TimeoutMS   int32  `gorm:"column:timeout_ms;not null"`
	MaxAttempts int32  `gorm:"not null"`

	// 任务状态
	Status        DeliveryStatus `gorm:"type:varchar(16);not null"`
	AttemptCount  int32          `gorm:"not null"`
	NextAttemptAt time.Time      `gorm:"not null"`

	// 任务领取信息
	WorkerID   *string `gorm:"type:varchar(64)"`
	LeaseUntil *time.Time
	ClaimToken *string `gorm:"type:uuid"`

	FirstAttemptAt *time.Time `gorm:"->;-:migration"`
	LastAttemptAt  *time.Time `gorm:"->;-:migration"`

	// 手动重放
	ReplayOfID *int64
	ReplayKey  *string `gorm:"type:varchar(128)"`
}

func (Delivery) TableName() string {
	return "deliveries"
}

func (s DeliveryStatus) CanTransitionTo(
	to DeliveryStatus,
) bool {
	switch s {
	case DeliveryPending, DeliveryRetrying:
		return to == DeliveryProcessing
	case DeliveryProcessing:
		return to == DeliverySuccess ||
			to == DeliveryRetrying ||
			to == DeliveryFailed
	default:
		return false

	}
}
