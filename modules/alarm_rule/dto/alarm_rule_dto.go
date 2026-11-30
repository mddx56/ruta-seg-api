package dto

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

const (
	MESSAGE_CREATED = "Regla creada"
	MESSAGE_UPDATED = "Regla actualizada"
	MESSAGE_DELETED = "Regla eliminada"
	MESSAGE_SUCCESS = "Éxito"

	AllDaysMask = 127
)

var (
	ErrInvalidRule  = errors.New("regla inválida")
	ErrRuleNotFound = errors.New("regla no encontrada")
)

type AlarmRuleRequest struct {
	Name                 string     `json:"name" binding:"required,max=100"`
	NotificationTypeCode string     `json:"notification_type_code" binding:"required"`
	DeviceIMEIs          []string   `json:"device_imeis"`
	SpeedLimit           *float64   `json:"speed_limit"`
	GeofenceID           *uuid.UUID `json:"geofence_id"`
	TimeStart            *string    `json:"time_start"`
	TimeEnd              *string    `json:"time_end"`
	DaysOfWeek           int        `json:"days_of_week"`
	IsActive             *bool      `json:"is_active"`
}

type AlarmRuleResponse struct {
	ID                   uuid.UUID  `json:"id"`
	Name                 string     `json:"name"`
	NotificationTypeCode string     `json:"notification_type_code"`
	DeviceIMEIs          []string   `json:"device_imeis"`
	SpeedLimit           *float64   `json:"speed_limit"`
	GeofenceID           *uuid.UUID `json:"geofence_id"`
	GeofenceName         *string    `json:"geofence_name,omitempty"`
	TimeStart            *string    `json:"time_start"`
	TimeEnd              *string    `json:"time_end"`
	DaysOfWeek           int        `json:"days_of_week"`
	IsActive             bool       `json:"is_active"`
	CreatedByID          uuid.UUID  `json:"created_by_id"`
	CreatedAt            time.Time  `json:"created_at"`
}

type RuleTypeResponse struct {
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
	Level       string  `json:"level"`
}
