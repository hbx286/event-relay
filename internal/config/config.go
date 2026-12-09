package config

import (
	"fmt"
	"os"

	"github.com/go-playground/validator/v10"
	"github.com/spf13/viper"
)

// bindEnv 将指定的配置项绑定到系统环境变量
func bindEnv(v *viper.Viper, keys ...string) error {
	// 遍历所有需要绑定的环境变量名称
	for _, key := range keys {
		if err := v.BindEnv(key); err != nil {
			return fmt.Errorf(
				"bind environment variable %s: %w",
				key,
				err,
			)
		}
	}

	return nil
}

// registerDefaults 注册默认配置, 并绑定对应的环境变量
func registerDefaults(
	v *viper.Viper,
	defaults map[string]any,
) error {
	for key, value := range defaults {
		// 设置配置项的默认值
		v.SetDefault(key, value)

		// 将配置项绑定到系统环境变量
		if err := bindEnv(v, key); err != nil {
			return err
		}
	}

	return nil
}

// load 是所有运行进程共用的配置加载方法
func load(
	target any,
	registers ...func(*viper.Viper) error,
) error {
	// 1. 创建独立的 Viper 实例
	v := viper.New()

	// 2. 指定本地开发使用的配置文件
	v.SetConfigFile(".env")
	v.SetConfigType("env")

	// 3. 执行调用方传入的配置注册函数
	//
	// LoadServer 会传入 Server 和 Database 注册函数
	// LoadWorker 会传入 Worker、HTTP 和 Database 注册函数
	for _, register := range registers {
		if err := register(v); err != nil {
			return err
		}
	}

	// 4. 读取 .env 配置文件
	//
	// 在 Docker 或 Kubernetes 中, 配置通常通过环境变量提供
	// 因此允许 .env 文件不存在
	if err := v.ReadInConfig(); err != nil {
		if !os.IsNotExist(err) {
			return fmt.Errorf("read config: %w", err)
		}
	}

	// 5. 将配置解析到调用方传入的结构体中
	if err := v.Unmarshal(target); err != nil {
		return fmt.Errorf("unmarshal config: %w", err)
	}

	// 6. 根据结构体上的 validate Tag 执行配置校验
	validate := validator.New()

	if err := validate.Struct(target); err != nil {
		return fmt.Errorf("invalid config: %w", err)
	}

	return nil
}
