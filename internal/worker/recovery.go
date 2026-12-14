package worker

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

// recoverExpired 扫描并恢复租约过期的任务
func (w *DeliveryWorker) recoverExpired(
	ctx context.Context,
) {
	timeout := w.cfg.DatabaseTimeout
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	// 为单次恢复操作设置超时
	recoveryCtx, cancel := context.WithTimeout(
		ctx,
		timeout,
	)
	defer cancel()

	recovered, err := w.repo.RecoverExpired(
		recoveryCtx,
		w.cfg.RecoveryBatchSize,
		w.retryPolicy.Delay,
	)

	if err != nil {
		slog.ErrorContext(
			recoveryCtx,
			"恢复过期投递任务失败",
			"error_category", fmt.Sprintf("%T", err),
		)
		return
	}

	if recovered > 0 {
		slog.InfoContext(
			recoveryCtx,
			"过期投递任务恢复完成",
			"recovered", recovered,
			"worker_id", w.workerID,
		)
	}
}
