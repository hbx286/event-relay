package router

import (
	"io/fs"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/hbx286/event-relay/docs"
)

func registerSwaggerRoutes(r *gin.Engine) {
	// 获取 Swagger UI 子文件系统
	ui, err := fs.Sub(docs.Assets, "ui")
	if err != nil {
		panic(err)
	}

	// 读取 Swagger UI 页面
	indexHTML, err := fs.ReadFile(ui, "index.html")
	if err != nil {
		panic(err)
	}

	// 读取 OpenAPI 规范文件
	openAPI, err := docs.Assets.ReadFile("swagger.json")
	if err != nil {
		panic(err)
	}

	// 挂载静态资源
	r.StaticFS("/swagger", http.FS(ui))

	// 注册 Swagger UI 页面
	r.GET("/docs", func(c *gin.Context) {
		c.Data(
			http.StatusOK,
			"text/html; charset=utf-8",
			indexHTML,
		)
	})

	// 注册 OpenAPI JSON 接口
	r.GET("/openapi.json", func(c *gin.Context) {
		c.Data(
			http.StatusOK,
			"application/json; charset=utf-8",
			openAPI,
		)
	})
}
