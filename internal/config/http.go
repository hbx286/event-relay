package config

import (
	"time"

	"github.com/spf13/viper"
)

// HTTPConfig 定义 Webhook HTTP Client 的连接池配置
type HTTPConfig struct {
	// 全局最大空闲连接数量
	MaxIdleConns int `mapstructure:"HTTP_MAX_IDLE_CONNS" validate:"gt=0"`

	// 每个 Host 最大空闲连接数量
	MaxIdleConnsPerHost int `mapstructure:"HTTP_MAX_IDLE_CONNS_PER_HOST" validate:"gt=0"`

	// 每个 Host 最大连接总数
	MaxConnsPerHost int `mapstructure:"HTTP_MAX_CONNS_PER_HOST" validate:"gt=0"`

	// 空闲连接存活时间
	IdleConnTimeout time.Duration `mapstructure:"HTTP_IDLE_CONN_TIMEOUT" validate:"gt=0"`

	// TLS 握手超时时间
	TLSHandshakeTimeout time.Duration `mapstructure:"HTTP_TLS_HANDSHAKE_TIMEOUT" validate:"gt=0"`

	// 网络连接建立超时时间
	DialTimeout time.Duration `mapstructure:"HTTP_DIAL_TIMEOUT" validate:"gt=0"`

	// TCP KeepAlive 配置
	TCPKeepAlive time.Duration `mapstructure:"HTTP_TCP_KEEP_ALIVE" validate:"gt=0"`
}

// 注册 HTTP Client 模块的配置
func registerHTTP(v *viper.Viper) error {
	return registerDefaults(v, map[string]any{
		"HTTP_MAX_IDLE_CONNS":          100,
		"HTTP_MAX_IDLE_CONNS_PER_HOST": 10,
		"HTTP_MAX_CONNS_PER_HOST":      10,
		"HTTP_IDLE_CONN_TIMEOUT":       90 * time.Second,
		"HTTP_TLS_HANDSHAKE_TIMEOUT":   5 * time.Second,
		"HTTP_DIAL_TIMEOUT":            3 * time.Second,
		"HTTP_TCP_KEEP_ALIVE":          30 * time.Second,
	})
}
