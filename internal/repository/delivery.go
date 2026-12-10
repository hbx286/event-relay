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

// RecoverExpired 回收租约已经过期的投递任务
// 如果仍有剩余投递次数，则重新进入 RETRYING
// 如果已经耗尽投递次数，则进入 FAILED
// 本次无法确认结果的执行记录统一标记为 UNKNOWN
func (r *DeliveryRepository) RecoverExpired(
	ctx context.Context,
	limit int,
	retryDelay func(int32) time.Duration,
) (int64, error) {
	if limit <= 0 {
		return 0, fmt.Errorf("恢复批次大小必须大于 0")
	}

	if retryDelay == nil {
		return 0, fmt.Errorf("缺少重试策略")
	}

	var recovered int64

	err := r.db.WithContext(ctx).Transaction(
		func(tx *gorm.DB) error {
			var deliveries []model.Delivery

			// 查询并锁定租约已经过期的任务, 跳过其他恢复事务已经锁定的记录
			err := tx.Clauses(clause.Locking{
				Strength: "UPDATE",
				Options:  "SKIP LOCKED",
			}).
				Where("status = ?", model.DeliveryProcessing).
				Where("lease_until <= NOW()").
				Order("lease_until, id").
				Limit(limit).
				Find(&deliveries).Error

			if err != nil {
				return err
			}

			// 逐个恢复已经锁定的任务
			for _, delivery := range deliveries {
				// 默认认为任务已经终止
				status := model.DeliveryFailed

				updates := map[string]any{
					"status":      status,
					"worker_id":   nil,
					"claim_token": nil,
					"lease_until": nil,
				}

				// 如果还有剩余次数，则重新调度
				if delivery.AttemptCount < delivery.MaxAttempts {
					delay := retryDelay(delivery.AttemptCount)

					updates["status"] = model.DeliveryRetrying

					// 使用数据库时钟计算下次执行时间
					updates["next_attempt_at"] = gorm.Expr(
						`clock_timestamp() +
                         ? * INTERVAL '1 millisecond'`,
						delay.Milliseconds(),
					)
				}

				// 更新 Delivery，结束本次领取生命周期
				result := tx.Model(&model.Delivery{}).
					Where("id = ?", delivery.ID).
					Where("status = ?", model.DeliveryProcessing).
					Where("attempt_count = ?", delivery.AttemptCount).
					Where("lease_until <= clock_timestamp()").
					Updates(updates)

				if result.Error != nil {
					return result.Error
				}

				if result.RowsAffected != 1 {
					return fmt.Errorf(
						"恢复投递任务失败: delivery_id=%d",
						delivery.ID,
					)
				}

				// 将本次执行记录标记为 UNKNOWN
				attemptResult := tx.Model(
					&model.DeliveryAttempt{},
				).
					Where("delivery_id = ?", delivery.ID).
					Where("attempt_no = ?", delivery.AttemptCount).
					Where("status = ?", model.AttemptProcessing).
					Updates(map[string]any{
						"status":        model.AttemptUnknown,
						"error_message": "任务租约过期，投递结果未知",
						"finished_at": gorm.Expr(
							"clock_timestamp()",
						),
					})

				if attemptResult.Error != nil {
					return attemptResult.Error
				}

				if attemptResult.RowsAffected != 1 {
					return fmt.Errorf(
						"恢复投递记录失败: delivery_id=%d, attempt_no=%d",
						delivery.ID,
						delivery.AttemptCount,
					)
				}

				recovered++
			}

			return nil
		},
	)

	// 事务失败意味着本批次修改全部回滚
	if err != nil {
		return 0, err
	}

	return recovered, nil
}

// GetByID 查询指定应用下的投递任务
func (r *DeliveryRepository) GetByID(
	ctx context.Context,
	appID int64,
	deliveryID int64,
) (*model.Delivery, error) {
	var delivery model.Delivery

	err := r.db.WithContext(ctx).
		Where("id = ?", deliveryID).
		Where("application_id = ?", appID).
		First(&delivery).Error

	if err != nil {
		return nil, err
	}

	return &delivery, nil
}

// ListByEventID 查询事件关联的投递任务
func (r *DeliveryRepository) ListByEventID(
	ctx context.Context,
	appID int64,
	eventID int64,
	cursor *int64,
	limit int,
) ([]model.Delivery, error) {
	var deliveries []model.Delivery

	query := r.db.WithContext(ctx).
		Where("application_id = ?", appID).
		Where("event_id = ?", eventID)

	if cursor != nil {
		query = query.Where("id > ?", *cursor)
	}

	err := query.
		Order("id ASC").
		Limit(limit).
		Find(&deliveries).Error

	if err != nil {
		return nil, err
	}

	return deliveries, nil
}

type AttemptTimes struct {
	FirstAttemptAt *time.Time `gorm:"column:first_attempt_at"`
	LastAttemptAt  *time.Time `gorm:"column:last_attempt_at"`
}

func (r *DeliveryRepository) GetAttemptTimes(
	ctx context.Context,
	appID int64,
	deliveryID int64,
) (*AttemptTimes, error) {
	var result AttemptTimes

	err := r.db.WithContext(ctx).
		Model(&model.DeliveryAttempt{}).
		Select(`
            MIN(delivery_attempts.started_at) AS first_attempt_at,
            MAX(delivery_attempts.started_at) AS last_attempt_at
        `).
		Joins(`
            JOIN deliveries
                ON deliveries.id = delivery_attempts.delivery_id
        `).
		Where("delivery_attempts.delivery_id = ?", deliveryID).
		Where("deliveries.application_id = ?", appID).
		Scan(&result).Error

	if err != nil {
		return nil, err
	}

	return &result, nil
}

// CreateReplay 创建重放任务
func (r *DeliveryRepository) CreateReplay(
	ctx context.Context,
	delivery *model.Delivery,
) (bool, error) {
	result := r.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "replay_of_id"},
				{Name: "replay_key"},
			},
			DoNothing: true,
		}).
		Create(delivery)

	if result.Error != nil {
		return false, result.Error
	}

	return result.RowsAffected == 1, nil
}

// GetByReplayKey 根据原始任务和重放Key查询任务
func (r *DeliveryRepository) GetByReplayKey(
	ctx context.Context,
	appID int64,
	replayOfID int64,
	replayKey string,
) (*model.Delivery, error) {
	var delivery model.Delivery

	err := r.db.WithContext(ctx).
		Where("application_id = ?", appID).
		Where("replay_of_id = ?", replayOfID).
		Where("replay_key = ?", replayKey).
		First(&delivery).Error

	if err != nil {
		return nil, err
	}

	return &delivery, nil
}
