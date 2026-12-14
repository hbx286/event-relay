package worker

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/hbx286/event-relay/internal/model"
	"github.com/hbx286/event-relay/internal/webhook"
)

func TestRetryPolicyBackoffAndJitter(t *testing.T) {
	p := RetryPolicy{BaseDelay: 2 * time.Second, MaxDelay: 10 * time.Second}
	for _, tc := range []struct {
		attempt int32
		upper   time.Duration
	}{{1, 2 * time.Second}, {2, 4 * time.Second}, {3, 8 * time.Second}, {4, 10 * time.Second}, {100, 10 * time.Second}} {
		if got := p.Backoff(tc.attempt); got != tc.upper {
			t.Errorf("Backoff(%d) = %s, want %s", tc.attempt, got, tc.upper)
		}
		for i := 0; i < 100; i++ {
			if got := p.Delay(tc.attempt); got < 0 || got >= tc.upper {
				t.Fatalf("Delay(%d) = %s, outside [0,%s)", tc.attempt, got, tc.upper)
			}
		}
	}
	large := RetryPolicy{BaseDelay: time.Duration(math.MaxInt64/2 + 1), MaxDelay: time.Duration(math.MaxInt64)}
	if got := large.Backoff(3); got != large.MaxDelay {
		t.Fatalf("overflow guard: got %s", got)
	}
}

func TestClassifyResult(t *testing.T) {
	for _, tc := range []struct {
		name           string
		status         int
		err            error
		success, retry bool
	}{
		{"200", 200, nil, true, false}, {"204", 204, nil, true, false},
		{"400", 400, nil, false, false}, {"401", 401, nil, false, false},
		{"429", 429, nil, false, true}, {"503", 503, nil, false, true},
		{"timeout", 0, context.DeadlineExceeded, false, true},
		{"connection failure", 0, errors.Join(webhook.ErrTransport, errors.New("connection refused")), false, true},
		{"invalid endpoint", 0, webhook.ErrEndpointNotAllowed, false, false},
		{"canceled", 0, context.Canceled, false, false},
		{"transport canceled", 0, errors.Join(webhook.ErrTransport, context.Canceled), false, false},
		{"event transient", 0, webhook.ErrEventLookup, false, true},
		{"event missing", 0, webhook.ErrEventMissing, false, false},
		{"serialization", 0, webhook.ErrSerialization, false, false},
		{"unknown", 0, errors.New("database error"), false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var result *webhook.DeliveryResult
			if tc.status != 0 {
				result = &webhook.DeliveryResult{StatusCode: tc.status}
			}
			success, retry := classifyResult(result, tc.err)
			if success != tc.success || retry != tc.retry {
				t.Fatalf("got (%v,%v), want (%v,%v)", success, retry, tc.success, tc.retry)
			}
		})
	}
}

func TestLocalErrorsArePermanent(t *testing.T) {
	for _, cause := range []error{webhook.ErrEndpointNotAllowed, webhook.ErrInvalidTimeout, context.Canceled} {
		success, retry := classifyResult(nil, cause)
		if success || retry {
			t.Errorf("local error classified as retry: %v", cause)
		}
	}
}

func TestDecideOutcomeAttemptBoundary(t *testing.T) {
	p := RetryPolicy{BaseDelay: time.Second, MaxDelay: time.Second}
	for _, tc := range []struct {
		attempt        int32
		success, retry bool
		want           model.DeliveryStatus
	}{
		{1, false, true, model.DeliveryRetrying}, {2, false, true, model.DeliveryRetrying},
		{3, false, true, model.DeliveryFailed}, {1, false, false, model.DeliveryFailed},
		{3, true, false, model.DeliverySuccess},
	} {
		got := decideOutcome(tc.success, tc.retry, tc.attempt, 3, p)
		if got.Status != tc.want {
			t.Errorf("attempt %d: status %s, want %s", tc.attempt, got.Status, tc.want)
		}
		if (got.RetryDelay != nil) != (tc.want == model.DeliveryRetrying) {
			t.Errorf("attempt %d: next time presence mismatch", tc.attempt)
		}
	}
}

func TestCancellationAfterSendingIsRetryableWithinLimit(t *testing.T) {
	r := &webhook.DeliveryResult{RequestStarted: true}
	success, retry := classifyResult(r, errors.Join(webhook.ErrTransport, context.Canceled))
	if success || !retry {
		t.Fatal("sent cancellation must be uncertain and retryable")
	}
	for _, n := range []int32{1, 3} {
		out := decideOutcome(success, retry, n, 3, RetryPolicy{BaseDelay: time.Second, MaxDelay: time.Second})
		want := model.DeliveryRetrying
		if n == 3 {
			want = model.DeliveryFailed
		}
		if out.Status != want {
			t.Fatalf("attempt %d: %s", n, out.Status)
		}
	}
}
