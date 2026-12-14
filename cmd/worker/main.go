package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/hbx286/event-relay/internal/config"
	"github.com/hbx286/event-relay/internal/database"
	"github.com/hbx286/event-relay/internal/logger"
	"github.com/hbx286/event-relay/internal/repository"
	"github.com/hbx286/event-relay/internal/webhook"
	"github.com/hbx286/event-relay/internal/worker"
)

func main() {
	logger.Init()
	cfg, err := config.LoadWorker()
	if err != nil {
		slog.Error("加载配置失败", "error_category", fmt.Sprintf("%T", err))
		os.Exit(1)
	}

	db, cleanup, err := database.New(cfg.Database)
	if err != nil {
		slog.Error("初始化数据库失败", "error_category", fmt.Sprintf("%T", err))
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
	client := webhook.NewWebhookClient(allowedEndpoints, cfg.HTTP)
	defer client.Close()

	deliveryWorker := worker.NewDeliveryWorker(
		repo,
		eventRepo,
		client,
		cfg.Worker,
	)

	deliveryWorker.Run(ctx)
}
