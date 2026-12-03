package docs

import "embed"

// 将 OpenAPI 文档和 Swagger UI 静态资源嵌入二进制文件
//
//go:embed swagger.json ui/*
var Assets embed.FS
