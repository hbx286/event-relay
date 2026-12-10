package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"log/slog"
	"time"

	"github.com/hbx286/event-relay/internal/config"
	"github.com/hbx286/event-relay/internal/model"
	"github.com/hbx286/event-relay/internal/repository"
	"github.com/hbx286/event-relay/internal/webhook"
)

type DeliveryWorker struct {
	repo          *repository.DeliveryRepository
	eventRepo     *repository.EventRepository
	webhookClient *webhook.WebhookClient
	cfg           config.WorkerConfig
	pool          Pool
	retryPolicy   RetryPolicy
	workerID      string
}

func NewDeliveryWorker(
	repo *repository.DeliveryRepository,
	eventRepo *repository.EventRepository,
	webhookClient *webhook.WebhookClient,
	cfg config.WorkerConfig,
) *DeliveryWorker {
	w := &DeliveryWorker{
		repo:          repo,
		eventRepo:     eventRepo,
		webhookClient: webhookClient,
		cfg:           cfg,
		workerID:      uuid.NewString(),
		retryPolicy: RetryPolicy{
			BaseDelay: cfg.RetryBaseDelay,
			MaxDelay:  cfg.RetryMaxDelay,
		},
	}
	w.pool = NewDeliveryPool(
		cfg.Count, cfg.ChannelCapacity, w.process,
	)
	return w
}

// 启动 Worker，阻塞运行直至 Context 被取消
func (w *DeliveryWorker) Run(ctx context.Context) {
	// 使用 slog 记录 Worker 启动日志
	slog.InfoContext(
		ctx,
		"Delivery worker started",
		"interval", w.cfg.PollInterval,
		"batch_size", w.cfg.BatchSize,
	)

	workerCtx, workerCancel := context.WithCancel(
		context.Background(),
	)
	defer workerCancel()

	// 启动固定数量的 Worker
	w.pool.Start(workerCtx)
	defer func() {
		slog.Info("开始关闭 Worker Pool")

		// 创建一个独立的停机 Context
		shutdownCtx, cancel := context.WithTimeout(
			context.Background(),
			w.cfg.ShutdownTimeout,
		)
		defer cancel()
		if err := w.pool.Stop(shutdownCtx); err != nil {
			slog.Warn(
				"Worker Pool 停机超时，取消在途任务",
				"error", err,
			)

			// 第二阶段：通知正在执行的任务取消
			workerCancel()

			// 额外提供时间, 让 Worker 退出并保存执行结果
			forceCtx, forceCancel := context.WithTimeout(
				context.Background(),
				w.cfg.ForceShutdownTimeout,
			)
			defer forceCancel()

			// 再次等待所有 Worker 退出
			// Stop 内部使用 sync.Once
			// 因此不会重复关闭 Channel
			if err := w.pool.Stop(forceCtx); err != nil {
				slog.Error(
					"Worker 未能在规定时间内退出",
					"error", err,
				)
			} else {
				slog.Info("Worker Pool 取消后已退出")
			}

			return
		}

		slog.Info("Worker Pool 正常关闭")
	}()

	// 2. 创建 Ticker，使用 Worker 的扫描间隔
	ticker := time.NewTicker(w.cfg.PollInterval)

	// 3. 使用 defer 停止 Ticker
	defer ticker.Stop()

	// 启动时立即尝试恢复遗留任务
	w.recoverExpired(ctx)

	// 启动时立即扫描可执行任务
	w.scan(ctx)

	// 4. 使用 for 构建无限循环
	for {
		select {
		case <-ctx.Done():
			slog.InfoContext(
				ctx,
				"Delivery worker stop",
			)
			return

		case <-ticker.C:
			// 先恢复租约过期的任务
			w.recoverExpired(ctx)
			w.scan(ctx)
		}
	}
}

