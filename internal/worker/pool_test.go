package worker

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/hbx286/event-relay/internal/model"
)

func TestPoolCapacityDuplicateAndStop(t *testing.T) {
	started := make(chan int64, 2)
	release := make(chan struct{})
	pool := NewDeliveryPool(1, 1, func(_ context.Context, d model.Delivery) { started <- d.ID; <-release })
	pool.Start(context.Background())
	if got := pool.Available(); got != 2 {
		t.Fatalf("available initially = %d", got)
	}
	if err := pool.Submit(context.Background(), DeliveryJob{Delivery: model.Delivery{BaseModel: model.BaseModel{ID: 1}}}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("first job did not start")
	}
	if err := pool.Submit(context.Background(), DeliveryJob{Delivery: model.Delivery{BaseModel: model.BaseModel{ID: 2}}}); err != nil {
		t.Fatal(err)
	}
	if err := pool.Submit(context.Background(), DeliveryJob{Delivery: model.Delivery{BaseModel: model.BaseModel{ID: 2}}}); err != nil {
		t.Fatal(err)
	}
	if got := pool.Available(); got != 0 {
		t.Fatalf("available at capacity = %d", got)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := pool.Stop(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Stop during active job = %v", err)
	}
	close(release)
	ctx2, cancel2 := context.WithTimeout(context.Background(), time.Second)
	defer cancel2()
	if err := pool.Stop(ctx2); err != nil {
		t.Fatalf("Stop after release = %v", err)
	}
	if got := pool.Available(); got != 2 {
		t.Fatalf("available after stop = %d", got)
	}
}

func TestSubmitAfterStopReturnsError(t *testing.T) {
	pool := NewDeliveryPool(1, 0, func(context.Context, model.Delivery) {})
	pool.Start(context.Background())
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := pool.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if p := recover(); p != nil {
			t.Errorf("Submit after Stop panicked: %v", p)
		}
	}()
	if err := pool.Submit(context.Background(), DeliveryJob{Delivery: model.Delivery{BaseModel: model.BaseModel{ID: 1}}}); err == nil {
		t.Error("Submit after Stop accepted a job")
	}
}

func TestConcurrentSubmitStop(t *testing.T) {
	for n := 0; n < 50; n++ {
		p := NewDeliveryPool(2, 1, func(context.Context, model.Delivery) {})
		p.Start(context.Background())
		var wg sync.WaitGroup
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		for i := 0; i < 20; i++ {
			wg.Add(1)
			go func(id int64) {
				defer wg.Done()
				err := p.Submit(ctx, DeliveryJob{Delivery: model.Delivery{BaseModel: model.BaseModel{ID: id}}})
				if err != nil && !errors.Is(err, ErrPoolStopped) {
					t.Errorf("submit: %v", err)
				}
			}(int64(i))
		}
		if err := p.Stop(ctx); err != nil {
			t.Fatal(err)
		}
		wg.Wait()
		cancel()
	}
}
