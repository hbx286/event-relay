package service

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/hbx286/event-relay/internal/errs"
	"github.com/hbx286/event-relay/internal/model"
	"github.com/hbx286/event-relay/internal/repository"
)

type SubscriptionService struct {
	repo    *repository.SubscriptionRepository
	appRepo *repository.ApplicationRepository
}

func NewSubscriptionService(
	repo *repository.SubscriptionRepository,
	appRepo *repository.ApplicationRepository,
) *SubscriptionService {
	return &SubscriptionService{
		repo:    repo,
		appRepo: appRepo,
	}
}

// 获取所有订阅
func (s *SubscriptionService) List(
	ctx context.Context,
	cursor *int64,
	limit int,
) ([]model.Subscription, bool, error) {
	subscriptions, err := s.repo.List(ctx, cursor, limit+1)
	if err != nil {
		return []model.Subscription{}, false, err
	}
	if len(subscriptions) > limit {
		return subscriptions[:limit], true, nil
	}
	return subscriptions, false, nil
}

// 获取应用下的订阅
func (s *SubscriptionService) ListByApplicationID(
	ctx context.Context,
	appID int64,
	cursor *int64,
	limit int,
) ([]model.Subscription, bool, error) {
	subscriptions, err := s.repo.ListByApplicationID(ctx, appID, cursor, limit+1)
	if err != nil {
		return []model.Subscription{}, false, err
	}
	if len(subscriptions) > limit {
		return subscriptions[:limit], true, nil
	}
	return subscriptions, false, nil
}

// 获取订阅详情
func (s *SubscriptionService) GetByID(
	ctx context.Context,
	id int64,
	appID int64,
) (*model.Subscription, error) {
	if err := s.checkPermission(ctx, id, appID); err != nil {
		return nil, err
	}
	sub, err := s.repo.GetByID(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, &errs.BusinessError{
			Code:    errs.CodeEntityNotFound,
			Message: "订阅不存在",
		}
	}
	if err != nil {
		return nil, fmt.Errorf("查询订阅出错: %w", err)
	}
	return sub, nil
}

// 创建订阅
func (s *SubscriptionService) Create(
	ctx context.Context,
	data map[string]any,
) (*model.Subscription, error) {
	if appID, ok := data["application_id"].(int64); ok {
		_, err := s.appRepo.GetByID(ctx, appID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, &errs.BusinessError{
				Code:    errs.CodeEntityNotFound,
				Message: "订阅关联的应用不存在",
			}
		}
		if err != nil {
			return nil, err
		}
	}
	sub := &model.Subscription{
		ApplicationID: data["application_id"].(int64),
		Name:          data["name"].(string),
		EventType:     data["event_type"].(string),
		Endpoint:      data["endpoint"].(string),
		Enabled:       data["enabled"].(bool),
		TimeoutMS:     data["timeout_ms"].(int32),
		MaxAttempts:   data["max_attempts"].(int32),
	}
	err := s.repo.Create(ctx, sub)
	if err != nil {
		return nil, err
	}
	return sub, nil
}

// 更新订阅
func (s *SubscriptionService) Update(
	ctx context.Context,
	id int64,
	appID int64,
	data map[string]any,
) error {
	if err := s.checkPermission(ctx, id, appID); err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	err := s.repo.Update(ctx, id, data)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &errs.BusinessError{
			Code:    errs.CodeEntityNotFound,
			Message: "订阅不存在",
		}
	}
	return err
}

// 删除订阅
func (s *SubscriptionService) Delete(
	ctx context.Context,
	id int64,
	appID int64,
) error {
	if err := s.checkPermission(ctx, id, appID); err != nil {
		return err
	}

	err := s.repo.Delete(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &errs.BusinessError{
			Code:    errs.CodeEntityNotFound,
			Message: "订阅不存在",
		}
	}

	return err
}

func (s *SubscriptionService) checkPermission(
	ctx context.Context,
	sub_id int64,
	appID int64,
) error {
	sub, err := s.repo.GetByID(ctx, sub_id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &errs.BusinessError{
			Code:    errs.CodeEntityNotFound,
			Message: "订阅不存在",
		}
	}
	if err != nil {
		return err
	}
	if sub.ApplicationID != appID {
		return &errs.BusinessError{
			Code:    errs.CodeForbidden,
			Message: "无权操作",
		}
	}
	return nil
}
