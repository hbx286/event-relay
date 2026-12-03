package middleware

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/hbx286/event-relay/internal/error"
	"github.com/hbx286/event-relay/internal/response"
)

func BusinessErrorHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 1. 执行后续中间件及路由处理函数
		c.Next()

		// 2. 如果没有错误，则直接返回
		if len(c.Errors) == 0 {
			return
		}

		// 3. 获取最后一个登记的错误
		err := c.Errors.Last().Err

		// 4. 如果 HTTP 响应已经写入，则不能重复写入
		if c.Writer.Written() {
			return
		}

		// 5. 判断是否属于自定义业务错误
		var bizErr *error.BusinessError

		if errors.As(err, &bizErr) {
			response.Fail(
				c,
				http.StatusOK,
				bizErr.Code,
				bizErr.Message,
			)
			return
		}

		// 6. 记录未知错误，供开发人员排查
		slog.ErrorContext(
			c.Request.Context(),
			"internal server error",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"error", err,
		)

		// 7. 未知错误统一返回 HTTP 500
		response.Fail(
			c,
			http.StatusInternalServerError,
			50000,
			"internal server error",
		)
	}
}
