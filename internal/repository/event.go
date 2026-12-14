package repository

import (
	"context"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/hbx286/event-relay/internal/model"
)

type EventRepository struct {
	db *gorm.DB
}

func (r *EventRepository) GetByID(
	ctx context.Context,
	id int64,
) (*model.Event, error) {
	ctx, cancel := context.WithTimeout(ctx, repositoryTimeout)
	defer cancel()
	var event model.Event

	err := r.db.WithContext(ctx).
		Where("id = ?", id).
		First(&event).
		Error
	if err != nil {
		return nil, err
	}
	return &event, nil
}

func NewEventRepository(db *gorm.DB) *EventRepository {
	return &EventRepository{
		db: db,
	}
}

// 创建事件，如果事件已存在则跳过插入
func (r *EventRepository) Create(
	ctx context.Context,
	event *model.Event,
) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, repositoryTimeout)
	defer cancel()
	result := r.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "application_id"},
				{Name: "external_event_id"},
			},
			DoNothing: true,
		}).
		Create(event)

	if result.Error != nil {
		return false, result.Error
	}

	return result.RowsAffected > 0, nil
}

func (r *EventRepository) GetByExternalID(
	ctx context.Context,
	applicationID int64,
	externalID string,
) (*model.Event, error) {
	ctx, cancel := context.WithTimeout(ctx, repositoryTimeout)
	defer cancel()
	var event model.Event

	err := r.db.WithContext(ctx).
		Where("application_id = ? and external_event_id = ?", applicationID, externalID).
		First(&event).
		Error

	if err != nil {
		return nil, err
	}

	return &event, nil
}

// GetByApplicationIDAndID 查询指定应用下的事件
func (r *EventRepository) GetByApplicationIDAndID(
	ctx context.Context,
	appID int64,
	eventID int64,
) (*model.Event, error) {
	ctx, cancel := context.WithTimeout(ctx, repositoryTimeout)
	defer cancel()
	var event model.Event

	err := r.db.WithContext(ctx).
		Where("application_id = ?", appID).
		Where("id = ?", eventID).
		First(&event).Error

	if err != nil {
		return nil, err
	}

	return &event, nil
}

func (r *EventRepository) IsSameContent(
	ctx context.Context,
	eventID int64,
	eventType string,
	payload datatypes.JSON,
) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, repositoryTimeout)
	defer cancel()
	var count int64

	err := r.db.WithContext(ctx).
		Model(&model.Event{}).
		Where("id = ?", eventID).
		Where("event_type = ?", eventType).
		Where("payload = CAST(? AS jsonb)", string(payload)).
		Count(&count).Error

	if err != nil {
		return false, err
	}

	return count > 0, nil
}
