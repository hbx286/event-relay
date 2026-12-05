package dto

import "github.com/gin-gonic/gin"

type Response[T any] struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    T      `json:"data"`
}

type CursorResponse[T any] struct {
	List    []T  `json:"list"`
	HasMore bool `json:"has_more"`
}

// 成功响应
func SuccessResponse[T any](c *gin.Context, status int, data T) {
	c.JSON(status, Response[T]{
		Code:    0,
		Message: "success",
		Data:    data,
	})
}

// 失败响应
func FailResponse(c *gin.Context, status int, code int, message string) {
	c.JSON(status, Response[any]{
		Code:    code,
		Message: message,
		Data:    nil,
	})
}
