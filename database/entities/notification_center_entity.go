package entities

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Codes que emite el código; deben existir en notification_types (los siembra la migración).
const (
	NotificationPowerDisconnected  = "POWER_DISCONNECTED"
	NotificationIgnitionOn         = "IGNITION_ON"
	NotificationLowInternalBattery = "LOW_INTERNAL_BATTERY"
	NotificationMovingWhileOff     = "MOVING_WHILE_OFF"
	NotificationSpeedExceeded      = "SPEED_EXCEEDED"
	NotificationGeofenceEnter      = "GEOFENCE_ENTER"
	NotificationGeofenceExit       = "GEOFENCE_EXIT"
	NotificationOutOfSchedule      = "OUT_OF_SCHEDULE"
)

const (
	NotificationLevelInfo     = "info"
	NotificationLevelWarning  = "warning"
	NotificationLevelCritical = "critical"
)

// NotificationType es el catálogo global de eventos notificables.
type NotificationType struct {
	ID             uuid.UUID `gorm:"type:uuid;primary_key;default:uuid_generate_v4()" json:"id"`
	Code           string    `gorm:"type:varchar(50);not null;uniqueIndex" json:"code"`
	Name           string    `gorm:"type:varchar(100);not null" json:"name"`
	Description    *string   `gorm:"type:text" json:"description,omitempty"`
	Level          string    `gorm:"type:varchar(10);not null;default:'info'" json:"level"`
	DefaultEnabled bool      `gorm:"not null;default:true" json:"default_enabled"`
	// Mandatory: el usuario no puede desactivarla en sus preferencias.
	Mandatory bool `gorm:"not null;default:false" json:"mandatory"`
	// RequiresRule: el evento lo dispara una regla configurable (alarm_rules) y no una detección fija del socket.
	RequiresRule bool `gorm:"not null;default:false" json:"requires_rule"`

	Timestamp
}

// EnabledFor es la única regla de "¿este usuario recibe este aviso?"; preference es nil si nunca la cambió.
func (t NotificationType) EnabledFor(preference *NotificationPreference) bool {
	if t.Mandatory {
		return true
	}
	if preference == nil {
		return t.DefaultEnabled
	}
	return preference.Enabled
}

func (NotificationType) TableName() string {
	return "notification_types"
}

func (t *NotificationType) BeforeCreate(tx *gorm.DB) (err error) {
	if t.ID == uuid.Nil {
		t.ID = uuid.New()
	}
	return
}

// UserNotification es la bandeja de ruta-seg; Level se copia del tipo para que el historial no cambie si el tipo cambia.
type UserNotification struct {
	ID       uuid.UUID `gorm:"type:uuid;primary_key;default:uuid_generate_v4()" json:"id"`
	TenantID uuid.UUID `gorm:"type:uuid;not null;index" json:"-"`

	UserID uuid.UUID `gorm:"type:uuid;not null;index:ix_notifications_user_created,priority:1" json:"user_id"`
	User   *User     `gorm:"foreignKey:UserID" json:"user,omitempty"`

	NotificationTypeID uuid.UUID         `gorm:"type:uuid;not null;index" json:"notification_type_id"`
	NotificationType   *NotificationType `gorm:"foreignKey:NotificationTypeID" json:"notification_type,omitempty"`

	VehicleID *uuid.UUID `gorm:"type:uuid;index" json:"vehicle_id,omitempty"`
	Vehicle   *Vehicle   `gorm:"foreignKey:VehicleID" json:"vehicle,omitempty"`

	Level      string     `gorm:"type:varchar(10);not null" json:"level"`
	Title      string     `gorm:"type:varchar(150);not null" json:"title"`
	Message    string     `gorm:"type:text;not null" json:"message"`
	Data       *string    `gorm:"type:jsonb" json:"data,omitempty"`
	OccurredAt time.Time  `gorm:"type:timestamp with time zone;not null" json:"occurred_at"`
	ReadAt     *time.Time `gorm:"type:timestamp with time zone" json:"read_at,omitempty"`

	CreatedAt time.Time `gorm:"type:timestamp with time zone;index:ix_notifications_user_created,priority:2,sort:desc" json:"created_at"`
}

func (UserNotification) TableName() string {
	return "notifications"
}

func (n *UserNotification) BeforeCreate(tx *gorm.DB) (err error) {
	if n.ID == uuid.Nil {
		n.ID = uuid.New()
	}
	return
}

// NotificationPreference solo existe cuando el usuario se aparta del DefaultEnabled del tipo.
type NotificationPreference struct {
	ID       uuid.UUID `gorm:"type:uuid;primary_key;default:uuid_generate_v4()" json:"id"`
	TenantID uuid.UUID `gorm:"type:uuid;not null;index" json:"-"`

	UserID             uuid.UUID         `gorm:"type:uuid;not null;uniqueIndex:ux_notification_preferences_user_type" json:"user_id"`
	NotificationTypeID uuid.UUID         `gorm:"type:uuid;not null;uniqueIndex:ux_notification_preferences_user_type" json:"notification_type_id"`
	NotificationType   *NotificationType `gorm:"foreignKey:NotificationTypeID" json:"notification_type,omitempty"`

	Enabled   bool      `gorm:"not null" json:"enabled"`
	UpdatedAt time.Time `gorm:"type:timestamp with time zone" json:"updated_at"`
}

func (NotificationPreference) TableName() string {
	return "notification_preferences"
}

func (p *NotificationPreference) BeforeCreate(tx *gorm.DB) (err error) {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	return
}
