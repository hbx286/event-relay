package logger

import (
	"log/slog"
	"os"
)

func Init() {
	handler := slog.NewTextHandler(
		os.Stdout,
		&slog.HandlerOptions{
			Level:     slog.LevelDebug,
			AddSource: true,
		},
	)

	logger := slog.New(handler)

	// 设置全局默认 Logger
	slog.SetDefault(logger)
}
