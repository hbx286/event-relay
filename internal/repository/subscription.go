package repository

import (
	"context"

	"gorm.io/gorm"

	"github.com/hbx286/event-relay/internal/model"
)

type SubscriptionRepository struct {
	db *gorm.DB
}

func NewSubscriptionRepository(db *gorm.DB) *SubscriptionRepository {
	return &SubscriptionRepository{db: db}
}

// 获取所有订阅
func (r *SubscriptionRepository) List(
	ctx context.Context,
	cursor *int64,
	limit int,
) ([]model.Subscription, error) {
	ctx, cancel := context.WithTimeout(ctx, repositoryTimeout)
	defer cancel()
	var subscriptions []model.Subscription

	stmt := r.db.WithContext(ctx)
	if cursor != nil {
		stmt = stmt.Where("id < ?", cursor)
	}

	err := stmt.Order("id desc").Limit(limit).Find(&subscriptions).Error
	return subscriptions, err
}

// 获取应用下的订阅
func (r *SubscriptionRepository) ListByApplicationID(
	ctx context.Context,
	application_id int64,
	cursor *int64,
	limit int,
) ([]model.Subscription, error) {
	ctx, cancel := context.WithTimeout(ctx, repositoryTimeout)
	defer cancel()
	var subscriptions []model.Subscription

	stmt := r.db.WithContext(ctx).Where("application_id = ?", application_id)
	if cursor != nil {
		stmt = stmt.Where("id < ?", cursor)
	}

	err := stmt.Order("id desc").Limit(limit).Find(&subscriptions).Error
	return subscriptions, err
}

// 获取订阅详情
func (r *SubscriptionRepository) GetByID(
	ctx context.Context,
	id int64,
) (*model.Subscription, error) {
	ctx, cancel := context.WithTimeout(ctx, repositoryTimeout)
	defer cancel()
	var sub model.Subscription

	err := r.db.WithContext(ctx).Where("id = ?", id).First(&sub).Error

	if err != nil {
		return nil, err
	}
	return &sub, nil
}

// 创建订阅
func (r *SubscriptionRepository) Create(
	ctx context.Context,
	sub *model.Subscription,
) error {
	ctx, cancel := context.WithTimeout(ctx, repositoryTimeout)
	defer cancel()
	return r.db.WithContext(ctx).Create(sub).Error
}

// 更新订阅
func (r *SubscriptionRepository) Update(
	ctx context.Context,
	id int64,
	data map[string]any,
) error {
	ctx, cancel := context.WithTimeout(ctx, repositoryTimeout)
	defer cancel()
	result := r.db.WithContext(ctx).Model(&model.Subscription{}).Where("id = ?", id).Updates(data)
	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// 删除订阅
func (r *SubscriptionRepository) Delete(
	ctx context.Context,
	id int64,
) error {
	ctx, cancel := context.WithTimeout(ctx, repositoryTimeout)
	defer cancel()
	result := r.db.WithContext(ctx).Where("id = ?", id).Delete(&model.Subscription{})
	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// 根据 应用ID 和 事件类型 查询已启用订阅
func (r *SubscriptionRepository) ListByApplicationIDAndEventType(
	ctx context.Context,
	applicationID int64,
	eventType string,
) ([]model.Subscription, error) {
	ctx, cancel := context.WithTimeout(ctx, repositoryTimeout)
	defer cancel()
	var subscriptions []model.Subscription

	err := r.db.WithContext(ctx).
		Where("application_id = ?", applicationID).
		Where("event_type = ?", eventType).
		Where("enabled = ?", true).
		Find(&subscriptions).Error

	return subscriptions, err
}
