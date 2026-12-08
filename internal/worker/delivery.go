package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/hbx286/event-relay/internal/repository"
)

type DeliveryWorker struct {
	repo      *repository.DeliveryRepository
	interval  time.Duration
	batchSize int
}

func NewDeliveryWorker(
	repo *repository.DeliveryRepository,
	interval time.Duration,
	batchSize int,
) *DeliveryWorker {
	return &DeliveryWorker{
		repo:      repo,
		interval:  interval,
		batchSize: batchSize,
	}
}

// 启动 Worker，阻塞运行直至 Context 被取消
func (w *DeliveryWorker) Run(ctx context.Context) {
	// 使用 slog 记录 Worker 启动日志
	slog.InfoContext(
		ctx,
		"Delivery worker started",
		"interval", w.interval,
		"batch_size", w.batchSize,
	)

	// 2. 创建 Ticker，使用 Worker 的扫描间隔
	ticker := time.NewTicker(w.interval)

	// 3. 使用 defer 停止 Ticker
	defer ticker.Stop()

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
			w.scan(ctx)
		}
	}
}

// 扫描并处理待投递任务
func (w *DeliveryWorker) scan(ctx context.Context) {
	deliveries, err := w.repo.ListPending(ctx, w.batchSize)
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
	}
}
