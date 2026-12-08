package service

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"

	"github.com/hbx286/event-relay/internal/dto"
	"github.com/hbx286/event-relay/internal/errs"
	"github.com/hbx286/event-relay/internal/model"
	"github.com/hbx286/event-relay/internal/repository"
)

const MaxPayloadSize = 256 * 1024

type EventService struct {
	db *gorm.DB
}

func NewEventService(db *gorm.DB) *EventService {
	return &EventService{
		db: db,
	}
}

// 发布事件
func (s *EventService) Publish(
	ctx context.Context,
	appID int64,
	data dto.PublishEventRequest,
) (*model.Event, error) {
	if err := validatePublishEvent(data); err != nil {
		return nil, err
	}

	event := &model.Event{
		ApplicationID:   appID,
		ExternalEventID: data.EventID,
		EventType:       data.EventType,
		Payload:         datatypes.JSON(data.Data),
	}

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		eventRepo := repository.NewEventRepository(tx)
		subRepo := repository.NewSubscriptionRepository(tx)
		deliveryRepo := repository.NewDeliveryRepository(tx)

		created, err := eventRepo.Create(ctx, event)
		if err != nil {
			return err
		}

		// 如果事件已经存在，执行幂等性检查
		if !created {
			existed, err := eventRepo.GetByExternalID(
				ctx,
				appID,
				data.EventID,
			)
			if err != nil {
				return err
			}

			same, err := eventRepo.IsSameContent(
				ctx,
				existed.ID,
				event.EventType,
				event.Payload,
			)
			if err != nil {
				return err
			}

			// 相同事件 ID，但内容不同
			if !same {
				return &errs.BusinessError{
					Code:    errs.CodeEntityExisted,
					Message: "事件 ID 已存在，但事件内容不一致",
				}
			}

			// 内容相同，返回之前已经创建的事件
			event = existed
			return nil
		}

		// 查询匹配的订阅
		subscriptions, err := subRepo.ListByApplicationIDAndEventType(
			ctx,
			appID,
			event.EventType,
		)
		if err != nil {
			return err
		}

		deliveries := make(
			[]model.Delivery,
			0,
			len(subscriptions),
		)

		now := time.Now()

		for _, sub := range subscriptions {
			deliveries = append(deliveries, model.Delivery{
				ApplicationID:  appID,
				EventID:        event.ID,
				SubscriptionID: sub.ID,

				Endpoint:    sub.Endpoint,
				TimeoutMS:   sub.TimeoutMS,
				MaxAttempts: sub.MaxAttempts,

				Status:        model.DeliveryPending,
				AttemptCount:  0,
				NextAttemptAt: now,
			})
		}

		return deliveryRepo.CreateBatch(ctx, deliveries)
	})

	// 检查事务是否成功
	if err != nil {
		return nil, err
	}

	// 返回事件
	return event, nil
}

// 校验事件发布参数
func validatePublishEvent(data dto.PublishEventRequest) error {
	if strings.TrimSpace(data.EventID) == "" {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "事件ID不能为空",
		}
	}

	if strings.TrimSpace(data.EventType) == "" {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "事件类型不能为空",
		}
	}

	if len(data.Data) > MaxPayloadSize {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "事件 Payload 超过大小限制",
		}
	}
	if !json.Valid(data.Data) || bytes.Equal(bytes.TrimSpace(data.Data), []byte("null")) {
		return &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "事件Payload不能为空",
		}
	}

	return nil
}
