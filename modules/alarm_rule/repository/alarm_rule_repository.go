package repository

import (
	"context"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"gorm.io/gorm"
)

type AlarmRuleRepository interface {
	Create(ctx context.Context, alarmRule *entities.AlarmRule) error
	FindAll(ctx context.Context) ([]entities.AlarmRule, error)
}

type alarmRuleRepository struct {
	db *gorm.DB
}

func NewAlarmRuleRepository(db *gorm.DB) AlarmRuleRepository {
	return &alarmRuleRepository{
		db: db,
	}
}

func (r *alarmRuleRepository) Create(ctx context.Context, alarmRule *entities.AlarmRule) error {
	// Omit evita que GORM inserte dispositivos inexistentes (upsert): solo se guardan las filas de la relación.
	return r.db.WithContext(ctx).Omit("Devices.*").Create(alarmRule).Error
}

func (r *alarmRuleRepository) FindAll(ctx context.Context) ([]entities.AlarmRule, error) {
	var alarmRules []entities.AlarmRule
	err := r.db.WithContext(ctx).Preload("AlarmType").Preload("Devices").Find(&alarmRules).Error
	return alarmRules, err
}
