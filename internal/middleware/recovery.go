package middleware

import (
	"io"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/hbx286/event-relay/internal/dto"
)

func RecoveryHandler() gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(io.Discard, func(c *gin.Context, recovered any) {
		slog.ErrorContext(c.Request.Context(), "HTTP handler panic")
		// 阻止后续 Handler 执行
		c.Abort()

		// 如果响应已经发送，则不能重复写入
		if c.Writer.Written() {
			return
		}

		// 返回统一错误响应
		dto.FailResponse(
			c,
			http.StatusInternalServerError,
			50000,
			"internal server error",
		)
	})
}
