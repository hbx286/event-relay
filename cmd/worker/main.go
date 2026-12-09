package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hbx286/event-relay/internal/config"
	"github.com/hbx286/event-relay/internal/database"
	"github.com/hbx286/event-relay/internal/logger"
	"github.com/hbx286/event-relay/internal/repository"
	"github.com/hbx286/event-relay/internal/webhook"
	"github.com/hbx286/event-relay/internal/worker"
)

func main() {
	logger.Init()
	cfg, err := config.Load()
	if err != nil {
		slog.Error("加载配置失败", "error", err)
		os.Exit(1)
	}

	db, cleanup, err := database.New(cfg)
	if err != nil {
		slog.Error("初始化数据库失败", "error", err)
		os.Exit(1)
	}
	defer cleanup()

	// 创建能够监听系统退出信号的 Context, 监听 SIGINT 和 SIGTERM
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	allowedEndpoints := []string{
		"http://127.0.0.1:8081/webhook/success",
		"http://127.0.0.1:8081/webhook/failure",
		"http://127.0.0.1:8081/webhook/timeout",
	}

	repo := repository.NewDeliveryRepository(db)
	eventRepo := repository.NewEventRepository(db)
	client := webhook.NewWebhookClient(allowedEndpoints)
	defer client.Close()

	// 初始化 DeliveryWorker, 扫描间隔: 3 秒, 每批数量: 100
	deliveryWorker := worker.NewDeliveryWorker(
		repo,
		eventRepo,
		client,
		3*time.Second,
		100,
		5,
		10,
	)

	deliveryWorker.Run(ctx)
}
