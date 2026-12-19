package repository

import (
	"context"

	"gin-admin-api/internal/modules/system/model"
)

func (r *Repository) CreateOperationLog(ctx context.Context, log *model.OperationLog) error {
	return r.db.WithContext(ctx).Create(log).Error
}
