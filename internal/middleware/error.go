package middleware

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/hbx286/event-relay/internal/dto"
	"github.com/hbx286/event-relay/internal/errs"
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
		var bizErr *errs.BusinessError

		if errors.As(err, &bizErr) {
			// 默认返回 HTTP 200
			status := http.StatusOK

			// 根据业务错误码映射 HTTP 状态码
			switch bizErr.Code {
			case errs.CodeRequestBodyTooLarge:
				status = http.StatusRequestEntityTooLarge

			case errs.CodeRequestParamError:
				status = http.StatusBadRequest

			case errs.CodeForbidden:
				status = http.StatusForbidden

			case errs.CodeUnauthorized:
				status = http.StatusUnauthorized
			}

			dto.FailResponse(
				c,
				status,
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
			"error_category", fmt.Sprintf("%T", err),
		)

		// 7. 未知错误统一返回 HTTP 500
		dto.FailResponse(
			c,
			http.StatusInternalServerError,
			50000,
			"internal server error",
		)
	}
}
