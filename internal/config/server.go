package config

import "github.com/spf13/viper"

// ServerConfig 定义 API Server 自身的配置
type ServerConfig struct {
	Host string `mapstructure:"APP_HOST" validate:"required"`
	Port int    `mapstructure:"APP_PORT" validate:"min=1,max=65535"`
}

type ServerRuntimeConfig struct {
	Server   ServerConfig   `mapstructure:",squash"`
	Database DatabaseConfig `mapstructure:",squash"`
}

// 注册 Server 模块的默认配置与环境变量
func registerServer(v *viper.Viper) error {
	return registerDefaults(v, map[string]any{
		"APP_HOST": "0.0.0.0",
		"APP_PORT": 8080,
	})
}

// LoadServer 加载 Server 进程所需要的全部配置
func LoadServer() (*ServerRuntimeConfig, error) {
	var cfg ServerRuntimeConfig

	// 只注册 Server 和 Database 配置
	err := load(
		&cfg,
		registerServer,
		registerDatabase,
	)

	if err != nil {
		return nil, err
	}

	return &cfg, nil
}
