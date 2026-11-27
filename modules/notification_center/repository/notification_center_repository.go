package repository

import (
	"context"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/notification_center/dto"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/google/uuid"
	"github.com/samber/do"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type UserNotificationRepository interface {
	Create(ctx context.Context, notification *entities.UserNotification) error
	FindPageByUser(ctx context.Context, userID uuid.UUID, filter dto.NotificationFilter) ([]entities.UserNotification, int64, error)
	CountUnread(ctx context.Context, userID uuid.UUID) (int64, error)
	MarkRead(ctx context.Context, id uuid.UUID, userID uuid.UUID) (bool, error)
	MarkAllRead(ctx context.Context, userID uuid.UUID) (int64, error)
	FindVehicleSummary(ctx context.Context, vehicleID uuid.UUID) (dto.VehicleSummary, error)
}

type NotificationTypeRepository interface {
	FindAll(ctx context.Context, onlyActive bool) ([]entities.NotificationType, error)
	FindByID(ctx context.Context, id uuid.UUID) (entities.NotificationType, error)
	FindByCode(ctx context.Context, code string) (entities.NotificationType, error)
	Create(ctx context.Context, notificationType *entities.NotificationType) error
	Save(ctx context.Context, notificationType *entities.NotificationType) error
}

type PreferenceRepository interface {
	FindByUser(ctx context.Context, userID uuid.UUID) ([]entities.NotificationPreference, error)
	FindOne(ctx context.Context, userID, notificationTypeID uuid.UUID) (*entities.NotificationPreference, error)
	Upsert(ctx context.Context, preference *entities.NotificationPreference) error
	Delete(ctx context.Context, userID, notificationTypeID uuid.UUID) error
}

type userNotificationRepository struct {
	db *gorm.DB
}

func NewUserNotificationRepository(injector *do.Injector) (UserNotificationRepository, error) {
	return &userNotificationRepository{db: do.MustInvokeNamed[*gorm.DB](injector, constants.DB)}, nil
}

func (r *userNotificationRepository) Create(ctx context.Context, notification *entities.UserNotification) error {
	return r.db.WithContext(ctx).Create(notification).Error
}

func (r *userNotificationRepository) FindPageByUser(ctx context.Context, userID uuid.UUID, filter dto.NotificationFilter) ([]entities.UserNotification, int64, error) {
	query := r.db.WithContext(ctx).Model(&entities.UserNotification{}).Where("user_id = ?", userID)
	if filter.Unread != nil {
		if *filter.Unread {
			query = query.Where("read_at IS NULL")
		} else {
			query = query.Where("read_at IS NOT NULL")
		}
	}
	if filter.Level != "" {
		query = query.Where("level = ?", filter.Level)
	}
	if filter.NotificationTypeID != nil {
		query = query.Where("notification_type_id = ?", *filter.NotificationTypeID)
	}
	if filter.VehicleID != nil {
		query = query.Where("vehicle_id = ?", *filter.VehicleID)
	}
	if filter.FromTime != nil {
		query = query.Where("occurred_at >= ?", *filter.FromTime)
	}
	if filter.ToTime != nil {
		query = query.Where("occurred_at < ?", *filter.ToTime)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var notifications []entities.UserNotification
	err := query.
		Preload("NotificationType").
		Preload("Vehicle").
		Order("created_at DESC").
		Offset((filter.Page - 1) * filter.PerPage).
		Limit(filter.PerPage).
		Find(&notifications).Error
	return notifications, total, err
}

func (r *userNotificationRepository) CountUnread(ctx context.Context, userID uuid.UUID) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&entities.UserNotification{}).
		Where("user_id = ? AND read_at IS NULL", userID).
		Count(&count).Error
	return count, err
}

// MarkRead retorna false si la notificación no existe o no es del usuario; marcar una ya leída no cambia read_at.
func (r *userNotificationRepository) MarkRead(ctx context.Context, id uuid.UUID, userID uuid.UUID) (bool, error) {
	var count int64
	if err := r.db.WithContext(ctx).Model(&entities.UserNotification{}).Where("id = ? AND user_id = ?", id, userID).Count(&count).Error; err != nil {
		return false, err
	}
	if count == 0 {
		return false, nil
	}
	err := r.db.WithContext(ctx).
		Model(&entities.UserNotification{}).
		Where("id = ? AND user_id = ? AND read_at IS NULL", id, userID).
		Update("read_at", time.Now()).Error
	return true, err
}

