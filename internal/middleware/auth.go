package middleware

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/hbx286/event-relay/internal/dto"
	"github.com/hbx286/event-relay/internal/errs"
	"github.com/hbx286/event-relay/internal/service"
)

const ApplicationIDKey = "application_id"

func APIKeyAuth(
	svc *service.ApplicationService,
) gin.HandlerFunc {

	return func(c *gin.Context) {

		// 1. 从 HTTP 请求头获取 API Key
		apiKey := c.GetHeader("X-API-Key")

		// 2. 调用 Service 认证应用
		app, err := svc.Authenticate(
			c.Request.Context(),
			apiKey,
		)

		if err != nil {
			// 终止后续中间件及 Handler 的执行
			c.Abort()

			switch {
			case errors.Is(err, errs.ErrInvalidAPIKey):
				c.Header("WWW-Authenticate", `ApiKey realm="event-relay"`)

				dto.FailResponse(
					c,
					http.StatusUnauthorized,
					errs.CodeUnauthorized,
					"API Key 无效或缺失",
				)

			case errors.Is(err, errs.ErrApplicationDisabled):
				dto.FailResponse(
					c,
					http.StatusForbidden,
					errs.CodeForbidden,
					"应用已禁用",
				)

			default:
				// 未知错误交给全局错误处理中间件
				_ = c.Error(err)
			}

			return
		}

		// 3. 将认证后的 Application ID 注入请求上下文
		c.Set(ApplicationIDKey, app.ID)

		// 4. 继续执行后续中间件及 Handler
		c.Next()
	}
}

// 从 Gin Context 中获取认证后的应用 ID
func GetApplicationID(c *gin.Context) (int64, bool) {
	value, exists := c.Get(ApplicationIDKey)

	if !exists {
		return 0, false
	}

	applicationID, ok := value.(int64)

	return applicationID, ok
}
