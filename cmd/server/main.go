package main

import (
	"log"
	"net"
	"strconv"

	"github.com/hbx286/event-relay/internal/config"
	"github.com/hbx286/event-relay/internal/database"
	"github.com/hbx286/event-relay/internal/router"
)

// @title Event Relay API
// @version 1.0
// @description 事件转发与投递管理平台
// @securityDefinitions.apikey ApiKeyAuth
// @in header
// @name X-API-Key
// @description 应用 API Key，用于应用身份认证
func main() {
	cfg, err := config.LoadServer()
	if err != nil {
		log.Fatal("server initialization failed")
	}
	db, cleanup, err := database.New(cfg.Database)
	if err != nil {
		log.Fatal("server initialization failed")
	}
	defer cleanup()

	router := router.New(db)
	addr := net.JoinHostPort(
		cfg.Server.Host,
		strconv.Itoa(cfg.Server.Port),
	)
	router.Run(addr)
}
