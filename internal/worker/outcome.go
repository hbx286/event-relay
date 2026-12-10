package worker

import (
	"context"
	"errors"
	"time"

	"github.com/hbx286/event-relay/internal/model"
	"github.com/hbx286/event-relay/internal/webhook"
)

type DeliveryOutcome struct {
	Status        model.DeliveryStatus
	NextAttemptAt *time.Time
}

func decideOutcome(
	success bool,
	retryable bool,
	attemptNo int32,
	maxAttempts int32,
	now time.Time,
	policy RetryPolicy,
) DeliveryOutcome {
	if success {
		return DeliveryOutcome{
			Status: model.DeliverySuccess,
		}
	}
	if !retryable {
		return DeliveryOutcome{
			Status: model.DeliveryFailed,
		}
	}
	if attemptNo >= maxAttempts {
		return DeliveryOutcome{
			Status: model.DeliveryFailed,
		}
	}
	delay := policy.Delay(attemptNo)
	nextAttemptAt := now.Add(delay)
	return DeliveryOutcome{
		Status:        model.DeliveryRetrying,
		NextAttemptAt: &nextAttemptAt,
	}
}

func classifyResult(
	result *webhook.DeliveryResult,
	cause error,
) (success bool, retryable bool) {
	// 如果已经收到 HTTP 响应，按照状态码分类
	if result != nil && result.StatusCode > 0 {
		status := result.StatusCode

		switch {
		case status >= 200 && status < 300:
			return true, false

		case status == 429:
			return false, true

		case status >= 500 && status <= 599:
			return false, true

		default:
			return false, false
		}
	}

	// 请求超时，允许重试
	if errors.Is(cause, context.DeadlineExceeded) {
		return false, true
	}

	// HTTP 传输失败，允许重试
	if errors.Is(cause, webhook.ErrTransport) {
		return false, true
	}

	// 未知错误、非法配置等默认不重试
	return false, false
}
