package middleware

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const RequestIDKey = "request_id"

func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 生成当前请求的唯一 ID
		requestID := uuid.NewString()

		// 保存到 Gin Context
		c.Set(RequestIDKey, requestID)

		// 设置 HTTP 响应头
		c.Header("X-Request-ID", requestID)

		// 继续执行后续中间件和 Handler
		c.Next()
	}
}
