package worker

import (
	"context"
	"errors"
	"sync"

	"github.com/hbx286/event-relay/internal/model"
)

var ErrPoolStopped = errors.New("worker pool stopped")

type DeliveryJob struct {
	Delivery model.Delivery
}

// Pool 定义 Worker Pool 的行为
type Pool interface {
	Start(ctx context.Context)
	Submit(ctx context.Context, job DeliveryJob) error
	Stop(ctx context.Context) error
	Available() int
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
	// 保护 inFlight 的并发访问
	mu sync.Mutex
	// 记录已经提交但尚未处理完成的任务
	inFlight map[int64]struct{}
	// 所有 Worker 退出后关闭该 Channel
	done chan struct{}
	// 保证任务 Channel 只会被关闭一次
	stopOnce sync.Once
	submitMu sync.Mutex
	submitWG sync.WaitGroup
	stopped  bool
	stopping chan struct{}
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
		inFlight:    make(map[int64]struct{}),
		done:        make(chan struct{}),
		stopping:    make(chan struct{}),
	}
}

func (p *DeliveryPool) runWorker(ctx context.Context) {
	defer p.wg.Done()

	for job := range p.jobs {
		if ctx.Err() != nil {
			p.release(job.Delivery.ID)
			continue
		}
		p.execute(ctx, job)
	}
}

func (p *DeliveryPool) execute(
	ctx context.Context,
	job DeliveryJob,
) {
	// 无论 processor 正常返回还是提前返回，
	// 都释放任务登记
	defer p.release(job.Delivery.ID)

	p.processor(ctx, job.Delivery)
}

func (p *DeliveryPool) Start(ctx context.Context) {
	for i := 0; i < p.workerCount; i++ {
		p.wg.Add(1)

		go p.runWorker(ctx)
	}

	// 启动一个专门等待 Worker 退出的 Goroutine
	go func() {
		// 阻塞，直到所有 Worker 退出
		p.wg.Wait()

		// 关闭 done, 通知所有等待方
		// Worker 已经全部退出
		close(p.done)
	}()
}

func (p *DeliveryPool) Submit(
	ctx context.Context,
	job DeliveryJob,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	p.submitMu.Lock()
	if p.stopped {
		p.submitMu.Unlock()
		return ErrPoolStopped
	}
	p.submitWG.Add(1)
	p.submitMu.Unlock()
	defer p.submitWG.Done()
	deliveryID := job.Delivery.ID

	// 尝试登记任务
	// 如果已经存在，则跳过重复提交
	if !p.reserve(deliveryID) {
		return nil
	}
	select {
	case <-p.stopping:
		p.release(deliveryID)
		return ErrPoolStopped
	case <-ctx.Done():
		// 提交失败，撤销登记
		p.release(deliveryID)
		return ctx.Err()
	case p.jobs <- job:
		return nil
	}
}

func (p *DeliveryPool) Stop(
	ctx context.Context,
) error {
	p.stopOnce.Do(func() {
		p.submitMu.Lock()
		p.stopped = true
		close(p.stopping)
		p.submitMu.Unlock()
		go func() { p.submitWG.Wait(); close(p.jobs) }()
	})

	select {
	case <-p.done:
		// 所有 Worker 正常退出
		return nil

	case <-ctx.Done():
		// 等待超时或被取消
		return ctx.Err()
	}
}

func (p *DeliveryPool) reserve(deliveryID int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	if _, exists := p.inFlight[deliveryID]; exists {
		return false
	}
	p.inFlight[deliveryID] = struct{}{}
	return true
}

func (p *DeliveryPool) release(deliveryID int64) {
	p.mu.Lock()
	defer p.mu.Unlock()

	delete(p.inFlight, deliveryID)
}

func (p *DeliveryPool) Available() int {
	p.mu.Lock()
	defer p.mu.Unlock()

	// 最大容纳任务数量
	capacity := p.workerCount + cap(p.jobs)

	// 剩余任务容量
	available := capacity - len(p.inFlight)

	return max(available, 0)
}