// 扫描并处理待投递任务
func (w *DeliveryWorker) scan(ctx context.Context) {
	// 获取任务池剩余容量
	available := w.pool.Available()

	// 没有剩余空间，跳过本次扫描
	if available <= 0 {
		return
	}

	// 根据可用容量限制数据库读取数量
	limit := min(w.cfg.BatchSize, available)

	deliveries, err := w.repo.ListReady(ctx, limit)
	if err != nil {
		slog.ErrorContext(
			ctx,
			"扫描投递任务出错",
			"error", err,
		)
		return
	}

	if len(deliveries) == 0 {
		return
	}

	for _, delivery := range deliveries {
		if ctx.Err() != nil {
			slog.DebugContext(
				ctx,
				"context 已取消，停止扫描任务",
				"reason", ctx.Err(),
			)
			return
		}

		slog.InfoContext(
			ctx,
			"扫描到投递任务",
			slog.Int64("delivery_id", delivery.ID),
			slog.Int64("event_id", delivery.EventID),
			slog.Int64("subscription_id", delivery.SubscriptionID),
		)
		// 将 Delivery 包装成 DeliveryJob
		job := DeliveryJob{
			Delivery: delivery,
		}

		// 将任务提交给 Worker Pool
		err := w.pool.Submit(ctx, job)
		if err != nil {
			slog.ErrorContext(
				ctx,
				"提交投递任务失败",
				"delivery_id", delivery.ID,
				"error", err,
			)
			return
		}
	}
}

// 处理单个投递任务
func (w *DeliveryWorker) process(
	ctx context.Context,
	delivery model.Delivery,
) {
	// 检查 Context 是否已经取消
	// 如果已取消，直接返回
	if ctx.Err() != nil {
		slog.DebugContext(
			ctx,
			"context 已取消，停止扫描任务",
			"reason", ctx.Err(),
		)
		return
	}

	// 调用 DeliveryRepository.Claim 领取任务
	claimed, err := w.repo.Claim(
		ctx,
		delivery.ID,
		w.workerID,
		w.cfg.LeaseBuffer,
	)

	// 如果领取过程出现错误
	// 使用 slog 记录错误并返回
	if err != nil {
		slog.ErrorContext(
			ctx,
			"处理投递任务出错",
			"error", err,
		)
		return
	}

	// 未能领取任务。
	if claimed == nil {
		return
	}
	// 使用数据库返回的最新任务数据，覆盖旧快照
	delivery = *claimed
	// 领取任务时间
	startedAt := time.Now()

	// 根据 delivery.EventID 查询原始事件
	event, err := w.eventRepo.GetByID(ctx, delivery.EventID)

	if err != nil {
		slog.ErrorContext(
			ctx,
			"处理投递任务出错",
			"error", err,
		)
		// 更新任务失败状态
		w.finish(
			ctx,
			delivery,
			startedAt,
			nil,
			err,
		)

		return
	}

	// 构造 webhook.Payload
	payload := &webhook.Payload{
		EventID:   event.ExternalEventID,
		EventType: event.EventType,
		Data:      json.RawMessage(event.Payload),
	}

	// 使用 json.Marshal 将 Payload 序列化为 []byte
	p, err := json.Marshal(payload)
	// 如果序列化失败
	if err != nil {
		slog.ErrorContext(
			ctx,
			"序列化失败",
			"error", err,
		)
		// 更新任务失败状态
		w.finish(
			ctx,
			delivery,
			startedAt,
			nil,
			err,
		)
		return
	}

	// 将 delivery.TimeoutMS 转换为 time.Duration
	timeout := time.Duration(delivery.TimeoutMS) * time.Millisecond

	// 调用 WebhookClient.Send 发送请求
	result, err := w.webhookClient.Send(
		ctx, delivery.Endpoint, p, timeout,
	)

	// 如果请求出现错误
	// 记录 delivery_id、请求耗时和错误信息
	if err != nil {
		slog.InfoContext(
			ctx,
			"请求webhook失败",
			slog.Int64("delivery_id", delivery.ID),
			slog.Int64("duration_ms", result.Duration.Milliseconds()),
			"error", err,
		)

		// 保存失败结果
		w.finish(
			ctx,
			delivery,
			startedAt,
			result,
			err,
		)
		return
	}

	// 判断 result.IsSuccess()
	if !result.IsSuccess() {
		slog.InfoContext(
			ctx,
			"投递失败",
			slog.Int64("delivery_id", delivery.ID),
			slog.Int64("duration_ms", result.Duration.Milliseconds()),
			slog.Int("http_status", result.StatusCode),
		)
		w.finish(
			ctx,
			delivery,
			startedAt,
			result,
			err,
		)
		return
	}

	slog.InfoContext(
		ctx,
		"投递成功",
		slog.Int64("delivery_id", delivery.ID),
		slog.Int64("duration_ms", result.Duration.Milliseconds()),
		slog.Int("http_status", result.StatusCode),
	)

	w.finish(
		ctx,
		delivery,
		startedAt,
		result,
		nil,
	)
}

