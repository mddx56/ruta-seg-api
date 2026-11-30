package entities

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// NotificationEvent es el hecho detectado (qué pasó, con qué dispositivo, dónde y cuándo). Es independiente
// de la entrega: la notificación al usuario puede omitirse por sus preferencias y el evento queda igual.
type NotificationEvent struct {
	ID       uuid.UUID `gorm:"type:uuid;primary_key;default:uuid_generate_v4()" json:"id"`
	TenantID uuid.UUID `gorm:"type:uuid;not null;index" json:"-"`

	TypeCode  string     `gorm:"type:varchar(50);not null" json:"type_code"`
	RuleID    *uuid.UUID `gorm:"type:uuid;index" json:"rule_id,omitempty"`
	Imei      string     `gorm:"type:varchar(20);not null" json:"imei"`
	VehicleID *uuid.UUID `gorm:"type:uuid" json:"vehicle_id,omitempty"`

	Latitude   float64   `gorm:"type:decimal(10,8);not null" json:"latitude"`
	Longitude  float64   `gorm:"type:decimal(11,8);not null" json:"longitude"`
	Speed      float64   `gorm:"type:decimal(10,2)" json:"speed"`
	OccurredAt time.Time `gorm:"type:timestamp with time zone;not null" json:"occurred_at"`
	Data       *string   `gorm:"type:jsonb" json:"data,omitempty"`

	Notified   bool       `gorm:"not null;default:false" json:"notified"`
	IsResolved bool       `gorm:"not null;default:false" json:"is_resolved"`
	ResolvedAt *time.Time `gorm:"type:timestamp with time zone" json:"resolved_at,omitempty"`
	ResolvedBy *uuid.UUID `gorm:"type:uuid" json:"resolved_by,omitempty"`
	Notes      string     `gorm:"type:text" json:"notes,omitempty"`

	Timestamp
}

func (NotificationEvent) TableName() string {
	return "notification_events"
}

func (e *NotificationEvent) BeforeCreate(tx *gorm.DB) (err error) {
	if e.ID == uuid.Nil {
		e.ID = uuid.New()
	}
	return
}
