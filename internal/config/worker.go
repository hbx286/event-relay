package config

import (
	"time"

	"github.com/spf13/viper"
)

// WorkerConfig 定义投递引擎自身的配置
type WorkerConfig struct {
	DatabaseTimeout time.Duration `mapstructure:"WORKER_DATABASE_TIMEOUT" validate:"gt=0"`
	// Worker Goroutine 数量
	Count int `mapstructure:"WORKER_COUNT" validate:"gt=0"`

	// Channel 缓冲容量
	// 允许为 0，表示无缓冲 Channel
	ChannelCapacity int `mapstructure:"WORKER_CHANNEL_CAPACITY" validate:"gte=0"`

	// 单次数据库扫描的最大任务数量
	BatchSize int `mapstructure:"WORKER_BATCH_SIZE" validate:"gt=0"`

	// 数据库扫描间隔
	PollInterval time.Duration `mapstructure:"WORKER_POLL_INTERVAL" validate:"gt=0"`

	// 正常停机等待时间
	ShutdownTimeout time.Duration `mapstructure:"WORKER_SHUTDOWN_TIMEOUT" validate:"gt=0"`

	// 取消在途任务后的额外等待时间
	ForceShutdownTimeout time.Duration `mapstructure:"WORKER_FORCE_SHUTDOWN_TIMEOUT" validate:"gt=0"`

	// 任务重试的基础间隔
	RetryBaseDelay time.Duration `mapstructure:"WORKER_RETRY_BASE_DELAY" validate:"gt=0"`
	// 任务重试的最大间隔
	RetryMaxDelay time.Duration `mapstructure:"WORKER_RETRY_MAX_DELAY" validate:"gtefield=RetryBaseDelay"`

	// 任务租约的额外安全时间
	LeaseBuffer time.Duration `mapstructure:"WORKER_LEASE_BUFFER" validate:"gt=0"`
	// 单次扫描最多恢复的过期任务数量
	RecoveryBatchSize int `mapstructure:"WORKER_RECOVERY_BATCH_SIZE" validate:"gt=0"`
}

type WorkerRuntimeConfig struct {
	Worker   WorkerConfig   `mapstructure:",squash"`
	HTTP     HTTPConfig     `mapstructure:",squash"`
	Database DatabaseConfig `mapstructure:",squash"`
}

// 注册 Worker 模块的默认配置与环境变量
func registerWorker(v *viper.Viper) error {
	return registerDefaults(v, map[string]any{
		"WORKER_DATABASE_TIMEOUT":       3 * time.Second,
		"WORKER_COUNT":                  5,
		"WORKER_CHANNEL_CAPACITY":       10,
		"WORKER_BATCH_SIZE":             100,
		"WORKER_POLL_INTERVAL":          3 * time.Second,
		"WORKER_SHUTDOWN_TIMEOUT":       30 * time.Second,
		"WORKER_FORCE_SHUTDOWN_TIMEOUT": 5 * time.Second,
		"WORKER_RETRY_BASE_DELAY":       2 * time.Second,
		"WORKER_RETRY_MAX_DELAY":        60 * time.Second,
		"WORKER_LEASE_BUFFER":           15 * time.Second,
		"WORKER_RECOVERY_BATCH_SIZE":    100,
	})
}

// LoadWorker 加载 Worker 进程所需要的全部配置
func LoadWorker() (*WorkerRuntimeConfig, error) {
	var cfg WorkerRuntimeConfig

	// 只注册 Worker、HTTP Client 和 Database 配置
	err := load(
		&cfg,
		registerWorker,
		registerHTTP,
		registerDatabase,
	)

	if err != nil {
		return nil, err
	}

	return &cfg, nil
}
