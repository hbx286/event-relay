package database

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/hbx286/event-relay/internal/config"
)

func New(cfg config.DatabaseConfig) (*gorm.DB, func() error, error) {
	// 构建 PostgreSQL 连接地址
	// 使用 url.URL 避免密码中的特殊字符导致解析错误
	dsn := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(cfg.User, cfg.Password),
		Host:   net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
		Path:   "/" + cfg.Name,
	}

	query := dsn.Query()
	query.Set("sslmode", "disable")
	query.Set("TimeZone", "UTC")
	dsn.RawQuery = query.Encode()

	// 初始化 GORM
	db, err := gorm.Open(postgres.Open(dsn.String()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent), DisableAutomaticPing: true})
	if err != nil {
		return nil, nil, fmt.Errorf("open database failed")
	}

	// 获取底层 database/sql 连接池
	sqlDB, err := db.DB()
	if err != nil {
		return nil, nil, fmt.Errorf("get database pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(pingCtx); err != nil {
		sqlDB.Close()
		return nil, nil, fmt.Errorf("database connection failed")
	}
	// 配置连接池
	// 最大空闲连接数
	sqlDB.SetMaxIdleConns(15)
	// 最大连接数
	sqlDB.SetMaxOpenConns(20)
	// 连接最大生命周期
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	// 空闲连接最大存活时间
	sqlDB.SetConnMaxIdleTime(10 * time.Minute)

	return db, sqlDB.Close, nil
}
