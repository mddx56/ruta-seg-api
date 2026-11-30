package repository

import (
	"context"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type AlarmRuleRepository interface {
	Create(ctx context.Context, rule *entities.AlarmRule) error
	Update(ctx context.Context, rule *entities.AlarmRule, imeis []string) error
	Delete(ctx context.Context, id uuid.UUID) error
	SetActive(ctx context.Context, id uuid.UUID, active bool) error
	FindAll(ctx context.Context, owner *uuid.UUID) ([]entities.AlarmRule, error)
	FindByID(ctx context.Context, id uuid.UUID, owner *uuid.UUID) (entities.AlarmRule, error)
	FindRuleType(ctx context.Context, code string) (entities.NotificationType, error)
	ListRuleTypes(ctx context.Context) ([]entities.NotificationType, error)
	CountDevices(ctx context.Context, imeis []string) (int64, error)
	CountOwnedDevices(ctx context.Context, imeis []string, owner uuid.UUID) (int64, error)
	GeofenceUsable(ctx context.Context, id uuid.UUID, owner *uuid.UUID) (bool, error)
}

type alarmRuleRepository struct {
	db *gorm.DB
}

func NewAlarmRuleRepository(db *gorm.DB) AlarmRuleRepository {
	return &alarmRuleRepository{db: db}
}

func (r *alarmRuleRepository) Create(ctx context.Context, rule *entities.AlarmRule) error {
	// Omit evita que GORM inserte dispositivos inexistentes (upsert): solo se guardan las filas de la relación.
	return r.db.WithContext(ctx).Omit("Devices.*").Create(rule).Error
}

func (r *alarmRuleRepository) Update(ctx context.Context, rule *entities.AlarmRule, imeis []string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&entities.AlarmRule{}).
			Where("id = ?", rule.ID).
			Select("name", "notification_type_code", "speed_limit", "geofence_id", "time_start", "time_end", "days_of_week", "is_active", "updated_at").
			Updates(rule)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}

		if err := tx.Exec("DELETE FROM alarm_rule_devices WHERE alarm_rule_id = ?", rule.ID).Error; err != nil {
			return err
		}
		for _, imei := range imeis {
			if err := tx.Exec("INSERT INTO alarm_rule_devices (alarm_rule_id, device_imei) VALUES (?, ?)", rule.ID, imei).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *alarmRuleRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rule entities.AlarmRule
		if err := tx.First(&rule, "id = ?", id).Error; err != nil {
			return err
		}
		if err := tx.Exec("DELETE FROM alarm_rule_devices WHERE alarm_rule_id = ?", id).Error; err != nil {
			return err
		}
		return tx.Delete(&entities.AlarmRule{}, "id = ?", id).Error
	})
}

func (r *alarmRuleRepository) SetActive(ctx context.Context, id uuid.UUID, active bool) error {
	result := r.db.WithContext(ctx).Model(&entities.AlarmRule{}).Where("id = ?", id).Update("is_active", active)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// ownedBy limita la consulta a las reglas que creó el usuario; con owner nil (admin) no filtra.
func ownedBy(query *gorm.DB, owner *uuid.UUID) *gorm.DB {
	if owner == nil {
		return query
	}
	return query.Where("created_by_id = ?", *owner)
}

func (r *alarmRuleRepository) FindAll(ctx context.Context, owner *uuid.UUID) ([]entities.AlarmRule, error) {
	var rules []entities.AlarmRule
	err := ownedBy(r.db.WithContext(ctx), owner).Preload("Devices").Preload("Geofence").Order("name ASC").Find(&rules).Error
	return rules, err
}

func (r *alarmRuleRepository) FindByID(ctx context.Context, id uuid.UUID, owner *uuid.UUID) (entities.AlarmRule, error) {
	var rule entities.AlarmRule
	err := ownedBy(r.db.WithContext(ctx), owner).Preload("Devices").Preload("Geofence").First(&rule, "id = ?", id).Error
	return rule, err
}

func (r *alarmRuleRepository) FindRuleType(ctx context.Context, code string) (entities.NotificationType, error) {
	var notificationType entities.NotificationType
	err := r.db.WithContext(ctx).Where("code = ? AND requires_rule = true AND status = true", code).First(&notificationType).Error
	return notificationType, err
}

func (r *alarmRuleRepository) ListRuleTypes(ctx context.Context) ([]entities.NotificationType, error) {
	var types []entities.NotificationType
	err := r.db.WithContext(ctx).Where("requires_rule = true AND status = true").Order("name ASC").Find(&types).Error
	return types, err
}

func (r *alarmRuleRepository) CountDevices(ctx context.Context, imeis []string) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&entities.Device{}).Where("imei IN ?", imeis).Count(&count).Error
	return count, err
}

// CountOwnedDevices cuenta los IMEI con instalación activa en un vehículo del usuario.
func (r *alarmRuleRepository) CountOwnedDevices(ctx context.Context, imeis []string, owner uuid.UUID) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&entities.DeviceInstallation{}).
		Joins("JOIN vehicles ON vehicles.id = device_installations.vehicle_id").
		Where("device_installations.removed_at IS NULL AND vehicles.user_id = ? AND device_installations.imei IN ?", owner, imeis).
		Distinct("device_installations.imei").
		Count(&count).Error
	return count, err
}

func (r *alarmRuleRepository) GeofenceUsable(ctx context.Context, id uuid.UUID, owner *uuid.UUID) (bool, error) {
	query := r.db.WithContext(ctx).Model(&entities.Geofence{}).Where("id = ? AND status = true", id)
	if owner != nil {
		query = query.Where("created_by_id = ?", *owner)
	}
	var count int64
	err := query.Count(&count).Error
	return count > 0, err
}
