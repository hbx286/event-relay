package worker

import (
	"math/rand"
	"time"
)

type RetryPolicy struct {
	BaseDelay time.Duration
	MaxDelay  time.Duration
}

// Backoff 根据当前失败次数计算退避时间上限。
// 要求 attemptNo >= 1，且 0 < BaseDelay <= MaxDelay
func (p RetryPolicy) Backoff(
	attemptNo int32,
) time.Duration {
	delay := p.BaseDelay

	for i := int32(1); i < attemptNo; i++ {
		// 在乘法之前判断，避免整数溢出
		if delay > p.MaxDelay/2 {
			return p.MaxDelay
		}
		delay *= 2
	}
	return min(delay, p.MaxDelay)
}

// Delay 计算加入随机抖动后的实际重试间隔
func (p RetryPolicy) Delay(
	attemptNo int32,
) time.Duration {
	upper := p.Backoff(attemptNo)

	if upper <= 0 {
		return 0
	}
	return time.Duration(
		rand.Int63n(int64(upper)),
	)
}

func ShouldRetry(
	statusCode int,
	err error,
) bool {
	if statusCode != 0 {
		return statusCode == 429 ||
			statusCode >= 500 && statusCode <= 599
	}
	// 没有 HTTP 响应时，不代表所有本地错误都能重试
	return err != nil
}
