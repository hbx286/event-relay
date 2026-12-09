package config

import "github.com/spf13/viper"

// DatabaseConfig 定义 PostgreSQL 数据库连接配置
type DatabaseConfig struct {
	Host     string `mapstructure:"DB_HOST" validate:"required"`
	Port     int    `mapstructure:"DB_PORT" validate:"min=1,max=65535"`
	User     string `mapstructure:"DB_USER" validate:"required"`
	Password string `mapstructure:"DB_PASSWORD" validate:"required"`
	Name     string `mapstructure:"DB_NAME" validate:"required"`
}

// registerDatabase 注册数据库配置
// Server 和 Worker 都会调用该方法
func registerDatabase(v *viper.Viper) error {
	// 注册具有默认值的配置项
	if err := registerDefaults(v, map[string]any{
		"DB_HOST": "localhost",
		"DB_PORT": 5432,
	}); err != nil {
		return err
	}

	// 数据库账号、密码和数据库名称不提供默认值
	// 必须由环境变量或配置文件提供
	return bindEnv(
		v,
		"DB_USER",
		"DB_PASSWORD",
		"DB_NAME",
	)
}