func (r *userNotificationRepository) MarkAllRead(ctx context.Context, userID uuid.UUID) (int64, error) {
	result := r.db.WithContext(ctx).
		Model(&entities.UserNotification{}).
		Where("user_id = ? AND read_at IS NULL", userID).
		Update("read_at", time.Now())
	return result.RowsAffected, result.Error
}

func (r *userNotificationRepository) FindVehicleSummary(ctx context.Context, vehicleID uuid.UUID) (dto.VehicleSummary, error) {
	var vehicle entities.Vehicle
	if err := r.db.WithContext(ctx).Preload("Model.Make").Where("id = ?", vehicleID).Take(&vehicle).Error; err != nil {
		return dto.VehicleSummary{}, err
	}
	summary := dto.VehicleSummary{Plate: vehicle.PlateText()}
	if vehicle.Model != nil {
		summary.Model = vehicle.Model.ModelName
		if vehicle.Model.Make != nil {
			summary.Make = vehicle.Model.Make.MakeName
		}
	}
	return summary, nil
}

type notificationTypeRepository struct {
	db *gorm.DB
}

func NewNotificationTypeRepository(injector *do.Injector) (NotificationTypeRepository, error) {
	return &notificationTypeRepository{db: do.MustInvokeNamed[*gorm.DB](injector, constants.DB)}, nil
}

func (r *notificationTypeRepository) FindAll(ctx context.Context, onlyActive bool) ([]entities.NotificationType, error) {
	query := r.db.WithContext(ctx).Order("name ASC")
	if onlyActive {
		query = query.Where("status = ?", true)
	}
	var rows []entities.NotificationType
	err := query.Find(&rows).Error
	return rows, err
}

func (r *notificationTypeRepository) FindByID(ctx context.Context, id uuid.UUID) (entities.NotificationType, error) {
	var row entities.NotificationType
	err := r.db.WithContext(ctx).Where("id = ?", id).Take(&row).Error
	return row, err
}

func (r *notificationTypeRepository) FindByCode(ctx context.Context, code string) (entities.NotificationType, error) {
	var row entities.NotificationType
	err := r.db.WithContext(ctx).Where("code = ?", code).Take(&row).Error
	return row, err
}

func (r *notificationTypeRepository) Create(ctx context.Context, notificationType *entities.NotificationType) error {
	return r.db.WithContext(ctx).Create(notificationType).Error
}

func (r *notificationTypeRepository) Save(ctx context.Context, notificationType *entities.NotificationType) error {
	return r.db.WithContext(ctx).Save(notificationType).Error
}

type preferenceRepository struct {
	db *gorm.DB
}

func NewPreferenceRepository(injector *do.Injector) (PreferenceRepository, error) {
	return &preferenceRepository{db: do.MustInvokeNamed[*gorm.DB](injector, constants.DB)}, nil
}

func (r *preferenceRepository) FindByUser(ctx context.Context, userID uuid.UUID) ([]entities.NotificationPreference, error) {
	var rows []entities.NotificationPreference
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).Find(&rows).Error
	return rows, err
}

func (r *preferenceRepository) FindOne(ctx context.Context, userID, notificationTypeID uuid.UUID) (*entities.NotificationPreference, error) {
	var rows []entities.NotificationPreference
	if err := r.db.WithContext(ctx).
		Where("user_id = ? AND notification_type_id = ?", userID, notificationTypeID).
		Limit(1).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

func (r *preferenceRepository) Upsert(ctx context.Context, preference *entities.NotificationPreference) error {
	return r.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "user_id"}, {Name: "notification_type_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"enabled", "updated_at"}),
		}).
		Create(preference).Error
}

func (r *preferenceRepository) Delete(ctx context.Context, userID, notificationTypeID uuid.UUID) error {
	return r.db.WithContext(ctx).
		Where("user_id = ? AND notification_type_id = ?", userID, notificationTypeID).
		Delete(&entities.NotificationPreference{}).Error
}
