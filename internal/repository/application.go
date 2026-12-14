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

// 获取应用列表
func (r *ApplicationRepository) List(
	ctx context.Context,
	cursor *int64,
	limit int,
) ([]model.Application, error) {
	ctx, cancel := context.WithTimeout(ctx, repositoryTimeout)
	defer cancel()
	var applications []model.Application
	stmt := r.db.WithContext(ctx)
	if cursor != nil {
		stmt = stmt.Where("id > ?", *cursor)
	}
	err := stmt.Order("id").Limit(limit).Find(&applications).Error
	return applications, err
}

// 创建应用
func (r *ApplicationRepository) Create(
	ctx context.Context,
	app *model.Application,
) error {
	ctx, cancel := context.WithTimeout(ctx, repositoryTimeout)
	defer cancel()
	return r.db.WithContext(ctx).Create(app).Error
}

// 根据 ID 查询应用
func (r *ApplicationRepository) GetByID(
	ctx context.Context,
	id int64,
) (*model.Application, error) {
	ctx, cancel := context.WithTimeout(ctx, repositoryTimeout)
	defer cancel()
	var app model.Application

	err := r.db.WithContext(ctx).
		First(&app, id).
		Error

	if err != nil {
		return nil, err
	}

	return &app, nil
}

// 根据 name 查询应用
func (r *ApplicationRepository) GetByName(
	ctx context.Context,
	name string,
) (*model.Application, error) {
	ctx, cancel := context.WithTimeout(ctx, repositoryTimeout)
	defer cancel()
	var app model.Application

	err := r.db.WithContext(ctx).
		Where("name = ?", name).
		First(&app).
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
	ctx, cancel := context.WithTimeout(ctx, repositoryTimeout)
	defer cancel()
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

// 更新
func (r *ApplicationRepository) Update(
	ctx context.Context,
	id int64,
	data map[string]any,
) error {
	ctx, cancel := context.WithTimeout(ctx, repositoryTimeout)
	defer cancel()
	result := r.db.WithContext(ctx).Model(&model.Application{}).Where("id = ?", id).Updates(data)
	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// 删除
func (r *ApplicationRepository) DeleteByID(
	ctx context.Context,
	id int64,
) error {
	ctx, cancel := context.WithTimeout(ctx, repositoryTimeout)
	defer cancel()
	result := r.db.WithContext(ctx).Where("id = ?", id).Delete(&model.Application{})
	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}
