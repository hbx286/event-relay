package config

import (
	"fmt"
	"os"

	"github.com/go-playground/validator/v10"
	"github.com/spf13/viper"
)

type Config struct {
    AppHost    string `mapstructure:"APP_HOST" validate:"required"`
    AppPort    int    `mapstructure:"APP_PORT" validate:"min=1,max=65535"`
    DBHost     string `mapstructure:"DB_HOST" validate:"required"`
    DBPort     int    `mapstructure:"DB_PORT" validate:"min=1,max=65535"`
    DBUser     string `mapstructure:"DB_USER" validate:"required"`
    DBPassword string `mapstructure:"DB_PASSWORD" validate:"required"`
    DBName     string `mapstructure:"DB_NAME" validate:"required"`
}

func Load() (*Config, error) {
    v := viper.New()

    // 指定配置文件
    v.SetConfigFile(".env")
    v.SetConfigType("env")

    // 设置默认值
    v.SetDefault("APP_HOST", "0.0.0.0")
    v.SetDefault("APP_PORT", 8080)
    v.SetDefault("DB_HOST", "localhost")
    v.SetDefault("DB_PORT", 5432)

    // 显式绑定环境变量
    for _, key := range []string{
        "APP_HOST",
        "APP_PORT",
        "DB_HOST",
        "DB_PORT",
        "DB_USER",
        "DB_PASSWORD",
        "DB_NAME",
    } {
        if err := v.BindEnv(key); err != nil {
            return nil, err
        }
    }

    // 读取配置文件，允许文件不存在
    if err := v.ReadInConfig(); err != nil {
        if !os.IsNotExist(err) {
            return nil, err
        }
    }

    // 将配置映射为结构体
    var cfg Config
    if err := v.Unmarshal(&cfg); err != nil {
        return nil, err
    }
	// 校验配置字段
	validate := validator.New()

	if err := validate.Struct(&cfg); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

    return &cfg, nil
}