package repository

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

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
func (r *DeliveryRepository) ListReady(
	ctx context.Context,
	limit int,
) ([]model.Delivery, error) {
	var deliveries []model.Delivery

	statuses := []model.DeliveryStatus{
		model.DeliveryPending,
		model.DeliveryRetrying,
	}

	err := r.db.WithContext(ctx).
		Where("status IN ?", statuses).
		Where("next_attempt_at <= ?", time.Now()).
		Where("attempt_count < max_attempts").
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
) (*model.Delivery, error) {
	var delivery model.Delivery

	statuses := []model.DeliveryStatus{
		model.DeliveryPending,
		model.DeliveryRetrying,
	}

	result := r.db.WithContext(ctx).
		Model(&delivery).
		Clauses(clause.Returning{}).
		Where("id = ?", id).
		Where("status IN ?", statuses).
		Where("next_attempt_at <= ?", time.Now()).
		Where("attempt_count < max_attempts").
		Update("status", model.DeliveryProcessing)
	if result.Error != nil {
		return nil, result.Error
	}

	if result.RowsAffected == 0 {
		return nil, nil
	}

	return &delivery, nil
}

// 完成投递任务，同时保存投递执行记录
func (r *DeliveryRepository) Finish(
	ctx context.Context,
	status model.DeliveryStatus,
	nextAttemptAt *time.Time,
	attempt *model.DeliveryAttempt,
) error {
	// Finish 只允许从 PROCESSING 转换到合法状态
	if !model.DeliveryProcessing.CanTransitionTo(status) {
		return fmt.Errorf(
			"非法投递状态转换: PROCESSING -> %s",
			status,
		)
	}

	// RETRYING 状态必须具有下次执行时间
	if status == model.DeliveryRetrying && nextAttemptAt == nil {
		return fmt.Errorf("重试任务缺少下一次投递时间")
	}

	// 构造需要更新的字段
	updates := map[string]any{
		"status": status,
		"attempt_count": gorm.Expr(
			"attempt_count + ?", 1,
		),
	}

	// 只有进入 RETRYING 时才更新下一次执行时间
	if status == model.DeliveryRetrying {
		updates["next_attempt_at"] = *nextAttemptAt
	}

	// 开启事务
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 使用 tx 更新 Delivery
		deliveryResult := tx.Model(&model.Delivery{}).
			Where("id = ?", attempt.DeliveryID).
			Where("status = ?", model.DeliveryProcessing).
			Where("attempt_count = ?", attempt.AttemptNo-1).
			Updates(updates)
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
