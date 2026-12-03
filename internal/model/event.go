package model

import (
	"time"

	"gorm.io/datatypes"
)

type Event struct {
	ID              int64          `gorm:"primaryKey;autoIncrement"`
	ApplicationID   int64          `gorm:"not null"`
	ExternalEventID string         `gorm:"type:varchar(128);not null"`
	EventType       string         `gorm:"type:varchar(128);not null"`
	Payload         datatypes.JSON `gorm:"type:jsonb;not null"`
	CreatedAt       time.Time      `gorm:"autoCreateTime"`
}

func (Event) TableName() string {
	return "events"
}
