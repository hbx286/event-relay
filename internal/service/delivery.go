package service

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/hbx286/event-relay/internal/errs"
	"github.com/hbx286/event-relay/internal/model"
	"github.com/hbx286/event-relay/internal/repository"
)

type DeliveryService struct {
	repo        *repository.DeliveryRepository
	attemptRepo *repository.DeliveryAttemptRepository
	eventRepo   *repository.EventRepository
}

func NewDeliveryService(
	repo *repository.DeliveryRepository,
	attemptRepo *repository.DeliveryAttemptRepository,
	eventRepo *repository.EventRepository,
) *DeliveryService {
	return &DeliveryService{
		repo:        repo,
		attemptRepo: attemptRepo,
		eventRepo:   eventRepo,
	}
}

func (s *DeliveryService) GetByID(
	ctx context.Context,
	appID int64,
	deliveryID int64,
) (*model.Delivery, error) {
	delivery, err := s.repo.GetByID(
		ctx,
		appID,
		deliveryID,
	)

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, &errs.BusinessError{
			Code:    errs.CodeEntityNotFound,
			Message: "投递任务不存在",
		}
	}

	if err != nil {
		return nil, err
	}

	return delivery, nil
}

func (s *DeliveryService) ListAttempts(
	ctx context.Context,
	appID int64,
	deliveryID int64,
	cursor *int32,
	limit int,
) ([]model.DeliveryAttempt, bool, error) {
	// 检查投递任务是否存在及是否属于当前应用
	if _, err := s.GetByID(
		ctx, appID, deliveryID,
	); err != nil {
		return nil, false, err
	}

	// 多查询一条记录，用于判断是否还有下一页
	attempts, err := s.attemptRepo.ListByDeliveryID(
		ctx,
		appID,
		deliveryID,
		cursor,
		limit+1,
	)

	if err != nil {
		return nil, false, err
	}

	if len(attempts) > limit {
		return attempts[:limit], true, nil
	}

	return attempts, false, nil
}

func (s *DeliveryService) GetAttemptTimes(
	ctx context.Context,
	appID int64,
	deliveryID int64,
) (*repository.AttemptTimes, error) {
	return s.repo.GetAttemptTimes(
		ctx, appID, deliveryID,
	)
}

// ListByEventID 分页查询事件关联的投递任务
func (s *DeliveryService) ListByEventID(
	ctx context.Context,
	appID int64,
	eventID int64,
	cursor *int64,
	limit int,
) ([]model.Delivery, bool, error) {
	// 验证事件是否存在，以及是否属于当前应用
	_, err := s.eventRepo.GetByApplicationIDAndID(
		ctx,
		appID,
		eventID,
	)

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, &errs.BusinessError{
			Code:    errs.CodeEntityNotFound,
			Message: "事件不存在",
		}
	}

	if err != nil {
		return nil, false, err
	}

	// 多查询一条记录，用于判断是否存在下一页
	deliveries, err := s.repo.ListByEventID(
		ctx,
		appID,
		eventID,
		cursor,
		limit+1,
	)

	if err != nil {
		return nil, false, err
	}

	// 如果查询结果超过 limit，说明还有下一页
	if len(deliveries) > limit {
		return deliveries[:limit], true, nil
	}

	return deliveries, false, nil
}

// Replay 对已经终止的失败任务发起手动重放
func (s *DeliveryService) Replay(
	ctx context.Context,
	appID int64,
	deliveryID int64,
	replayKey string,
) (*model.Delivery, bool, error) {
	// 校验幂等Key
	replayKey = strings.TrimSpace(replayKey)

	if replayKey == "" ||
		!utf8.ValidString(replayKey) ||
		len(replayKey) > 128 ||
		strings.ContainsRune(replayKey, '\x00') {

		return nil, false, &errs.BusinessError{
			Code:    errs.CodeRequestParamError,
			Message: "重放幂等Key不能为空且不能超过128字节",
		}
	}

	// 查询原始任务
	// GetByID 已经实现应用权限隔离和不存在异常处理
	original, err := s.GetByID(
		ctx,
		appID,
		deliveryID,
	)

	if err != nil {
		return nil, false, err
	}

	// 只有失败任务允许手动重放
	if original.Status != model.DeliveryFailed {
		return nil, false, &errs.BusinessError{
			Code:    errs.CodeInvalidEntityState,
			Message: "仅允许重放已经失败的投递任务",
		}
	}

	// 创建新的投递任务
	now := time.Now()

	replay := &model.Delivery{
		// 关联信息
		ApplicationID:  original.ApplicationID,
		EventID:        original.EventID,
		SubscriptionID: original.SubscriptionID,

		// 复制原始任务的投递配置快照
		Endpoint:    original.Endpoint,
		TimeoutMS:   original.TimeoutMS,
		MaxAttempts: original.MaxAttempts,

		// 初始化新的任务生命周期
		Status:        model.DeliveryPending,
		AttemptCount:  0,
		NextAttemptAt: now,

		// 关联本次重放的原始任务
		ReplayOfID: &original.ID,
		ReplayKey:  &replayKey,
	}

	// 依靠数据库唯一约束实现幂等创建
	created, err := s.repo.CreateReplay(
		ctx,
		replay,
	)

	if err != nil {
		return nil, false, err
	}

	// 首次创建，直接返回新任务
	if created {
		return replay, true, nil
	}

	// 如果任务已经存在，查询已有重放任务
	existing, err := s.repo.GetByReplayKey(
		ctx,
		appID,
		deliveryID,
		replayKey,
	)

	if err != nil {
		return nil, false, err
	}

	return existing, false, nil
}