// 保存投递任务的最终执行结果
func (w *DeliveryWorker) finish(
	ctx context.Context,
	delivery model.Delivery,
	startedAt time.Time,
	result *webhook.DeliveryResult,
	cause error,
) {
	// 获取当前时间，作为任务结束时间
	now := time.Now()
	attemptNo := delivery.AttemptCount
	// 对本次执行结果进行分类
	success, retryable := classifyResult(result, cause)
	// 根据执行结果及重试策略决定任务的下一状态
	outcome := decideOutcome(
		success,
		retryable,
		attemptNo,
		delivery.MaxAttempts,
		now,
		w.retryPolicy,
	)

	// 初始化 DeliveryAttempt
	attempt := &model.DeliveryAttempt{
		DeliveryID: delivery.ID,
		AttemptNo:  attemptNo,
		Status:     model.AttemptFailed,
		StartedAt:  startedAt,
		FinishedAt: &now,
	}

	if success {
		attempt.Status = model.AttemptSuccess
	}

	// 判断 result 是否为 nil
	// 如果不为 nil：
	// 保存 DurationMS
	// 如果 StatusCode 大于 0，保存 HTTPStatus
	if result != nil {
		durationMS := result.Duration.Milliseconds()
		attempt.DurationMS = &durationMS

		if result.StatusCode > 0 {
			httpStatus := int32(result.StatusCode)
			attempt.HTTPStatus = &httpStatus
		}
	}

	// 仅在投递失败时保存错误信息
	if !success {
		switch {
		case cause != nil:
			message := webhook.SafeErrorMessage(cause)
			attempt.ErrorMessage = &message

		case result != nil && result.StatusCode > 0:
			message := fmt.Sprintf(
				"HTTP %d", result.StatusCode,
			)
			attempt.ErrorMessage = &message

		default:
			message := "未知投递错误"
			attempt.ErrorMessage = &message
		}
	}

	// 创建用于结果持久化的 Context
	// 避免原 Worker Context 取消后无法保存执行结果
	saveCtx, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		3*time.Second,
	)
	defer cancel()

	if delivery.ClaimToken == nil {
		slog.ErrorContext(
			saveCtx,
			"投递任务缺少领取令牌",
			"delivery_id", delivery.ID,
		)
		return
	}

	// 调用 DeliveryRepository.Finish 保存结果
	err := w.repo.Finish(
		saveCtx,
		*delivery.ClaimToken,
		outcome.Status,
		outcome.NextAttemptAt,
		attempt,
	)

	// 如果持久化失败，使用 slog 记录错误
	if err != nil {
		slog.ErrorContext(
			saveCtx,
			"保存投递结果失败",
			"delivery_id", delivery.ID,
			"attempt_no", attempt.AttemptNo,
			"error", err,
		)
	}
}
