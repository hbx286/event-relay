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

// 查询应用
func (s *ApplicationService) GetList(
	ctx context.Context,
	cursor *int64,
	limit int,
) ([]model.Application, bool, error) {
	applications, err := s.repo.List(ctx, cursor, limit+1)

	if err != nil {
		return make([]model.Application, 0), false, err
	}

	if len(applications) > limit {
		return applications[:limit], true, nil
	}

	return applications, false, nil
}

// 创建应用
func (s *ApplicationService) Create(
	ctx context.Context,
	name string,
	description string,
) (*model.Application, string, error) {

	_, err := s.repo.GetByName(ctx, name)

	if err == nil {
		return nil, "", &errs.BusinessError{
			Code:    errs.CodeEntityExisted,
			Message: "应用名已存在",
		}
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, "", err
	}

	apiKey, err := generateAPIKey()
	if err != nil {
		return nil, "", err
	}

	apiKeyHash := hashAPIKey(apiKey)
	_, err = s.repo.GetByAPIKeyHash(ctx, apiKeyHash)
	if err == nil {
		return nil, "", &errs.BusinessError{
			Code:    errs.CodeEntityExisted,
			Message: "api key已存在",
		}
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, "", err
	}

	app := &model.Application{
		Name:        name,
		Description: description,
		APIKeyHash:  apiKeyHash,
		Enabled:     true,
	}

	if err := s.repo.Create(ctx, app); err != nil {
		return nil, "", fmt.Errorf("创建应用失败: %w", err)
	}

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
			Code:    errs.CodeEntityNotFound,
			Message: "应用不存在",
		}
	}

	if err != nil {
		return nil, fmt.Errorf("查询应用出错: %w", err)
	}

	return app, nil
}

// 更新
func (s *ApplicationService) UpdateByID(
	ctx context.Context,
	id int64,
	data map[string]any,
) error {
	app, err := s.repo.GetByID(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &errs.BusinessError{
			Code:    errs.CodeEntityNotFound,
			Message: "应用不存在",
		}
	}
	if err != nil {
		return err
	}

	if value, ok := data["name"].(string); ok && value != app.Name {
		_, err := s.repo.GetByName(ctx, value)
		// 应用存在
		if err == nil {
			return &errs.BusinessError{
				Code:    errs.CodeEntityExisted,
				Message: "应用名已存在",
			}
		}
		// 非应用不存在
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
	}

	err = s.repo.Update(ctx, id, data)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &errs.BusinessError{
			Code:    errs.CodeEntityNotFound,
			Message: "应用不存在",
		}
	}
	if err != nil {
		return fmt.Errorf("更新应用出错: %w", err)
	}

	return nil
}

// 删除
func (s *ApplicationService) Delete(
	ctx context.Context,
	id int64,
) error {
	err := s.repo.DeleteByID(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &errs.BusinessError{
			Code:    errs.CodeEntityNotFound,
			Message: "应用不存在",
		}
	}

	return err
}

// 根据 API Key 认证应用身份
func (s *ApplicationService) Authenticate(
	ctx context.Context,
	apiKey string,
) (*model.Application, error) {

	// 1. 校验 API Key 是否为空
	if apiKey == "" {
		return nil, errs.ErrInvalidAPIKey
	}

	// 2. 计算 API Key 哈希值
	hash := hashAPIKey(apiKey)

	// 3. 根据哈希值查询应用
	app, err := s.repo.GetByAPIKeyHash(ctx, hash)

	// 4. 应用不存在，说明 API Key 无效
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errs.ErrInvalidAPIKey
	}

	// 5. 数据库连接异常等其他错误
	if err != nil {
		return nil, fmt.Errorf("认证应用失败: %w", err)
	}

	// 6. 判断应用是否启用
	if !app.Enabled {
		return nil, errs.ErrApplicationDisabled
	}

	// 7. 返回认证成功的应用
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
