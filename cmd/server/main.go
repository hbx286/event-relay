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
	config, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	db, cleanup, err := database.New(config)
	if err != nil {
		log.Fatal(err)
	}
	defer cleanup()

	router := router.New(db)
	addr := net.JoinHostPort(
		config.AppHost,
		strconv.Itoa(config.AppPort),
	)
	router.Run(addr)
}
