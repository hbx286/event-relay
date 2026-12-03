package model

type Subscription struct {
	BaseModel

	ApplicationID int64  `gorm:"not null"`
	Name          string `gorm:"type:varchar(64);not null"`
	EventType     string `gorm:"type:varchar(128);not null"`
	Endpoint      string `gorm:"type:text;not null"`
	Enabled       bool   `gorm:"not null"`
	TimeoutMS     int32  `gorm:"column:timeout_ms;not null"`
	MaxAttempts   int32  `gorm:"not null"`
}

func (Subscription) TableName() string {
	return "subscriptions"
}
