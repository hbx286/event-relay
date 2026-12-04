package dto

import "time"

// 创建应用请求
type CreateApplicationRequest struct {
	Name        string `json:"name" binding:"required,min=2,max=64"`
	Description string `json:"description" binding:"max=255"`
}

// 更新应用请求
type UpdateApplicationRequest struct {
	Name        *string `json:"name" binding:"omitempty,min=2,max=64"`
	Description *string `json:"description" binding:"omitempty,max=255"`
	Enabled     *bool   `json:"enabled" binding:"omitempty"`
}

// 应用详情响应
type ApplicationResponse struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Enabled     bool      `json:"enabled"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// 创建应用响应
type CreateApplicationResponse struct {
	ApplicationResponse

	APIKey string `json:"api_key"`
}
