package repository

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/hbx286/event-relay/internal/model"
)

type DeliveryRepository struct {
	db *gorm.DB
}

func NewDeliveryRepository(db *gorm.DB) *DeliveryRepository {
	return &DeliveryRepository{db: db}
}

// 批量创建投递任务
func (r *DeliveryRepository) CreateBatch(
	ctx context.Context,
	deliveries []model.Delivery,
) error {
	if len(deliveries) == 0 {
		return nil
	}

	return r.db.WithContext(ctx).
		CreateInBatches(&deliveries, 100).
		Error
}

// 查询已经到达执行时间的待投递任务
func (r *DeliveryRepository) ListPending(
	ctx context.Context,
	limit int,
) ([]model.Delivery, error) {
	var deliveries []model.Delivery

	now := time.Now()

	err := r.db.WithContext(ctx).
		Where("status = ? and next_attempt_at <= ?", model.DeliveryPending, now).
		Order("next_attempt_at, id").
		Limit(limit).
		Find(&deliveries).Error

	if err != nil {
		return nil, err
	}

	return deliveries, nil
}
