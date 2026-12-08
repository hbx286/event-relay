package repository

import (
    "context"

    "gorm.io/gorm"

    "github.com/hbx286/event-relay/internal/model"
)

type DeliveryRepository struct {
    db *gorm.DB
}

func NewDeliveryRepository(db *gorm.DB) *DeliveryRepository {
    return &DeliveryRepository{db: db}
}

// 批量创建投递任务
func (r *DeliveryRepository) CreateBatch(
    ctx context.Context,
    deliveries []model.Delivery,
) error {
    if len(deliveries) == 0 {
        return nil
    }

    return r.db.WithContext(ctx).
        CreateInBatches(&deliveries, 100).
        Error
}