package dto

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	MESSAGE_SUCCESS               = "Éxito"
	MESSAGE_CREATED               = "Creado exitosamente"
	MESSAGE_UPDATED               = "Actualizado exitosamente"
	MESSAGE_FAILED_BAD_REQUEST    = "Petición incorrecta"
	MESSAGE_FAILED_INVALID_ID     = "ID inválido"
	MESSAGE_INTERNAL_SERVER_ERROR = "Error interno del servidor"
)

var (
	ErrNotificationTypeNotFound  = errors.New("tipo de notificación no encontrado")
	ErrNotificationTypeInactive  = errors.New("tipo de notificación deshabilitado")
	ErrDuplicateNotificationCode = errors.New("ya existe un tipo de notificación con ese código")
	ErrInvalidNotificationCode   = errors.New("código inválido: solo mayúsculas, números y guion bajo (ej. LOW_BATTERY)")
	ErrMandatoryNotification     = errors.New("esta notificación es obligatoria y no se puede desactivar")
	ErrNotificationNotFound      = errors.New("notificación no encontrada")
	ErrInvalidDateFilter         = errors.New("fecha inválida")
)

const (
	SkippedTypeDisabled = "type_disabled"
	SkippedUserDisabled = "user_disabled"
	SkippedNoOwner      = "no_owner"
)

// NotificationFilter: fechas en RFC3339 o YYYY-MM-DD; el rango es sobre occurred_at.
type NotificationFilter struct {
	Unread    *bool      `form:"unread"`
	Level     string     `form:"level" binding:"omitempty,oneof=info warning critical"`
	Type      string     `form:"type"`
	VehicleID *uuid.UUID `form:"vehicle_id"`
	From      string     `form:"from"`
	To        string     `form:"to"`
	Page      int        `form:"page"`
	PerPage   int        `form:"per_page"`

	NotificationTypeID *uuid.UUID `form:"-"`
	FromTime           *time.Time `form:"-"`
	ToTime             *time.Time `form:"-"`
}

type NotificationVehicle struct {
	ID    uuid.UUID `json:"id"`
	Placa string    `json:"placa"`
}

type NotificationResponse struct {
	ID         uuid.UUID            `json:"id"`
	Type       string               `json:"type"`
	TypeName   string               `json:"type_name"`
	Level      string               `json:"level"`
	Title      string               `json:"title"`
	Message    string               `json:"message"`
	Data       *string              `json:"data,omitempty"`
	Vehicle    *NotificationVehicle `json:"vehicle,omitempty"`
	Read       bool                 `json:"read"`
	ReadAt     *time.Time           `json:"read_at,omitempty"`
	OccurredAt time.Time            `json:"occurred_at"`
	CreatedAt  time.Time            `json:"created_at"`
}

type NotificationPageResponse struct {
	Items   []NotificationResponse `json:"items"`
	Total   int64                  `json:"total"`
	Page    int                    `json:"page"`
	PerPage int                    `json:"per_page"`
}

type UnreadCountResponse struct {
	Unread int64 `json:"unread"`
}

type NotificationTypeResponse struct {
	ID             uuid.UUID `json:"id"`
	Code           string    `json:"code"`
	Name           string    `json:"name"`
	Description    *string   `json:"description,omitempty"`
	Level          string    `json:"level"`
	DefaultEnabled bool      `json:"default_enabled"`
	Mandatory      bool      `json:"mandatory"`
	Status         bool      `json:"status"`
}

type NotificationTypeCreateRequest struct {
	Code           string  `json:"code" binding:"required,max=50"`
	Name           string  `json:"name" binding:"required,max=100"`
	Description    *string `json:"description"`
	Level          string  `json:"level" binding:"required,oneof=info warning critical"`
	DefaultEnabled *bool   `json:"default_enabled"`
	Mandatory      bool    `json:"mandatory"`
}

// El code no se edita: lo referencia el código que emite las notificaciones.
type NotificationTypeUpdateRequest struct {
	Name           *string `json:"name" binding:"omitempty,max=100"`
	Description    *string `json:"description"`
	Level          *string `json:"level" binding:"omitempty,oneof=info warning critical"`
	DefaultEnabled *bool   `json:"default_enabled"`
	Mandatory      *bool   `json:"mandatory"`
}

type PreferenceResponse struct {
	NotificationTypeID uuid.UUID `json:"notification_type_id"`
	Code               string    `json:"code"`
	Name               string    `json:"name"`
	Description        *string   `json:"description,omitempty"`
	Level              string    `json:"level"`
	Mandatory          bool      `json:"mandatory"`
	Enabled            bool      `json:"enabled"`
}

type PreferenceItem struct {
	NotificationTypeID uuid.UUID `json:"notification_type_id" binding:"required"`
	Enabled            *bool     `json:"enabled" binding:"required"`
}

type UpdatePreferencesRequest struct {
	Preferences []PreferenceItem `json:"preferences" binding:"required,min=1,dive"`
}

// NotifyResult le permite a motos-socket avisar a Slack igual que cuando hacía la push él mismo.
type NotifyResult struct {
	Saved         bool
	SkippedReason string
	PushSent      bool
	PushError     string
}

// DeviceEventInput es un evento detectado por motos-socket; el texto lo arma la API con placa y modelo.
type DeviceEventInput struct {
	UserID     uuid.UUID
	VehicleID  uuid.UUID
	Code       string
	Data       map[string]string
	OccurredAt time.Time
}

type NotifyInput struct {
	UserID     uuid.UUID
	Code       string
	Title      string
	Message    string
	VehicleID  *uuid.UUID
	Data       map[string]string
	OccurredAt time.Time
}

type VehicleSummary struct {
	Plate string
	Make  string
	Model string
}

// ModelName une marca y modelo, p. ej. "Honda CB190".
func (v VehicleSummary) ModelName() string {
	return strings.TrimSpace(v.Make + " " + v.Model)
}

// Label es "Honda CB190 (1234ABC)"; la placa puede faltar en tenants donde no es obligatoria.
func (v VehicleSummary) Label() string {
	modelName := v.ModelName()
	switch {
	case modelName != "" && v.Plate != "":
		return fmt.Sprintf("%s (%s)", modelName, v.Plate)
	case modelName != "":
		return modelName
	case v.Plate != "":
		return v.Plate
	default:
		return "Tu vehículo"
	}
}
