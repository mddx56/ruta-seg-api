package repository

import (
	"context"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"gorm.io/gorm"
)

type AlarmTypeRepository interface {
	Create(ctx context.Context, alarmType *entities.AlarmType) error
	FindAll(ctx context.Context) ([]entities.AlarmType, error)
}

type alarmTypeRepository struct {
	db *gorm.DB
}

func NewAlarmTypeRepository(db *gorm.DB) AlarmTypeRepository {
	return &alarmTypeRepository{
		db: db,
	}
}

func (r *alarmTypeRepository) Create(ctx context.Context, alarmType *entities.AlarmType) error {
	return r.db.WithContext(ctx).Create(alarmType).Error
}

func (r *alarmTypeRepository) FindAll(ctx context.Context) ([]entities.AlarmType, error) {
	var alarmTypes []entities.AlarmType
	// tenant_id NULLS LAST deja primero los propios: un code repetido oculta al del sistema.
	if err := r.db.WithContext(ctx).Order("code ASC, tenant_id NULLS LAST").Find(&alarmTypes).Error; err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(alarmTypes))
	visible := alarmTypes[:0]
	for _, alarmType := range alarmTypes {
		if !seen[alarmType.Code] {
			seen[alarmType.Code] = true
			visible = append(visible, alarmType)
		}
	}
	return visible, nil
}
