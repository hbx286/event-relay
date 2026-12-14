package repository

import (
	"context"

	"gorm.io/gorm"

	"github.com/hbx286/event-relay/internal/model"
)

type DeliveryAttemptRepository struct {
	db *gorm.DB
}

func NewDeliveryAttemptRepository(
	db *gorm.DB,
) *DeliveryAttemptRepository {
	return &DeliveryAttemptRepository{
		db: db,
	}
}

func (r *DeliveryAttemptRepository) ListByDeliveryID(
	ctx context.Context,
	appID int64,
	deliveryID int64,
	cursor *int32,
	limit int,
) ([]model.DeliveryAttempt, error) {
	ctx, cancel := context.WithTimeout(ctx, repositoryTimeout)
	defer cancel()
	var attempts []model.DeliveryAttempt

	query := r.db.WithContext(ctx).
		Model(&model.DeliveryAttempt{}).
		Select("delivery_attempts.*").
		Joins(`
            JOIN deliveries
                ON deliveries.id = delivery_attempts.delivery_id
        `).
		Where("deliveries.application_id = ?", appID).
		Where("delivery_attempts.delivery_id = ?", deliveryID)

	if cursor != nil {
		query = query.Where(
			"delivery_attempts.attempt_no > ?",
			*cursor,
		)
	}

	err := query.
		Order("delivery_attempts.attempt_no ASC").
		Limit(limit).
		Find(&attempts).Error

	if err != nil {
		return nil, err
	}

	return attempts, nil
}
