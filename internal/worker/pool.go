package worker

import (
	"context"
	"sync"

	"github.com/hbx286/event-relay/internal/model"
)

type DeliveryJob struct {
	Delivery model.Delivery
}

// Pool 定义 Worker Pool 的行为
type Pool interface {
	Start(ctx context.Context)
	Submit(ctx context.Context, job DeliveryJob) error
	Stop(ctx context.Context) error
}

type DeliveryPool struct {
	// Worker 数量
	workerCount int
	// 任务队列
	jobs chan DeliveryJob
	// 用于等待 Worker 退出
	wg sync.WaitGroup
	// 单个任务的处理函数
	processor func(context.Context, model.Delivery)
}

func NewDeliveryPool(
	workerCount int,
	channelCapacity int,
	processor func(context.Context, model.Delivery),
) *DeliveryPool {
	return &DeliveryPool{
		workerCount: workerCount,
		jobs:        make(chan DeliveryJob, channelCapacity),
		processor:   processor,
	}
}

func (p *DeliveryPool) runWorker(ctx context.Context) {
	defer p.wg.Done()

	for job := range p.jobs {
		p.processor(ctx, job.Delivery)
	}
}

func (p *DeliveryPool) Start(ctx context.Context) {
	for i := 0; i < p.workerCount; i++ {
		p.wg.Add(1)

		go p.runWorker(ctx)
	}
}

func (p *DeliveryPool) Submit(
	ctx context.Context,
	job DeliveryJob,
) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case p.jobs <- job:
		return nil
	}
}

func (p *DeliveryPool) Stop(
	ctx context.Context,
) error {
	close(p.jobs)
	// 创建一个用于通知退出完成的 Channel
	done := make(chan struct{})

	go func() {
		// 等待所有 Worker 退出
		p.wg.Wait()

		// 通知所有 Worker 已经退出
		close(done)
	}()

	select {
	case <-done:
		// 所有 Worker 正常退出
		return nil

	case <-ctx.Done():
		// 等待超时或被取消
		return ctx.Err()
	}
}
