package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/hbx286/event-relay/internal/response"
)

func RecoveryHandler() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered any) {
		// 阻止后续 Handler 执行
		c.Abort()

		// 如果响应已经发送，则不能重复写入
		if c.Writer.Written() {
			return
		}

		// 返回统一错误响应
		response.Fail(
			c,
			http.StatusInternalServerError,
			50000,
			"internal server error",
		)
	})
}
