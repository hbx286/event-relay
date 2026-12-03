package repository

import (
	"context"

	"gorm.io/gorm"

	"github.com/hbx286/event-relay/internal/model"
)

type ApplicationRepository struct {
	db *gorm.DB
}

// 通过构造函数注入数据库实例
func NewApplicationRepository(db *gorm.DB) *ApplicationRepository {
	return &ApplicationRepository{
		db: db,
	}
}

// 创建应用
func (r *ApplicationRepository) Create(
	ctx context.Context,
	app *model.Application,
) error {
	return r.db.WithContext(ctx).Create(app).Error
}

// 根据 ID 查询应用
func (r *ApplicationRepository) GetByID(
	ctx context.Context,
	id int64,
) (*model.Application, error) {
	var app model.Application

	err := r.db.WithContext(ctx).
		First(&app, id).
		Error

	if err != nil {
		return nil, err
	}

	return &app, nil
}

// 根据 API Key 哈希值查询应用
func (r *ApplicationRepository) GetByAPIKeyHash(
	ctx context.Context,
	hash string,
) (*model.Application, error) {
	var app model.Application

	err := r.db.WithContext(ctx).
		Where("api_key_hash = ?", hash).
		First(&app).
		Error

	if err != nil {
		return nil, err
	}

	return &app, nil
}
