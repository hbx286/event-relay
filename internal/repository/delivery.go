package repository

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/google/uuid"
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
	workerID string,
	leaseBuffer time.Duration,
) (*model.Delivery, error) {
	var delivery model.Delivery
	var claimed bool

	claimToken := uuid.NewString()

	statuses := []model.DeliveryStatus{
		model.DeliveryPending,
		model.DeliveryRetrying,
	}

	err := r.db.WithContext(ctx).Transaction(
		func(tx *gorm.DB) error {
			result := tx.Model(&delivery).
				Clauses(clause.Returning{}).
				Where("id = ?", id).
				Where("status IN ?", statuses).
				Where("next_attempt_at <= NOW()").
				Where("attempt_count < max_attempts").
				Updates(map[string]any{
					"status":      model.DeliveryProcessing,
					"worker_id":   workerID,
					"claim_token": claimToken,
					"attempt_count": gorm.Expr(
						"attempt_count + 1",
					),
					"lease_until": gorm.Expr(
						`clock_timestamp() +
                         (timeout_ms + ?) * INTERVAL '1 millisecond'`,
						leaseBuffer.Milliseconds(),
					),
				})
			if result.Error != nil {
				return result.Error
			}

			// 任务已经被其他 Worker 领取
			if result.RowsAffected == 0 {
				return nil
			}

			// 创建本次执行记录
			attempt := &model.DeliveryAttempt{
				DeliveryID: delivery.ID,
				AttemptNo:  delivery.AttemptCount,
				Status:     model.AttemptProcessing,
				StartedAt:  time.Now(),
			}
			if err := tx.Create(attempt).Error; err != nil {
				return err
			}

			claimed = true
			return nil
		},
	)

	if err != nil {
		return nil, err
	}

	if !claimed {
		return nil, nil
	}

	return &delivery, nil
}

// 完成投递任务，同时保存投递执行记录
func (r *DeliveryRepository) Finish(
	ctx context.Context,
	claimToken string,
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

	// ClaimToken 不允许为空
	if claimToken == "" {
		return fmt.Errorf("缺少任务领取令牌")
	}

	// 构造需要更新的字段
	updates := map[string]any{
		"status":      status,
		"worker_id":   nil,
		"lease_until": nil,
		"claim_token": nil,
	}

	// 只有进入 RETRYING 时才更新下一次执行时间
	if status == model.DeliveryRetrying {
		updates["next_attempt_at"] = *nextAttemptAt
	}

	// 开启事务
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 使用 tx 更新 Delivery
		query := tx.Model(&model.Delivery{}).
			Where("id = ?", attempt.DeliveryID).
			Where("status = ?", model.DeliveryProcessing).
			Where("claim_token = ?", claimToken).
			Where("lease_until > clock_timestamp()").
			Where("attempt_count = ?", attempt.AttemptNo)

		if status == model.DeliveryRetrying {
			query = query.Where(
				"attempt_count < max_attempts",
			)
		}

		deliveryResult := query.Updates(updates)

		if deliveryResult.Error != nil {
			return deliveryResult.Error
		}
		if deliveryResult.RowsAffected != 1 {
			return fmt.Errorf(
				"任务领取资格已失效: delivery_id=%d",
				attempt.DeliveryID,
			)
		}

		// 更新 Claim 时已经创建的执行记录
		attemptResult := tx.Model(
			&model.DeliveryAttempt{},
		).
			Where("delivery_id = ?", attempt.DeliveryID).
			Where("attempt_no = ?", attempt.AttemptNo).
			Where("status = ?", model.AttemptProcessing).
			Updates(map[string]any{
				"status":        attempt.Status,
				"http_status":   attempt.HTTPStatus,
				"duration_ms":   attempt.DurationMS,
				"error_message": attempt.ErrorMessage,
				"finished_at":   attempt.FinishedAt,
			})

		if attemptResult.Error != nil {
			return attemptResult.Error
		}

		if attemptResult.RowsAffected != 1 {
			return fmt.Errorf("投递执行记录状态不匹配")
		}

		return nil
	},
	)
}
