package repository

import (
	"context"
	"fmt"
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

// 领取待投递任务
func (r *DeliveryRepository) Claim(
	ctx context.Context,
	id int64,
) (bool, error) {
	now := time.Now()
	result := r.db.WithContext(ctx).
		Model(&model.Delivery{}).
		Where("id = ?", id).
		Where("status = ?", model.DeliveryPending).
		Where("next_attempt_at <= ?", now).
		Update("status", model.DeliveryProcessing)
	if result.Error != nil {
		return false, result.Error
	}

	return result.RowsAffected > 0, nil
}

// 完成投递任务，同时保存投递执行记录
func (r *DeliveryRepository) Finish(
	ctx context.Context,
	status model.DeliveryStatus,
	attempt *model.DeliveryAttempt,
) error {
	// 开启事务
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 使用 tx 更新 Delivery
		deliveryResult := tx.Model(&model.Delivery{}).
			Where("id = ?", attempt.DeliveryID).
			Where("status = ?", model.DeliveryProcessing).
			Where("attempt_count = ?", attempt.AttemptNo-1).
			Updates(map[string]any{
				"status":        status,
				"attempt_count": gorm.Expr("attempt_count + ?", 1),
			})
		if deliveryResult.Error != nil {
			return deliveryResult.Error
		}
		if deliveryResult.RowsAffected != 1 {
			return fmt.Errorf(
				"投递任务状态或尝试次数不匹配: delivery_id=%d, attempt_no=%d",
				attempt.DeliveryID,
				attempt.AttemptNo,
			)
		}

		// 保存 DeliveryAttempt
		return tx.Create(attempt).Error
	},
	)
}
