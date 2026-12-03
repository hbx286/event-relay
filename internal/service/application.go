package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/hbx286/event-relay/internal/errs"
	"github.com/hbx286/event-relay/internal/model"
	"github.com/hbx286/event-relay/internal/repository"
)

// 定义 ApplicationService 及其依赖
type ApplicationService struct {
	repo *repository.ApplicationRepository
}

// 初始化 Service
func NewApplicationService(
	repo *repository.ApplicationRepository,
) *ApplicationService {
	return &ApplicationService{
		repo: repo,
	}
}

// 创建应用
func (s *ApplicationService) Create(
	ctx context.Context,
	name string,
	description string,
) (*model.Application, string, error) {

	// 1. 生成 API Key
	apiKey, err := generateAPIKey()
	if err != nil {
		return nil, "", err
	}

	// 2. 计算 API Key 哈希值
	apiKeyHash := hashAPIKey(apiKey)

	// 3. 构建数据库实体
	app := &model.Application{
		Name:        name,
		Description: description,
		APIKeyHash:  apiKeyHash,
		Enabled:     true,
	}

	// 4. 调用 Repository 插入数据库
	if err := s.repo.Create(ctx, app); err != nil {

		// 唯一约束冲突
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, "", &errs.BusinessError{
				Code:    10002,
				Message: "应用名或API Key已存在",
			}
		}

		// 其他数据库错误继续向上返回
		return nil, "", fmt.Errorf("创建应用失败: %w", err)
	}

	// 5. 此时 app.ID 已经由 GORM 自动回填
	// 返回应用对象及原始 API Key
	return app, apiKey, nil
}

// 根据 ID 查询应用
func (s *ApplicationService) GetByID(
	ctx context.Context,
	id int64,
) (*model.Application, error) {

	app, err := s.repo.GetByID(ctx, id)

	// 将数据库错误转换为业务错误
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, &errs.BusinessError{
			Code:    10001,
			Message: "应用不存在",
		}
	}

	if err != nil {
		return nil, fmt.Errorf("查询应用出错: %w", err)
	}

	return app, nil
}

// 生成随机 API Key
func generateAPIKey() (string, error) {
	// 32 字节，即 256 bit 随机数据
	buf := make([]byte, 32)

	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("生成api key出错: %w", err)
	}

	// 转换为十六进制字符串，并添加产品前缀
	return "er_" + hex.EncodeToString(buf), nil
}

// 计算 API Key 哈希值
func hashAPIKey(apiKey string) string {
	hash := sha256.Sum256([]byte(apiKey))

	return hex.EncodeToString(hash[:])
}
